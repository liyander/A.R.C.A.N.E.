package server

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"strings"

	"github.com/Autumn-27/artex/agent"
	"github.com/Autumn-27/artex/db"
	actool "github.com/Autumn-27/norma/tool"
)

// researchFeatureTools are shared by task agents and chat agents through hostTools.
func (s *Server) researchFeatureTools() []actool.CoreTool {
	return []actool.CoreTool{s.toolInframap(), s.toolAppmap(), s.toolSourceMap(), s.toolStartExploitDevelopment(), s.toolASVSCatalog(), s.toolTaskASVSCoverage(), s.toolSetTaskASVSCoverage(), s.toolFindingPriority(), s.toolSetFindingPriority(), s.toolEngagementPolicy(), s.toolSaveFindingPoC(), s.toolValidateFindingPoC()}
}

func (s *Server) toolSaveFindingPoC() actool.CoreTool {
	return wrTool("save_finding_poc", "Save a reproducible Python or shell PoC draft for a finding; the draft is separate from the original evidence.", objSchema(map[string]any{"finding_id": map[string]any{"type": "integer"}, "language": strParam("python or shell"), "script": strParam("PoC script"), "steps": strParam("Reproduction steps"), "expected_result": strParam("Observable result")}, "finding_id", "language", "script"), func(ctx context.Context, in json.RawMessage) (actool.Result, error) {
		var a struct {
			FindingID      int64  `json:"finding_id"`
			Language       string `json:"language"`
			Script         string `json:"script"`
			Steps          string `json:"steps"`
			ExpectedResult string `json:"expected_result"`
		}
		if err := json.Unmarshal(in, &a); err != nil {
			return actool.Errorf(err.Error()), nil
		}
		if a.FindingID <= 0 || len(a.Script) > 400000 || len(a.Steps) > 40000 || len(a.ExpectedResult) > 40000 {
			return actool.Errorf("invalid PoC fields"), nil
		}
		current, err := s.m.pg.GetFindingExploit(ctx, a.FindingID)
		if err != nil {
			return actool.Errorf(err.Error()), nil
		}
		draft := db.FindingExploit{FindingID: a.FindingID, Language: a.Language, Script: a.Script, Steps: a.Steps, ExpectedResult: a.ExpectedResult}
		if current != nil {
			draft.Version = current.Version
		}
		saved, err := s.m.pg.SaveFindingExploit(ctx, draft)
		if err != nil {
			return actool.Errorf(err.Error()), nil
		}
		return jsonResult(saved)
	})
}

func (s *Server) toolValidateFindingPoC() actool.CoreTool {
	return wrTool("validate_finding_poc", "Run a saved Python or shell PoC in the network-isolated Linux sandbox, optionally mounting a workspace artifact read-only. Returns exit status and output; a human must review the verdict.", objSchema(map[string]any{"finding_id": map[string]any{"type": "integer"}, "artifact_path": strParam("Optional workspace-relative binary or repository path")}, "finding_id"), func(ctx context.Context, in json.RawMessage) (actool.Result, error) {
		var a struct {
			FindingID    int64  `json:"finding_id"`
			ArtifactPath string `json:"artifact_path"`
		}
		if err := json.Unmarshal(in, &a); err != nil {
			return actool.Errorf(err.Error()), nil
		}
		if a.FindingID <= 0 {
			return actool.Errorf("invalid finding id"), nil
		}
		body, _ := json.Marshal(map[string]string{"artifact_path": a.ArtifactPath})
		req := httptest.NewRequest(http.MethodPost, "/api/exploration/findings/"+strconv.FormatInt(a.FindingID, 10)+"/poc-runs", strings.NewReader(string(body))).WithContext(ctx)
		req.SetPathValue("id", strconv.FormatInt(a.FindingID, 10))
		rec := httptest.NewRecorder()
		s.findingPoCRuns(rec, req)
		if rec.Code != 200 {
			return actool.Errorf(strings.TrimSpace(rec.Body.String())), nil
		}
		return actool.Text(rec.Body.String()), nil
	})
}

