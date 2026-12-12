package server

import (
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

func TestHuntCVSS31Score(t *testing.T) {
	cases := []struct {
		vec   string
		score float64
		sev   string
	}{
		{"CVSS:3.1/AV:N/AC:L/PR:N/UI:N/S:U/C:H/I:H/A:H", 9.8, "critical"},
		{"CVSS:3.1/AV:N/AC:L/PR:N/UI:R/S:C/C:L/I:L/A:N", 6.1, "medium"},
		{"CVSS:3.1/AV:N/AC:L/PR:L/UI:N/S:U/C:H/I:N/A:N", 6.5, "medium"},
		{"CVSS:3.1/AV:N/AC:L/PR:N/UI:N/S:C/C:H/I:H/A:H", 10.0, "critical"},
		{"CVSS:3.1/AV:L/AC:H/PR:H/UI:R/S:U/C:L/I:N/A:N", 1.8, "low"},
		{"CVSS:3.1/AV:N/AC:L/PR:N/UI:N/S:U/C:N/I:N/A:N", 0, "none"},
	}
	for _, c := range cases {
		got, sev, err := cvss31Score(c.vec)
		if err != nil {
			t.Fatalf("%s: %v", c.vec, err)
		}
		if got != c.score || sev != c.sev {
			t.Errorf("%s = %.1f %s, want %.1f %s", c.vec, got, sev, c.score, c.sev)
		}
	}
	if _, _, err := cvss31Score("CVSS:3.1/AV:N"); err == nil {
		t.Error("incomplete vector should fail")
	}
}

func TestHuntParseProgramScopeText(t *testing.T) {
	text := `In scope
*.example.com
https://app.example.org/login
api.shop.example.net
10.0.0.0/24
com.example.android

Out of scope
blog.example.com
`
	got := parseProgramScope(text)
	want := map[string]string{
		"root_domain:example.com:true":        "",
		"subdomain:app.example.org:true":      "",
		"subdomain:api.shop.example.net:true": "",
		"cidr:10.0.0.0/24:true":               "",
		"subdomain:blog.example.com:false":    "",
	}
	seen := map[string]bool{}
	skipped := 0
	for _, e := range got {
		if e.Skip != "" {
			skipped++
			continue
		}
		k := e.Kind + ":" + e.Value + ":" + map[bool]string{true: "true", false: "false"}[e.InScope]
		seen[k] = true
	}
	for k := range want {
		if !seen[k] {
			t.Errorf("missing %s in %+v", k, got)
		}
	}
	if skipped != 1 {
		t.Errorf("want the android package skipped, got %d skipped", skipped)
	}
}

func TestHuntParseProgramScopeJSONAndCSV(t *testing.T) {
	h1 := `{"data":[{"attributes":{"asset_identifier":"*.acme.io","eligible_for_submission":true}},{"attributes":{"asset_identifier":"status.acme.io","eligible_for_submission":false}}]}`
	got := parseProgramScope(h1)
	if len(got) != 2 || got[0].Value != "acme.io" || !got[0].InScope || got[1].InScope {
		t.Fatalf("h1 json parsed wrong: %+v", got)
	}
	csv := "identifier,asset_type,instruction,eligible_for_bounty,eligible_for_submission\nwww.acme.io,URL,,true,true\nold.acme.io,URL,,false,false\n"
	got = parseProgramScope(csv)
	if len(got) != 2 || got[0].Value != "www.acme.io" || !got[0].InScope || got[1].InScope {
		t.Fatalf("h1 csv parsed wrong: %+v", got)
	}
}

func TestHuntExtractJS(t *testing.T) {
	js := `fetch("/api/v2/users/" + id); const a = '/admin/export?fmt=csv'; const img = "/static/logo.png";
var k = "AKIAABCDEFGHIJKLMNOP"; const base = "https://internal.acme.io/graphql";`
	rep := &jsReport{}
	extractJS(js, rep, map[string]bool{}, &url.URL{Scheme: "https", Host: "acme.io"})
	joined := strings.Join(rep.Endpoints, " ")
	if !strings.Contains(joined, "/api/v2/users/") || !strings.Contains(joined, "/admin/export?fmt=csv") {
		t.Errorf("endpoints missing: %v", rep.Endpoints)
	}
	if strings.Contains(joined, "logo.png") {
		t.Errorf("static asset should be skipped: %v", rep.Endpoints)
	}
	if len(rep.URLs) != 1 || rep.URLs[0] != "https://internal.acme.io/graphql" {
		t.Errorf("urls: %v", rep.URLs)
	}
	if len(rep.Secrets) != 1 || rep.Secrets[0]["type"] != "AWS access key" {
		t.Errorf("secrets: %v", rep.Secrets)
	}
}

func TestHuntOOBTokenFrom(t *testing.T) {
	tok := newOOBToken()
	if !oobTokenRe.MatchString(tok) {
		t.Fatalf("bad token %q", tok)
	}
	r := httptest.NewRequest("GET", "http://203.0.113.7:8790/"+tok+"/x?d=1", nil)
	if got := oobTokenFrom(r); got != tok {
		t.Errorf("path token = %q", got)
	}
	r = httptest.NewRequest("GET", "http://"+tok+".oob.example.com/", nil)
	if got := oobTokenFrom(r); got != tok {
		t.Errorf("host token = %q", got)
	}
	r = httptest.NewRequest("GET", "http://203.0.113.7:8790/favicon.ico", nil)
	if got := oobTokenFrom(r); got != "" {
		t.Errorf("no token expected, got %q", got)
	}
}
