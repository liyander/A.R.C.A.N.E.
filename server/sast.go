package server

import (
	"errors"
	"io"
	"net/http"
	"strconv"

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
