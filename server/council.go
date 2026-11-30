package server

import (
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"strconv"
	"strings"

	"github.com/Autumn-27/artex/agent"
	"github.com/Autumn-27/artex/db"
	"github.com/Autumn-27/norma/transcript"
)

// Council mode lets several LLM profiles — possibly from different providers —
// work one task together:
//
//   - Mixed-model team: each worker slot runs on a different member profile.
//   - Ask a peer: a worker can ask another member for help (ask_peer tool).
//   - Cross-check: every finding is reviewed by a member other than its author;
//     disagreements are debated and the moderator rules.
//   - Plan debate: members propose and critique the task split before work
//     starts; the moderator merges it into the plan the planner follows.
//
// Every exchange is recorded in council_messages and shown on the task's
// Discussion tab. Debate is capped at TaskCouncil.Rounds() rounds.

// councilMember is one member profile with its own worker.
type councilMember struct {
	slot      int // 1-based index; worker slot work#N maps to member (N-1)%len
	profileID int64
	name      string
	model     string
	runtime   *taskLLMRuntime
	wk        *agent.Worker
}

// label is how a member is named in the discussion: "Claude (claude-opus-5-5)".
func (m *councilMember) label() string {
	if m == nil {
		return "unknown"
	}
	if m.model != "" && m.model != m.name {
		return fmt.Sprintf("%s (%s)", m.name, m.model)
	}
	return m.name
}

// taskCouncil loads a task's council config; nil when none or on error.
func (s *Server) taskCouncil(taskID string) *db.TaskCouncil {
	if s.m == nil || s.m.pg == nil {
		return nil
	}
	n, err := parseTaskID(taskID)
	if err != nil {
		return nil
	}
	c, err := s.m.pg.TaskCouncil(n)
	if err != nil {
		log.Printf("[council] task %s: load config: %v", taskID, err)
		return nil
	}
	return c
}

// attachCouncil builds one worker per member profile when the task's council is
// active. Members whose profile no longer exists are skipped; if fewer than two
// remain the task runs normally on its shared worker.
func (s *Server) attachCouncil(t *Task, b *taskAgentBundle, tx *transcript.Store) {
	c := s.taskCouncil(t.ID)
	if !c.Active() {
		return
	}
	var members []*councilMember
	for _, pid := range c.MemberProfileIDs {
		p, err := s.m.pg.ProfileByID(pid)
		if err != nil || p == nil {
			log.Printf("[council] task %s: member profile #%d unavailable, skipped", t.ID, pid)
			continue
		}
		rt := &taskLLMRuntime{s: s, taskID: t.ID, agentKey: "worker", pinnedProfile: pid}
		members = append(members, &councilMember{
			slot: len(members) + 1, profileID: pid, name: p.Name, model: p.Model,
			runtime: rt, wk: s.newTaskWorker(rt, tx),
		})
	}
	if len(members) < 2 {
		log.Printf("[council] task %s: fewer than 2 usable members, council mode off", t.ID)
		return
	}
	b.council, b.members = c, members
	for _, m := range members {
		if h := s.peerHelperFor(t, m); h != nil {
			m.wk.SetPeerHelp(h)
		}
	}
	b.pl.SetCouncil(s.councilPlanningFor(t)) // members + agreed plan + intent assignment
}

// memberForSlot maps a worker slot name ("work#3") to its council member.
func (b *taskAgentBundle) memberForSlot(slot string) *councilMember {
	if b == nil || len(b.members) == 0 {
		return nil
	}
	n, err := strconv.Atoi(strings.TrimPrefix(slot, "work#"))
	if err != nil || n <= 0 {
		return nil
	}
	return b.members[(n-1)%len(b.members)]
}

// memberByProfile returns the member running on a profile id.
func (b *taskAgentBundle) memberByProfile(pid int64) *councilMember {
	if b == nil {
		return nil
	}
	for _, m := range b.members {
		if m.profileID == pid {
			return m
		}
	}
	return nil
}

// councilBundle returns the task's agent bundle when council mode is active.
func (s *Server) councilBundle(t *Task) *taskAgentBundle {
	if t == nil || !s.taskRuntimeAvailable(t, "planner", "worker") {
		return nil
	}
	b := s.agentsForTask(t)
	if len(b.members) < 2 {
		return nil
	}
	return b
}

// installCouncilHooks wires council mode into the engine. Called once at startup.
func (s *Server) installCouncilHooks() {
	s.engine.SetCouncilHooks(
		func(t *Task, slot string) *agent.Worker {
			if m := s.councilBundle(t).memberForSlot(slot); m != nil {
				return m.wk
			}
			return nil
		},
		func(t *Task) int {
			if c := s.taskCouncil(t.ID); c.Active() {
				return len(c.MemberProfileIDs)
			}
			return 0
		},
		func(t *Task, slot string) string {
			if m := s.councilBundle(t).memberForSlot(slot); m != nil {
				return m.label()
			}
			return ""
		},
	)
}

