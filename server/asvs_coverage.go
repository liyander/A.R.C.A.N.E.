package server

import (
	"embed"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"time"
)

//go:embed asvs_5_0_0.json
var asvsCatalogFS embed.FS

type asvsRequirement struct {
	ChapterID   string `json:"chapter_id"`
	ChapterName string `json:"chapter_name"`
	SectionID   string `json:"section_id"`
	SectionName string `json:"section_name"`
	ID          string `json:"req_id"`
	Description string `json:"req_description"`
	Level       string `json:"L"`
}
type asvsCoverage struct {
	TaskID        int64     `json:"task_id"`
	RequirementID string    `json:"requirement_id"`
	Target        string    `json:"target"`
	Status        string    `json:"status"`
	Evidence      string    `json:"evidence"`
	UpdatedAt     time.Time `json:"updated_at"`
}

func asvsRequirements() ([]asvsRequirement, error) {
	data, err := asvsCatalogFS.ReadFile("asvs_5_0_0.json")
	if err != nil {
		return nil, err
	}
	var catalog struct {
		Requirements []asvsRequirement `json:"requirements"`
	}
	err = json.Unmarshal(data, &catalog)
	return catalog.Requirements, err
}
func (s *Server) asvsCatalog(w http.ResponseWriter, r *http.Request) {
	requirements, err := asvsRequirements()
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	writeJSON(w, 200, map[string]any{"version": "5.0.0", "source": "https://github.com/OWASP/ASVS/releases/tag/v5.0.0", "requirements": requirements})
}
func (s *Server) asvsCoverage(w http.ResponseWriter, r *http.Request) {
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
		rows, err := s.m.pg.QueryContext(r.Context(), `SELECT task_id,requirement_id,target,status,evidence,updated_at FROM task_asvs_coverage WHERE task_id=$1 ORDER BY requirement_id,target`, id)
		if err != nil {
			writeErr(w, 500, err.Error())
			return
		}
		defer rows.Close()
		out := []asvsCoverage{}
		for rows.Next() {
			var v asvsCoverage
			if err := rows.Scan(&v.TaskID, &v.RequirementID, &v.Target, &v.Status, &v.Evidence, &v.UpdatedAt); err != nil {
				writeErr(w, 500, err.Error())
				return
			}
			out = append(out, v)
		}
		if err := rows.Err(); err != nil {
			writeErr(w, 500, err.Error())
			return
		}
		writeJSON(w, 200, out)
		return
	}
	var body asvsCoverage
	r.Body = http.MaxBytesReader(w, r.Body, 64<<10)
	if err := decode(r, &body); err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	body.RequirementID = strings.TrimSpace(body.RequirementID)
	body.Target = strings.TrimSpace(body.Target)
	body.Evidence = strings.TrimSpace(body.Evidence)
	valid := false
	requirements, err := asvsRequirements()
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	for _, req := range requirements {
		if req.ID == body.RequirementID {
			valid = true
			break
		}
	}
	if !valid || len(body.Target) > 500 || len(body.Evidence) > 10000 {
		writeErr(w, 400, "invalid requirement, target, or evidence")
		return
	}
	switch body.Status {
	case "untested", "testing", "passed", "failed", "not_applicable":
	default:
		writeErr(w, 400, "invalid status")
		return
	}
	if body.Status == "passed" || body.Status == "failed" {
		if body.Evidence == "" {
			writeErr(w, 400, "evidence required for assessed requirements")
			return
		}
	}
	err = s.m.pg.QueryRowContext(r.Context(), `INSERT INTO task_asvs_coverage(task_id,requirement_id,target,status,evidence) VALUES($1,$2,$3,$4,$5) ON CONFLICT(task_id,requirement_id,target) DO UPDATE SET status=EXCLUDED.status,evidence=EXCLUDED.evidence,updated_at=now() RETURNING updated_at`, id, body.RequirementID, body.Target, body.Status, body.Evidence).Scan(&body.UpdatedAt)
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	body.TaskID = id
	writeJSON(w, 200, body)
}
