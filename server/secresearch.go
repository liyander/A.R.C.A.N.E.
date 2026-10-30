package server

import (
	"context"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/Autumn-27/artex/db"
	"github.com/Autumn-27/artex/secresearch"
)

// Security Research endpoints. Analyze a workspace directory (source) and/or the
// binaries in it, producing a security assessment: weakness patterns with CWE,
// severity, location and remediation, plus each binary's hardening posture
// (NX/PIE/RELRO/canary). An optional LLM pass adds a narrative summary. The
// analysis identifies and explains weaknesses; it does not generate exploits.
func (s *Server) registerSecResearch(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/secresearch/analyze", s.secResearchAnalyze)
	mux.HandleFunc("GET /api/secresearch/analyses", s.secResearchList)
	mux.HandleFunc("GET /api/secresearch/analyses/{id}", s.secResearchGet)
	mux.HandleFunc("DELETE /api/secresearch/analyses/{id}", s.secResearchDelete)
}

func (s *Server) secResearchAnalyze(w http.ResponseWriter, r *http.Request) {
	pg := s.pg(w)
	if pg == nil {
		return
	}
	var body struct {
		Dir       string `json:"dir"`
		SourceURL string `json:"source_url"`
		TaskID    *int64 `json:"task_id"`
		Enrich    bool   `json:"enrich"`
	}
	r.Body = http.MaxBytesReader(w, r.Body, 16<<10)
	if err := decode(r, &body); err != nil || strings.TrimSpace(body.Dir) == "" {
		writeErr(w, http.StatusBadRequest, "dir is required (a workspace path to analyze)")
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

	rep := &secresearch.Report{Target: body.Dir}
	obs, files, _ := secresearch.ScanSource(root)
	rep.Observations = obs
	rep.FilesScanned = files
	profiles, binObs := secresearch.ScanBinaries(root, 50)
	rep.Binaries = profiles
	rep.Observations = append(rep.Observations, binObs...)
	secresearch.SortObservations(rep.Observations)

	if body.Enrich {
		if prov, _, ok := s.globalProvider(); ok {
			ctx, cancel := context.WithTimeout(r.Context(), 90*time.Second)
			defer cancel()
			prompt := secresearch.BuildAnalysisPrompt(rep, 60)
			if txt, err := streamCollectText(ctx, prov, secresearch.AnalysisSystemPrompt, prompt); err == nil {
				rep.Summary = strings.TrimSpace(txt)
			}
		}
	}

	rec, err := pg.InsertSecurityAnalysis(body.TaskID, body.SourceURL, rep)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, rec)
}

func (s *Server) secResearchList(w http.ResponseWriter, r *http.Request) {
	pg := s.pg(w)
	if pg == nil {
		return
	}
	taskID, _ := optTaskID(r)
	items, err := pg.ListSecurityAnalyses(taskID, 100)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	if items == nil {
		items = []*db.SecurityAnalysis{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"analyses": items})
}

func (s *Server) secResearchGet(w http.ResponseWriter, r *http.Request) {
	pg := s.pg(w)
	if pg == nil {
		return
	}
	id, ok := sastPathID(r, "id")
	if !ok {
		writeErr(w, http.StatusBadRequest, "Invalid id")
		return
	}
	a, err := pg.GetSecurityAnalysis(id)
	if err != nil {
		writeSecError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, a)
}

func (s *Server) secResearchDelete(w http.ResponseWriter, r *http.Request) {
	pg := s.pg(w)
	if pg == nil {
		return
	}
	id, ok := sastPathID(r, "id")
	if !ok {
		writeErr(w, http.StatusBadRequest, "Invalid id")
		return
	}
	if err := pg.DeleteSecurityAnalysis(id); err != nil {
		writeSecError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"deleted": true})
}

func writeSecError(w http.ResponseWriter, err error) {
	switch err {
	case db.ErrAnalysisNotFound:
		writeErr(w, http.StatusNotFound, err.Error())
	case db.ErrExploitPlanNotFound:
		writeErr(w, http.StatusNotFound, err.Error())
	default:
		writeErr(w, http.StatusInternalServerError, err.Error())
	}
}
