package server

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/Autumn-27/artex/db"
	"github.com/Autumn-27/artex/sast"
)

// SAST / DAST correlation endpoints. Static results are imported as SARIF and
// linked to runtime findings so a code flaw can be tied to a proven exploit.

func (s *Server) registerSAST(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/sast/import", s.sastImport)
	mux.HandleFunc("GET /api/sast/findings", s.sastList)
	mux.HandleFunc("PATCH /api/sast/findings/{id}", s.sastSetStatus)
	mux.HandleFunc("DELETE /api/sast/findings/{id}", s.sastDelete)
	mux.HandleFunc("POST /api/sast/correlate", s.sastCorrelate)
	mux.HandleFunc("GET /api/sast/correlations", s.sastListCorrelations)
	mux.HandleFunc("POST /api/sast/correlations", s.sastLink)
	mux.HandleFunc("PATCH /api/sast/correlations/{id}", s.sastSetCorrelation)
	mux.HandleFunc("DELETE /api/sast/correlations/{id}", s.sastUnlink)
	mux.HandleFunc("GET /api/exploration/findings/{id}/code-links", s.findingCodeLinks)
	mux.HandleFunc("POST /api/sast/routes/extract", s.sastExtractRoutes)
	mux.HandleFunc("GET /api/sast/export", s.sastExport)
	mux.HandleFunc("POST /api/sast/findings/{id}/verify", s.sastVerify)
	mux.HandleFunc("POST /api/sast/verify", s.sastVerifyAll)
}

// optTaskID reads ?task_id=; ok=false means the value was present but invalid.
func optTaskID(r *http.Request) (id *int64, ok bool) {
	raw := r.URL.Query().Get("task_id")
	if raw == "" {
		return nil, true
	}
	n, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || n <= 0 {
		return nil, false
	}
	return &n, true
}

func sastPathID(r *http.Request, name string) (int64, bool) {
	n, err := strconv.ParseInt(r.PathValue(name), 10, 64)
	return n, err == nil && n > 0
}

func writeSASTError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, db.ErrSASTNotFound), errors.Is(err, db.ErrCorrelationNotFound):
		writeErr(w, http.StatusNotFound, err.Error())
	case errors.Is(err, db.ErrCorrelationInvalid):
		writeErr(w, http.StatusBadRequest, err.Error())
	default:
		writeErr(w, http.StatusInternalServerError, err.Error())
	}
}

// sastImport accepts a raw SARIF 2.1.0 document as the request body.
// Query: task_id (optional link to a task), correlate=1 (run auto-correlation).
func (s *Server) sastImport(w http.ResponseWriter, r *http.Request) {
	pg := s.pg(w)
	if pg == nil {
		return
	}
	taskID, ok := optTaskID(r)
	if !ok {
		writeErr(w, http.StatusBadRequest, "Invalid task_id")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, sast.MaxSARIFBytes)
	data, err := io.ReadAll(r.Body)
	if err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			writeErr(w, http.StatusRequestEntityTooLarge, "SARIF file too large")
		} else {
			writeErr(w, http.StatusBadRequest, err.Error())
		}
		return
	}
	results, err := sast.ParseSARIF(data)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	inserted, skipped, err := pg.ImportSASTResults(taskID, results)
	if err != nil {
		writeSASTError(w, err)
		return
	}
	out := map[string]any{"imported": len(inserted), "skipped_duplicates": skipped, "findings": inserted}
	if r.URL.Query().Get("correlate") == "1" {
		n, err := pg.AutoCorrelate(taskID)
		if err != nil {
			writeSASTError(w, err)
			return
		}
		out["links_written"] = n
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) sastList(w http.ResponseWriter, r *http.Request) {
	pg := s.pg(w)
	if pg == nil {
		return
	}
	taskID, ok := optTaskID(r)
	if !ok {
		writeErr(w, http.StatusBadRequest, "Invalid task_id")
		return
	}
	list, err := pg.ListSASTFindings(taskID, 0)
	if err != nil {
		writeSASTError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"findings": list})
}

