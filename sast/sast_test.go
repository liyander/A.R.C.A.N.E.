package sast

import "testing"

const sampleSARIF = `{
 "version":"2.1.0",
 "runs":[{
  "tool":{"driver":{"name":"semgrep","rules":[
    {"id":"java.sqli","properties":{"tags":["CWE-89: SQL Injection"],"security-severity":"8.8"}}]}},
  "results":[{
    "ruleId":"java.sqli","level":"error",
    "message":{"text":"Tainted SQL string"},
    "properties":{"route":"/api/orders/{id}","param":"id"},
    "locations":[{"physicalLocation":{"artifactLocation":{"uri":"src/OrderDao.java"},"region":{"startLine":42}}}],
    "codeFlows":[{"threadFlows":[{"locations":[
      {"location":{"physicalLocation":{"artifactLocation":{"uri":"src/OrderCtl.java"},"region":{"startLine":10}},"message":{"text":"source"}}},
      {"location":{"physicalLocation":{"artifactLocation":{"uri":"src/OrderDao.java"},"region":{"startLine":42}},"message":{"text":"sink"}}}]}]}]
  }]
 }]}`

func TestParseSARIF(t *testing.T) {
	res, err := ParseSARIF([]byte(sampleSARIF))
	if err != nil || len(res) != 1 {
		t.Fatalf("res=%v err=%v", res, err)
	}
	r := res[0]
	if r.CWE != "CWE-89" || r.Severity != "high" || r.FilePath != "src/OrderDao.java" || r.StartLine != 42 || r.EndLine != 42 {
		t.Fatalf("unexpected result: %+v", r)
	}
	if r.RouteHint != "/api/orders/{id}" || r.ParamHint != "id" || len(r.CodeTrace) != 2 || r.Fingerprint == "" {
		t.Fatalf("unexpected hints/trace: %+v", r)
	}
	again, _ := ParseSARIF([]byte(sampleSARIF))
	if again[0].Fingerprint != r.Fingerprint {
		t.Fatal("fingerprint must be stable")
	}
}

func TestParseSARIFRejectsGarbage(t *testing.T) {
	for _, in := range []string{"", "{", `{"runs":[]}`} {
		if _, err := ParseSARIF([]byte(in)); err == nil {
			t.Errorf("ParseSARIF(%q) should fail", in)
		}
	}
}

func TestNormalizeCWE(t *testing.T) {
	for in, want := range map[string]string{
		"external/cwe/cwe-089": "CWE-89", "CWE-79: XSS": "CWE-79", "cwe_22": "CWE-22", "nothing": "",
	} {
		if got := NormalizeCWE(in); got != want {
			t.Errorf("NormalizeCWE(%q)=%q want %q", in, got, want)
		}
	}
}

func TestScoreStrongMatch(t *testing.T) {
	s := Result{CWE: "CWE-89", RouteHint: "/api/orders/{id}", ParamHint: "id"}
	task := int64(7)
	r := Runtime{ID: 3, VulnClass: "SQL Injection", Summary: "GET /api/orders/1002 error-based injection", Evidence: "id=1' returns a SQL error"}
	m := Score(s, &task, r, &task)
	if m.Score != 100 || len(m.Reasons) != 4 {
		t.Fatalf("match=%+v", m)
	}
}

func TestScoreWeakAndNoMatch(t *testing.T) {
	s := Result{CWE: "CWE-89"}
	m := Score(s, nil, Runtime{ID: 1, VulnClass: "XSS", Summary: "reflected"}, nil)
	if m.Score != 0 {
		t.Fatalf("unrelated class must score 0, got %+v", m)
	}
	m = Score(s, nil, Runtime{ID: 2, VulnClass: "SQL injection"}, nil)
	if m.Score != 45 || m.Score >= MinSuggestScore {
		t.Fatalf("class-only match must stay below the suggest threshold, got %+v", m)
	}
}

func TestRouteMatching(t *testing.T) {
	cases := []struct {
		hint, got string
		want      bool
	}{
		{"/users/{id}", "/users/42", true},
		{"/users/:id", "/users/42", true},
		{"/users/{id}", "/users/42/orders", false},
		{"/a/b", "/a/c", false},
		{"", "/a", false},
	}
	for _, c := range cases {
		if got := routeMatches(c.hint, c.got); got != c.want {
			t.Errorf("routeMatches(%q,%q)=%v want %v", c.hint, c.got, got, c.want)
		}
	}
}
