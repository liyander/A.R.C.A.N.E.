package server

import (
	"context"
	"crypto/sha256"
	"crypto/tls"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/Autumn-27/artex/agent"
	"github.com/Autumn-27/artex/db"
	"github.com/Autumn-27/artex/intercept"
	actool "github.com/Autumn-27/norma/tool"
)

// Agent power features:
//   - test accounts per task (list_test_accounts / set_account_session),
//   - two-account access testing (compare_access) for IDOR / broken access control,
//   - playbooks distilled from proven findings (find_playbooks / save_playbook),
//   - a per-task token budget that pauses the task, and a stop-all switch.

// toolTaskID resolves the task a tool call runs in: the run attribution first,
// then the intercept task id the engine attaches to every call.
func toolTaskID(ctx context.Context) int64 {
	if ri := agent.RunInfoFrom(ctx); ri.TaskID > 0 {
		return ri.TaskID
	}
	id, _ := strconv.ParseInt(intercept.TaskIDFromContext(ctx), 10, 64)
	return id
}

// agentPowerTools are host tools; per-agent binding comes from the tools table.
func (s *Server) agentPowerTools() []actool.CoreTool {
	return []actool.CoreTool{
		s.toolListTestAccounts(),
		s.toolSetAccountSession(),
		s.toolCompareAccess(),
		s.toolFindPlaybooks(),
		s.toolSavePlaybook(),
	}
}

var agentPowerBindings = map[string][]string{
	"list_test_accounts":  {"worker", "planner", "mainagent"},
	"set_account_session": {"worker", "mainagent"},
	"compare_access":      {"worker", "mainagent"},
	"find_playbooks":      {"worker", "planner", "mainagent"},
	"save_playbook":       {"worker", "planner", "mainagent"},
}

// seedAgentPowerTools registers the tools in the tools table (first insert only,
// so later binding edits on the Tools page survive restarts).
func (s *Server) seedAgentPowerTools() {
	for _, t := range s.agentPowerTools() {
		schema, _ := json.Marshal(t.InputSchema())
		agents, _ := json.Marshal(agentPowerBindings[t.Name()])
		if err := s.m.pg.SeedTool(t.Name(), t.Description(), schema, agents); err != nil {
			log.Printf("[agent-power] seed %s: %v", t.Name(), err)
		}
	}
}

// ── test accounts ────────────────────────────────────────────────────────────

func (s *Server) toolListTestAccounts() actool.CoreTool {
	return roTool("list_test_accounts",
		"List the test accounts the operator provided for this task: label, role, username, password, login URL, saved session headers (Cookie / Authorization / API keys) and notes. "+
			"Call this BEFORE testing anything behind a login, and before access-control tests. Use these accounts instead of registering new ones. "+
			"After logging in with an account, store the session with set_account_session so other workers and compare_access can reuse it.",
		objSchema(map[string]any{}),
		func(ctx context.Context, _ json.RawMessage) (actool.Result, error) {
			taskID := toolTaskID(ctx)
			if taskID <= 0 {
				return actool.Errorf("list_test_accounts only works inside a task"), nil
			}
			accounts, err := s.m.pg.ListTaskAccounts(ctx, taskID)
			if err != nil {
				return actool.Errorf(err.Error()), nil
			}
			if len(accounts) == 0 {
				return actool.Text("No test accounts are configured for this task. Test unauthenticated surfaces, or note in a fact that authenticated testing needs accounts (the operator adds them on the task's Accounts tab)."), nil
			}
			out := make([]map[string]any, 0, len(accounts))
			for _, a := range accounts {
				out = append(out, map[string]any{
					"label": a.Label, "role": a.Role, "username": a.Username, "password": a.Password,
					"login_url": a.LoginURL, "session_headers": a.Headers, "notes": a.Notes,
					"has_session": len(a.Headers) > 0,
				})
			}
			return jsonResult(map[string]any{"accounts": out})
		})
}

