package server

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Autumn-27/artex/agent"
	"github.com/Autumn-27/artex/db"
	"github.com/Autumn-27/artex/notify"
	actool "github.com/Autumn-27/norma/tool"
)

// Hunt features:
//   - out-of-band callback server + oob_new_url / oob_check tools (blind SSRF/XSS/XXE/RCE),
//   - analyze_js tool (endpoints, secrets and source maps in JavaScript),
//   - surface watches: URLs re-fetched on an interval with change alerts (watch_url tool),
//   - repeater: send / edit / resend requests and diff responses,
//   - operator hints injected into running tasks,
//   - program scope import, submission-ready report export with CVSS,
//   - operator alerts (approvals waiting, budget reached, surface change, callback hit) to notification channels.

const (
	settingOOBListen     = "oob_listen"      // listen address of the callback server, e.g. ":8790"; "off" disables it
	settingOOBPublicBase = "oob_public_base" // externally reachable base URL, e.g. http://203.0.113.7:8790
	settingOOBDomain     = "oob_domain"      // optional wildcard domain (*.oob.example.com) pointing at this host
	settingAlertsEnabled = "operator_alerts" // send operator alerts to notification channels
	defaultOOBListen     = ":8790"
)

var huntBindings = map[string][]string{
	"oob_new_url": {"worker", "mainagent"},
	"oob_check":   {"worker", "mainagent"},
	"analyze_js":  {"worker", "planner", "mainagent"},
	"watch_url":   {"worker", "planner", "mainagent"},
}

func (s *Server) huntTools() []actool.CoreTool {
	return []actool.CoreTool{s.toolOOBNewURL(), s.toolOOBCheck(), s.toolAnalyzeJS(), s.toolWatchURL()}
}

func (s *Server) seedHuntTools() {
	for _, t := range s.huntTools() {
		schema, _ := json.Marshal(t.InputSchema())
		agents, _ := json.Marshal(huntBindings[t.Name()])
		if err := s.m.pg.SeedTool(t.Name(), t.Description(), schema, agents); err != nil {
			log.Printf("[hunt] seed %s: %v", t.Name(), err)
		}
	}
}

// startHunt launches the background parts: callback server, surface watcher, approval alerts.
func (s *Server) startHunt(ctx context.Context) {
	s.seedHuntTools()
	s.seedReverseTools()
	s.seedReverserDefaults() // after every tool is seeded: bind them to the Reverse Engineer once
	go s.runOOBServer(ctx)
	go s.runSurfaceWatcher(ctx)
	go s.runApprovalAlerts(ctx)
}

func (s *Server) setting(key, def string) string {
	v, ok, err := s.m.pg.GetSetting(key)
	if err != nil || !ok || strings.TrimSpace(v) == "" {
		return def
	}
	return strings.TrimSpace(v)
}

// ── operator alerts ──────────────────────────────────────────────────────────

// alertOperator pushes a short alert to every enabled notification channel.
// Unlike finding notifications it bypasses per-channel filters and delivery
// history: these are operational nudges, not records.
func (s *Server) alertOperator(title, summary, severity, path string) {
	if !s.m.pg.GetBool(settingAlertsEnabled, true) || !s.m.pg.GetBool(settingNotifyEnabled, true) {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(s.ctx, 30*time.Second)
		defer cancel()
		channels, err := s.m.pg.ListNotificationChannels(ctx)
		if err != nil {
			return
		}
		n := newNotifier(s)
		base := n.publicBaseURL()
		item := notify.Item{Name: title, Summary: summary, Severity: severity, VulnClass: "operator alert"}
		if base != "" && path != "" {
			item.DetailURL = base + path
		}
		msg := notify.Message{Items: []notify.Item{item}, HomeURL: base}
		for _, ch := range channels {
			if !ch.IsEnabled() {
				continue
			}
			channel, cfg, ok := n.adapt(ch)
			if !ok {
				continue
			}
			if _, err := channel.Send(ctx, cfg, msg); err != nil {
				log.Printf("[alerts] %s (%s): %v", ch.Name, ch.Kind, err)
			}
		}
	}()
}

// runApprovalAlerts alerts once per new pending approval.
func (s *Server) runApprovalAlerts(ctx context.Context) {
	tick := time.NewTicker(15 * time.Second)
	defer tick.Stop()
	var seen int64 = -1
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
		pending, err := s.m.pg.ListPendingIntercepts()
		if err != nil {
			continue
		}
		maxID := seen
		var fresh []db.InterceptPending
		for _, p := range pending {
			if p.ID > maxID {
				maxID = p.ID
			}
			if seen >= 0 && p.ID > seen {
				fresh = append(fresh, p)
			}
		}
		if seen < 0 { // first pass: only remember what is already waiting
			seen = maxID
			if seen < 0 {
				seen = 0
			}
			continue
		}
		seen = maxID
		if len(fresh) == 0 {
			continue
		}
		p := fresh[0]
		task := ""
		if p.TaskID != nil {
			task = " in task #" + *p.TaskID
		}
		title := fmt.Sprintf("Approval needed: %s wants to run %s%s", nz(p.AgentName, "an agent"), p.ToolName, task)
		if len(fresh) > 1 {
			title = fmt.Sprintf("%d actions are waiting for your approval", len(fresh))
		}
		s.alertOperator(title, notify.OneLine(p.Reason, 200), "medium", "/system/intercept/approvals")
	}
}

func nz(s, d string) string {
	if strings.TrimSpace(s) == "" {
		return d
	}
	return s
}

// ── out-of-band callbacks ────────────────────────────────────────────────────

var oobTokenRe = regexp.MustCompile(`^[a-z0-9]{14}$`)

func newOOBToken() string {
	const alphabet = "abcdefghijklmnopqrstuvwxyz0123456789"
	b := make([]byte, 14)
	_, _ = rand.Read(b)
	for i := range b {
		b[i] = alphabet[int(b[i])%len(alphabet)]
	}
	return string(b)
}

func (s *Server) runOOBServer(ctx context.Context) {
	addr := s.setting(settingOOBListen, defaultOOBListen)
	if addr == "off" {
		log.Printf("[oob] callback server disabled")
		return
	}
	srv := &http.Server{Addr: addr, Handler: http.HandlerFunc(s.oobHandler), ReadHeaderTimeout: 10 * time.Second}
	go func() {
		<-ctx.Done()
		_ = srv.Close()
	}()
	log.Printf("[oob] callback server listening on %s", addr)
	if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Printf("[oob] callback server stopped: %v", err)
	}
}

// oobToken finds the token in the Host's first label or the path's first segment.
func oobTokenFrom(r *http.Request) string {
	host := strings.ToLower(r.Host)
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	}
	for _, label := range strings.Split(host, ".") {
		if oobTokenRe.MatchString(label) {
			return label
		}
	}
	for _, seg := range strings.Split(strings.ToLower(r.URL.Path), "/") {
		if oobTokenRe.MatchString(seg) {
			return seg
		}
	}
	return ""
}

