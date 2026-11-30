package db

import (
	"context"
	"encoding/json"
	"time"
)

type EngagementPolicy struct {
	TaskID          int64      `json:"task_id"`
	AllowedTargets  []string   `json:"allowed_targets"`
	ExcludedTargets []string   `json:"excluded_targets"`
	AllowedTools    []string   `json:"allowed_tools"`
	StartsAt        *time.Time `json:"starts_at"`
	EndsAt          *time.Time `json:"ends_at"`
	UpdatedAt       time.Time  `json:"updated_at"`
}

func (d *DB) GetEngagementPolicy(ctx context.Context, taskID int64) (*EngagementPolicy, error) {
	var p EngagementPolicy
	var allowed, excluded, tools []byte
	err := d.QueryRowContext(ctx, `SELECT task_id,allowed_targets,excluded_targets,allowed_tools,starts_at,ends_at,updated_at FROM task_engagement_policy WHERE task_id=$1`, taskID).Scan(&p.TaskID, &allowed, &excluded, &tools, &p.StartsAt, &p.EndsAt, &p.UpdatedAt)
	if err == nil {
		_ = json.Unmarshal(allowed, &p.AllowedTargets)
		_ = json.Unmarshal(excluded, &p.ExcludedTargets)
		_ = json.Unmarshal(tools, &p.AllowedTools)
	}
	if err != nil {
		return nil, err
	}
	return &p, nil
}

func (d *DB) SaveEngagementPolicy(ctx context.Context, p *EngagementPolicy) error {
	allowed, _ := json.Marshal(p.AllowedTargets)
	excluded, _ := json.Marshal(p.ExcludedTargets)
	tools, _ := json.Marshal(p.AllowedTools)
	return d.QueryRowContext(ctx, `INSERT INTO task_engagement_policy(task_id,allowed_targets,excluded_targets,allowed_tools,starts_at,ends_at) VALUES($1,$2,$3,$4,$5,$6) ON CONFLICT(task_id) DO UPDATE SET allowed_targets=EXCLUDED.allowed_targets,excluded_targets=EXCLUDED.excluded_targets,allowed_tools=EXCLUDED.allowed_tools,starts_at=EXCLUDED.starts_at,ends_at=EXCLUDED.ends_at,updated_at=now() RETURNING updated_at`, p.TaskID, allowed, excluded, tools, p.StartsAt, p.EndsAt).Scan(&p.UpdatedAt)
}
