package vulnintel

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCompareVersions(t *testing.T) {
	cases := []struct {
		a, b string
		want int
	}{
		{"1.2.3", "1.2.3", 0},
		{"1.2.3", "1.2.10", -1},
		{"v1.10.0", "1.9.9", 1},
		{"1.2.3-rc1", "1.2.3", -1},
		{"1.2", "1.2.0", 0},
		{"2.0.0+build5", "2.0.0", 0},
		{"4.17.20", "4.17.21", -1},
	}
	for _, c := range cases {
		if got := CompareVersions(c.a, c.b); got != c.want {
			t.Errorf("CompareVersions(%q,%q)=%d want %d", c.a, c.b, got, c.want)
		}
	}
}

const osvFixture = `[{
  "id": "GHSA-35jh-r3h4-6jhm",
  "aliases": ["CVE-2021-23337"],
  "summary": "Command injection in lodash",
  "severity": [{"type": "CVSS_V3", "score": "CVSS:3.1/AV:N/AC:L/PR:H/UI:N/S:U/C:H/I:H/A:H"}],
  "database_specific": {"severity": "HIGH"},
  "affected": [{"package": {"ecosystem": "npm", "name": "lodash"},
    "ranges": [{"type": "SEMVER", "events": [{"introduced": "0"}, {"fixed": "4.17.21"}]}]}]
}, {
  "id": "CVE-2099-0001",
  "summary": "Open-ended issue",
  "affected": [{"package": {"ecosystem": "PyPI", "name": "Demo-Pkg"},
    "ranges": [{"type": "ECOSYSTEM", "events": [{"introduced": "2.0"}]}]}]
}]`

func TestParseOSVAndAffects(t *testing.T) {
	advs, err := ParseOSV([]byte(osvFixture))
	if err != nil {
		t.Fatal(err)
	}
	if len(advs) != 2 {
		t.Fatalf("got %d advisories", len(advs))
	}
	lodash := advs[0]
	if lodash.Severity != "high" || len(lodash.CVEs) != 1 || lodash.CVEs[0] != "CVE-2021-23337" {
		t.Fatalf("bad lodash advisory: %+v", lodash)
	}
	if ok, fix := lodash.Affects("4.17.20"); !ok || fix != "4.17.21" {
		t.Errorf("4.17.20 should be affected with fix 4.17.21, got %v %q", ok, fix)
	}
	if ok, _ := lodash.Affects("4.17.21"); ok {
		t.Error("fixed version reported as affected")
	}
	open := advs[1]
	if ok, fix := open.Affects("3.1"); !ok || fix != "" {
		t.Errorf("open-ended range: got %v %q", ok, fix)
	}
	if ok, _ := open.Affects("1.9"); ok {
		t.Error("version below introduced reported as affected")
	}
}

func TestParseKEVAndEPSS(t *testing.T) {
	kev, err := ParseKEV([]byte(`{"vulnerabilities":[{"cveID":"CVE-2021-44228","vulnerabilityName":"Log4Shell","dateAdded":"2021-12-10","knownRansomwareCampaignUse":"Known"}]}`))
	if err != nil || len(kev) != 1 || !kev[0].Ransomware {
		t.Fatalf("KEV: %+v %v", kev, err)
	}
	epss, err := ParseEPSS(strings.NewReader("#model_version:v2025.03.14,score_date:2026-10-30\ncve,epss,percentile\nCVE-2021-44228,0.94358,0.99950\nnot-a-cve,0.1,0.1\n"))
	if err != nil || len(epss) != 1 || epss[0].Score < 0.94 {
		t.Fatalf("EPSS: %+v %v", epss, err)
	}
}

func f(v float64) *float64 { return &v }

func TestPrioritize(t *testing.T) {
	kev := Match{Advisory: Advisory{CVSS: 5}, KEV: &KEVEntry{CVE: "CVE-1"}, FixedIn: "1.1"}
	Prioritize(&kev)
	high := Match{Advisory: Advisory{CVSS: 6}, EPSS: f(0.4)}
	Prioritize(&high)
	low := Match{Advisory: Advisory{Severity: "low"}}
	Prioritize(&low)
	if kev.Priority != PriorityActNow || high.Priority != PriorityHigh || low.Priority != PriorityLow {
		t.Fatalf("priorities: kev=%s high=%s low=%s", kev.Priority, high.Priority, low.Priority)
	}
	ms := []Match{low, high, kev}
	SortMatches(ms)
	if ms[0].Priority != PriorityActNow || ms[2].Priority != PriorityLow {
		t.Fatalf("sort order wrong: %s %s %s", ms[0].Priority, ms[1].Priority, ms[2].Priority)
	}
	if !strings.Contains(strings.Join(kev.Reasons, ";"), "KEV") {
		t.Error("KEV reason missing")
	}
}

func TestScanManifests(t *testing.T) {
	dir := t.TempDir()
	write := func(rel, body string) {
		p := filepath.Join(dir, rel)
		os.MkdirAll(filepath.Dir(p), 0o755)
		os.WriteFile(p, []byte(body), 0o644)
	}
	write("web/package-lock.json", `{"packages":{"":{"version":"1.0.0"},"node_modules/lodash":{"version":"4.17.20"},"node_modules/@scope/x":{"version":"2.0.0"}}}`)
	write("web/package.json", `{"dependencies":{"ignored":"1.0.0"}}`) // lockfile wins
	write("api/requirements.txt", "django==3.2.1  # pinned\nrequests>=2.0\nuvicorn[standard]==0.20.0\n")
	write("svc/go.mod", "module example.com/svc\n\ngo 1.22\n\nrequire (\n\tgolang.org/x/net v0.17.0\n\tgithub.com/a/b v1.2.3 // indirect\n)\n")
	write("node_modules/evil/package.json", `{"dependencies":{"x":"1.0.0"}}`) // skipped dir

	cs, files := ScanManifests(dir, 1000)
	got := map[string]string{}
	for _, c := range cs {
		got[c.Name] = c.Version
	}
	want := map[string]string{
		"lodash": "4.17.20", "@scope/x": "2.0.0", "django": "3.2.1", "uvicorn": "0.20.0",
		"golang.org/x/net": "v0.17.0", "github.com/a/b": "v1.2.3",
	}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("%s: got %q want %q", k, got[k], v)
		}
	}
	if _, ok := got["ignored"]; ok {
		t.Error("package.json read although a lockfile exists")
	}
	if _, ok := got["requests"]; ok {
		t.Error("unpinned requirement reported")
	}
	if files != 3 {
		t.Errorf("files=%d want 3", files)
	}
}