func (s *Server) oobHandler(w http.ResponseWriter, r *http.Request) {
	token := oobTokenFrom(r)
	if token == "" {
		http.NotFound(w, r)
		return
	}
	ctx := r.Context()
	if ok, _ := s.m.pg.OOBTokenExists(ctx, token); !ok {
		http.NotFound(w, r)
		return
	}
	body, _ := io.ReadAll(io.LimitReader(r.Body, 64<<10))
	var hdr strings.Builder
	keys := make([]string, 0, len(r.Header))
	for k := range r.Header {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		for _, v := range r.Header[k] {
			hdr.WriteString(k + ": " + v + "\n")
		}
	}
	h := &db.OOBHit{Token: token, RemoteAddr: r.RemoteAddr, Method: r.Method, Host: r.Host, Path: r.URL.RequestURI(), Headers: hdr.String(), Body: string(body)}
	if err := s.m.pg.AddOOBHit(ctx, h); err != nil {
		log.Printf("[oob] record hit: %v", err)
	}
	taskID, label := s.m.pg.OOBTokenOwner(ctx, token)
	summary := fmt.Sprintf("Callback received on %s from %s: %s %s", token, r.RemoteAddr, r.Method, notify.OneLine(r.URL.RequestURI(), 120))
	if label != "" {
		summary += " (" + label + ")"
	}
	if taskID > 0 {
		if t, ok := s.m.Task(strconv.FormatInt(taskID, 10)); ok {
			s.engine.emitActivity(t, db.Activity{Worker: "system", Kind: "oob_hit", Summary: summary})
		}
	}
	s.alertOperator("Out-of-band callback received", summary, "high", "/function/callbacks")
	w.Header().Set("Content-Type", "text/plain")
	_, _ = w.Write([]byte(token))
}

func (s *Server) oobBase() (string, string) {
	return strings.TrimRight(s.setting(settingOOBPublicBase, ""), "/"), strings.Trim(s.setting(settingOOBDomain, ""), ". ")
}

func (s *Server) toolOOBNewURL() actool.CoreTool {
	return wrTool("oob_new_url",
		"Create a unique out-of-band callback URL to detect BLIND vulnerabilities: blind SSRF, blind XSS, XXE, blind command injection, SSTI, webhook/URL-fetch features. "+
			"Put the returned URL (or hostname, for DNS-style payloads like `nslookup <host>`) into your payload, trigger the target, then call oob_check. "+
			"Any hit proves the target made an outbound request. Use a new URL per injection point and give it a label naming the point.",
		objSchema(map[string]any{"label": strParam("Which parameter / payload this URL is planted in, e.g. \"POST /api/import url= (ssrf)\"")}, "label"),
		func(ctx context.Context, in json.RawMessage) (actool.Result, error) {
			var a struct {
				Label string `json:"label"`
			}
			_ = json.Unmarshal(in, &a)
			base, domain := s.oobBase()
			if base == "" && domain == "" {
				return actool.Errorf("The callback server has no public address configured (Settings → Callbacks). Tell the operator; meanwhile test blind issues by timing or error differences."), nil
			}
			token := newOOBToken()
			ri := agent.RunInfoFrom(ctx)
			if err := s.m.pg.CreateOOBToken(ctx, token, toolTaskID(ctx), ri.IntentID, a.Label); err != nil {
				return actool.Errorf(err.Error()), nil
			}
			out := map[string]any{"token": token, "label": a.Label}
			if base != "" {
				out["http_url"] = base + "/" + token
			}
			if domain != "" {
				out["hostname"] = token + "." + domain
				out["http_url_by_host"] = "http://" + token + "." + domain + "/"
			}
			out["next"] = "Plant it, trigger the request, wait a few seconds (blind XSS can take much longer), then call oob_check with this token."
			return jsonResult(out)
		})
}

func (s *Server) toolOOBCheck() actool.CoreTool {
	return roTool("oob_check",
		"Check whether out-of-band callback URLs received any request. Pass a token from oob_new_url, or omit it to see hits for every callback created in this task. "+
			"Each hit shows the caller's IP, method, path, headers and body (exfiltrated data often appears in the path or body).",
		objSchema(map[string]any{"token": strParam("Token from oob_new_url (optional)")}),
		func(ctx context.Context, in json.RawMessage) (actool.Result, error) {
			var a struct {
				Token string `json:"token"`
			}
			_ = json.Unmarshal(in, &a)
			var tokens []string
			if t := strings.ToLower(strings.TrimSpace(a.Token)); t != "" {
				tokens = []string{t}
			} else if taskID := toolTaskID(ctx); taskID > 0 {
				ts, err := s.m.pg.TaskOOBTokens(ctx, taskID)
				if err != nil {
					return actool.Errorf(err.Error()), nil
				}
				if len(ts) == 0 {
					return actool.Text("No callback URLs were created in this task yet. Use oob_new_url first."), nil
				}
				tokens = ts
			} else {
				return actool.Errorf("pass a token"), nil
			}
			hits, err := s.m.pg.ListOOBHits(ctx, tokens, 30)
			if err != nil {
				return actool.Errorf(err.Error()), nil
			}
			if len(hits) == 0 {
				return actool.Text("No callbacks received yet. If the payload ran synchronously this suggests no outbound request; for async features (queues, admin panels, emails) check again later."), nil
			}
			out := make([]map[string]any, 0, len(hits))
			for _, h := range hits {
				out = append(out, map[string]any{
					"token": h.Token, "at": h.CreatedAt.Format(time.RFC3339), "from": h.RemoteAddr, "method": h.Method,
					"host": h.Host, "path": h.Path, "headers": truncate(h.Headers, 1500), "body": truncate(h.Body, 2000),
				})
			}
			return jsonResult(map[string]any{"hits": out, "note": "A hit proves an outbound request from the target. Record the hit (time, source IP, path) as evidence in the finding."})
		})
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "…"
}

// ── JavaScript analysis ──────────────────────────────────────────────────────

var (
	scriptSrcRe  = regexp.MustCompile(`(?i)<script[^>]+src\s*=\s*["']([^"']+)["']`)
	inlineJSRe   = regexp.MustCompile(`(?is)<script(?:\s[^>]*)?>(.*?)</script>`)
	absURLRe     = regexp.MustCompile(`https?://[A-Za-z0-9.\-]+(?::\d+)?(?:/[A-Za-z0-9._~:/?#@!$&'*+,;=%\-]*)?`)
	relPathRe    = regexp.MustCompile(`["'` + "`" + `](/(?:[A-Za-z0-9_\-.~%]+/)*[A-Za-z0-9_\-.~%{}:$]*(?:\?[A-Za-z0-9_\-.=&%{}$]*)?)["'` + "`" + `]`)
	sourceMapRe  = regexp.MustCompile(`//[#@]\s*sourceMappingURL=([^\s'"]+)`)
	staticExtRe  = regexp.MustCompile(`(?i)\.(png|jpe?g|gif|svg|webp|ico|woff2?|ttf|eot|css|mp4|mp3)(\?|$)`)
	secretChecks = []struct {
		name string
		re   *regexp.Regexp
	}{
		{"AWS access key", regexp.MustCompile(`\b(AKIA|ASIA)[0-9A-Z]{16}\b`)},
		{"Google API key", regexp.MustCompile(`\bAIza[0-9A-Za-z_\-]{35}\b`)},
		{"Slack token", regexp.MustCompile(`\bxox[baprs]-[0-9A-Za-z\-]{10,}\b`)},
		{"GitHub token", regexp.MustCompile(`\b(ghp|gho|ghu|ghs|ghr)_[0-9A-Za-z]{36}\b`)},
		{"Stripe secret key", regexp.MustCompile(`\b(sk|rk)_live_[0-9A-Za-z]{20,}\b`)},
		{"Stripe publishable key", regexp.MustCompile(`\bpk_live_[0-9A-Za-z]{20,}\b`)},
		{"JWT", regexp.MustCompile(`\beyJ[A-Za-z0-9_\-]{10,}\.eyJ[A-Za-z0-9_\-]{10,}\.[A-Za-z0-9_\-]{10,}\b`)},
		{"Private key", regexp.MustCompile(`-----BEGIN (RSA |EC |OPENSSH |DSA )?PRIVATE KEY-----`)},
		{"Firebase URL", regexp.MustCompile(`\b[a-z0-9\-]+\.firebaseio\.com\b`)},
		{"S3 bucket", regexp.MustCompile(`\b[a-z0-9.\-]+\.s3[.\-][a-z0-9\-.]*amazonaws\.com\b`)},
		{"Generic secret assignment", regexp.MustCompile(`(?i)["']?(api[_-]?key|apikey|secret|client[_-]?secret|access[_-]?token|auth[_-]?token|password)["']?\s*[:=]\s*["']([^"'\s]{12,})["']`)},
	}
)

