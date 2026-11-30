package agent

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	actool "github.com/Autumn-27/norma/tool"
)

// PeerHelper lets a worker in council mode ask another council member — a
// different model, possibly from a different provider — for help. The host
// (server) implements it; nil means the task has no council and the worker gets
// no ask_peer tool.
type PeerHelper interface {
	// Self is this worker's own member label.
	Self() string
	// Peers lists the other members' labels (for the tool description).
	Peers() []string
	// Ask routes the question to a peer ("" = the host picks one) and returns
	// who answered and the answer.
	Ask(ctx context.Context, q PeerQuestion) (from, answer string, err error)
}

// PeerQuestion is one ask_peer call.
type PeerQuestion struct {
	IntentID int64
	Intent   string // the asking worker's intent, so the peer knows the mission
	To       string
	Question string
	Context  string
}

// SetPeerHelp enables the ask_peer tool for this worker (council mode).
func (w *Worker) SetPeerHelp(h PeerHelper) { w.peerHelp = h }

// askPeerTool builds the ask_peer tool for one worker run.
func askPeerTool(h PeerHelper, intentID int64, intent string) actool.CoreTool {
	peers := h.Peers()
	desc := "Ask another member of this task's AI council for help. The council is a team of different AI models working this task together; " +
		"you are " + h.Self() + ". Use it when you are stuck, need a second opinion on a response or payload, are unsure whether something is really a vulnerability, " +
		"or want another model to suggest techniques you have not tried. The peer cannot run tools for you — include the evidence it needs (requests, responses, errors, what you tried) in context. " +
		"Do not use it for routine steps you can do yourself."
	if len(peers) > 0 {
		desc += " Available peers: " + strings.Join(peers, "; ") + "."
	}
	return readTool("ask_peer", desc, obj(map[string]any{
		"question": str("The specific question for the peer"),
		"context":  str("Evidence and background the peer needs: relevant requests/responses, errors, what you already tried. The peer sees nothing else."),
		"to":       str("Optional: which peer to ask (one of the labels above). Omit to let the council pick."),
	}, "question"), func(ctx context.Context, in json.RawMessage) (actool.Result, error) {
		var a struct {
			Question string `json:"question"`
			Context  string `json:"context"`
			To       string `json:"to"`
		}
		if err := json.Unmarshal(in, &a); err != nil || strings.TrimSpace(a.Question) == "" {
			return actool.Errorf("ask_peer needs a non-empty question"), nil
		}
		from, answer, err := h.Ask(ctx, PeerQuestion{
			IntentID: intentID, Intent: intent, To: strings.TrimSpace(a.To),
			Question: strings.TrimSpace(a.Question), Context: strings.TrimSpace(a.Context),
		})
		if err != nil {
			return actool.Errorf(fmt.Sprintf("ask_peer failed: %v", err)), nil
		}
		return jsonResult(map[string]any{"from": from, "answer": answer})
	})
}

// CouncilPlanning connects the planner to the task's council (council mode).
// The host implements it; nil = no council.
type CouncilPlanning interface {
	// Members lists the council members' labels; intents can be assigned to them.
	Members() []string
	// AgreedPlan returns the plan the council agreed on, running the debate the
	// first time it is needed. "" = no debated plan (debate off or failed).
	AgreedPlan(ctx context.Context) string
}

// SetCouncil enables council mode for this planner.
func (p *Planner) SetCouncil(c CouncilPlanning) { p.council = c }

// councilPlannerBlock is appended to the planner system prompt in council mode.
func councilPlannerBlock(members []string, plan string) string {
	var b strings.Builder
	b.WriteString("\n\n[AI council]\nThis task is worked by a council of different AI models. Each worker runs on one member:\n")
	for _, m := range members {
		b.WriteString(" - ")
		b.WriteString(m)
		b.WriteString("\n")
	}
	b.WriteString("When you add intents, set `assignee` to the member best suited to it (copy the label exactly) to divide the work; " +
		"spread work across members, and leave it empty only when anyone can do it. Members can consult each other with ask_peer, and every finding " +
		"is cross-checked by a different member before it counts as confirmed — a finding marked rejected by the council is a false positive; " +
		"one marked needs_retest deserves a verification intent.")
	if plan = strings.TrimSpace(plan); plan != "" {
		b.WriteString("\n\n[Plan agreed by the council — follow it unless the evidence says otherwise]\n")
		b.WriteString(plan)
	}
	return b.String()
}

// withAssignee builds the add_intent schema, adding the council `assignee`
// field only when the task has a council.
func (t *ToolSet) withAssignee(props map[string]any) map[string]any {
	if len(t.councilMembers) > 0 {
		props["assignee"] = map[string]any{
			"type": "string", "enum": append([]string{""}, t.councilMembers...),
			"description": "[Council] Which council member should do this intent (copy one label exactly). Empty = any member.",
		}
	}
	return obj(props)
}

// matchCouncilMember resolves an assignee to an exact member label ("" when
// there is no council or no member matches).
func (t *ToolSet) matchCouncilMember(s string) string {
	s = strings.TrimSpace(s)
	if s == "" || len(t.councilMembers) == 0 {
		return ""
	}
	for _, m := range t.councilMembers {
		if strings.EqualFold(m, s) {
			return m
		}
	}
	ls := strings.ToLower(s)
	for _, m := range t.councilMembers {
		if lm := strings.ToLower(m); strings.Contains(lm, ls) || strings.Contains(ls, lm) {
			return m
		}
	}
	return ""
}
