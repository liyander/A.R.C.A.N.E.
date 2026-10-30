# Side-question long conversations and context budget

The original implementation treated the character count of the request JSON directly as tokens and inherited the main task's 32K output reservation, so normal side questions were rejected early when there was a lot of HTML, JS and tool output.

## Review of open-source implementations

- [Grok CLI side-question context](https://github.com/superagent-ai/grok-cli/blob/fb97af83f06dca873281d60168430f06c8de6324/src/agent/agent.ts#L739): extracts snippets from the most recent user and assistant text, with a character budget of about 2000 and at most 400 characters per entry. It does not maintain a continuous side-question history on this path.
- [Grok CLI standalone request](https://github.com/superagent-ai/grok-cli/blob/fb97af83f06dca873281d60168430f06c8de6324/src/utils/side-question.ts): an independent cancellation signal; an output cap of 2048 tokens when the model supports it; no tools.
- [Grok CLI main-session compaction](https://github.com/superagent-ai/grok-cli/blob/fb97af83f06dca873281d60168430f06c8de6324/src/agent/compaction.ts): estimates tokens, keeps recent content, folds new content into the old summary, and handles truncation across turns.
- [OpenCode session compaction](https://github.com/anomalyco/opencode/blob/b3f1a96c6dd7adeb28b36dd11add1998fc84d67b/packages/core/src/session/compaction.ts): whole-request estimation, output/buffer reservation, recent content plus a rolling summary, and a tool-free summarization request; that implementation defaults to a recent budget of 8000 and a summary output cap of 4096 tokens.
- [OpenCode overflow recovery](https://github.com/anomalyco/opencode/blob/b3f1a96c6dd7adeb28b36dd11add1998fc84d67b/packages/core/src/session/runner/llm.ts): overflow recovery is attempted only before any assistant output has started, and the call after recovery does not enter the same recovery path again.

ARTEX borrows the practices of a separate output budget, recent content plus a rolling summary, and bounded recovery. It keeps norma v0.3.6's structured messages and tool pairing instead of copying Grok's text excerpts, and does not write OpenCode's main-session compaction events into the ARTEX main transcript.

## Request budget and execution

- Messages keep norma's UTF-8 byte estimate per content block with a 4/3 margin; the system prompt, tool schemas and message wrapping overhead are counted additionally. The estimate is not an exact model token count.
- Side-question output is capped at 8192 tokens by default and never exceeds the output cap already set in the main configuration. The service environment variable `ARTEX_BTW_MAX_OUTPUT_TOKENS` can set a cap between 256 and 32768; it does not change the product's default model or the main task's parameters.
- The input budget is the context window minus the output cap and a safety margin; an unknown window uses the platform default of 200K. The safety margin is 5% of the window, at least 128 and at most 8192 tokens.
- Successful Q&A is loaded in batches of at most 20 groups in increasing ordinal order. At most 20 groups are kept verbatim, with a token budget of at most 1/4 of the input budget and not more than 16K.
- Excess Q&A is folded into the rolling summary. The summary carries the history source and context time; earlier assistant answers are not equal to new tool evidence, and on conflict the latest main snapshot prevails.
- When the main context is still too long, only the old messages in the summarized copy are summarized, keeping at most 8K tokens of recent content; the cut point never separates a tool call from its result. A single group that is too large goes into the summary as a whole.
- The summary input is split UTF-8-safely according to the actual remaining window, with an output cap of 2048 tokens; an empty summary, truncation, a tool call, or exceeding the summary budget is never written to the cache. A single side question makes at most 12 summary calls and is bound by the same 120-second timeout; hitting the limit fails explicitly and never loops forever.
- If the model returns a context overflow the first time and has not yet output any text or tool call, it retries at most once after reducing further; if the estimated size did not drop, recovery stops immediately. Other model errors and partial streamed output do not trigger this recovery.
- All usage obtained, including that of summaries, failed attempts and cancellations, is accumulated onto the same side-question request. When a provider returns no usage, only zero can be recorded; an estimate must not be disguised as actual usage.

## Persistence and UI

`side_question_sessions.memory` stores the summary of old Q&A, the ordinal it covers, and the main-context summary cached by snapshot identity. `side_question_requests.context_info` stores the preparation stage, the number of groups actually replayed, summary usage and the budget estimate.

A summary is saved only while the original request is still running and the cleanup version matches; clearing also clears the cache, and a late write does not restore data that was already cleaned. A new snapshot does not reuse the summary of an old snapshot. The summary fields are saved with the v3 task archive; when an old v3 is restored with them missing, empty objects are filled in, and v1/v2 stay compatible.

POST first admits the request and returns it, while preparation and compaction run in the background without holding the admission lock or a database transaction. SSE/history show the stages of preparation, organizing Q&A, compacting the copy, and answering; a compaction failure is saved as the failed terminal state of that side-question request. The frontend keeps the error and restores the draft of the failed question, without covering the input box with a floating notification; history polling no longer clears the submission error.

## Test coverage and reproduction

Regression coverage of the context budget includes:

- Replay boundaries, summary retention and cache reuse for 19/20/21/50 groups of Q&A.
- Long non-English answers, structured tool pairing, summary chunk budgets and snapshot isolation.
- Summary failure, cancellation, truncation, invalid returns and the call limit.
- A single recovery after context overflow, stopping when the input did not shrink, and no retry after partial output.
- Clearing and late writes, persistence recovery, and archive compatibility.

The cases are in [context_test.go](context_test.go), [sidequestion_test.go](sidequestion_test.go), and the database and service-interface tests. For reproduction commands and UI checks see the [test guide](VALIDATION.md).