func (s *Server) toolSetAccountSession() actool.CoreTool {
	return wrTool("set_account_session",
		"Save the session material of a test account after you logged in with it (e.g. Cookie: session=..., Authorization: Bearer ...). "+
			"The headers are merged into the account (an empty value removes that header) and are then attached automatically by compare_access. "+
			"Only store headers for accounts returned by list_test_accounts.",
		objSchema(map[string]any{
			"label":   strParam("Account label, exactly as list_test_accounts returns it"),
			"headers": map[string]any{"type": "object", "description": "Header name → value, e.g. {\"Cookie\": \"sid=abc\"} or {\"Authorization\": \"Bearer ...\"}", "additionalProperties": map[string]any{"type": "string"}},
		}, "label", "headers"),
		func(ctx context.Context, in json.RawMessage) (actool.Result, error) {
			var a struct {
				Label   string            `json:"label"`
				Headers map[string]string `json:"headers"`
			}
			if err := json.Unmarshal(in, &a); err != nil {
				return actool.Errorf(err.Error()), nil
			}
			taskID := toolTaskID(ctx)
			if taskID <= 0 {
				return actool.Errorf("set_account_session only works inside a task"), nil
			}
			acc, err := s.accountByLabel(ctx, taskID, a.Label)
			if err != nil {
				return actool.Errorf(err.Error()), nil
			}
			for k, v := range a.Headers {
				k = http.CanonicalHeaderKey(strings.TrimSpace(k))
				if k == "" {
					continue
				}
				if strings.TrimSpace(v) == "" {
					delete(acc.Headers, k)
				} else {
					acc.Headers[k] = v
				}
			}
			acc.Password = "" // keep the stored password
			if err := s.m.pg.SaveTaskAccount(ctx, acc); err != nil {
				return actool.Errorf(err.Error()), nil
			}
			names := make([]string, 0, len(acc.Headers))
			for k := range acc.Headers {
				names = append(names, k)
			}
			sort.Strings(names)
			return actool.Text(fmt.Sprintf("Session saved for %q (headers: %s).", acc.Label, strings.Join(names, ", "))), nil
		})
}

func (s *Server) accountByLabel(ctx context.Context, taskID int64, label string) (*db.TaskAccount, error) {
	accounts, err := s.m.pg.ListTaskAccounts(ctx, taskID)
	if err != nil {
		return nil, err
	}
	var labels []string
	for _, a := range accounts {
		if strings.EqualFold(a.Label, strings.TrimSpace(label)) {
			return a, nil
		}
		labels = append(labels, a.Label)
	}
	if len(labels) == 0 {
		return nil, errors.New("this task has no test accounts")
	}
	return nil, fmt.Errorf("no account labelled %q; known accounts: %s", label, strings.Join(labels, ", "))
}

// ── compare_access ───────────────────────────────────────────────────────────

type accessProbe struct {
	Identity    string  `json:"identity"`
	Status      int     `json:"status"`
	Length      int     `json:"length"`
	ContentType string  `json:"content_type,omitempty"`
	Location    string  `json:"location,omitempty"`
	Title       string  `json:"title,omitempty"`
	BodySHA     string  `json:"body_sha256"`
	Similarity  float64 `json:"similarity_to_owner"`
	Verdict     string  `json:"verdict"`
	Excerpt     string  `json:"excerpt,omitempty"`
	Error       string  `json:"error,omitempty"`
	body        string
}

var titleRe = regexp.MustCompile(`(?is)<title[^>]*>(.*?)</title>`)

