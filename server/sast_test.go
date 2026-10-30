package server

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/Autumn-27/artex/db"
	"github.com/Autumn-27/artex/sast"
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

func TestSASTRoutesExportAndVerify(t *testing.T) {
	dir := t.TempDir()
	m, err := NewManager(dir, "")
	if err != nil {
		t.Skipf("postgres unavailable (%v) - skipping", err)
	}
	defer m.Close()

	task, err := m.CreateTask("sast verify", "goal", nil, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	taskID, _ := strconv.ParseInt(task.ID, 10, 64)
	defer m.pg.DeleteTask(taskID)

	// Recovered source in the workspace: a route declared at line 3.
	src := "package x\n\n@GetMapping(\"/api/orders/{id}\")\nvoid get() {}\n"
	srcDir := filepath.Join(dir, "recovered", "src", "main")
	if err := os.MkdirAll(srcDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(srcDir, "Ctl.java"), []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}

	tag := fmt.Sprintf("%d", time.Now().UnixNano())
	ins, _, err := m.pg.ImportSASTResults(&taskID, []sast.Result{{
		Tool: "semgrep", RuleID: "r-" + tag, CWE: "CWE-89", Severity: "high", Message: "tainted " + tag,
		FilePath: "src/main/Ctl.java", StartLine: 4, EndLine: 4, CodeTrace: []string{"src/main/Ctl.java:3 source"},
		Fingerprint: "fp-" + tag,
	}})
	if err != nil || len(ins) != 1 {
		t.Fatalf("import: %v %v", ins, err)
	}
	id := ins[0].ID
	defer m.pg.DeleteSASTFinding(id)

	ctx, cancel := context.WithCancel(context.Background())
	cancel() // exercise admission without starting background planner/worker work
	s := &Server{m: m, engine: NewEngine(m), ctx: ctx}

	call := func(h http.HandlerFunc, method, url, body string, pathID int64) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, url, strings.NewReader(body))
		if pathID > 0 {
			req.SetPathValue("id", strconv.FormatInt(pathID, 10))
		}
		rec := httptest.NewRecorder()
		h(rec, req)
		return rec
	}

	// Escaping the workspace is rejected; a missing directory is a 404.
	if rec := call(s.sastExtractRoutes, http.MethodPost, "/x", `{"dir":"../../etc"}`, 0); rec.Code != http.StatusNotFound && rec.Code != http.StatusBadRequest {
		t.Fatalf("traversal status=%d", rec.Code)
	}
	if rec := call(s.sastExtractRoutes, http.MethodPost, "/x", `{"dir":"nope"}`, 0); rec.Code != http.StatusNotFound {
		t.Fatalf("missing dir status=%d", rec.Code)
	}

	rec := call(s.sastExtractRoutes, http.MethodPost, "/x", fmt.Sprintf(`{"dir":"recovered","task_id":%d}`, taskID), 0)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"findings_updated":1`) {
		t.Fatalf("extract status=%d body=%s", rec.Code, rec.Body.String())
	}
	got, _ := m.pg.GetSASTFinding(id)
	if got.RouteHint != "/api/orders/{id}" || got.ParamHint != "id" {
		t.Fatalf("route not assigned: %+v", got)
	}

	// Export is valid SARIF that carries the route and round-trips.
	rec = call(s.sastExport, http.MethodGet, fmt.Sprintf("/x?task_id=%d", taskID), "", 0)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Header().Get("Content-Type"), "sarif") {
		t.Fatalf("export status=%d type=%s", rec.Code, rec.Header().Get("Content-Type"))
	}
	back, err := sast.ParseSARIF(rec.Body.Bytes())
	if err != nil || len(back) != 1 || back[0].RouteHint != "/api/orders/{id}" || back[0].CWE != "CWE-89" {
		t.Fatalf("export round trip: %v %v", back, err)
	}

	// Verification creates exactly one intent for the finding.
	rec = call(s.sastVerify, http.MethodPost, "/x", "", id)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"created":true`) {
		t.Fatalf("verify status=%d body=%s", rec.Code, rec.Body.String())
	}
	var first struct {
		IntentID string `json:"intent_id"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &first)
	intentID, _ := strconv.ParseInt(first.IntentID, 10, 64)
	node, err := task.Store.GetNode(intentID)
	if err != nil || node == nil || !strings.Contains(string(node.Payload), "CWE-89") {
		t.Fatalf("intent node=%+v err=%v", node, err)
	}
	rec = call(s.sastVerify, http.MethodPost, "/x", "", id)
	if !strings.Contains(rec.Body.String(), `"created":false`) || !strings.Contains(rec.Body.String(), first.IntentID) {
		t.Fatalf("second verify must reuse the intent: %s", rec.Body.String())
	}
	// Bulk verify skips findings that already have an intent.
	rec = call(s.sastVerifyAll, http.MethodPost, fmt.Sprintf("/x?task_id=%d", taskID), "", 0)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"queued":0`) {
		t.Fatalf("bulk verify body=%s", rec.Body.String())
	}
	// A false positive is not verified; a finding without any task cannot be.
	_ = m.pg.SetSASTStatus(id, db.SASTFalsePositive)
	if rec := call(s.sastVerify, http.MethodPost, "/x", "", id); rec.Code != http.StatusConflict {
		t.Fatalf("false positive verify status=%d", rec.Code)
	}
	if rec := call(s.sastVerifyAll, http.MethodPost, "/x", "", 0); rec.Code != http.StatusBadRequest {
		t.Fatalf("bulk without task_id status=%d", rec.Code)
	}
}
