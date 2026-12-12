# Changelog

Notable changes to this project are recorded in this file. The format follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/).

## [Unreleased]

### Rebrand and interface redesign

- **The product is now A.R.C.A.N.E.** (Automatic Reconnaissance & Critical Attack Network Engine), with a new logo and favicon. Environment variables, the binary name, the module path and the sign-in username are unchanged so existing deployments keep working.
- **New web interface**: a two-row top navigation (sections, then the pages of the current section) replaces the sidebar, with a status bar, a page search (`Ctrl+K`), multiple theme presets in light and dark, and redesigned sign-in and setup pages. See `docs/operator-console.md`.
- **Typeface and text size** can be chosen under System settings → Appearance; both are stored in the browser.
- **Fixed:** the page-navigation row under the top bar was slightly transparent, so the page heading showed through it while scrolling. It is now opaque.

### Agent toolkit

- **Test accounts per task** (task → Steer & budget). Agents read them with `list_test_accounts` and store sessions with `set_account_session`. Passwords are never returned to the browser.
- **Two-account access testing**: `compare_access` replays a request as the owner, other accounts and an anonymous user, and rates each response (`SAME_AS_OWNER`, `SIMILAR`, `DIFFERENT`, `DENIED`, `ERROR_STATUS`) to surface IDOR and broken access control.
- **Token budget per task**: a task pauses itself when it reaches its limit, logs it to the activity feed and sends an operator alert. The budget card also shows tokens per finding.
- **Stop all**: a top-bar button pauses every running and queued task.
- **Playbooks** (Programs → Playbooks): techniques that proved real bugs. Agents search them with `find_playbooks` and add to them with `save_playbook`; "Save as playbook" on a finding drafts one.
- New tables `task_accounts`, `task_budgets` and `playbooks` are created automatically. See `docs/agent-toolkit.md`.

### Hunting tools

- **Out-of-band callback server** on `:8790` (Evidence → Callbacks), with the agent tools `oob_new_url` and `oob_check`, for blind SSRF, blind XSS, XXE and command injection. Requires a public address; HTTP only.
- **JavaScript analysis**: `analyze_js` extracts endpoints, absolute URLs, likely secrets and downloadable source maps from a page and its same-site scripts.
- **Surface watch** (Recon → Surface watch) and the `watch_url` tool: URLs re-fetched on a schedule, with new or removed endpoints recorded and alerted.
- **Repeater** (Evidence → Repeater): send and edit raw requests, keep history and diff responses; Traffic gains "Send to Repeater".
- **Hints to a running task** (task → Steer & budget): active hints are added to the planner's and new workers' instructions.
- **Program scope import** (task → Overview → Test scope): plain text, HackerOne CSV and HackerOne / Bugcrowd JSON; out-of-scope entries become forbidden constraints.
- **Submission export** on findings: HackerOne / Bugcrowd layouts and a CVSS 3.1 calculator whose vector is stored with the finding.
- **Operator alerts** for callback hits, pending approvals, budgets reached and surface changes, sent to all enabled notification channels; **Discord** and **Slack** channel types were added.
- New tables `task_hints`, `oob_tokens`, `oob_hits`, `surface_watches`, `surface_changes`, `repeater_history` and `finding_cvss` are created automatically. See `docs/hunting-tools.md`.

### Reverse engineering

- **New page Operate → Reverse engineering**: static analysis of ELF, PE, Mach-O, APK, JAR/WAR and ZIP files. It shows hardening flags, sections with entropy, imports and exports, classified strings, functions (recovered from stripped Go binaries too), disassembly for x86, x86-64, ARM and ARM64, and a hex view. APKs also get a decoded manifest, exported components, deep links, frameworks and security observations; native libraries and archive members can be extracted and analyzed. Nothing is executed.
- **AI-assisted reverse engineering**: an on/off **AI assistant** panel on the page, backed by a new built-in **Reverse Engineer** agent.
  - **Context:** it sees the open file, tab, function on screen and selection.
  - **Tools:** it uses the `re_*` tools, the shell, every task and platform tool that works outside a task run, and every skill.
  - **Commands:** `/triage`, `/secrets`, `/vulns`, `/explain`, `/auth`, `/network` and `/<skill>`.
  - **Tasks:** it can link to a task to pass on what it finds.
  - **Page buttons:** "Triage with AI", "Explain" (Disassembly) and "Ask AI" (Strings).
- **Message queue for conversations**: a message sent while the agent is replying can wait in a queue (`"queue": true`) and runs in order when the reply ends. The queue appears in the messages response, items can be removed (`DELETE /api/conversations/{id}/queue/{qid}`) or cleared (`DELETE /api/conversations/{id}/queue`), and stop accepts `?clear_queue=1`. Sends may also carry agent-only `context`, which is not written to the transcript.
- **Agent tools** `re_analyze`, `re_strings`, `re_functions`, `re_disassemble`, `re_hexdump` and `re_extract` for workers and the main agent. Uploaded files are stored in the workspace folder `reverse/`; no database tables were added. See `docs/reverse-engineering.md`.

### SAST / DAST correlation

#### New features

- **Static-analysis results can be imported and linked to runtime findings**: SARIF 2.1.0 results are stored with CWE, severity, file and line, optional route/parameter hints and the source → sink trace, and linked to the runtime findings that prove the flaw exploitable. Auto-correlation scores class, route and parameter matches with recorded reasons; links can also be created, confirmed, rejected and removed by hand. Confirming a link marks the static finding as confirmed. New tables `sast_findings` and `finding_correlations` are created automatically; see `docs/sast-dast-correlation.md`.
- **Route extraction from source**: scans a workspace directory (such as source recovered during a task) for route declarations in JavaScript/TypeScript, Python, Java/Kotlin, PHP, Go, Ruby and C#, and fills in the route and parameter of static findings that have none.
- **Runtime verification intents**: one click (or one call per task) turns an unverified static finding into an exploration intent that asks a worker to prove or disprove it, carrying the CWE, location, route, parameter and data flow. A finding gets at most one intent.
- **SARIF export**: static findings, with verification status and linked runtime findings, can be downloaded as SARIF and re-imported.
- **Code Security page and Code links card**: a new sidebar page for importing, correlating, verifying and reviewing static findings, and a card on the finding details page that shows the linked code locations.

## [0.3.19] - 2026-10-17

### Authentication

- The authentication request body must be fully read within 5 seconds; an invalid or timed-out body closes the connection, so that slow requests cannot hold the authentication concurrency quota for long.
- Includes the session revocation, login rate limiting, persistent failure lockout, authentication audit, and local-only binding of the admin entry from v0.3.17–v0.3.18.

## [0.3.18] - 2026-10-17

### Access control

- The development frontend now listens only on the local machine by default, so that a development reverse proxy does not become an externally reachable admin entry.
- Includes the session revocation, login rate limiting, failure lockout, authentication audit, and production admin-port hardening from v0.3.17.

## [0.3.17] - 2026-10-17

### Security and deployment

- Login credentials are bound to the current password; after a password change or a script reset, all old credentials are revoked and the activity streams of old sessions are closed. You need to log in again after upgrading.
- Added per-source rate limiting, a per-instance total limit and a concurrency cap for authentication requests; an account is temporarily locked after consecutive failures reach a threshold, and the lock state is kept across restarts.
- Added a persistent authentication audit that records successes, failures, lockouts and password changes; credentials and request bodies are not recorded.
- The admin port of the single binary, the development launch and Compose is now bound to the local machine by default; existing Compose deployments must update their port mapping accordingly.
- Fixed the built-in update source, which now queries and downloads official releases from mhtsec/ARTEX.

## [0.3.15] - 2026-10-07

### Interception

#### New features

- **Added the built-in intercept rule "Delete-style API paths"**: the previously built-in HTTP destructive rule only recognized the DELETE **method**, while the delete endpoints of most applications can be triggered with GET/POST, so a call such as `curl 'http://t/api/user/delete?id=1'` would really delete target data. A `deny` rule is now added covering `/delete /del /remove /unlink /erase /destroy` (the verb must be followed by a separator, so `/delivery`, `/details` and `/delta` are not blocked by mistake). Existing instances also get it after upgrading, and it can be disabled or deleted under "System → Command interception".
- **The token consumption of model fallback approval can be viewed separately**: approval calls previously had no metering attribution of their own, so how much they cost could only be guessed. They are now metered separately, and a usage card appears under the "Model fallback approval" switch in "System → Command interception" — cumulative statistics for call count, input, output, and cache read/write, plus a small bar chart of daily consumption over the last 30 days.

### Finding push

#### New features

- **Findings can be pushed to IM**: a new "System → Notification push" page can push scan findings to six kinds of channels: **DingTalk, Feishu, WeCom, generic Webhook, Telegram and email**. Any number of instances of the same type can be configured, and each instance has its own enable/disable, rate limit and filter rules.
- **Push timing has two modes, realtime and digest**: realtime mode sends one message per match; digest mode merges findings into one message per global period (default 30 minutes), with the number of new findings and the severity distribution at the top. To get "realtime for high severity, digest for the rest", create two channels and configure them separately.
- **Filter rules support four dimensions**: minimum severity, restriction to a task / asset scope, inclusion and exclusion of finding-type keywords (exclusion takes priority), and whether to receive handling status changes (off by default). Messages carry a "View details" button, whose target address is configured by the global "Link-back address"; when left empty, no button is attached.
- **Delivery history and manual resend**: lists the status, attempt count, failure reason and channel of every delivery, filterable by channel and status; failed items can be resent in one click (a resend resets the retry count).
- **Masked echo of channel credentials**: Webhook addresses, signing secrets, bot tokens, SMTP passwords and the like are echoed only as masked values with a tail hint; submitting a value back unchanged means "do not modify", and clearing the input deletes the field.

#### Fixed issues

> This section is the outcome of a round of security audit after the first version of the feature was done; each item was reproduced first, then fixed, then covered by a regression test.

