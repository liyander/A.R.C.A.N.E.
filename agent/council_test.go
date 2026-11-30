package agent

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
)

func TestMatchCouncilMember(t *testing.T) {
	ts := &ToolSet{councilMembers: []string{"Claude (claude-opus-5-5)", "Nvidia (moonshotai/kimi-k3.1-pro)"}}
	cases := map[string]string{
		"Claude (claude-opus-5-5)": "Claude (claude-opus-5-5)",
		"claude (CLAUDE-OPUS-5-5)": "Claude (claude-opus-5-5)",
		"nvidia":                   "Nvidia (moonshotai/kimi-k3.1-pro)",
		"":                         "",
		"gemini":                   "",
	}
	for in, want := range cases {
		if got := ts.matchCouncilMember(in); got != want {
			t.Errorf("matchCouncilMember(%q) = %q, want %q", in, got, want)
		}
	}
	if (&ToolSet{}).matchCouncilMember("anything") != "" {
		t.Error("no council: assignee must be dropped")
	}
}

func TestWithAssigneeOnlyInCouncil(t *testing.T) {
	plain := (&ToolSet{}).withAssignee(map[string]any{"summary": str("s")})
	if _, ok := plain["properties"].(map[string]any)["assignee"]; ok {
		t.Fatal("assignee must not appear without a council")
	}
	council := (&ToolSet{councilMembers: []string{"A", "B"}}).withAssignee(map[string]any{"summary": str("s")})
	if _, ok := council["properties"].(map[string]any)["assignee"]; !ok {
		t.Fatal("assignee missing in council mode")
	}
}

func TestCouncilPlannerBlock(t *testing.T) {
	b := councilPlannerBlock([]string{"A", "B"}, "1. [A] recon")
	for _, want := range []string{" - A", " - B", "assignee", "Plan agreed by the council", "1. [A] recon"} {
		if !strings.Contains(b, want) {
			t.Errorf("planner block missing %q", want)
		}
	}
	if strings.Contains(councilPlannerBlock([]string{"A"}, "  "), "Plan agreed") {
		t.Error("empty plan must not add a plan section")
	}
}

type fakePeers struct{ q PeerQuestion }

func (f *fakePeers) Self() string    { return "A" }
func (f *fakePeers) Peers() []string { return []string{"B"} }
func (f *fakePeers) Ask(_ context.Context, q PeerQuestion) (string, string, error) {
	f.q = q
	return "B", "try a time-based payload", nil
}

func TestAskPeerTool(t *testing.T) {
	fp := &fakePeers{}
	tool := askPeerTool(fp, 42, `{"summary":"test login"}`)
	if tool.Name() != "ask_peer" {
		t.Fatalf("name = %q", tool.Name())
	}
	res, err := tool.Call(context.Background(), json.RawMessage(`{"question":"is this SQLi?","context":"500 on quote","to":"B"}`), nil)
	if err != nil {
		t.Fatal(err)
	}
	if fp.q.IntentID != 42 || fp.q.Question != "is this SQLi?" || fp.q.Context != "500 on quote" || fp.q.To != "B" {
		t.Fatalf("question not forwarded: %+v", fp.q)
	}
	if !strings.Contains(res.Flatten(), "time-based payload") || res.IsError {
		t.Fatalf("unexpected result: %q", res.Flatten())
	}
	bad, _ := tool.Call(context.Background(), json.RawMessage(`{"question":"  "}`), nil)
	if !bad.IsError {
		t.Fatal("an empty question must be rejected")
	}
}
