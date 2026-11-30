package db

import (
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
	"time"
)

// Council mode: several LLM profiles work one task together (see task_councils
// in schema.sql). This file is the persistence for the per-task council config
// and for the discussion record (council_messages).

const (
	DefaultCouncilDebateRounds = 2
	MaxCouncilDebateRounds     = 6
	MaxCouncilMembers          = 8

	CouncilVerdictConfirmed = "confirmed"
	CouncilVerdictRejected  = "rejected"
	CouncilVerdictRetest    = "needs_retest"
)

// TaskCouncil is one task's council configuration.
type TaskCouncil struct {
	TaskID             int64     `json:"task_id"`
	Enabled            bool      `json:"enabled"`
	MemberProfileIDs   []int64   `json:"member_profile_ids"`
	ModeratorProfileID *int64    `json:"moderator_profile_id,omitempty"`
	DebateRounds       int       `json:"debate_rounds"`
	CrossCheck         bool      `json:"cross_check"`
	PeerHelp           bool      `json:"peer_help"`
	PlanDebate         bool      `json:"plan_debate"`
	UpdatedAt          time.Time `json:"updated_at"`
}

// Active reports whether council mode should actually run: enabled with at least
// two members (one model "discussing" with itself is not a council).
func (c *TaskCouncil) Active() bool {
	return c != nil && c.Enabled && len(c.MemberProfileIDs) >= 2
}

// Moderator returns the moderator profile, defaulting to the first member.
func (c *TaskCouncil) Moderator() int64 {
	if c == nil {
		return 0
	}
	if c.ModeratorProfileID != nil && *c.ModeratorProfileID > 0 {
		return *c.ModeratorProfileID
	}
	if len(c.MemberProfileIDs) > 0 {
		return c.MemberProfileIDs[0]
	}
	return 0
}

// Rounds returns the debate-round cap, clamped to a sane range.
func (c *TaskCouncil) Rounds() int {
	if c == nil || c.DebateRounds <= 0 {
		return DefaultCouncilDebateRounds
	}
	if c.DebateRounds > MaxCouncilDebateRounds {
		return MaxCouncilDebateRounds
	}
	return c.DebateRounds
}

// NormalizeCouncil dedups members (keeping order), drops non-positive ids and
// clamps the round count. It does not check that the profiles exist.
func NormalizeCouncil(c TaskCouncil) TaskCouncil {
	seen := map[int64]bool{}
	members := make([]int64, 0, len(c.MemberProfileIDs))
	for _, id := range c.MemberProfileIDs {
		if id > 0 && !seen[id] {
			seen[id] = true
			members = append(members, id)
		}
	}
	if len(members) > MaxCouncilMembers {
		members = members[:MaxCouncilMembers]
	}
	c.MemberProfileIDs = members
	if c.ModeratorProfileID != nil && *c.ModeratorProfileID <= 0 {
		c.ModeratorProfileID = nil
	}
	if c.DebateRounds <= 0 {
		c.DebateRounds = DefaultCouncilDebateRounds
	}
	if c.DebateRounds > MaxCouncilDebateRounds {
		c.DebateRounds = MaxCouncilDebateRounds
	}
	return c
}

