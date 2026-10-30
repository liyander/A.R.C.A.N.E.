# ARTEX `/btw`

Regular chat, the task MainAgent, and the current task's own Workers support independent side questions. Type `/btw question` in the main input box to submit one; an empty `/btw` or the "Side question" button opens the history. Desktop uses a resizable side panel, and mobile uses a Drawer.

A side answer is generated from the Agent context snapshot at submission time, and supports streaming display, follow-ups, stop and clear. Closing the panel, refreshing the page or dropping the SSE connection does not cancel the model request. Stop affects only the current side question; clear cancels the side question and deletes the side history while keeping the main context snapshot.

## Implementation boundaries

It reuses Go, norma v0.3.7, Next.js, and the existing Markdown / ResizablePanel / Drawer / AlertDialog components; it does not modify the norma source or add dependencies for side questions. Planner, Workers inherited from other tasks, and upgrading tool-type subtasks are out of scope.

```mermaid
flowchart LR
    A[Main Agent QueryDeps] --> B[Actual Provider binding]
    B --> C[Immutable structured snapshot]
    B --> D[Main Agent normal tool loop]
    C --> E[(PostgreSQL latest snapshot)]
    E --> F[Snapshot + recent successful side Q&A + question]
    F --> G[SideQuestionService single Provider request]
    G --> H[(Independent side history and usage)]
    H --> I[Cumulative answer SSE / side panel]
```

- `capture.go` only marks main-loop requests at `Options.Deps.CallModel / CallModelSync`. The Provider decorator sits inside the concrete model, after the outer selection of the routing pool, so the model actually chosen is recorded; compaction and summary requests do not overwrite the snapshot.
- Snapshots are published at request start, on a complete model reply, and at the run's terminal state. A half-generated reply is not published; tool calls stay paired through norma's `MessagesForAPI`, and tool results enter the snapshot at the next main-model request or at the run's terminal state. A streaming abort keeps the previous valid boundary.
- A snapshot keeps the structured messages, system prompt, tool definitions and generation parameters through a JSON deep copy. Model inference holds no snapshot lock or database transaction.
- `SideQuestionService` calls the concrete Provider; if needed it first generates a side summary, and the final answer may retry once after reduction only when the context overflowed the first time and no text/tool call has been output yet. It creates no agent session and is not wired to the tool executor, the main transcript, the activity stream or the task graph, nor does it go through the task's model switch chain. Answers keep the tool definitions for compatibility with the existing structured tool context; summary requests provide no tools. A newly returned tool call has no execution path.
- One running request per parent conversation, at most four per service process, with a 120-second timeout per request. Side questions use an independent cancellation context under the service lifecycle.
- A side request keeps the model configuration reference and a non-sensitive identity digest; credentials are taken from the existing configuration at request time. If the configuration is deleted, or identity fields such as model, protocol or address change, the main Agent must be run first to refresh the snapshot. Tests never change the product's default model.

## Persistence and recovery

`db/schema.sql` creates `side_question_sessions` and `side_question_requests` automatically. The former stores the parent resource, the latest snapshot, the run number, the version and the cleanup version; the latter stores the question, the cumulative answer, the status, the model, the snapshot time, usage, the event sequence number and the pagination ordinal.

The parent conversation key uses the conversation ID, or task ID + exploration ID + intent ID. Workers do not use reusable execution-slot naming.

Snapshots are merged and written per parent conversation, flushed every 250 ms, and the database compares `(run_id, version)` to stop an old version from overwriting. The selected snapshot is saved again before a side question is submitted. After a successful save the large in-memory snapshot is released; on failure the pending version is kept. The cumulative answer is written at most once every 250 ms as streaming events arrive, and the terminal state is saved immediately with a bounded retry on database errors.

On service start, leftover `running` requests are marked `interrupted`, keeping the partial answer and usage already stored, and requests are not replayed automatically. The most recently saved context can be used directly for the next question. An old conversation with no snapshot requires running the main Agent first, and the context is not rebuilt from UI activity records.

Clearing increments the cleanup version and deletes the requests; a conditional update stops a late callback from writing back. Physical deletion of the parent resource relies on foreign-key cascade, and logical deletion of a Worker deletes the side data in the same transaction and rejects later late snapshots. Task archiving first blocks new requests, waits for the main flow to stop, and cancels and waits for side questions to be persisted; the archive format is v3 and stays compatible with v1/v2, which contain no side tables.

History is stored in full and returned by ordinal cursor, at most 20 entries per page. A model request replays at most the 20 most recent groups of successful Q&A verbatim, while the replay volume is also bounded by the token budget; older Q&A maintain an independent rolling summary. When the main context exceeds the budget, only the old part of the side copy is summarized, keeping recent structured tool calls and results. The summary, the preparation progress and usage all fall under the side question's concurrency, cancellation and 120-second timeout limits. See [Context budget and open-source references](CONTEXT_BUDGET.md) for details.

## HTTP contract

The following paths serve as `{parent}` and reuse the existing authentication and resource validation:

- `/api/conversations/{id}`
- `/api/tasks/{id}/chat`
- `/api/tasks/{id}/intents/{iid}`

| Request | Response and behavior |
| --- | --- |
| `GET {parent}/side-questions?before={ordinal}` | `items` ordered newest to oldest, an independent `current` running state, `snapshot` metadata, and `next_cursor`; a cursor of 0 means the latest page / no next page |
| `POST {parent}/side-questions` | JSON `{ "question": "…", "client_request_id": "UUID" }`; a new request returns 202 and the request object; the same ID and question return the existing object with 200 |
| `DELETE {parent}/side-questions` | Cancel and clear the side Q&A of the current parent conversation |
| `GET /api/side-questions/{requestID}/events` | `snapshot` SSE events, where `id` is an increasing sequence number and `data` is the complete cumulative request object; `cleared` is sent when cleared |
| `POST /api/side-questions/{requestID}/cancel` | Explicit cancellation; the terminal state can be read from history or SSE |

The question limit is 4000 characters. No snapshot, a changed model configuration, a busy parent conversation, or an idempotency ID conflict returns 409; the global concurrency limit returns 429. Every SSE connection first sends the cumulative state and does not rely on text fragments the client received earlier. The frontend merges by request ID + sequence number and discards old callbacks when switching parent conversations or clearing.

## Verification and references

For regression cases, reproduction commands and UI checks see the [test guide](VALIDATION.md).

The standalone request follows [Grok CLI side-question.ts (pinned commit)](https://github.com/superagent-ai/grok-cli/blob/fb97af83f06dca873281d60168430f06c8de6324/src/utils/side-question.ts), and run isolation follows [OpenCode (pinned commit)](https://github.com/anomalyco/opencode/tree/b3f1a96c6dd7adeb28b36dd11add1998fc84d67b). ARTEX's context uses norma's structured messages and does not splice text together from frontend logs.
