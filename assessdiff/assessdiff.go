// Package assessdiff supports continuous assessment: it gives findings a key
// that is stable across runs, diffs two assessment states into new / fixed /
// unchanged, and evaluates a CI gate policy over static-analysis results.
package assessdiff

import (
	"sort"
	"strconv"
	"strings"
)

// Item kinds.
const (
	KindFinding = "finding" // runtime (DAST) finding
	KindStatic  = "static"  // static (SAST) finding
)

// Item is one finding in an assessment state.
type Item struct {
	Key      string `json:"key"`
	Kind     string `json:"kind"`
	Ref      int64  `json:"ref"` // finding / sast id at capture time
	Title    string `json:"title"`
	Severity string `json:"severity"`
	Status   string `json:"status"`
}

// FindingKey identifies a runtime finding independent of its database id: the
// same class and name on the same assets is the same issue in a later run.
func FindingKey(vulnClass, name string, assetIDs []int64) string {
	ids := append([]int64(nil), assetIDs...)
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	parts := make([]string, len(ids))
	for i, id := range ids {
		parts[i] = strconv.FormatInt(id, 10)
	}
	return "f:" + norm(vulnClass) + "|" + norm(name) + "|" + strings.Join(parts, ",")
}

// StaticKey identifies a static finding by its SARIF fingerprint.
func StaticKey(fingerprint string) string { return "s:" + fingerprint }

func norm(s string) string { return strings.Join(strings.Fields(strings.ToLower(s)), " ") }

// Result is the difference between two states.
type Result struct {
	New       []Item         `json:"new"`
	Fixed     []Item         `json:"fixed"`
	Unchanged []Item         `json:"unchanged"`
	Counts    map[string]int `json:"counts"`
}

// Diff compares a baseline state (from) with a later one (to).
func Diff(from, to []Item) Result {
	before := index(from)
	after := index(to)
	r := Result{New: []Item{}, Fixed: []Item{}, Unchanged: []Item{}}
	for _, it := range to {
		if _, ok := before[it.Key]; ok {
			r.Unchanged = append(r.Unchanged, it)
		} else {
			r.New = append(r.New, it)
		}
	}
	for _, it := range from {
		if _, ok := after[it.Key]; !ok {
			r.Fixed = append(r.Fixed, it)
		}
	}
	for _, list := range [][]Item{r.New, r.Fixed, r.Unchanged} {
		SortItems(list)
	}
	r.Counts = map[string]int{"new": len(r.New), "fixed": len(r.Fixed), "unchanged": len(r.Unchanged)}
	return r
}

func index(items []Item) map[string]Item {
	m := make(map[string]Item, len(items))
	for _, it := range items {
		if _, dup := m[it.Key]; !dup {
			m[it.Key] = it
		}
	}
	return m
}

var sevRank = map[string]int{"critical": 4, "high": 3, "medium": 2, "low": 1}

// SevRank returns a sortable severity rank (unknown = 0).
func SevRank(s string) int { return sevRank[strings.ToLower(strings.TrimSpace(s))] }

// SortItems orders by severity (worst first), then title.
func SortItems(items []Item) {
	sort.SliceStable(items, func(i, j int) bool {
		if a, b := SevRank(items[i].Severity), SevRank(items[j].Severity); a != b {
			return a > b
		}
		return items[i].Title < items[j].Title
	})
}

// Policy is a CI gate rule.
type Policy struct {
	FailOn        string `json:"fail_on"`        // minimum severity that fails the gate
	OnlyConfirmed bool   `json:"only_confirmed"` // count only exploit-confirmed static findings
	OnlyNew       bool   `json:"only_new"`       // ignore findings already in the baseline
}

// GateItem is one static finding under evaluation.
type GateItem struct {
	Item
	Confirmed  bool `json:"confirmed"`   // linked to a confirmed runtime finding
	InBaseline bool `json:"in_baseline"` // present in the baseline snapshot
}

// Verdict is the gate outcome.
type Verdict struct {
	Pass      bool       `json:"pass"`
	Policy    Policy     `json:"policy"`
	Evaluated int        `json:"evaluated"`
	Blocking  []GateItem `json:"blocking"`
	Summary   string     `json:"summary"`
}

// Evaluate applies the policy. An unknown fail_on defaults to "high".
func Evaluate(items []GateItem, p Policy) Verdict {
	if SevRank(p.FailOn) == 0 {
		p.FailOn = "high"
	}
	p.FailOn = strings.ToLower(p.FailOn)
	threshold := SevRank(p.FailOn)
	v := Verdict{Policy: p, Evaluated: len(items), Blocking: []GateItem{}}
	for _, it := range items {
		if SevRank(it.Severity) < threshold {
			continue
		}
		if p.OnlyConfirmed && !it.Confirmed {
			continue
		}
		if p.OnlyNew && it.InBaseline {
			continue
		}
		v.Blocking = append(v.Blocking, it)
	}
	sort.SliceStable(v.Blocking, func(i, j int) bool {
		return SevRank(v.Blocking[i].Severity) > SevRank(v.Blocking[j].Severity)
	})
	v.Pass = len(v.Blocking) == 0
	scope := "findings"
	if p.OnlyConfirmed {
		scope = "exploit-confirmed findings"
	}
	if p.OnlyNew {
		scope = "new " + scope
	}
	if v.Pass {
		v.Summary = "PASS: no " + scope + " at " + p.FailOn + " severity or above (" + strconv.Itoa(len(items)) + " evaluated)"
	} else {
		v.Summary = "FAIL: " + strconv.Itoa(len(v.Blocking)) + " " + scope + " at " + p.FailOn + " severity or above"
	}
	return v
}
