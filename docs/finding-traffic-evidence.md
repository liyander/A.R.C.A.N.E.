# Multi-traffic evidence for findings

The "Linked traffic" section of a finding's details supports cross-page multi-select, purposes and notes, ordering, and unbinding. The traffic page can also multi-select records and link them to an existing finding in one step. Finding evidence inherited by a task is read-only; to change it, go to the source task.

"Agent automatic traffic binding" in system settings is off by default. It is read and changed through `agent_traffic_binding` of `/api/settings`. Turning it on increases token consumption from looking up requests/responses, tool calls and prompts; the next Agent round uses the new setting. When it is off, the automatic-binding parameters and the re-binding tool are hidden, no automatic-binding guidance is injected, and automatic bindings newly submitted by already running sessions are rejected. Manual binding, traffic capture, reading saved evidence and export are unaffected.

When it is on, the default flow is "finding stored → report Agent triggered automatically → verify and bind traffic → write the report against the latest evidence version". The reporter keeps the verification commands, key output, any real traffic IDs it already has, and their purposes in `evidence`; the report Agent combines the finding details and execution records, verifies with `traffic_search` / `traffic_get`, calls `bind_finding_traffic`, and then reads the latest `version` before saving the report. When the switch is off, the report Agent gets no extra raw-traffic search/read tools and does not bind automatically; it can still read manually bound snapshots and generate reports.

Compatibility with existing callers: `traffic_refs` / `evidence_hint_id` of `report_finding` can still bind explicitly and immediately. Binding is optional: for non-HTTP findings such as TCP, or when nothing was captured or no exact record can be found, omitting references still allows normal reporting and report writing; keep other verifiable evidence such as command output and logs, and it is recommended to state why nothing was bound; no new required field is added. All submitted IDs must be valid and the bodies complete. If any one fails, the whole binding operation is rolled back; when the binding is submitted explicitly with the report, the whole report is rolled back. Appending the same snapshot again neither adds a binding nor overwrites the note.

## Agent identifiers and report versions

`report_finding` gains an optional parameter whose array order is the initial evidence order:

```json
{
  "traffic_refs": [
    {"traffic_id": "real-traffic-id", "role": "baseline", "note": "normal account request"},
    {"traffic_id": "another-real-traffic-id", "role": "proof", "note": "reproduction request"}
  ]
}
```

The purposes are `baseline` (normal control), `proof` (proof of the finding), `verification` (additional verification) and `supporting` (supporting evidence, the default). First check real records with `traffic_search` / `traffic_get`; domain and time are used only to filter candidates and never to infer which task a record belongs to.

