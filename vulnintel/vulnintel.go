// Package vulnintel maps software components (name + version) to known
// vulnerabilities and ranks the matches by real-world risk, so the most urgent
// issues surface first.
//
// Three public feeds are understood, all importable offline:
//   - OSV (https://osv.dev) advisories: affected packages and version ranges.
//   - CISA KEV: vulnerabilities known to be exploited in the wild.
//   - EPSS (FIRST.org): probability that a CVE is exploited in the next 30 days.
//
// Priority combines them: KEV first, then high EPSS, then CVSS.
package vulnintel

import (
	"sort"
	"strings"
)

// Range is one affected interval: versions >= Introduced and < Fixed (or
// <= LastAffected). Empty bounds are open.
type Range struct {
	Introduced   string `json:"introduced,omitempty"`
	Fixed        string `json:"fixed,omitempty"`
	LastAffected string `json:"last_affected,omitempty"`
}

// Advisory is one vulnerability affecting one package.
type Advisory struct {
	ID        string   `json:"id"`   // OSV id, e.g. GHSA-… or CVE-…
	CVEs      []string `json:"cves"` // CVE aliases (used to join KEV/EPSS)
	Summary   string   `json:"summary"`
	Severity  string   `json:"severity"` // critical/high/medium/low/""
	CVSS      float64  `json:"cvss"`     // base score when known, else 0
	Ecosystem string   `json:"ecosystem"`
	Package   string   `json:"package"`
	Ranges    []Range  `json:"ranges"`
	Versions  []string `json:"versions"` // explicit affected versions, if listed
}

// KEVEntry is a CISA Known Exploited Vulnerabilities record.
type KEVEntry struct {
	CVE        string `json:"cve"`
	Name       string `json:"name"`
	DateAdded  string `json:"date_added"`
	Ransomware bool   `json:"ransomware"`
}

// EPSSScore is one EPSS record.
type EPSSScore struct {
	CVE        string  `json:"cve"`
	Score      float64 `json:"score"`      // 0..1
	Percentile float64 `json:"percentile"` // 0..1
}

// Component is a piece of software found in a target.
type Component struct {
	Name      string `json:"name"`
	Version   string `json:"version"`
	Ecosystem string `json:"ecosystem,omitempty"` // npm, PyPI, Go, … (optional filter)
	Source    string `json:"source,omitempty"`    // where it was found, e.g. package.json
}

// Priority tiers.
const (
	PriorityActNow = "act_now" // known exploited (KEV)
	PriorityHigh   = "high"
	PriorityMedium = "medium"
	PriorityLow    = "low"
)

// Match is one advisory that affects a component, with its risk signals.
type Match struct {
	Component  Component `json:"component"`
	Advisory   Advisory  `json:"advisory"`
	KEV        *KEVEntry `json:"kev,omitempty"`
	EPSS       *float64  `json:"epss,omitempty"`
	Percentile *float64  `json:"epss_percentile,omitempty"`
	Priority   string    `json:"priority"`
	Score      float64   `json:"score"`    // sortable 0..100
	FixedIn    string    `json:"fixed_in"` // lowest fixed version above the component's, if known
	Reasons    []string  `json:"reasons"`  // why it ranks where it does
}

// Prioritize fills Priority, Score and Reasons from the risk signals.
func Prioritize(m *Match) {
	var reasons []string
	score := m.Advisory.CVSS * 5 // 0..50 from CVSS
	if m.Advisory.CVSS == 0 {
		score = severityScore(m.Advisory.Severity)
	}
	if m.EPSS != nil {
		score += *m.EPSS * 40 // 0..40 from EPSS
		if *m.EPSS >= 0.1 {
			reasons = append(reasons, "EPSS "+pct(*m.EPSS)+" chance of exploitation in 30 days")
		}
	}
	switch {
	case m.KEV != nil:
		score = 90 + score/10
		m.Priority = PriorityActNow
		r := "listed in CISA KEV (exploited in the wild)"
		if m.KEV.Ransomware {
			r += ", used in ransomware campaigns"
		}
		reasons = append([]string{r}, reasons...)
	case (m.EPSS != nil && *m.EPSS >= 0.1) || m.Advisory.CVSS >= 9 || strings.EqualFold(m.Advisory.Severity, "critical"):
		m.Priority = PriorityHigh
	case m.Advisory.CVSS >= 7 || strings.EqualFold(m.Advisory.Severity, "high"):
		m.Priority = PriorityMedium
	default:
		m.Priority = PriorityLow
	}
	if m.Advisory.CVSS > 0 {
		reasons = append(reasons, "CVSS "+trimFloat(m.Advisory.CVSS))
	} else if m.Advisory.Severity != "" {
		reasons = append(reasons, "severity "+m.Advisory.Severity)
	}
	if m.FixedIn != "" {
		reasons = append(reasons, "fixed in "+m.FixedIn)
	} else {
		reasons = append(reasons, "no fixed version published")
	}
	if score > 100 {
		score = 100
	}
	m.Score = score
	m.Reasons = reasons
}

func severityScore(s string) float64 {
	switch strings.ToLower(s) {
	case "critical":
		return 47
	case "high":
		return 37
	case "medium":
		return 25
	case "low":
		return 10
	}
	return 15
}

// SortMatches orders matches by score, highest first, then by advisory id.
func SortMatches(ms []Match) {
	sort.SliceStable(ms, func(i, j int) bool {
		if ms[i].Score != ms[j].Score {
			return ms[i].Score > ms[j].Score
		}
		return ms[i].Advisory.ID < ms[j].Advisory.ID
	})
}

// Affects reports whether version v is affected by the advisory and returns
// the lowest fixed version greater than v when one is known.
func (a Advisory) Affects(v string) (bool, string) {
	v = strings.TrimSpace(v)
	if v == "" {
		return false, ""
	}
	for _, ev := range a.Versions {
		if CompareVersions(ev, v) == 0 {
			return true, a.lowestFixAbove(v)
		}
	}
	for _, r := range a.Ranges {
		if r.Introduced != "" && r.Introduced != "0" && CompareVersions(v, r.Introduced) < 0 {
			continue
		}
		if r.Fixed != "" && CompareVersions(v, r.Fixed) >= 0 {
			continue
		}
		if r.LastAffected != "" && CompareVersions(v, r.LastAffected) > 0 {
			continue
		}
		if r.Introduced == "" && r.Fixed == "" && r.LastAffected == "" {
			continue // an empty range says nothing
		}
		return true, a.lowestFixAbove(v)
	}
	return false, ""
}

func (a Advisory) lowestFixAbove(v string) string {
	best := ""
	for _, r := range a.Ranges {
		if r.Fixed == "" || CompareVersions(r.Fixed, v) <= 0 {
			continue
		}
		if best == "" || CompareVersions(r.Fixed, best) < 0 {
			best = r.Fixed
		}
	}
	return best
}

// NormalizePackage lowercases and trims a package name for lookup.
func NormalizePackage(name string) string {
	return strings.ToLower(strings.TrimSpace(name))
}