// recordCouncil appends one discussion entry and pushes a short activity line to
// the task's live stream so the discussion is visible as it happens.
func (s *Server) recordCouncil(t *Task, msg db.CouncilMessage) db.CouncilMessage {
	n, err := parseTaskID(t.ID)
	if err != nil {
		return msg
	}
	msg.TaskID = n
	saved, err := s.m.pg.AppendCouncilMessage(msg)
	if err != nil {
		log.Printf("[council] task %s: record %s/%s: %v", t.ID, msg.Thread, msg.Kind, err)
		return msg
	}
	summary := fmt.Sprintf("[council %s] %s: %s", saved.Thread, saved.Author, oneLine(saved.Content, 160))
	s.engine.emitActivity(t, db.Activity{Worker: "council", Kind: "council_" + saved.Kind, Summary: summary, Detail: saved.Content})
	return saved
}

// memberMessage fills the author/profile fields of a discussion entry.
func memberMessage(m *councilMember, thread, kind string, round int, content string) db.CouncilMessage {
	pid := m.profileID
	return db.CouncilMessage{
		Thread: thread, Kind: kind, Author: m.label(), ProfileID: &pid,
		ProfileName: m.name, Model: m.model, Round: round, Content: strings.TrimSpace(content),
	}
}

func oneLine(s string, max int) string {
	s = strings.Join(strings.Fields(s), " ")
	r := []rune(s)
	if len(r) > max {
		return string(r[:max]) + "…"
	}
	return s
}

// ---- HTTP API ---------------------------------------------------------------

type councilMemberDTO struct {
	ProfileID int64  `json:"profile_id"`
	Name      string `json:"name"`
	Model     string `json:"model"`
	Format    string `json:"format"`
	Missing   bool   `json:"missing,omitempty"`
}

func (s *Server) councilMemberDTOs(ids []int64) []councilMemberDTO {
	out := make([]councilMemberDTO, 0, len(ids))
	for _, id := range ids {
		p, err := s.m.pg.ProfileByID(id)
		if err != nil || p == nil {
			out = append(out, councilMemberDTO{ProfileID: id, Name: fmt.Sprintf("Profile #%d", id), Missing: true})
			continue
		}
		out = append(out, councilMemberDTO{ProfileID: id, Name: p.Name, Model: p.Model, Format: p.Format})
	}
	return out
}

// getTaskCouncil: GET /api/tasks/{id}/council
func (s *Server) getTaskCouncil(w http.ResponseWriter, r *http.Request) {
	t, ok := s.m.Task(r.PathValue("id"))
	if !ok {
		writeErr(w, 404, "task not found")
		return
	}
	c := s.taskCouncil(t.ID)
	if c == nil {
		n, _ := parseTaskID(t.ID)
		c = &db.TaskCouncil{TaskID: n, MemberProfileIDs: []int64{}, DebateRounds: db.DefaultCouncilDebateRounds,
			CrossCheck: true, PeerHelp: true, PlanDebate: true}
	}
	writeJSON(w, 200, map[string]any{
		"council": c, "members": s.councilMemberDTOs(c.MemberProfileIDs), "active": c.Active(),
		"max_members": db.MaxCouncilMembers, "max_rounds": db.MaxCouncilDebateRounds,
	})
}

// putTaskCouncil: PUT /api/tasks/{id}/council — saves the config and rebuilds the
// task's agents so the next worker step and LLM call use the new members.
func (s *Server) putTaskCouncil(w http.ResponseWriter, r *http.Request) {
	t, ok := s.m.Task(r.PathValue("id"))
	if !ok {
		writeErr(w, 404, "task not found")
		return
	}
	var body db.TaskCouncil
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeErr(w, 400, "invalid JSON")
		return
	}
	n, _ := parseTaskID(t.ID)
	body.TaskID = n
	body = db.NormalizeCouncil(body)
	for _, id := range append(append([]int64{}, body.MemberProfileIDs...), body.Moderator()) {
		if id == 0 {
			continue
		}
		if p, err := s.m.pg.ProfileByID(id); err != nil || p == nil {
			writeErr(w, 400, fmt.Sprintf("LLM profile #%d does not exist", id))
			return
		}
	}
	if body.Enabled && len(body.MemberProfileIDs) < 2 {
		writeErr(w, 400, "Council mode needs at least 2 member profiles")
		return
	}
	saved, err := s.m.pg.SaveTaskCouncil(body)
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	s.taskAgentMu.Lock()
	delete(s.taskAgents, t.ID) // rebuilt lazily with the new members
	s.taskAgentMu.Unlock()
	state := "disabled"
	if saved.Active() {
		state = fmt.Sprintf("enabled with %d members, moderator %s, %d debate rounds",
			len(saved.MemberProfileIDs), llmAuditProfileLabel(s.llmAuditProfile(saved.Moderator())), saved.Rounds())
	}
	s.engine.emitActivity(t, db.Activity{Worker: "system", Kind: "council_config", Summary: "Council mode " + state})
	writeJSON(w, 200, map[string]any{"council": saved, "members": s.councilMemberDTOs(saved.MemberProfileIDs), "active": saved.Active()})
}

// listCouncilMessages: GET /api/tasks/{id}/council/messages?thread=&after=
func (s *Server) listCouncilMessages(w http.ResponseWriter, r *http.Request) {
	t, ok := s.m.Task(r.PathValue("id"))
	if !ok {
		writeErr(w, 404, "task not found")
		return
	}
	n, _ := parseTaskID(t.ID)
	after, _ := strconv.ParseInt(r.URL.Query().Get("after"), 10, 64)
	msgs, err := s.m.pg.CouncilMessages(n, strings.TrimSpace(r.URL.Query().Get("thread")), after, 0)
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	writeJSON(w, 200, map[string]any{"messages": msgs})
}
