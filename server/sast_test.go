package server

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

const sastTestSARIF = `{"version":"2.1.0","runs":[{"tool":{"driver":{"name":"semgrep","rules":[
 {"id":"RULE","properties":{"tags":["CWE-89"],"security-severity":"8.0"}}]}},
 "results":[{"ruleId":"RULE","level":"error","message":{"text":"MSG"},
 "properties":{"route":"/api/orders/{id}","param":"id"},
 "locations":[{"physicalLocation":{"artifactLocation":{"uri":"src/Dao.java"},"region":{"startLine":9}}}]}]}]}`

func TestSASTImportAndLinkAPI(t *testing.T) {
	m, err := NewManager(t.TempDir(), "")
	if err != nil {
		t.Skipf("postgres unavailable (%v) - skipping", err)
	}
	defer m.Close()
	td := t.TempDir()
	s := New(context.Background(), m, td, td, td)
	h := s.Handler()
	token, err := testAuthToken(t, s)
	if err != nil {
		t.Fatal(err)
	}
	do := func(method, path, body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+token)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec
	}

	// Garbage and invalid task ids are rejected before touching the database.
	if rec := do(http.MethodPost, "/api/sast/import", "not json"); rec.Code != http.StatusBadRequest {
		t.Fatalf("garbage import status=%d", rec.Code)
	}
	if rec := do(http.MethodPost, "/api/sast/import?task_id=abc", sastTestSARIF); rec.Code != http.StatusBadRequest {
		t.Fatalf("bad task_id status=%d", rec.Code)
	}

	tag := fmt.Sprintf("%d", time.Now().UnixNano())
	doc := strings.NewReplacer("RULE", "rule-"+tag, "MSG", "tainted "+tag).Replace(sastTestSARIF)
	rec := do(http.MethodPost, "/api/sast/import", doc)
	if rec.Code != http.StatusOK {
		t.Fatalf("import status=%d body=%s", rec.Code, rec.Body.String())
	}
	var imp struct {
		Imported int `json:"imported"`
		Findings []struct {
			ID  int64  `json:"id"`
			CWE string `json:"cwe"`
		} `json:"findings"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &imp)
	if imp.Imported != 1 || len(imp.Findings) != 1 || imp.Findings[0].CWE != "CWE-89" {
		t.Fatalf("import body=%s", rec.Body.String())
	}
	id := imp.Findings[0].ID
	t.Cleanup(func() { do(http.MethodDelete, fmt.Sprintf("/api/sast/findings/%d", id), "") })

	// Importing the same document again is a no-op.
	if rec := do(http.MethodPost, "/api/sast/import", doc); !strings.Contains(rec.Body.String(), `"imported":0`) {
		t.Fatalf("re-import body=%s", rec.Body.String())
	}

	// Linking to a missing runtime finding is a 404, not a 500.
	rec = do(http.MethodPost, "/api/sast/correlations", fmt.Sprintf(`{"sast_id":%d,"finding_id":999999999}`, id))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("link missing finding status=%d body=%s", rec.Code, rec.Body.String())
	}
	if rec := do(http.MethodPost, "/api/sast/correlations", `{}`); rec.Code != http.StatusBadRequest {
		t.Fatalf("empty link status=%d", rec.Code)
	}
	if rec := do(http.MethodPatch, fmt.Sprintf("/api/sast/findings/%d", id), `{"status":"bogus"}`); rec.Code != http.StatusBadRequest {
		t.Fatalf("bad status code=%d", rec.Code)
	}
	if rec := do(http.MethodPatch, fmt.Sprintf("/api/sast/findings/%d", id), `{"status":"false_positive"}`); rec.Code != http.StatusOK {
		t.Fatalf("set status code=%d", rec.Code)
	}
	if rec := do(http.MethodDelete, "/api/sast/correlations/999999999", ""); rec.Code != http.StatusNotFound {
		t.Fatalf("delete missing link code=%d", rec.Code)
	}
	if rec := do(http.MethodGet, "/api/sast/findings", ""); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "tainted "+tag) {
		t.Fatalf("list code=%d body=%s", rec.Code, rec.Body.String())
	}
}
