package vulnintel

import (
	"bufio"
	"bytes"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"io"
	"strconv"
	"strings"
)

// osvRecord is the subset of the OSV schema we use.
type osvRecord struct {
	ID       string   `json:"id"`
	Aliases  []string `json:"aliases"`
	Summary  string   `json:"summary"`
	Details  string   `json:"details"`
	Severity []struct {
		Type  string `json:"type"`
		Score string `json:"score"`
	} `json:"severity"`
	DatabaseSpecific struct {
		Severity string `json:"severity"`
	} `json:"database_specific"`
	Affected []struct {
		Package struct {
			Ecosystem string `json:"ecosystem"`
			Name      string `json:"name"`
		} `json:"package"`
		Ranges []struct {
			Type   string `json:"type"`
			Events []struct {
				Introduced   string `json:"introduced"`
				Fixed        string `json:"fixed"`
				LastAffected string `json:"last_affected"`
			} `json:"events"`
		} `json:"ranges"`
		Versions []string `json:"versions"`
	} `json:"affected"`
}

// ParseOSV accepts one OSV record, a JSON array of records, or newline-delimited
// records, and returns one Advisory per affected package.
func ParseOSV(data []byte) ([]Advisory, error) {
	data = bytes.TrimSpace(data)
	if len(data) == 0 {
		return nil, fmt.Errorf("empty OSV input")
	}
	var recs []osvRecord
	switch data[0] {
	case '[':
		if err := json.Unmarshal(data, &recs); err != nil {
			return nil, fmt.Errorf("parse OSV array: %w", err)
		}
	case '{':
		dec := json.NewDecoder(bytes.NewReader(data))
		for {
			var r osvRecord
			if err := dec.Decode(&r); err == io.EOF {
				break
			} else if err != nil {
				return nil, fmt.Errorf("parse OSV record: %w", err)
			}
			recs = append(recs, r)
		}
	default:
		return nil, fmt.Errorf("OSV input must be a JSON object or array")
	}
	var out []Advisory
	for _, r := range recs {
		if r.ID == "" {
			continue
		}
		cves := cveAliases(r.ID, r.Aliases)
		summary := r.Summary
		if summary == "" {
			summary = firstLine(r.Details)
		}
		cvss := 0.0
		for _, s := range r.Severity {
			if f, err := strconv.ParseFloat(s.Score, 64); err == nil {
				cvss = f // some feeds store the base score directly
			} else if strings.HasPrefix(s.Type, "CVSS") {
				cvss = cvssFromVector(s.Score)
			}
		}
		sev := strings.ToLower(r.DatabaseSpecific.Severity)
		if sev == "moderate" {
			sev = "medium"
		}
		if sev == "" && cvss > 0 {
			sev = severityFromCVSS(cvss)
		}
		for _, a := range r.Affected {
			if a.Package.Name == "" {
				continue
			}
			adv := Advisory{
				ID: r.ID, CVEs: cves, Summary: summary, Severity: sev, CVSS: cvss,
				Ecosystem: a.Package.Ecosystem, Package: a.Package.Name, Versions: a.Versions,
			}
			for _, rg := range a.Ranges {
				if rg.Type == "GIT" {
					continue // commit hashes cannot be compared to versions
				}
				adv.Ranges = append(adv.Ranges, eventsToRanges(rg.Events)...)
			}
			out = append(out, adv)
		}
	}
	return out, nil
}

// eventsToRanges turns an OSV event list (introduced/fixed/last_affected in
// order) into closed intervals.
func eventsToRanges(events []struct {
	Introduced   string `json:"introduced"`
	Fixed        string `json:"fixed"`
	LastAffected string `json:"last_affected"`
}) []Range {
	var out []Range
	var cur *Range
	for _, e := range events {
		switch {
		case e.Introduced != "":
			if cur != nil {
				out = append(out, *cur)
			}
			cur = &Range{Introduced: e.Introduced}
		case e.Fixed != "":
			if cur == nil {
				cur = &Range{}
			}
			cur.Fixed = e.Fixed
			out = append(out, *cur)
			cur = nil
		case e.LastAffected != "":
			if cur == nil {
				cur = &Range{}
			}
			cur.LastAffected = e.LastAffected
			out = append(out, *cur)
			cur = nil
		}
	}
	if cur != nil {
		out = append(out, *cur) // introduced with no fix yet: open-ended
	}
	return out
}

