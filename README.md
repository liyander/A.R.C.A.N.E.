<div align="center">

<img src="web/public/logo.svg" alt="A.R.C.A.N.E. logo" width="72">

# A.R.C.A.N.E.

**Automatic Reconnaissance & Critical Attack Network Engine**

An autonomous, LLM-driven penetration-testing platform for enterprise attack surfaces.
Go backend · PostgreSQL · Next.js console

</div>

---

## Contents

- [What it does](#what-it-does)
- [What's new](#whats-new)
- [Screenshots](#screenshots)
- [Quick start on Windows (one file)](#quick-start-on-windows-one-file)
- [SAST / DAST correlation](#sast--dast-correlation)
- [Security Research & Exploit Development](#security-research--exploit-development)
- [Prioritization & continuous assessment](#prioritization--continuous-assessment)
- [Token saver](#token-saver)
- [Installation](#installation) · [Updating](#updating) · [Configuration](#configuration)
- [Development](#development) · [System architecture](#system-architecture)
- [License and disclaimer](#license-and-disclaimer)

---

## What it does

A.R.C.A.N.E. runs teams of LLM agents against an authorised scope and keeps everything they learn in a graph:

- **Autonomous exploration**: a planner breaks a goal into intents, workers explore them in parallel, and a shared todolist keeps the attack chain stable across rounds.
- **Dual graph**: an exploration graph (what was tried and why) and an asset graph (domains, hosts, ports, sites, endpoints) shared across tasks.
- **Findings with evidence**: each finding carries the recorded traffic, tool output and session that proved it, plus manual or agent-driven **retests**.
- **SAST / DAST correlation**: import SARIF from any static analyser and link code flaws to the runtime findings that prove them exploitable.
- **Prioritization**: CVE matching ranked by CISA KEV and EPSS, crown-jewel-aware risk ranking over the asset graph, and snapshot diffs plus a CI gate for continuous assessment.
- **Token saver**: compresses tool output and trims replies (caveman-style) on every model call, with prompt caching intact.
- **Human in the loop**: chat with any agent, ask side questions, approve or block risky actions with intercept rules and asset blocking.
- **Traffic recording**: a built-in proxy (`:8788`) captures every request the agents make.
- **Operations**: per-model token accounting, multiple LLM providers with failover, MCP servers, skills, notifications, one-click updates.

> Use it only against systems you are authorised to test. See [License and disclaimer](#license-and-disclaimer).

---

## What's new

- **New name and identity.** The project is now **A.R.C.A.N.E.**, with a new logo and favicon.
- **Redesigned console.** IBM Plex type, a paper/ink light theme and a graphite dark theme (dark by default), one teal signal colour kept separate from severity colours, hairline borders instead of shadows, a flat sidebar and new sign-in and setup pages.
- **SAST / DAST correlation engine** with a **Code Security** page, route extraction from source, one-click verification tasks and SARIF export.
- **Security Research** and **Exploit Development** modules: analyze source and binaries for their security posture, and turn correlated evidence for an authorized task into a proof-of-concept plan.
- **Vulnerability intelligence**, **risk prioritization** and **continuous assessment** (snapshot diffs + CI gate).
- **Token saver** that cuts the tokens agents spend per call.
- **One-file Windows launcher**: `run-arcane-windows.bat` builds, provisions PostgreSQL and starts everything.
- **English throughout**: the interface, prompts, docs and comments are in English.

**Compatibility:** environment variables (`ARTEX_*`), the `artex` binary, the Go module path, the Docker image and the sign-in username `ARTEX` keep their old names, so existing deployments, scripts and data keep working.

See [CHANGELOG.md](CHANGELOG.md) for details.

---

## Screenshots

| Dashboard | Tasks |
| :---: | :---: |
| ![Dashboard](screenshots/dashboard.png) | ![Tasks](screenshots/tasks.png) |

| Task detail (sessions, exploration graph, findings, report) | Code Security (SAST / DAST) |
| :---: | :---: |
| ![Task detail](screenshots/task-detail.png) | ![Code Security](screenshots/sast.png) |

| Security Research | Exploit Development |
| :---: | :---: |
| ![Security Research](screenshots/research.png) | ![Exploit Development](screenshots/exploitdev.png) |

| Vulnerability intelligence | Risk prioritization |
| :---: | :---: |
| ![Vuln Intel](screenshots/vulnintel.png) | ![Risk](screenshots/risk.png) |

| Continuous assessment | Token saver |
| :---: | :---: |
| ![Assessments](screenshots/assessments.png) | ![Token saver](screenshots/tokensaver.png) |

| Findings | Assets |
| :---: | :---: |
| ![Findings](screenshots/findings.png) | ![Assets](screenshots/assets.png) |

| Traffic recording | Chat |
| :---: | :---: |
| ![Traffic](screenshots/traffic.png) | ![Chat](screenshots/chat.png) |

| Agents | LLM configuration |
| :---: | :---: |
| ![Agents](screenshots/agents.png) | ![LLM](screenshots/llm.png) |

| Intercept approvals | Backend logs |
| :---: | :---: |
| ![Intercept](screenshots/intercept.png) | ![Logs](screenshots/logs.png) |

---

## Quick start on Windows (one file)

1. Clone or download this repository (or place a prebuilt `artex.exe` next to the launcher).
2. Double-click **`run-arcane-windows.bat`**.

On first run it:

- builds the web console and `artex.exe` if `artex.exe` is missing (needs [Go](https://go.dev/dl/) and [Node.js](https://nodejs.org/); install with `winget install GoLang.Go` and `winget install OpenJS.NodeJS.LTS`);
- downloads a portable PostgreSQL 16 into `.arcane\` and creates a private database with a random password (skipped when `ARTEX_PG_DSN` is set, so you can use your own PostgreSQL);
- starts the console and opens <http://127.0.0.1:8787>.

Closing the window or pressing Ctrl+C stops the app and the bundled database. Extra arguments are passed through, e.g. `run-arcane-windows.bat -addr 127.0.0.1:9000`. On first visit go to `/setup` to set the operator password; the username is always `ARTEX`.

---

## SAST / DAST correlation

Bring static-analysis results into the same place as runtime findings:

1. **Import** SARIF 2.1.0 from Semgrep, CodeQL, SonarQube, Bandit or any other tool (Code Security → *Import SARIF*). CWE, severity, file, line and the source → sink trace are stored.
2. **Extract routes** from source (JavaScript/TypeScript, Python, Java/Kotlin, PHP, Go, Ruby, C#) so static findings know which endpoint and parameter they affect.
3. **Correlate**: each static finding is scored against runtime findings by vulnerability class, route and parameter, with the reasons recorded. Confirm, reject or add links by hand; a confirmed link marks the code flaw as *exploit confirmed*.
4. **Verify**: send an unproven static finding to the agents as an exploration intent, one at a time or all at once.
5. **Export** SARIF with the correlation status attached, ready for GitHub code scanning or CI gates.

Full API and scoring details: [docs/sast-dast-correlation.md](docs/sast-dast-correlation.md).

---

## Security Research & Exploit Development

Two features build on the correlation engine — from *finding* weaknesses to *assessing*
and *proving* them, for authorized engagements.

**Security Research** (sidebar → *Security Research*) analyzes a target and produces an
assessment. It scans source for memory-safety and injection weaknesses (use-after-free,
buffer overflows, format strings, command/SQL injection, …) and reverse-engineers
binaries for their hardening posture — NX/DEP, PIE/ASLR, RELRO, stack canary, FORTIFY.
Every result carries a CWE, severity, location, an exploitability note and a remediation.
Analysis is read-only; it identifies and explains weaknesses, it does not run anything.

**Exploit Development** (sidebar → *Exploit Dev*) turns correlated SAST + DAST evidence
for an **authorized task** into an exploitation plan and a proof-of-concept scaffold that
*demonstrates* impact (reproduce and observe). A plan is always anchored to an in-scope
task, lists the mitigations in play, and keeps the PoC non-destructive; running anything
goes through the intercept/approval gates. It is not a weaponized-exploit generator.

Full details: [docs/security-research-exploit-dev.md](docs/security-research-exploit-dev.md).

---

## Prioritization & continuous assessment

- **Vuln Intel** maps components to known vulnerabilities. It reads lockfiles and pinned manifests from a workspace, or takes a list by hand, matches them against imported OSV advisories, and ranks the results: anything in **CISA KEV** first, then by **EPSS** exploitation probability, then by CVSS. Each match shows its fixed version. Feeds can be fetched on the server or imported as files on an offline install.
- **Risk** ranks open findings by business impact. Mark crown-jewel assets, and each finding is scored by severity, its distance to the nearest crown jewel over the asset graph (inferred from domains, DNS records, IPs, services and URLs), and its blast radius. The path to the crown jewel is shown.
- **Assessments** captures snapshots of a task's open findings and diffs them into new / fixed / still open. Findings are matched across runs, so a re-test lines up with the original. A **CI gate** endpoint takes SARIF from your pipeline and returns pass/fail by policy: severity threshold, exploit-confirmed only, new since a baseline.

Details: [docs/prioritization-and-continuous-assessment.md](docs/prioritization-and-continuous-assessment.md).

---

## Token saver

Agents re-send their whole history every turn, so long tool output is paid for again and again. The token saver (System → LLM → *Token saver*) compresses tool results before each call: colour codes are stripped, repeated lines folded, and long output clipped to its head and tail. An optional style directive inspired by [caveman](https://github.com/JuliusBrussee/caveman) also trims replies, at `lite` or `full` strength, without altering commands, paths or code. The transforms are deterministic, so prompt caching keeps hitting. Savings are shown live.

Details: [docs/token-saver.md](docs/token-saver.md).

---

## Asset sync (ScopeSentry)

Assets can be synced directly from [ScopeSentry](https://github.com/Autumn-27/ScopeSentry), saving duplicate collection:

- On the "**Asset sync**" page, fill in the ScopeSentry address and API key to connect the data source;
- Choose the targets and asset types to sync by **project** or **task** (domain / subdomain / IP / port / site / endpoint…);
- Import in one click and merge by company asset scope, going straight into the asset graph for the agents to explore.

---

## Installation

> On Windows, the [one-file launcher](#quick-start-on-windows-one-file) is the easiest route. Otherwise A.R.C.A.N.E. requires a **PostgreSQL** database; exploration requires a configured **LLM** (`ANTHROPIC_API_KEY` or `OPENAI_API_KEY`, which can also be set in the UI).

### Option 1: one-click install script (recommended)

```bash
git clone https://github.com/liyander/ARTEX.git
cd ARTEX
./install.sh
```

The script will: detect / install Docker automatically → let you choose **① all Docker** or **② local build and run**:

- **① All Docker**: enter a Postgres password (press Enter for a random one) → writes `.env` automatically → `docker compose up -d`.
- **② Local run**: choose the database (connect to an existing one / start one with Docker) → generates `config.json` → builds the embedded single binary with `go` → starts it.

When it is installed, open **<http://localhost:8787>** (on first visit go to `/setup` to set the administrator password).

### Option 2: Docker Compose (manual)

```bash
git clone https://github.com/liyander/ARTEX.git
cd ARTEX
cp .env.example .env          # fill in POSTGRES_PASSWORD, optionally ANTHROPIC_API_KEY
docker compose up -d          # pulls the mianhuatang11/artex image + postgres
# → http://localhost:8787
```

> The original image source `autumn27/artex` has been removed from Docker Hub, and the image is now self-maintained by this repository as **`mianhuatang11/artex`**.  
> When the image source is unavailable (or you want to change the code yourself), build locally from pure source: `docker compose build && docker compose up -d`.  
> The Dockerfile is a multi-stage build (static frontend export → static Go build → runtime image) and by default uses dependency mirrors friendly to mainland China; override them with `--build-arg GOPROXY=... / --build-arg NPM_REGISTRY=...`. The official image supports `linux/amd64` and `linux/arm64`, and Docker picks the matching architecture automatically; to pin a version set `ARTEX_TAG=v0.3.19` in `.env`.

The image already contains common tools (ripgrep/curl/vim/npm/nmap…); `./skills` and `./data` are persisted through bind mounts.

For a remote MCP you can choose `http` (Streamable HTTP) or `sse` (legacy SSE) in system settings.  
Legacy SSE services usually establish the event stream with `GET /sse`, then receive JSON-RPC requests through the  
`/message?sessionId=...` returned by the service; when configuring, set the URL to `/sse` and fill in the request header as  
`Authorization=Bearer <token>`.

### Option 3: download the pre-built binary (Releases)

Download the zip for your platform from this repository's [Releases](https://github.com/mhtsec/ARTEX/releases); after extracting you get `artex` + `start.sh` (`start.bat` on Windows) + `skills/` + `config.example.json`:

```bash
cp config.example.json config.json   # fill in the database connection
./start.sh                           # → http://localhost:8787
```

> Start it with `start.sh` / `start.bat` rather than running `./artex` directly. It is a supervisor script: after the program exits it decides from the exit code whether to start it again, and **the [one-click update](#option-1-one-click-update-on-the-page-recommended) on the page relies on it to complete the swap**. When running `./artex` directly, it will not be restarted after the update.  
> Persistent background run: `nohup ./start.sh >artex.log 2>&1 &`.

### Option 4: build the single binary from source

```bash
# 1) static frontend export
cd web && npm ci && npm run build:static && cd ..
# 2) copy into the embed directory
cp -r web/out server/webui/dist
# 3) build (the frontend is embedded only with -tags embedui)
CGO_ENABLED=0 go build -tags embedui -o artex ./cmd/artex
./start.sh
```

### Option 5: build cross-platform Release archives

`build.sh` first builds and embeds the frontend, then strips debug information with the Go linker and compresses the release files into zip archives. In Release mode it produces zip packages for Linux amd64/arm64, macOS amd64/arm64 and Windows amd64 by default:

```bash
./build.sh --release
# output: dist/artex-0.3.3-*.zip
```

UPX self-extracting binaries may be incompatible with some Linux kernels, virtualization environments or security policies, so they are not enabled by default. Use `ARTEX_TARGETS` to customize the targets; when you have confirmed the target environment is compatible, pass `--upx` explicitly to shrink the binary further:

```bash
ARTEX_TARGETS=linux/amd64,windows/amd64 ./build.sh --release
./build.sh --target linux/amd64 --upx
```

Docker images are published with the Release, using the same Linux binaries, start scripts and skills verified by `SHA256SUMS`; the two architectures each complete the PostgreSQL, login and configuration persistence, embedded web page, Chromium, and stop/restart checks on native runners, and the version tag is merged only after they pass. `latest` points only to the current stable Release, and re-publishing an old version does not roll it back.

Maintainers must configure the variable `DOCKERHUB_IMAGE=mianhuatang11/artex` and the encrypted secrets `DOCKERHUB_USERNAME` and `DOCKERHUB_TOKEN` in the repository Actions. Pushing a version tag normally publishes automatically; to re-publish only the Docker image, run `docker-release` manually in Actions and fill in an existing Release tag. If either architecture fails to build or verify, `latest` is not updated; fix it according to the logs and rerun.

When building locally from source you can write the version with `--build-arg ARTEX_BUILD_VERSION=v0.3.16`; the default is `dev`. The Playwright tool version is pinned in the Dockerfile, and browsers are downloaded from the official CDN by default; to use a mirror specify `--build-arg PLAYWRIGHT_DOWNLOAD_HOST=...`. To troubleshoot an image run `python3 scripts/smoke-docker.py <image> <version>`; the check uses only a temporary database and an internal network, and does not read the local `.env` or connect to real targets.

---

## Updating

> An upgrade swaps only the program and leaves data alone: the Postgres data volume `pgdata`, `./data` (jwt.key / SQLite etc.) and `./skills` are all kept. **Database migrations need no manual step** — `artex` idempotently reruns `schema.sql` on every start (including `ADD COLUMN` / `CREATE INDEX IF NOT EXISTS`), i.e. "restart = migrate". It is still recommended to back up `./data` and the database before upgrading.

### Option 1: one-click update on the page (recommended)

On the **System settings** page (sidebar "System settings" → `/system/settings`), the **Version and updates** card lets you check for and install new versions directly, without logging in to the server.

After clicking "Update": download the release package for the current platform → compare it with the Release's `SHA256SUMS` → smoke-test the new binary with `-h` → stage it as `artex.new` → the program exits, and `start.sh` / `start.bat` starts it again and completes the swap. The page waits until the new version is online and then refreshes automatically.

- **A failure never leaves a broken program**: if verification or the smoke test fails, the staged file is discarded and the current version keeps running; if the new version fails to start 3 times in a row after the swap, it rolls back to `artex.old` automatically (the failed one is kept as `artex.failed` for troubleshooting).
- **You can roll back at any time**: the previous version is kept as `artex.old`, and the card has "Roll back to previous version". Note that the database schema is not rolled back.
- **An update interrupts running tasks** — an update is a restart, so do it when idle.
- **Development builds get no updates**: it is disabled when the version is `dev` or a `git describe` with a suffix, to avoid an official release overwriting the binary being debugged locally.
- **Under Docker only the program is swapped, not the image**: tool chains such as playwright / nmap inside the image are not upgraded with it, and after `docker compose up -d` recreates the container it falls back to the version bundled with the image. To upgrade the image as well, still use `docker compose pull artex && docker compose up -d artex`.
- When accessing GitHub requires a proxy, configure the **global proxy** on the same page and the update chain will use it. Updates are downloaded only from GitHub domains and HTTPS is enforced.

### Option 2: one-click update script

```bash
cd ARTEX
./update.sh
```

The script first optionally runs `git pull` to fetch the latest code, then lets you choose **① Docker update** or **② local build update** (the counterpart of `install.sh`):

- **① Docker**: you can specify the target image tag (press Enter to keep `ARTEX_TAG` from `.env`, defaulting to `latest`) → `docker compose pull` → `docker compose up -d` (restarting on a new image migrates automatically).
- **② Local**: rebuild the static frontend output → recompile `./artex` (restart the process afterwards for it to take effect).

### Option 3: Docker Compose (manual)

```bash
cd ARTEX
git pull                       # update compose / scripts (optional)
# pin a version: set ARTEX_TAG=v0.3.19 in .env; if unset, latest is used
docker compose pull artex
docker compose up -d artex     # restart on the new image → the schema migrates automatically
docker image prune -f          # clean up old images (optional)
```

### Option 4: pre-built binary (Releases)

Download the new version zip from [Releases](https://github.com/mhtsec/ARTEX/releases), stop the old process, overwrite `artex` and `skills/` (keeping your `config.json` and `data/`), and restart:

```bash
cp -r <extracted-dir>/skills ./ && cp <extracted-dir>/artex ./
./start.sh
```

### Option 5: build from source

```bash
git pull
cd web && npm ci && npm run build:static && cd ..
cp -r web/out server/webui/dist
CGO_ENABLED=0 go build -tags embedui -o artex ./cmd/artex
# restart ./start.sh
```

---

## Configuration

**Database** (`config.json`, or override with the environment variable `ARTEX_PG_DSN`):

```json
{
  "database": {
    "host": "127.0.0.1", "port": 5432,
    "user": "artex", "password": "yourpass",
    "dbname": "artex", "sslmode": "disable"
  }
}
```

**LLM**: `export ANTHROPIC_API_KEY=sk-...` (or `OPENAI_API_KEY`); it can also be filled in on the "LLM configuration" page of the UI.  
Optional: `ARTEX_LLM_PROVIDER` / `ARTEX_LLM_MODEL` / `ARTEX_LLM_BASE_URL` / `ARTEX_LLM_PROXY`.

**Concurrency**: the number of work agents per task is configured in "System settings" (default 3).

**Common flags**: `./start.sh -addr 127.0.0.1:8787 -proxy 127.0.0.1:8788` (`-addr` frontend+API, `-proxy` traffic recording proxy). The start script passes the arguments through to `artex` as-is.

### Authentication and access control

- The admin port is for local access only by default: the single binary listens on `127.0.0.1:8787` by default, and Docker Compose also publishes the port only on that address of the host. For remote access use an SSH tunnel, a VPN, or a controlled HTTPS reverse proxy; existing deployments must update the Compose port mapping accordingly.
- After upgrading to v0.3.17 you need to log in again. After changing the password or using the password reset script, all old login credentials become invalid, and activity streams that are already open are disconnected. A cross-instance or script reset takes effect at the next verification of the activity stream (about 2 seconds).
- Authentication requests are limited to 10 per minute per direct source and 60 per minute per service instance, with at most 4 password-handling requests at the same time. The authentication body is limited to 4 KiB and must be read within 5 seconds; on timeout the connection is closed and the quota released. Exceeding a limit returns `429` and `Retry-After`. Client-supplied forwarding address headers are not trusted by default; users behind a reverse proxy share the proxy source's limit.
- An account is locked for 15 minutes after 5 cumulative failures within 15 minutes. The state is kept in PostgreSQL, so a restart or switching service instances cannot clear the lock; a successful login or a password change through a logged-in session resets the failure count. When an account is locked you can wait for it to expire, or have the host administrator recover it with `reset-password.sh`.
- Authentication audit is written to both the service log and PostgreSQL's `auth_audit_log`, recording initialization, login success/failure, rate limiting, lockout, password changes and script resets. Only the time, action, result, a fixed reason code and the source address are stored — never passwords, password hashes, tokens, request bodies or arbitrary usernames. Repeated rate-limit events are merged per window; history is cleaned periodically as records are written, keeping about 90 days and at most about 100,000 entries. Audit data should be accessible to administrators only.

### Reverse proxy deployment (HTTPS / only open 443)

The frontend and the API/SSE are both served by the same backend port (default `:8787`), and the live activity stream uses a **same-origin** address by default, so **there is no need to configure `NEXT_PUBLIC_SSE_BASE`**: open only 443 to the public and keep 8787 on the internal network.

SSE is a long-lived connection with continuous pushing, so the reverse proxy **must disable buffering**, otherwise the browser connects but receives no events (the activity stream keeps spinning). Nginx example:

```nginx
server {
    listen 443 ssl;
    server_name your.domain.com;
    # ssl_certificate / ssl_certificate_key ...

    location / {
        proxy_pass http://127.0.0.1:8787;
        proxy_set_header Host $host;
        proxy_set_header X-Forwarded-Proto $scheme;

        # key SSE settings: disable buffering, long timeout, HTTP/1.1
        proxy_buffering off;
        proxy_cache off;
        proxy_read_timeout 3600s;
        proxy_http_version 1.1;
        proxy_set_header Connection "";
    }
}
```

> Only when SSE needs to go through a different origin from the page (such as a separate subdomain) should you set `NEXT_PUBLIC_SSE_BASE` at **build time** (the variable is baked into the static bundle at `next build`, and setting it later when the container runs has no effect).

---

## Development

### Manual finding retest

The "Retest" tab of the task details lets you select this task's findings page by page, view the conclusions and evidence of earlier retests, and start a retest manually. After starting, the current tab is kept and shows a spinner icon and "Retesting"; once a fix is confirmed, the finding status is updated accordingly.

Click "Retest" in the action area of each row of the finding list, or "Start retest" in the "Finding retest" area of the finding details, fill in the optional fixed version, test conditions or restrictions, and the system creates a standalone retest Agent session and keeps the current page after starting. The flat, grouped-by-task and asset views of the list all support this entry; while a retest is running it shows a spinner icon and "Retesting", click it to enter the corresponding session when needed, and it returns to "Retest" afterwards. A retest does not require restarting the original scan task; the conclusion is one of "Still reproducible", "Fixed" and "Cannot confirm", and each time's conclusion, evidence and session link are saved in the finding details.

On its first start the new backend presets an editable "Finding retest" (`retester`) Agent, whose prompt, LLM, run budget and tools can be configured in Agent management. It uses its bound LLM by default, and the globally active configuration if none is bound. When a retest session completes successfully with the conclusion "Fixed", the system changes the finding's handling status to "Fixed" automatically; while running, or on failure, stop or any other conclusion, the original status is kept. The original evidence and report are always kept. You can also pick "Fixed" manually in the status dropdown. When the same finding is already being retested, the existing session is reused, and after a stop, a failure or a service restart a retest can be started again.

In this version the history is viewed through the finding details and sessions; it is not yet included in finding report exports or task archive packages, and traffic packets are not linked automatically. Demo mode only generates clearly labeled mock records and does not request real targets.

### Local run and tests

```bash
./dev.sh    # backend (:8787) + traffic proxy (:8788) + frontend next dev (:5173) → http://localhost:5173
```

- Backend: `go run ./cmd/artex` (without `-tags embedui` the frontend is not embedded)
- Frontend: `cd web && npm run dev` (`/api` is reverse-proxied to the backend, with hot reload)
- Tests: `go test ./...`
- Web checks: `cd web && npx tsc --noEmit && npx biome check src`
- Design system: tokens (colours, radii, shadows, fonts) live in `web/src/app/globals.css`; the logo is `web/src/components/arcane-logo.tsx` (`web/public/logo.svg` for static use). Keep teal for interactive state only and use the severity colours for findings.
- Mock preview (no backend): `cd web && NEXT_PUBLIC_MOCK=1 npm run dev`
- Redeploying the online demo (Cloudflare Pages, static export + mock data):
  ```bash
  cd web && NEXT_PUBLIC_MOCK=1 npm run build:static
  CLOUDFLARE_API_TOKEN=<token> npx wrangler pages deploy out --project-name=artex-demo --branch=main
  ```

---

## System architecture

A.R.C.A.N.E. is an **LLM multi-agent driven autonomous penetration system**: a Go monolithic backend (with the Next.js frontend embedded) + PostgreSQL, with agent capabilities provided by the [`norma`](https://github.com/Autumn-27/norma) SDK (`agentcore` / `tool` / `permission` / `harness` / `memory` / `transcript`). Its core is the **dual-graph architecture**, plus two autonomy mechanisms around it: **process-level information exchange between workers** and **a multi-round shared planner todolist that keeps the attack chain stable**.

### Overall layering

```mermaid
flowchart TB
  subgraph FE["Frontend Next.js (embedded in the single binary via go:embed)"]
    UI["Dashboard · Tasks · Assets · Coverage graph · Traffic · Workspace · System settings"]
  end
  subgraph SRV["server (Go net/http)"]
    API["REST /api/* JWT auth SSE"]
    ENG["engine scheduling loop"]
    MGR["Manager task/engine/store lifecycle"]
  end
  subgraph AG["agent (norma SDK)"]
    GO["goals goal decomposition + scope extraction"]
    PL["planner (the only intent generator)"]
    WK["worker executors ×N"]
    MA["mainagent human in the loop"]
  end
  subgraph DB["PostgreSQL"]
    AGRAPH["Asset graph assets / companies / task_scope"]
    EGRAPH["Exploration graph exploration_nodes / anchors / activity"]
  end
  subgraph SUB["Supporting subsystems"]
    PROXY["Traffic recording proxy MITM + CA tracing"]
    GUARD["guard / intercept tool approval gate"]
    ENR["enrich async DNS / HTTP enrichment"]
    EXT["MCP · skills · memory · report"]
  end

  UI -->|HTTP| API
  API --> MGR --> ENG
  ENG --> PL
  ENG --> WK
  API --> MA
  API --> GO
  PL --> DB
  WK --> DB
  MA --> DB
  GO --> DB
  WK -->|"Bash / HTTP fully traced"| PROXY
  WK --> GUARD
  WK --> ENR
  PL -.-> EXT
  WK -.-> EXT
  MA -.-> EXT
```


| Layer | Responsibility |
| --- | --- |
| **Frontend** | Next.js static export embedded into the single binary via `go:embed`; visualizes tasks/assets/exploration chains/coverage graph, and human-in-the-loop chat |
| **server** | `net/http` routing + JWT auth + SSE; `Manager` hosts the lifecycle of tasks, engines and the DB store |
| **engine** | One `plannerLoop` + N worker goroutines per task; intent claiming, timeout/pause/drain |
| **agent** | goals / planner / worker / mainagent; `ToolSet` exposes the dual graph as LLM tools |
| **db** | The Postgres persistence of the dual graph (pgx); the schema is created idempotently on every start through `go:embed` |
| **Supporting** | Recording MITM proxy, approval gate, async enrichment, MCP/skills/memory/reports |

### Dual-graph architecture: exploration graph + asset graph

The system splits "**what the target is**" and "**how far it has been tested**" into two independent graphs that are connected through anchors:

- **Asset graph (globally shared)**: the single source of truth for assets across tasks. Nodes are `root_domain / subdomain / ip / service / app / endpoint`, owned by companies; the parent-child relationships domain→subdomain→service→endpoint and the dedup keys are all computed by the program, and the agent only submits raw information.
- **Exploration graph (independent per task)**: the "thinking and progress" of one task. Nodes are `goal / intent / fact / finding / hint`, connected by edges such as `spawns / derived_from / yields / proves` into a **lineage chain**, answering "which direction was derived from which facts, and what it produced".
- **The two graphs are connected through anchors**: `exploration_anchors(node_id, asset_id)` anchors intents/facts/findings to concrete assets — so you can see from an "exploration direction" which assets it hit, and from "an asset" look back at which intents tested it in this task and which facts came out. This also supports **asset test coverage** and the **asset coverage graph** (in-scope assets + tested highlighting).

```mermaid
flowchart LR
  subgraph EG["Exploration graph (independent per task · progress chain)"]
    direction TB
    G["goal"]
    I1["intent A"]
    F1["fact"]
    I2["intent B"]
    FD["finding"]
    G -->|spawns| I1
    I1 -->|yields| F1
    F1 -->|derived_from| I2
    I2 -->|proves| FD
  end
  subgraph AG["Asset graph (globally shared · source of truth)"]
    direction TB
    RD["root_domain"]
    SD["subdomain"]
    SV["service"]
    EP["endpoint"]
    RD --> SD --> SV --> EP
  end
  I1 -. anchor .-> SD
  F1 -. anchor .-> SV
  I2 -. anchor .-> EP
  FD -. anchor .-> EP
```

> Division of labor: the **planner** reads the exploration graph situation, judges goals, and dispatches **intents** into the frontier only when there is an uncovered new direction; a **worker** claims **one intent**, executes it with real tools, writes the new assets/facts/findings back to both graphs, and then stops. The asset graph is shared fact, and the exploration graph is each task's progress chain.

### Engine and intent lifecycle (one closed exploration loop)

The engine is an **event-driven** closed loop: as soon as the graph changes the planner is woken, the planner dispatches intents, workers claim intents, execute and write back, and the write-back triggers the next round — until the goal is proven (`prove_goal`).

```mermaid
sequenceDiagram
  autonumber
  participant EV as graph change debounce
  participant P as planner
  participant FR as frontier intent queue
  participant W as worker
  participant PX as recording proxy
  participant DB as dual graph + activity

  EV-->>P: wake up
  P->>DB: read the situation (graph_overview prefetch + coverage/scope)
  P->>FR: dispatch 0..N intents (with asset_ids)
  Note over P,FR: most wake-ups dispatch 0 — with no new direction it just ends
  W->>FR: claimNext claims one intent
  W->>DB: fetch the raw assets of the intent's asset_ids as initial information
  W->>PX: real tool execution (Kali / Bash / HTTP)
  PX-->>W: response (fully traced + CA verification)
  W->>DB: write back fact / asset / finding + per-step activity
  DB-->>EV: graph change
  EV-->>P: wake up again (closed loop)
```

### Process-level information exchange between workers

In a deep exploration, many valuable observations (an error, a response, a hidden parameter) occur during one worker's **execution process** without necessarily being written as a formal fact. To avoid duplicated work and let workers along the chain stand on each other's shoulders, workers can **search across the processes of other works**:

- `search_all_worker_traces(q)`: search by keyword in the **execution processes of the other works in this task** (automatically excluding the steps of its own intent), with hits carrying `intent_id`;
- `list_worker_traces` / `get_worker_trace(intent_id, step_ids=[…])`: first see which works have run, then fetch the full content of a few specific steps of a work for detailed exchange.

This way, even when the exploration graph has no corresponding fact yet, later workers can reuse observations made during others' processes — **information flows between workers at the granularity of "execution process"**, while the boundary stays unchanged (each worker still does only the one intent it claimed).

```mermaid
flowchart LR
  WA["worker A (intent #12)"] -->|"each step's activity"| ACT[("Exploration graph · activity process store")]
  WB["worker B (intent #34)"] -->|"each step's activity"| ACT
  WC["worker C (intent #56)"] ==>|"1) search_all_worker_traces(q)"| ACT
  ACT ==>|"2) hit steps of A/B (excluding its own)"| WC
  WC ==>|"3) get_worker_trace(id, step_ids)"| ACT
  ACT ==>|"4) return the full process content"| WC
```

### Multi-round shared planner todolist → a stable attack chain

A real attack chain is often a **multi-step sequence with dependencies** (for example: find an injection point → obtain credentials → move laterally → escalate privileges), and dispatching these in parallel in one go only creates chaos. The planner therefore holds a **planning todolist that is kept per task and shared across wake-ups**:

- The planner is event-driven — woken whenever the graph changes — but **every wake-up is a brand-new session**; the shared todolist lets it **record a serial exploitation chain once** and then **dispatch intents step by step by dependency** over later rounds, instead of expanding the whole chain up front in one round;
- Each round it dispatches intents only for the next step whose "prerequisite steps are done and whose dependent facts already exist", and updates the list as progress is made (marking steps already satisfied by facts as done).

```mermaid
flowchart TB
  subgraph TODO["Shared todolist (kept per task · persists across wake-ups)"]
    direction LR
    T1["1 injection point [done]"]
    T2["2 get credentials [in progress]"]
    T3["3 lateral movement [waiting on prerequisite]"]
    T4["4 privilege escalation [waiting on prerequisite]"]
    T1 -.prerequisite met.-> T2 -.-> T3 -.-> T4
  end
  R1["Round 1 wake-up dispatch intent ①"] --> T1
  R2["Round 2 (① produced a fact) dispatch intent ②"] --> T2
  R3["Round 3 (② produced a fact) dispatch intent ③"] --> T3
```

So in an environment of "event-driven + stateless sessions", the attack chain still **advances steadily, without repetition and without being out of order** — this is the key to A.R.C.A.N.E. being able to complete multi-step exploitation chains on its own.

---

## Contributing

- Bug reports and feature suggestions: open an issue on this repository.
- Code contributions: pull requests are welcome. Run `go test ./...`, and in `web/` run `npx tsc --noEmit` and `npx biome check src` before submitting.

---

## Credits

A.R.C.A.N.E. is based on ARTEX by [Autumn-27](https://github.com/Autumn-27/ARTEX), later maintained by [@mhtsec](https://github.com/mhtsec/ARTEX), and is distributed under the same AGPL-3.0 license. Agent capabilities come from the [`norma`](https://github.com/Autumn-27/norma) SDK.

## References

https://github.com/oritera/Cairn


## License and disclaimer

### Open-source license

This project is licensed under the **GNU Affero General Public License v3.0 (AGPL-3.0)**; see the [LICENSE](LICENSE) file in the repository root for the full terms.

This means anyone may freely use, modify and distribute this project, but **derivative works must also be open-sourced under AGPL-3.0**; in particular, **if you modify this project and provide it to users over a network (for example by deploying it as an online service), you must also make the corresponding complete source code available to those users**.

> ⚠️ **Important notice**: the open-source license itself does not restrict what the software is used for. The "Usage restrictions" and "Disclaimer" below are additional agreements and solemn statements from the author to users, and must be followed.

**A.R.C.A.N.E. is for personal study, code research and local technical verification only, and must not be used to launch actual tests against any online system or website.**

### Permitted use

- It may only be used to **read, study and research the source code of this project**, and to perform technical principle verification in a **local isolated environment**;
- It is suitable for non-offensive purposes such as personal study, academic research and code review.

### Prohibited

- It is **strictly forbidden to use this tool to scan, probe, exploit or attack any website, online service or networked system** (whether or not authorization has been obtained, and whether or not the asset is your own);
- It is strictly forbidden to use this tool for any actual penetration testing, attack-defense exercise or production environment;
- It is strictly forbidden to use this tool for illegal intrusion, data theft, extortion, denial of service, or any destructive or criminal activity;
- It is strictly forbidden to use this tool for any conduct that violates the laws and regulations of your country/region.

### Compliance responsibility

Users must comply with all laws and regulations on cybersecurity, data protection and computer crime of their own country/region (in mainland China including but not limited to the Cybersecurity Law, the Data Security Law, the Personal Information Protection Law and the relevant judicial interpretations). **All legal liability and consequences arising from the use of this tool are borne by the user.**

### Disclaimer

This project is provided "AS IS", without any express or implied warranty. The author and contributors are not liable for any direct or indirect loss, data loss, system damage or legal dispute caused by the use of this tool (whether or not used properly). **By downloading, installing or using this project, you acknowledge that you have read, understood and agreed to all of the above terms.**
