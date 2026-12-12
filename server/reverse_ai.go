package server

import (
	"encoding/json"
	"log"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/Autumn-27/artex/db"
)

// reverserAgentKey is the built-in Reverse Engineer agent behind the AI panel of
// the Reverse engineering page (db/db.go builtinAgents).
const reverserAgentKey = "reverser"

// reverserExcludedTools are tools that only work inside one running task's own
// planner/worker loop (they read or steer that task's graph through the run
// context) or belong to a dedicated agent's workflow. A chat agent has no such
// context, so binding them would only add noise to its tool list.
var reverserExcludedTools = map[string]bool{
	"add_hint": true, "add_intent": true, "add_task_scope": true, "expand_digest": true,
	"get_worker_output": true, "get_worker_trace": true, "goal_met": true, "graph_overview": true,
	"kill_work": true, "list_facts": true, "list_goals": true, "list_untested_assets": true,
	"node_detail": true, "prove_goal": true, "record_fact": true, "set_constraints": true,
	"set_goals": true, "steer_work": true, "search_all_worker_traces": true,
	"get_finding_retest_context": true, "record_finding_retest_result": true,
	"bind_finding_traffic": true, "update_finding_report": true,
}

// seedReverserDefaults gives the Reverse Engineer every tool that works outside a
// task run and every installed skill, ONCE per database (settings flag), so a
// later unbind or hide in the agent settings is never undone on restart.
func (s *Server) seedReverserDefaults() {
	pg := s.m.pg
	if pg == nil {
		return
	}
	const flag = "reverser_default_bindings_v1"
	if v, _, _ := pg.GetSetting(flag); v == "true" {
		return
	}
	a, err := pg.GetAgentByKey(reverserAgentKey)
	if err != nil || a == nil {
		log.Printf("[reverser] agent missing: %v", err)
		return
	}
	tools, err := pg.ListTools()
	if err != nil {
		log.Printf("[reverser] list tools: %v", err)
		return
	}
	keys := make([]string, 0, len(tools))
	for _, t := range tools {
		if !reverserExcludedTools[t.Key] {
			keys = append(keys, t.Key)
		}
	}
	if err := pg.AddAgentToToolBinding(reverserAgentKey, keys); err != nil {
		log.Printf("[reverser] bind tools: %v", err)
		return
	}
	for _, name := range s.skillNames() {
		if err := pg.ToggleSkillVisibility(a.ID, name, true); err != nil {
			log.Printf("[reverser] skill %s: %v", name, err)
		}
	}
	_ = pg.SetSetting(flag, "true")
}

// skillNames lists installed skill directory names.
func (s *Server) skillNames() []string {
	entries, err := os.ReadDir(s.skillDir)
	if err != nil {
		return nil
	}
	var out []string
	for _, e := range entries {
		if e.IsDir() && !strings.HasPrefix(e.Name(), ".") {
			if _, err := os.Stat(filepath.Join(s.skillDir, e.Name(), "SKILL.md")); err == nil {
				out = append(out, e.Name())
			}
		}
	}
	return out
}

// onConversationSend runs before a message is accepted. For the Reverse Engineer
// it makes newly installed skills visible (each skill once, so one the user hid
// in the agent settings stays hidden), and treats "/<skill> ..." as an explicit
// request to use that skill, enabling it even if it was hidden.
func (s *Server) onConversationSend(c *db.Conversation, msg string) {
	if c.AgentKey != reverserAgentKey || s.m.pg == nil {
		return
	}
	pg := s.m.pg
	a, err := pg.GetAgentByKey(reverserAgentKey)
	if err != nil || a == nil {
		return
	}
	const knownKey = "reverser_known_skills"
	known := map[string]bool{}
	if v, ok, _ := pg.GetSetting(knownKey); ok && v != "" {
		var list []string
		if json.Unmarshal([]byte(v), &list) == nil {
			for _, n := range list {
				known[n] = true
			}
		}
	}
	changed := false
	for _, name := range s.skillNames() {
		if known[name] {
			continue
		}
		if err := pg.ToggleSkillVisibility(a.ID, name, true); err != nil {
			log.Printf("[reverser] enable skill %s: %v", name, err)
			continue
		}
		known[name] = true
		changed = true
	}
	if changed {
		list := make([]string, 0, len(known))
		for n := range known {
			list = append(list, n)
		}
		sort.Strings(list)
		b, _ := json.Marshal(list)
		_ = pg.SetSetting(knownKey, string(b))
	}

	if !strings.HasPrefix(msg, "/") {
		return
	}
	name := strings.TrimPrefix(strings.Fields(msg)[0], "/")
	if name == "" || strings.ContainsAny(name, `/\.`) {
		return
	}
	if _, err := os.Stat(filepath.Join(s.skillDir, name, "SKILL.md")); err != nil {
		return
	}
	if err := pg.ToggleSkillVisibility(a.ID, name, true); err != nil {
		log.Printf("[reverser] enable skill %s: %v", name, err)
	}
}