type jsReport struct {
	Endpoints []string            `json:"endpoints"`
	URLs      []string            `json:"urls"`
	Secrets   []map[string]string `json:"secrets"`
	SourceMap []map[string]any    `json:"source_maps"`
}

func (s *Server) huntClient(followRedirects bool) *http.Client {
	c := s.accessClient()
	if followRedirects {
		c.CheckRedirect = func(_ *http.Request, via []*http.Request) error {
			if len(via) >= 5 {
				return errors.New("too many redirects")
			}
			return nil
		}
	}
	return c
}

func fetchText(ctx context.Context, c *http.Client, target string, limit int64) (int, string, string, error) {
	req, err := http.NewRequestWithContext(ctx, "GET", target, nil)
	if err != nil {
		return 0, "", "", err
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (ARCANE)")
	resp, err := c.Do(req)
	if err != nil {
		return 0, "", "", err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, limit))
	return resp.StatusCode, resp.Header.Get("Content-Type"), string(raw), nil
}

// sameSite reports whether u shares the registrable domain of base (scope guard for script fetching).
func sameSite(base, u *url.URL) bool {
	if u.Hostname() == base.Hostname() {
		return true
	}
	rb, _ := db.RootDomain(base.Hostname())
	ru, _ := db.RootDomain(u.Hostname())
	return rb != "" && rb == ru
}

func extractJS(body string, into *jsReport, seen map[string]bool, page *url.URL) {
	add := func(list *[]string, v string) {
		if !seen[v] {
			seen[v] = true
			*list = append(*list, v)
		}
	}
	for _, m := range relPathRe.FindAllStringSubmatch(body, -1) {
		p := m[1]
		if len(p) < 2 || len(p) > 200 || strings.HasPrefix(p, "//") || staticExtRe.MatchString(p) {
			continue
		}
		add(&into.Endpoints, p)
	}
	for _, u := range absURLRe.FindAllString(body, -1) {
		u = strings.TrimRight(u, `.,;:'")`)
		if len(u) > 300 || staticExtRe.MatchString(u) || strings.Contains(u, "www.w3.org") {
			continue
		}
		add(&into.URLs, u)
	}
	for _, c := range secretChecks {
		for _, m := range c.re.FindAllString(body, 5) {
			key := c.name + "|" + m
			if seen[key] {
				continue
			}
			seen[key] = true
			into.Secrets = append(into.Secrets, map[string]string{"type": c.name, "match": truncate(m, 160)})
		}
	}
}

// analyzeURL fetches a page or script and extracts endpoints, URLs, secrets and source maps.
func (s *Server) analyzeURL(ctx context.Context, target string, maxScripts int, checkMaps bool) (*jsReport, map[string]any, error) {
	base, err := url.Parse(target)
	if err != nil || base.Host == "" {
		return nil, nil, fmt.Errorf("invalid url: %s", target)
	}
	c := s.huntClient(true)
	status, ctype, body, err := fetchText(ctx, c, target, 4<<20)
	if err != nil {
		return nil, nil, err
	}
	rep := &jsReport{Endpoints: []string{}, URLs: []string{}, Secrets: []map[string]string{}, SourceMap: []map[string]any{}}
	seen := map[string]bool{}
	meta := map[string]any{"url": target, "status": status, "content_type": ctype, "bytes": len(body)}
	var scripts, external []string
	isHTML := strings.Contains(ctype, "html") || strings.Contains(strings.ToLower(body[:min(len(body), 500)]), "<html")
	if isHTML {
		for _, m := range inlineJSRe.FindAllStringSubmatch(body, -1) {
			extractJS(m[1], rep, seen, base)
		}
		for _, m := range scriptSrcRe.FindAllStringSubmatch(body, -1) {
			u, err := base.Parse(strings.TrimSpace(m[1]))
			if err != nil {
				continue
			}
			if sameSite(base, u) {
				scripts = append(scripts, u.String())
			} else {
				external = append(external, u.String())
			}
		}
	} else {
		scripts = nil
		extractJS(body, rep, seen, base)
		if m := sourceMapRe.FindStringSubmatch(body); len(m) == 2 && checkMaps {
			rep.SourceMap = append(rep.SourceMap, s.checkSourceMap(ctx, c, base, m[1]))
		}
	}
	if maxScripts <= 0 {
		maxScripts = 25
	}
	fetched := []map[string]any{}
	for i, su := range scripts {
		if i >= maxScripts {
			break
		}
		st, _, js, err := fetchText(ctx, c, su, 6<<20)
		entry := map[string]any{"url": su, "status": st, "bytes": len(js)}
		if err != nil {
			entry["error"] = err.Error()
			fetched = append(fetched, entry)
			continue
		}
		fetched = append(fetched, entry)
		u, _ := url.Parse(su)
		extractJS(js, rep, seen, u)
		if m := sourceMapRe.FindStringSubmatch(js); len(m) == 2 && checkMaps {
			rep.SourceMap = append(rep.SourceMap, s.checkSourceMap(ctx, c, u, m[1]))
		}
		if checkMaps && !strings.Contains(js, "sourceMappingURL") {
			// many builds strip the comment but still ship the map
			rep.SourceMap = append(rep.SourceMap, s.checkSourceMap(ctx, c, u, u.Path[strings.LastIndex(u.Path, "/")+1:]+".map"))
		}
	}
	if len(scripts) > maxScripts {
		meta["scripts_skipped"] = len(scripts) - maxScripts
	}
	if isHTML {
		meta["scripts"] = fetched
		meta["external_scripts_not_fetched"] = external
	}
	sort.Strings(rep.Endpoints)
	// keep only reachable maps and the ones referenced explicitly
	maps := rep.SourceMap[:0]
	for _, m := range rep.SourceMap {
		if m["accessible"] == true || m["referenced"] == true {
			maps = append(maps, m)
		}
	}
	rep.SourceMap = maps
	return rep, meta, nil
}

func (s *Server) checkSourceMap(ctx context.Context, c *http.Client, script *url.URL, ref string) map[string]any {
	u, err := script.Parse(ref)
	out := map[string]any{"script": script.String(), "referenced": !strings.HasSuffix(ref, ".map") || strings.Contains(ref, "/")}
	if err != nil || strings.HasPrefix(ref, "data:") {
		out["inline"] = strings.HasPrefix(ref, "data:")
		return out
	}
	out["map_url"] = u.String()
	st, _, body, err := fetchText(ctx, c, u.String(), 256<<10)
	out["status"] = st
	out["accessible"] = err == nil && st == 200 && strings.Contains(body, "\"mappings\"")
	if out["accessible"] == true {
		var sm struct {
			Sources []string `json:"sources"`
		}
		_ = json.Unmarshal([]byte(body), &sm)
		if len(sm.Sources) > 0 {
			n := min(len(sm.Sources), 15)
			out["sources_sample"] = sm.Sources[:n]
			out["sources_total"] = len(sm.Sources)
		}
	}
	return out
}

