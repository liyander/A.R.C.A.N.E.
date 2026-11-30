package server

import (
	"context"
	"fmt"
	"strings"
	"sync"

	"github.com/Autumn-27/artex/agent"
	"github.com/Autumn-27/artex/db"
)

// Planning debate: before the first planning round of a council task, every
// member proposes how to split the work and who should take what; members then
// critique each other's proposals; the moderator merges the result into one plan
// with assignments. The plan is injected into every later planner round, and the
// planner assigns intents to members (add_intent.assignee) accordingly.
//
// Rounds: round 1 = proposals, then (Rounds()-1, at least 1) critique rounds,
// then the moderator's decision. Calls within a round run in parallel.

const councilPlanThread = "plan"

// councilPlanning implements agent.CouncilPlanning for one task.
type councilPlanning struct {
	s *Server
	t *Task

	mu   sync.Mutex // serialises the debate so it runs once
	plan string
	done bool
}

func (s *Server) councilPlanningFor(t *Task) agent.CouncilPlanning {
	return &councilPlanning{s: s, t: t}
}

func (cp *councilPlanning) Members() []string {
	b := cp.s.councilBundle(cp.t)
	if b == nil {
		return nil
	}
	out := make([]string, 0, len(b.members))
	for _, m := range b.members {
		out = append(out, m.label())
	}
	return out
}

func (cp *councilPlanning) AgreedPlan(ctx context.Context) string {
	cp.mu.Lock()
	defer cp.mu.Unlock()
	if cp.done {
		return cp.plan
	}
	// A decision from an earlier run (e.g. before a restart) is reused.
	if n, err := parseTaskID(cp.t.ID); err == nil {
		if msgs, err := cp.s.m.pg.CouncilMessages(n, councilPlanThread, 0, 0); err == nil {
			for i := len(msgs) - 1; i >= 0; i-- {
				if msgs[i].Kind == "decision" {
					cp.plan, cp.done = msgs[i].Content, true
					return cp.plan
				}
			}
			if len(msgs) > 0 {
				// A debate started but never finished (failed or interrupted):
				// don't spend tokens re-running it on every planner round.
				cp.done = true
				return ""
			}
		}
	}
	b := cp.s.councilBundle(cp.t)
	if b == nil || b.council == nil || !b.council.PlanDebate {
		return ""
	}
	cp.plan = cp.s.runPlanDebate(ctx, cp.t, b)
	cp.done = true
	return cp.plan
}

func memberRoster(members []*councilMember) string {
	var b strings.Builder
	for _, m := range members {
		fmt.Fprintf(&b, " - %s\n", m.label())
	}
	return b.String()
}

// runPlanDebate runs the debate and returns the moderator's merged plan ("" on failure).
func (s *Server) runPlanDebate(ctx context.Context, t *Task, b *taskAgentBundle) string {
	members := b.members
	roster := memberRoster(members)
	brief := councilTaskBrief(t) + "\n\nCouncil members (each runs its own worker):\n" + roster
	s.recordCouncil(t, db.CouncilMessage{Thread: councilPlanThread, Kind: "proposal", Author: "Council",
		Content: fmt.Sprintf("Planning debate started with %d members; up to %d round(s), then the moderator decides.", len(members), b.council.Rounds())})

	proposeSys := councilEthos + "\n\nThe council is planning this task before any work starts. Propose how to split it into 3-8 concrete work streams " +
		"(reconnaissance, specific attack surfaces, vulnerability classes, verification…), the order to run them in, and which member should take each " +
		"(play to each model's strengths; you may volunteer yourself). Note the main risks and what would change the plan. Keep it under ~500 words."
	type reply struct {
		m    *councilMember
		text string
		err  error
	}
	ask := func(system string, user func(m *councilMember) string) []reply {
		out := make([]reply, len(members))
		var wg sync.WaitGroup
		for i, m := range members {
			wg.Add(1)
			go func(i int, m *councilMember) {
				defer wg.Done()
				text, err := s.councilAsk(ctx, t, m, system, user(m))
				out[i] = reply{m: m, text: text, err: err}
			}(i, m)
		}
		wg.Wait()
		return out
	}

	// Round 1: proposals.
	var positions []string
	for _, r := range ask(proposeSys, func(m *councilMember) string { return brief + "\nYou are " + m.label() + "." }) {
		if r.err != nil {
			s.recordCouncil(t, memberMessage(r.m, councilPlanThread, "error", 1, "Could not propose: "+r.err.Error()))
			continue
		}
		s.recordCouncil(t, memberMessage(r.m, councilPlanThread, "proposal", 1, r.text))
		positions = append(positions, fmt.Sprintf("[%s — proposal]\n%s", r.m.label(), r.text))
	}
	if len(positions) == 0 {
		return ""
	}

	// Critique rounds.
	critiqueRounds := b.council.Rounds() - 1
	if critiqueRounds < 1 {
		critiqueRounds = 1
	}
	critiqueSys := councilEthos + "\n\nThe council members have proposed plans. Critique them: what is missing, mis-ordered, wasteful or risky, " +
		"and where you disagree with the assignments. Then give your revised view of the best combined plan and who should do what. Under ~400 words."
	for round := 2; round <= critiqueRounds+1; round++ {
		discussion := strings.Join(positions, "\n\n")
		var next []string
		for _, r := range ask(critiqueSys, func(m *councilMember) string {
			return brief + "\nYou are " + m.label() + ".\n\nDiscussion so far:\n\n" + discussion
		}) {
			if r.err != nil {
				s.recordCouncil(t, memberMessage(r.m, councilPlanThread, "error", round, "Could not critique: "+r.err.Error()))
				continue
			}
			s.recordCouncil(t, memberMessage(r.m, councilPlanThread, "critique", round, r.text))
			next = append(next, fmt.Sprintf("[%s — round %d]\n%s", r.m.label(), round, r.text))
		}
		positions = append(positions, next...)
	}

	// Moderator decision.
	mod := s.councilModerator(t, b)
	modSys := councilEthos + "\n\nYou are the council's moderator. Merge the debate into ONE final plan the team will follow. Resolve disagreements " +
		"(say briefly how). Output a numbered list of work streams; each line starts with the assigned member's label in square brackets, e.g.\n" +
		"1. [" + members[0].label() + "] Enumerate subdomains and live hosts …\n" +
		"Use only these labels:\n" + roster + "Then a short 'Order & dependencies' paragraph and a 'Watch out for' list. Under ~500 words."
	decision, err := s.councilAsk(ctx, t, mod, modSys, brief+"\n\nThe debate:\n\n"+strings.Join(positions, "\n\n"))
	if err != nil {
		s.recordCouncil(t, memberMessage(mod, councilPlanThread, "error", critiqueRounds+2, "Moderator could not merge the plan: "+err.Error()))
		return ""
	}
	m := memberMessage(mod, councilPlanThread, "decision", critiqueRounds+2, decision)
	m.Author = "Moderator · " + mod.label()
	s.recordCouncil(t, m)
	return decision
}