func (s *Server) sastSetStatus(w http.ResponseWriter, r *http.Request) {
	pg := s.pg(w)
	if pg == nil {
		return
	}
	id, ok := sastPathID(r, "id")
	if !ok {
		writeErr(w, http.StatusBadRequest, "Invalid id")
		return
	}
	var body struct {
		Status string `json:"status"`
	}
	if err := decode(r, &body); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := pg.SetSASTStatus(id, body.Status); err != nil {
		writeSASTError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) sastDelete(w http.ResponseWriter, r *http.Request) {
	pg := s.pg(w)
	if pg == nil {
		return
	}
	id, ok := sastPathID(r, "id")
	if !ok {
		writeErr(w, http.StatusBadRequest, "Invalid id")
		return
	}
	if err := pg.DeleteSASTFinding(id); err != nil {
		writeSASTError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) sastCorrelate(w http.ResponseWriter, r *http.Request) {
	pg := s.pg(w)
	if pg == nil {
		return
	}
	taskID, ok := optTaskID(r)
	if !ok {
		writeErr(w, http.StatusBadRequest, "Invalid task_id")
		return
	}
	n, err := pg.AutoCorrelate(taskID)
	if err != nil {
		writeSASTError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"links_written": n})
}

func (s *Server) sastListCorrelations(w http.ResponseWriter, r *http.Request) {
	pg := s.pg(w)
	if pg == nil {
		return
	}
	q := r.URL.Query()
	sastID, _ := strconv.ParseInt(q.Get("sast_id"), 10, 64)
	findingID, _ := strconv.ParseInt(q.Get("finding_id"), 10, 64)
	list, err := pg.ListCorrelations(sastID, findingID, q.Get("status"))
	if err != nil {
		writeSASTError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"correlations": list})
}

// sastLink creates a manual, immediately confirmed link.
func (s *Server) sastLink(w http.ResponseWriter, r *http.Request) {
	pg := s.pg(w)
	if pg == nil {
		return
	}
	var body struct {
		SASTID    int64 `json:"sast_id"`
		FindingID int64 `json:"finding_id"`
	}
	if err := decode(r, &body); err != nil || body.SASTID <= 0 || body.FindingID <= 0 {
		writeErr(w, http.StatusBadRequest, "sast_id and finding_id are required")
		return
	}
	c, err := pg.UpsertCorrelation(body.SASTID, body.FindingID, 100, "manual", []string{"linked manually"})
	if err != nil {
		// A missing static or runtime finding violates a foreign key.
		writeErr(w, http.StatusNotFound, "sast finding or runtime finding not found")
		return
	}
	writeJSON(w, http.StatusOK, c)
}

func (s *Server) sastSetCorrelation(w http.ResponseWriter, r *http.Request) {
	pg := s.pg(w)
	if pg == nil {
		return
	}
	id, ok := sastPathID(r, "id")
	if !ok {
		writeErr(w, http.StatusBadRequest, "Invalid id")
		return
	}
	var body struct {
		Status string `json:"status"`
	}
	if err := decode(r, &body); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	c, err := pg.SetCorrelationStatus(id, body.Status)
	if err != nil {
		writeSASTError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, c)
}