The prompts are modeled on the [finding-reporting tool guidance of CyberStrikeAI](https://github.com/RuoJi6/CyberStrikeAI/blob/54d56774b8bd285817d16d48b70a4a5e6e0963f7/internal/app/vulnerability_tools.go), combined with this project's optional-binding convention, without introducing a mandatory "reason for no traffic" check. IDs must not be guessed, and targets should not be probed again just to obtain traffic.

The first line returned is still `finding recorded: <exploration node ID>`; a JSON then provides the standalone finding record `finding_id`, the exploration node `finding_node_id`, and the binding summary.

- `get_finding_traffic(finding_id)` uses the **standalone finding record ID** and returns the ordered list plus `version`; passing `binding_id`, `side=request|response`, `offset` and `length` reads in segments of at most 8192 bytes each.
- The `finding_id` of `update_finding_report` **continues to use the exploration node ID**. The new `evidence_version` is filled with the version actually read; if the evidence changes during generation, a write with the old version is rejected and the evidence must be read again and the report regenerated.
- When an old report call passes no version, it does not claim to cover existing traffic evidence. After a binding, note, purpose or order changes, existing reports are marked as needing an update.

With automatic binding on, `add_hint` / `add_task_hint` can save `traffic_refs` in a single hint or in each element of a batch `hints`. A Planner reporting on someone's behalf can pass `evidence_hint_id` to explicitly pick the references of the corresponding hint in this task; inherited hints cannot be referenced. The system never guesses bindings from domains, time or browsing history. A failed submission does not create a partial finding or trigger a report early.

If a finding missed binding, `bind_finding_traffic(finding_id, traffic_refs)` can be used to bind afterwards without registering it again. `list_findings` / `list_task_findings` / `node_detail` / `get_task_node_detail` return explicit `finding_id` and `finding_node_id`; the old `id` keeps its exploration-node meaning.

At startup, optional properties are added only to old tool schemas, the original default traffic-tool bindings are extended to the report Agent, and the re-binding tool is given to the report Agent by default. Custom binding lists, prompts, descriptions and enabled states are preserved. The guidance is added uniformly after the final tool assembly: the reporting role hands over the evidence it already has, and the report Agent verifies, binds and writes the report. When the platform conversation lacks a task context, it should hand over to the task Agent through a structured hint instead of reporting directly. Existing evidence should be handed over before judging a task complete; there is no forced wait when there is no traffic. A failed `report_finding` does not trigger the report Agent.

## API

Base path: `/api/exploration/findings/{finding_id}/traffic`, using the standalone finding ID. It follows the existing authentication; `context_task` checks task visibility and read-only inheritance.

| Method / relative path | Request / response |
| --- | --- |
| `GET` | Ordered summary, evidence version, and the version adopted by the report |
| `POST` | `{"traffic_refs":[...]}` appended as a whole batch |
| `PATCH /{binding_id}` | `{"version":1,"role":"proof","note":"note"}` |
| `DELETE /{binding_id}` | `{"version":1}` |
| `PUT /order` | `{"version":1,"binding_ids":["2","1"]}`, which must be the complete list |
| `GET /{binding_id}` | Snapshot metadata and a bounded body preview |
| `GET /{binding_id}/body` | `side`, `offset`, `length`; `download=1` downloads the complete original bytes |

A version/order-set conflict, or a write during archiving, returns `409`; an inherited write returns `403`; a binding that does not exist or does not belong to the finding returns `404`; traffic/attachment read and verification failures return explicit errors.

## Storage and migration

An idempotent PostgreSQL migration runs at startup: it adds `traffic_evidence_snapshots`, `finding_traffic_bindings`, and `findings.evidence_version` / `report_evidence_version` (default 0). Missing bindings are not inferred from historical text.

A snapshot stores the original traffic ID, capture time, URL, method, status, request/response headers, body length and SHA-256. Bodies are stored by hash at `<data>/evidence/blobs/<first two characters>/<hash>.bin`, independent of the purgeable `data/traffic`, and multiple findings can share a snapshot/body. Snapshots offer no content-update interface, and reads and exports fail when verification does not match.

The full body is read under the original traffic write lock, including large body blobs and old directory records. The file is first persisted and verified, then the exploration node, intent relationship, finding, snapshot and binding are written in a single PostgreSQL transaction; the planner is notified only after commit. A failure may leave unreferenced files behind, but never produces partial business records.

The PostgreSQL advisory lock `7337741004` coordinates the evidence files and SQL references; a task row lock forbids evidence changes after archiving is queued. Restore holds the evidence lock from installing the body through committing the metadata. Deleting a finding cascades to remove its bindings.

The cleaner runs hourly and reclaims only content that is unreferenced and not part of an in-progress operation, with a delay of at least 24 hours. Ordinary traffic cleanup does not touch the evidence directory. When backing up hot data, back up both PostgreSQL and `data/evidence`.

## Export and archive

Markdown contains the ordered evidence list and its version; JSON contains the metadata; CSV adds the count and binding IDs. `md-zip` keeps the finding Markdown and provides:

```text
evidence/<finding_id>/<binding_id>/
  manifest.json
  request.http
  response.http
  request.bin
  response.bin
```

Markdown references the messages through relative links. Before the download is sent, attachment copying, hash verification, compression, disk sync and CRC read verification of all ZIP entries are completed; a missing or corrupted item fails the whole download. Complete attachments keep the original binary bytes.

Archive v3 collects snapshots and bodies by the finding's binding relationships, without depending on the original traffic or domain. Hot data is cleaned only after the package is verified; shared evidence is kept. Restore first verifies and installs the bodies, then restores metadata and bindings in a transaction, and supports retrying after a failure. v1/v2 remain restorable, with missing new fields explicitly filled as 0.

## Verification and boundaries

Give each test package its own freshly created PostgreSQL test database, specified through `ARTEX_PG_DSN`, so leftover task/model fixtures do not trigger background runs. Run the full tests of the relevant packages and confirm nothing was skipped because of missing configuration:

```sh
# Before running each package, set ARTEX_PG_DSN to the corresponding separate test database; an explicitly configured failure must raise an error.
go test ./<package> -count=1
go test -race -p 1 ./evidence ./db ./agent ./server -run 'TestEvidence|TestFindingTraffic|TestFindingEvidence|TestReportFindingAtomicContract|TestTaskArchive'
```

Frontend verification includes `npx tsc --noEmit`, a Biome check of the affected files, a Webpack build and a `NEXT_EXPORT=1` static export. Use a separate cache directory so a running development service is not overwritten.

Local end-to-end acceptance uses separate ports, controlled HTTP / domain HTTPS targets and a temporary data directory, covering both binding entry points, cross-page selection, ordering/notes, error messages, inherited read-only behavior, download, and, after deleting the original traffic, export, archive, reclaiming hot bodies, restore and hash verification.

The first version uses a global evidence coordination lock; during large bulk bindings/exports or slow attachment downloads, other evidence operations may wait. Evidence cannot be fabricated when recording or the full body is missing. This feature does not change the capture switch and does not handle certificate problems when HTTPS is accessed directly by IP.
