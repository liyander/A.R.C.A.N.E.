// Package sast imports static-analysis (SAST) results and correlates them with
// runtime (DAST) findings, so a code flaw can be linked to a proven exploit.
package sast

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// MaxSARIFBytes bounds one import request.
const MaxSARIFBytes = 32 << 20

// Result is one normalized static-analysis finding.
type Result struct {
	Tool        string   `json:"tool"`
	RuleID      string   `json:"rule_id"`
	CWE         string   `json:"cwe"` // normalized "CWE-<n>", empty when unknown
	Severity    string   `json:"severity"`
	Message     string   `json:"message"`
	FilePath    string   `json:"file_path"`
	StartLine   int      `json:"start_line"`
	EndLine     int      `json:"end_line"`
	RouteHint   string   `json:"route_hint"`
	ParamHint   string   `json:"param_hint"`
	CodeTrace   []string `json:"code_trace"`
	Fingerprint string   `json:"fingerprint"`
}

type sarifLog struct {
	Runs []struct {
		Tool struct {
			Driver struct {
				Name  string `json:"name"`
				Rules []struct {
					ID               string                 `json:"id"`
					Properties       json.RawMessage        `json:"properties"`
					DefaultConfig    struct{ Level string } `json:"defaultConfiguration"`
					ShortDescription struct{ Text string }  `json:"shortDescription"`
				} `json:"rules"`
			} `json:"driver"`
		} `json:"tool"`
		Results []struct {
			RuleID     string                `json:"ruleId"`
			Level      string                `json:"level"`
			Message    struct{ Text string } `json:"message"`
			Properties json.RawMessage       `json:"properties"`
			Locations  []struct {
				PhysicalLocation struct {
					ArtifactLocation struct{ URI string } `json:"artifactLocation"`
					Region           struct {
						StartLine int `json:"startLine"`
						EndLine   int `json:"endLine"`
					} `json:"region"`
				} `json:"physicalLocation"`
			} `json:"locations"`
			CodeFlows []struct {
				ThreadFlows []struct {
					Locations []struct {
						Location struct {
							PhysicalLocation struct {
								ArtifactLocation struct{ URI string }    `json:"artifactLocation"`
								Region           struct{ StartLine int } `json:"region"`
							} `json:"physicalLocation"`
							Message struct{ Text string } `json:"message"`
						} `json:"location"`
					} `json:"locations"`
				} `json:"threadFlows"`
			} `json:"codeFlows"`
		} `json:"results"`
	} `json:"runs"`
}

var cweRe = regexp.MustCompile(`(?i)cwe[-_: ]*(\d{1,5})`)

// NormalizeCWE extracts "CWE-<n>" from free text such as "external/cwe/cwe-089".
func NormalizeCWE(s string) string {
	m := cweRe.FindStringSubmatch(s)
	if m == nil {
		return ""
	}
	n, _ := strconv.Atoi(m[1])
	return fmt.Sprintf("CWE-%d", n)
}

func propStrings(raw json.RawMessage) (tags []string, kv map[string]string) {
	kv = map[string]string{}
	if len(raw) == 0 {
		return
	}
	var p map[string]any
	if json.Unmarshal(raw, &p) != nil {
		return
	}
	for k, v := range p {
		switch x := v.(type) {
		case string:
			kv[k] = x
		case []any:
			for _, e := range x {
				if s, ok := e.(string); ok {
					tags = append(tags, s)
				}
			}
		}
	}
	return
}

func severityOf(level, securitySeverity string) string {
	if f, err := strconv.ParseFloat(securitySeverity, 64); err == nil {
		switch {
		case f >= 9:
			return "critical"
		case f >= 7:
			return "high"
		case f >= 4:
			return "medium"
		default:
			return "low"
		}
	}
	switch strings.ToLower(level) {
	case "error":
		return "high"
	case "warning":
		return "medium"
	default:
		return "low"
	}
}

// ParseSARIF converts a SARIF 2.1.0 document into normalized results. Routes and
// parameters are read from the optional result properties "route"/"endpoint" and
// "param"/"parameter" that some pipelines add; they improve correlation but are
// not required.
func ParseSARIF(data []byte) ([]Result, error) {
	var log sarifLog
	if err := json.Unmarshal(data, &log); err != nil {
		return nil, fmt.Errorf("invalid SARIF: %w", err)
	}
	if len(log.Runs) == 0 {
		return nil, errors.New("invalid SARIF: no runs")
	}
	var out []Result
	for _, run := range log.Runs {
		tool := run.Tool.Driver.Name
		ruleTags := map[string][]string{}
		ruleSev := map[string]string{}
		for _, rule := range run.Tool.Driver.Rules {
			tags, kv := propStrings(rule.Properties)
			ruleTags[rule.ID] = tags
			ruleSev[rule.ID] = kv["security-severity"]
		}
		for _, r := range run.Results {
			res := Result{Tool: tool, RuleID: r.RuleID, Message: strings.TrimSpace(r.Message.Text)}
			if len(r.Locations) > 0 {
				loc := r.Locations[0].PhysicalLocation
				res.FilePath = loc.ArtifactLocation.URI
				res.StartLine = loc.Region.StartLine
				res.EndLine = loc.Region.EndLine
				if res.EndLine == 0 {
					res.EndLine = res.StartLine
				}
			}
			tags, kv := propStrings(r.Properties)
			tags = append(tags, ruleTags[r.RuleID]...)
			tags = append(tags, r.RuleID)
			for _, t := range tags {
				if c := NormalizeCWE(t); c != "" {
					res.CWE = c
					break
				}
			}
			sev := kv["security-severity"]
			if sev == "" {
				sev = ruleSev[r.RuleID]
			}
			res.Severity = severityOf(r.Level, sev)
			res.RouteHint = firstNonEmpty(kv["route"], kv["endpoint"])
			res.ParamHint = firstNonEmpty(kv["param"], kv["parameter"])
			for _, cf := range r.CodeFlows {
				for _, tf := range cf.ThreadFlows {
					for _, l := range tf.Locations {
						pl := l.Location.PhysicalLocation
						step := fmt.Sprintf("%s:%d", pl.ArtifactLocation.URI, pl.Region.StartLine)
						if m := strings.TrimSpace(l.Location.Message.Text); m != "" {
							step += " " + m
						}
						res.CodeTrace = append(res.CodeTrace, step)
					}
				}
				break // first code flow is enough
			}
			sum := sha256.Sum256([]byte(fmt.Sprintf("%s|%s|%s|%d|%s", tool, res.RuleID, res.FilePath, res.StartLine, res.Message)))
			res.Fingerprint = hex.EncodeToString(sum[:16])
			out = append(out, res)
		}
	}
	return out, nil
}

func firstNonEmpty(v ...string) string {
	for _, s := range v {
		if strings.TrimSpace(s) != "" {
			return strings.TrimSpace(s)
		}
	}
	return ""
}