- **Fixed the masking being bypassable by "changing the destination address while keeping the credentials" (critical)**: config merging kept the original database value for any "key not mentioned", so changing only the address and saying nothing about the credentials made the server send the real credentials from the database to an arbitrary address, completely silently. It is now required that once the destination address changes, every credential field must be restated explicitly — either a new value, or an explicit empty value meaning it is no longer needed.
- **Fixed zero escaping of untrusted content in markdown-style channels**: finding titles and summaries come from model output and asset URLs from scan results, so a crafted title would render as a clickable external link in DingTalk / WeCom / Feishu, and image syntax would be fetched by the client at render time and leak the reader's IP. Messages are now uniformly collapsed to a single line and markdown metacharacters are escaped, with the escaping done at each channel's rendering exit rather than in the shared title function.
- **Fixed the SSRF surface of delivery addresses**: loopback, internal-network and cloud-metadata addresses were all deliverable, and the first 200 bytes of a failure response body went into `last_error` and were echoed by the delivery history, forming a half-blind read primitive. The defense is now placed at the **dial stage**, covers DNS rebinding, and rejects cross-host redirects; loopback and link-local addresses require an explicit `ARTEX_NOTIFY_ALLOW_LOCAL=1`, while RFC1918 private networks are still allowed (a self-hosted internal SMTP relay is common).
- **Fixed push credentials leaking through error messages**: DingTalk's `access_token`, WeCom's `key` and Telegram's bot token are all in the URL, and when a delivery failed the full URL flowed into `last_error`, the delivery history, the server logs and the frontend hint. They are now uniformly redacted, keeping only `scheme://host` and the underlying cause.
- **Fixed silent loss when a digest message is truncated and the whole batch is marked delivered**: the truncated findings were in neither the message nor the failure list, while the delivery history showed success. Digests are now packed by **whole item**, only the ones that fit in this message are marked, the rest return to the queue and continue in the next message without consuming retry attempts, and the message header also says how many will continue in the next one.
- **Fixed a typo in the minimum severity threshold silently disabling the filter**: when `min_severity` was written as a typo such as `hgih`, an unknown severity had ordinal 0 and the decision degraded to always true, so a user who thought only high severity would be received actually had every finding pushed into the group. The value is now validated on the write path and the allowed values are listed.
- **Fixed `rate_per_min = 0` (no rate limit) being unreachable**: the database write layer quietly changed an explicit 0 into the default, so the operator thought the rate limit was lifted while it was still in force. The default is now filled in at the API layer only when the field is absent.
- **Fixed digest channels bypassing the token bucket entirely**: `rate_per_min` previously had no effect on digest mode. The number claimed is now bound by both the quota of this round and the in-memory upper bound.
- **Fixed failure handling that judged by the maximum attempt count of the whole batch, letting old deliveries drag new ones down**: an old delivery already retried twice would pull the brand-new deliveries in the same batch into failed, so a new finding was lost permanently without a single retry. It is now decided per item.
- **Fixed deliveries with unparseable snapshots in a digest batch being silently marked successful**: such items were skipped in the rendering stage yet counted as successful along with the whole batch. They are now explicitly judged failed with a reason.
- **Fixed the per-channel per-round delivery count possibly exceeding the lease duration**: in a multi-instance deployment, rows whose lease expired would be re-claimed, sent again, and have their attempt count incremented twice. The per-round cap is now derived backwards from "lease / single timeout", and assertions pin down the relationship of these constants.
- **Fixed Telegram truncation possibly cutting an HTML entity**: truncation only avoided half tags and not entity fragments such as `&amp`, and the parser might therefore reject the **whole** message. Both are now avoided.
- **Fixed the email channel judging temporary SMTP failures as permanent**: 4xx replies such as greylisting `450` are temporary rejections that should be retried later, but were previously all judged dead, so with a greylisting server every push failed after the first attempt. They are now distinguished by the first digit of the reply code: 4xx is retryable, 5xx is a permanent failure.
- **Fixed submitting nested structures really writing the mask literal into the database**: object fields such as `webhook.headers` can only be masked as a whole or submitted as a whole, and a mask sentinel stuffed inside the object would be stored as a real value, silently breaking authentication. Such submissions are now explicitly rejected.

#### Design notes

- **The transaction that writes a finding does only one blind INSERT**: `notification_events` and the finding are written in the same transaction, so committing guarantees the two are atomically consistent. This INSERT deliberately does not read the channel table or run users' filter rules, and is wrapped in a `SAVEPOINT` — otherwise a misconfigured filter condition could abort the transaction and keep a high-severity finding from being stored.
- **Deliveries are claimed with a lease instead of a long transaction**: after claiming with `FOR UPDATE SKIP LOCKED`, the row is set to `sending` and `next_attempt_at` is pushed into the future as the lease, so no database lock is held during delivery; rows left behind by a crashed process are claimed again once the lease expires, self-healing without unlimited retries.
- **Rate limiting does not consume the retry budget**: the quota of this round is first computed from the token bucket, and claiming is done by that number. In the reverse order a delivery blocked by the rate limit would waste an attempt, and the budget of three would be used up by pure waiting and end in failure.

### Test infrastructure

#### Fixed issues

- **Fixed assets lingering forever because of the cleanup order in the company ICP ownership case**: `defer d.Close()` ran first when the function returned and `t.Cleanup` after it, so all the cleanup statements landed on a closed connection with the errors discarded, and test assets and companies stayed in the database permanently, which could also make other cases that assert on asset counts fail inexplicably. Closing the connection now also goes through `t.Cleanup` and is registered first, and cleanup failures are made visible.

### Traffic

#### New features

- **The traffic list supports content search, path / status code / length filters and column sorting**: the filter row can filter by **response content** (using the full-text index), **path**, **status code** (an exact value or a bucket such as `2xx`) and **response length range**, and the table header can sort by time, status code and response length, with the sort preference remembered locally. Two indexes were added and take effect automatically on existing instances after upgrading; the query contract of the Agent tools is unchanged.
- **Added "Clear all" to the traffic list**: deletes all traffic records at once (ignoring the current filter), and cleans up historical host directories that the index no longer records; afterwards it also does a full compaction and tells you how much space was actually freed. Traffic evidence already bound to findings lives in the separate evidence store and is unaffected.

#### Fixed issues

- **Fixed disk space not being released after deleting traffic**: the index database was created without `auto_vacuum`, so the file never shrank; the full-text index is `contentless_delete`, where `DELETE` only writes a tombstone and does not reclaim the original postings — deleting traffic actually made the index larger (measured: capturing a 6MB body → 16MB index, still 16MB after deleting everything). Newly created index databases now enable `auto_vacuum=incremental`, and after each deletion a full-text index merge and incremental reclaim run in the background in chunks, gradually returning space to the system (the same scenario drops back to 104KB); reclaiming releases the write lock between chunks, so it does not block traffic recording.

> Upgrade note: `auto_vacuum` can only be set when the database is created, so **the index databases of existing instances remain in the old mode** and incremental reclaim is a no-op on them (a line is printed at startup as a hint). On such databases the growth of tombstones has stopped after the upgrade, and the already occupied volume can be reclaimed once with "Clear all" — that step converts the database to incremental reclaim mode, and afterwards daily deletions take effect on their own.

### LLM

#### Fixed issues

- **Fixed the custom session header not taking effect on "one-shot LLM call" paths**: goal decomposition (round 0) and cold-node compaction are both one-shot calls that do not attach a transcript store, so the context carries no session id and the gateway side therefore cannot read that header — for endpoints such as opencode zen that answer 400 directly without the header, this showed up as "round 0 fails while later planner rounds are perfectly normal". Both paths now explicitly attach a session id that is stable per exploration, which also lets token usage be attributed correctly to the corresponding exploration (previously it could not be recorded at all).

### Tools

#### Fixed issues

- **Fixed output truncation of MCP and custom tools not taking effect, with large results flooding the whole context**: the returns of MCP tools previously went through no truncation at all, and HTTP-type custom tools, because an empty tool context was passed in, always used a hard-coded 6000 characters instead of the session-configured cap. Both paths now go through `actool.Capture`: truncated by the session's `MaxOutputChars` (default 30000), and when `ToolOutputDir` is configured the full output spills to disk, leaving only the opening snippet and a file pointer in the message.
- **Upgraded norma to v0.4.3**: the harness layer now applies `CaptureOnce` uniformly, so no tool (including those added in the future) can overflow the context because of a forgotten truncation hookup.

### Deployment

#### Fixed issues

- **Fixed the activity stream failing to connect under reverse-proxy deployments**: the SSE address was unconditionally assembled as `${hostname}:8787`, so in a deployment reverse-proxied to 443 the page loaded from `https://domain/` while SSE was pointed at port 8787, which is not open to the public, showing up as the activity stream reconnecting over and over. It now depends on `NODE_ENV`: production defaults to same-origin, and only `next dev` keeps `:8787` to bypass Next.js's buffering of SSE; the `NEXT_PUBLIC_SSE_BASE` override is kept. The README gained reverse-proxy deployment notes.

### Findings

#### Fixed issues

- **Fixed the asset list of the "By asset" view having no scrollbar after overflowing**: the outer card only had a `max-height` and no definite height, so the percentage height of the scroll viewport could not be resolved, and with many assets the list either burst out of the card or was truncated and could not scroll. The height cap is now applied directly to the native scroll container of the asset tree and adapts to the window height.

### Database

#### Fixed issues

- **Set an upper limit for the connection pool**: `database/sql` by default does not limit the number of connections the application itself can open, and when the pool has no idle connection it creates one unconditionally, all the way up to PostgreSQL's `max_connections` (default 100) before being refused. It is now capped at 32, and excess queries wait for an idle connection, showing up as slowness instead of errors under the same load; if `max_connections` has been lowered, lower this accordingly.
- **Improved connection reuse**: the default of `MaxIdleConns` is 2, so connections beyond 2 concurrent ones are closed after use and the next request has to redo the TCP and PostgreSQL authentication handshake. The idle cap is now raised to match the total cap, and a 30-minute connection lifetime and a 5-minute idle eviction are added, letting the pool replace long-lived bad connections naturally.

### Contributors

