# `/btw` test guide

Verification of side questions focuses on context isolation, budget, concurrency, recovery and UI behavior. Tests use a disposable PostgreSQL database and controlled model fixtures; database cases need `ARTEX_PG_DSN` set and must not point at a production database.

## Engineering checks

| Scope | Representative case |
| --- | --- |
| Structured-message deep copy and complete snapshot boundary | `TestCheckpointDeepCopyAndBoundaries` |
| Excluding half-generated replies and keeping the actual model pool member | `TestSnapshotExcludesPartialStreamAndSelectsPoolMember` |
| Tool pairing, replay trimming and input budget | `TestBuildRequestCompactionToolPairingAndBudget` |
| Main/side parallelism and two-way cancellation isolation | `TestMainSideConcurrencyAndIndependentCancellation` |
| No tool execution and usage saving on failure | `TestServiceNoToolsAndUsageOnFailure` |
| 20-group boundary, restart and summary recovery | `TestSideTwentyExchangeBoundaryAndRestart` |
| Content-based budget estimation and long-context chunking | `TestSideBudgetCountsContentNotJSONCharacters`, `TestSideLongExchangeAndSnapshotCompactionAreBounded` |
| Single overflow recovery, failure usage and stopping without reduction | `TestSideOverflowRecoveryOnceAndFailureUsage`, `TestSideOverflowWithoutReductionDoesNotRepeatAnswer` |
| Summary cancellation, failure, call limit and small windows | `TestSideSummaryCancellationAndFailureDoNotAdvanceMemory`, `TestSideSummaryCallCapAndStaticBudget`, `TestSideTwentyLongRepliesRespectSmallWindow` |
| History pagination, idempotency, restart and late writes | Database side-question tests |
| Authentication, parent resource ownership, global concurrency and SSE | Service-interface side-question tests |
| Task archive, restore and old-format compatibility | `TestSideTaskArchiveVersions` |

Core regression:

```sh
go test -race ./sidequestion -count=1
```

After configuring a separate test database, run the isolation and archive cases of the related packages:

```sh
go test -race ./agent ./db ./server ./sidequestion ./llmrec ./llmpool \
  -run 'Test(Side|Checkpoint|Snapshot|BuildRequest|Service|MainSide|CaptureRun|TaskArchive|CompleteForwards|StopIntent|CancelIntent)' -count=1
```

Frontend checks are run in the `web` directory:

```sh
npx tsc --noEmit
npx biome check src/lib/side-questions.ts src/hooks/use-side-questions.ts src/components/side-question-workspace.tsx
npm run build
```

## UI checks

Check on both desktop and narrow-screen layouts:

- Submit `/btw` while the main session is running: the main content keeps updating and the side question is displayed independently.
- Consecutive follow-ups and stop; stopping a side question does not cancel the main task, and existing answers are kept.
- History and the current state are restored after closing the panel, refreshing, and an SSE reconnect.
- The histories of regular chat, the task MainAgent and different Workers are isolated from each other.
- After the clear confirmation only the side history is deleted, the main snapshot is kept, and late results are stopped from restoring cleaned data.
- Long questions, long answers, the summary stage and draft restore after a failure behave normally, with no horizontal overflow.

## External model compatibility

When an external Provider needs to be verified, use a dedicated test configuration and a synthetic context, and check streaming, non-streaming, cancellation and usage return. When an endpoint returns no usage, the recorded zero usage must not be read as meaning there was no billing. Answer-quality checks cannot replace the concurrency, tool isolation and persistence assertions.

This guide describes how to reproduce; it does not mean the full test suite has passed. Failures of existing cleanup-timing, graph-scope and norma cases should be recorded as they actually run, and passing the targeted side-question tests cannot replace full acceptance.
