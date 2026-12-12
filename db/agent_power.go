package db

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
	"time"
)

// Agent power features: per-task test accounts (credential vault), per-task token
// budgets (automatic pause), and playbooks (proven techniques the agents can reuse).

const agentPowerSchema = `
CREATE TABLE IF NOT EXISTS task_accounts (
    id          BIGSERIAL PRIMARY KEY,
    task_id     BIGINT NOT NULL,
    label       TEXT NOT NULL,
    role        TEXT NOT NULL DEFAULT '',
    username    TEXT NOT NULL DEFAULT '',
    password    TEXT NOT NULL DEFAULT '',
    login_url   TEXT NOT NULL DEFAULT '',
    headers     JSONB NOT NULL DEFAULT '{}'::jsonb,
    notes       TEXT NOT NULL DEFAULT '',
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (task_id, label)
);
CREATE INDEX IF NOT EXISTS idx_task_accounts_task ON task_accounts(task_id);

CREATE TABLE IF NOT EXISTS task_budgets (
    task_id       BIGINT PRIMARY KEY,
    token_budget  BIGINT NOT NULL DEFAULT 0,
    tripped_at    TIMESTAMPTZ,
    tripped_used  BIGINT NOT NULL DEFAULT 0,
    updated_at    TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS playbooks (
    id                BIGSERIAL PRIMARY KEY,
    title             TEXT NOT NULL,
    vulnclass         TEXT NOT NULL DEFAULT '',
    tags              JSONB NOT NULL DEFAULT '[]'::jsonb,
    when_to_use       TEXT NOT NULL DEFAULT '',
    steps             TEXT NOT NULL DEFAULT '',
    source_finding_id BIGINT,
    source_task_id    BIGINT,
    created_by        TEXT NOT NULL DEFAULT '',
    uses              INTEGER NOT NULL DEFAULT 0,
    created_at        TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at        TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS idx_playbooks_vulnclass ON playbooks(lower(vulnclass));
`

// EnsureAgentPowerTables creates the test-account, budget and playbook tables.
func (d *DB) EnsureAgentPowerTables() error {
	tx, err := d.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback() //nolint:errcheck
	if err := coordinateWithSchemaMigration(tx); err != nil {
		return err
	}
	if _, err := tx.Exec(agentPowerSchema); err != nil {
		return err
	}
	return tx.Commit()
}

// ── test accounts ────────────────────────────────────────────────────────────

// TaskAccount is one test identity the agents may use against the task's targets.
// Headers carries ready-made auth material (Cookie, Authorization, X-API-Key, ...)
// that is attached as-is to requests made "as" this account.
type TaskAccount struct {
	ID        int64             `json:"id"`
	TaskID    int64             `json:"task_id"`
	Label     string            `json:"label"`
	Role      string            `json:"role"`
	Username  string            `json:"username"`
	Password  string            `json:"password,omitempty"`
	LoginURL  string            `json:"login_url"`
	Headers   map[string]string `json:"headers"`
	Notes     string            `json:"notes"`
	CreatedAt time.Time         `json:"created_at"`
	UpdatedAt time.Time         `json:"updated_at"`
}

// ErrAccountLabelTaken is returned when a task already has an account with that label.
var ErrAccountLabelTaken = errors.New("an account with this label already exists for the task")

const accountCols = `id, task_id, label, role, username, password, login_url, headers, notes, created_at, updated_at`

func scanAccount(sc interface{ Scan(...any) error }) (*TaskAccount, error) {
	a := &TaskAccount{}
	var headers []byte
	if err := sc.Scan(&a.ID, &a.TaskID, &a.Label, &a.Role, &a.Username, &a.Password, &a.LoginURL, &headers, &a.Notes, &a.CreatedAt, &a.UpdatedAt); err != nil {
		return nil, err
	}
	a.Headers = map[string]string{}
	_ = json.Unmarshal(headers, &a.Headers)
	return a, nil
}

