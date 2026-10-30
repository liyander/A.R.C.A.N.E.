package sast

import (
	"encoding/json"
	"strconv"
	"strings"
)

// ExportLink is a runtime finding linked to an exported static finding.
type ExportLink struct {
	FindingID int64  `json:"finding_id"`
	Status    string `json:"status"`
	Score     int    `json:"score"`
}

// ExportItem is a static finding plus its ARTEX state, ready for SARIF export.
type ExportItem struct {
	ID     int64
	Status string
	Result
	Links []ExportLink
}

func level(sev string) string {
	switch sev {
	case "critical", "high":
		return "error"
	case "medium":
		return "warning"
	}
	return "note"
}

func securitySeverity(sev string) string {
	switch sev {
	case "critical":
		return "9.5"
	case "high":
		return "8.0"
	case "medium":
		return "5.0"
	}
	return "2.0"
}

// BuildSARIF renders findings as a SARIF 2.1.0 log. ARTEX state (verification
// status, linked runtime findings, route/parameter hints) goes into result
// properties, so the file round-trips through ParseSARIF.
func BuildSARIF(items []ExportItem) ([]byte, error) {
	type obj = map[string]any
	rules := []obj{}
	seen := map[string]bool{}
	results := []obj{}
	for _, it := range items {
		ruleID := it.RuleID
		if ruleID == "" {
			ruleID = "artex.sast"
		}
		if !seen[ruleID] {
			seen[ruleID] = true
			props := obj{"security-severity": securitySeverity(it.Severity)}
			if it.CWE != "" {
				props["tags"] = []string{it.CWE}
			}
			rules = append(rules, obj{"id": ruleID, "properties": props})
		}
		links := []obj{}
		for _, l := range it.Links {
			links = append(links, obj{"findingId": l.FindingID, "status": l.Status, "score": l.Score})
		}
		props := obj{"artex": obj{"id": it.ID, "status": it.Status, "correlations": links}}
		if it.RouteHint != "" {
			props["route"] = it.RouteHint
		}
		if it.ParamHint != "" {
			props["param"] = it.ParamHint
		}
		if it.CWE != "" {
			props["tags"] = []string{it.CWE}
		}
		region := obj{"startLine": maxInt(it.StartLine, 1)}
		if it.EndLine > it.StartLine {
			region["endLine"] = it.EndLine
		}
		res := obj{
			"ruleId":     ruleID,
			"level":      level(it.Severity),
			"message":    obj{"text": it.Message},
			"properties": props,
			"locations": []obj{{"physicalLocation": obj{
				"artifactLocation": obj{"uri": it.FilePath}, "region": region}}},
		}
		if flow := traceToFlow(it.CodeTrace); len(flow) > 0 {
			res["codeFlows"] = []obj{{"threadFlows": []obj{{"locations": flow}}}}
		}
		results = append(results, res)
	}
	doc := obj{
		"$schema": "https://json.schemastore.org/sarif-2.1.0.json",
		"version": "2.1.0",
		"runs": []obj{{
			"tool":    obj{"driver": obj{"name": "A.R.C.A.N.E.", "rules": rules}},
			"results": results,
		}},
	}
	return json.MarshalIndent(doc, "", "  ")
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

// traceToFlow turns "uri:line message" trace steps back into SARIF locations.
func traceToFlow(trace []string) []map[string]any {
	var out []map[string]any
	for _, step := range trace {
		head, msg, _ := strings.Cut(step, " ")
		uri, lineStr := head, ""
		if i := strings.LastIndex(head, ":"); i > 0 {
			uri, lineStr = head[:i], head[i+1:]
		}
		line, _ := strconv.Atoi(lineStr)
		loc := map[string]any{"physicalLocation": map[string]any{
			"artifactLocation": map[string]any{"uri": uri},
			"region":           map[string]any{"startLine": maxInt(line, 1)},
		}}
		if msg != "" {
			loc["message"] = map[string]any{"text": msg}
		}
		out = append(out, map[string]any{"location": loc})
	}
	return out
}

// VerifyPrompt builds the instruction for an exploration intent that tries to
// prove or disprove one static finding at runtime.
func VerifyPrompt(r Result) string {
	var b strings.Builder
	b.WriteString("Verify a static-analysis (SAST) finding at runtime: decide whether it is actually exploitable. ")
	b.WriteString("Static finding: " + strings.TrimSpace(r.Message))
	if r.CWE != "" {
		b.WriteString(" [" + r.CWE + "]")
	}
	b.WriteString(". Code location: " + r.FilePath)
	if r.StartLine > 0 {
		b.WriteString(":" + strconv.Itoa(r.StartLine))
	}
	b.WriteString(".")
	if r.RouteHint != "" {
		b.WriteString(" Reachable from route " + r.RouteHint + ".")
	}
	if r.ParamHint != "" {
		b.WriteString(" The tainted input is likely the parameter \"" + r.ParamHint + "\".")
	}
	if len(r.CodeTrace) > 0 {
		b.WriteString(" Data flow: " + strings.Join(r.CodeTrace, " -> ") + ".")
	}
	b.WriteString(" Stay within the authorized scope and do not run destructive actions. ")
	b.WriteString("If you confirm it, record a finding with the exact request/response as evidence (mention the route and parameter); ")
	b.WriteString("if you cannot reproduce it after reasonable attempts, record a fact explaining what you tried.")
	return b.String()
}
