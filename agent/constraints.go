package agent

import (
	"strings"

	"github.com/Autumn-27/artex/db"
)

// constraintBlock renders this task's operation constraints (task_constraints) as a
// high-priority block appended to the planner/worker system prompt. allow/deny are
// grouped; empty string when there are no constraints (or ts is nil). The framing
// deliberately puts these ABOVE the exploration/expansion heuristics so a declared
// boundary wins the tug-of-war against "chase another entry surface".
func constraintBlock(ts *db.ExplorationStore) string {
	if ts == nil {
		return ""
	}
	rows, err := ts.ListConstraints()
	if err != nil || len(rows) == 0 {
		return ""
	}
	var allow, deny []string
	for _, c := range rows {
		text := strings.TrimSpace(c.Text)
		if text == "" {
			continue
		}
		if c.Kind == "allow" {
			allow = append(allow, "- "+text)
		} else {
			deny = append(deny, "- "+text)
		}
	}
	if len(allow) == 0 && len(deny) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString("\n\n[Operational constraints (highest priority, overriding all exploration/surface-expansion heuristics below; before generating each intent and before executing each action you must first self-check for violations, and anything that violates them must not be done)]:")
	if len(allow) > 0 {
		b.WriteString("\nAllowed operations:\n")
		b.WriteString(strings.Join(allow, "\n"))
	}
	if len(deny) > 0 {
		b.WriteString("\nForbidden operations:\n")
		b.WriteString(strings.Join(deny, "\n"))
	}
	b.WriteString("\n(Discovering new targets/ports/hosts outside the constraints does not grant authorization: unless they fall within the allowed scope above, record them as out-of-scope facts and skip them; don't derive intents or execute actions for them.)")
	return b.String()
}

// hintBlock renders the operator's active hints for this task: free-text guidance
// ("try the /v2 API, v1 is patched") added while the task runs. Unlike constraints
// these are advice, not boundaries; they are re-read each planner round and for
// each worker run, so a new hint reaches the next intent without a restart.
func hintBlock(ts *db.ExplorationStore) string {
	if ts == nil {
		return ""
	}
	rows, err := ts.ListHints(true)
	if err != nil || len(rows) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString("\n\n[Operator hints (guidance from the human operator running this task; prefer these leads, they reflect what the operator already knows about the target)]:")
	for _, h := range rows {
		if t := strings.TrimSpace(h.Text); t != "" {
			b.WriteString("\n- " + t)
		}
	}
	return b.String()
}