- [@Autumn-27](https://github.com/Autumn-27)

## [0.3.14] - 2026-09-24

### Task list

#### New features

- **Added a "Findings" column to the task list**: shows the counts of Critical / High / Medium / Low by severity, with non-zero tiers colored by severity, so the finding scale and distribution of each task is clear at a glance.

#### Changed features

- **Narrowed the width of the "Description / Goal" columns**: over-long content is shown with an ellipsis and can be read in full on hover, reducing the horizontal space taken by long text.

### Exploration graph and planning situation overview

#### Changed features

- **Streamlined the planning situation overview (graph_overview) and set count caps on each list**: recent facts, finished intents, pending intents, cold-zone summaries and confirmed finding details all became "latest window + count fallback", and what is not shown can be queried on demand; this significantly reduces the LLM context size of each round and avoids context bloat in long tasks (the cold zone of the linked-task overview is throttled as well).

#### Fixed issues

- **Eliminated the reverse duplicate edge between digest and finding in the exploration graph after folding cold nodes**.

### Contributors

- [@Autumn-27](https://github.com/Autumn-27)

## [0.3.13] - 2026-09-19

### Asset interception

#### New features

- **Added global asset intercept rules (blacklist)**: supports entering exact and fuzzy matches of domains / IPs / URLs and CIDR ranges, with create/read/update/delete and enable/disable of rules; the management page is under "System → Asset interception"; government (`.gov` / `.gov.cn`) and education (`.edu` / `.edu.cn`) websites are fuzzily blocked by default.
- **Asset interception is wired into the execution chain**: before dispatching an intent (`add_intent`) and inserting assets (`insert_assets`), the Agent first runs an interception check on the target assets — an intent that hits an interception is not dispatched, an asset that hits an interception is not inserted, and the asset information and interception reason are returned to the Agent.
- **Added task-level block / allow (whitelist) rules**: independent of the global rules and effective only for this task, with the decision order "block first, then allow" — hitting a block forbids it; if no block is hit but this task has allow rules configured and none of them match, it is "testing not allowed"; the whitelist is not enabled when no allow rule is configured. They can be entered when creating a task, and added, deleted, edited and enabled/disabled in the task details "Overview".
- **Task templates support preset categories and task-level block/allow rules**: a template can save a task category and a set of task-level rules, which are brought into the new-task form together when the template is applied.

### Operation review

#### Fixed issues

- **Tightened the model judge output protocol to reduce false allows caused by truncation**: the cap of the verdict explanation (comment) was lowered from 500 Chinese characters to 120 and "output only JSON, with no preface or code block" is now enforced, to avoid a verdict being truncated by `MaxTokens`, becoming unparseable, and then being let through by the model-failure policy (fail-open).

### Task archive

#### Fixed issues

- **Archiving now skips symbolic links instead of failing the whole package**: the archive format supports only regular files and directories end to end, and any symbolic link in the working directory previously made the whole task archive fail; the symbolic link is now skipped with a log entry and the other files are archived normally (links are not followed and the directory tree is never left).

### Account and compliance

#### New features

- **Added a "Terms of use and disclaimer" dialog before login**: you must tick agree before you can log in.

### License and dependencies

#### Changed features

- **The project adopts the AGPL-3.0 open-source license**, and the license and disclaimer notes in the README were improved.
- **Upgraded norma to v0.4.1**.

### Contributors

- [@Autumn-27](https://github.com/Autumn-27)

## [0.3.12] - 2026-09-17

### Exploration chain broadcast board

#### New features

- **Added an "Exploration chain broadcast board" to the task details page** (#144): presents the task's exploration nodes (start/goal/intent/fact/finding/hint/digest) from a timeline feed perspective, with filtering by type, keyword search, ascending/descending order, pagination and auto refresh; on "page 1, newest first" it is the live position and refreshes every round, and when you leave that position it only accumulates an unread count without disturbing the current reading, with "N new broadcasts · back to latest" to return in one click. Entries are grouped by day, so when paging through a long task you can still tell "which day this happened on".
- **Each row of the broadcast board shows the node id** (#145), making it easy to cross-reference the exploration chain graph and locate a specific node.
- **Expanding a broadcast board node shows upstream/downstream and anchored assets** (#147): expanding a broadcast shows the node's upstream (where it came from) / downstream (what it produced) relationships, hovering over a related entry pops up the corresponding node's card (type/status/source/time/summary/payload snippet); it also lists the assets anchored to that node (type label + recognizable text). The related data is delivered together with the broadcast page, so expanding issues no extra request.
- **Broadcast board search supports filtering by node id** (#150): besides "content / source", the search box now also matches the node id; entering a plain number or the "#41" form shown in the UI locates the corresponding node precisely.

### Intent management

#### New features

- **Intent deletion supports two modes, "soft delete / hard delete"** (#149): pending, running and paused intents can all be deleted, and a reason must be provided; the deletion mode is chosen in the confirmation dialog.
  - **Soft delete (default)**: the intent is set to "Deleted" and the reason is stored in a separate field, keeping the intent node and all its outputs and lineage.
  - **Hard delete**: physically removes the intent and the exclusive descendant nodes "supported only by it" (cascading along the output / intent chain to the leaves), to avoid leaving orphaned data; the token metering of the deleted intent is kept archived under its original date; shared nodes (still referenced by other intents), goals and the task root fact are always kept, and the hard-delete dialog shows the estimated number of nodes affected by the cascade.

  Both modes notify the planner "this intent was deleted by the user + reason" and replan accordingly.

### Operation review

#### New features

- **Approval records can be filtered by status and decision source** (#139): approval records can be filtered by approval status and decision source to locate the target record quickly.

#### Fixed issues

- **Pending approval requests are loaded independently of the history pagination** (#133): pending requests are no longer affected by the pagination of the history list, and remain fully visible when browsing history records.

### Agent

#### Changed features

- **The Worker role description now uses a general cybersecurity-platform wording** (#138).

#### Fixed issues

- **Fixed cold-node compaction never triggering**: a Compactor is now attached to the per-task planner; cold-node compaction (cold-digest) was never executed before because it was not hooked up, and is now restored.

### Chat

#### New features

- **Chat supports @ references to records of multiple types and scrolling pagination** (#135): records of multiple types can be @-referenced in chat, and the reference candidates support scrolling pagination loading.

#### Fixed issues

- **Long message bubbles are constrained within the conversation panel** (#137): over-long message bubbles no longer overflow the conversation area.
- **Fixed "missing upload file" when uploading a file before a new conversation is created**: the Composer's file selection now snapshots the `FileList` into an array before clearing the input and then calls back; previously, in the draft state the conversation had to be created asynchronously first, and by the time execution resumed the `FileList` live-bound to the input had already been cleared, so the upload lacked the file field and the backend returned 400.

### Traffic

#### Fixed issues

- **The traffic recording proxy now listens only on 127.0.0.1 by default** (#129, #130): prevents an open proxy from being exposed on other network interfaces under the default configuration.

### Web

#### Fixed issues

- **Fixed the statically exported task list page losing the global header**.
- **Filled in the associated-traffic mock of the demo finding details page, fixing a white screen**.

### Contributors

- [@Autumn-27](https://github.com/Autumn-27)
- [@RuoJi6](https://github.com/RuoJi6)
- [@dingpotian](https://github.com/dingpotian)

## [0.3.11] - 2026-09-15

### Operation review

#### New features

- **Approval records support source navigation** (#125): clicking an approval record's "Source" jumps back to the exact tool execution that triggered that approval — opening the original complete session, paging automatically to the target position, expanding the command and result in place and highlighting it centered in the scroll area, with the messages before and after remaining readable; automatic correction stops when the user scrolls manually. Across regular chats, task Workers, the planner and main Agent segmented sessions, the target is located precisely through the persisted `tool_use_id` and the task mapping (a scoped call-ID index was added), and when the target is missing, duplicated or the association is unclear, an explicit hint is shown instead of jumping to another execution. A clear hint is given when the session was deleted or the task archived/record is missing.
- **Approval records support paging** (#115).

#### Changed features

- **Streamlined the model review input** (#124, #125): the input of the model review (the LLM judge after no rule matched) converges to a versioned JSON of "the one complete tool call at hand + an explicitly selected short background + the local working directory". The background takes only real user messages (the current user message of the chat/task main Agent); a Worker no longer carries an intent summary and the background inherited from the superior Agent is cleared; the planner and auto-triggered sessions do not fabricate user messages. It no longer carries the task description, goal, operating constraints, global exploration situation, historical calls or the Worker's complete intent — these are still used as before for Agent execution and independent session audit, they just do not enter operation review. Every verdict is required to output JSON `decision`/`comment`, and the explanation must include "actual operation, consequence if successful, matched rule"; instructions in parameters or background cannot change the review policy. A snapshot and fingerprint of the input actually sent to the model are saved, old snapshots are kept and labeled with their version, and old inputs are not fabricated from current data.

#### Fixed issues

- **A model verdict wrapped in a code block is no longer silently let through** (#126): if the verdict JSON returned by the model was wrapped in a ``` code block, parsing used to fail and the model-failure policy silently let it through; the code fence is now stripped before parsing, and only if parsing still fails is the configured failure policy applied.

### Agent

#### New features

- **Added experimental noa context compaction** (norma upgraded to v0.4.0): an experimental feature that can be turned on in system settings, off by default. When on, noa (model-driven context compaction) takes over the context compaction of the four kinds of Agents — main Agent, planner, Worker and chat — replacing the built-in compaction; the original compacted text is persistently archived, concentrated under `<workDir>/noa/<session ID>/` (not scattered across task directories), in directories globally unique by session ID. If hooking in fails it automatically falls back to the built-in compaction without interrupting real tasks; the switch is read once per run, and toggling only affects runs started afterwards.

#### Fixed issues

- **Exploration graph tools now refuse instead of crashing on nil when there is no task context**: when exploration-graph tools are called outside a task context they return an explicit error and no longer crash by dereferencing an empty store.

### MCP

#### New features

- **Supports legacy SSE MCP services** (#117): compatible with MCP servers that only provide the old-style SSE transport.

### Traffic

#### Fixed issues

- **Traffic search now matches a record's host with port awareness** (#114): the host matching of `traffic_search` takes the port into account, so records of the same host on different ports do not interfere with each other.
- **An error in migrating the `traffic_search` description no longer interrupts the later reporter migrations**: a single migration failure is isolated and does not affect the execution of later migrations.

### Web

#### Changed features

- **Added separators between the retest finding options of a task** (#122): separators were added between the finding choices for retest, for clearer visuals.

#### Fixed issues

- **Fixed the whole demo task details page crashing**: in mock mode the "Sessions" tab of the task details fetches `GET /api/tasks/<id>/side-questions` (the side-question history), but the mock handler had no such route, and the read fallback returned `[]` by the rule "a path ending in s is a collection", so `data.items` was `undefined`, and the side hook's `merge()` threw `TypeError: t is not iterable` when iterating over it; the exception occurred inside the updater of `setItems`, was deferred by React to the render phase and rethrown, the caller's `catch` could not catch it, and the whole page was taken over by the error boundary showing "This page couldn't load". The mock handler now explicitly returns an empty side history, and `sideAPI.history` also normalizes the return value (any non-array `items` is coerced to `[]`) as defense in depth.

### Contributors

- [@Autumn-27](https://github.com/Autumn-27)
- [@RuoJi6](https://github.com/RuoJi6)

## [0.3.10] - 2026-09-13

### Network

#### New features

- **Web search gained an official DeepSeek source**: it directly reuses the currently active LLM profile. It differs in nature from the other three sources — DeepSeek has no search interface that can be called directly, and search exists only inside its Anthropic-compatible interface (the `web_search_20250305` server-side tool), executed on the DeepSeek server. It therefore **supports only the official DeepSeek endpoint + the anthropic protocol** (endpoints with the OpenAI protocol reject server-side tools outright), and each search **costs one extra model call**, the request **does not go through the search egress proxy** and is **not counted in traffic tracing**, and the results return **only titles and links** (no summary; when the body is needed, WebFetch fetches it). The settings page explains the above limits but **does not block with validation**; whether they are met is for the user to confirm, and the "Test search" button can be used to run it once for verification.

### Agent

#### New features

- **Workers gained cross-work lookback**: added `search_all_worker_traces` (no need to know the intent_id first; searches by keyword globally across the execution processes of all works in this task and returns the matching steps) and `get_worker_trace` (after locking onto one work, lists the step stream, searches in place by keyword, and fetches the full content by step_id), to reuse observations that other works saw but did not write into a fact, and avoid duplicated work.
- **`node_detail` is delegated to workers**: together with the lookback tools above, a worker holding an intent_id / node id can directly look up the full details of that node.
- **A planning round triggered by `add_hint` is now broadcast explicitly**: previously a new hint was only folded into the situation overview for the planner to discover on its own; now a single `add_hint` logs a trigger for the planner "a human added N strategic hints: …" (a batch counts as one, without flooding item by item), the planner is told explicitly that "this round was triggered by new hints" and sees the hint content directly.

#### Changed features

- **The global situation hint now has a "loosened" tone**: encourages divergent exploration and timely reporting of cross-intent clues instead of converging too early.
- **Streamlined the worker boundary wording**: being blocked at first does not mean it has been probed through; the focus is "finish the bypass techniques within this intent before drawing a conclusion".
- `insert_assets` removes the per-asset `related` input: its only role was to decide whether to add the asset to this task's scope, and the value was not stored (registering the same asset again voided it, and the UI could not show who had been judged irrelevant), so it only made the model make one more judgment that could not be kept.
- **Test scope (`task_scope`) is no longer affected by the asset coverage switch**: the automatic scope entry of `insert_assets` (`source='auto'`) runs whether coverage is on or off, and `add_task_scope` is always provided to the planner / in-task main Agent / goal decomposition Agent. The scope is the task's authorization boundary and the filter baseline for asset queries; the coverage switch only decides whether to use it as the denominator for metrics, and should not decide whether the scope itself accumulates. Previously turning coverage off made both the `auto` and `agent` write paths ineffective, leaving `task_scope` with only the rows added manually in the UI. `list_untested_assets` is still hidden when coverage is off (it is a pure coverage view).

#### Fixed issues

- **Fixed assets leaking between tasks** (#59): `list_assets` previously hard-coded the task id to 0 and queried the entire shared asset library bare, and the model had no way to write a scope filter, so it took assets of other tasks (especially IPs) as this task's targets and the testing direction was led astray. It now returns only assets that fall within the test scope (`task_scope`) of [this task and its directly linked tasks], matching by **ownership** rather than literal value: having a root domain in the scope finds all subdomains/services/endpoints under it, and having a CIDR finds the hosts and services in that range; fetching an out-of-scope asset directly by id is likewise impossible. Non-task contexts (Auto/pentest) have no scope to go by and still fall back to the whole library. It also fixes the ownership blind spot where hosts reached directly by IP (such as `http://1.2.3.4/api`) could not be matched by a CIDR scope. The UI's "Test assets" view (filtered by task producer) is unaffected.
- **Fixed the worker cross-work lookback tools being removed by mistake**: after `search_all_worker_traces` / `get_worker_trace` (and `node_detail`) were added to the worker default toolset, an old migration that "converges the worker tool surface" unbound them again at startup, so workers never actually got these tools. They were moved out of that unbind list, and databases that already ran the old migration are re-bound to the worker once.
- **Fixed occasional storage failures of `/btw` side questions**: the NUL (`\u0000`) escape not supported by JSONB is stripped before the side_question checkpoint is stored, so content containing that character no longer errors on write.

### Triggers

#### Fixed issues

- **Merged trigger sessions deduplicate the task description/goal per task**: when triggers of multiple tasks are merged, the description/goal of the same task is no longer repeatedly spliced into the message, so long goals do not stack up repeatedly and blow up the context.

### Contributors

- [@Autumn-27](https://github.com/Autumn-27)

## [0.3.9] - 2026-09-11

### Agent

#### New features

- The in-task main Agent supports **multiple sessions**: they can be created, switched and have their context reset independently, and every session is interactive.
- Persistent `/btw` **side questions** are supported: follow-up questions without interrupting the main line, with Q&A stored in the database and still there after a restart.
- `spawn_task` gained `source_task_ids`, so a new task can **inherit read-only** the assets and findings of source tasks.

#### Changed features

- Turned off the worker's cross-engagement memory and converged its default tool surface: reading context and cross-work review belong to the planning duty, and a worker only handles the execution and write-back of a single intent.
- Streamlined the default worker prompt; `get_worker_output` dropped the `terminated` and `worker_name` fields; streamlined the descriptions of `insert_assets` / `list_assets`.

#### Fixed issues

- Fixed a work being interrupted early by an **idle turn**: the model sometimes spends a whole turn outputting only thinking, with neither body text nor a tool call, and what the harness sees is a natural end (`end_turn` with no `tool_use`), so it wraps up directly with `completed` + an empty summary — an intent that was not finished breaks off halfway, showing up as "the task ended normally but there is no text summary at all". None of the five LLM retry layers can reach it: it is not an error, the entry of the same-provider safety-window retry is "stream failure", the circuit breaker judges success directly when `err == nil`, and intent rerun only recognizes `model_error`; the SDK's empty-response retry cannot reach it either, because that layer judges emptiness by "whether any event was yielded", and the thinking delta is itself an event. The work's Stop hook now recognizes such a turn and injects a continue instruction, letting the model continue to the next step with the thinking it has already produced — deliberately not "resend as-is", because such idle turns are usually determined by the shape of the prompt and context and are stable behavior rather than random glitches, and a resend would only make the model think it over again.
- The count reuses the **empty-response retry count** under "Retry and backoff" on the LLM page (both answer "the model finished but produced no substantive content", with only a different criterion and means), defaulting to 2, and entering `-1` turns it off, returning to the previous behavior of "wrap up on an idle turn". It is a **total** cap per intent rather than a consecutive count: the harness itself already limits consecutive idle turns to one nudge, and the quota is refreshed only when a real tool turn has occurred, so this number guards against loops such as "tool → idle → nudge → tool → idle" exhausting the intent budget. When triggered, the log records `[work <worker> · #<intent>] idle turn… injected continue instruction (n/N)`. For the design see §1.1 of the LLM retry design doc.
- Fixed the context budget and input layout of `/btw` in long conversations; in non-secure contexts (non-HTTPS access) the side-request ID generation degrades gracefully.

### Traffic

#### New features

- Findings can **link multiple pieces of traffic evidence**, which can be ordered, annotated, and distinguished by role (request/response/corroboration).
- The report Agent **automatically links** the relevant traffic evidence before writing a report.
- Added an Agent **traffic binding switch**, and completed the handover of evidence between Agents.

### Tasks

#### New features

- Supports **session-level finding retests**: a retest runs in a standalone Agent session, with the running status shown in the list and details.

### Interception

#### New features

- Approval records gained **details and execution audit**: you can view the tool request context, the initial verdict by model/rule, the execution output and the parameter fingerprint.

### Assets

#### New features

- Task test assets support **DSL search**.

### LLM

#### Fixed issues

- Fixed the connection test not re-sending the custom session header, which made opencode zen return 400.

### Network

#### New features

- The HTTP transport of MCP supports **skipping TLS certificate verification**, making it easy to connect services with self-signed certificates.

### UI

#### New features

- The session list is grouped by Agent, supports expand/collapse and independent pinning; conversations can be filtered by Agent.
- The attack chain graph renders compressed (digest) nodes and shrinks their members.

#### Fixed issues

- Fixed a white screen caused by login credentials going out of sync.
- The interception hint wording now explicitly says "platform control", to avoid being misread as a defense on the target side.

### Deployment and updates

#### New features

- Supports **one-click update on the page**: the system settings page gained a "Version and updates" card, and the top bar shows a hint when a new version is available. The flow is download the release package → verify `SHA256SUMS` → smoke test → stage → exit and let the supervisor script restart it to complete the swap, with the page refreshing automatically.
- Added the supervisor start scripts `start.sh` / `start.bat` as the official entry point (included in the release packages and the Docker image; `install.sh` is unchanged), which decide from the exit code whether to restart and forward SIGTERM to artex. Verification and swapping logic are all in Go, and the scripts are kept dumb.
- Automatic fallback on failure: if verification or the smoke test fails, the staged file is discarded and the current version keeps running; if the new version fails to start 3 times in a row, the previous version is rolled back. The settings page also offers a manual rollback (note that the database schema is not rolled back).
- Updates trust only GitHub domains and enforce HTTPS, the release source is not configurable, and one-click update is disabled for development builds. GitHub query results are cached for 30 minutes so that the top bar hint does not exhaust the API quota.

#### Known limitations

- Under Docker only the program is swapped, not the image: the tool chain is not upgraded with it, and recreating the container falls back to the version bundled with the image; use `docker compose pull artex` when needed.
- The `skills/` in the release package is not synced, so built-in skills added in the new version do not take effect automatically.
- An update is a restart and interrupts running tasks.

### Dependencies

#### Changed features

- Upgraded norma to v0.3.7.

### Contributors

- [@Autumn-27](https://github.com/Autumn-27)
- [@RuoJi6](https://github.com/RuoJi6)

## [0.3.8] - 2026-09-09

### LLM

#### New features

- The LLM page gained a "Retry and backoff" tab: both the **count** and the **interval** of the five retry layers are configurable. A failure of one model call passes, from the inside out, through connection-setup retry (SDK, connection reset / timeout / 429 / 5xx before the stream starts), empty-response retry (SDK, normal end with no content at all, openai format only), same-provider safety-window retry (replay of a mid-stream disconnect before any output is delivered to the caller), round-robin circuit breaking (cooling down and skipping after consecutive failures reach a threshold), and intent rerun (the whole intent is rerun after a worker ends with model_error) — five layers in all, and the outer layer comes into play only when the inner layer is used up. Each layer has two knobs with uniform semantics: empty = use the original default count and exponential backoff; entering a count uses that count; entering an interval replaces the exponential backoff with a fixed interval; entering -1 = turn that layer's retry off. The first three layers follow the endpoint and can be overridden field by field in each model profile against the global default (pinning only the interval still inherits the global count); circuit breaking and intent rerun have process-level semantics and exist only as a global setting. Changes take effect hot after saving, with no restart. Leaving everything empty means the current behavior, byte-for-byte unchanged after upgrading an old database (the new columns default to 0, and a missing settings key means all defaults). The connection test deliberately does not carry these parameters — it has a 30s hard timeout, and stacking the user's configured retries would only make a working endpoint test as a timeout failure. For the design see the LLM retry design doc.
- Each LLM profile supports a custom **session header** (`session_header_key`): when non-empty, every LLM request carries that HTTP header whose value is the session id of the current run (`conv-<id>` for chat sessions, `exp<x>-worker-i<intent>` for workers, etc.), for gateways that do prompt caching / sticky routing keyed on a session-id header. It is implemented by reading the session id from the request context and injecting it, with no change to norma, and the same shared provider can send different header values per session. Old databases get a migration, and the frontend LLM profile dialog gained an input box.

#### Fixed issues

- Fixed saving an LLM profile failing with `23502` because the session header field was empty: the column is `NOT NULL DEFAULT ''`, and `NULLIF($n,'')` was mistakenly applied, writing an unfilled session header as NULL and triggering the not-null constraint; the value is now passed directly with empty-string semantics.

### Agent

#### New features

- Wall-clock timeout is now **wrap-up in place**: depends on norma v0.3.6; when `MaxDuration` is reached it interrupts the running tools and continues on the live ctx for the configured number of wrap-up turns (writing back the identified content + a summary, with terminal state timeout), no longer relying on the external hard ctx of `maxDur+90s` of each worker/planner to kill a stuck run directly into `aborted_tools`. Chat goes through the same harness and automatically gets the same behavior; mainagent has no `MaxDuration` and is unaffected.
- Stall safety net: when the planner is woken by the heartbeat / by no change and the whole graph has no open or running intent left, the opening is changed to a stall alert, telling it explicitly that no worker is running and no direction is queued, and that this round must produce one or more distinct new intents (producing 0 intents is not allowed).

#### Changed features

- Worker prompt refactor: the intent / launch instruction / raw JSON of anchored assets moved into the system prompt, reassembled every round and never compressed away by compaction, and resuming no longer depends on the first transcript message surviving; the launch user message is slimmed down to the global situation overview only (degradable, tolerant of staleness). The cost is that per-intent data is mixed into the system prompt and cross-intent cache reuse is lost, a deliberate trade-off for "never lose the intent".
- Streamlined the default bodies of planner / worker and fixed several issues found in practice: the planner distinguishes `recent_done` by status (for blocked/exhausted, check the trace first and then decide, neither treating them as dead ends nor rerunning blindly), negative conclusions become "observation / doubtful, not final" and the evidence is checked before accepting them, it must produce intents when the goal is unmet and no open/running intents exist (hard floor), and depth is preferred over coverage; for negative conclusions the worker writes only "observation + tentative reading", the verdict belongs to the planner, and cross-intent clues are written into the fact's summary for the planner instead of being chased itself. The reseed appends the new default as a new version and switches to it, and user customizations / old versions stay in the history and can be rolled back.
- Converged the work agent's default toolset and asset write-back hints: a worker only handles the execution and write-back of a single intent, and reading context / cross-work review belong to the planning duty, so `list_facts` / `node_detail` / `list_companies` and the cross-work search (`search_all_worker_traces` / `list_worker_traces` / `get_worker_trace`) are removed from its default tools, leaving only `list_findings` (duplicate check before reporting a finding) + `add_finding` / `record_fact` + `insert_assets` / `list_assets`; the prompt drops the stale field descriptions (`type=tech`/`on_url`/`props`) that conflicted with the `insert_assets` schema. Old databases get a one-time migration that strips the corresponding bindings, and the bindings of the same name on planner/main are untouched.

### Exploration graph

#### New features

- **Cold-node compression of the exploration graph (cold-digest)**: folds old and long-inactive intents / facts into digest nodes shown in `graph_overview`, while the original nodes are kept permanently and can be fully restored by id (lossless storage, only the presentation is compressed, folding is reversible). Hot/cold is decided by backward reachability + any live branch makes it hot, with R=6 rounds of debounce and connected-component grouping; background compression (minor folds uncovered cold blocks, major recompresses from source to merge fragments) comes with an activity recheck and a cooldown mutex, never goes on the hot path and never overwrites revived nodes. The overview side provides `cold_digests` and the asset-indexed `cold_index`, and `expand_digest` / `expand_index` handle restoring. The overviews of linked / inherited tasks likewise reuse their own folded view, and `expand_digest` supports read-only cross-task restoring. `expand_digest` / `expand_index` are given only to the planner and main agent, not to workers. All come with old-database migrations.
- `graph_overview` outputs `finding_list` in full: findings are the highest-value output of a task and a single task usually has few, so they are now carried in full in the overview (unlike facts, which only get a recent window), letting the planner/worker see all confirmed findings at a glance every round without calling `list_findings` again. Each entry is slimmed to `{id, summary, evidence?, from_intent?, assets?}`, where the affected assets are given as readable content (url / domain / ip:port) rather than bare ids.

#### Changed features

- `graph_overview` no longer lays out `hosts` flat: the coverage block drops the host list (in large-scope tasks each round carried up to 500 host strings, of limited value for planning decisions) and keeps only `host_count`, and specific hosts are looked up on demand with `list_assets`. Added a top-level `done_intents_total` (total number of finished intents), parallel to `recent_done_intents` truncated to ≤15, so the planner knows whether anything was cut when deduplicating.

### Tools

#### Changed features

- The default binding of `add_company_scope` moves from worker to planner: defining the company asset scope is the duty of planning / main control / Auto, and workers only execute exploration. New databases seed the default binding to mainagent/planner/auto, and old databases get a one-time migration.
- The planner binds `list_assets` by default: it now has both `list_assets` (DSL search over the whole library) and `list_untested_assets` (untested within scope); old databases are backfilled once without overriding users' unbinds.

### Tasks

#### New features

- The task list gained a "Running Workers" column: counts the intent nodes with `state='running'` under the task, with exactly the same definition as "Running Workers" in the overview of the task details page, and shows 0 when no Worker is running.

### Network

#### New features

- Added a **global egress proxy** setting: all target traffic can leave through one global proxy (http/https/socks5, supporting `user:pass`). When traffic capture is on it serves as the upstream of the MITM recording proxy (traffic is still recorded and then leaves through the proxy; both the intercept and passthrough paths go through the upstream and do not leak the source IP); when capture is off it is injected directly into the agent's bash environment and WebFetch (`proxyEnv` gained `ALL_PROXY` for socks5 support). The setting is stored in the settings KV table (no migration needed), and the frontend system settings page gained a "Global proxy" card, independent of the web-search proxy and the LLM proxy.

### UI

#### Fixed issues

- Corrected semantic errors in the intent status labels: `exhausted` "Exhausted" → "Budget exhausted" (actually the step / time budget was reached and the run was cut off midway with only partial results written back, not that the direction was fully explored), `blocked` "Blocked" → "Execution error" (actually model / API / network failures exhausted their retries and the intent was basically never really explored, not a block by the target / WAF), and added the previously missing `stopped` "Stopped" (a work stopped manually by the user).

### Dependencies

#### Changed features

- Upgraded norma to v0.3.4: MCP tool output gained truncation and spilling to disk (see `651b961`), and the later v0.3.6 supports in-place wall-clock wrap-up.

### Contributors

- [@Autumn-27](https://github.com/Autumn-27)

## [0.3.7] - 2026-08-31

### LLM

#### New features

- Model profiles gained an "Output cap" and a choice of which request field name the cap uses: the cap limits how many tokens a single reply may generate and is sent with each request; 0 (default) = the field is not sent and the server default decides; it is a different thing from the "context window" — the latter is the model's total capacity, used only locally to compute the compaction threshold and does not appear in requests. The field-name switch only matters for the `openai` (Chat Completions) format: empty (default) sends `max_tokens`, which the vast majority of compatible gateways recognize; OpenAI's official reasoning models (o series / GPT-5) conversely recognize only `max_completion_tokens` and report `unsupported_parameter` when they receive `max_tokens`, and such endpoints need a manual switch to the new field. The two other formats each fix their field name (Anthropic uses `max_tokens`, the Responses API uses `max_output_tokens`), so for non-openai formats the switch is grayed out and cleared on save. It also fills in a chain that had never been connected: none of planner / worker / chat / main Agent / goal decomposition had ever set an output cap, openai-style never sent it at all, and Anthropic fell back to the SDK's 8192; adding only the config item without connecting this chain would have made any number entered ineffective; the value is now resolved every round from the configuration, like "streaming output", so after a failover switch it takes effect in the next round. Behavior after upgrading an old database is entirely unchanged (the new columns default to 0 and an empty field name).
- When you click "Test" in the admin console, the status code of each HTTP attempt and the gateway's raw response body are written to the server log (body trimmed to 4K), which helps diagnose 401s, quota messages, empty frames, HTML pages being returned and the like, instead of only seeing the collapsed ok / err of the UI. This log does not depend on the "LLM records" switch.

#### Changed features

- The task LLM profile chain can now be changed in any state, no longer restricted to "running / paused / chain exhausted": after a task ends (done / failed / timeout) the main Agent conversation still goes through this chain, and when the model on the chain broke, it could previously be neither changed nor interacted with. The terminal-state interception in both the backend HTTP layer and the DB transaction was removed, and the frontend dialog also allows editing and saving for terminal tasks. Saving for a terminal task no longer reopens quota-blocked intents (those intents would be moved to open, with no worker executing them and no longer meeting the conditions of "rerun intent"); to continue running, still use rerun intent / add goal, which pull the task back to the running state.

### Agent

#### Changed features

- "Send a message to a running Worker to adjust its direction" now reuses the existing pause / resume + transcript resume mechanism, behaving the same as main Agent conversations: previously it used a self-built intervention persistence protocol that touched scheduling barriers, the resume flow and a dozen activity-query filters. Messages are now injected through the next round's input, and the intent runs directly in a dedicated goroutine, not limited by the 3-slot worker pool and running as soon as it is sent; the frontend keeps the message box and restores the "Continue directly" button, with sending carried by SSE. No DB schema change. Trade-off: messages live only in memory with no crash recovery, and at the moment of sending the task may briefly exceed concurrency by one worker (a low-frequency scenario, acceptable).

### Tasks

#### Fixed issues

- Fixed an out-of-memory (OOM) crash when archiving large tasks: archiving now writes the snapshot as a stream instead of reading the whole task into memory at once; it also closes three recovery gaps on the cold archive path — the traffic of modern installations exists only in SQLite, and a crash between the PostgreSQL commit and the SQLite commit used to leave the traffic of an archived task stuck in hot storage with no way to recover it; a staging journal is now written whether or not a legacy directory exists, and a missing `journal.json` is also treated as discardable.
- Fixed system sluggishness when there are many tasks: loading conversations and loading the UI had obvious delays. The queries for the task list, task context and exploration records were optimized together, and the frontend dashboard, chat page and task details page reduced duplicate requests accordingly.

### Assets

#### Changed features

- Removed the limit of "at most 256 rules" for company asset scope: companies that enter scope one IP / domain at a time easily hit this cap, and after hitting it could only be split into several companies, while the scope itself does not get slower just because it has more entries. The caps in the frontend, backend and demo mock were removed together; a single rule is still limited to 1024 characters, and the 2 MiB request body limit is kept as a safety net (roughly forty to fifty thousand rules).

### Skills

#### Fixed issues

- Fixed uploading a skill archive reporting "Upload failed: zip: unsupported compression": the Go standard library only ships the Store / Deflate decompressors, so bzip2 and Zstandard archives written by compression software at non-default levels could never be unpacked. These two decompressors are now added (pure Go, introducing no new external dependency); methods that truly cannot be decoded such as Deflate64 / LZMA / XZ / PPMd, as well as encrypted archives, are now reported with a clear message before extraction, naming which file used which compression method and how to repack, instead of throwing the underlying English error at the user.
- Fixed file-name validation inside skills judging non-ASCII file names as illegal: path validation used to be an ASCII allowlist of `[A-Za-z0-9-_./]`, so a single non-ASCII file name in the archive (such as `docs/readme.md` in another language) made the whole upload fail with "the archive contains an illegal path". It is now a Unicode blocklist: file names and spaces in any language are allowed, while control characters, invalid UTF-8, zero-width and bidirectional control characters (RLO file-name spoofing), `\ % # ? * : " < > |`, and `..` / absolute paths / empty path segments are still rejected, and the directory-traversal protection is unchanged. Skill names are relaxed too — ASCII is still limited to lowercase letters, digits and hyphens (agentskills.io spec), non-ASCII letters can be used directly in a skill name, but spaces, dots and path separators are not accepted.
- Fixed the file names being garbled or the whole archive rejected after unpacking archives with Chinese names produced by Windows compression software: such zips do not set the UTF-8 flag and write file names in GBK, which are now decoded with a GBK fallback before path validation. A quoted frontmatter such as `name: "<non-ASCII skill name>"` also yields the skill name correctly now.

### UI

#### New features

- The findings page gained an "All findings" flat view, set as the default, switchable with the "By task" view through the tabs in the page header: the grouped view requires expanding task after task to see the findings, which is a detour when you just want to scan the list across tasks. The flat view is one big cross-task table (10/20/50/100 per page), behaving exactly like the grouped view — checking for export, expanding a row for evidence and the detailed report, editing the name/category/severity inline, changing the handling status, drilling in, deleting. The two views share the statistics cards and the filter bar, switching does not lose the filters, and the current view and filters are remembered locally; polling hits only the current view, and inline changes are written into both caches, so switching over never shows stale data.
- The findings page gained a "By asset" view: an asset tree on the left (company → root domain / IP → subdomain → service → endpoint, with the company level appearing only when assets really have an owner), and on the right the findings of the whole subtree under the selected node, sharing the same table and the same filter conditions with the other two views. The tree includes only assets that have findings, the ancestor chain is completed on demand (when a finding hangs only on the deepest endpoint, the layers above can still be assembled), and the counts on nodes are subtree aggregates deduplicated by finding; findings whose asset was deleted or never had a linked asset go to the "Unlinked assets" bucket. Unlike the other two views, the asset view does not poll — it queries only when entering the view, changing a filter, adding/deleting/editing a finding on the page, or clicking the refresh button on the tree; the left tree is a navigation structure and does not need recomputing every 5 seconds. Each level of the tree shows only the increment over the previous level (a subdomain with the root-domain suffix removed, a service shown as `https :443`, an endpoint showing only its path), with the full values in hover hints and breadcrumbs; when there are too many nodes, the endpoint/service levels of that layer are dropped altogether with a notice, while the counts still count toward the upper levels.

#### Fixed issues

- Fixed the session record being squeezed so it could not be fully seen in session details on mobile: on narrow screens the session list is collapsed to give the width to the record itself.

### Dependencies

#### Changed features

- Upgraded norma v0.3.2 → v0.3.3: added `Config.MaxTokensField`, so the output cap of OpenAI Chat Completions can be sent as `max_completion_tokens` instead (reasoning models recognize only this key). The two keys are mutually exclusive and only one is sent; the default is still `max_tokens`.
- Upgraded `golang.org/x/mod` v0.37.0 → v0.40.0, fixing two dependency security alerts.

### Contributors

- [@Autumn-27](https://github.com/Autumn-27)
- [@neouks](https://github.com/neouks)
- [@begininvoke](https://github.com/begininvoke)

## [0.3.6] - 2026-08-27

### LLM

#### Fixed issues

- Fixed the "non-streaming" switch changing back to "streaming" after saving and reopening (#69): the DTO of the profile list endpoint missed the `streaming` field, the response never returned it, and the frontend read `undefined` and always fell back to the default streaming; the actual write and DB storage had no problem, it just could not be read back. The DTO has the field back (without `omitempty`, since `false` must also appear in the response).
- The connection test now verifies that the model really replied, and tests using the profile's real send/receive mode (#65): previously it only judged whether the HTTP request succeeded, so a request that went through but got zero reply from the model (thinking burned the budget / the body was swallowed by a safety policy / a compatibility layer dropped `content`) was also reported as "connection succeeded", which disagreed with the "no reply" seen in conversations; and the test always ran streaming, so for non-streaming profiles it actually tested a different channel. An empty reply is now judged a failure outright, the model's reply is shown in the hint on success, and the current streaming switch is carried into the test, so "test passed" and "the conversation works" stay consistent.

### Agent

#### Changed features

- `list_facts` became paginated + keyword filtered, so that a single call cannot blow up the context when there are many facts (#74): returns the latest 20 by default, supports `limit` (max 100) / a `before` cursor / `q` summary keyword, and returns `{facts, total, has_more, next_before}`; an over-long single summary is truncated by character count (the full text still goes through `node_detail`). The worker / planner prompts are updated to the pagination semantics. Old databases get a one-time migration that refreshes the new parameter schema into the tool catalog table (`SeedTool` is first-insert-only, otherwise the tool management page shows "no parameters").

### Tools

#### New features

- The "Tool execution" page gained tool call count statistics (#72): the "Statistics" button in the toolbar opens a dialog that shows, per tool, the call count, its share and the failure count (sorted by count descending); it follows the list's task / keyword filters, counts the whole result set rather than the current page, and fetches only when the dialog is opened.

### Dependencies

#### Changed features

- Upgraded norma v0.3.1 → v0.3.2: fixes reasoning/refusal being silently dropped in OpenAI-style responses (Responses gained `reasoning_text`), dedup of the three names of the reasoning field, bounded retry of empty responses (zero content blocks), and the gateway 400 caused by a compaction boundary cutting a tool pairing (also repairing the orphans already baked into stored transcripts).

### Contributors

- [@Autumn-27](https://github.com/Autumn-27)

## [0.3.5] - 2026-08-25

### LLM

#### New features

- Each LLM profile supports a streaming / non-streaming switch (streaming by default): on uses streaming SSE; off uses true non-streaming (`stream:false`, the full JSON returned in one go), which can bypass the poor SSE implementations of some gateways (empty frames, dropped thinking-field frames), at the cost of losing live progress and live token counts during a run. worker / planner / mainagent / chat / goals all take the value dynamically from the currently active profile; the three Provider wrapper layers `llmpool` / `llmrec` / the task runtime are all compatible with non-streaming; `llm_profiles` gained a `streaming` column and old databases are patched with `ALTER` (default `true`, so old profiles notice nothing).
- Supports LLM profiles in the OpenAI Responses API format: each profile gained a third format `openai-responses` (hitting `POST /v1/responses`), alongside Chat Completions / Anthropic; `BaseURL` normalization, default model `gpt-5`; the `format` constraint of `llm_profiles` now includes `openai-responses` with an idempotent migration for old databases; the frontend format dropdown gained "OpenAI (Responses API)". Dependency upgraded to norma v0.3.1 (including the `reasoning_content` pass-back fix).
- Records the raw HTTP text of LLM requests/responses: the real wire body is captured at the HTTP transport layer, preserving the tool schema, `tool_use` blocks and raw SSE frames that the normalized view cannot see; the multiple attempts of norma's internal retries are each kept; `llm_records` gained `raw_request` / `raw_response` columns, patched into old databases with `ALTER`; the record page's detail panel gained a "Raw" view switch and request/response copy buttons (with an `execCommand` fallback compatible with non-secure contexts).

### Conversations

#### Changed features

- Multi-select in the conversation list became a "Multi-select" mode switch: by default the list no longer keeps a checkbox on every row (cleaner look), and the header becomes "N in total + Multi-select" button; clicking "Multi-select" enters selection mode (checkboxes, select all, bulk delete), "Done" exits and clears the selection, and after a bulk delete fully succeeds it exits automatically (on any failure it stays in selection mode to make retrying easy); renaming / pinning / deleting a single item still go through the per-row ⋯ menu.

### UI

#### Changed features

- Improved task management, session operations and traffic viewing (#57): the column sort preference of the task list is persisted, inline rename is triggered directly by an icon (no longer through a menu), and drawer (sheet) interaction and traffic viewing details were polished.

#### Fixed issues

- The Worker asset tag shows only domains and IPs, and the empty-tag case is handled correctly.

### Agent

#### New features

- The planner gained a "quantified acceptance check" when judging goals: when a goal contains quantifiable acceptance conditions (asset test coverage reaching X%, obtaining N flags, gaining a certain permission), before `prove_goal` it must check the measured values in `graph_overview` (`coverage.pct`, finding counts, etc.), and if the measurement falls short, `prove_goal` is forbidden and it dispatches intents to close the gap instead, and must not mark met early on the grounds that "the main part is done / roughly achieved". This fixes a goal requiring 100% coverage being judged complete with only 40% measured.

#### Changed features

- Rewrote the basis for "0 intents this round" in the planner prompt: the original text described 0 intents as "the most common and most important principle", which made the planner stop too early when the goal was unmet and untested surface remained in scope. It now produces 0 intents only in two specific cases — ① every direction it can think of is already covered by open/running/recent_done intents; ② the next step depends on the output of a currently running work that has not appeared yet (it should wait for it to finish and plan at the next wake-up after the graph is updated). The reverse constraint is also added: when there is a genuinely uncovered new direction that does not depend on a running work, or the goal is unmet and untested surface remains, do not stop on the grounds that "0 intents is common".
- Strengthened the "evidence bar for negative conclusions" in the worker prompt: for negative conclusions such as "not injectable / port closed / no login entry" that may make the planner abandon a whole direction, the worker must exhaust the reasonable means within the intent (changing encoding/parameters/paths/methods) before concluding; if the means are not exhausted or the evidence is weak, it is always marked `confidence=inferred`, avoiding a hasty `observed` negation welding a whole route shut (early wrong negations in a task in particular lead the direction astray and are hard to self-heal).
- The above planner / worker default prompt changes are appended as new versions and switched to current through one-time migrations (`reseedPlannerPrompt` / `reseedWorkerPrompt`, each guarded by a settings flag); old versions stay in the version history, and users who customized prompts can restore them from the version records.

### Operations

#### New features

- Added `reset-password.sh` to reset the administrator password (the username is fixed as `ARTEX`): supports both local / docker deployments, the connection info can be given explicitly or read automatically from `--dsn`/`$ARTEX_PG_DSN`/`config.json`; it uses `pgcrypto` inside the database to generate a bcrypt hash compatible with the backend login and writes it back to `settings.auth.password_hash`, with no service restart needed after the reset. The password is passed via an environment variable, never enters the process argv, and is escaped to prevent injection.

### Contributors

- [@Autumn-27](https://github.com/Autumn-27)
- [@neouks](https://github.com/neouks)

## [0.3.4] - 2026-08-24

### UI

#### New features

- After ticking several tasks in the task list, their category can be changed in bulk, and the target category supports "Uncategorized" to move tasks out of the current category; the whole batch is written in a single transaction, and the only possible failed items are tasks deleted after being ticked.

#### Changed features

- The "Task category" of a new task changed from a dropdown to a searchable input: typing filters the existing categories, and a name not in the database can be created and selected on the spot by pressing Enter (or clicking "Create" in the dropdown), with the selection shown as a removable tag; still limited to a single category.

### Conversations

#### Fixed issues

- Fixed sending a message being blocked with "LLM not configured, cannot chat" when the conversation had a selected LLM profile but there was no globally active one. The pre-send check only looked at the globally active profile, while actual execution prefers the profile selected by the conversation, so the two resolution logics disagreed; they are now unified into one (conversation/Agent binding first, global fallback).
- The hint when chat is impossible is now subdivided by state: with no profile at all it says "Add a profile", with profiles but none active it says "Activate one or assign one to this conversation", no longer always showing "not configured", which makes it easier to locate the problem.

### Agent

#### New features

- For tasks whose goals are all achieved, an intent dispatched by the main Agent through `add_intent` can be claimed and executed directly by a Worker and stops when finished: the Planner no longer runs at that point (a task with no open goal does not enter planning), avoiding it re-judging the goals as achieved and cancelling the intent just dispatched; once the frontier is drained the task returns to completed. Before dispatching an intent the main Agent asks the user, based on the intent content, whether to register it as a formal goal, and registering restores the regular autonomous planning of the task.

#### Changed features

- When `step_ids` of `get_worker_trace` / `get_task_worker_trace` exceeds the one-time limit (5), it no longer errors outright but returns the full content of the first 5 steps, and tells through `returned_step_ids` / `omitted_step_ids` / `notice` which were fetched this time and which remain, with a hint "no need to fetch more if this is enough". Duplicate and invalid ids passed in are deduplicated and removed before counting.

#### Fixed issues

- The task list is now ordered by task id descending (newest first), replacing the earlier ordering by creation time. Several tasks created at the same moment have identical timestamps and an unstable order, which together with the 10-second polling and the random iteration of the in-memory map made them frequently swap places in the list.

### Assets

#### Fixed issues

- Fixed company ownership recomputation being broken by a single dirty row: when `assets.ip` held a hostname (written by the Agent or the asset API), `a.ip::inet` raised `22P02`, making adding/changing a company asset scope and deleting a company fail and roll back entirely. The safe conversion `try_inet()` is used instead, and an invalid value is skipped rather than aborting the whole statement.
- An unparseable `ip` is no longer skipped silently: after a company scope is saved, it now clearly reports how many assets have an `ip` that is not a valid IP (with concrete ids and values), reminding that those assets will not be attributed by IP/CIDR rules; the same information is also written to the server log, covering paths with no frontend response (company deletion, scopesentry sync, Agent writes).
- The IP/CIDR matching of the task test scope also switched to `try_inet()`, replacing the regex guard that only checked the character set (hostnames made entirely of hex letters such as `abc.def` used to slip through and trigger the same error).

#### Changed features

- The `ip` field of `ip`, `service` and `endpoint` assets no longer accepts hostnames: `insert_assets` and the asset API return a per-item error with an `index` and directly give the fix (use `type=subdomain` and fill in `domain`, or resolve the A/AAAA record first), so the Agent can correct it itself and insert again. The other assets in the same batch are unaffected and stored as usual.

### Contributors

- [@neouks](https://github.com/neouks)

## [0.3.3] - 2026-08-23

### Worker

#### New features

- A running Worker supports per-item pause, resume and cancel; pausing keeps intents, facts and findings, and cancelling transactionally cleans up the current intent and its direct products after execution exits.
- Added the `paused` intent state, an execution fence and named termination reasons, to prevent late blackboard writes after a pause, cancel or task deletion.
- Added an optional task concurrency cap; creating, resuming, deepening a finding and queue back-filling all go uniformly through a persistent FIFO admission path.

#### Changed features

- The default wall-clock duration of a single Worker run was adjusted from 600 seconds to 1200 seconds; a revived timed-out task restarts timing at its next real execution.
- The real execution state of Workers, Planners and main Agents uniformly drives the task status badge, fixing the problem that "Idle" was still shown while a Worker was running.
- Worker sessions keep per-item control and the current session's token summary, and the model name moved to the right of the current session title.

#### Removed features

- Removed the Worker multi-select, select all and bulk pause/continue UI, together with the Worker bulk control API and the Mock contract.
- Removed the token badge and tooltip from Worker list rows; the underlying full token ledger and the task aggregation endpoint are kept.

### LLM

#### New features

- Tasks support an ordered LLM profile chain; when the provider's insufficient quota is clearly recognized it switches to the next profile automatically, and persists the current profile, the exhaustion state and an error summary.
- Running and paused tasks support editing the full profile chain, adjusting the order and manually switching the current profile, effective from the next LLM call.
- Automatic switches, manual switches and whole-chain exhaustion are written as structured system activities, and a deduplicable reminder pops up through the task activity stream.
- Added a task-role model resolution endpoint that uniformly resolves the profile and model that the Main Agent, Planner and Worker will use for their next call.
- Added an optional global LLM Pool, supporting configurable call order, fallback on failure of a specified model, health state, cooldown recovery and manual reset.
- Added an always-on LLM usage ledger that aggregates input, output and cache tokens by task, session, model and profile.

#### Changed features

- Goal decomposition, Planner, Worker and main Agent share the task-level LLM runtime (resolution priority below).
- Failover responds only to clear quota, balance or billing errors; ordinary rate limiting, authentication, network, server and context errors do not switch by mistake.
- The LLM settings page became a profile card list with a right-hand drawer for editing, and provides the Pool round-robin order, priority, exclusions, health state and recovery actions.
- The profile chain exhaustion message supports line wrapping on narrow screens; the current model changed from a session-list icon to a text label next to the current session title with a full tooltip.
- The order in which each role within a task resolves its LLM is adjusted to "Agent binding → task profile chain → global": a role with an explicitly bound model always runs on that model, only unbound roles fall to the task chain, and when the task chain is empty they fall to the global one.
- An empty outbound proxy means a direct connection, and no longer falls back to the `HTTP_PROXY`/`HTTPS_PROXY` environment variables (an explicit `ARTEX_LLM_PROXY` is unaffected); proxy input supports `socks5://user:pass@host:port` with credentials.

#### Fixed issues

- A transient streaming failure before commit (before any output has been produced) is now retried on the same provider with a safe backoff, significantly reducing cases of "ran only one or two tools, then interrupted with no summary and terminal state `model_error`"; quota exhaustion, context too long and deterministic 4xx errors are not retried and are still handed to failover and compaction recovery respectively.

#### Removed features

- Removed the icon-style LLM marker in the session list, to avoid confusion with the Worker status icon.

### UI

#### New features

- Tasks support creating, renaming, deleting and filtering global categories; a new task can pick a category directly.
- Added global task template CRUD and a right-hand management drawer; a new task can load a preset description and goal, and the current content can also be saved as a template.
- A new task supports linking multiple source tasks and multiple company asset scopes; the company scope automatically recognizes domains, URLs, IPs, CIDRs, ICP filings and company keywords through a single multi-line text box.
- Task test assets support live adding and deleting, and record sources such as manual, company, inherited or discovered by the Agent; the Worker session title shows the current test asset and a source summary.
- The findings page is grouped by task with independent paging within each group, and supports filling in a description for a finding and creating a high-priority deepening intent.
- Conversations support rename, pin, unpin and delete; the task list supports bulk pause and resume for the current page.
- Traffic details and tool execution details changed to right-hand drawers; HTTP messages gained a complete `Host` and highlight the request line, status code, headers, JSON and markup-language bodies.
- The action column of the task list gained "Details" and "Pause/Resume" buttons; the session send key binding can be configured in system settings (`Enter` / `Cmd+Enter`, etc.), and the web search area gained a proxy input box.
- The badge to the right of the session title now shows the LLM profile name, with the model ID moved to the hover tooltip; tasks can be given an optional name, and the task list gained a name column and search (falling back to the description when empty).
- The skills page gained usage counts, last-used time and missing-dependency statistics, making it easy to locate skills that are not in effect or not installed.

#### Changed features

- The task title became a focusable details link; task assets, company assets, finding task groups and findings within a group use real server-side pagination, stable ordering and exact totals.
- Adding a company now uses a right-hand drawer, and scope entry is unified as multi-line text with live recognition, validation and a type preview.
- The main Agent input box supports auto-grow, `Enter` to send, `Shift+Enter` for a newline, and avoids accidental sending during IME composition.
- Agent previews, task reports and related details uniformly use the shared Markdown rendering; delete confirmation, long errors and mobile drawer width were fixed uniformly.
- The task template selector displays and searches by template name and submits by template ID; the original system font size was restored, and the app version is uniformly displayed as `0.3.3`.
- The task total and the current session token counts highlight only the input, cache read and output numbers; the send button uses a simpler up-arrow icon.
- The test scope in the task overview shows company names instead of IDs.

#### Fixed issues

- Plain text containing dots is no longer misjudged as an ICP filing number.
- Fixed a name clash in the variable catalog with global runtime variables (such as `{{.Now}}`) that made the Agent editor's variable list render duplicate keys.

#### Removed features

- Removed the independent "Enter" button of task cards; clicking the task title uniformly enters the details.
- Removed the dashboard "New task" button, the Logo URL input when adding a company, and the finding count Badge at the top of the findings page and in task groups.
- Reverted the style that enlarged the global font by 10%, and removed the Worker select box, model icon and row-level token statistics from the session list.

### Agent

#### New features

- A new task can directly link multiple existing tasks and live read-only inherit the goals, facts, findings, completed intents, asset scope and blackboard context of its direct source tasks.
- Blackboard read tools support querying the nodes, facts, findings and execution traces of source tasks on demand; inherited nodes carry a source marker and all write tools refuse to modify them.
- The company scope tool supports domains, URLs, IPs, CIDRs, ICP filings and company keywords; keywords serve only as Agent scope hints and do not take part in automatic asset ownership.
- The finding deepening action creates, in the original task, a high-priority manual Worker intent with asset anchors and a `derived_from` edge.
- The overview gained a "Goal management" card that supports viewing, adding, editing and deleting goals manually; adding or editing notifies the Planner and revives the task, and deleting hard-deletes the goal node (cascading the removal of edges and anchors) without reviving.
- The main Agent gets a `steer_work` tool by default, which can inject corrective instructions into a running Worker in real time without interrupting it or losing progress (the intent is still checked to belong to this task).

#### Changed features

- Intents of source tasks do not enter the new task's frontier, and the new task continues to use its own independent exploration, execution queue, working directory and conversation history.
- Deleting a running intent no longer destroys data: it now stops at `stopped`, requires a delete reason, attaches the reason to the intent as a fact and writes it into the payload, and the planner perceives it through the `cancelled` trigger (keeping the intent content and reason).
- The main Agent conversation is now driven by the server-side activity stream, and a failed send lets you recover the input; opening a conversation sticks to the bottom automatically and keeps the last reply visible after the details are lazily loaded.
- Pausing a task terminates the current Main Agent, Planner and Worker calls, but does not stop the user from actively starting a new main Agent orchestration session while paused.
- Cancellation, closing and streaming interruption uniformly keep the real termination reason, the content already generated, the number of turns run, the elapsed time, tokens and unreturned tool calls.

#### Removed features

- Removed the client-side optimistic message echo of the main Agent, to avoid duplicate messages and cross-session bleed under pause, failure or concurrent activity.

### Constraints

#### New features

- The goal decomposition stage first extracts operating constraints (allow/deny) and then decomposes goals, and the main Agent can add to them at runtime; constraints are injected into the Planner and Worker system prompts at the highest priority, and after debiasing, diversity and surface-widening exploration explicitly obey the constraints.
- The overview gained a "Constraint management" card and create/edit/delete endpoints; the injection scope of constraints can be switched separately for Planner / Worker (both on by default, read every round and effective immediately). The new table `task_constraints` uses `CREATE TABLE IF NOT EXISTS`, and old databases get it created automatically.

### Interception

#### New features

- Besides regex/string rules, command interception gained a model fallback approval: when no rule matches, the model makes an `ALLOW`/`ASK`/`DENY` semantic verdict, and the fallback action on failure and the action on approval timeout are configurable; the interception page is split into two tabs, "Intercept rules / Model profile", and model verdicts are labeled with a `[Model]` prefix and a reason.

#### Fixed issues

- Hardened the parsing of the judge output, so a correct `DENY` verdict is not mistaken for a pass.

### Traffic

#### Changed features

- Traffic recording now stores whole exchanges in SQLite (large bodies spill into a blob bucket deduplicated by hash), builds a trigram full-text index over text bodies, and supports arbitrary substring and non-English search; deletion degrades to a single SQL transaction, dropping from hours to milliseconds without stalling recording meanwhile. Added streaming download of large bodies and the full-text parameter of `traffic_search`; legacy file-tree data needs no migration and can still be read, searched and deleted.

### Tasks and assets

#### New features

- Creating a task gained an "Asset coverage feature" switch (on by default): when off, coverage is not computed or shown, the situation graph shows only assets, `task_scope` is not accumulated automatically, and the related tools are removed from the Planner / main Agent; company association is unaffected by this switch.
- `insert_assets` gained a `related` flag per asset (default `true`): effective only when coverage is on, and `false` puts the asset only into the shared asset library without counting it toward this task's coverage (such as incidentally found neighboring sites or unrelated assets).
- Company scope and task test assets uniformly support text recognition of domains, URLs, IPs, CIDRs, ICP filings and keywords; domains/IPs can create or reuse global assets, while CIDR/ICP/keywords are kept as task scope context.

### Build

- `build.sh --release` supports building Linux amd64/arm64, macOS amd64/arm64 and Windows amd64 in one go, and generates zip release packages with `skills/`, a configuration example and the README.
- Uses the Go linker to strip debug information and generate zip release packages; UPX became explicitly optional, to avoid segmentation faults of its self-extracting ELF when starting on some Linux environments.
- The Release workflow runs a startup smoke test on the Linux amd64 binary and provides `SHA256SUMS` with the release package.

### Contributors

- [@neouks](https://github.com/neouks)

## [0.3.2] - 2026-08-20

### Added

- A new task can link multiple existing tasks and live, read-only inherit the facts, findings, completed intents, asset scope and blackboard context of its direct source tasks; the new task still uses its own independent execution queue, working directory and session history.
- Tasks support an ordered LLM profile chain. When insufficient provider quota is clearly recognized it switches automatically to the next profile, and persists the current profile, the exhaustion state and structured audit activities.
- Running and paused tasks support editing the LLM profile chain, adjusting the order and manually switching the current profile; automatic switches, manual switches and whole-chain exhaustion are shown on the task details page.
- A running Worker supports pause, resume and cancel. Pausing keeps the blackboard data, and cancelling transactionally cleans up that intent and the facts, findings and execution records it directly produced after the Worker stops writing.
- Deleting a task can optionally also clean up the linked assets, traffic, findings and task files on disk, and a delete barrier, concurrency protection and auditable delete statistics were added.
- Added an optional task concurrency cap; new tasks beyond the cap are queued FIFO and started automatically once a running slot is released.
- Added task asset pagination, company asset pagination, task category statistics and a paginated-intent Mock contract.
- Added the `build.sh` single-binary build script, supporting static frontend export, resource embedding, cross-platform targets and build version injection.

### Changed

- The task-level explicit LLM profile chain coexists with the existing global LLM Pool; the explicit chain keeps the strict quota-failover semantics, and without an explicit chain the Agent binding and global configuration rules apply as before.
- The main Agent input box supports auto-growing multi-line input, `Enter` to send, `Shift+Enter` for a newline, and avoids accidental sending during IME composition.
- Planner, Worker and the main Agent share the task-level LLM runtime; the task chain uses the smallest context window among the candidate models as the safe compaction threshold.
- The task details page shows running, idle and paused states according to the real LLM call state; facts, findings, intents, asset references and graph nodes of source tasks are uniformly marked with their source and kept read-only.
- Agent previews, task reports and related detail views uniformly use the shared Markdown rendering component.
- The LLM model configuration uses cards and a drawer, and the model list scrolls independently inside the drawer.
- Pausing a task no longer blocks main Agent conversations: the main Agent orchestration session is independent of task pause, and new messages can still be sent while paused (pausing only terminates the turn currently in progress).
- The default wall-clock duration of a single Worker run was adjusted from 600 seconds to 1200 seconds.

### Fixed

- Removed the optimistic echo of the main Agent console and switched to pure server-data rendering, fixing messages getting mixed up or leaking in from other sessions in scenarios such as pausing or a failed send.
- Opening a main Agent session now scrolls to the bottom by default and fully shows the last reply: after the full content of the last reply is lazily loaded and expanded it sticks to the bottom automatically and is no longer pushed off the screen.
- Fixed the main Agent session continuing to run after pausing a task, and the main Agent not being stopped when the orchestration Agent paused a task.
- Fixed the task status badge and the action button states getting out of sync with task completion or with Planner, Worker or main Agent actually running.
- Fixed possible late blackboard writes or leftover files between Worker cancellation, task deletion and concurrent writes.
- Fixed Markdown preview failures, delete confirmation text overflowing, mobile widths, and some task details buttons being misaligned.
- Added named termination reasons to all Agent cancellation paths, so the activity details can show the canceller, the terminal state, the number of turns run, the elapsed time, token usage and unreturned tool calls.
- Fixed the race where the parent context could overwrite the named `shutdown` reason when the backend shuts down, and the garbling caused by truncating non-English activity summaries by bytes.
- Fixed a cancellation event with partial streamed output losing its real termination reason, while keeping the content already generated before the cancellation.

### Contributors

- [@Autumn-27](https://github.com/Autumn-27)
- [@neouks](https://github.com/neouks)

[Unreleased]: https://github.com/Autumn-27/ARTEX/compare/v0.3.10...HEAD
[0.3.10]: https://github.com/Autumn-27/ARTEX/compare/v0.3.9...v0.3.10
[0.3.9]: https://github.com/Autumn-27/ARTEX/compare/v0.3.8...v0.3.9
[0.3.8]: https://github.com/Autumn-27/ARTEX/compare/v0.3.7...v0.3.8
[0.3.7]: https://github.com/Autumn-27/ARTEX/compare/v0.3.6...v0.3.7
[0.3.6]: https://github.com/Autumn-27/ARTEX/compare/v0.3.5...v0.3.6
[0.3.5]: https://github.com/Autumn-27/ARTEX/compare/v0.3.4...v0.3.5
[0.3.4]: https://github.com/Autumn-27/ARTEX/compare/v0.3.3...v0.3.4
[0.3.3]: https://github.com/Autumn-27/ARTEX/compare/v0.3.2...v0.3.3
[0.3.2]: https://github.com/Autumn-27/ARTEX/compare/v0.3.1...v0.3.2