func (s *Server) toolSetFindingPriority() actool.CoreTool {
	return wrTool("set_finding_priority_context", "Set a finding's CVE, exposure, and reproducibility context for priority scoring.", objSchema(map[string]any{"finding_id": map[string]any{"type": "integer"}, "cve_id": strParam("Optional CVE ID"), "exposure": strParam("unknown, internal, or internet"), "reproducibility": strParam("unconfirmed, manual, or automated")}, "finding_id", "exposure", "reproducibility"), func(ctx context.Context, in json.RawMessage) (actool.Result, error) {
		var a struct {
			FindingID       int64  `json:"finding_id"`
			CVEID           string `json:"cve_id"`
			Exposure        string `json:"exposure"`
			Reproducibility string `json:"reproducibility"`
		}
		if err := json.Unmarshal(in, &a); err != nil {
			return actool.Errorf(err.Error()), nil
		}
		a.CVEID = strings.ToUpper(strings.TrimSpace(a.CVEID))
		if a.FindingID <= 0 || a.CVEID != "" && !cvePattern.MatchString(a.CVEID) {
			return actool.Errorf("invalid finding or CVE"), nil
		}
		if a.Exposure != "unknown" && a.Exposure != "internal" && a.Exposure != "internet" {
			return actool.Errorf("invalid exposure"), nil
		}
		if a.Reproducibility != "unconfirmed" && a.Reproducibility != "manual" && a.Reproducibility != "automated" {
			return actool.Errorf("invalid reproducibility"), nil
		}
		p, err := s.loadFindingPriority(ctx, a.FindingID)
		if err != nil {
			return actool.Errorf(err.Error()), nil
		}
		if p.CVEID != a.CVEID {
			p.KEV = nil
			p.EPSS = nil
			p.SignalsAt = nil
		}
		p.CVEID = a.CVEID
		p.Exposure = a.Exposure
		p.Reproducibility = a.Reproducibility
		_, err = s.m.pg.ExecContext(ctx, `INSERT INTO finding_priority(finding_id,cve_id,exposure,reproducibility,kev,epss,signals_at) VALUES($1,$2,$3,$4,$5,$6,$7) ON CONFLICT(finding_id) DO UPDATE SET cve_id=EXCLUDED.cve_id,exposure=EXCLUDED.exposure,reproducibility=EXCLUDED.reproducibility,kev=EXCLUDED.kev,epss=EXCLUDED.epss,signals_at=EXCLUDED.signals_at,updated_at=now()`, a.FindingID, p.CVEID, p.Exposure, p.Reproducibility, p.KEV, p.EPSS, p.SignalsAt)
		if err != nil {
			return actool.Errorf(err.Error()), nil
		}
		if err := s.scoreFindingPriority(ctx, &p); err != nil {
			return actool.Errorf(err.Error()), nil
		}
		return jsonResult(p)
	})
}

func (s *Server) toolSetTaskASVSCoverage() actool.CoreTool {
	return wrTool("set_task_asvs_coverage", "Record a task's ASVS 5.0.0 test status for a target, with evidence required for passed or failed.", objSchema(map[string]any{"task_id": map[string]any{"type": "integer"}, "requirement_id": strParam("ASVS requirement ID"), "target": strParam("Endpoint or component under test"), "status": strParam("untested, testing, passed, failed, or not_applicable"), "evidence": strParam("Concrete test evidence or finding reference")}, "task_id", "requirement_id", "status"), func(ctx context.Context, in json.RawMessage) (actool.Result, error) {
		var a asvsCoverage
		if err := json.Unmarshal(in, &a); err != nil {
			return actool.Errorf(err.Error()), nil
		}
		valid := false
		reqs, err := asvsRequirements()
		if err != nil {
			return actool.Errorf(err.Error()), nil
		}
		for _, v := range reqs {
			if v.ID == a.RequirementID {
				valid = true
				break
			}
		}
		if !valid {
			return actool.Errorf("unknown ASVS requirement"), nil
		}
		switch a.Status {
		case "untested", "testing", "passed", "failed", "not_applicable":
		default:
			return actool.Errorf("invalid status"), nil
		}
		if (a.Status == "passed" || a.Status == "failed") && strings.TrimSpace(a.Evidence) == "" {
			return actool.Errorf("evidence required"), nil
		}
		if a.TaskID <= 0 || len(a.Target) > 500 || len(a.Evidence) > 10000 {
			return actool.Errorf("invalid task, target, or evidence"), nil
		}
		err = s.m.pg.QueryRowContext(ctx, `INSERT INTO task_asvs_coverage(task_id,requirement_id,target,status,evidence) VALUES($1,$2,$3,$4,$5) ON CONFLICT(task_id,requirement_id,target) DO UPDATE SET status=EXCLUDED.status,evidence=EXCLUDED.evidence,updated_at=now() RETURNING updated_at`, a.TaskID, a.RequirementID, a.Target, a.Status, a.Evidence).Scan(&a.UpdatedAt)
		if err != nil {
			return actool.Errorf(err.Error()), nil
		}
		return jsonResult(a)
	})
}