func (s *Server) toolCompareAccess() actool.CoreTool {
	return wrTool("compare_access",
		"Access-control test: send the SAME HTTP request as several identities (test accounts and, by default, an anonymous user) and compare the responses. "+
			"Use it for IDOR / broken object-level authorization / privilege escalation: take a request that returns data belonging to the owner account, "+
			"then see whether another account or no account receives the same data. Session headers saved on each account are attached automatically; "+
			"any Cookie/Authorization in `headers` is replaced per identity. Results include status, size, similarity to the owner's response and a verdict hint. "+
			"A verdict of SAME_AS_OWNER is a strong lead, not proof: confirm the data really belongs to the owner before report_finding.",
		objSchema(map[string]any{
			"method":            strParam("HTTP method (default GET)"),
			"url":               strParam("Full URL of the request (must be in scope)"),
			"headers":           map[string]any{"type": "object", "description": "Extra headers sent with every identity (no auth headers needed)", "additionalProperties": map[string]any{"type": "string"}},
			"body":              strParam("Request body (optional)"),
			"owner":             strParam("Label of the account that owns the resource; its response is the baseline"),
			"accounts":          map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": "Account labels to compare (default: all accounts of the task)"},
			"include_anonymous": map[string]any{"type": "boolean", "description": "Also send the request with no credentials (default true)"},
		}, "url", "owner"),
		func(ctx context.Context, in json.RawMessage) (actool.Result, error) {
			var a struct {
				Method           string            `json:"method"`
				URL              string            `json:"url"`
				Headers          map[string]string `json:"headers"`
				Body             string            `json:"body"`
				Owner            string            `json:"owner"`
				Accounts         []string          `json:"accounts"`
				IncludeAnonymous *bool             `json:"include_anonymous"`
			}
			if err := json.Unmarshal(in, &a); err != nil {
				return actool.Errorf(err.Error()), nil
			}
			taskID := toolTaskID(ctx)
			if taskID <= 0 {
				return actool.Errorf("compare_access only works inside a task"), nil
			}
			u, err := url.Parse(strings.TrimSpace(a.URL))
			if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
				return actool.Errorf("url must be an absolute http(s) URL"), nil
			}
			method := strings.ToUpper(strings.TrimSpace(a.Method))
			if method == "" {
				method = http.MethodGet
			}
			owner, err := s.accountByLabel(ctx, taskID, a.Owner)
			if err != nil {
				return actool.Errorf(err.Error()), nil
			}
			ids := []*db.TaskAccount{owner}
			all, _ := s.m.pg.ListTaskAccounts(ctx, taskID)
			want := map[string]bool{}
			for _, l := range a.Accounts {
				want[strings.ToLower(strings.TrimSpace(l))] = true
			}
			for _, acc := range all {
				if acc.ID == owner.ID {
					continue
				}
				if len(want) == 0 || want[strings.ToLower(acc.Label)] {
					ids = append(ids, acc)
				}
			}
			anon := a.IncludeAnonymous == nil || *a.IncludeAnonymous
			if anon {
				ids = append(ids, nil)
			}
			if len(ids) < 2 {
				return actool.Errorf("nothing to compare: add another account or keep include_anonymous on"), nil
			}

			client := s.accessClient()
			results := make([]*accessProbe, 0, len(ids))
			for _, acc := range ids {
				results = append(results, s.probeAs(ctx, client, method, u.String(), a.Headers, a.Body, acc))
			}
			base := results[0]
			base.Verdict = "BASELINE"
			if base.Error != "" || base.Status == 0 {
				base.Verdict = "BASELINE_FAILED"
			}
			leads := 0
			for _, p := range results[1:] {
				p.Similarity = similarity(base.body, p.body)
				p.Verdict = accessVerdict(base, p)
				if p.Verdict == "SAME_AS_OWNER" {
					leads++
				}
			}
			summary := "No identity received the owner's response."
			switch {
			case base.Verdict == "BASELINE_FAILED":
				summary = "The owner's request itself failed; check the owner's session (list_test_accounts / set_account_session) and the URL."
			case base.Status == 401 || base.Status == 403 || isLoginRedirect(base):
				summary = "The owner was denied too: the owner's session is missing or expired. Log in as the owner and call set_account_session first."
			case leads > 0:
				summary = fmt.Sprintf("%d identit%s received a response that matches the owner's. Likely broken access control: confirm the data belongs to %q, then report_finding with this comparison as evidence.", leads, map[bool]string{true: "y", false: "ies"}[leads == 1], owner.Label)
			}
			out := map[string]any{"method": method, "url": u.String(), "owner": owner.Label, "summary": summary, "results": results}
			return jsonResult(out)
		})
}

