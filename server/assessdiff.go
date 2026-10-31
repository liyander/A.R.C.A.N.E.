package server

import (
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"

	"github.com/Autumn-27/artex/assessdiff"
	"github.com/Autumn-27/artex/db"
	"github.com/Autumn-27/artex/sast"
)

// Continuous assessment: snapshot a task's open findings, diff snapshots (or a
// snapshot against the live state), and gate CI pipelines on SARIF results.
func (s *Server) registerAssess(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/assess/snapshots", s.assessListSnapshots)
	mux.HandleFunc("POST /api/assess/snapshots", s.assessCreateSnapshot)
	mux.HandleFunc("DELETE /api/assess/snapshots/{id}", s.assessDeleteSnapshot)
	mux.HandleFunc("GET /api/assess/diff", s.assessDiff)
	mux.HandleFunc("POST /api/ci/gate", s.ciGate)
}

func (s *Server) assessListSnapshots(w http.ResponseWriter, r *http.Request) {
	pg := s.pg(w)
	if pg == nil {
		return
	}
	taskID, ok := optTaskID(r)
	if !ok {
		writeErr(w, http.StatusBadRequest, "Invalid task_id")
		return
	}
	list, err := pg.ListSnapshots(taskID, 100)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	if list == nil {
		list = []db.AssessmentSnapshot{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"snapshots": list})
}

func (s *Server) assessCreateSnapshot(w http.ResponseWriter, r *http.Request) {
	pg := s.pg(w)
	if pg == nil {
		return
	}
	var body struct {
		TaskID *int64 `json:"task_id"`
		Label  string `json:"label"`
	}
	r.Body = http.MaxBytesReader(w, r.Body, 4<<10)
	_ = decode(r, &body)
	if body.TaskID != nil {
		if t, ok := s.m.Task(i64s(*body.TaskID)); !ok || t == nil {
			writeErr(w, http.StatusNotFound, "task not found")
			return
		}
	}
	items, err := pg.AssessmentItems(body.TaskID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	label := strings.TrimSpace(body.Label)
	if len(label) > 120 {
		label = label[:120]
	}
	snap, err := pg.InsertSnapshot(body.TaskID, label, items)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	snap.Items = nil // keep the response small; fetch via diff
	writeJSON(w, http.StatusOK, snap)
}

func (s *Server) assessDeleteSnapshot(w http.ResponseWriter, r *http.Request) {
	pg := s.pg(w)
	if pg == nil {
		return
	}
	id, ok := sastPathID(r, "id")
	if !ok {
		writeErr(w, http.StatusBadRequest, "Invalid id")
		return
	}
	if err := pg.DeleteSnapshot(id); err != nil {
		writeSnapshotErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"deleted": true})
}

func writeSnapshotErr(w http.ResponseWriter, err error) {
	if errors.Is(err, db.ErrSnapshotNotFound) {
		writeErr(w, http.StatusNotFound, err.Error())
		return
	}
	writeErr(w, http.StatusInternalServerError, err.Error())
}

// assessDiff compares snapshot `from` with snapshot `to`, or with the live
// state of from's task when `to` is omitted or "live".
func (s *Server) assessDiff(w http.ResponseWriter, r *http.Request) {
	pg := s.pg(w)
	if pg == nil {
		return
	}
	q := r.URL.Query()
	fromID, err := strconv.ParseInt(q.Get("from"), 10, 64)
	if err != nil || fromID <= 0 {
		writeErr(w, http.StatusBadRequest, "from (snapshot id) is required")
		return
	}
	from, err := pg.GetSnapshot(fromID)
	if err != nil {
		writeSnapshotErr(w, err)
		return
	}
	var toItems []assessdiff.Item
	toLabel := "live"
	if raw := q.Get("to"); raw != "" && raw != "live" {
		toID, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || toID <= 0 {
			writeErr(w, http.StatusBadRequest, "to must be a snapshot id or \"live\"")
			return
		}
		to, err := pg.GetSnapshot(toID)
		if err != nil {
			writeSnapshotErr(w, err)
			return
		}
		toItems, toLabel = to.Items, strconv.FormatInt(to.ID, 10)
	} else {
		toItems, err = pg.AssessmentItems(from.TaskID)
		if err != nil {
			writeErr(w, http.StatusInternalServerError, err.Error())
			return
		}
	}
	res := assessdiff.Diff(from.Items, toItems)
	writeJSON(w, http.StatusOK, map[string]any{"from": from.ID, "to": toLabel, "diff": res})
}

// ciGate imports a SARIF report and returns a pass/fail verdict. Query:
// task_id, fail_on (critical|high|medium|low, default high), only_confirmed=1,
// baseline=<snapshot id> with only_new=1, correlate=1 to auto-correlate first.
// It always answers 200 with {pass: bool}; CI fails the step on pass=false.
func (s *Server) ciGate(w http.ResponseWriter, r *http.Request) {
	pg := s.pg(w)
	if pg == nil {
		return
	}
	q := r.URL.Query()
	taskID, ok := optTaskID(r)
	if !ok {
		writeErr(w, http.StatusBadRequest, "Invalid task_id")
		return
	}
	data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, sast.MaxSARIFBytes))
	if err != nil {
		writeErr(w, http.StatusRequestEntityTooLarge, "SARIF file too large or unreadable")
		return
	}
	results, err := sast.ParseSARIF(data)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	inserted, _, err := pg.ImportSASTResults(taskID, results)
	if err != nil {
		writeSASTError(w, err)
		return
	}
	if q.Get("correlate") == "1" {
		if _, err := pg.AutoCorrelate(taskID); err != nil {
			writeSASTError(w, err)
			return
		}
	}
	fps := make([]string, 0, len(results))
	for _, res := range results {
		fps = append(fps, res.Fingerprint)
	}
	items, err := pg.StaticGateItems(fps)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	policy := assessdiff.Policy{
		FailOn:        q.Get("fail_on"),
		OnlyConfirmed: q.Get("only_confirmed") == "1",
		OnlyNew:       q.Get("only_new") == "1",
	}
	if raw := q.Get("baseline"); raw != "" {
		id, err := strconv.ParseInt(raw, 10, 64)
		if err != nil {
			writeErr(w, http.StatusBadRequest, "baseline must be a snapshot id")
			return
		}
		base, err := pg.GetSnapshot(id)
		if err != nil {
			writeSnapshotErr(w, err)
			return
		}
		known := make(map[string]bool, len(base.Items))
		for _, it := range base.Items {
			known[it.Key] = true
		}
		for i := range items {
			items[i].InBaseline = known[items[i].Key]
		}
	} else if policy.OnlyNew {
		writeErr(w, http.StatusBadRequest, "only_new needs a baseline snapshot id")
		return
	}
	verdict := assessdiff.Evaluate(items, policy)
	writeJSON(w, http.StatusOK, map[string]any{
		"pass": verdict.Pass, "verdict": verdict,
		"imported": len(inserted), "results": len(results),
	})
}
