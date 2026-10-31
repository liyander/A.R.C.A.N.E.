package db

import (
	"database/sql"
	"encoding/json"
	"errors"
	"strconv"
	"time"

	"github.com/Autumn-27/artex/riskgraph"
)

// ErrAssetNotFound is returned when a crown jewel names a missing asset.
var ErrAssetNotFound = errors.New("asset not found")

// CrownJewel is a business-critical asset.
type CrownJewel struct {
	AssetID   int64     `json:"asset_id"`
	Label     string    `json:"label"`
	Type      string    `json:"type"`
	Display   string    `json:"display"` // asset's own name (domain, ip, url…)
	CreatedAt time.Time `json:"created_at"`
}

// assetDisplay renders the most recognizable name an asset has.
const assetDisplay = `COALESCE(NULLIF(a.url,''), NULLIF(a.domain,''), NULLIF(a.ip,''), NULLIF(a.app_name,''), NULLIF(a.bundle_id,''), '')`

// ListCrownJewels returns all crown jewels with their asset names.
func (d *DB) ListCrownJewels() ([]CrownJewel, error) {
	rows, err := d.Query(`SELECT c.asset_id, c.label, a.type, ` + assetDisplay + `, c.created_at
		FROM crown_jewels c JOIN assets a ON a.id = c.asset_id ORDER BY c.created_at`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []CrownJewel
	for rows.Next() {
		var c CrownJewel
		if err := rows.Scan(&c.AssetID, &c.Label, &c.Type, &c.Display, &c.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// SetCrownJewel marks (or relabels) an asset as a crown jewel.
func (d *DB) SetCrownJewel(assetID int64, label string) (*CrownJewel, error) {
	var c CrownJewel
	err := d.QueryRow(`SELECT a.id, a.type, `+assetDisplay+` FROM assets a WHERE a.id = $1`, assetID).
		Scan(&c.AssetID, &c.Type, &c.Display)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrAssetNotFound
	}
	if err != nil {
		return nil, err
	}
	err = d.QueryRow(`INSERT INTO crown_jewels (asset_id, label) VALUES ($1, $2)
		ON CONFLICT (asset_id) DO UPDATE SET label = EXCLUDED.label
		RETURNING label, created_at`, assetID, label).Scan(&c.Label, &c.CreatedAt)
	if err != nil {
		return nil, err
	}
	return &c, nil
}

// DeleteCrownJewel unmarks an asset.
func (d *DB) DeleteCrownJewel(assetID int64) error {
	_, err := d.Exec(`DELETE FROM crown_jewels WHERE asset_id = $1`, assetID)
	return err
}

// RiskGraphNodes loads the assets used to build the risk graph: one task's
// assets when taskID is set, otherwise the whole inventory (bounded).
func (d *DB) RiskGraphNodes(taskID *int64, limit int) ([]riskgraph.Node, error) {
	if limit <= 0 || limit > 50000 {
		limit = 20000
	}
	q := `SELECT a.id, a.type, ` + assetDisplay + `, COALESCE(a.domain,''), COALESCE(a.root_domain,''),
		COALESCE(a.ip,''), COALESCE(a.url,''), COALESCE(array_to_json(a.bound_domains)::text, '[]'),
		COALESCE(array_to_json(a.record_value)::text, '[]')
		FROM assets a `
	var (
		rows *sql.Rows
		err  error
	)
	if taskID != nil {
		rows, err = d.Query(q+`WHERE $1 = ANY(a.task_ids) OR a.id IN (SELECT asset_id FROM crown_jewels)
			ORDER BY a.id LIMIT $2`, *taskID, limit)
	} else {
		rows, err = d.Query(q+`ORDER BY a.last_seen DESC LIMIT $1`, limit)
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []riskgraph.Node
	for rows.Next() {
		var n riskgraph.Node
		var bound, records string
		if err := rows.Scan(&n.ID, &n.Type, &n.Label, &n.Domain, &n.RootDomain, &n.IP, &n.URL, &bound, &records); err != nil {
			return nil, err
		}
		_ = json.Unmarshal([]byte(bound), &n.BoundDomains)
		_ = json.Unmarshal([]byte(records), &n.RecordValues)
		out = append(out, n)
	}
	return out, rows.Err()
}

// RiskFindings returns open findings (not fixed, false positive, …) with their
// asset links, for one task or all tasks.
func (d *DB) RiskFindings(taskID *int64, limit int) ([]riskgraph.Finding, error) {
	if limit <= 0 || limit > 10000 {
		limit = 2000
	}
	q := `SELECT id, task_id, COALESCE(NULLIF(name,''), vulnclass), severity, status, asset_ids FROM findings
		WHERE status NOT IN ('fixed','resolved','false_positive','duplicate','ignored','risk_accepted') `
	var (
		rows *sql.Rows
		err  error
	)
	if taskID != nil {
		rows, err = d.Query(q+`AND task_id = $1 ORDER BY id DESC LIMIT $2`, *taskID, limit)
	} else {
		rows, err = d.Query(q+`ORDER BY id DESC LIMIT $1`, limit)
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []riskgraph.Finding
	for rows.Next() {
		var f riskgraph.Finding
		var raw []byte
		if err := rows.Scan(&f.ID, &f.TaskID, &f.Name, &f.Severity, &f.Status, &raw); err != nil {
			return nil, err
		}
		var ids []json.Number
		if json.Unmarshal(raw, &ids) == nil {
			for _, s := range ids {
				if v, err := strconv.ParseInt(s.String(), 10, 64); err == nil {
					f.AssetIDs = append(f.AssetIDs, v)
				}
			}
		}
		out = append(out, f)
	}
	return out, rows.Err()
}