func (s *Server) accessClient() *http.Client {
	tr := &http.Transport{
		TLSClientConfig:       &tls.Config{InsecureSkipVerify: true}, //nolint:gosec // test targets often use self-signed certs; recorded via the MITM when capture is on
		ResponseHeaderTimeout: 20 * time.Second,
	}
	if addr := s.m.ProxyAddr(); addr != "" {
		if !strings.Contains(addr, "://") {
			addr = "http://" + addr
		}
		if pu, err := url.Parse(addr); err == nil {
			tr.Proxy = http.ProxyURL(pu)
		}
	}
	return &http.Client{
		Transport: tr,
		Timeout:   30 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse // a redirect to the login page is itself the answer
		},
	}
}

func (s *Server) probeAs(ctx context.Context, client *http.Client, method, target string, headers map[string]string, body string, acc *db.TaskAccount) *accessProbe {
	p := &accessProbe{Identity: "anonymous"}
	if acc != nil {
		p.Identity = acc.Label
	}
	var rd io.Reader
	if body != "" {
		rd = strings.NewReader(body)
	}
	req, err := http.NewRequestWithContext(ctx, method, target, rd)
	if err != nil {
		p.Error = err.Error()
		return p
	}
	for k, v := range headers {
		switch strings.ToLower(k) {
		case "cookie", "authorization":
			continue // auth comes from the identity only
		}
		req.Header.Set(k, v)
	}
	if req.Header.Get("User-Agent") == "" {
		req.Header.Set("User-Agent", "Mozilla/5.0 (ARCANE access check)")
	}
	if acc != nil {
		for k, v := range acc.Headers {
			req.Header.Set(k, v)
		}
	}
	resp, err := client.Do(req)
	if err != nil {
		p.Error = err.Error()
		return p
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 512<<10))
	p.Status = resp.StatusCode
	p.Length = len(raw)
	p.ContentType = resp.Header.Get("Content-Type")
	p.Location = resp.Header.Get("Location")
	sum := sha256.Sum256(raw)
	p.BodySHA = hex.EncodeToString(sum[:8])
	p.body = string(raw)
	if m := titleRe.FindStringSubmatch(p.body); len(m) == 2 {
		p.Title = strings.TrimSpace(m[1])
	}
	ex := strings.Join(strings.Fields(p.body), " ")
	if len(ex) > 400 {
		ex = ex[:400] + "…"
	}
	p.Excerpt = ex
	return p
}

func isLoginRedirect(p *accessProbe) bool {
	if p.Status < 300 || p.Status >= 400 {
		return false
	}
	l := strings.ToLower(p.Location)
	return strings.Contains(l, "login") || strings.Contains(l, "signin") || strings.Contains(l, "sign-in") || strings.Contains(l, "auth")
}

func accessVerdict(base, p *accessProbe) string {
	switch {
	case p.Error != "":
		return "ERROR"
	case p.Status == 401 || p.Status == 403 || isLoginRedirect(p):
		return "DENIED"
	case p.Status >= 400:
		return "ERROR_STATUS"
	case base.Status >= 200 && base.Status < 300 && p.Status == base.Status && (p.BodySHA == base.BodySHA || p.Similarity >= 0.9):
		return "SAME_AS_OWNER"
	case p.Status >= 200 && p.Status < 300 && p.Similarity >= 0.6:
		return "SIMILAR"
	default:
		return "DIFFERENT"
	}
}

var wordRe = regexp.MustCompile(`[A-Za-z0-9_@.\-]{2,}`)

