package db

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
	"time"
)

// Hunt features: operator hints injected into running tasks, out-of-band callback
// tokens and hits, attack-surface watches with change history, repeater history,
// and per-finding CVSS vectors for submission reports.

const huntSchema = `
CREATE TABLE IF NOT EXISTS task_hints (
    id             BIGSERIAL PRIMARY KEY,
    exploration_id BIGINT NOT NULL REFERENCES explorations(id) ON DELETE CASCADE,
    text           TEXT NOT NULL,
    active         BOOLEAN NOT NULL DEFAULT true,
    created_at     TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS idx_task_hints_exp ON task_hints(exploration_id);

CREATE TABLE IF NOT EXISTS oob_tokens (
    token       TEXT PRIMARY KEY,
    task_id     BIGINT,
    intent_id   BIGINT,
    label       TEXT NOT NULL DEFAULT '',
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS idx_oob_tokens_task ON oob_tokens(task_id);

CREATE TABLE IF NOT EXISTS oob_hits (
    id          BIGSERIAL PRIMARY KEY,
    token       TEXT NOT NULL,
    remote_addr TEXT NOT NULL DEFAULT '',
    method      TEXT NOT NULL DEFAULT '',
    host        TEXT NOT NULL DEFAULT '',
    path        TEXT NOT NULL DEFAULT '',
    headers     TEXT NOT NULL DEFAULT '',
    body        TEXT NOT NULL DEFAULT '',
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS idx_oob_hits_token ON oob_hits(token, id);

CREATE TABLE IF NOT EXISTS surface_watches (
    id              BIGSERIAL PRIMARY KEY,
    task_id         BIGINT,
    url             TEXT NOT NULL,
    label           TEXT NOT NULL DEFAULT '',
    interval_min    INTEGER NOT NULL DEFAULT 360,
    enabled         BOOLEAN NOT NULL DEFAULT true,
    last_checked_at TIMESTAMPTZ,
    last_status     INTEGER NOT NULL DEFAULT 0,
    last_hash       TEXT NOT NULL DEFAULT '',
    last_items      JSONB NOT NULL DEFAULT '[]'::jsonb,
    last_error      TEXT NOT NULL DEFAULT '',
    created_by      TEXT NOT NULL DEFAULT '',
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (task_id, url)
);

CREATE TABLE IF NOT EXISTS surface_changes (
    id          BIGSERIAL PRIMARY KEY,
    watch_id    BIGINT NOT NULL REFERENCES surface_watches(id) ON DELETE CASCADE,
    added       JSONB NOT NULL DEFAULT '[]'::jsonb,
    removed     JSONB NOT NULL DEFAULT '[]'::jsonb,
    summary     TEXT NOT NULL DEFAULT '',
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS idx_surface_changes_watch ON surface_changes(watch_id, id);

CREATE TABLE IF NOT EXISTS repeater_history (
    id          BIGSERIAL PRIMARY KEY,
    method      TEXT NOT NULL,
    url         TEXT NOT NULL,
    req_headers TEXT NOT NULL DEFAULT '',
    req_body    TEXT NOT NULL DEFAULT '',
    status      INTEGER NOT NULL DEFAULT 0,
    resp_headers TEXT NOT NULL DEFAULT '',
    resp_body   TEXT NOT NULL DEFAULT '',
    duration_ms INTEGER NOT NULL DEFAULT 0,
    error       TEXT NOT NULL DEFAULT '',
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS finding_cvss (
    finding_id  BIGINT PRIMARY KEY,
    vector      TEXT NOT NULL,
    score       DOUBLE PRECISION NOT NULL DEFAULT 0,
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);
`

// EnsureHuntTables creates the hunt feature tables.
func (d *DB) EnsureHuntTables() error {
	tx, err := d.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback() //nolint:errcheck
	if err := coordinateWithSchemaMigration(tx); err != nil {
		return err
	}
	if _, err := tx.Exec(huntSchema); err != nil {
		return err
	}
	return tx.Commit()
}