func (s *Server) toolAnalyzeJS() actool.CoreTool {
	return roTool("analyze_js",
		"Analyze a web page's or a script's JavaScript for attack surface: it fetches the URL (and, for an HTML page, every same-site <script src>), then extracts API endpoints and paths, "+
			"absolute URLs (internal hosts, cloud buckets, third-party APIs), likely secrets (API keys, tokens, JWTs, private keys) and source maps that are publicly downloadable. "+
			"Use it early on every web app: hidden endpoints and admin routes found here are high-value targets. Verify any secret before reporting it.",
		objSchema(map[string]any{
			"url":         strParam("Page or .js URL"),
			"max_scripts": map[string]any{"type": "integer", "description": "Max scripts to fetch from a page (default 25)"},
		}, "url"),
		func(ctx context.Context, in json.RawMessage) (actool.Result, error) {
			var a struct {
				URL        string `json:"url"`
				MaxScripts int    `json:"max_scripts"`
			}
			if err := json.Unmarshal(in, &a); err != nil {
				return actool.Errorf(err.Error()), nil
			}
			ctx, cancel := context.WithTimeout(ctx, 3*time.Minute)
			defer cancel()
			rep, meta, err := s.analyzeURL(ctx, strings.TrimSpace(a.URL), a.MaxScripts, true)
			if err != nil {
				return actool.Errorf(err.Error()), nil
			}
			ep := rep.Endpoints
			if len(ep) > 400 {
				meta["endpoints_truncated"] = len(ep) - 400
				ep = ep[:400]
			}
			urls := rep.URLs
			if len(urls) > 200 {
				urls = urls[:200]
			}
			return jsonResult(map[string]any{"source": meta, "endpoints": ep, "urls": urls, "secrets": rep.Secrets, "source_maps": rep.SourceMap,
				"next": "Probe interesting endpoints (admin, internal, debug, v1/v2, export, upload). Download accessible source maps for full source. Consider watch_url on the main bundle to catch new endpoints later."})
		})
}

// ── surface watches ──────────────────────────────────────────────────────────

func (s *Server) toolWatchURL() actool.CoreTool {
	return wrTool("watch_url",
		"Watch a URL (typically the app's main JavaScript bundle, a sitemap, robots.txt or an API spec like /openapi.json) for changes. "+
			"It is re-fetched on an interval; when new endpoints or URLs appear the operator is alerted and the change is logged to this task. Use it on targets that ship often.",
		objSchema(map[string]any{
			"url":              strParam("URL to watch"),
			"label":            strParam("What it is, e.g. \"main bundle\""),
			"interval_minutes": map[string]any{"type": "integer", "description": "Check interval in minutes (default 360, min 15)"},
		}, "url"),
		func(ctx context.Context, in json.RawMessage) (actool.Result, error) {
			var a struct {
				URL      string `json:"url"`
				Label    string `json:"label"`
				Interval int    `json:"interval_minutes"`
			}
			if err := json.Unmarshal(in, &a); err != nil {
				return actool.Errorf(err.Error()), nil
			}
			u, err := url.Parse(strings.TrimSpace(a.URL))
			if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
				return actool.Errorf("url must be an absolute http(s) URL"), nil
			}
			if a.Interval <= 0 {
				a.Interval = 360
			}
			w := &db.SurfaceWatch{URL: u.String(), Label: a.Label, IntervalMin: a.Interval, Enabled: true, CreatedBy: "agent"}
			if t := toolTaskID(ctx); t > 0 {
				w.TaskID = &t
			}
			if err := s.m.pg.SaveSurfaceWatch(ctx, w); err != nil {
				return actool.Errorf(err.Error()), nil
			}
			return actool.Text(fmt.Sprintf("Watching %s (watch #%d, every %d min). The first check records a baseline.", w.URL, w.ID, w.IntervalMin)), nil
		})
}

var surfaceMu sync.Mutex // one check pass at a time (manual "check now" vs the loop)

func (s *Server) runSurfaceWatcher(ctx context.Context) {
	tick := time.NewTicker(time.Minute)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
		due, err := s.m.pg.DueSurfaceWatches(ctx)
		if err != nil {
			continue
		}
		for _, w := range due {
			s.checkSurface(ctx, w)
		}
	}
}

// checkSurface fetches a watched URL and records new/removed endpoints. It
// returns the recorded change, if any.
func (s *Server) checkSurface(ctx context.Context, w *db.SurfaceWatch) (*db.SurfaceChange, error) {
	surfaceMu.Lock()
	defer surfaceMu.Unlock()
	cctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	rep, meta, err := s.analyzeURL(cctx, w.URL, 40, false)
	if err != nil {
		_ = s.m.pg.RecordSurfaceCheck(ctx, w.ID, 0, "", nil, err.Error())
		return nil, err
	}
	status, _ := meta["status"].(int)
	items := append(append([]string{}, rep.Endpoints...), rep.URLs...)
	if scripts, ok := meta["scripts"].([]map[string]any); ok {
		for _, sc := range scripts {
			if u, ok := sc["url"].(string); ok {
				items = append(items, "script: "+stripCacheBust(u))
			}
		}
	}
	sort.Strings(items)
	items = dedupe(items)
	sum := sha256.Sum256([]byte(strings.Join(items, "\n")))
	hash := hex.EncodeToString(sum[:])
	baseline := w.LastHash == ""
	if err := s.m.pg.RecordSurfaceCheck(ctx, w.ID, status, hash, items, ""); err != nil {
		return nil, err
	}
	if baseline || hash == w.LastHash {
		return nil, nil
	}
	old := map[string]bool{}
	for _, it := range w.LastItems {
		old[it] = true
	}
	now := map[string]bool{}
	ch := &db.SurfaceChange{WatchID: w.ID}
	for _, it := range items {
		now[it] = true
		if !old[it] {
			ch.Added = append(ch.Added, it)
		}
	}
	for _, it := range w.LastItems {
		if !now[it] {
			ch.Removed = append(ch.Removed, it)
		}
	}
	if len(ch.Added) == 0 && len(ch.Removed) == 0 {
		return nil, nil
	}
	ch.Summary = fmt.Sprintf("%s changed: %d new, %d removed", nz(w.Label, w.URL), len(ch.Added), len(ch.Removed))
	if len(ch.Added) > 0 {
		sample := ch.Added[:min(len(ch.Added), 5)]
		ch.Summary += " (new: " + strings.Join(sample, ", ")
		if len(ch.Added) > 5 {
			ch.Summary += ", …"
		}
		ch.Summary += ")"
	}
	if err := s.m.pg.AddSurfaceChange(ctx, ch); err != nil {
		return nil, err
	}
	if w.TaskID != nil {
		if t, ok := s.m.Task(strconv.FormatInt(*w.TaskID, 10)); ok {
			s.engine.emitActivity(t, db.Activity{Worker: "system", Kind: "surface_change", Summary: ch.Summary})
		}
	}
	if len(ch.Added) > 0 {
		s.alertOperator("Attack surface changed", ch.Summary, "medium", "/function/watch")
	}
	return ch, nil
}

var cacheBustRe = regexp.MustCompile(`[?#].*$`)

func stripCacheBust(u string) string { return cacheBustRe.ReplaceAllString(u, "") }

