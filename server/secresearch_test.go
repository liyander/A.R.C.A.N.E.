package server

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// setupSecServer starts a server backed by Postgres, skipping when it is
// unavailable. It returns the manager, a request helper and the workspace dir.
func setupSecServer(t *testing.T) (*Manager, func(method, path, body string) *httptest.ResponseRecorder, string) {
	t.Helper()
	// Own the temp dirs instead of t.TempDir: background workers can still write
	// into the workspace briefly after Close, which makes t.TempDir's strict
	// cleanup fail the test. Removal errors here are harmless.
	dir, err := os.MkdirTemp("", "secresearch-ws-")
	if err != nil {
		t.Fatal(err)
	}
	td, err := os.MkdirTemp("", "secresearch-data-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir); _ = os.RemoveAll(td) })
	m, err := NewManager(dir, "")
	if err != nil {
		t.Skipf("postgres unavailable (%v) - skipping", err)
	}
	t.Cleanup(func() { m.Close() })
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
	return m, do, dir
}

func TestSecResearchAnalyzeSource(t *testing.T) {
	_, do, dir := setupSecServer(t)

	src := "#include <string.h>\nvoid f(char*in){char b[8];strcpy(b,in);system(in);}\n"
	srcDir := filepath.Join(dir, "recovered")
	if err := os.MkdirAll(srcDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(srcDir, "v.c"), []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}

	rec := do(http.MethodPost, "/api/secresearch/analyze", `{"dir":"recovered"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("analyze code=%d body=%s", rec.Code, rec.Body.String())
	}
	var got struct {
		ID           int64          `json:"id"`
		FilesScanned int            `json:"files_scanned"`
		Counts       map[string]int `json:"counts"`
		Report       struct {
			Observations []struct {
				Category string `json:"category"`
				CWE      string `json:"cwe"`
			} `json:"observations"`
		} `json:"report"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if got.ID == 0 || got.FilesScanned == 0 {
		t.Fatalf("empty result: %+v", got)
	}
	cats := map[string]bool{}
	for _, o := range got.Report.Observations {
		cats[o.Category] = true
	}
	if !cats["buffer-overflow"] || !cats["command-injection"] {
		t.Errorf("missing expected categories, got %v", cats)
	}

	// List and fetch back.
	if rec := do(http.MethodGet, "/api/secresearch/analyses", ""); rec.Code != http.StatusOK {
		t.Fatalf("list code=%d", rec.Code)
	}
	if rec := do(http.MethodGet, "/api/secresearch/analyses/"+strconv.FormatInt(got.ID, 10), ""); rec.Code != http.StatusOK {
		t.Fatalf("get code=%d", rec.Code)
	}
	if rec := do(http.MethodDelete, "/api/secresearch/analyses/"+strconv.FormatInt(got.ID, 10), ""); rec.Code != http.StatusOK {
		t.Fatalf("delete code=%d", rec.Code)
	}
}

func TestSecResearchAnalyzeRejectsBadPath(t *testing.T) {
	_, do, _ := setupSecServer(t)
	// Traversal must not escape the workspace: wsResolve clamps it back inside,
	// so it resolves to a path under the workspace that does not exist (404),
	// never to a real /etc outside it.
	if rec := do(http.MethodPost, "/api/secresearch/analyze", `{"dir":"../../etc"}`); rec.Code != http.StatusNotFound && rec.Code != http.StatusBadRequest {
		t.Fatalf("path traversal not contained: status=%d", rec.Code)
	}
	if rec := do(http.MethodPost, "/api/secresearch/analyze", `{}`); rec.Code != http.StatusBadRequest {
		t.Fatalf("missing dir status=%d", rec.Code)
	}
}

func TestExploitPlanRequiresAuthorizedTask(t *testing.T) {
	_, do, _ := setupSecServer(t)

	// No task_id at all: rejected.
	if rec := do(http.MethodPost, "/api/exploitdev/plans", `{"vuln_class":"use-after-free","cwe":"CWE-416"}`); rec.Code != http.StatusBadRequest {
		t.Fatalf("missing task_id status=%d body=%s", rec.Code, rec.Body.String())
	}
	// Nonexistent task: rejected as out of scope.
	if rec := do(http.MethodPost, "/api/exploitdev/plans", `{"task_id":999999,"cwe":"CWE-416"}`); rec.Code != http.StatusConflict {
		t.Fatalf("bogus task status=%d body=%s", rec.Code, rec.Body.String())
	}
}

func TestExploitPlanHappyPath(t *testing.T) {
	m, do, _ := setupSecServer(t)
	task, err := m.CreateTask("exploit dev", "goal", nil, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	taskID, _ := strconv.ParseInt(task.ID, 10, 64)
	defer m.pg.DeleteTask(taskID)

	body := `{"task_id":` + task.ID + `,"software":"acme","version":"1.2.0","vuln_class":"buffer-overflow","cwe":"CWE-120","severity":"high","location":"parse.c:40","nx":true,"pie":false,"canary":false}`
	rec := do(http.MethodPost, "/api/exploitdev/plans", body)
	if rec.Code != http.StatusOK {
		t.Fatalf("create code=%d body=%s", rec.Code, rec.Body.String())
	}
	var got struct {
		ID   int64 `json:"id"`
		Plan struct {
			Title             string   `json:"title"`
			PoCScaffold       string   `json:"poc_scaffold"`
			MitigationsInPlay []string `json:"mitigations_in_play"`
		} `json:"plan"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if got.ID == 0 || got.Plan.Title == "" || got.Plan.PoCScaffold == "" {
		t.Fatalf("empty plan: %s", rec.Body.String())
	}
	// Mitigations reflect the binary profile passed in.
	joined := strings.Join(got.Plan.MitigationsInPlay, "\n")
	if !strings.Contains(joined, "No PIE") || !strings.Contains(joined, "NX/DEP enabled") {
		t.Errorf("mitigations missing binary facts: %v", got.Plan.MitigationsInPlay)
	}
	// Scaffold must stay non-weaponized.
	if strings.Contains(got.Plan.PoCScaffold, "shellcode") || strings.Contains(got.Plan.PoCScaffold, "\\x90") {
		t.Errorf("scaffold contains weaponized content")
	}

	idStr := strconv.FormatInt(got.ID, 10)
	if rec := do(http.MethodPatch, "/api/exploitdev/plans/"+idStr, `{"status":"reviewed"}`); rec.Code != http.StatusOK {
		t.Fatalf("patch code=%d", rec.Code)
	}
	if rec := do(http.MethodGet, "/api/exploitdev/plans/"+idStr, ""); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "parse.c:40") {
		t.Fatalf("get code=%d body=%s", rec.Code, rec.Body.String())
	}
	if rec := do(http.MethodDelete, "/api/exploitdev/plans/"+idStr, ""); rec.Code != http.StatusOK {
		t.Fatalf("delete code=%d", rec.Code)
	}
}
