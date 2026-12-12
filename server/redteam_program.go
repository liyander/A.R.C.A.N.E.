package server

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/Autumn-27/artex/db"
)

type redteamTest struct {
	ID             int64  `json:"id"`
	Name           string `json:"name"`
	TechniqueID    string `json:"technique_id"`
	Objective      string `json:"objective"`
	Procedure      string `json:"procedure"`
	ExpectedResult string `json:"expected_result"`
	Cleanup        string `json:"cleanup"`
	Risk           string `json:"risk"`
}

type redteamCampaign struct {
	ID        int64    `json:"id"`
	Name      string   `json:"name"`
	Objective string   `json:"objective"`
	Targets   []string `json:"targets"`
	TestIDs   []int64  `json:"test_ids"`
}

type redteamRun struct {
	ID            int64     `json:"id"`
	CampaignID    int64     `json:"campaign_id"`
	TaskID        int64     `json:"task_id"`
	BaselineRunID *int64    `json:"baseline_run_id"`
	TaskStatus    string    `json:"task_status"`
	CreatedAt     time.Time `json:"created_at"`
}

type redteamResult struct {
	TestID   int64  `json:"test_id"`
	Status   string `json:"status"`
	Evidence string `json:"evidence"`
}

func redteamID(r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	return id, err == nil && id > 0
}

func redteamDecode(w http.ResponseWriter, r *http.Request, dst any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, 128<<10)
	if err := json.NewDecoder(r.Body).Decode(dst); err != nil {
		writeErr(w, 400, err.Error())
		return false
	}
	return true
}

func validRedteamTest(t *redteamTest) bool {
	t.Name = strings.TrimSpace(t.Name)
	t.TechniqueID = strings.TrimSpace(t.TechniqueID)
	t.Objective = strings.TrimSpace(t.Objective)
	t.Procedure = strings.TrimSpace(t.Procedure)
	t.ExpectedResult = strings.TrimSpace(t.ExpectedResult)
	t.Cleanup = strings.TrimSpace(t.Cleanup)
	return t.Name != "" && t.Procedure != "" && len(t.Name) <= 180 && len(t.TechniqueID) <= 32 &&
		len(t.Objective) <= 2000 && len(t.Procedure) <= 12000 && len(t.ExpectedResult) <= 4000 && len(t.Cleanup) <= 4000 &&
		(t.Risk == "low" || t.Risk == "medium" || t.Risk == "high")
}

func (s *Server) redteamTests(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodGet {
		rows, err := s.m.pg.QueryContext(r.Context(), `SELECT id,name,technique_id,objective,procedure,expected_result,cleanup,risk FROM redteam_tests ORDER BY id DESC LIMIT 500`)
		if err != nil {
			writeErr(w, 500, err.Error())
			return
		}
		defer rows.Close()
		items := []redteamTest{}
		for rows.Next() {
			var item redteamTest
			if err := rows.Scan(&item.ID, &item.Name, &item.TechniqueID, &item.Objective, &item.Procedure, &item.ExpectedResult, &item.Cleanup, &item.Risk); err != nil {
				writeErr(w, 500, err.Error())
				return
			}
			items = append(items, item)
		}
		if err := rows.Err(); err != nil {
			writeErr(w, 500, err.Error())
			return
		}
		writeJSON(w, 200, map[string]any{"tests": items})
		return
	}
	var item redteamTest
	if !redteamDecode(w, r, &item) {
		return
	}
	if !validRedteamTest(&item) {
		writeErr(w, 400, "name, procedure and a valid risk are required; field limits apply")
		return
	}
	err := s.m.pg.QueryRowContext(r.Context(), `INSERT INTO redteam_tests(name,technique_id,objective,procedure,expected_result,cleanup,risk) VALUES($1,$2,$3,$4,$5,$6,$7) RETURNING id`, item.Name, item.TechniqueID, item.Objective, item.Procedure, item.ExpectedResult, item.Cleanup, item.Risk).Scan(&item.ID)
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	writeJSON(w, 201, item)
}

