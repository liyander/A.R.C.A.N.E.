package server

import (
	"archive/zip"
	"bytes"
	"compress/gzip"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestVulnIntelImportScanAndRank(t *testing.T) {
	_, do, dir := setupSecServer(t)
	tag := fmt.Sprintf("%d", time.Now().UnixNano())
	pkgKEV := "arcane-test-kev-" + tag
	pkgLow := "arcane-test-low-" + tag
	cveKEV := "CVE-2099-" + tag[len(tag)-6:]

	// OSV as an ecosystem all.zip with two records.
	var zbuf bytes.Buffer
	zw := zip.NewWriter(&zbuf)
	for i, rec := range []string{
		`{"id":"GHSA-kev-` + tag + `","aliases":["` + cveKEV + `"],"summary":"RCE","severity":[{"type":"CVSS_V3","score":"9.8"}],
		  "affected":[{"package":{"ecosystem":"npm","name":"` + pkgKEV + `"},"ranges":[{"type":"SEMVER","events":[{"introduced":"0"},{"fixed":"2.0.0"}]}]}]}`,
		`{"id":"GHSA-low-` + tag + `","summary":"minor","database_specific":{"severity":"LOW"},
		  "affected":[{"package":{"ecosystem":"npm","name":"` + pkgLow + `"},"ranges":[{"type":"SEMVER","events":[{"introduced":"1.0.0"},{"fixed":"1.5.0"}]}]}]}`,
	} {
		f, _ := zw.Create(fmt.Sprintf("rec%d.json", i))
		f.Write([]byte(rec))
	}
	zw.Close()
	if rec := do(http.MethodPost, "/api/vulnintel/feeds/osv", zbuf.String()); rec.Code != http.StatusOK {
		t.Fatalf("osv import: %d %s", rec.Code, rec.Body.String())
	}

	kev := `{"vulnerabilities":[{"cveID":"` + cveKEV + `","vulnerabilityName":"Test RCE","dateAdded":"2026-10-01","knownRansomwareCampaignUse":"Known"}]}`
	if rec := do(http.MethodPost, "/api/vulnintel/feeds/kev", kev); rec.Code != http.StatusOK {
		t.Fatalf("kev import: %d %s", rec.Code, rec.Body.String())
	}

	var gz bytes.Buffer
	gw := gzip.NewWriter(&gz)
	gw.Write([]byte("#model_version:test\ncve,epss,percentile\n" + cveKEV + ",0.91,0.99\n"))
	gw.Close()
	if rec := do(http.MethodPost, "/api/vulnintel/feeds/epss", gz.String()); rec.Code != http.StatusOK {
		t.Fatalf("epss import: %d %s", rec.Code, rec.Body.String())
	}
	if rec := do(http.MethodPost, "/api/vulnintel/feeds/bogus", "x"); rec.Code != http.StatusBadRequest {
		t.Fatalf("unknown feed status=%d", rec.Code)
	}

	// Workspace with a lockfile pinning both packages to affected versions.
	ws := filepath.Join(dir, "app")
	os.MkdirAll(ws, 0o755)
	lock := `{"packages":{"":{"version":"1.0.0"},"node_modules/` + pkgKEV + `":{"version":"1.4.0"},"node_modules/` + pkgLow + `":{"version":"1.2.0"}}}`
	os.WriteFile(filepath.Join(ws, "package-lock.json"), []byte(lock), 0o644)

	rec := do(http.MethodPost, "/api/vulnintel/scan", `{"dir":"app"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("scan: %d %s", rec.Code, rec.Body.String())
	}
	var got struct {
		Manifests int `json:"manifests"`
		Matches   []struct {
			Priority string   `json:"priority"`
			FixedIn  string   `json:"fixed_in"`
			EPSS     *float64 `json:"epss"`
			Advisory struct {
				Package string `json:"package"`
			} `json:"advisory"`
			KEV *struct {
				Ransomware bool `json:"ransomware"`
			} `json:"kev"`
		} `json:"matches"`
		Summary map[string]int `json:"summary"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if got.Manifests != 1 || len(got.Matches) != 2 {
		t.Fatalf("want 1 manifest and 2 matches, got %d / %d: %s", got.Manifests, len(got.Matches), rec.Body.String())
	}
	top := got.Matches[0]
	if top.Advisory.Package != pkgKEV || top.Priority != "act_now" || top.KEV == nil || !top.KEV.Ransomware {
		t.Fatalf("KEV match should rank first as act_now: %+v", top)
	}
	if top.EPSS == nil || *top.EPSS < 0.9 || top.FixedIn != "2.0.0" {
		t.Fatalf("EPSS/fix not joined: %+v", top)
	}
	if got.Matches[1].Priority != "low" || got.Summary["act_now"] != 1 {
		t.Fatalf("second match / summary wrong: %+v %v", got.Matches[1], got.Summary)
	}

	// Manual match: a fixed version is not reported.
	rec = do(http.MethodPost, "/api/vulnintel/match", `{"components":[{"name":"`+pkgKEV+`","version":"2.0.0"}]}`)
	if rec.Code != http.StatusOK || bytes.Contains(rec.Body.Bytes(), []byte(`"priority"`)) {
		t.Fatalf("fixed version matched: %d %s", rec.Code, rec.Body.String())
	}
	if rec := do(http.MethodGet, "/api/vulnintel/status", ""); rec.Code != http.StatusOK || !bytes.Contains(rec.Body.Bytes(), []byte(`"feed":"kev"`)) {
		t.Fatalf("status: %d %s", rec.Code, rec.Body.String())
	}
	if rec := do(http.MethodPost, "/api/vulnintel/fetch/kev", `{"url":"http://insecure.example"}`); rec.Code != http.StatusBadRequest {
		t.Fatalf("non-https fetch should be rejected, got %d", rec.Code)
	}
}
