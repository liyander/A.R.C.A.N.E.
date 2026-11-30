package server

import (
	"context"
	"fmt"
	"log"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/Autumn-27/artex/db"
)

// Cross-checking: every finding of a council task is reviewed by a member other
// than the one whose worker reported it. If the reviewer agrees, the finding is
// confirmed. If not, the author defends it and the reviewer replies, for up to
// TaskCouncil.Rounds() rounds; if they still disagree the moderator rules. The
// outcome is stored in findings.council_verdict (and moves an untriaged
// finding's status to confirmed / false_positive).

const crossCheckInterval = 20 * time.Second

var verdictRe = regexp.MustCompile(`(?i)VERDICT:\s*\**\s*(confirmed|rejected|needs[_ ]retest)`)

// parseVerdict extracts the last "VERDICT: x" line; a reply without one counts
// as needs_retest (the safe "not proven either way" outcome).
func parseVerdict(text string) string {
	m := verdictRe.FindAllStringSubmatch(text, -1)
	if len(m) == 0 {
		return db.CouncilVerdictRetest
	}
	v := strings.ToLower(strings.ReplaceAll(m[len(m)-1][1], " ", "_"))
	switch v {
	case db.CouncilVerdictConfirmed, db.CouncilVerdictRejected:
		return v
	}
	return db.CouncilVerdictRetest
}

const verdictInstruction = "End your reply with exactly one line of the form\n" +
	"VERDICT: confirmed   (the evidence shows the vulnerability is real and exploitable as described)\n" +
	"VERDICT: rejected    (false positive: the evidence does not support it, or it is not a vulnerability)\n" +
	"VERDICT: needs_retest (plausible but not proven; it must be re-tested)"

type crossChecker struct {
	s        *Server
	mu       sync.Mutex
	inflight map[int64]bool // task id → a review pass is running
}

func (s *Server) startCouncilCrossCheck() {
	cc := &crossChecker{s: s, inflight: map[int64]bool{}}
	go cc.run(s.ctx)
}

func (cc *crossChecker) run(ctx context.Context) {
	tick := time.NewTicker(crossCheckInterval)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
		ids, err := cc.s.m.pg.CrossCheckTaskIDs()
		if err != nil {
			log.Printf("[council] cross-check: list tasks: %v", err)
			continue
		}
		for _, id := range ids {
			cc.mu.Lock()
			busy := cc.inflight[id]
			if !busy {
				cc.inflight[id] = true
			}
			cc.mu.Unlock()
			if busy {
				continue
			}
			go func(id int64) {
				defer func() {
					cc.mu.Lock()
					delete(cc.inflight, id)
					cc.mu.Unlock()
				}()
				cc.reviewTask(ctx, id)
			}(id)
		}
	}
}

// reviewTask reviews a batch of the task's unreviewed findings, one at a time.
func (cc *crossChecker) reviewTask(ctx context.Context, taskID int64) {
	s := cc.s
	t, ok := s.m.Task(fmt.Sprint(taskID))
	if !ok || s.engine.IsDeleting(t.ID) || s.engine.IsPaused(t.ID) {
		return
	}
	findings, err := s.m.pg.UnreviewedCouncilFindings(taskID, 5)
	if err != nil || len(findings) == 0 {
		return
	}
	for _, f := range findings {
		if ctx.Err() != nil || s.engine.IsDeleting(t.ID) {
			return
		}
		b := s.councilBundle(t)
		if b == nil || b.council == nil || !b.council.CrossCheck {
			return
		}
		if !s.engine.beginTaskOperation(t.ID) {
			return
		}
		verdict := s.crossCheckFinding(ctx, t, b, f)
		s.engine.decInflight(t.ID)
		if verdict == "" {
			return // a model call failed; retry on the next pass
		}
	}
}

func findingBrief(f db.CouncilFinding) string {
	title := f.Name
	if title == "" {
		title = f.VulnClass
	}
	var b strings.Builder
	fmt.Fprintf(&b, "Finding #%d: %s\nClass: %s · Severity: %s · Reported by: %s\n\nSummary:\n%s",
		f.ID, title, f.VulnClass, f.Severity, f.Worker, strings.TrimSpace(f.Summary))
	if ev := strings.TrimSpace(f.Evidence); ev != "" {
		b.WriteString("\n\nEvidence recorded with the finding:\n")
		b.WriteString(ev)
	} else {
		b.WriteString("\n\n(No evidence was recorded with this finding.)")
	}
	return b.String()
}

