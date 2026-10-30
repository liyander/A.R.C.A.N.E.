package db

import (
	"database/sql"
	"encoding/json"
	"errors"
	"time"

	"github.com/Autumn-27/artex/secresearch"
)

// ErrAnalysisNotFound is returned when a security analysis row is absent.
var ErrAnalysisNotFound = errors.New("security analysis not found")

// SecurityAnalysis is one stored Security Research run.
type SecurityAnalysis struct {
	ID           int64               `json:"id"`
	TaskID       *int64              `json:"task_id"`
	Target       string              `json:"target"`
	SourceURL    string              `json:"source_url"`
	Status       string              `json:"status"`
	FilesScanned int                 `json:"files_scanned"`
	Counts       map[string]int      `json:"counts"`
	Report       *secresearch.Report `json:"report,omitempty"`
	Summary      string              `json:"summary"`
	CreatedAt    time.Time           `json:"created_at"`
}

// InsertSecurityAnalysis stores a completed analysis and returns it with its ID.
func (d *DB) InsertSecurityAnalysis(taskID *int64, sourceURL string, rep *secresearch.Report) (*SecurityAnalysis, error) {
	counts := rep.Counts()
	countsJSON, _ := json.Marshal(counts)
	repJSON, _ := json.Marshal(rep)
	var id int64
	var created time.Time
	err := d.QueryRow(`INSERT INTO security_analyses
		(task_id, target, source_url, status, files_scanned, counts, report, summary)
		VALUES ($1,$2,$3,'complete',$4,$5,$6,$7)
		RETURNING id, created_at`,
		taskID, rep.Target, sourceURL, rep.FilesScanned, string(countsJSON), string(repJSON), rep.Summary,
	).Scan(&id, &created)
	if err != nil {
		return nil, err
	}
	return &SecurityAnalysis{
		ID: id, TaskID: taskID, Target: rep.Target, SourceURL: sourceURL,
		Status: "complete", FilesScanned: rep.FilesScanned, Counts: counts,
		Report: rep, Summary: rep.Summary, CreatedAt: created,
	}, nil
}

// ListSecurityAnalyses returns analyses newest first, without the full report body.
func (d *DB) ListSecurityAnalyses(taskID *int64, limit int) ([]*SecurityAnalysis, error) {
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	var (
		rows *sql.Rows
		err  error
	)
	base := `SELECT id, task_id, target, source_url, status, files_scanned, counts, summary, created_at
		FROM security_analyses `
	if taskID != nil {
		rows, err = d.Query(base+`WHERE task_id = $1 ORDER BY id DESC LIMIT $2`, *taskID, limit)
	} else {
		rows, err = d.Query(base+`ORDER BY id DESC LIMIT $1`, limit)
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*SecurityAnalysis
	for rows.Next() {
		a := &SecurityAnalysis{}
		var countsRaw []byte
		if err := rows.Scan(&a.ID, &a.TaskID, &a.Target, &a.SourceURL, &a.Status,
			&a.FilesScanned, &countsRaw, &a.Summary, &a.CreatedAt); err != nil {
			return nil, err
		}
		_ = json.Unmarshal(countsRaw, &a.Counts)
		out = append(out, a)
	}
	return out, rows.Err()
}

// GetSecurityAnalysis returns one analysis including its full report.
func (d *DB) GetSecurityAnalysis(id int64) (*SecurityAnalysis, error) {
	a := &SecurityAnalysis{}
	var countsRaw, repRaw []byte
	err := d.QueryRow(`SELECT id, task_id, target, source_url, status, files_scanned, counts, report, summary, created_at
		FROM security_analyses WHERE id = $1`, id).
		Scan(&a.ID, &a.TaskID, &a.Target, &a.SourceURL, &a.Status, &a.FilesScanned, &countsRaw, &repRaw, &a.Summary, &a.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrAnalysisNotFound
	}
	if err != nil {
		return nil, err
	}
	_ = json.Unmarshal(countsRaw, &a.Counts)
	a.Report = &secresearch.Report{}
	_ = json.Unmarshal(repRaw, a.Report)
	return a, nil
}

// DeleteSecurityAnalysis removes one analysis.
func (d *DB) DeleteSecurityAnalysis(id int64) error {
	res, err := d.Exec(`DELETE FROM security_analyses WHERE id = $1`, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrAnalysisNotFound
	}
	return nil
}
