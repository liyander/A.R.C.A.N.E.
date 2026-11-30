package server

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync/atomic"
	"time"

	"github.com/Autumn-27/artex/agent"
	"github.com/Autumn-27/artex/llmrec"
	"github.com/Autumn-27/norma/llm"
	"github.com/google/uuid"
)

// councilCallTimeout bounds one council LLM call (a peer answer, a review, a
// proposal). Slow hosted reasoning models can take a while; a hung call must not
// block the worker that asked.
const councilCallTimeout = 4 * time.Minute

// councilAsk makes one non-streaming call on a member's model and returns the
// reply text. Thinking is left to the profile's own setting.
func (s *Server) councilAsk(ctx context.Context, t *Task, m *councilMember, system, user string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, councilCallTimeout)
	defer cancel()
	ctx = llmrec.WithTaskID(ctx, t.ID)
	msg, _, _, err := m.runtime.Complete(ctx, llm.CompletionRequest{
		System:    []string{system},
		Messages:  []llm.Message{llm.UserText(user)},
		MaxTokens: 8000,
	})
	if err != nil {
		return "", err
	}
	text := strings.TrimSpace(msg.Text())
	if text == "" {
		return "", errors.New("the model returned an empty reply")
	}
	return text, nil
}

// councilTaskBrief is the shared task context every council prompt starts with.
func councilTaskBrief(t *Task) string {
	var b strings.Builder
	b.WriteString("Task goal:\n")
	b.WriteString(strings.TrimSpace(t.Goal))
	if d := strings.TrimSpace(t.Description); d != "" && d != strings.TrimSpace(t.Goal) {
		b.WriteString("\n\nTask description:\n")
		b.WriteString(d)
	}
	return b.String()
}

const councilEthos = "You are a member of an AI council: several different AI models from different providers working one authorized penetration-testing task together. " +
	"Be concrete and technical. Say plainly when you are unsure or when evidence is insufficient; never invent results you did not see. " +
	"Disagree openly when you think a colleague is wrong, and explain why."

// peerHelper implements agent.PeerHelper for one council member.
type peerHelper struct {
	s    *Server
	t    *Task
	self *councilMember
	rr   atomic.Uint64 // round-robin cursor when the asker names no peer
}

func (s *Server) peerHelperFor(t *Task, self *councilMember) agent.PeerHelper {
	c := s.taskCouncil(t.ID)
	if c != nil && !c.PeerHelp {
		return nil
	}
	return &peerHelper{s: s, t: t, self: self}
}

func (h *peerHelper) Self() string { return h.self.label() }

func (h *peerHelper) others() []*councilMember {
	b := h.s.councilBundle(h.t)
	if b == nil {
		return nil
	}
	var out []*councilMember
	for _, m := range b.members {
		if m.profileID != h.self.profileID {
			out = append(out, m)
		}
	}
	return out
}

func (h *peerHelper) Peers() []string {
	var out []string
	for _, m := range h.others() {
		out = append(out, m.label())
	}
	return out
}

// pick chooses the peer: an exact or partial label/name match on `to`, else the
// next member in round-robin order so help requests are spread across models.
func (h *peerHelper) pick(to string) *councilMember {
	others := h.others()
	if len(others) == 0 {
		return nil
	}
	if to = strings.ToLower(strings.TrimSpace(to)); to != "" {
		for _, m := range others {
			if strings.ToLower(m.label()) == to {
				return m
			}
		}
		for _, m := range others {
			if strings.Contains(strings.ToLower(m.label()), to) || strings.Contains(to, strings.ToLower(m.name)) {
				return m
			}
		}
	}
	return others[int(h.rr.Add(1)-1)%len(others)]
}

func (h *peerHelper) Ask(ctx context.Context, q agent.PeerQuestion) (string, string, error) {
	peer := h.pick(q.To)
	if peer == nil {
		return "", "", errors.New("no other council member is available")
	}
	thread := "peer:" + uuid.NewString()[:8]
	question := q.Question
	if q.Context != "" {
		question += "\n\nContext provided:\n" + q.Context
	}
	h.s.recordCouncil(h.t, memberMessage(h.self, thread, "question", 0,
		fmt.Sprintf("To %s (while working intent #%d):\n%s", peer.label(), q.IntentID, question)))

	system := councilEthos + "\n\nA colleague on the council (" + h.self.label() + ") is asking you for help while executing one step of the task. " +
		"You cannot run tools; answer from the evidence they give and your expertise. Give actionable next steps (exact payloads, requests, checks) " +
		"and say what result would confirm or rule out each idea. Keep it focused: at most ~400 words."
	user := councilTaskBrief(h.t) + "\n\nYour colleague's current step (intent #" + fmt.Sprint(q.IntentID) + "):\n" + q.Intent +
		"\n\nTheir question:\n" + question
	answer, err := h.s.councilAsk(ctx, h.t, peer, system, user)
	if err != nil {
		h.s.recordCouncil(h.t, memberMessage(peer, thread, "error", 0, "Could not answer: "+err.Error()))
		return peer.label(), "", err
	}
	h.s.recordCouncil(h.t, memberMessage(peer, thread, "answer", 0, answer))
	return peer.label(), answer, nil
}
