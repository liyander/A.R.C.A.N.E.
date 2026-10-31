package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"testing"
	"time"
)

func TestRiskRankingWithCrownJewel(t *testing.T) {
	m, do, _ := setupSecServer(t)
	task, err := m.CreateTask("risk ranking", "goal", nil, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	taskID, _ := strconv.ParseInt(task.ID, 10, 64)
	defer m.pg.DeleteTask(taskID)
	tag := fmt.Sprintf("r%d", time.Now().UnixNano())

	insertAsset := func(q string, args ...any) int64 {
		t.Helper()
		var id int64
		if err := m.pg.QueryRow(q, args...).Scan(&id); err != nil {
			t.Fatalf("insert asset: %v", err)
		}
		t.Cleanup(func() { m.pg.Exec(`DELETE FROM assets WHERE id = $1`, id) })
		return id
	}
	root := insertAsset(`INSERT INTO assets (type, domain, task_ids) VALUES ('root_domain', $1, ARRAY[$2::bigint]) RETURNING id`, tag+".test", taskID)
	pay := insertAsset(`INSERT INTO assets (type, domain, root_domain, task_ids) VALUES ('subdomain', $1, $2, ARRAY[$3::bigint]) RETURNING id`, "pay."+tag+".test", tag+".test", taskID)
	svc := insertAsset(`INSERT INTO assets (type, url, domain, service_type, task_ids) VALUES ('service', $1, $2, 'http', ARRAY[$3::bigint]) RETURNING id`, "https://pay."+tag+".test", "pay."+tag+".test", taskID)
	blog := insertAsset(`INSERT INTO assets (type, domain, task_ids) VALUES ('root_domain', $1, ARRAY[$2::bigint]) RETURNING id`, "blog-"+tag+".test", taskID)
	_ = root

	insertFinding := func(name, sev string, assetID int64) int64 {
		t.Helper()
		var id int64
		err := m.pg.QueryRow(`INSERT INTO findings (task_id, name, severity, asset_ids) VALUES ($1, $2, $3, $4::jsonb) RETURNING id`,
			taskID, name, sev, fmt.Sprintf("[%d]", assetID)).Scan(&id)
		if err != nil {
			t.Fatalf("insert finding: %v", err)
		}
		t.Cleanup(func() { m.pg.Exec(`DELETE FROM findings WHERE id = $1`, id) })
		return id
	}
	nearJewel := insertFinding("medium near payments", "medium", pay)
	farCritical := insertFinding("critical on blog", "critical", blog)

	if rec := do(http.MethodPost, "/api/risk/crown-jewels", `{"asset_id":999999999}`); rec.Code != http.StatusNotFound {
		t.Fatalf("missing asset status=%d", rec.Code)
	}
	if rec := do(http.MethodPost, "/api/risk/crown-jewels", fmt.Sprintf(`{"asset_id":%d,"label":"Payments"}`, svc)); rec.Code != http.StatusOK {
		t.Fatalf("set jewel: %d %s", rec.Code, rec.Body.String())
	}
	defer m.pg.DeleteCrownJewel(svc)

	rec := do(http.MethodGet, "/api/risk/findings?task_id="+task.ID, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("rank: %d %s", rec.Code, rec.Body.String())
	}
	var got struct {
		Findings []struct {
			Finding struct {
				ID int64 `json:"id"`
			} `json:"finding"`
			Score     float64 `json:"score"`
			JewelHops int     `json:"jewel_hops"`
			Path      []struct {
				ID int64 `json:"id"`
			} `json:"path"`
		} `json:"findings"`
		Graph map[string]int `json:"graph"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if len(got.Findings) != 2 || got.Graph["crown_jewels"] < 1 {
		t.Fatalf("unexpected result: %s", rec.Body.String())
	}
	if got.Findings[0].Finding.ID != nearJewel || got.Findings[0].JewelHops != 1 {
		t.Fatalf("finding next to the crown jewel should rank first: %s", rec.Body.String())
	}
	if p := got.Findings[0].Path; len(p) != 2 || p[0].ID != pay || p[1].ID != svc {
		t.Fatalf("path wrong: %+v", p)
	}
	if got.Findings[1].Finding.ID != farCritical || got.Findings[1].JewelHops != -1 {
		t.Fatalf("unrelated critical should rank second with no jewel path: %+v", got.Findings[1])
	}

	if rec := do(http.MethodGet, "/api/risk/crown-jewels", ""); rec.Code != http.StatusOK {
		t.Fatalf("list jewels: %d", rec.Code)
	}
	if rec := do(http.MethodDelete, fmt.Sprintf("/api/risk/crown-jewels/%d", svc), ""); rec.Code != http.StatusOK {
		t.Fatalf("delete jewel: %d", rec.Code)
	}
}
