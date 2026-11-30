package server

import (
	"database/sql"
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/Autumn-27/artex/db"
)

func (s *Server) engagementPolicy(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		writeErr(w, 400, "invalid task id")
		return
	}
	if s.m.ResolveTask(strconv.FormatInt(id, 10)) == nil {
		writeErr(w, 404, "task not found")
		return
	}
	if r.Method == http.MethodGet {
		p, err := s.m.pg.GetEngagementPolicy(r.Context(), id)
		if errors.Is(err, sql.ErrNoRows) {
			p = &db.EngagementPolicy{TaskID: id, AllowedTargets: []string{}, ExcludedTargets: []string{}, AllowedTools: []string{}}
		} else if err != nil {
			writeErr(w, 500, err.Error())
			return
		}
		writeJSON(w, 200, p)
		return
	}
	var p db.EngagementPolicy
	r.Body = http.MaxBytesReader(w, r.Body, 64<<10)
	if err := decode(r, &p); err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	if len(p.AllowedTargets) > 200 || len(p.ExcludedTargets) > 200 || len(p.AllowedTools) > 200 {
		writeErr(w, 400, "too many policy entries")
		return
	}
	clean := func(in []string) []string {
		out := []string{}
		seen := map[string]bool{}
		for _, v := range in {
			v = strings.TrimSpace(v)
			if v != "" && !seen[v] {
				out = append(out, v)
				seen[v] = true
			}
		}
		return out
	}
	p.AllowedTargets = clean(p.AllowedTargets)
	p.ExcludedTargets = clean(p.ExcludedTargets)
	p.AllowedTools = clean(p.AllowedTools)
	for _, items := range [][]string{p.AllowedTargets, p.ExcludedTargets, p.AllowedTools} {
		for _, v := range items {
			if len(v) > 500 {
				writeErr(w, 400, "policy entry too long")
				return
			}
		}
	}
	if p.StartsAt != nil && p.EndsAt != nil && !p.EndsAt.After(*p.StartsAt) {
		writeErr(w, 400, "end must be after start")
		return
	}
	p.TaskID = id
	if err := s.m.pg.SaveEngagementPolicy(r.Context(), &p); err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	writeJSON(w, 200, p)
}