func (s *Server) toolSourceMap() actool.CoreTool {
	return roTool("source_map", "Scan a workspace repository for application routes, functions, and infrastructure definitions with file and line evidence.", objSchema(map[string]any{"dir": strParam("Workspace-relative source directory"), "kind": strParam("Optional filter: route, function, or infrastructure")}, "dir"), func(_ context.Context, in json.RawMessage) (actool.Result, error) {
		var a struct {
			Dir  string `json:"dir"`
			Kind string `json:"kind"`
		}
		if err := json.Unmarshal(in, &a); err != nil {
			return actool.Errorf(err.Error()), nil
		}
		root, ok := s.sourceMapRoot(a.Dir)
		if !ok {
			return actool.Errorf("invalid directory"), nil
		}
		info, err := os.Stat(root)
		if err != nil || !info.IsDir() {
			return actool.Errorf("directory not found"), nil
		}
		records, edges, scanned, truncated := scanSourceMap(root)
		out := []sourceEvidence{}
		for _, v := range records {
			if a.Kind == "" || v.Kind == a.Kind {
				out = append(out, v)
				if len(out) >= 500 {
					truncated = true
					break
				}
			}
		}
		if len(edges) > 500 {
			edges = edges[:500]
			truncated = true
		}
		return jsonResult(map[string]any{"records": out, "edges": edges, "files_scanned": scanned, "truncated": truncated})
	})
}

func (s *Server) toolASVSCatalog() actool.CoreTool {
	return roTool("asvs_catalog", "Read OWASP ASVS 5.0.0 requirements, with an optional search query. Returns up to 50 matches.", objSchema(map[string]any{"query": strParam("Requirement ID or keyword")}), func(_ context.Context, in json.RawMessage) (actool.Result, error) {
		var a struct {
			Query string `json:"query"`
		}
		if err := json.Unmarshal(in, &a); err != nil {
			return actool.Errorf(err.Error()), nil
		}
		all, err := asvsRequirements()
		if err != nil {
			return actool.Errorf(err.Error()), nil
		}
		out := []asvsRequirement{}
		q := strings.ToLower(a.Query)
		for _, v := range all {
			if q == "" || strings.Contains(strings.ToLower(v.ID+" "+v.Description+" "+v.ChapterName), q) {
				out = append(out, v)
				if len(out) >= 50 {
					break
				}
			}
		}
		return jsonResult(map[string]any{"version": "5.0.0", "matches": out})
	})
}