// crossCheckFinding runs the review/debate for one finding and settles it.
// Returns the final verdict, or "" when a model call failed (left unreviewed).
func (s *Server) crossCheckFinding(ctx context.Context, t *Task, b *taskAgentBundle, f db.CouncilFinding) string {
	thread := fmt.Sprintf("finding:%d", f.ID)
	author := b.memberForSlot(f.Worker)
	reviewer := pickReviewer(b.members, author, f.ID)
	if author == nil {
		// Reported by the planner/main agent: another member defends it.
		author = pickReviewer(b.members, reviewer, f.ID+1)
	}
	brief := councilTaskBrief(t) + "\n\n" + findingBrief(f)
	transcript := []string{}

	reviewSys := councilEthos + "\n\nYou are cross-checking a finding that a different council member reported. Judge it strictly on the recorded evidence: " +
		"does it actually demonstrate the vulnerability (real response differences, data leaked, code executed), or could it be a false positive " +
		"(error page, WAF block, reflected input without execution, default behaviour)? Point out exactly what is missing or wrong.\n\n" + verdictInstruction
	review, err := s.councilAsk(ctx, t, reviewer, reviewSys, brief)
	if err != nil {
		s.recordCouncil(t, memberMessage(reviewer, thread, "error", 1, "Review failed: "+err.Error()))
		return ""
	}
	rv := parseVerdict(review)
	s.recordCouncil(t, memberMessage(reviewer, thread, "review", 1, review))
	transcript = append(transcript, fmt.Sprintf("[%s — review]\n%s", reviewer.label(), review))
	if rv == db.CouncilVerdictConfirmed {
		return s.settleFinding(t, f, thread, rv, fmt.Sprintf("%s confirmed the finding reported by %s.", reviewer.label(), author.label()))
	}

	rounds := b.council.Rounds()
	av := db.CouncilVerdictConfirmed // the author's stance: it reported the finding
	for round := 1; round <= rounds; round++ {
		defendSys := councilEthos + "\n\nYou (or your team) reported this finding and a council colleague challenged it. Answer their objections with " +
			"specific evidence. If they are right, concede honestly — a false positive costs more than a missed debate.\n\n" + verdictInstruction
		defence, err := s.councilAsk(ctx, t, author, defendSys, brief+"\n\nDiscussion so far:\n\n"+strings.Join(transcript, "\n\n"))
		if err != nil {
			s.recordCouncil(t, memberMessage(author, thread, "error", round, "Rebuttal failed: "+err.Error()))
			return ""
		}
		av = parseVerdict(defence)
		s.recordCouncil(t, memberMessage(author, thread, "rebuttal", round, defence))
		transcript = append(transcript, fmt.Sprintf("[%s — response, round %d]\n%s", author.label(), round, defence))
		if av == rv {
			return s.settleFinding(t, f, thread, av, fmt.Sprintf("%s and %s agreed after %d round(s).", author.label(), reviewer.label(), round))
		}
		replySys := councilEthos + "\n\nYou challenged this finding; the reporting member has responded. Re-assess honestly: change your verdict " +
			"if their argument and evidence convince you, otherwise explain what is still missing.\n\n" + verdictInstruction
		reply, err := s.councilAsk(ctx, t, reviewer, replySys, brief+"\n\nDiscussion so far:\n\n"+strings.Join(transcript, "\n\n"))
		if err != nil {
			s.recordCouncil(t, memberMessage(reviewer, thread, "error", round+1, "Reply failed: "+err.Error()))
			return ""
		}
		rv = parseVerdict(reply)
		s.recordCouncil(t, memberMessage(reviewer, thread, "review", round+1, reply))
		transcript = append(transcript, fmt.Sprintf("[%s — reply, round %d]\n%s", reviewer.label(), round, reply))
		if rv == av {
			return s.settleFinding(t, f, thread, rv, fmt.Sprintf("%s and %s agreed after %d round(s).", author.label(), reviewer.label(), round))
		}
	}

	// Still split after the round cap: the moderator decides.
	mod := s.councilModerator(t, b)
	modSys := councilEthos + "\n\nYou are the council's moderator. Two members could not agree on this finding. Weigh both sides on the evidence " +
		"and make the final call. Summarise the decisive argument in 2-4 sentences and note any dissent.\n\n" + verdictInstruction
	ruling, err := s.councilAsk(ctx, t, mod, modSys, brief+"\n\nThe debate:\n\n"+strings.Join(transcript, "\n\n"))
	if err != nil {
		s.recordCouncil(t, memberMessage(mod, thread, "error", rounds+1, "Moderator ruling failed: "+err.Error()))
		return ""
	}
	final := parseVerdict(ruling)
	m := memberMessage(mod, thread, "decision", rounds+1, ruling)
	m.Author = "Moderator · " + mod.label()
	s.recordCouncil(t, m)
	return s.settleFinding(t, f, thread, final, fmt.Sprintf("No agreement after %d round(s); the moderator ruled.", rounds))
}

// pickReviewer chooses a member other than `not`, rotating by seed so reviews
// spread across models.
func pickReviewer(members []*councilMember, not *councilMember, seed int64) *councilMember {
	var pool []*councilMember
	for _, m := range members {
		if not == nil || m.profileID != not.profileID {
			pool = append(pool, m)
		}
	}
	if len(pool) == 0 {
		pool = members
	}
	if seed < 0 {
		seed = -seed
	}
	return pool[int(seed)%len(pool)]
}

// councilModerator returns the moderator: the member on the moderator profile,
// or an ad-hoc member pinned to it when the moderator is not on the team.
func (s *Server) councilModerator(t *Task, b *taskAgentBundle) *councilMember {
	pid := b.council.Moderator()
	if m := b.memberByProfile(pid); m != nil {
		return m
	}
	if p, err := s.m.pg.ProfileByID(pid); err == nil && p != nil {
		return &councilMember{profileID: pid, name: p.Name, model: p.Model,
			runtime: &taskLLMRuntime{s: s, taskID: t.ID, agentKey: "planner", pinnedProfile: pid}}
	}
	return b.members[0]
}

func (s *Server) settleFinding(t *Task, f db.CouncilFinding, thread, verdict, why string) string {
	if err := s.m.pg.SettleCouncilFinding(f.ID, verdict); err != nil {
		log.Printf("[council] task %s: settle finding #%d: %v", t.ID, f.ID, err)
		return ""
	}
	label := map[string]string{
		db.CouncilVerdictConfirmed: "CONFIRMED",
		db.CouncilVerdictRejected:  "REJECTED (false positive)",
		db.CouncilVerdictRetest:    "NEEDS RETEST",
	}[verdict]
	s.recordCouncil(t, db.CouncilMessage{Thread: thread, Kind: "verdict", Author: "Council",
		Content: fmt.Sprintf("Finding #%d: %s. %s", f.ID, label, why), Metadata: []byte(fmt.Sprintf(`{"finding_id":%d,"verdict":%q}`, f.ID, verdict))})
	return verdict
}