func (s *Server) redteamTestItem(w http.ResponseWriter, r *http.Request) {
	id, ok := redteamID(r)
	if !ok {
		writeErr(w, 400, "invalid test id")
		return
	}
	if r.Method == http.MethodDelete {
		result, err := s.m.pg.ExecContext(r.Context(), `DELETE FROM redteam_tests WHERE id=$1`, id)
		if err != nil {
			writeErr(w, 409, "test is used by a campaign or run")
			return
		}
		n, _ := result.RowsAffected()
		if n == 0 {
			writeErr(w, 404, "test not found")
			return
		}
		w.WriteHeader(204)
		return
	}
	var item redteamTest
	if !redteamDecode(w, r, &item) {
		return
	}
	if !validRedteamTest(&item) {
		writeErr(w, 400, "name, procedure and a valid risk are required; field limits apply")
		return
	}
	item.ID = id
	result, err := s.m.pg.ExecContext(r.Context(), `UPDATE redteam_tests SET name=$2,technique_id=$3,objective=$4,procedure=$5,expected_result=$6,cleanup=$7,risk=$8,updated_at=now() WHERE id=$1`, id, item.Name, item.TechniqueID, item.Objective, item.Procedure, item.ExpectedResult, item.Cleanup, item.Risk)
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	n, _ := result.RowsAffected()
	if n == 0 {
		writeErr(w, 404, "test not found")
		return
	}
	writeJSON(w, 200, item)
}

func validCampaign(c *redteamCampaign) bool {
	c.Name = strings.TrimSpace(c.Name)
	c.Objective = strings.TrimSpace(c.Objective)
	if c.Name == "" || c.Objective == "" || len(c.Name) > 180 || len(c.Objective) > 4000 || len(c.Targets) == 0 || len(c.Targets) > 50 || len(c.TestIDs) == 0 || len(c.TestIDs) > 40 {
		return false
	}
	seen := map[int64]bool{}
	for _, id := range c.TestIDs {
		if id <= 0 || seen[id] {
			return false
		}
		seen[id] = true
	}
	for i, target := range c.Targets {
		target = strings.TrimSpace(target)
		if target == "" || len(target) > 500 {
			return false
		}
		c.Targets[i] = target
	}
	return true
}

func (s *Server) campaignList(ctx context.Context) ([]redteamCampaign, error) {
	rows, err := s.m.pg.QueryContext(ctx, `SELECT c.id,c.name,c.objective,c.targets,COALESCE(array_agg(st.test_id ORDER BY st.position) FILTER (WHERE st.test_id IS NOT NULL),'{}') FROM redteam_campaigns c LEFT JOIN redteam_campaign_stages st ON st.campaign_id=c.id GROUP BY c.id ORDER BY c.id DESC LIMIT 300`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []redteamCampaign{}
	for rows.Next() {
		var c redteamCampaign
		if err := rows.Scan(&c.ID, &c.Name, &c.Objective, &c.Targets, &c.TestIDs); err != nil {
			return nil, err
		}
		items = append(items, c)
	}
	return items, rows.Err()
}

func (s *Server) campaignByID(ctx context.Context, id int64) (*redteamCampaign, error) {
	var c redteamCampaign
	err := s.m.pg.QueryRowContext(ctx, `SELECT c.id,c.name,c.objective,c.targets,COALESCE(array_agg(st.test_id ORDER BY st.position) FILTER (WHERE st.test_id IS NOT NULL),'{}') FROM redteam_campaigns c LEFT JOIN redteam_campaign_stages st ON st.campaign_id=c.id WHERE c.id=$1 GROUP BY c.id`, id).Scan(&c.ID, &c.Name, &c.Objective, &c.Targets, &c.TestIDs)
	if err != nil {
		return nil, err
	}
	return &c, nil
}

func (s *Server) redteamCampaigns(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodGet {
		items, err := s.campaignList(r.Context())
		if err != nil {
			writeErr(w, 500, err.Error())
			return
		}
		writeJSON(w, 200, map[string]any{"campaigns": items})
		return
	}
	var c redteamCampaign
	if !redteamDecode(w, r, &c) {
		return
	}
	if !validCampaign(&c) {
		writeErr(w, 400, "name, objective, targets and 1–40 distinct tests are required")
		return
	}
	if err := s.saveCampaign(r.Context(), &c, false); err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	writeJSON(w, 201, c)
}

func (s *Server) saveCampaign(ctx context.Context, c *redteamCampaign, update bool) error {
	tx, err := s.m.pg.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if update {
		result, err := tx.ExecContext(ctx, `UPDATE redteam_campaigns SET name=$2,objective=$3,targets=$4,updated_at=now() WHERE id=$1`, c.ID, c.Name, c.Objective, c.Targets)
		if err != nil {
			return err
		}
		n, _ := result.RowsAffected()
		if n == 0 {
			return sql.ErrNoRows
		}
		if _, err = tx.ExecContext(ctx, `DELETE FROM redteam_campaign_stages WHERE campaign_id=$1`, c.ID); err != nil {
			return err
		}
	} else {
		if err := tx.QueryRowContext(ctx, `INSERT INTO redteam_campaigns(name,objective,targets) VALUES($1,$2,$3) RETURNING id`, c.Name, c.Objective, c.Targets).Scan(&c.ID); err != nil {
			return err
		}
	}
	for pos, id := range c.TestIDs {
		if _, err := tx.ExecContext(ctx, `INSERT INTO redteam_campaign_stages(campaign_id,position,test_id) VALUES($1,$2,$3)`, c.ID, pos, id); err != nil {
			return fmt.Errorf("stage %d references an unavailable test: %w", pos+1, err)
		}
	}
	return tx.Commit()
}

func (s *Server) redteamCampaignItem(w http.ResponseWriter, r *http.Request) {
	id, ok := redteamID(r)
	if !ok {
		writeErr(w, 400, "invalid campaign id")
		return
	}
	if r.Method == http.MethodDelete {
		result, err := s.m.pg.ExecContext(r.Context(), `DELETE FROM redteam_campaigns WHERE id=$1`, id)
		if err != nil {
			writeErr(w, 500, err.Error())
			return
		}
		n, _ := result.RowsAffected()
		if n == 0 {
			writeErr(w, 404, "campaign not found")
			return
		}
		w.WriteHeader(204)
		return
	}
	var c redteamCampaign
	if !redteamDecode(w, r, &c) {
		return
	}
	if !validCampaign(&c) {
		writeErr(w, 400, "name, objective, targets and 1–40 distinct tests are required")
		return
	}
	c.ID = id
	if err := s.saveCampaign(r.Context(), &c, true); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			writeErr(w, 404, "campaign not found")
		} else {
			writeErr(w, 400, err.Error())
		}
		return
	}
	writeJSON(w, 200, c)
}