func (s *Server) toolTaskASVSCoverage() actool.CoreTool {
	return roTool("task_asvs_coverage", "Read recorded ASVS testing status and evidence for a task.", objSchema(map[string]any{"task_id": map[string]any{"type": "integer"}}, "task_id"), func(ctx context.Context, in json.RawMessage) (actool.Result, error) {
		var a struct {
			TaskID int64 `json:"task_id"`
		}
		if err := json.Unmarshal(in, &a); err != nil {
			return actool.Errorf(err.Error()), nil
		}
		rows, err := s.m.pg.QueryContext(ctx, `SELECT requirement_id,target,status,evidence,updated_at FROM task_asvs_coverage WHERE task_id=$1 ORDER BY requirement_id,target LIMIT 1000`, a.TaskID)
		if err != nil {
			return actool.Errorf(err.Error()), nil
		}
		defer rows.Close()
		out := []asvsCoverage{}
		for rows.Next() {
			var v asvsCoverage
			v.TaskID = a.TaskID
			if err := rows.Scan(&v.RequirementID, &v.Target, &v.Status, &v.Evidence, &v.UpdatedAt); err != nil {
				return actool.Errorf(err.Error()), nil
			}
			out = append(out, v)
		}
		return jsonResult(out)
	})
}

func (s *Server) toolFindingPriority() actool.CoreTool {
	return roTool("finding_priority", "Read severity, exposure, reproducibility, KEV, EPSS, and calculated priority for a finding.", objSchema(map[string]any{"finding_id": map[string]any{"type": "integer"}}, "finding_id"), func(ctx context.Context, in json.RawMessage) (actool.Result, error) {
		var a struct {
			FindingID int64 `json:"finding_id"`
		}
		if err := json.Unmarshal(in, &a); err != nil {
			return actool.Errorf(err.Error()), nil
		}
		p, err := s.loadFindingPriority(ctx, a.FindingID)
		if err != nil {
			return actool.Errorf(err.Error()), nil
		}
		if err := s.scoreFindingPriority(ctx, &p); err != nil {
			return actool.Errorf(err.Error()), nil
		}
		return jsonResult(p)
	})
}

func (s *Server) toolEngagementPolicy() actool.CoreTool {
	return roTool("engagement_policy", "Read enforced allowed targets, excluded targets, permitted tools, and test window for a task.", objSchema(map[string]any{"task_id": map[string]any{"type": "integer"}}, "task_id"), func(ctx context.Context, in json.RawMessage) (actool.Result, error) {
		var a struct {
			TaskID int64 `json:"task_id"`
		}
		if err := json.Unmarshal(in, &a); err != nil {
			return actool.Errorf(err.Error()), nil
		}
		p, err := s.m.pg.GetEngagementPolicy(ctx, a.TaskID)
		if err != nil {
			return actool.Errorf(err.Error()), nil
		}
		return jsonResult(p)
	})
}

func (s *Server) toolInframap() actool.CoreTool {
	return roTool("inframap", "Read the complete recorded infrastructure map by asset type, including domains, IPs, services, and endpoints. Use offset to page through results.",
		objSchema(map[string]any{
			"type":   strParam("Asset type: root_domain, ip, subdomain, app, service, or endpoint"),
			"offset": map[string]any{"type": "integer", "description": "Page offset, default 0"},
		}, "type"),
		func(_ context.Context, in json.RawMessage) (actool.Result, error) {
			var a struct {
				Type   string `json:"type"`
				Offset int    `json:"offset"`
			}
			if err := json.Unmarshal(in, &a); err != nil {
				return actool.Errorf(err.Error()), nil
			}
			valid := map[string]bool{"root_domain": true, "ip": true, "subdomain": true, "app": true, "service": true, "endpoint": true}
			if !valid[a.Type] {
				return actool.Errorf("invalid asset type"), nil
			}
			if a.Offset < 0 {
				a.Offset = 0
			}
			as := s.assetStore()
			if as == nil {
				return actool.Errorf("asset library unavailable"), nil
			}
			total, err := as.CountByType(a.Type)
			if err != nil {
				return actool.Errorf(err.Error()), nil
			}
			assets, err := as.QueryByType(a.Type, 200, a.Offset)
			if err != nil {
				return actool.Errorf(err.Error()), nil
			}
			return jsonResult(map[string]any{"type": a.Type, "total": total, "offset": a.Offset, "assets": assets})
		})
}