// similarity is a token-set Jaccard index of two bodies (0..1).
func similarity(a, b string) float64 {
	if a == b {
		return 1
	}
	ta, tb := map[string]bool{}, map[string]bool{}
	for _, w := range wordRe.FindAllString(a, 4000) {
		ta[w] = true
	}
	for _, w := range wordRe.FindAllString(b, 4000) {
		tb[w] = true
	}
	if len(ta) == 0 && len(tb) == 0 {
		return 1
	}
	inter := 0
	for w := range ta {
		if tb[w] {
			inter++
		}
	}
	union := len(ta) + len(tb) - inter
	if union == 0 {
		return 0
	}
	return float64(int(float64(inter)/float64(union)*1000)) / 1000
}

// ── playbooks ────────────────────────────────────────────────────────────────

func (s *Server) toolFindPlaybooks() actool.CoreTool {
	return roTool("find_playbooks",
		"Search the playbook library: techniques that already proved a real vulnerability in earlier tasks, with the exact steps. "+
			"Search by vulnerability class, technology or feature (e.g. \"idor invoice\", \"jwt\", \"wordpress\", \"ssrf webhook\") before planning or testing an area, and reuse what worked.",
		objSchema(map[string]any{
			"query": strParam("Keywords: vulnerability class, technology, endpoint type or feature"),
		}, "query"),
		func(ctx context.Context, in json.RawMessage) (actool.Result, error) {
			var a struct {
				Query string `json:"query"`
			}
			_ = json.Unmarshal(in, &a)
			items, err := s.m.pg.ListPlaybooks(ctx, a.Query, 6)
			if err != nil {
				return actool.Errorf(err.Error()), nil
			}
			if len(items) == 0 {
				return actool.Text("No playbook matches. When you prove a vulnerability with a reusable technique, save it with save_playbook."), nil
			}
			ids := make([]int64, 0, len(items))
			out := make([]map[string]any, 0, len(items))
			for _, p := range items {
				ids = append(ids, p.ID)
				out = append(out, map[string]any{"id": p.ID, "title": p.Title, "vulnclass": p.VulnClass, "tags": p.Tags, "when_to_use": p.WhenToUse, "steps": p.Steps, "times_used": p.Uses})
			}
			s.m.pg.CountPlaybookUses(ctx, ids)
			return jsonResult(map[string]any{"playbooks": out})
		})
}

func (s *Server) toolSavePlaybook() actool.CoreTool {
	return wrTool("save_playbook",
		"Save a technique that PROVED a vulnerability as a reusable playbook, so future tasks try it early. Call after report_finding, only for techniques that worked. "+
			"Write it generically (no target-specific hosts, ids or secrets): when it applies, and numbered steps with the exact requests/commands pattern and what confirms success.",
		objSchema(map[string]any{
			"title":       strParam("Short name, e.g. \"IDOR via sequential invoice ids\""),
			"vulnclass":   strParam("Vulnerability class, e.g. idor, sqli, ssrf, xss, auth-bypass"),
			"tags":        map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": "Technologies / features it applies to"},
			"when_to_use": strParam("Signals that this playbook applies"),
			"steps":       strParam("Markdown: numbered steps, request/command patterns, and the success indicator"),
			"finding_id":  map[string]any{"type": "integer", "description": "The finding this technique proved (optional)"},
		}, "title", "vulnclass", "steps"),
		func(ctx context.Context, in json.RawMessage) (actool.Result, error) {
			var a struct {
				Title     string   `json:"title"`
				VulnClass string   `json:"vulnclass"`
				Tags      []string `json:"tags"`
				WhenToUse string   `json:"when_to_use"`
				Steps     string   `json:"steps"`
				FindingID int64    `json:"finding_id"`
			}
			if err := json.Unmarshal(in, &a); err != nil {
				return actool.Errorf(err.Error()), nil
			}
			p := &db.Playbook{Title: a.Title, VulnClass: strings.ToLower(strings.TrimSpace(a.VulnClass)), Tags: a.Tags, WhenToUse: a.WhenToUse, Steps: a.Steps, CreatedBy: "agent"}
			if ri := agent.RunInfoFrom(ctx); ri.IntentID > 0 {
				p.CreatedBy = fmt.Sprintf("worker (intent #%d)", ri.IntentID)
			}
			if a.FindingID > 0 {
				id := a.FindingID
				p.SourceFindingID = &id
			}
			if t := toolTaskID(ctx); t > 0 {
				p.SourceTaskID = &t
			}
			if err := s.m.pg.SavePlaybook(ctx, p); err != nil {
				return actool.Errorf(err.Error()), nil
			}
			return actool.Text(fmt.Sprintf("Playbook #%d saved: %s", p.ID, p.Title)), nil
		})
}