func dedupe(sorted []string) []string {
	out := sorted[:0]
	for i, v := range sorted {
		if i == 0 || v != sorted[i-1] {
			out = append(out, v)
		}
	}
	return out
}

// ── HTTP API: callbacks ──────────────────────────────────────────────────────

func (s *Server) huntSettingsAPI(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodPut {
		var req struct {
			OOBListen     *string `json:"oob_listen"`
			OOBPublicBase *string `json:"oob_public_base"`
			OOBDomain     *string `json:"oob_domain"`
			Alerts        *bool   `json:"operator_alerts"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeErr(w, 400, "invalid JSON")
			return
		}
		if req.OOBPublicBase != nil {
			v := strings.TrimRight(strings.TrimSpace(*req.OOBPublicBase), "/")
			if v != "" {
				if u, err := url.Parse(v); err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
					writeErr(w, 400, "public URL must look like http://203.0.113.7:8790")
					return
				}
			}
			_ = s.m.pg.SetSetting(settingOOBPublicBase, v)
		}
		if req.OOBDomain != nil {
			_ = s.m.pg.SetSetting(settingOOBDomain, strings.Trim(strings.TrimSpace(*req.OOBDomain), ".*"))
		}
		if req.OOBListen != nil {
			_ = s.m.pg.SetSetting(settingOOBListen, strings.TrimSpace(*req.OOBListen))
		}
		if req.Alerts != nil {
			_ = s.m.pg.SetBool(settingAlertsEnabled, *req.Alerts)
		}
	}
	base, domain := s.oobBase()
	writeJSON(w, 200, map[string]any{
		"oob_listen": s.setting(settingOOBListen, defaultOOBListen), "oob_public_base": base, "oob_domain": domain,
		"operator_alerts": s.m.pg.GetBool(settingAlertsEnabled, true),
	})
}

func (s *Server) listCallbacksAPI(w http.ResponseWriter, r *http.Request) {
	taskID, _ := strconv.ParseInt(r.URL.Query().Get("task"), 10, 64)
	tokens, err := s.m.pg.ListOOBTokens(r.Context(), taskID, 200)
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	var tk []string
	if t := r.URL.Query().Get("token"); t != "" {
		tk = []string{t}
	} else if taskID > 0 {
		for _, t := range tokens {
			tk = append(tk, t.Token)
		}
		if len(tk) == 0 {
			tk = []string{"-"}
		}
	}
	hits, err := s.m.pg.ListOOBHits(r.Context(), tk, 200)
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	base, domain := s.oobBase()
	writeJSON(w, 200, map[string]any{"tokens": tokens, "hits": hits, "public_base": base, "domain": domain})
}

func (s *Server) createCallbackAPI(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Label string `json:"label"`
	}
	_ = json.NewDecoder(r.Body).Decode(&req)
	token := newOOBToken()
	if err := s.m.pg.CreateOOBToken(r.Context(), token, 0, 0, nz(req.Label, "manual")); err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	writeJSON(w, 200, map[string]any{"token": token})
}

func (s *Server) deleteCallbackAPI(w http.ResponseWriter, r *http.Request) {
	if err := s.m.pg.DeleteOOBToken(r.Context(), r.PathValue("token")); err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true})
}

// ── HTTP API: watches ────────────────────────────────────────────────────────

func (s *Server) listWatchesAPI(w http.ResponseWriter, r *http.Request) {
	taskID, _ := strconv.ParseInt(r.URL.Query().Get("task"), 10, 64)
	watches, err := s.m.pg.ListSurfaceWatches(r.Context(), taskID)
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	changes, err := s.m.pg.ListSurfaceChanges(r.Context(), 0, 100)
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	writeJSON(w, 200, map[string]any{"watches": watches, "changes": changes})
}

func (s *Server) saveWatchAPI(w http.ResponseWriter, r *http.Request) {
	var req struct {
		URL         string `json:"url"`
		Label       string `json:"label"`
		IntervalMin int    `json:"interval_min"`
		Enabled     *bool  `json:"enabled"`
		TaskID      int64  `json:"task_id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, 400, "invalid JSON")
		return
	}
	u, err := url.Parse(strings.TrimSpace(req.URL))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		writeErr(w, 400, "URL must be an absolute http(s) URL")
		return
	}
	wt := &db.SurfaceWatch{URL: u.String(), Label: strings.TrimSpace(req.Label), IntervalMin: req.IntervalMin, Enabled: true, CreatedBy: "operator"}
	if wt.IntervalMin == 0 {
		wt.IntervalMin = 360
	}
	if req.Enabled != nil {
		wt.Enabled = *req.Enabled
	}
	if req.TaskID > 0 {
		wt.TaskID = &req.TaskID
	}
	if id := r.PathValue("wid"); id != "" {
		wt.ID, _ = strconv.ParseInt(id, 10, 64)
		existing, err := s.m.pg.GetSurfaceWatch(r.Context(), wt.ID)
		if err != nil || existing == nil {
			writeErr(w, 404, "watch not found")
			return
		}
	}
	if err := s.m.pg.SaveSurfaceWatch(r.Context(), wt); err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	saved, _ := s.m.pg.GetSurfaceWatch(r.Context(), wt.ID)
	writeJSON(w, 200, saved)
}

func (s *Server) deleteWatchAPI(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.ParseInt(r.PathValue("wid"), 10, 64)
	if err := s.m.pg.DeleteSurfaceWatch(r.Context(), id); err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true})
}

func (s *Server) checkWatchAPI(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.ParseInt(r.PathValue("wid"), 10, 64)
	wt, err := s.m.pg.GetSurfaceWatch(r.Context(), id)
	if err != nil || wt == nil {
		writeErr(w, 404, "watch not found")
		return
	}
	ch, err := s.checkSurface(r.Context(), wt)
	if err != nil {
		writeErr(w, 502, err.Error())
		return
	}
	fresh, _ := s.m.pg.GetSurfaceWatch(r.Context(), id)
	writeJSON(w, 200, map[string]any{"watch": fresh, "change": ch})
}

// ── HTTP API: repeater ───────────────────────────────────────────────────────

