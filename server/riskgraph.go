package server

import (
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/Autumn-27/artex/db"
	"github.com/Autumn-27/artex/riskgraph"
)

// Risk prioritization endpoints: manage crown-jewel assets and rank open
// findings by severity, proximity to a crown jewel and blast radius.
func (s *Server) registerRisk(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/risk/crown-jewels", s.riskListJewels)
	mux.HandleFunc("POST /api/risk/crown-jewels", s.riskSetJewel)
	mux.HandleFunc("DELETE /api/risk/crown-jewels/{id}", s.riskDeleteJewel)
	mux.HandleFunc("GET /api/risk/findings", s.riskRankFindings)
}

func (s *Server) riskListJewels(w http.ResponseWriter, r *http.Request) {
	pg := s.pg(w)
	if pg == nil {
		return
	}
	jewels, err := pg.ListCrownJewels()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	if jewels == nil {
		jewels = []db.CrownJewel{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"crown_jewels": jewels})
}

func (s *Server) riskSetJewel(w http.ResponseWriter, r *http.Request) {
	pg := s.pg(w)
	if pg == nil {
		return
	}
	var body struct {
		AssetID int64  `json:"asset_id"`
		Label   string `json:"label"`
	}
	r.Body = http.MaxBytesReader(w, r.Body, 4<<10)
	if err := decode(r, &body); err != nil || body.AssetID <= 0 {
		writeErr(w, http.StatusBadRequest, "asset_id is required")
		return
	}
	label := strings.TrimSpace(body.Label)
	if len(label) > 120 {
		label = label[:120]
	}
	j, err := pg.SetCrownJewel(body.AssetID, label)
	if errors.Is(err, db.ErrAssetNotFound) {
		writeErr(w, http.StatusNotFound, err.Error())
		return
	}
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, j)
}

func (s *Server) riskDeleteJewel(w http.ResponseWriter, r *http.Request) {
	pg := s.pg(w)
	if pg == nil {
		return
	}
	id, ok := sastPathID(r, "id")
	if !ok {
		writeErr(w, http.StatusBadRequest, "Invalid id")
		return
	}
	if err := pg.DeleteCrownJewel(id); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"deleted": true})
}

// riskRankFindings ranks open findings. Query: task_id, blast_hops, jewel_hops.
func (s *Server) riskRankFindings(w http.ResponseWriter, r *http.Request) {
	pg := s.pg(w)
	if pg == nil {
		return
	}
	taskID, ok := optTaskID(r)
	if !ok {
		writeErr(w, http.StatusBadRequest, "Invalid task_id")
		return
	}
	opt := riskgraph.Options{}
	opt.BlastHops, _ = strconv.Atoi(r.URL.Query().Get("blast_hops"))
	opt.JewelHops, _ = strconv.Atoi(r.URL.Query().Get("jewel_hops"))

	nodes, err := pg.RiskGraphNodes(taskID, 20000)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	findings, err := pg.RiskFindings(taskID, 2000)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	jewelRows, err := pg.ListCrownJewels()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	jewels := make(map[int64]bool, len(jewelRows))
	for _, j := range jewelRows {
		jewels[j.AssetID] = true
	}
	g := riskgraph.Build(nodes)
	ranked := g.Rank(findings, jewels, opt)
	n, e := g.Stats()
	writeJSON(w, http.StatusOK, map[string]any{
		"findings": ranked,
		"graph":    map[string]int{"assets": n, "edges": e, "crown_jewels": len(jewels)},
	})
}