// ListTaskAccounts returns a task's test accounts ordered by label.
func (d *DB) ListTaskAccounts(ctx context.Context, taskID int64) ([]*TaskAccount, error) {
	rows, err := d.QueryContext(ctx, `SELECT `+accountCols+` FROM task_accounts WHERE task_id=$1 ORDER BY lower(label)`, taskID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []*TaskAccount{}
	for rows.Next() {
		a, err := scanAccount(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

// GetTaskAccount returns one account of a task (nil when absent).
func (d *DB) GetTaskAccount(ctx context.Context, taskID, id int64) (*TaskAccount, error) {
	a, err := scanAccount(d.QueryRowContext(ctx, `SELECT `+accountCols+` FROM task_accounts WHERE task_id=$1 AND id=$2`, taskID, id))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return a, err
}

// SaveTaskAccount inserts (ID==0) or updates an account. On update an empty
// Password keeps the stored one, so the UI never has to round-trip secrets.
func (d *DB) SaveTaskAccount(ctx context.Context, a *TaskAccount) error {
	a.Label = strings.TrimSpace(a.Label)
	if a.Label == "" {
		return errors.New("label is required")
	}
	if a.Headers == nil {
		a.Headers = map[string]string{}
	}
	headers, _ := json.Marshal(a.Headers)
	var err error
	if a.ID == 0 {
		err = d.QueryRowContext(ctx, `INSERT INTO task_accounts(task_id,label,role,username,password,login_url,headers,notes)
			VALUES($1,$2,$3,$4,$5,$6,$7,$8) RETURNING id, created_at, updated_at`,
			a.TaskID, a.Label, a.Role, a.Username, a.Password, a.LoginURL, headers, a.Notes).
			Scan(&a.ID, &a.CreatedAt, &a.UpdatedAt)
	} else {
		var res sql.Result
		res, err = d.ExecContext(ctx, `UPDATE task_accounts SET label=$3, role=$4, username=$5,
			password=CASE WHEN $6='' THEN password ELSE $6 END, login_url=$7, headers=$8, notes=$9, updated_at=now()
			WHERE task_id=$1 AND id=$2`,
			a.TaskID, a.ID, a.Label, a.Role, a.Username, a.Password, a.LoginURL, headers, a.Notes)
		if err == nil {
			if n, _ := res.RowsAffected(); n == 0 {
				return sql.ErrNoRows
			}
		}
	}
	if err != nil && strings.Contains(err.Error(), "task_accounts_task_id_label_key") {
		return ErrAccountLabelTaken
	}
	return err
}

// DeleteTaskAccount removes one account of a task.
func (d *DB) DeleteTaskAccount(ctx context.Context, taskID, id int64) error {
	_, err := d.ExecContext(ctx, `DELETE FROM task_accounts WHERE task_id=$1 AND id=$2`, taskID, id)
	return err
}

// ── budgets ──────────────────────────────────────────────────────────────────

// TaskBudget is a task's spend limit. TokenBudget 0 = unlimited. TrippedAt is set
// when the budget paused the task, and cleared when the operator changes the budget.
type TaskBudget struct {
	TaskID      int64      `json:"task_id"`
	TokenBudget int64      `json:"token_budget"`
	TrippedAt   *time.Time `json:"tripped_at,omitempty"`
	TrippedUsed int64      `json:"tripped_used"`
}

// GetTaskBudget returns the task's budget (zero budget when none is stored).
func (d *DB) GetTaskBudget(ctx context.Context, taskID int64) (*TaskBudget, error) {
	b := &TaskBudget{TaskID: taskID}
	err := d.QueryRowContext(ctx, `SELECT token_budget, tripped_at, tripped_used FROM task_budgets WHERE task_id=$1`, taskID).
		Scan(&b.TokenBudget, &b.TrippedAt, &b.TrippedUsed)
	if errors.Is(err, sql.ErrNoRows) {
		return b, nil
	}
	return b, err
}

// SetTaskBudget stores a new token budget and re-arms it.
func (d *DB) SetTaskBudget(ctx context.Context, taskID, tokens int64) error {
	if tokens < 0 {
		tokens = 0
	}
	_, err := d.ExecContext(ctx, `INSERT INTO task_budgets(task_id, token_budget) VALUES($1,$2)
		ON CONFLICT (task_id) DO UPDATE SET token_budget=EXCLUDED.token_budget, tripped_at=NULL, tripped_used=0, updated_at=now()`, taskID, tokens)
	return err
}

// ArmedTaskBudgets lists budgets that are set and have not tripped yet.
func (d *DB) ArmedTaskBudgets(ctx context.Context) ([]*TaskBudget, error) {
	rows, err := d.QueryContext(ctx, `SELECT task_id, token_budget FROM task_budgets WHERE token_budget > 0`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*TaskBudget
	for rows.Next() {
		b := &TaskBudget{}
		if err := rows.Scan(&b.TaskID, &b.TokenBudget); err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	return out, rows.Err()
}

// MarkTaskBudgetTripped records that the budget paused the task.
func (d *DB) MarkTaskBudgetTripped(ctx context.Context, taskID, used int64) error {
	_, err := d.ExecContext(ctx, `UPDATE task_budgets SET tripped_at=now(), tripped_used=$2 WHERE task_id=$1`, taskID, used)
	return err
}

// TaskTokensUsed sums every metered LLM token (input + output + cache) a task spent.
func (d *DB) TaskTokensUsed(ctx context.Context, taskID int64) (int64, error) {
	var n int64
	err := d.QueryRowContext(ctx, `SELECT COALESCE(SUM(input_tokens + output_tokens + cache_read + cache_write),0)
		FROM llm_usage WHERE task_id=$1`, itoa(taskID)).Scan(&n)
	return n, err
}

// ── playbooks ────────────────────────────────────────────────────────────────

// Playbook is a reusable technique distilled from a proven finding.
type Playbook struct {
	ID              int64     `json:"id"`
	Title           string    `json:"title"`
	VulnClass       string    `json:"vulnclass"`
	Tags            []string  `json:"tags"`
	WhenToUse       string    `json:"when_to_use"`
	Steps           string    `json:"steps"`
	SourceFindingID *int64    `json:"source_finding_id,omitempty"`
	SourceTaskID    *int64    `json:"source_task_id,omitempty"`
	CreatedBy       string    `json:"created_by"`
	Uses            int       `json:"uses"`
	CreatedAt       time.Time `json:"created_at"`
	UpdatedAt       time.Time `json:"updated_at"`
}

const playbookCols = `id, title, vulnclass, tags, when_to_use, steps, source_finding_id, source_task_id, created_by, uses, created_at, updated_at`

func scanPlaybook(sc interface{ Scan(...any) error }) (*Playbook, error) {
	p := &Playbook{}
	var tags []byte
	if err := sc.Scan(&p.ID, &p.Title, &p.VulnClass, &tags, &p.WhenToUse, &p.Steps, &p.SourceFindingID, &p.SourceTaskID, &p.CreatedBy, &p.Uses, &p.CreatedAt, &p.UpdatedAt); err != nil {
		return nil, err
	}
	p.Tags = []string{}
	_ = json.Unmarshal(tags, &p.Tags)
	return p, nil
}

// ListPlaybooks returns playbooks matching an optional free-text query (title,
// vulnclass, tags, when_to_use, steps), most used first.
func (d *DB) ListPlaybooks(ctx context.Context, query string, limit int) ([]*Playbook, error) {
	if limit <= 0 || limit > 200 {
		limit = 200
	}
	q := `SELECT ` + playbookCols + ` FROM playbooks`
	args := []any{}
	terms := strings.Fields(strings.ToLower(query))
	if len(terms) > 0 {
		var ors []string
		for _, t := range terms {
			args = append(args, "%"+t+"%")
			n := len(args)
			ors = append(ors, `(lower(title) LIKE $`+itoa(int64(n))+` OR lower(vulnclass) LIKE $`+itoa(int64(n))+` OR lower(tags::text) LIKE $`+itoa(int64(n))+` OR lower(when_to_use) LIKE $`+itoa(int64(n))+` OR lower(steps) LIKE $`+itoa(int64(n))+`)`)
		}
		q += ` WHERE ` + strings.Join(ors, " OR ")
	}
	args = append(args, limit)
	q += ` ORDER BY uses DESC, updated_at DESC LIMIT $` + itoa(int64(len(args)))
	rows, err := d.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []*Playbook{}
	for rows.Next() {
		p, err := scanPlaybook(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// GetPlaybook returns one playbook (nil when absent).
func (d *DB) GetPlaybook(ctx context.Context, id int64) (*Playbook, error) {
	p, err := scanPlaybook(d.QueryRowContext(ctx, `SELECT `+playbookCols+` FROM playbooks WHERE id=$1`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return p, err
}

// PlaybookForFinding returns the playbook distilled from a finding, if any.
func (d *DB) PlaybookForFinding(ctx context.Context, findingID int64) (*Playbook, error) {
	p, err := scanPlaybook(d.QueryRowContext(ctx, `SELECT `+playbookCols+` FROM playbooks WHERE source_finding_id=$1 ORDER BY id LIMIT 1`, findingID))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return p, err
}

// SavePlaybook inserts (ID==0) or updates a playbook.
func (d *DB) SavePlaybook(ctx context.Context, p *Playbook) error {
	p.Title = strings.TrimSpace(p.Title)
	if p.Title == "" {
		return errors.New("title is required")
	}
	if strings.TrimSpace(p.Steps) == "" {
		return errors.New("steps are required")
	}
	if p.Tags == nil {
		p.Tags = []string{}
	}
	tags, _ := json.Marshal(p.Tags)
	if p.ID == 0 {
		return d.QueryRowContext(ctx, `INSERT INTO playbooks(title,vulnclass,tags,when_to_use,steps,source_finding_id,source_task_id,created_by)
			VALUES($1,$2,$3,$4,$5,$6,$7,$8) RETURNING id, uses, created_at, updated_at`,
			p.Title, p.VulnClass, tags, p.WhenToUse, p.Steps, p.SourceFindingID, p.SourceTaskID, p.CreatedBy).
			Scan(&p.ID, &p.Uses, &p.CreatedAt, &p.UpdatedAt)
	}
	res, err := d.ExecContext(ctx, `UPDATE playbooks SET title=$2, vulnclass=$3, tags=$4, when_to_use=$5, steps=$6, updated_at=now() WHERE id=$1`,
		p.ID, p.Title, p.VulnClass, tags, p.WhenToUse, p.Steps)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return sql.ErrNoRows
	}
	return nil
}

// DeletePlaybook removes a playbook.
func (d *DB) DeletePlaybook(ctx context.Context, id int64) error {
	_, err := d.ExecContext(ctx, `DELETE FROM playbooks WHERE id=$1`, id)
	return err
}

// CountPlaybookUses bumps the use counter of playbooks an agent opened.
func (d *DB) CountPlaybookUses(ctx context.Context, ids []int64) {
	for _, id := range ids {
		_, _ = d.ExecContext(ctx, `UPDATE playbooks SET uses = uses + 1 WHERE id=$1`, id)
	}
}