func (s *Server) repeaterSendAPI(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 4<<20)
	var req struct {
		Method   string `json:"method"`
		URL      string `json:"url"`
		Headers  string `json:"headers"`
		Body     string `json:"body"`
		Proxy    *bool  `json:"via_proxy"`
		Redirect bool   `json:"follow_redirects"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, 400, "invalid JSON")
		return
	}
	method := strings.ToUpper(strings.TrimSpace(nz(req.Method, "GET")))
	u, err := url.Parse(strings.TrimSpace(req.URL))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		writeErr(w, 400, "URL must be an absolute http(s) URL")
		return
	}
	tr := &http.Transport{TLSClientConfig: &tls.Config{InsecureSkipVerify: true}, ResponseHeaderTimeout: 30 * time.Second} //nolint:gosec // operator tool against test targets
	if req.Proxy == nil || *req.Proxy {
		if addr := s.m.ProxyAddr(); addr != "" {
			if !strings.Contains(addr, "://") {
				addr = "http://" + addr
			}
			if pu, err := url.Parse(addr); err == nil {
				tr.Proxy = http.ProxyURL(pu)
			}
		}
	}
	client := &http.Client{Transport: tr, Timeout: 60 * time.Second}
	if !req.Redirect {
		client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	}
	var body io.Reader
	if req.Body != "" {
		body = strings.NewReader(req.Body)
	}
	hreq, err := http.NewRequestWithContext(r.Context(), method, u.String(), body)
	if err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	for _, line := range strings.Split(req.Headers, "\n") {
		line = strings.TrimSpace(line)
		k, v, ok := strings.Cut(line, ":")
		if !ok || strings.TrimSpace(k) == "" {
			continue
		}
		k = strings.TrimSpace(k)
		if strings.EqualFold(k, "Host") {
			hreq.Host = strings.TrimSpace(v)
			continue
		}
		if strings.EqualFold(k, "Content-Length") {
			continue
		}
		hreq.Header.Add(k, strings.TrimSpace(v))
	}
	entry := &db.RepeaterEntry{Method: method, URL: u.String(), ReqHeaders: req.Headers, ReqBody: req.Body}
	start := time.Now()
	resp, err := client.Do(hreq)
	entry.DurationMS = int(time.Since(start).Milliseconds())
	if err != nil {
		entry.Error = err.Error()
	} else {
		defer resp.Body.Close()
		raw, _ := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
		entry.Status = resp.StatusCode
		var hb strings.Builder
		fmt.Fprintf(&hb, "%s %s\n", resp.Proto, resp.Status)
		keys := make([]string, 0, len(resp.Header))
		for k := range resp.Header {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			for _, v := range resp.Header[k] {
				fmt.Fprintf(&hb, "%s: %s\n", k, v)
			}
		}
		entry.RespHeaders = hb.String()
		entry.RespBody = strings.ToValidUTF8(string(raw), "�")
	}
	if err := s.m.pg.AddRepeaterEntry(r.Context(), entry); err != nil {
		log.Printf("[repeater] save: %v", err)
	}
	writeJSON(w, 200, entry)
}

func (s *Server) repeaterHistoryAPI(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodDelete {
		if err := s.m.pg.ClearRepeaterHistory(r.Context()); err != nil {
			writeErr(w, 500, err.Error())
			return
		}
		writeJSON(w, 200, map[string]any{"ok": true})
		return
	}
	entries, err := s.m.pg.ListRepeaterEntries(r.Context(), 100)
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	writeJSON(w, 200, map[string]any{"entries": entries})
}

// ── HTTP API: hints ──────────────────────────────────────────────────────────

func (s *Server) listHintsAPI(w http.ResponseWriter, r *http.Request) {
	t, ok := s.m.Task(r.PathValue("id"))
	if !ok {
		writeErr(w, 404, "task not found")
		return
	}
	hints, err := t.Store.ListHints(false)
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	writeJSON(w, 200, map[string]any{"hints": hints})
}

func (s *Server) addHintAPI(w http.ResponseWriter, r *http.Request) {
	t, ok := s.m.Task(r.PathValue("id"))
	if !ok {
		writeErr(w, 404, "task not found")
		return
	}
	var req struct {
		Text string `json:"text"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, 400, "invalid JSON")
		return
	}
	text := strings.TrimSpace(req.Text)
	if text == "" || len([]rune(text)) > 2000 {
		writeErr(w, 400, "Hint must be 1-2000 characters")
		return
	}
	h, err := t.Store.AddHint(text)
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	s.engine.emitActivity(t, db.Activity{Worker: "operator", Kind: "operator_hint", Summary: "Operator hint: " + notify.OneLine(text, 200)})
	t.Notify() // wake the planner so the hint is picked up on its next round
	writeJSON(w, 200, h)
}

