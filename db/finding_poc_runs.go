package db

import (
	"context"
	"time"
)

type FindingPoCRun struct {
	ID             int64     `json:"id"`
	FindingID      int64     `json:"finding_id"`
	DraftVersion   int64     `json:"draft_version"`
	ArtifactPath   string    `json:"artifact_path"`
	ScriptSnapshot string    `json:"script_snapshot"`
	ScriptSHA256   string    `json:"script_sha256"`
	Language       string    `json:"language"`
	ExitCode       int       `json:"exit_code"`
	TimedOut       bool      `json:"timed_out"`
	Stdout         string    `json:"stdout"`
	Stderr         string    `json:"stderr"`
	Verdict        string    `json:"verdict"`
	CreatedAt      time.Time `json:"created_at"`
}

func (d *DB) AddFindingPoCRun(ctx context.Context, run *FindingPoCRun) error {
	return d.QueryRowContext(ctx, `INSERT INTO finding_poc_runs(finding_id,draft_version,artifact_path,script_snapshot,script_sha256,language,exit_code,timed_out,stdout,stderr) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10) RETURNING id,created_at,verdict`, run.FindingID, run.DraftVersion, run.ArtifactPath, run.ScriptSnapshot, run.ScriptSHA256, run.Language, run.ExitCode, run.TimedOut, run.Stdout, run.Stderr).Scan(&run.ID, &run.CreatedAt, &run.Verdict)
}

func (d *DB) ListFindingPoCRuns(ctx context.Context, findingID int64) ([]FindingPoCRun, error) {
	rows, err := d.QueryContext(ctx, `SELECT id,finding_id,draft_version,artifact_path,script_snapshot,script_sha256,language,exit_code,timed_out,stdout,stderr,verdict,created_at FROM finding_poc_runs WHERE finding_id=$1 ORDER BY created_at DESC LIMIT 25`, findingID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []FindingPoCRun{}
	for rows.Next() {
		var v FindingPoCRun
		if err := rows.Scan(&v.ID, &v.FindingID, &v.DraftVersion, &v.ArtifactPath, &v.ScriptSnapshot, &v.ScriptSHA256, &v.Language, &v.ExitCode, &v.TimedOut, &v.Stdout, &v.Stderr, &v.Verdict, &v.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

func (d *DB) SetFindingPoCRunVerdict(ctx context.Context, findingID, runID int64, verdict string) (bool, error) {
	result, err := d.ExecContext(ctx, `UPDATE finding_poc_runs SET verdict=$3 WHERE id=$2 AND finding_id=$1`, findingID, runID, verdict)
	if err != nil {
		return false, err
	}
	n, err := result.RowsAffected()
	return n > 0, err
}