func (s *Server) sastUnlink(w http.ResponseWriter, r *http.Request) {
	pg := s.pg(w)
	if pg == nil {
		return
	}
	id, ok := sastPathID(r, "id")
	if !ok {
		writeErr(w, http.StatusBadRequest, "Invalid id")
		return
	}
	if err := pg.DeleteCorrelation(id); err != nil {
		writeSASTError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// findingCodeLinks lists the code locations linked to one runtime finding.
func (s *Server) findingCodeLinks(w http.ResponseWriter, r *http.Request) {
	pg := s.pg(w)
	if pg == nil {
		return
	}
	id, ok := sastPathID(r, "id")
	if !ok {
		writeErr(w, http.StatusBadRequest, "Invalid id")
		return
	}
	list, err := pg.ListCorrelations(0, id, "")
	if err != nil {
		writeSASTError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"links": list})
}

// ---------- route extraction ----------

const (
	maxRouteScanFiles = 5000
	maxRouteResponse  = 200
)

var routeScanSkipDirs = map[string]bool{
	".git": true, "node_modules": true, "vendor": true, "dist": true, "build": true, "target": true, "__pycache__": true,
}

// sastExtractRoutes scans a source directory inside the workspace (for example
// source recovered during a task) for route declarations, then fills the route
// and parameter hint of static findings that have none, using the nearest route
// declared at or above the finding in the same file.
//
// Body: {"dir": "<workspace-relative path>", "task_id": optional}
func (s *Server) sastExtractRoutes(w http.ResponseWriter, r *http.Request) {
	pg := s.pg(w)
	if pg == nil {
		return
	}
	var body struct {
		Dir    string `json:"dir"`
		TaskID *int64 `json:"task_id"`
	}
	r.Body = http.MaxBytesReader(w, r.Body, 16<<10)
	if err := decode(r, &body); err != nil || strings.TrimSpace(body.Dir) == "" {
		writeErr(w, http.StatusBadRequest, "dir is required")
		return
	}
	root, ok := s.wsResolve(body.Dir)
	if !ok {
		writeErr(w, http.StatusBadRequest, "Invalid path")
		return
	}
	if st, err := os.Stat(root); err != nil || !st.IsDir() {
		writeErr(w, http.StatusNotFound, "Directory does not exist")
		return
	}

	var routes []sast.Route
	scanned := 0
	truncated := false
	_ = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			if p != root && routeScanSkipDirs[d.Name()] {
				return filepath.SkipDir
			}
			return nil
		}
		if d.Type()&fs.ModeSymlink != 0 || !d.Type().IsRegular() || !sast.SourceExtensions[strings.ToLower(filepath.Ext(p))] {
			return nil
		}
		if scanned >= maxRouteScanFiles {
			truncated = true
			return filepath.SkipAll
		}
		if info, err := d.Info(); err != nil || info.Size() > sast.MaxSourceFileBytes {
			return nil
		}
		data, err := os.ReadFile(p)
		if err != nil {
			return nil
		}
		scanned++
		rel, _ := filepath.Rel(root, p)
		routes = append(routes, sast.ExtractRoutes(filepath.ToSlash(rel), data)...)
		return nil
	})

	list, err := pg.ListSASTFindings(body.TaskID, 1000)
	if err != nil {
		writeSASTError(w, err)
		return
	}
	updated := 0
	for _, f := range list {
		if f.RouteHint != "" {
			continue
		}
		if a, ok := sast.AssignRoute(f.FilePath, f.StartLine, routes); ok {
			changed, err := pg.SetSASTRoute(f.ID, a.Route, a.Param)
			if err != nil {
				writeSASTError(w, err)
				return
			}
			if changed {
				updated++
			}
		}
	}
	sample := routes
	if len(sample) > maxRouteResponse {
		sample = sample[:maxRouteResponse]
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"files_scanned": scanned, "routes_found": len(routes), "findings_updated": updated,
		"truncated": truncated, "routes": sample,
	})
}

// ---------- SARIF export ----------

// sastExport downloads the static findings, with their correlation state, as SARIF.
func (s *Server) sastExport(w http.ResponseWriter, r *http.Request) {
	pg := s.pg(w)
	if pg == nil {
		return
	}
	taskID, ok := optTaskID(r)
	if !ok {
		writeErr(w, http.StatusBadRequest, "Invalid task_id")
		return
	}
	items, err := pg.ExportSAST(taskID)
	if err != nil {
		writeSASTError(w, err)
		return
	}
	data, err := sast.BuildSARIF(items)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	w.Header().Set("Content-Type", "application/sarif+json")
	w.Header().Set("Content-Disposition", `attachment; filename="artex-sast.sarif"`)
	_, _ = w.Write(data)
}

// ---------- verification intents ----------