func cveAliases(id string, aliases []string) []string {
	var out []string
	seen := map[string]bool{}
	for _, a := range append([]string{id}, aliases...) {
		a = strings.ToUpper(strings.TrimSpace(a))
		if strings.HasPrefix(a, "CVE-") && !seen[a] {
			seen[a] = true
			out = append(out, a)
		}
	}
	return out
}

func firstLine(s string) string {
	s = strings.TrimSpace(s)
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		s = s[:i]
	}
	if len(s) > 240 {
		s = s[:240] + "…"
	}
	return s
}

func severityFromCVSS(f float64) string {
	switch {
	case f >= 9:
		return "critical"
	case f >= 7:
		return "high"
	case f >= 4:
		return "medium"
	case f > 0:
		return "low"
	}
	return ""
}

// cvssFromVector gives a coarse base-score estimate from a CVSS v3 vector when
// no numeric score is supplied: it keys off the impact metrics only. Exact
// scoring is not needed for ranking, only the band.
func cvssFromVector(v string) float64 {
	if !strings.Contains(v, "/") {
		return 0
	}
	high := 0
	for _, m := range []string{"C:H", "I:H", "A:H"} {
		if strings.Contains(v, m) {
			high++
		}
	}
	network := strings.Contains(v, "AV:N")
	noAuth := strings.Contains(v, "PR:N")
	switch {
	case high == 3 && network && noAuth:
		return 9.8
	case high >= 2 && network:
		return 8.1
	case high >= 1:
		return 7.0
	case strings.Contains(v, ":L"):
		return 5.3
	}
	return 4.0
}

// ParseKEV parses the CISA KEV JSON catalog.
func ParseKEV(data []byte) ([]KEVEntry, error) {
	var cat struct {
		Vulnerabilities []struct {
			CVEID                      string `json:"cveID"`
			VulnerabilityName          string `json:"vulnerabilityName"`
			DateAdded                  string `json:"dateAdded"`
			KnownRansomwareCampaignUse string `json:"knownRansomwareCampaignUse"`
		} `json:"vulnerabilities"`
	}
	if err := json.Unmarshal(data, &cat); err != nil {
		return nil, fmt.Errorf("parse KEV: %w", err)
	}
	out := make([]KEVEntry, 0, len(cat.Vulnerabilities))
	for _, v := range cat.Vulnerabilities {
		id := strings.ToUpper(strings.TrimSpace(v.CVEID))
		if !strings.HasPrefix(id, "CVE-") {
			continue
		}
		out = append(out, KEVEntry{
			CVE: id, Name: v.VulnerabilityName, DateAdded: v.DateAdded,
			Ransomware: strings.EqualFold(v.KnownRansomwareCampaignUse, "Known"),
		})
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("KEV catalog contains no vulnerabilities")
	}
	return out, nil
}

// ParseEPSS parses the FIRST EPSS CSV ("cve,epss,percentile", optionally
// preceded by a "#model_version…" comment line).
func ParseEPSS(r io.Reader) ([]EPSSScore, error) {
	br := bufio.NewReader(r)
	var lines bytes.Buffer
	for {
		line, err := br.ReadString('\n')
		if !strings.HasPrefix(line, "#") {
			lines.WriteString(line)
		}
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
	}
	cr := csv.NewReader(&lines)
	cr.FieldsPerRecord = -1
	rows, err := cr.ReadAll()
	if err != nil {
		return nil, fmt.Errorf("parse EPSS: %w", err)
	}
	var out []EPSSScore
	for i, row := range rows {
		if len(row) < 2 {
			continue
		}
		if i == 0 && strings.EqualFold(strings.TrimSpace(row[0]), "cve") {
			continue // header
		}
		id := strings.ToUpper(strings.TrimSpace(row[0]))
		if !strings.HasPrefix(id, "CVE-") {
			continue
		}
		score, err := strconv.ParseFloat(strings.TrimSpace(row[1]), 64)
		if err != nil {
			continue
		}
		s := EPSSScore{CVE: id, Score: score}
		if len(row) > 2 {
			s.Percentile, _ = strconv.ParseFloat(strings.TrimSpace(row[2]), 64)
		}
		out = append(out, s)
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("EPSS file contains no scores")
	}
	return out, nil
}