func (s *Server) updateHintAPI(w http.ResponseWriter, r *http.Request) {
	t, ok := s.m.Task(r.PathValue("id"))
	if !ok {
		writeErr(w, 404, "task not found")
		return
	}
	hid, _ := strconv.ParseInt(r.PathValue("hid"), 10, 64)
	if r.Method == http.MethodDelete {
		if err := t.Store.DeleteHint(hid); err != nil {
			writeErr(w, 500, err.Error())
			return
		}
		writeJSON(w, 200, map[string]any{"ok": true})
		return
	}
	var req struct {
		Active bool `json:"active"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, 400, "invalid JSON")
		return
	}
	if err := t.Store.SetHintActive(hid, req.Active); err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true})
}

// ── HTTP API: scope import ───────────────────────────────────────────────────

type scopeEntry struct {
	Raw     string `json:"raw"`
	Kind    string `json:"kind"`
	Value   string `json:"value"`
	InScope bool   `json:"in_scope"`
	Skip    string `json:"skip,omitempty"`
}

var (
	ipRe   = regexp.MustCompile(`^\d{1,3}(\.\d{1,3}){3}$`)
	cidrRe = regexp.MustCompile(`^\d{1,3}(\.\d{1,3}){3}/\d{1,2}$`)
	hostRe = regexp.MustCompile(`^(\*\.)?([a-z0-9]([a-z0-9\-]*[a-z0-9])?\.)+[a-z]{2,}$`)
)

// classifyScope maps a program scope identifier to a task scope kind/value.
func classifyScope(raw string, in bool) scopeEntry {
	e := scopeEntry{Raw: raw, InScope: in}
	v := strings.ToLower(strings.TrimSpace(raw))
	v = strings.Trim(v, "`'\" ,;")
	if v == "" {
		e.Skip = "empty"
		return e
	}
	if strings.Contains(v, "://") {
		if u, err := url.Parse(v); err == nil && u.Hostname() != "" {
			v = u.Hostname()
		}
	} else if i := strings.IndexAny(v, "/ "); i > 0 && !cidrRe.MatchString(v) {
		v = v[:i]
	}
	switch {
	case cidrRe.MatchString(v):
		e.Kind, e.Value = "cidr", v
	case ipRe.MatchString(v):
		e.Kind, e.Value = "ip", v
	case hostRe.MatchString(v) && !strings.Contains(raw, "://") && looksLikeAppID(v):
		e.Skip = "looks like a mobile app id, not a hostname"
		e.Value = v
	case hostRe.MatchString(v):
		wild := strings.HasPrefix(v, "*.")
		host := strings.TrimPrefix(v, "*.")
		root, _ := db.RootDomain(host)
		switch {
		case wild && root == host:
			e.Kind, e.Value = "root_domain", host
		case wild:
			e.Kind, e.Value = "subdomain", host // *.api.example.com → covers api.example.com and below
		case root == host:
			e.Kind, e.Value = "root_domain", host
		default:
			e.Kind, e.Value = "subdomain", host
		}
	default:
		e.Skip = "not a domain, IP or CIDR (mobile app ids, source repos and the like are not imported)"
		e.Value = v
	}
	return e
}

// looksLikeAppID spots reverse-DNS package names (com.example.app) that programs
// list as mobile assets: real hostnames practically never start with a TLD label.
func looksLikeAppID(v string) bool {
	first, _, _ := strings.Cut(v, ".")
	switch first {
	case "com", "org", "net", "io", "de", "uk", "fr", "jp", "cn", "br", "ru":
		return strings.Count(v, ".") >= 2
	}
	return false
}

// parseProgramScope understands HackerOne CSV/JSON, Bugcrowd JSON, and plain text
// with "In scope" / "Out of scope" headings or a leading "-" / "!" for exclusions.
func parseProgramScope(text string) []scopeEntry {
	text = strings.TrimSpace(text)
	var out []scopeEntry
	if strings.HasPrefix(text, "{") || strings.HasPrefix(text, "[") {
		var anyv any
		if json.Unmarshal([]byte(text), &anyv) == nil {
			walkScopeJSON(anyv, &out)
			if len(out) > 0 {
				return out
			}
		}
	}
	lines := strings.Split(strings.ReplaceAll(text, "\r", ""), "\n")
	if len(lines) > 1 && strings.Contains(strings.ToLower(lines[0]), "identifier") && strings.Contains(lines[0], ",") {
		head := strings.Split(strings.ToLower(lines[0]), ",")
		idx, elig := -1, -1
		for i, h := range head {
			switch strings.TrimSpace(h) {
			case "identifier":
				idx = i
			case "eligible_for_submission":
				elig = i
			}
		}
		if idx >= 0 {
			for _, l := range lines[1:] {
				cols := strings.Split(l, ",")
				if len(cols) <= idx {
					continue
				}
				in := true
				if elig >= 0 && len(cols) > elig {
					in = strings.TrimSpace(strings.ToLower(cols[elig])) != "false"
				}
				out = append(out, classifyScope(cols[idx], in))
			}
			return out
		}
	}
	in := true
	for _, l := range lines {
		t := strings.TrimSpace(l)
		low := strings.ToLower(t)
		if t == "" {
			continue
		}
		if strings.Contains(low, "out of scope") || strings.Contains(low, "out-of-scope") || strings.HasPrefix(low, "exclusions") {
			in = false
			continue
		}
		if strings.Contains(low, "in scope") || strings.Contains(low, "in-scope") || strings.HasPrefix(low, "targets") {
			in = true
			continue
		}
		lineIn := in
		if strings.HasPrefix(t, "!") || (strings.HasPrefix(t, "-") && !strings.HasPrefix(t, "- ")) {
			lineIn = false
			t = strings.TrimLeft(t, "!-")
		}
		t = strings.TrimLeft(t, "-*• \t")
		if strings.HasPrefix(t, ".") { // "*.example.com" with the star eaten by the bullet trim
			t = "*" + t
		}
		for _, f := range strings.FieldsFunc(t, func(r rune) bool { return r == ',' || r == ' ' || r == '\t' || r == '|' }) {
			if strings.ContainsAny(f, ".:") {
				out = append(out, classifyScope(f, lineIn))
			}
		}
	}
	return out
}

func walkScopeJSON(v any, out *[]scopeEntry) {
	switch t := v.(type) {
	case []any:
		for _, x := range t {
			walkScopeJSON(x, out)
		}
	case map[string]any:
		if attrs, ok := t["attributes"].(map[string]any); ok { // HackerOne API structured_scopes
			walkScopeJSON(attrs, out)
			return
		}
		for _, key := range []string{"asset_identifier", "identifier", "target", "uri", "name", "endpoint"} {
			if id, ok := t[key].(string); ok && id != "" && strings.ContainsAny(id, ".:") {
				in := true
				if b, ok := t["eligible_for_submission"].(bool); ok {
					in = b
				}
				if b, ok := t["in_scope"].(bool); ok {
					in = b
				}
				*out = append(*out, classifyScope(id, in))
				return
			}
		}
		for k, x := range t {
			lk := strings.ToLower(k)
			if lk == "out_of_scope" || lk == "outofscope" || lk == "out-of-scope" {
				var sub []scopeEntry
				walkScopeJSON(x, &sub)
				for i := range sub {
					sub[i].InScope = false
				}
				*out = append(*out, sub...)
				continue
			}
			walkScopeJSON(x, out)
		}
	}
}

func (s *Server) importScopeAPI(w http.ResponseWriter, r *http.Request) {
	t, ok := s.m.Task(r.PathValue("id"))
	if !ok {
		writeErr(w, 404, "task not found")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	var req struct {
		Text   string `json:"text"`
		DryRun bool   `json:"dry_run"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, 400, "invalid JSON")
		return
	}
	entries := parseProgramScope(req.Text)
	// dedupe by in/kind/value
	seen := map[string]bool{}
	uniq := entries[:0]
	for _, e := range entries {
		k := fmt.Sprintf("%v|%s|%s", e.InScope, e.Kind, e.Value)
		if seen[k] {
			continue
		}
		seen[k] = true
		uniq = append(uniq, e)
	}
	entries = uniq
	if req.DryRun {
		writeJSON(w, 200, map[string]any{"entries": entries})
		return
	}
	as := s.m.Assets()
	taskID, _ := strconv.ParseInt(t.ID, 10, 64)
	added, excluded, failed := 0, 0, []string{}
	for _, e := range entries {
		if e.Skip != "" {
			continue
		}
		if e.InScope {
			if as == nil {
				failed = append(failed, e.Raw+": asset store is not enabled")
				continue
			}
			if _, err := as.AddAgentScope(taskID, e.Kind, e.Value, "imported from program scope", "manual"); err != nil {
				failed = append(failed, e.Raw+": "+err.Error())
				continue
			}
			added++
		} else {
			if _, err := t.Store.AddConstraint("deny", "Out of scope (program rules): do not test "+e.Value+" or anything under it", "human"); err != nil {
				failed = append(failed, e.Raw+": "+err.Error())
				continue
			}
			excluded++
		}
	}
	writeJSON(w, 200, map[string]any{"added": added, "excluded": excluded, "failed": failed, "entries": entries})
}

// ── HTTP API: submission export + CVSS ───────────────────────────────────────

func (s *Server) findingCVSSAPI(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		writeErr(w, 400, "invalid finding id")
		return
	}
	if r.Method == http.MethodPut {
		var req struct {
			Vector string `json:"vector"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeErr(w, 400, "invalid JSON")
			return
		}
		vec := strings.TrimSpace(req.Vector)
		score := 0.0
		if vec != "" {
			sc, sev, err := cvss31Score(vec)
			if err != nil {
				writeErr(w, 400, err.Error())
				return
			}
			score = sc
			_ = sev
		}
		if err := s.m.pg.SetFindingCVSS(r.Context(), id, vec, score); err != nil {
			writeErr(w, 500, err.Error())
			return
		}
	}
	vec, score, err := s.m.pg.GetFindingCVSS(r.Context(), id)
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	sev := ""
	if vec != "" {
		_, sev, _ = cvss31Score(vec)
	}
	writeJSON(w, 200, map[string]any{"vector": vec, "score": score, "severity": sev})
}

func (s *Server) findingSubmissionAPI(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		writeErr(w, 400, "invalid finding id")
		return
	}
	f, err := s.m.pg.GetFinding(id)
	if err != nil || f == nil {
		writeErr(w, 404, "finding not found")
		return
	}
	platform := strings.ToLower(nz(r.URL.Query().Get("platform"), "hackerone"))
	vec, score, _ := s.m.pg.GetFindingCVSS(r.Context(), id)
	var bindings []db.FindingTrafficBinding
	if tr, err := s.m.pg.GetFindingTraffic(r.Context(), id); err == nil && tr != nil {
		bindings = tr.Bindings
	}
	exploit, _ := s.m.pg.GetFindingExploit(r.Context(), id)
	var assets []string
	if len(f.AssetIDs) > 0 {
		assets, _ = s.m.pg.NotificationAssetNames(r.Context(), f.AssetIDs)
	}
	title, body := buildSubmission(platform, f, vec, score, bindings, exploit, assets)
	sev := f.Severity
	if vec != "" {
		_, sev, _ = cvss31Score(vec)
	}
	writeJSON(w, 200, map[string]any{"platform": platform, "title": title, "severity": sev, "cvss_vector": vec, "cvss_score": score, "body": body, "asset": strings.Join(assets, ", ")})
}