// ── budget watcher ───────────────────────────────────────────────────────────

// runBudgetWatcher pauses running tasks whose metered token spend reached their budget.
func (s *Server) runBudgetWatcher(ctx context.Context) {
	tick := time.NewTicker(20 * time.Second)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
		budgets, err := s.m.pg.ArmedTaskBudgets(ctx)
		if err != nil {
			continue
		}
		for _, b := range budgets {
			t, ok := s.m.Task(strconv.FormatInt(b.TaskID, 10))
			if !ok {
				continue
			}
			st := t.lifecycleSnapshot()
			if st.Paused || isTerminalStatus(st.Status) {
				continue
			}
			used, err := s.m.pg.TaskTokensUsed(ctx, b.TaskID)
			if err != nil || used < b.TokenBudget {
				continue
			}
			if _, err := s.applyTaskControlWithCause(t, "pause", agent.AbortPausedByBudget); err != nil {
				log.Printf("[budget] task #%d pause: %v", b.TaskID, err)
				continue
			}
			_ = s.m.pg.MarkTaskBudgetTripped(ctx, b.TaskID, used)
			s.engine.emitActivity(t, db.Activity{Worker: "system", Kind: "budget_reached",
				Summary: fmt.Sprintf("Token budget reached: %s of %s tokens used. Task paused; raise the budget to continue.", humanTokens(used), humanTokens(b.TokenBudget))})
			s.alertOperator(fmt.Sprintf("Task #%d paused: token budget reached", b.TaskID), fmt.Sprintf("%s of %s tokens used. Raise the budget on the task's Steer & budget tab to continue.", humanTokens(used), humanTokens(b.TokenBudget)), "medium", fmt.Sprintf("/function/tasks/detail?id=%d", b.TaskID))
			log.Printf("[budget] task #%d paused at %d/%d tokens", b.TaskID, used, b.TokenBudget)
		}
	}
}

func humanTokens(n int64) string {
	switch {
	case n >= 1_000_000:
		return strconv.FormatFloat(float64(n)/1_000_000, 'f', 1, 64) + "M"
	case n >= 1_000:
		return strconv.FormatFloat(float64(n)/1_000, 'f', 1, 64) + "k"
	}
	return strconv.FormatInt(n, 10)
}

// ── HTTP API ─────────────────────────────────────────────────────────────────

func (s *Server) taskIDParam(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		writeErr(w, 400, "invalid task id")
		return 0, false
	}
	if s.m.ResolveTask(strconv.FormatInt(id, 10)) == nil {
		writeErr(w, 404, "task not found")
		return 0, false
	}
	return id, true
}

// accountView hides the stored password; the UI only learns whether one is set.
func accountView(a *db.TaskAccount) map[string]any {
	return map[string]any{
		"id": a.ID, "task_id": a.TaskID, "label": a.Label, "role": a.Role, "username": a.Username,
		"has_password": a.Password != "", "login_url": a.LoginURL, "headers": a.Headers, "notes": a.Notes,
		"updated_at": a.UpdatedAt,
	}
}

func (s *Server) listAccountsAPI(w http.ResponseWriter, r *http.Request) {
	taskID, ok := s.taskIDParam(w, r)
	if !ok {
		return
	}
	items, err := s.m.pg.ListTaskAccounts(r.Context(), taskID)
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	out := make([]map[string]any, 0, len(items))
	for _, a := range items {
		out = append(out, accountView(a))
	}
	writeJSON(w, 200, map[string]any{"accounts": out})
}