// ── operator hints ───────────────────────────────────────────────────────────

// TaskHint is an operator note fed to the task's planner and workers.
type TaskHint struct {
	ID        int64     `json:"id"`
	Text      string    `json:"text"`
	Active    bool      `json:"active"`
	CreatedAt time.Time `json:"created_at"`
}

// ListHints returns this exploration's hints, oldest first.
func (s *ExplorationStore) ListHints(activeOnly bool) ([]TaskHint, error) {
	q := `SELECT id, text, active, created_at FROM task_hints WHERE exploration_id=$1`
	if activeOnly {
		q += ` AND active`
	}
	rows, err := s.db.Query(q+` ORDER BY id`, s.expID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []TaskHint{}
	for rows.Next() {
		var h TaskHint
		if err := rows.Scan(&h.ID, &h.Text, &h.Active, &h.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, h)
	}
	return out, rows.Err()
}

// AddHint stores a hint.
func (s *ExplorationStore) AddHint(text string) (TaskHint, error) {
	h := TaskHint{Text: text, Active: true}
	err := s.db.QueryRow(`INSERT INTO task_hints(exploration_id, text) VALUES ($1,$2) RETURNING id, created_at`, s.expID, text).Scan(&h.ID, &h.CreatedAt)
	return h, err
}

// SetHintActive switches a hint on or off.
func (s *ExplorationStore) SetHintActive(id int64, active bool) error {
	_, err := s.db.Exec(`UPDATE task_hints SET active=$1 WHERE id=$2 AND exploration_id=$3`, active, id, s.expID)
	return err
}

// DeleteHint removes a hint.
func (s *ExplorationStore) DeleteHint(id int64) error {
	_, err := s.db.Exec(`DELETE FROM task_hints WHERE id=$1 AND exploration_id=$2`, id, s.expID)
	return err
}

// ── out-of-band callbacks ────────────────────────────────────────────────────

// OOBToken is one callback identifier handed to an agent.
type OOBToken struct {
	Token     string     `json:"token"`
	TaskID    *int64     `json:"task_id,omitempty"`
	IntentID  *int64     `json:"intent_id,omitempty"`
	Label     string     `json:"label"`
	CreatedAt time.Time  `json:"created_at"`
	Hits      int        `json:"hits"`
	LastHitAt *time.Time `json:"last_hit_at,omitempty"`
}

// OOBHit is one interaction received for a token.
type OOBHit struct {
	ID         int64     `json:"id"`
	Token      string    `json:"token"`
	RemoteAddr string    `json:"remote_addr"`
	Method     string    `json:"method"`
	Host       string    `json:"host"`
	Path       string    `json:"path"`
	Headers    string    `json:"headers"`
	Body       string    `json:"body"`
	CreatedAt  time.Time `json:"created_at"`
}

func nullID(v int64) any {
	if v <= 0 {
		return nil
	}
	return v
}

// CreateOOBToken stores a new token.
func (d *DB) CreateOOBToken(ctx context.Context, token string, taskID, intentID int64, label string) error {
	_, err := d.ExecContext(ctx, `INSERT INTO oob_tokens(token, task_id, intent_id, label) VALUES ($1,$2,$3,$4)`, token, nullID(taskID), nullID(intentID), label)
	return err
}

// OOBTokenExists reports whether the token was issued.
func (d *DB) OOBTokenExists(ctx context.Context, token string) (bool, error) {
	var one int
	err := d.QueryRowContext(ctx, `SELECT 1 FROM oob_tokens WHERE token=$1`, token).Scan(&one)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	return err == nil, err
}

// AddOOBHit records an interaction.
func (d *DB) AddOOBHit(ctx context.Context, h *OOBHit) error {
	return d.QueryRowContext(ctx, `INSERT INTO oob_hits(token, remote_addr, method, host, path, headers, body) VALUES ($1,$2,$3,$4,$5,$6,$7) RETURNING id, created_at`,
		h.Token, h.RemoteAddr, h.Method, h.Host, h.Path, h.Headers, h.Body).Scan(&h.ID, &h.CreatedAt)
}

// ListOOBTokens returns tokens (optionally one task's) with hit counts, newest first.
func (d *DB) ListOOBTokens(ctx context.Context, taskID int64, limit int) ([]*OOBToken, error) {
	if limit <= 0 || limit > 500 {
		limit = 200
	}
	q := `SELECT t.token, t.task_id, t.intent_id, t.label, t.created_at, COUNT(h.id), MAX(h.created_at)
FROM oob_tokens t LEFT JOIN oob_hits h ON h.token=t.token`
	args := []any{}
	if taskID > 0 {
		q += ` WHERE t.task_id=$1`
		args = append(args, taskID)
	}
	args = append(args, limit)
	q += ` GROUP BY t.token ORDER BY MAX(h.created_at) DESC NULLS LAST, t.created_at DESC LIMIT $` + itoa(int64(len(args)))
	rows, err := d.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []*OOBToken{}
	for rows.Next() {
		t := &OOBToken{}
		var task, intent sql.NullInt64
		var last sql.NullTime
		if err := rows.Scan(&t.Token, &task, &intent, &t.Label, &t.CreatedAt, &t.Hits, &last); err != nil {
			return nil, err
		}
		if task.Valid {
			t.TaskID = &task.Int64
		}
		if intent.Valid {
			t.IntentID = &intent.Int64
		}
		if last.Valid {
			t.LastHitAt = &last.Time
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// ListOOBHits returns the hits of the given tokens (all when empty), newest first.
func (d *DB) ListOOBHits(ctx context.Context, tokens []string, limit int) ([]*OOBHit, error) {
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	q := `SELECT id, token, remote_addr, method, host, path, headers, body, created_at FROM oob_hits`
	args := []any{}
	if len(tokens) > 0 {
		b, _ := json.Marshal(tokens)
		q += ` WHERE token IN (SELECT jsonb_array_elements_text($1::jsonb))`
		args = append(args, string(b))
	}
	args = append(args, limit)
	q += ` ORDER BY id DESC LIMIT $` + itoa(int64(len(args)))
	rows, err := d.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []*OOBHit{}
	for rows.Next() {
		h := &OOBHit{}
		if err := rows.Scan(&h.ID, &h.Token, &h.RemoteAddr, &h.Method, &h.Host, &h.Path, &h.Headers, &h.Body, &h.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, h)
	}
	return out, rows.Err()
}

// TaskOOBTokens returns the tokens issued inside a task.
func (d *DB) TaskOOBTokens(ctx context.Context, taskID int64) ([]string, error) {
	rows, err := d.QueryContext(ctx, `SELECT token FROM oob_tokens WHERE task_id=$1`, taskID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []string{}
	for rows.Next() {
		var t string
		if err := rows.Scan(&t); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// OOBTokenOwner returns the task id a token belongs to (0 when none).
func (d *DB) OOBTokenOwner(ctx context.Context, token string) (int64, string) {
	var task sql.NullInt64
	var label string
	_ = d.QueryRowContext(ctx, `SELECT task_id, label FROM oob_tokens WHERE token=$1`, token).Scan(&task, &label)
	return task.Int64, label
}

// DeleteOOBToken removes a token and its hits.
func (d *DB) DeleteOOBToken(ctx context.Context, token string) error {
	if _, err := d.ExecContext(ctx, `DELETE FROM oob_hits WHERE token=$1`, token); err != nil {
		return err
	}
	_, err := d.ExecContext(ctx, `DELETE FROM oob_tokens WHERE token=$1`, token)
	return err
}

// ── surface watches ──────────────────────────────────────────────────────────

// SurfaceWatch is a URL re-fetched on an interval; changes in the endpoints and
// assets it references are recorded as SurfaceChange rows.
type SurfaceWatch struct {
	ID            int64      `json:"id"`
	TaskID        *int64     `json:"task_id,omitempty"`
	URL           string     `json:"url"`
	Label         string     `json:"label"`
	IntervalMin   int        `json:"interval_min"`
	Enabled       bool       `json:"enabled"`
	LastCheckedAt *time.Time `json:"last_checked_at,omitempty"`
	LastStatus    int        `json:"last_status"`
	LastHash      string     `json:"last_hash"`
	LastItems     []string   `json:"last_items"`
	LastError     string     `json:"last_error"`
	CreatedBy     string     `json:"created_by"`
	CreatedAt     time.Time  `json:"created_at"`
	Changes       int        `json:"changes"`
}

// SurfaceChange is one detected difference.
type SurfaceChange struct {
	ID        int64     `json:"id"`
	WatchID   int64     `json:"watch_id"`
	URL       string    `json:"url,omitempty"`
	Added     []string  `json:"added"`
	Removed   []string  `json:"removed"`
	Summary   string    `json:"summary"`
	CreatedAt time.Time `json:"created_at"`
}

const surfaceWatchCols = `w.id, w.task_id, w.url, w.label, w.interval_min, w.enabled, w.last_checked_at, w.last_status, w.last_hash, w.last_items, w.last_error, w.created_by, w.created_at,
 (SELECT COUNT(*) FROM surface_changes c WHERE c.watch_id=w.id)`

func scanSurfaceWatch(sc interface{ Scan(...any) error }) (*SurfaceWatch, error) {
	w := &SurfaceWatch{}
	var task sql.NullInt64
	var checked sql.NullTime
	var items []byte
	if err := sc.Scan(&w.ID, &task, &w.URL, &w.Label, &w.IntervalMin, &w.Enabled, &checked, &w.LastStatus, &w.LastHash, &items, &w.LastError, &w.CreatedBy, &w.CreatedAt, &w.Changes); err != nil {
		return nil, err
	}
	if task.Valid {
		w.TaskID = &task.Int64
	}
	if checked.Valid {
		w.LastCheckedAt = &checked.Time
	}
	_ = json.Unmarshal(items, &w.LastItems)
	if w.LastItems == nil {
		w.LastItems = []string{}
	}
	return w, nil
}

// ListSurfaceWatches returns all watches (or one task's).
func (d *DB) ListSurfaceWatches(ctx context.Context, taskID int64) ([]*SurfaceWatch, error) {
	q := `SELECT ` + surfaceWatchCols + ` FROM surface_watches w`
	args := []any{}
	if taskID > 0 {
		q += ` WHERE w.task_id=$1`
		args = append(args, taskID)
	}
	rows, err := d.QueryContext(ctx, q+` ORDER BY w.id DESC`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []*SurfaceWatch{}
	for rows.Next() {
		w, err := scanSurfaceWatch(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, w)
	}
	return out, rows.Err()
}

// GetSurfaceWatch returns one watch (nil when absent).
func (d *DB) GetSurfaceWatch(ctx context.Context, id int64) (*SurfaceWatch, error) {
	w, err := scanSurfaceWatch(d.QueryRowContext(ctx, `SELECT `+surfaceWatchCols+` FROM surface_watches w WHERE w.id=$1`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return w, err
}

// DueSurfaceWatches returns enabled watches whose interval elapsed.
func (d *DB) DueSurfaceWatches(ctx context.Context) ([]*SurfaceWatch, error) {
	rows, err := d.QueryContext(ctx, `SELECT `+surfaceWatchCols+` FROM surface_watches w
WHERE w.enabled AND (w.last_checked_at IS NULL OR w.last_checked_at + make_interval(mins => w.interval_min) <= now())
ORDER BY w.last_checked_at NULLS FIRST LIMIT 20`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []*SurfaceWatch{}
	for rows.Next() {
		w, err := scanSurfaceWatch(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, w)
	}
	return out, rows.Err()
}

// SaveSurfaceWatch inserts (ID 0) or updates url/label/interval/enabled.
// Inserting an existing (task, url) pair returns the existing row.
func (d *DB) SaveSurfaceWatch(ctx context.Context, w *SurfaceWatch) error {
	if w.IntervalMin < 15 {
		w.IntervalMin = 15
	}
	var task any
	if w.TaskID != nil && *w.TaskID > 0 {
		task = *w.TaskID
	}
	if w.ID == 0 {
		err := d.QueryRowContext(ctx, `INSERT INTO surface_watches(task_id, url, label, interval_min, enabled, created_by)
VALUES ($1,$2,$3,$4,$5,$6)
ON CONFLICT (task_id, url) DO UPDATE SET label=EXCLUDED.label
RETURNING id`, task, w.URL, w.Label, w.IntervalMin, w.Enabled, w.CreatedBy).Scan(&w.ID)
		return err
	}
	_, err := d.ExecContext(ctx, `UPDATE surface_watches SET url=$1, label=$2, interval_min=$3, enabled=$4 WHERE id=$5`, w.URL, w.Label, w.IntervalMin, w.Enabled, w.ID)
	return err
}

// RecordSurfaceCheck stores the result of one fetch.
func (d *DB) RecordSurfaceCheck(ctx context.Context, id int64, status int, hash string, items []string, errText string) error {
	if items == nil {
		items = []string{}
	}
	b, _ := json.Marshal(items)
	if errText != "" {
		_, err := d.ExecContext(ctx, `UPDATE surface_watches SET last_checked_at=now(), last_status=$1, last_error=$2 WHERE id=$3`, status, errText, id)
		return err
	}
	_, err := d.ExecContext(ctx, `UPDATE surface_watches SET last_checked_at=now(), last_status=$1, last_hash=$2, last_items=$3::jsonb, last_error='' WHERE id=$4`, status, hash, string(b), id)
	return err
}

// AddSurfaceChange stores a detected change.
func (d *DB) AddSurfaceChange(ctx context.Context, c *SurfaceChange) error {
	if c.Added == nil {
		c.Added = []string{}
	}
	if c.Removed == nil {
		c.Removed = []string{}
	}
	a, _ := json.Marshal(c.Added)
	r, _ := json.Marshal(c.Removed)
	return d.QueryRowContext(ctx, `INSERT INTO surface_changes(watch_id, added, removed, summary) VALUES ($1,$2::jsonb,$3::jsonb,$4) RETURNING id, created_at`,
		c.WatchID, string(a), string(r), c.Summary).Scan(&c.ID, &c.CreatedAt)
}

// ListSurfaceChanges returns recent changes (of one watch when watchID > 0).
func (d *DB) ListSurfaceChanges(ctx context.Context, watchID int64, limit int) ([]*SurfaceChange, error) {
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	q := `SELECT c.id, c.watch_id, w.url, c.added, c.removed, c.summary, c.created_at FROM surface_changes c JOIN surface_watches w ON w.id=c.watch_id`
	args := []any{}
	if watchID > 0 {
		q += ` WHERE c.watch_id=$1`
		args = append(args, watchID)
	}
	args = append(args, limit)
	q += ` ORDER BY c.id DESC LIMIT $` + itoa(int64(len(args)))
	rows, err := d.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []*SurfaceChange{}
	for rows.Next() {
		c := &SurfaceChange{}
		var a, r []byte
		if err := rows.Scan(&c.ID, &c.WatchID, &c.URL, &a, &r, &c.Summary, &c.CreatedAt); err != nil {
			return nil, err
		}
		_ = json.Unmarshal(a, &c.Added)
		_ = json.Unmarshal(r, &c.Removed)
		out = append(out, c)
	}
	return out, rows.Err()
}

// DeleteSurfaceWatch removes a watch and its history.
func (d *DB) DeleteSurfaceWatch(ctx context.Context, id int64) error {
	_, err := d.ExecContext(ctx, `DELETE FROM surface_watches WHERE id=$1`, id)
	return err
}

// ── repeater ─────────────────────────────────────────────────────────────────

// RepeaterEntry is one request sent from the repeater and its response.
type RepeaterEntry struct {
	ID          int64     `json:"id"`
	Method      string    `json:"method"`
	URL         string    `json:"url"`
	ReqHeaders  string    `json:"req_headers"`
	ReqBody     string    `json:"req_body"`
	Status      int       `json:"status"`
	RespHeaders string    `json:"resp_headers"`
	RespBody    string    `json:"resp_body"`
	DurationMS  int       `json:"duration_ms"`
	Error       string    `json:"error"`
	CreatedAt   time.Time `json:"created_at"`
}

// AddRepeaterEntry stores a sent request.
func (d *DB) AddRepeaterEntry(ctx context.Context, e *RepeaterEntry) error {
	return d.QueryRowContext(ctx, `INSERT INTO repeater_history(method, url, req_headers, req_body, status, resp_headers, resp_body, duration_ms, error)
VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9) RETURNING id, created_at`,
		e.Method, e.URL, e.ReqHeaders, e.ReqBody, e.Status, e.RespHeaders, e.RespBody, e.DurationMS, e.Error).Scan(&e.ID, &e.CreatedAt)
}

// ListRepeaterEntries returns recent history, newest first.
func (d *DB) ListRepeaterEntries(ctx context.Context, limit int) ([]*RepeaterEntry, error) {
	if limit <= 0 || limit > 300 {
		limit = 100
	}
	rows, err := d.QueryContext(ctx, `SELECT id, method, url, req_headers, req_body, status, resp_headers, resp_body, duration_ms, error, created_at
FROM repeater_history ORDER BY id DESC LIMIT $1`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []*RepeaterEntry{}
	for rows.Next() {
		e := &RepeaterEntry{}
		if err := rows.Scan(&e.ID, &e.Method, &e.URL, &e.ReqHeaders, &e.ReqBody, &e.Status, &e.RespHeaders, &e.RespBody, &e.DurationMS, &e.Error, &e.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// ClearRepeaterHistory deletes all repeater history.
func (d *DB) ClearRepeaterHistory(ctx context.Context) error {
	_, err := d.ExecContext(ctx, `DELETE FROM repeater_history`)
	return err
}

// ── CVSS ─────────────────────────────────────────────────────────────────────

// GetFindingCVSS returns a finding's CVSS vector and score ("" when unset).
func (d *DB) GetFindingCVSS(ctx context.Context, findingID int64) (string, float64, error) {
	var v string
	var s float64
	err := d.QueryRowContext(ctx, `SELECT vector, score FROM finding_cvss WHERE finding_id=$1`, findingID).Scan(&v, &s)
	if errors.Is(err, sql.ErrNoRows) {
		return "", 0, nil
	}
	return v, s, err
}

// SetFindingCVSS stores (or clears, with an empty vector) a finding's CVSS vector.
func (d *DB) SetFindingCVSS(ctx context.Context, findingID int64, vector string, score float64) error {
	if strings.TrimSpace(vector) == "" {
		_, err := d.ExecContext(ctx, `DELETE FROM finding_cvss WHERE finding_id=$1`, findingID)
		return err
	}
	_, err := d.ExecContext(ctx, `INSERT INTO finding_cvss(finding_id, vector, score) VALUES ($1,$2,$3)
ON CONFLICT (finding_id) DO UPDATE SET vector=EXCLUDED.vector, score=EXCLUDED.score, updated_at=now()`, findingID, vector, score)
	return err
}

// TaskFindingCount returns the number of findings a task produced, excluding
// false positives and duplicates.
func (d *DB) TaskFindingCount(ctx context.Context, taskID int64) (int, error) {
	var n int
	err := d.QueryRowContext(ctx, `SELECT COUNT(*) FROM findings WHERE task_id=$1 AND status NOT IN ('false_positive','duplicate')`, taskID).Scan(&n)
	return n, err
}