// verifySAST creates one exploration intent that tries to prove or disprove a
// static finding at runtime. A finding gets at most one intent.
func (s *Server) verifySAST(f *db.SASTFinding, t *Task) (intentID int64, created bool, err error) {
	pg := s.m.PG()
	if f.VerifyIntentID != nil {
		return *f.VerifyIntentID, false, nil
	}
	if !s.engine.beginTaskOperation(t.ID) {
		return 0, false, errors.New("task is being deleted")
	}
	defer s.engine.decInflight(t.ID)

	prompt := sast.VerifyPrompt(sast.Result{
		Message: f.Message, CWE: f.CWE, FilePath: f.FilePath, StartLine: f.StartLine,
		RouteHint: f.RouteHint, ParamHint: f.ParamHint, CodeTrace: f.CodeTrace,
	})
	intentID, err = t.Store.AddIntent(map[string]any{"summary": prompt}, 7, nil, "sast")
	if err != nil {
		return 0, false, err
	}
	claimed, err := pg.ClaimSASTVerifyIntent(f.ID, intentID)
	if err != nil || !claimed {
		_ = t.Store.DiscardOpenIntent(intentID)
		if err == nil {
			// Lost a race with another request: report the intent that won.
			if cur, gerr := pg.GetSASTFinding(f.ID); gerr == nil && cur.VerifyIntentID != nil {
				return *cur.VerifyIntentID, false, nil
			}
		}
		return 0, false, err
	}
	if origin, _ := t.Store.OriginFactID(); origin > 0 {
		_ = t.Store.Link(origin, db.RelDerivedFrom, intentID)
	}
	if _, err := s.admitTask(t, "resume"); err != nil {
		_ = t.Store.DiscardOpenIntent(intentID)
		_ = pg.ReleaseSASTVerifyIntent(f.ID)
		return 0, false, err
	}
	s.engine.touch(t.ID)
	log.Printf("[sast] finding %d: verification intent #%d queued in task %s", f.ID, intentID, t.ID)
	return intentID, true, nil
}

func (s *Server) sastTaskFor(f *db.SASTFinding, explicit *int64) (*Task, error) {
	id := explicit
	if id == nil {
		id = f.TaskID
	}
	if id == nil {
		return nil, errors.New("no task: pass task_id or import the finding with a task")
	}
	t, ok := s.m.Task(i64s(*id))
	if !ok || t == nil {
		return nil, fmt.Errorf("task %d is not available", *id)
	}
	return t, nil
}

// sastVerify queues a verification intent for one static finding.
// Body (optional): {"task_id": N} to override the finding's own task.
func (s *Server) sastVerify(w http.ResponseWriter, r *http.Request) {
	pg := s.pg(w)
	if pg == nil {
		return
	}
	id, ok := sastPathID(r, "id")
	if !ok {
		writeErr(w, http.StatusBadRequest, "Invalid id")
		return
	}
	var body struct {
		TaskID *int64 `json:"task_id"`
	}
	r.Body = http.MaxBytesReader(w, r.Body, 4<<10)
	_ = decode(r, &body) // empty body is fine
	f, err := pg.GetSASTFinding(id)
	if err != nil {
		writeSASTError(w, err)
		return
	}
	if f.Status == db.SASTFalsePositive {
		writeErr(w, http.StatusConflict, "finding is marked as a false positive")
		return
	}
	t, err := s.sastTaskFor(f, body.TaskID)
	if err != nil {
		writeErr(w, http.StatusConflict, err.Error())
		return
	}
	intentID, created, err := s.verifySAST(f, t)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"task_id": t.ID, "intent_id": i64s(intentID), "created": created})
}

const maxBulkVerify = 50

// sastVerifyAll queues verification intents for every unverified static finding
// of a task (at most maxBulkVerify per call). Query: task_id (required).
func (s *Server) sastVerifyAll(w http.ResponseWriter, r *http.Request) {
	pg := s.pg(w)
	if pg == nil {
		return
	}
	taskID, ok := optTaskID(r)
	if !ok || taskID == nil {
		writeErr(w, http.StatusBadRequest, "task_id is required")
		return
	}
	t, found := s.m.Task(i64s(*taskID))
	if !found || t == nil {
		writeErr(w, http.StatusNotFound, "task not found")
		return
	}
	list, err := pg.ListSASTFindings(taskID, 1000)
	if err != nil {
		writeSASTError(w, err)
		return
	}
	queued, skipped := 0, 0
	var failed []string
	for _, f := range list {
		if f.Status != db.SASTUnverified || f.VerifyIntentID != nil {
			skipped++
			continue
		}
		if queued >= maxBulkVerify {
			skipped++
			continue
		}
		if _, created, err := s.verifySAST(f, t); err != nil {
			failed = append(failed, fmt.Sprintf("#%d: %v", f.ID, err))
		} else if created {
			queued++
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"queued": queued, "skipped": skipped, "failed": failed})
}