func (s *Server) saveAccountAPI(w http.ResponseWriter, r *http.Request) {
	taskID, ok := s.taskIDParam(w, r)
	if !ok {
		return
	}
	var in db.TaskAccount
	r.Body = http.MaxBytesReader(w, r.Body, 64<<10)
	if err := decode(r, &in); err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	in.TaskID = taskID
	in.ID = 0
	if aid := r.PathValue("aid"); aid != "" {
		id, err := strconv.ParseInt(aid, 10, 64)
		if err != nil || id <= 0 {
			writeErr(w, 400, "invalid account id")
			return
		}
		in.ID = id
	}
	clean := map[string]string{}
	for k, v := range in.Headers {
		k = http.CanonicalHeaderKey(strings.TrimSpace(k))
		if k != "" && strings.TrimSpace(v) != "" {
			clean[k] = v
		}
	}
	in.Headers = clean
	if err := s.m.pg.SaveTaskAccount(r.Context(), &in); err != nil {
		switch {
		case errors.Is(err, db.ErrAccountLabelTaken):
			writeErr(w, 409, err.Error())
		case errors.Is(err, sql.ErrNoRows):
			writeErr(w, 404, "account not found")
		default:
			writeErr(w, 400, err.Error())
		}
		return
	}
	saved, err := s.m.pg.GetTaskAccount(r.Context(), taskID, in.ID)
	if err != nil || saved == nil {
		writeErr(w, 500, "account saved but could not be read back")
		return
	}
	writeJSON(w, 200, accountView(saved))
}

func (s *Server) deleteAccountAPI(w http.ResponseWriter, r *http.Request) {
	taskID, ok := s.taskIDParam(w, r)
	if !ok {
		return
	}
	id, err := strconv.ParseInt(r.PathValue("aid"), 10, 64)
	if err != nil || id <= 0 {
		writeErr(w, 400, "invalid account id")
		return
	}
	if err := s.m.pg.DeleteTaskAccount(r.Context(), taskID, id); err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	writeJSON(w, 200, map[string]any{"deleted": true})
}

func (s *Server) budgetAPI(w http.ResponseWriter, r *http.Request) {
	taskID, ok := s.taskIDParam(w, r)
	if !ok {
		return
	}
	if r.Method == http.MethodPut {
		var in struct {
			TokenBudget int64 `json:"token_budget"`
		}
		r.Body = http.MaxBytesReader(w, r.Body, 4<<10)
		if err := decode(r, &in); err != nil {
			writeErr(w, 400, err.Error())
			return
		}
		if err := s.m.pg.SetTaskBudget(r.Context(), taskID, in.TokenBudget); err != nil {
			writeErr(w, 500, err.Error())
			return
		}
	}
	b, err := s.m.pg.GetTaskBudget(r.Context(), taskID)
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	used, err := s.m.pg.TaskTokensUsed(r.Context(), taskID)
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	findings, _ := s.m.pg.TaskFindingCount(r.Context(), taskID)
	perFinding := int64(0)
	if findings > 0 {
		perFinding = used / int64(findings)
	}
	writeJSON(w, 200, map[string]any{"task_id": taskID, "token_budget": b.TokenBudget, "tokens_used": used, "tripped_at": b.TrippedAt, "findings": findings, "tokens_per_finding": perFinding})
}

// stopAllAPI is the kill switch: pause every task that is currently running or queued.
func (s *Server) stopAllAPI(w http.ResponseWriter, r *http.Request) {
	var paused []string
	var failed []string
	for _, t := range s.m.List() {
		st := t.lifecycleSnapshot()
		if st.Paused || isTerminalStatus(st.Status) {
			continue
		}
		if _, err := s.applyTaskControl(t, "pause"); err != nil {
			failed = append(failed, t.ID+": "+err.Error())
			continue
		}
		paused = append(paused, t.ID)
	}
	log.Printf("[task] stop-all: paused %d task(s)", len(paused))
	writeJSON(w, 200, map[string]any{"paused": paused, "failed": failed})
}

