package db

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/Autumn-27/artex/assessdiff"
)

// ErrSnapshotNotFound is returned for a missing assessment snapshot.
var ErrSnapshotNotFound = errors.New("assessment snapshot not found")

// AssessmentSnapshot is a frozen assessment state.
type AssessmentSnapshot struct {
	ID        int64             `json:"id"`
	TaskID    *int64            `json:"task_id"`
	Label     string            `json:"label"`
	Counts    map[string]int    `json:"counts"`
	Total     int               `json:"total"`
	Items     []assessdiff.Item `json:"items,omitempty"`
	CreatedAt time.Time         `json:"created_at"`
}

// closedFindingStatuses are triage states that mean "no longer open".
const closedFindingStatuses = `'fixed','resolved','false_positive','duplicate','ignored','risk_accepted'`

// AssessmentItems returns the live open findings — runtime and static — for a
// task, or for everything when taskID is nil.
func (d *DB) AssessmentItems(taskID *int64) ([]assessdiff.Item, error) {
	var items []assessdiff.Item
	rows, err := d.Query(`SELECT id, vulnclass, name, severity, status, asset_ids FROM findings
		WHERE status NOT IN (`+closedFindingStatuses+`) AND ($1::bigint IS NULL OR task_id = $1)
		ORDER BY id LIMIT 20000`, taskID)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var id int64
		var class, name, sev, status string
		var raw []byte
		if err := rows.Scan(&id, &class, &name, &sev, &status, &raw); err != nil {
			rows.Close()
			return nil, err
		}
		var nums []json.Number
		_ = json.Unmarshal(raw, &nums)
		ids := make([]int64, 0, len(nums))
		for _, n := range nums {
			if v, err := strconv.ParseInt(n.String(), 10, 64); err == nil {
				ids = append(ids, v)
			}
		}
		title := name
		if title == "" {
			title = class
		}
		items = append(items, assessdiff.Item{
			Key: assessdiff.FindingKey(class, name, ids), Kind: assessdiff.KindFinding,
			Ref: id, Title: title, Severity: sev, Status: status,
		})
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}

	rows, err = d.Query(`SELECT id, fingerprint, message, file_path, start_line, severity, status FROM sast_findings
		WHERE status <> 'false_positive' AND ($1::bigint IS NULL OR task_id = $1)
		ORDER BY id LIMIT 20000`, taskID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		var fp, msg, file, sev, status string
		var line int
		if err := rows.Scan(&id, &fp, &msg, &file, &line, &sev, &status); err != nil {
			return nil, err
		}
		items = append(items, assessdiff.Item{
			Key: assessdiff.StaticKey(fp), Kind: assessdiff.KindStatic, Ref: id,
			Title: fmt.Sprintf("%s (%s:%d)", msg, file, line), Severity: sev, Status: status,
		})
	}
	return items, rows.Err()
}

func severityCounts(items []assessdiff.Item) map[string]int {
	m := map[string]int{}
	for _, it := range items {
		m[strings.ToLower(it.Severity)]++
	}
	return m
}

// InsertSnapshot captures the given items.
func (d *DB) InsertSnapshot(taskID *int64, label string, items []assessdiff.Item) (*AssessmentSnapshot, error) {
	if items == nil {
		items = []assessdiff.Item{}
	}
	counts := severityCounts(items)
	cj, _ := json.Marshal(counts)
	ij, _ := json.Marshal(items)
	s := &AssessmentSnapshot{TaskID: taskID, Label: label, Counts: counts, Total: len(items), Items: items}
	err := d.QueryRow(`INSERT INTO assessment_snapshots (task_id, label, counts, items) VALUES ($1,$2,$3,$4)
		RETURNING id, created_at`, taskID, label, string(cj), string(ij)).Scan(&s.ID, &s.CreatedAt)
	if err != nil {
		return nil, err
	}
	return s, nil
}

// ListSnapshots returns snapshots newest first, without items.
func (d *DB) ListSnapshots(taskID *int64, limit int) ([]AssessmentSnapshot, error) {
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	rows, err := d.Query(`SELECT id, task_id, label, counts, jsonb_array_length(items), created_at FROM assessment_snapshots
		WHERE ($1::bigint IS NULL OR task_id = $1) ORDER BY id DESC LIMIT $2`, taskID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []AssessmentSnapshot
	for rows.Next() {
		var s AssessmentSnapshot
		var cj []byte
		if err := rows.Scan(&s.ID, &s.TaskID, &s.Label, &cj, &s.Total, &s.CreatedAt); err != nil {
			return nil, err
		}
		_ = json.Unmarshal(cj, &s.Counts)
		out = append(out, s)
	}
	return out, rows.Err()
}

// GetSnapshot returns one snapshot with its items.
func (d *DB) GetSnapshot(id int64) (*AssessmentSnapshot, error) {
	var s AssessmentSnapshot
	var cj, ij []byte
	err := d.QueryRow(`SELECT id, task_id, label, counts, items, created_at FROM assessment_snapshots WHERE id = $1`, id).
		Scan(&s.ID, &s.TaskID, &s.Label, &cj, &ij, &s.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrSnapshotNotFound
	}
	if err != nil {
		return nil, err
	}
	_ = json.Unmarshal(cj, &s.Counts)
	_ = json.Unmarshal(ij, &s.Items)
	s.Total = len(s.Items)
	return &s, nil
}

// DeleteSnapshot removes one snapshot.
func (d *DB) DeleteSnapshot(id int64) error {
	res, err := d.Exec(`DELETE FROM assessment_snapshots WHERE id = $1`, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrSnapshotNotFound
	}
	return nil
}

// StaticGateItems looks up static findings by fingerprint (whether they were
// just inserted or imported earlier) with their exploit-confirmation state.
func (d *DB) StaticGateItems(fingerprints []string) ([]assessdiff.GateItem, error) {
	var out []assessdiff.GateItem
	for start := 0; start < len(fingerprints); start += vulnBatch {
		end := min(start+vulnBatch, len(fingerprints))
		chunk := fingerprints[start:end]
		args := make([]any, len(chunk))
		ph := make([]string, len(chunk))
		for i, fp := range chunk {
			args[i] = fp
			ph[i] = "$" + strconv.Itoa(i+1)
		}
		rows, err := d.Query(`SELECT s.id, s.fingerprint, s.message, s.file_path, s.start_line, s.severity, s.status,
			COUNT(c.id) FILTER (WHERE c.status = 'confirmed')
			FROM sast_findings s LEFT JOIN finding_correlations c ON c.sast_id = s.id
			WHERE s.fingerprint IN (`+strings.Join(ph, ",")+`)
			GROUP BY s.id`, args...)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var g assessdiff.GateItem
			var fp, msg, file string
			var line, confirmedLinks int
			if err := rows.Scan(&g.Ref, &fp, &msg, &file, &line, &g.Severity, &g.Status, &confirmedLinks); err != nil {
				rows.Close()
				return nil, err
			}
			if g.Status == SASTFalsePositive {
				continue // triaged away: never blocks
			}
			g.Key = assessdiff.StaticKey(fp)
			g.Kind = assessdiff.KindStatic
			g.Title = fmt.Sprintf("%s (%s:%d)", msg, file, line)
			g.Confirmed = g.Status == SASTConfirmed || confirmedLinks > 0
			out = append(out, g)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return nil, err
		}
	}
	return out, nil
}
