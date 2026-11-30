package server

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/Autumn-27/artex/db"
)

func TestParseVerdict(t *testing.T) {
	cases := map[string]string{
		"Looks solid.\nVERDICT: confirmed":                         db.CouncilVerdictConfirmed,
		"verdict: REJECTED":                                        db.CouncilVerdictRejected,
		"**VERDICT:** needs_retest":                                db.CouncilVerdictRetest,
		"VERDICT: needs retest":                                    db.CouncilVerdictRetest,
		"First VERDICT: confirmed\nbut on reflection VERDICT: rejected": db.CouncilVerdictRejected, // last one wins
		"no verdict line at all":                                   db.CouncilVerdictRetest,     // safe default
	}
	for in, want := range cases {
		if got := parseVerdict(in); got != want {
			t.Errorf("parseVerdict(%q) = %q, want %q", in, got, want)
		}
	}
}

func intentNode(id int64, assignee string, age time.Duration, now time.Time) *db.Node {
	p, _ := json.Marshal(map[string]any{"summary": "x", "assignee": assignee})
	return &db.Node{ID: id, Kind: db.KindIntent, Payload: p, CreatedAt: now.Add(-age)}
}

func TestCouncilClaimOrder(t *testing.T) {
	now := time.Now()
	fr := []*db.Node{
		intentNode(1, "Bob", time.Minute, now),     // fresh, someone else's → skipped
		intentNode(2, "", time.Minute, now),        // unassigned
		intentNode(3, "alice", time.Minute, now),   // mine (case-insensitive)
		intentNode(4, "Bob", 10*time.Minute, now),  // someone else's but stale → stealable, last
		intentNode(5, "Alice", time.Second, now),   // mine
	}
	got := councilClaimOrder(fr, "Alice", now)
	want := []int64{3, 5, 2, 4}
	if len(got) != len(want) {
		t.Fatalf("got %d intents, want %d", len(got), len(want))
	}
	for i := range want {
		if got[i].ID != want[i] {
			t.Fatalf("order[%d] = #%d, want #%d (full: %v)", i, got[i].ID, want[i], ids(got))
		}
	}
}

func ids(ns []*db.Node) []int64 {
	out := make([]int64, len(ns))
	for i, n := range ns {
		out[i] = n.ID
	}
	return out
}

func TestMemberForSlotAndReviewer(t *testing.T) {
	a := &councilMember{profileID: 1, name: "A", model: "ma"}
	b := &councilMember{profileID: 2, name: "B", model: "mb"}
	c := &councilMember{profileID: 3, name: "C", model: "C"}
	bundle := &taskAgentBundle{members: []*councilMember{a, b, c}}
	for slot, want := range map[string]*councilMember{"work#1": a, "work#2": b, "work#3": c, "work#4": a, "work#5": b} {
		if got := bundle.memberForSlot(slot); got != want {
			t.Errorf("memberForSlot(%s) = %v, want %v", slot, got.label(), want.label())
		}
	}
	for _, bad := range []string{"planner", "work#0", "work#x", ""} {
		if bundle.memberForSlot(bad) != nil {
			t.Errorf("memberForSlot(%q) should be nil", bad)
		}
	}
	if (*taskAgentBundle)(nil).memberForSlot("work#1") != nil {
		t.Error("nil bundle must map to no member")
	}
	if a.label() != "A (ma)" || c.label() != "C" {
		t.Errorf("labels: %q %q", a.label(), c.label())
	}
	// The reviewer is never the author, and reviews rotate across the others.
	seen := map[int64]bool{}
	for seed := int64(0); seed < 6; seed++ {
		r := pickReviewer(bundle.members, a, seed)
		if r == a {
			t.Fatalf("seed %d: author picked as its own reviewer", seed)
		}
		seen[r.profileID] = true
	}
	if !seen[2] || !seen[3] {
		t.Errorf("reviews did not rotate across members: %v", seen)
	}
	if pickReviewer(bundle.members, nil, 7) == nil {
		t.Error("no-author pick must still return a member")
	}
}