func buildSubmission(platform string, f *db.DBFinding, vec string, score float64, bindings []db.FindingTrafficBinding, ex *db.FindingExploit, assets []string) (string, string) {
	title := nz(f.Name, f.VulnClass)
	if len(assets) > 0 && !strings.Contains(strings.ToLower(title), strings.ToLower(assets[0])) {
		title += " on " + assets[0]
	}
	var b strings.Builder
	h := func(s string) { fmt.Fprintf(&b, "## %s\n\n", s) }
	summary := strings.TrimSpace(f.Summary)
	report := strings.TrimSpace(f.Report)
	steps := ""
	if ex != nil && strings.TrimSpace(ex.Steps) != "" {
		steps = strings.TrimSpace(ex.Steps)
	}
	poc := ""
	if ex != nil && strings.TrimSpace(ex.Script) != "" {
		fence := "```"
		for strings.Contains(ex.Script, fence) {
			fence += "`"
		}
		poc = fmt.Sprintf("%s%s\n%s\n%s", fence, ex.Language, strings.TrimSpace(ex.Script), fence)
	}
	requests := ""
	if len(bindings) > 0 {
		var rb strings.Builder
		for i, bd := range bindings {
			fmt.Fprintf(&rb, "%d. `%s %s` → HTTP %d", i+1, bd.Snapshot.Method, strings.ReplaceAll(bd.Snapshot.URL, "`", "%60"), bd.Snapshot.Status)
			if bd.Note != "" {
				rb.WriteString(" — " + notify.OneLine(bd.Note, 200))
			}
			rb.WriteString("\n")
			if bd.Snapshot.ReqHead != "" {
				fmt.Fprintf(&rb, "\n```http\n%s\n```\n\n", strings.TrimSpace(bd.Snapshot.ReqHead))
			}
		}
		requests = rb.String()
	}
	evidence := strings.TrimSpace(f.Evidence)
	sevLine := nz(f.Severity, "unrated")
	if vec != "" {
		sevLine = fmt.Sprintf("%.1f (%s) — `%s`", score, cvssRating(score), vec)
	}

	switch platform {
	case "bugcrowd":
		h("Description")
		b.WriteString(nz(summary, "_Describe the vulnerability._") + "\n\n")
		if len(assets) > 0 {
			fmt.Fprintf(&b, "**Target:** %s\n\n", strings.Join(assets, ", "))
		}
		fmt.Fprintf(&b, "**Vulnerability type:** %s  \n**Severity:** %s\n\n", nz(f.VulnClass, "-"), sevLine)
		h("Proof of Concept")
		if steps != "" {
			b.WriteString(steps + "\n\n")
		} else if report != "" {
			b.WriteString(report + "\n\n")
		}
		if requests != "" {
			b.WriteString("**HTTP requests:**\n\n" + requests + "\n")
		}
		if poc != "" {
			b.WriteString("**PoC script:**\n\n" + poc + "\n\n")
		}
		if evidence != "" {
			b.WriteString("**Evidence:**\n\n```\n" + evidence + "\n```\n\n")
		}
		h("Impact")
		b.WriteString("_Explain what an attacker gains (data exposed, accounts affected, actions possible)._\n\n")
		h("Remediation")
		b.WriteString("_Suggested fix._\n")
	default: // hackerone / generic
		h("Summary")
		b.WriteString(nz(summary, "_Describe the vulnerability._") + "\n\n")
		if len(assets) > 0 {
			fmt.Fprintf(&b, "**Asset:** %s  \n", strings.Join(assets, ", "))
		}
		fmt.Fprintf(&b, "**Weakness:** %s  \n**Severity:** %s\n\n", nz(f.VulnClass, "-"), sevLine)
		h("Steps To Reproduce")
		if steps != "" {
			b.WriteString(steps + "\n\n")
		} else if report != "" {
			b.WriteString(report + "\n\n")
		} else {
			b.WriteString("1. \n2. \n3. \n\n")
		}
		if requests != "" {
			b.WriteString(requests + "\n")
		}
		if poc != "" {
			b.WriteString("**PoC:**\n\n" + poc + "\n\n")
		}
		h("Supporting Material/References")
		if evidence != "" {
			b.WriteString("```\n" + evidence + "\n```\n\n")
		} else {
			b.WriteString("- \n\n")
		}
		h("Impact")
		b.WriteString("_Explain what an attacker gains (data exposed, accounts affected, actions possible)._\n")
	}
	return title, b.String()
}

// cvss31Score computes a CVSS 3.1 base score from a vector string.
func cvss31Score(vector string) (float64, string, error) {
	v := strings.TrimPrefix(strings.TrimSpace(vector), "CVSS:3.1/")
	v = strings.TrimPrefix(v, "CVSS:3.0/")
	m := map[string]string{}
	for _, part := range strings.Split(v, "/") {
		k, val, ok := strings.Cut(part, ":")
		if ok {
			m[k] = val
		}
	}
	weights := map[string]map[string]float64{
		"AV": {"N": 0.85, "A": 0.62, "L": 0.55, "P": 0.2},
		"AC": {"L": 0.77, "H": 0.44},
		"UI": {"N": 0.85, "R": 0.62},
		"C":  {"H": 0.56, "L": 0.22, "N": 0},
		"I":  {"H": 0.56, "L": 0.22, "N": 0},
		"A":  {"H": 0.56, "L": 0.22, "N": 0},
	}
	get := func(k string) (float64, error) {
		x, ok := weights[k][m[k]]
		if !ok {
			return 0, fmt.Errorf("invalid or missing CVSS metric %s", k)
		}
		return x, nil
	}
	scope := m["S"]
	if scope != "U" && scope != "C" {
		return 0, "", errors.New("invalid or missing CVSS metric S")
	}
	pr := map[string]float64{"N": 0.85, "L": 0.62, "H": 0.27}
	if scope == "C" {
		pr = map[string]float64{"N": 0.85, "L": 0.68, "H": 0.5}
	}
	prv, ok := pr[m["PR"]]
	if !ok {
		return 0, "", errors.New("invalid or missing CVSS metric PR")
	}
	var vals [6]float64
	for i, k := range []string{"AV", "AC", "UI", "C", "I", "A"} {
		x, err := get(k)
		if err != nil {
			return 0, "", err
		}
		vals[i] = x
	}
	iss := 1 - (1-vals[3])*(1-vals[4])*(1-vals[5])
	var impact float64
	if scope == "U" {
		impact = 6.42 * iss
	} else {
		impact = 7.52*(iss-0.029) - 3.25*pow15(iss-0.02)
	}
	expl := 8.22 * vals[0] * vals[1] * prv * vals[2]
	var base float64
	switch {
	case impact <= 0:
		base = 0
	case scope == "U":
		base = roundup(minf(impact+expl, 10))
	default:
		base = roundup(minf(1.08*(impact+expl), 10))
	}
	return base, cvssRating(base), nil
}

func pow15(x float64) float64 {
	r := 1.0
	for i := 0; i < 15; i++ {
		r *= x
	}
	return r
}

func minf(a, b float64) float64 {
	if a < b {
		return a
	}
	return b
}

// roundup is the CVSS 3.1 Roundup function.
func roundup(x float64) float64 {
	i := int64(x*100000 + 0.5)
	if i%10000 == 0 {
		return float64(i) / 100000
	}
	return float64(i/10000+1) / 10
}

func cvssRating(score float64) string {
	switch {
	case score == 0:
		return "none"
	case score < 4:
		return "low"
	case score < 7:
		return "medium"
	case score < 9:
		return "high"
	}
	return "critical"
}
