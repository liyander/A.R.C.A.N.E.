package db

import (
	"database/sql"
	"encoding/json"
	"errors"
	"time"

	"github.com/Autumn-27/artex/sast"
)

// SAST finding statuses (sast_findings.status).
const (
	SASTUnverified    = "unverified"
	SASTConfirmed     = "confirmed"
	SASTFalsePositive = "false_positive"
)

// Correlation statuses (finding_correlations.status).
const (
	CorrelationSuggested = "suggested"
	CorrelationConfirmed = "confirmed"
	CorrelationRejected  = "rejected"
)

var (
	ErrSASTNotFound        = errors.New("sast finding not found")
	ErrCorrelationNotFound = errors.New("correlation not found")
	ErrCorrelationInvalid  = errors.New("invalid correlation")
)

// SASTFinding is one imported static-analysis result.
type SASTFinding struct {
	ID        int64     `json:"id"`
	TaskID    *int64    `json:"task_id"`
	Tool      string    `json:"tool"`
	RuleID    string    `json:"rule_id"`
	CWE       string    `json:"cwe"`
	Severity  string    `json:"severity"`
	Message   string    `json:"message"`
	FilePath  string    `json:"file_path"`
	StartLine int       `json:"start_line"`
	EndLine   int       `json:"end_line"`
	RouteHint string    `json:"route_hint"`
	ParamHint string    `json:"param_hint"`
	CodeTrace []string  `json:"code_trace"`
	Status    string    `json:"status"`
	CreatedAt time.Time `json:"created_at"`
	// VerifyIntentID is the exploration intent created to verify this finding.
	VerifyIntentID *int64 `json:"verify_intent_id"`
	// Populated by ListSASTFindings: how many runtime findings are linked.
	ConfirmedLinks int `json:"confirmed_links"`
	SuggestedLinks int `json:"suggested_links"`
}

// Correlation links a static finding to a runtime finding.
type Correlation struct {
	ID        int64     `json:"id"`
	SASTID    int64     `json:"sast_id"`
	FindingID int64     `json:"finding_id"`
	Score     int       `json:"score"`
	Method    string    `json:"method"`
	Status    string    `json:"status"`
	Reasons   []string  `json:"reasons"`
	CreatedAt time.Time `json:"created_at"`
	// Joined display fields.
	SASTMessage  string `json:"sast_message,omitempty"`
	SASTCWE      string `json:"sast_cwe,omitempty"`
	SASTFile     string `json:"sast_file,omitempty"`
	SASTLine     int    `json:"sast_line,omitempty"`
	FindingName  string `json:"finding_name,omitempty"`
	FindingClass string `json:"finding_class,omitempty"`
}

const sastCols = `s.id, s.task_id, s.tool, s.rule_id, s.cwe, s.severity, s.message, s.file_path,
       s.start_line, s.end_line, s.route_hint, s.param_hint, s.code_trace, s.status, s.created_at, s.verify_intent_id`

func scanSAST(row interface{ Scan(...any) error }, s *SASTFinding) error {
	var trace string
	if err := row.Scan(&s.ID, &s.TaskID, &s.Tool, &s.RuleID, &s.CWE, &s.Severity, &s.Message,
		&s.FilePath, &s.StartLine, &s.EndLine, &s.RouteHint, &s.ParamHint, &trace, &s.Status, &s.CreatedAt, &s.VerifyIntentID); err != nil {
		return err
	}
	_ = json.Unmarshal([]byte(trace), &s.CodeTrace)
	if s.CodeTrace == nil {
		s.CodeTrace = []string{}
	}
	return nil
}

// ImportSASTResults stores parsed results, skipping ones already imported
// (same fingerprint). It returns the rows inserted and the number skipped.
func (d *DB) ImportSASTResults(taskID *int64, results []sast.Result) (inserted []*SASTFinding, skipped int, err error) {
	for _, r := range results {
		trace, _ := json.Marshal(r.CodeTrace)
		if r.CodeTrace == nil {
			trace = []byte("[]")
		}
		s := &SASTFinding{}
		row := d.QueryRow(`INSERT INTO sast_findings
			(task_id, tool, rule_id, cwe, severity, message, file_path, start_line, end_line,
			 route_hint, param_hint, code_trace, fingerprint)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13)
			ON CONFLICT (fingerprint) DO NOTHING
			RETURNING `+stripAlias(sastCols), taskID, r.Tool, r.RuleID, r.CWE, r.Severity, r.Message,
			r.FilePath, r.StartLine, r.EndLine, r.RouteHint, r.ParamHint, string(trace), r.Fingerprint)
		if e := scanSAST(row, s); e != nil {
			if errors.Is(e, sql.ErrNoRows) {
				skipped++
				continue
			}
			return inserted, skipped, e
		}
		inserted = append(inserted, s)
	}
	return inserted, skipped, nil
}