func (s *Server) toolAppmap() actool.CoreTool {
	return roTool("appmap", "Read recorded application components, services, or endpoints with methods, parameters, technologies, and authentication. Use offset to page through results.",
		objSchema(map[string]any{
			"type":   strParam("Application asset type: app, service, or endpoint"),
			"offset": map[string]any{"type": "integer", "description": "Page offset, default 0"},
		}, "type"),
		func(_ context.Context, in json.RawMessage) (actool.Result, error) {
			var a struct {
				Type   string `json:"type"`
				Offset int    `json:"offset"`
			}
			if err := json.Unmarshal(in, &a); err != nil {
				return actool.Errorf(err.Error()), nil
			}
			if a.Type != "app" && a.Type != "service" && a.Type != "endpoint" {
				return actool.Errorf("type must be app, service, or endpoint"), nil
			}
			if a.Offset < 0 {
				a.Offset = 0
			}
			as := s.assetStore()
			if as == nil {
				return actool.Errorf("asset library unavailable"), nil
			}
			total, err := as.CountByType(a.Type)
			if err != nil {
				return actool.Errorf(err.Error()), nil
			}
			assets, err := as.QueryByType(a.Type, 200, a.Offset)
			if err != nil {
				return actool.Errorf(err.Error()), nil
			}
			return jsonResult(map[string]any{"type": a.Type, "total": total, "offset": a.Offset, "assets": assets})
		})
}

func (s *Server) toolStartExploitDevelopment() actool.CoreTool {
	return wrTool("start_exploit_development", "Create an authorized exploit development task from a repository URL or existing binary path. CVE and vulnerability analysis are optional. The task discovers and validates vulnerabilities before developing a PoC.",
		objSchema(map[string]any{
			"repository":  strParam("Repository URL, if source is available"),
			"binary_path": strParam("Existing uploaded binary path, if available"),
			"cve":         strParam("Optional CVE ID"),
			"analysis":    strParam("Optional known vulnerability details"),
		}),
		func(ctx context.Context, in json.RawMessage) (actool.Result, error) {
			var a struct {
				Repository string `json:"repository"`
				BinaryPath string `json:"binary_path"`
				CVE        string `json:"cve"`
				Analysis   string `json:"analysis"`
			}
			if err := json.Unmarshal(in, &a); err != nil {
				return actool.Errorf(err.Error()), nil
			}
			if strings.TrimSpace(a.Repository) == "" && strings.TrimSpace(a.BinaryPath) == "" {
				return actool.Errorf("repository or binary_path is required"), nil
			}
			description := fmt.Sprintf("Analyze the provided artifact for vulnerabilities within the authorized scope. Validate candidates and record confirmed findings. Develop a minimal reproducible PoC for each confirmed finding. Check primary advisories and Exploit Database when relevant. Repository: %s\nBinary: %s\nCVE: %s\nKnown analysis: %s", a.Repository, a.BinaryPath, a.CVE, a.Analysis)
			options := db.TaskCreateOptions{}
			parentID := agent.RunInfoFrom(ctx).TaskID
			if parentID > 0 {
				parent, ok := s.m.Task(strconv.FormatInt(parentID, 10))
				if !ok {
					return actool.Errorf("current task is unavailable"), nil
				}
				options.SourceTaskIDs = []int64{parentID}
				options.CompanyIDs = append([]int64(nil), parent.CompanyIDs...)
			}
			task, err := s.m.CreateTaskWithOptions(description, "Discover and validate vulnerabilities, then develop scoped proof of concepts", options)
			if err != nil {
				return actool.Errorf(err.Error()), nil
			}
			if parentID > 0 {
				policy, policyErr := s.m.pg.GetEngagementPolicy(ctx, parentID)
				if policyErr == nil {
					policy.TaskID, _ = strconv.ParseInt(task.ID, 10, 64)
					if saveErr := s.m.pg.SaveEngagementPolicy(ctx, policy); saveErr != nil {
						return actool.Errorf(saveErr.Error()), nil
					}
				} else if !errors.Is(policyErr, sql.ErrNoRows) {
					return actool.Errorf(policyErr.Error()), nil
				}
			}
			s.launchTask(task, description, true)
			return jsonResult(map[string]any{"task_id": task.ID})
		})
}