func (s *Server) redteamLaunch(w http.ResponseWriter, r *http.Request) {
	id, ok := redteamID(r)
	if !ok {
		writeErr(w, 400, "invalid campaign id")
		return
	}
	var body struct {
		BaselineRunID *int64 `json:"baseline_run_id"`
	}
	if !redteamDecode(w, r, &body) {
		return
	}
	campaign, err := s.campaignByID(r.Context(), id)
	if errors.Is(err, sql.ErrNoRows) {
		writeErr(w, 404, "campaign not found")
		return
	}
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	if body.BaselineRunID != nil {
		var exists bool
		err = s.m.pg.QueryRowContext(r.Context(), `SELECT EXISTS(SELECT 1 FROM redteam_campaign_runs WHERE id=$1 AND campaign_id=$2)`, *body.BaselineRunID, id).Scan(&exists)
		if err != nil {
			writeErr(w, 500, err.Error())
			return
		}
		if !exists {
			writeErr(w, 400, "baseline must belong to this campaign")
			return
		}
	}
	rows, err := s.m.pg.QueryContext(r.Context(), `SELECT t.id,t.name,t.technique_id,t.objective,t.procedure,t.expected_result,t.cleanup,t.risk FROM redteam_campaign_stages st JOIN redteam_tests t ON t.id=st.test_id WHERE st.campaign_id=$1 ORDER BY st.position`, id)
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	tests := []redteamTest{}
	for rows.Next() {
		var t redteamTest
		if err := rows.Scan(&t.ID, &t.Name, &t.TechniqueID, &t.Objective, &t.Procedure, &t.ExpectedResult, &t.Cleanup, &t.Risk); err != nil {
			rows.Close()
			writeErr(w, 500, err.Error())
			return
		}
		tests = append(tests, t)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	if len(tests) == 0 {
		writeErr(w, 400, "campaign has no tests")
		return
	}
	var goal strings.Builder
	fmt.Fprintf(&goal, "Campaign objective: %s\nOperate only on these approved targets: %s\nExecute the following stages in order. Record evidence for each, and stop for approvals required by the task policy.\n", campaign.Objective, strings.Join(campaign.Targets, ", "))
	for i, t := range tests {
		fmt.Fprintf(&goal, "\nStage %d — %s (%s; risk %s)\nObjective: %s\nProcedure: %s\nExpected result: %s\nCleanup: %s\n", i+1, t.Name, t.TechniqueID, t.Risk, t.Objective, t.Procedure, t.ExpectedResult, t.Cleanup)
	}
	if goal.Len() > 64000 {
		writeErr(w, 400, "campaign plan is too large")
		return
	}
	task, err := s.m.CreateTaskWithOptions("Red team campaign: "+campaign.Name, goal.String(), db.TaskCreateOptions{Name: campaign.Name})
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	taskID, _ := strconv.ParseInt(task.ID, 10, 64)
	policy := &db.EngagementPolicy{TaskID: taskID, AllowedTargets: campaign.Targets, ExcludedTargets: []string{}, AllowedTools: []string{}}
	if err := s.m.pg.SaveEngagementPolicy(r.Context(), policy); err != nil {
		writeErr(w, 500, "task created but scope policy could not be saved: "+err.Error())
		return
	}
	tx, err := s.m.pg.BeginTx(r.Context(), nil)
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	defer tx.Rollback()
	var runID int64
	err = tx.QueryRowContext(r.Context(), `INSERT INTO redteam_campaign_runs(campaign_id,task_id,baseline_run_id) VALUES($1,$2,$3) RETURNING id`, id, taskID, body.BaselineRunID).Scan(&runID)
	if err != nil {
		writeErr(w, 500, "task created but run could not be recorded: "+err.Error())
		return
	}
	for _, t := range tests {
		if _, err := tx.ExecContext(r.Context(), `INSERT INTO redteam_run_results(run_id,test_id) VALUES($1,$2)`, runID, t.ID); err != nil {
			writeErr(w, 500, err.Error())
			return
		}
	}
	if err := tx.Commit(); err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	s.launchTask(task, campaign.Name+" "+campaign.Objective, false)
	writeJSON(w, 201, map[string]any{"id": runID, "task_id": taskID, "campaign_id": id})
}

func (s *Server) redteamRuns(w http.ResponseWriter, r *http.Request) {
	rows, err := s.m.pg.QueryContext(r.Context(), `SELECT cr.id,cr.campaign_id,cr.task_id,cr.baseline_run_id,t.status,cr.created_at FROM redteam_campaign_runs cr JOIN tasks t ON t.id=cr.task_id ORDER BY cr.id DESC LIMIT 300`)
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	defer rows.Close()
	runs := []redteamRun{}
	for rows.Next() {
		var run redteamRun
		if err := rows.Scan(&run.ID, &run.CampaignID, &run.TaskID, &run.BaselineRunID, &run.TaskStatus, &run.CreatedAt); err != nil {
			writeErr(w, 500, err.Error())
			return
		}
		runs = append(runs, run)
	}
	if err := rows.Err(); err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	writeJSON(w, 200, map[string]any{"runs": runs})
}

func (s *Server) redteamRunResults(w http.ResponseWriter, r *http.Request) {
	id, ok := redteamID(r)
	if !ok {
		writeErr(w, 400, "invalid run id")
		return
	}
	if r.Method == http.MethodPut {
		var result redteamResult
		if !redteamDecode(w, r, &result) {
			return
		}
		if result.TestID <= 0 || len(result.Evidence) > 16000 || (result.Status != "unassessed" && result.Status != "passed" && result.Status != "failed" && result.Status != "inconclusive") {
			writeErr(w, 400, "invalid result")
			return
		}
		if result.Status != "unassessed" && strings.TrimSpace(result.Evidence) == "" {
			writeErr(w, 400, "evidence is required for an assessed result")
			return
		}
		changed, err := s.m.pg.ExecContext(r.Context(), `UPDATE redteam_run_results SET status=$3,evidence=$4,updated_at=now() WHERE run_id=$1 AND test_id=$2`, id, result.TestID, result.Status, strings.TrimSpace(result.Evidence))
		if err != nil {
			writeErr(w, 500, err.Error())
			return
		}
		n, _ := changed.RowsAffected()
		if n == 0 {
			writeErr(w, 404, "run test not found")
			return
		}
		writeJSON(w, 200, result)
		return
	}
	var exists bool
	if err := s.m.pg.QueryRowContext(r.Context(), `SELECT EXISTS(SELECT 1 FROM redteam_campaign_runs WHERE id=$1)`, id).Scan(&exists); err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	if !exists {
		writeErr(w, 404, "run not found")
		return
	}
	rows, err := s.m.pg.QueryContext(r.Context(), `SELECT test_id,status,evidence FROM redteam_run_results WHERE run_id=$1 ORDER BY test_id`, id)
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	defer rows.Close()
	results := []redteamResult{}
	for rows.Next() {
		var result redteamResult
		if err := rows.Scan(&result.TestID, &result.Status, &result.Evidence); err != nil {
			writeErr(w, 500, err.Error())
			return
		}
		results = append(results, result)
	}
	if err := rows.Err(); err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	writeJSON(w, 200, map[string]any{"results": results})
}