func stripAlias(cols string) string {
	out := make([]byte, 0, len(cols))
	for i := 0; i < len(cols); i++ {
		if i+1 < len(cols) && cols[i] == 's' && cols[i+1] == '.' {
			i++
			continue
		}
		out = append(out, cols[i])
	}
	return string(out)
}

// ListSASTFindings returns imported findings, newest first, with link counts.
func (d *DB) ListSASTFindings(taskID *int64, limit int) ([]*SASTFinding, error) {
	if limit <= 0 || limit > 1000 {
		limit = 200
	}
	rows, err := d.Query(`SELECT `+sastCols+`,
		COUNT(c.id) FILTER (WHERE c.status = 'confirmed'),
		COUNT(c.id) FILTER (WHERE c.status = 'suggested')
		FROM sast_findings s
		LEFT JOIN finding_correlations c ON c.sast_id = s.id
		WHERE ($1::bigint IS NULL OR s.task_id = $1)
		GROUP BY s.id ORDER BY s.id DESC LIMIT $2`, taskID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []*SASTFinding{}
	for rows.Next() {
		s := &SASTFinding{}
		var trace string
		if err := rows.Scan(&s.ID, &s.TaskID, &s.Tool, &s.RuleID, &s.CWE, &s.Severity, &s.Message,
			&s.FilePath, &s.StartLine, &s.EndLine, &s.RouteHint, &s.ParamHint, &trace, &s.Status, &s.CreatedAt, &s.VerifyIntentID,
			&s.ConfirmedLinks, &s.SuggestedLinks); err != nil {
			return nil, err
		}
		_ = json.Unmarshal([]byte(trace), &s.CodeTrace)
		if s.CodeTrace == nil {
			s.CodeTrace = []string{}
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

// SetSASTStatus changes a static finding's verification status.
func (d *DB) SetSASTStatus(id int64, status string) error {
	switch status {
	case SASTUnverified, SASTConfirmed, SASTFalsePositive:
	default:
		return ErrCorrelationInvalid
	}
	res, err := d.Exec(`UPDATE sast_findings SET status = $2 WHERE id = $1`, id, status)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrSASTNotFound
	}
	return nil
}

// DeleteSASTFinding removes a static finding and its correlations.
func (d *DB) DeleteSASTFinding(id int64) error {
	res, err := d.Exec(`DELETE FROM sast_findings WHERE id = $1`, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrSASTNotFound
	}
	return nil
}

// UpsertCorrelation stores a link. A manual link is confirmed immediately. An
// auto link never downgrades a link a human already confirmed or rejected.
func (d *DB) UpsertCorrelation(sastID, findingID int64, score int, method string, reasons []string) (*Correlation, error) {
	status := CorrelationSuggested
	if method == "manual" {
		status = CorrelationConfirmed
		score = 100
	}
	rj, _ := json.Marshal(reasons)
	if reasons == nil {
		rj = []byte("[]")
	}
	var id int64
	err := d.QueryRow(`INSERT INTO finding_correlations (sast_id, finding_id, score, method, status, reasons)
		VALUES ($1,$2,$3,$4,$5,$6)
		ON CONFLICT (sast_id, finding_id) DO UPDATE SET
			score   = CASE WHEN finding_correlations.method = 'manual' THEN finding_correlations.score ELSE EXCLUDED.score END,
			reasons = CASE WHEN finding_correlations.method = 'manual' THEN finding_correlations.reasons ELSE EXCLUDED.reasons END,
			method  = CASE WHEN EXCLUDED.method = 'manual' THEN 'manual' ELSE finding_correlations.method END,
			status  = CASE WHEN EXCLUDED.method = 'manual' THEN 'confirmed' ELSE finding_correlations.status END
		RETURNING id`, sastID, findingID, score, method, status, string(rj)).Scan(&id)
	if err != nil {
		return nil, err
	}
	if method == "manual" {
		_, _ = d.Exec(`UPDATE sast_findings SET status = 'confirmed' WHERE id = $1 AND status = 'unverified'`, sastID)
	}
	return d.GetCorrelation(id)
}

// GetCorrelation loads one link with joined display fields.
func (d *DB) GetCorrelation(id int64) (*Correlation, error) {
	list, err := d.queryCorrelations(`WHERE c.id = $1`, id)
	if err != nil {
		return nil, err
	}
	if len(list) == 0 {
		return nil, ErrCorrelationNotFound
	}
	return list[0], nil
}

// ListCorrelations returns links, optionally filtered by SAST finding, runtime
// finding or status (empty/0 = no filter).
func (d *DB) ListCorrelations(sastID, findingID int64, status string) ([]*Correlation, error) {
	return d.queryCorrelations(`WHERE ($1::bigint = 0 OR c.sast_id = $1)
		AND ($2::bigint = 0 OR c.finding_id = $2) AND ($3 = '' OR c.status = $3)`, sastID, findingID, status)
}

func (d *DB) queryCorrelations(where string, args ...any) ([]*Correlation, error) {
	rows, err := d.Query(`SELECT c.id, c.sast_id, c.finding_id, c.score, c.method, c.status, c.reasons, c.created_at,
		s.message, s.cwe, s.file_path, s.start_line, f.name, f.vulnclass
		FROM finding_correlations c
		JOIN sast_findings s ON s.id = c.sast_id
		JOIN findings f ON f.id = c.finding_id `+where+` ORDER BY c.score DESC, c.id DESC`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []*Correlation{}
	for rows.Next() {
		c := &Correlation{}
		var reasons string
		if err := rows.Scan(&c.ID, &c.SASTID, &c.FindingID, &c.Score, &c.Method, &c.Status, &reasons, &c.CreatedAt,
			&c.SASTMessage, &c.SASTCWE, &c.SASTFile, &c.SASTLine, &c.FindingName, &c.FindingClass); err != nil {
			return nil, err
		}
		_ = json.Unmarshal([]byte(reasons), &c.Reasons)
		if c.Reasons == nil {
			c.Reasons = []string{}
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// SetCorrelationStatus confirms or rejects a suggested link. Confirming marks
// the static finding as confirmed (a proven runtime exploit exists).
func (d *DB) SetCorrelationStatus(id int64, status string) (*Correlation, error) {
	if status != CorrelationConfirmed && status != CorrelationRejected && status != CorrelationSuggested {
		return nil, ErrCorrelationInvalid
	}
	var sastID int64
	err := d.QueryRow(`UPDATE finding_correlations SET status = $2 WHERE id = $1 RETURNING sast_id`, id, status).Scan(&sastID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrCorrelationNotFound
	}
	if err != nil {
		return nil, err
	}
	if status == CorrelationConfirmed {
		_, _ = d.Exec(`UPDATE sast_findings SET status = 'confirmed' WHERE id = $1 AND status = 'unverified'`, sastID)
	}
	return d.GetCorrelation(id)
}

// DeleteCorrelation removes a link.
func (d *DB) DeleteCorrelation(id int64) error {
	res, err := d.Exec(`DELETE FROM finding_correlations WHERE id = $1`, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrCorrelationNotFound
	}
	return nil
}

// AutoCorrelate scores every static finding (optionally one task's) against the
// runtime findings and stores candidates at or above sast.MinSuggestScore.
// Rejected links are never resurrected. It returns the number of links written.
func (d *DB) AutoCorrelate(taskID *int64) (int, error) {
	statics, err := d.ListSASTFindings(taskID, 1000)
	if err != nil {
		return 0, err
	}
	rows, err := d.Query(`SELECT id, task_id, vulnclass, name, summary, evidence FROM findings
		WHERE status NOT IN ('false_positive','ignored','duplicate') ORDER BY id DESC LIMIT 5000`)
	if err != nil {
		return 0, err
	}
	type rt struct {
		r      sast.Runtime
		taskID *int64
	}
	var runtimes []rt
	for rows.Next() {
		var x rt
		if err := rows.Scan(&x.r.ID, &x.taskID, &x.r.VulnClass, &x.r.Name, &x.r.Summary, &x.r.Evidence); err != nil {
			rows.Close()
			return 0, err
		}
		runtimes = append(runtimes, x)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return 0, err
	}
	written := 0
	for _, s := range statics {
		if s.Status == SASTFalsePositive {
			continue
		}
		sr := sast.Result{CWE: s.CWE, RouteHint: s.RouteHint, ParamHint: s.ParamHint}
		for _, x := range runtimes {
			m := sast.Score(sr, s.TaskID, x.r, x.taskID)
			if m.Score < sast.MinSuggestScore {
				continue
			}
			var rejected bool
			_ = d.QueryRow(`SELECT status = 'rejected' FROM finding_correlations WHERE sast_id=$1 AND finding_id=$2`,
				s.ID, m.FindingID).Scan(&rejected)
			if rejected {
				continue
			}
			if _, err := d.UpsertCorrelation(s.ID, m.FindingID, m.Score, "auto", m.Reasons); err != nil {
				return written, err
			}
			written++
		}
	}
	return written, nil
}

// GetSASTFinding loads one static finding.
func (d *DB) GetSASTFinding(id int64) (*SASTFinding, error) {
	s := &SASTFinding{}
	err := scanSAST(d.QueryRow(`SELECT `+sastCols+` FROM sast_findings s WHERE s.id = $1`, id), s)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrSASTNotFound
	}
	if err != nil {
		return nil, err
	}
	return s, nil
}

// SetSASTRoute fills the route (and parameter, when empty) of a static finding.
// It never overwrites a route that is already set. Returns whether it changed.
func (d *DB) SetSASTRoute(id int64, route, param string) (bool, error) {
	res, err := d.Exec(`UPDATE sast_findings SET route_hint = $2,
		param_hint = CASE WHEN param_hint = '' THEN $3 ELSE param_hint END
		WHERE id = $1 AND route_hint = ''`, id, route, param)
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	return n > 0, nil
}

// ClaimSASTVerifyIntent records the verification intent for a finding. It
// returns false when an intent was already recorded, so a finding is verified
// at most once.
func (d *DB) ClaimSASTVerifyIntent(id, intentID int64) (bool, error) {
	res, err := d.Exec(`UPDATE sast_findings SET verify_intent_id = $2 WHERE id = $1 AND verify_intent_id IS NULL`, id, intentID)
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	return n > 0, nil
}

// ReleaseSASTVerifyIntent clears the recorded intent, used when creating it failed.
func (d *DB) ReleaseSASTVerifyIntent(id int64) error {
	_, err := d.Exec(`UPDATE sast_findings SET verify_intent_id = NULL WHERE id = $1`, id)
	return err
}

// ExportSAST returns every static finding (optionally one task's) with its
// correlations, in the shape sast.BuildSARIF expects.
func (d *DB) ExportSAST(taskID *int64) ([]sast.ExportItem, error) {
	list, err := d.ListSASTFindings(taskID, 1000)
	if err != nil {
		return nil, err
	}
	links, err := d.ListCorrelations(0, 0, "")
	if err != nil {
		return nil, err
	}
	bySAST := map[int64][]sast.ExportLink{}
	for _, c := range links {
		bySAST[c.SASTID] = append(bySAST[c.SASTID], sast.ExportLink{FindingID: c.FindingID, Status: c.Status, Score: c.Score})
	}
	out := make([]sast.ExportItem, 0, len(list))
	for _, s := range list {
		out = append(out, sast.ExportItem{
			ID: s.ID, Status: s.Status,
			Result: sast.Result{
				Tool: s.Tool, RuleID: s.RuleID, CWE: s.CWE, Severity: s.Severity, Message: s.Message,
				FilePath: s.FilePath, StartLine: s.StartLine, EndLine: s.EndLine,
				RouteHint: s.RouteHint, ParamHint: s.ParamHint, CodeTrace: s.CodeTrace,
			},
			Links: bySAST[s.ID],
		})
	}
	return out, nil
}
