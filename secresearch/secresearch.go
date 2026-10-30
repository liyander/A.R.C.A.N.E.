// Package secresearch performs security analysis of a target: it scans source
// code for weakness patterns and reverse-engineers compiled binaries to report
// their exploitation surface (which hardening mitigations are present or
// missing). It produces an assessment — observations with a CWE, severity,
// location, an explanation of why the pattern is exploitable and how to
// remediate it. It identifies and explains weaknesses so they can be fixed; it
// does not generate weaponized exploits.
package secresearch

import (
	"sort"
	"strings"
)

// Severity levels, ordered. Mirrors the SAST vocabulary so the two features
// render the same badges.
const (
	SevCritical = "critical"
	SevHigh     = "high"
	SevMedium   = "medium"
	SevLow      = "low"
	SevInfo     = "info"
)

var sevRank = map[string]int{SevCritical: 4, SevHigh: 3, SevMedium: 2, SevLow: 1, SevInfo: 0}

// SevRank returns a sortable rank for a severity (higher is worse).
func SevRank(s string) int { return sevRank[strings.ToLower(strings.TrimSpace(s))] }

// Kind groups observations by what produced them.
const (
	KindSource = "source" // a source-code weakness pattern
	KindBinary = "binary" // a binary-hardening / exploitation-surface finding
)

// Observation is one security-relevant result from analysis.
type Observation struct {
	Kind       string `json:"kind"`     // source | binary
	Category   string `json:"category"` // short class, e.g. "use-after-free"
	CWE        string `json:"cwe"`      // normalized, e.g. CWE-416
	Severity   string `json:"severity"`
	Title      string `json:"title"`
	Detail     string `json:"detail"`     // what was found and why it matters
	File       string `json:"file"`       // relative path (source) or binary name
	Line       int    `json:"line"`       // 1-based, 0 when not line-scoped
	Evidence   string `json:"evidence"`   // the offending snippet / header value
	Exploit    string `json:"exploit"`    // conceptual exploitability note
	Mitigation string `json:"mitigation"` // how to fix / harden
}

// BinaryProfile is the hardening posture of one compiled artifact — the
// classic "checksec" view used to judge exploitation difficulty.
type BinaryProfile struct {
	Name       string `json:"name"`
	Format     string `json:"format"`   // elf | pe | macho | unknown
	Arch       string `json:"arch"`     // amd64, 386, arm64, ...
	Bits       int    `json:"bits"`     // 32 or 64
	NX         bool   `json:"nx"`       // non-executable stack/heap (DEP)
	PIE        bool   `json:"pie"`      // position-independent → full ASLR
	RELRO      string `json:"relro"`    // none | partial | full
	Canary     bool   `json:"canary"`   // stack smashing protector present
	Fortify    bool   `json:"fortify"`  // _FORTIFY_SOURCE wrappers present
	Stripped   bool   `json:"stripped"` // symbol table removed
	StaticLink bool   `json:"static"`   // statically linked
}

// Report is the full result of an analysis run.
type Report struct {
	Target       string          `json:"target"`
	FilesScanned int             `json:"files_scanned"`
	Observations []Observation   `json:"observations"`
	Binaries     []BinaryProfile `json:"binaries"`
	Summary      string          `json:"summary"` // filled by optional LLM enrichment
}

// Counts tallies observations by severity.
func (r *Report) Counts() map[string]int {
	m := map[string]int{}
	for _, o := range r.Observations {
		m[strings.ToLower(o.Severity)]++
	}
	return m
}

// SortObservations orders observations most-severe first, then by file/line.
func SortObservations(obs []Observation) {
	sort.SliceStable(obs, func(i, j int) bool {
		if a, b := SevRank(obs[i].Severity), SevRank(obs[j].Severity); a != b {
			return a > b
		}
		if obs[i].File != obs[j].File {
			return obs[i].File < obs[j].File
		}
		return obs[i].Line < obs[j].Line
	})
}