func (s *Server) listPlaybooksAPI(w http.ResponseWriter, r *http.Request) {
	items, err := s.m.pg.ListPlaybooks(r.Context(), r.URL.Query().Get("q"), 200)
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	writeJSON(w, 200, map[string]any{"playbooks": items})
}

func (s *Server) savePlaybookAPI(w http.ResponseWriter, r *http.Request) {
	var in db.Playbook
	r.Body = http.MaxBytesReader(w, r.Body, 256<<10)
	if err := decode(r, &in); err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	in.ID = 0
	if pid := r.PathValue("id"); pid != "" {
		id, err := strconv.ParseInt(pid, 10, 64)
		if err != nil || id <= 0 {
			writeErr(w, 400, "invalid playbook id")
			return
		}
		in.ID = id
	} else {
		in.CreatedBy = "operator"
	}
	in.VulnClass = strings.ToLower(strings.TrimSpace(in.VulnClass))
	if err := s.m.pg.SavePlaybook(r.Context(), &in); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			writeErr(w, 404, "playbook not found")
			return
		}
		writeErr(w, 400, err.Error())
		return
	}
	p, _ := s.m.pg.GetPlaybook(r.Context(), in.ID)
	writeJSON(w, 200, p)
}

func (s *Server) deletePlaybookAPI(w http.ResponseWriter, r *http.Request) {
	id, ok := pathInt(r, "id")
	if !ok || id <= 0 {
		writeErr(w, 400, "invalid playbook id")
		return
	}
	if err := s.m.pg.DeletePlaybook(r.Context(), id); err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	writeJSON(w, 200, map[string]any{"deleted": true})
}

// playbookFromFindingAPI drafts a playbook from a finding (returns the existing one
// when the finding already has a playbook). The operator edits it afterwards.
func (s *Server) playbookFromFindingAPI(w http.ResponseWriter, r *http.Request) {
	id, ok := pathInt(r, "id")
	if !ok || id <= 0 {
		writeErr(w, 400, "invalid finding id")
		return
	}
	if existing, err := s.m.pg.PlaybookForFinding(r.Context(), id); err == nil && existing != nil {
		writeJSON(w, 200, map[string]any{"playbook": existing, "created": false})
		return
	}
	f, err := s.m.pg.GetFinding(id)
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	if f == nil {
		writeErr(w, 404, "finding not found")
		return
	}
	title := strings.TrimSpace(f.Name)
	if title == "" {
		title = f.VulnClass
	}
	var steps strings.Builder
	steps.WriteString("## What was proven\n\n")
	steps.WriteString(strings.TrimSpace(f.Summary))
	steps.WriteString("\n\n## How it was proven\n\n")
	if ev := strings.TrimSpace(f.Evidence); ev != "" {
		steps.WriteString(ev)
	} else {
		steps.WriteString("1. \n2. \n3. ")
	}
	if rep := strings.TrimSpace(f.Report); rep != "" {
		if len(rep) > 6000 {
			rep = rep[:6000] + "\n…"
		}
		steps.WriteString("\n\n## Report notes\n\n")
		steps.WriteString(rep)
	}
	steps.WriteString("\n\n## Success indicator\n\nDescribe what in the response confirms the issue.\n")
	p := &db.Playbook{
		Title:           title,
		VulnClass:       strings.ToLower(strings.TrimSpace(f.VulnClass)),
		Tags:            []string{},
		WhenToUse:       "Targets showing the same pattern as finding #" + strconv.FormatInt(f.ID, 10) + ".",
		Steps:           steps.String(),
		SourceFindingID: &f.ID,
		SourceTaskID:    f.TaskID,
		CreatedBy:       "operator",
	}
	if err := s.m.pg.SavePlaybook(r.Context(), p); err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	writeJSON(w, 200, map[string]any{"playbook": p, "created": true})
}
