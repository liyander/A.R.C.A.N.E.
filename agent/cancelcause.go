package agent

import (
	"context"
	"errors"
	"fmt"
)

// AbortCause names why an agent run's context was cancelled. Every cancellation
// site should attach one so the activity trace can report the real initiator.
type AbortCause struct {
	Code  string
	Short string
	Text  string
}

func (c *AbortCause) Error() string { return c.Text }

func cause(code, short, text string) *AbortCause {
	return &AbortCause{Code: code, Short: short, Text: text}
}

// Causef builds a cause that includes runtime-specific detail.
func Causef(code, short, format string, args ...any) *AbortCause {
	return &AbortCause{Code: code, Short: short, Text: fmt.Sprintf(format, args...)}
}

var (
	// Task-level execution context.
	AbortPausedByUser = cause("paused_by_user", "The user paused the task",
		"The user paused the task via the task control API (POST /api/tasks/{id}/control, action=pause). This Planner/Worker run was cancelled deliberately; running intents go back to the frontier (open) and are picked up again and re-executed from scratch after the task is resumed")
	AbortPausedByOrchestrator = cause("paused_by_orchestrator", "The orchestration Agent paused the task",
		"The orchestration Agent called the pause_task tool to pause this task. This Planner/Worker run was cancelled deliberately; running intents go back to the frontier (open) and are re-executed after resuming")
	AbortTaskDeleted = cause("task_deleted", "The task was deleted",
		"The task is being deleted (DELETE /api/tasks/{id}); the deletion barrier has cancelled the task's running Planner, Worker, and main Agent; the results of this run will not be used")
	AbortPausedByBudget = cause("paused_by_budget", "The task reached its token budget",
		"The task spent its configured token budget, so the budget watcher paused it. This Planner/Worker run was cancelled deliberately; running intents go back to the frontier (open). Raise or clear the budget, then resume the task to continue")
	AbortPausedOnReload = cause("paused_on_reload", "The backend restored the task's paused state",
		"At startup the backend restored the task's paused state from the state persisted in the database. This run was cancelled; normally no Agent is running during the restore phase")
	AbortGoalMet = cause("goal_met", "The planner judged the task goal achieved",
		"The planner judged the task goal achieved and set the task to done, then cancelled Workers still running; those intents are marked stopped rather than failed")
	AbortSettleDrainTimeout = cause("settle_drain_timeout", "The wait time for task-timeout wrap-up ran out",
		"After the task hit its timeout it waited for running Workers to wrap up gracefully, but the 90-second drain grace period was not enough, so a hard cancel was performed; intents are marked exhausted, and facts and assets already written during wrap-up are kept")

	// Per-work context.
	AbortKilledByPlanner = cause("killed_by_planner", "The planner terminated this intent",
		"The planner called kill_work to terminate this intent deliberately, usually meaning the direction went off track or is no longer worth continuing; the intent is marked stopped and will not be picked up again automatically")
	AbortWorkPausedByUser = cause("work_paused_by_user", "The user paused this Worker intent",
		"The user paused the running Worker. This call was cancelled and the intent became paused; registered intents, facts, vulnerabilities, and activity records are all kept, and it is re-executed from scratch after resuming")
	AbortWorkCancelledByUser = cause("work_cancelled_by_user", "The user deleted this Worker intent",
		"The user deleted the running Worker. This call was cancelled; after the Worker leaves the write zone, the server handles the intent according to the deletion mode the user chose — a soft delete only marks it deleted and keeps all output, while a hard delete cascades to remove the intent and downstream nodes supported only by it")
	AbortWorkFinished = cause("work_finished", "The Worker finished normally and released its context",
		"The Worker finished normally, and the engine released its context resources in detachWork. This is not a run interruption; if it appears in an interruption message, cancellation and the finishing event raced")
	AbortPausedRaceGuard = cause("paused_race_guard", "New runs refused while the task is paused",
		"While the task is paused, the engine refuses to issue new execution contexts, to prevent a race between claim and pause from letting a Worker keep starting; claimed intents go back to the frontier")

	// Main Agent and standalone conversation contexts.
	AbortChatStoppedByUser = cause("chat_stopped_by_user", "The user stopped this chat turn",
		"The user clicked stop, deliberately aborting this turn's main Agent or conversation Agent run. Activity records already produced are kept, and the next message can still be sent")
	AbortChatPausedWithTask = cause("chat_paused_with_task", "Pausing the task aborted the main Agent chat",
		"When the user paused the task, the running main Agent chat was cancelled along with it. Activity records already produced are kept; this turn's message will not be replayed automatically after the task is resumed")
	AbortChatTurnFinished = cause("chat_turn_finished", "This chat turn finished normally and released its context",
		"This chat turn finished normally, and the server is releasing that turn's context resources. This is not a run interruption; if it appears in an interruption message, cancellation and the finishing event raced")

	// Process-level and per-run hard backstop.
	AbortShutdown = cause("shutdown", "The backend process is shutting down",
		"The backend process received SIGINT or SIGTERM and is restarting, updating, or shutting down. All running Agents are cancelled; running intents left over after the restart are reset to open and re-executed")
	AbortRunHardTimeout = cause("run_hard_timeout", "The single-run hard timeout fallback fired",
		"The single run exceeded its soft wall-clock budget plus extra grace, which means a model request or some tool didn't return for a long time, so the normal round-boundary wrap-up couldn't run. Focus on checking the last tool call that hadn't returned before the interruption")
)

// AbortReason resolves the named cause attached to a cancelled run context.
func AbortReason(ctx context.Context) (code, short, text string, ok bool) {
	c := context.Cause(ctx)
	if c == nil {
		return "", "", "", false
	}
	var ac *AbortCause
	if errors.As(c, &ac) {
		return ac.Code, ac.Short, ac.Text, true
	}
	switch {
	case errors.Is(c, context.DeadlineExceeded):
		return "deadline_exceeded", "Upstream context reached its deadline",
			"The upstream context reached its deadline, but the setter didn't attach a named cause via WithTimeoutCause: " + c.Error(), true
	case errors.Is(c, context.Canceled):
		return "canceled_no_cause", "The canceller attached no named cause",
			"The upstream context was cancelled, but the canceller didn't attach a named cause via context.WithCancelCause; register the cause in agent/cancelcause.go and wire it into that cancellation point", true
	default:
		return "other", firstLine(c.Error(), 80), c.Error(), true
	}
}