// TaskCouncil returns the task's council config, or nil when none was saved.
func (d *DB) TaskCouncil(taskID int64) (*TaskCouncil, error) {
	var (
		c       TaskCouncil
		members string
		mod     sql.NullInt64
	)
	err := d.QueryRow(`SELECT task_id, enabled, COALESCE(array_to_json(member_profile_ids)::text,'[]'),
 moderator_profile_id, debate_rounds, cross_check, peer_help, plan_debate, updated_at
 FROM task_councils WHERE task_id=$1`, taskID).
		Scan(&c.TaskID, &c.Enabled, &members, &mod, &c.DebateRounds, &c.CrossCheck, &c.PeerHelp, &c.PlanDebate, &c.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal([]byte(members), &c.MemberProfileIDs); err != nil {
		return nil, err
	}
	if mod.Valid {
		v := mod.Int64
		c.ModeratorProfileID = &v
	}
	return &c, nil
}

// SaveTaskCouncil upserts the task's council config (normalized first).
func (d *DB) SaveTaskCouncil(c TaskCouncil) (*TaskCouncil, error) {
	c = NormalizeCouncil(c)
	members, err := json.Marshal(c.MemberProfileIDs)
	if err != nil {
		return nil, err
	}
	var mod any
	if c.ModeratorProfileID != nil {
		mod = *c.ModeratorProfileID
	}
	_, err = d.Exec(`INSERT INTO task_councils(task_id, enabled, member_profile_ids, moderator_profile_id, debate_rounds, cross_check, peer_help, plan_debate, updated_at)
VALUES($1,$2,ARRAY(SELECT jsonb_array_elements_text($3::jsonb)::bigint),$4,$5,$6,$7,$8,now())
ON CONFLICT(task_id) DO UPDATE SET enabled=EXCLUDED.enabled, member_profile_ids=EXCLUDED.member_profile_ids,
 moderator_profile_id=EXCLUDED.moderator_profile_id, debate_rounds=EXCLUDED.debate_rounds,
 cross_check=EXCLUDED.cross_check, peer_help=EXCLUDED.peer_help, plan_debate=EXCLUDED.plan_debate, updated_at=now()`,
		c.TaskID, c.Enabled, string(members), mod, c.DebateRounds, c.CrossCheck, c.PeerHelp, c.PlanDebate)
	if err != nil {
		return nil, err
	}
	return d.TaskCouncil(c.TaskID)
}

// CouncilMessage is one entry of a council discussion.
type CouncilMessage struct {
	ID          int64           `json:"id"`
	TaskID      int64           `json:"task_id"`
	Thread      string          `json:"thread"`
	Kind        string          `json:"kind"`
	Author      string          `json:"author"`
	ProfileID   *int64          `json:"profile_id,omitempty"`
	ProfileName string          `json:"profile_name"`
	Model       string          `json:"model"`
	Round       int             `json:"round"`
	Content     string          `json:"content"`
	Metadata    json.RawMessage `json:"metadata,omitempty"`
	CreatedAt   time.Time       `json:"created_at"`
}

// AppendCouncilMessage stores one discussion entry and returns it with id/time.
func (d *DB) AppendCouncilMessage(m CouncilMessage) (CouncilMessage, error) {
	meta := []byte(m.Metadata)
	if len(meta) == 0 {
		meta = []byte("{}")
	}
	var pid any
	if m.ProfileID != nil && *m.ProfileID > 0 {
		pid = *m.ProfileID
	}
	err := d.QueryRow(`INSERT INTO council_messages(task_id, thread, kind, author, profile_id, profile_name, model, round, content, metadata)
VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10) RETURNING id, created_at`,
		m.TaskID, m.Thread, m.Kind, m.Author, pid, m.ProfileName, m.Model, m.Round,
		strings.ToValidUTF8(m.Content, "�"), string(jsonbClean(meta))).Scan(&m.ID, &m.CreatedAt)
	return m, err
}

// CouncilMessages lists a task's discussion in order. thread="" means all
// threads; afterID>0 returns only newer entries (for incremental polling).
func (d *DB) CouncilMessages(taskID int64, thread string, afterID int64, limit int) ([]CouncilMessage, error) {
	if limit <= 0 || limit > 2000 {
		limit = 2000
	}
	rows, err := d.Query(`SELECT id, task_id, thread, kind, author, profile_id, profile_name, model, round, content, metadata::text, created_at
FROM council_messages WHERE task_id=$1 AND ($2='' OR thread=$2) AND id>$3 ORDER BY id LIMIT $4`, taskID, thread, afterID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []CouncilMessage{}
	for rows.Next() {
		var (
			m    CouncilMessage
			pid  sql.NullInt64
			meta string
		)
		if err := rows.Scan(&m.ID, &m.TaskID, &m.Thread, &m.Kind, &m.Author, &pid, &m.ProfileName, &m.Model, &m.Round, &m.Content, &meta, &m.CreatedAt); err != nil {
			return nil, err
		}
		if pid.Valid {
			v := pid.Int64
			m.ProfileID = &v
		}
		m.Metadata = json.RawMessage(meta)
		out = append(out, m)
	}
	return out, rows.Err()
}


// CouncilFinding is a finding awaiting (or under) council cross-check.
type CouncilFinding struct {
	ID        int64
	TaskID    int64
	Name      string
	VulnClass string
	Severity  string
	Summary   string
	Evidence  string
	Worker    string
	Status    string
}

// CrossCheckTaskIDs lists tasks whose council is enabled with cross-checking on.
func (d *DB) CrossCheckTaskIDs() ([]int64, error) {
	rows, err := d.Query(`SELECT c.task_id FROM task_councils c JOIN tasks t ON t.id=c.task_id
WHERE c.enabled AND c.cross_check AND cardinality(c.member_profile_ids)>=2 AND t.deleted_at IS NULL AND t.archived_at IS NULL`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

// UnreviewedCouncilFindings returns a task's findings that have no council
// verdict yet, oldest first.
func (d *DB) UnreviewedCouncilFindings(taskID int64, limit int) ([]CouncilFinding, error) {
	if limit <= 0 {
		limit = 20
	}
	rows, err := d.Query(`SELECT id, task_id, name, vulnclass, severity, summary, left(evidence, 12000), worker, status
FROM findings WHERE task_id=$1 AND council_verdict='' ORDER BY id LIMIT $2`, taskID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []CouncilFinding
	for rows.Next() {
		var f CouncilFinding
		if err := rows.Scan(&f.ID, &f.TaskID, &f.Name, &f.VulnClass, &f.Severity, &f.Summary, &f.Evidence, &f.Worker, &f.Status); err != nil {
			return nil, err
		}
		out = append(out, f)
	}
	return out, rows.Err()
}

// SettleCouncilFinding stores the verdict and, only while the finding is still
// untriaged ('pending'), moves its status to match: confirmed → confirmed,
// rejected → false_positive. A human's triage decision is never overwritten.
func (d *DB) SettleCouncilFinding(findingID int64, verdict string) error {
	status := ""
	switch verdict {
	case CouncilVerdictConfirmed:
		status = "confirmed"
	case CouncilVerdictRejected:
		status = "false_positive"
	}
	_, err := d.Exec(`UPDATE findings SET council_verdict=$2,
 status=CASE WHEN $3<>'' AND status='pending' THEN $3 ELSE status END WHERE id=$1`, findingID, verdict, status)
	return err
}
