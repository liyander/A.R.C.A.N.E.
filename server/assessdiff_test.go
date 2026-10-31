package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"testing"
	"time"
)

func TestAssessmentSnapshotDiffAndCIGate(t *testing.T) {
	m, do, _ := setupSecServer(t)
	task, err := m.CreateTask("continuous assessment", "goal", nil, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	taskID, _ := strconv.ParseInt(task.ID, 10, 64)
	defer m.pg.DeleteTask(taskID)
	tag := fmt.Sprintf("%d", time.Now().UnixNano())

	addFinding := func(name, sev string) int64 {
		t.Helper()
		var id int64
		if err := m.pg.QueryRow(`INSERT INTO findings (task_id, vulnclass, name, severity) VALUES ($1,'SQL Injection',$2,$3) RETURNING id`,
			taskID, name+" "+tag, sev).Scan(&id); err != nil {
			t.Fatal(err)
		}
		return id
	}
	a := addFinding("old issue", "high")

	rec := do(http.MethodPost, "/api/assess/snapshots", `{"task_id":`+task.ID+`,"label":"week 1"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("snapshot: %d %s", rec.Code, rec.Body.String())
	}
	var snap struct {
		ID    int64 `json:"id"`
		Total int   `json:"total"`
	}
	json.Unmarshal(rec.Body.Bytes(), &snap)
	if snap.ID == 0 || snap.Total != 1 {
		t.Fatalf("snapshot body: %s", rec.Body.String())
	}

	// Week 2: the old issue is fixed, a new one appears.
	if _, err := m.pg.Exec(`UPDATE findings SET status='fixed' WHERE id=$1`, a); err != nil {
		t.Fatal(err)
	}
	addFinding("new issue", "critical")

	rec = do(http.MethodGet, fmt.Sprintf("/api/assess/diff?from=%d", snap.ID), "")
	if rec.Code != http.StatusOK {
		t.Fatalf("diff: %d %s", rec.Code, rec.Body.String())
	}
	var diff struct {
		Diff struct {
			Counts map[string]int `json:"counts"`
			New    []struct {
				Title string `json:"title"`
			} `json:"new"`
		} `json:"diff"`
	}
	json.Unmarshal(rec.Body.Bytes(), &diff)
	if diff.Diff.Counts["new"] != 1 || diff.Diff.Counts["fixed"] != 1 || diff.Diff.New[0].Title != "new issue "+tag {
		t.Fatalf("diff wrong: %s", rec.Body.String())
	}

	// CI gate with one high-severity static result.
	sarif := `{"version":"2.1.0","runs":[{"tool":{"driver":{"name":"semgrep","rules":[{"id":"R` + tag + `","properties":{"tags":["CWE-89"],"security-severity":"8.0"}}]}},
	 "results":[{"ruleId":"R` + tag + `","level":"error","message":{"text":"tainted ` + tag + `"},
	 "locations":[{"physicalLocation":{"artifactLocation":{"uri":"src/Dao.java"},"region":{"startLine":9}}}]}]}]}`
	gate := func(query string) (bool, string) {
		t.Helper()
		rec := do(http.MethodPost, "/api/ci/gate?task_id="+task.ID+query, sarif)
		if rec.Code != http.StatusOK {
			t.Fatalf("gate%s: %d %s", query, rec.Code, rec.Body.String())
		}
		var v struct {
			Pass bool `json:"pass"`
		}
		json.Unmarshal(rec.Body.Bytes(), &v)
		return v.Pass, rec.Body.String()
	}
	if pass, body := gate("&fail_on=high"); pass {
		t.Fatalf("high static finding should fail the default gate: %s", body)
	}
	if pass, body := gate("&fail_on=critical"); !pass {
		t.Fatalf("high finding should pass a critical-only gate: %s", body)
	}
	if pass, body := gate("&fail_on=high&only_confirmed=1"); !pass {
		t.Fatalf("unconfirmed finding should pass an only_confirmed gate: %s", body)
	}
	// Baseline that already contains the static finding: only_new passes.
	rec = do(http.MethodPost, "/api/assess/snapshots", `{"task_id":`+task.ID+`,"label":"baseline"}`)
	var base struct {
		ID int64 `json:"id"`
	}
	json.Unmarshal(rec.Body.Bytes(), &base)
	if pass, body := gate(fmt.Sprintf("&fail_on=high&only_new=1&baseline=%d", base.ID)); !pass {
		t.Fatalf("finding in baseline should pass only_new gate: %s", body)
	}
	if rec := do(http.MethodPost, "/api/ci/gate?only_new=1", sarif); rec.Code != http.StatusBadRequest {
		t.Fatalf("only_new without baseline should be rejected, got %d", rec.Code)
	}

	if rec := do(http.MethodGet, "/api/assess/snapshots?task_id="+task.ID, ""); rec.Code != http.StatusOK {
		t.Fatalf("list: %d", rec.Code)
	}
	if rec := do(http.MethodDelete, fmt.Sprintf("/api/assess/snapshots/%d", snap.ID), ""); rec.Code != http.StatusOK {
		t.Fatalf("delete: %d", rec.Code)
	}
}
