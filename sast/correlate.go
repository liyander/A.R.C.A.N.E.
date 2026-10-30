package sast

import (
	"net/url"
	"regexp"
	"strings"
)

// Runtime is the minimal view of a DAST finding the engine needs.
type Runtime struct {
	ID        int64
	VulnClass string
	Name      string
	Summary   string
	Evidence  string
}

// Match is a scored candidate link between a static and a runtime finding.
type Match struct {
	FindingID int64    `json:"finding_id"`
	Score     int      `json:"score"`
	Reasons   []string `json:"reasons"`
}

// MinSuggestScore is the lowest score at which a candidate is stored.
const MinSuggestScore = 50

// cweKeywords maps a CWE to words that appear in runtime finding classes/titles.
var cweKeywords = map[string][]string{
	"CWE-89":  {"sql injection", "sqli", "injection"},
	"CWE-79":  {"xss", "cross-site scripting", "cross site scripting"},
	"CWE-78":  {"command injection", "os command", "rce", "remote code", "command execution"},
	"CWE-77":  {"command injection", "rce", "remote code"},
	"CWE-94":  {"code injection", "rce", "remote code", "eval"},
	"CWE-22":  {"path traversal", "directory traversal", "lfi", "file inclusion", "arbitrary file"},
	"CWE-918": {"ssrf", "server-side request forgery"},
	"CWE-502": {"deserialization", "deserialisation", "rce"},
	"CWE-611": {"xxe", "xml external entity"},
	"CWE-601": {"open redirect", "redirect"},
	"CWE-352": {"csrf", "cross-site request forgery"},
	"CWE-639": {"idor", "insecure direct object", "authorization bypass", "broken access control"},
	"CWE-862": {"missing authorization", "broken access control", "authorization bypass", "idor"},
	"CWE-287": {"authentication bypass", "broken authentication", "default credential", "weak credential"},
	"CWE-798": {"hard-coded", "hardcoded", "default credential", "credential"},
	"CWE-200": {"information disclosure", "info leak", "sensitive data", "stack trace"},
	"CWE-209": {"stack trace", "error message", "information disclosure"},
	"CWE-327": {"weak crypto", "weak key", "jwt"},
	"CWE-321": {"jwt", "weak key", "hard-coded"},
}

var pathRe = regexp.MustCompile(`/[A-Za-z0-9_\-./{}:]+`)

// RoutePaths extracts URL paths mentioned in free text (query strings removed).
func RoutePaths(text string) []string {
	var out []string
	for _, m := range pathRe.FindAllString(text, -1) {
		if u, err := url.Parse(m); err == nil {
			m = u.Path
		}
		m = strings.TrimRight(m, ".,;:)")
		if len(m) > 1 {
			out = append(out, strings.ToLower(m))
		}
	}
	return out
}

// normRoute turns "/users/{id}" or "/users/:id" into "/users/*" for comparison.
func normRoute(p string) string {
	parts := strings.Split(strings.ToLower(strings.TrimSpace(p)), "/")
	for i, s := range parts {
		if strings.HasPrefix(s, "{") || strings.HasPrefix(s, ":") || strings.HasPrefix(s, "<") {
			parts[i] = "*"
		}
	}
	return strings.TrimRight(strings.Join(parts, "/"), "/")
}

func routeMatches(hint, candidate string) bool {
	h, c := normRoute(hint), normRoute(candidate)
	if h == "" || c == "" {
		return false
	}
	if h == c {
		return true
	}
	hp, cp := strings.Split(h, "/"), strings.Split(c, "/")
	if len(hp) != len(cp) {
		return false
	}
	for i := range hp {
		if hp[i] != cp[i] && hp[i] != "*" && cp[i] != "*" {
			return false
		}
	}
	return true
}

// Score rates how likely a runtime finding proves the static finding. It is
// deterministic and explainable: every point comes with a reason.
//
//	vulnerability class matches the CWE   +45
//	route hint appears in runtime text    +40
//	parameter hint appears in the text    +15
//	same task                             +10 (capped total 100)
func Score(s Result, sTaskID *int64, r Runtime, rTaskID *int64) Match {
	m := Match{FindingID: r.ID}
	text := strings.ToLower(strings.Join([]string{r.VulnClass, r.Name, r.Summary, r.Evidence}, "\n"))
	cls := strings.ToLower(r.VulnClass + " " + r.Name)

	for _, kw := range cweKeywords[s.CWE] {
		if strings.Contains(cls, kw) || strings.Contains(text, kw) {
			m.Score += 45
			m.Reasons = append(m.Reasons, "vulnerability class matches "+s.CWE+" ("+kw+")")
			break
		}
	}
	if s.RouteHint != "" {
		for _, p := range RoutePaths(r.Summary + "\n" + r.Evidence + "\n" + r.Name) {
			if routeMatches(s.RouteHint, p) {
				m.Score += 40
				m.Reasons = append(m.Reasons, "route "+s.RouteHint+" appears in runtime evidence")
				break
			}
		}
	}
	if s.ParamHint != "" && strings.Contains(text, strings.ToLower(s.ParamHint)) {
		m.Score += 15
		m.Reasons = append(m.Reasons, "parameter "+s.ParamHint+" appears in runtime evidence")
	}
	if m.Score > 0 && sTaskID != nil && rTaskID != nil && *sTaskID == *rTaskID {
		m.Score += 10
		m.Reasons = append(m.Reasons, "same task")
	}
	if m.Score > 100 {
		m.Score = 100
	}
	return m
}
