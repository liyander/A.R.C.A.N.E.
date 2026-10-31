package assessdiff

import (
	"strings"
	"testing"
)

func TestFindingKeyStableAcrossRuns(t *testing.T) {
	a := FindingKey("SQL Injection", "Error-based  SQLi in search", []int64{9, 3})
	b := FindingKey("sql injection", "error-based sqli in search", []int64{3, 9})
	if a != b {
		t.Fatalf("keys differ: %q vs %q", a, b)
	}
	if a == FindingKey("sql injection", "error-based sqli in search", []int64{3}) {
		t.Fatal("different asset set must give a different key")
	}
}

func TestDiff(t *testing.T) {
	from := []Item{{Key: "a", Title: "A", Severity: "high"}, {Key: "b", Title: "B", Severity: "low"}}
	to := []Item{{Key: "b", Title: "B", Severity: "low"}, {Key: "c", Title: "C", Severity: "critical"}, {Key: "d", Title: "D", Severity: "medium"}}
	r := Diff(from, to)
	if r.Counts["new"] != 2 || r.Counts["fixed"] != 1 || r.Counts["unchanged"] != 1 {
		t.Fatalf("counts: %v", r.Counts)
	}
	if r.New[0].Key != "c" || r.Fixed[0].Key != "a" {
		t.Fatalf("new should be severity-sorted and fixed should be a: %+v %+v", r.New, r.Fixed)
	}
}

func TestEvaluatePolicies(t *testing.T) {
	items := []GateItem{
		{Item: Item{Key: "1", Severity: "critical"}, Confirmed: true, InBaseline: true},
		{Item: Item{Key: "2", Severity: "high"}, Confirmed: false},
		{Item: Item{Key: "3", Severity: "medium"}, Confirmed: true},
	}
	if v := Evaluate(items, Policy{FailOn: "high"}); v.Pass || len(v.Blocking) != 2 || v.Blocking[0].Key != "1" {
		t.Fatalf("any-high: %+v", v)
	}
	if v := Evaluate(items, Policy{FailOn: "high", OnlyConfirmed: true}); v.Pass || len(v.Blocking) != 1 {
		t.Fatalf("confirmed-high: %+v", v)
	}
	if v := Evaluate(items, Policy{FailOn: "high", OnlyConfirmed: true, OnlyNew: true}); !v.Pass || !strings.HasPrefix(v.Summary, "PASS") {
		t.Fatalf("baseline should excuse the known critical: %+v", v)
	}
	if v := Evaluate(items, Policy{FailOn: "bogus"}); v.Policy.FailOn != "high" {
		t.Fatalf("unknown fail_on should default to high, got %q", v.Policy.FailOn)
	}
	if v := Evaluate(nil, Policy{FailOn: "low"}); !v.Pass {
		t.Fatal("empty input must pass")
	}
}
