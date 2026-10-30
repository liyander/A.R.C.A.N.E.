---
name: api-recon
description: Use this skill when collecting the API endpoints of a website.
---

# API Recon (frontend endpoint reconnaissance)

With **authorization** in place, discover as completely as possible: the **backend APIs** (paths, methods, parameters, response bodies), the **frontend routes**, and the **UI trigger points** (tabs, dialogs, table actions, etc.).

---

## Boundaries and prohibitions

Must-read for Agents — a violation means going out of scope.

This skill **only does API / parameter-surface reconnaissance**; it is not a vulnerability-hunting or exploitation stage.

### Task boundaries

| Scope | Allowed | Forbidden |
|---|---|---|
| **Target** | Enumerate path, method, parameters, routes, UI trigger points | SQLi/XSS/authorization bypass/brute force/fuzzing for vulnerabilities, packet-tampering attacks, destructive operations |
| **Authentication** | Hook + stub/mock to get past the **client-side** login gate | Asking the user for or guessing accounts and passwords; submitting a real login form |
| **Runtime** | Hook endpoints without credentials and use mock responses to let the SPA enter the post-login shell | Flows that depend on a real backend session to continue |

### Dynamic analysis without credentials (the default for Phase 3)

1. Through `preload.js` / `runtime_harvest.js`, **intercept and stub** bootstrap endpoints such as login, permissions and menus;
2. For business query endpoints, return a mock body that has **the right structure, a successful business code, and possibly empty data**;
3. Let the frontend still render post-login pages in an environment with no backend or with 401 responses, so that more XHR/fetch/WebSocket requests are triggered;
4. **Empty data, blank tables and placeholder UI are all expected** — do not switch to a real login or vulnerability testing because of them.

**In one sentence**: use mocks to prop up frontend routes and component mounting, and **record only outbound requests**; what the backend returns does not matter, what matters is **which other endpoints** the frontend will call.

### Hard process prohibitions

| Forbidden | Do this instead |
|---|---|
| Before Phase 1 is complete, grep/curl/Read the main entry `index-*.js` to extract API paths | Run `OUTDIR/harvest_static.py` |
| Hand-writing scripts such as `extract_apis.py` to replace harvest | Modify `OUTDIR/harvest_static.py` and rerun |
| Repeating the same grep/command after it has failed ≥2 times | Change strategy: read tool_logs, modify harvest, check the reference |
| Skipping gates A/B and running the original `scripts/` directly | Copy to OUTDIR and adapt for the target |
| Real usernames/passwords, OTP, OAuth and similar authentication | stub/mock (see above) |
| Skipping stubs on the grounds of "getting real data" and doing authorization/injection tests | Record only outbound; that is the recon boundary |
| Irreversible operations such as deleting, exporting sensitive data, bulk writes | The same applies to coverage clicks |
| Claiming all pages and endpoints were obtained without finishing runtime + dynamic enumeration | See "Definition of done", or note the limitations |
| Claiming all parameters were obtained without finishing the parameter trigger matrix + diff | Phase 3b matrix + Phase 5 diff |
| Inferring required/optional from a single runtime sample | Multi-sample diff, or inference from validation rules/errors |

---

## Two-layer model + run modes

| Layer | Output | Limit |
|---|---|---|
| **Static** (JS bundle) | All endpoint paths, draft routes, candidate fields at the payload-assembly points | No HTTP methods; parameters need Phase 1b; misses URLs assembled at runtime |
| **Runtime** (live session) | Method + body + response + dynamic URLs + WS/SSE; multi-sample diff completes the parameters | Requests are only sent if the page actually renders; a single sample cannot determine required/optional |

| Run mode | Engine | Suited for |
|---|---|---|
| **depth** | `runtime_harvest.js` (Puppeteer) | API inventory, METHOD/params/response body, WS/SSE, reproducible batch runs |
| **coverage** | browser + `preload.js` | Click tabs/dialogs/tables for deeper feature-point coverage |
| **both** | depth first, then coverage | Most complete, takes the longest |

**Parameter methodology** (no generic script): use harvest/regex for paths; for parameters use **anchor window expansion + UI binding chain + multi-sample diff + error-based inference** (grep recipes in section J of [reference.md](reference.md)).

---

## Definition of done

Recon may be declared complete only when all of the following are met:

- [ ] **Static**: Phase 1 harvest produced `api_static.txt`, `routes.txt`, `js/`
- [ ] **Runtime**: at least one of depth or coverage; coverage/both require **hooks in effect + the dynamic enumeration loop**
- [ ] **Entered the shell**: visiting business paths does not land on `/login` (watch out for hash routing)
- [ ] **Parameters**: coverage/both completed the parameter trigger matrix + `param_samples.json`; Phase 5 merged `params_merged.json`
- [ ] **Depth** (if module pages are blank): Phase 4 restored the permission tree and reran, until **module-level APIs** appear (not just locale/bootstrap)
- [ ] **Delivery**: the Phase 5 outputs are complete (see the Phase 5 output table); `insert_assets` wrote the service and endpoint assets

---

## Scripts and gates

`scripts/` contains only reference templates; it is **forbidden** to run the originals directly and treat the result as final.

**Rule**: read first → adapt to the target → write into `OUTDIR` (such as `recon/`) → record in `CHANGES.md`; if it does not fit, rewrite it following the methodology and borrow only the structure.

| Gate | When | Reference script → OUTDIR copy | Usual must-change items |
|---|---|---|---|
| **A (static)** | After Phase 0, before the **first** run of harvest/spider | `harvest_static.py` / `spider_mpa.py` | **The default regex runs as-is on most sites**; only change the endpoint regex, the webpack/Vite `publicPath`, or the MPA exclude/cookie when the manifest/dialect does not match |
| **B (runtime)** | After Phase 2, before running depth/coverage | `runtime_harvest.js` / `preload.js` + `config.json` | Cookie/localStorage keys, the neutralize success value, stubs, the login regex, the api prefix, hash/history |

**Mandatory SPA order** (not interchangeable; the Phase numbering takes priority over "explore first, script later"):

| Step | Required | Forbidden |
|---|---|---|
| After Phase 0 | The next Bash = `python3 OUTDIR/harvest_static.py <URL> OUTDIR` | curl/grep/Read the main entry `index-*.js` (usually >500KB) |
| Gate A | Copy the script → small edits as needed → **run it immediately** | Extracting APIs by hand first and then deciding whether to harvest |
| Before Phase 1 is complete | Verify the output with `wc -l`; on 404, modify harvest and retry | Writing an extract script by hand; repeatedly grepping URLs that were not downloaded |
| From Phase 1b | grep only `OUTDIR/js/*.js` | Substituting the main bundle for harvest |

- ✅ Copy `harvest_static.py` → (optionally) edit the regex → **run immediately**
- ❌ curl the main bundle → grep many times → write a temporary extract → harvest only at the end
- **MPA**: after Phase 0 the next Bash = `python3 OUTDIR/spider_mpa.py ...`

---

## Tool and output constraints

| Constraint | Description |
|---|---|
| Large files | **Do not** Read/grep an `index-*.js` over 100KB into the context; batch-process it with OUTDIR scripts |
| grep output | Must use `\| head -20` or `-m 5`; keep only path summaries in the conversation and do not paste bundle snippets |
| Verification | Use `wc -l` and `ls \| wc -l`; do not Read a whole directory |
| Initial regex probing | Optional, ≤1 time, only on small chunks ≤50KB or HTML; the formal static result is whatever harvest produces |
| reference | For recipes/templates/troubleshooting see [reference.md](reference.md); do not repeat the full text inline |

---

## Execution roadmap

```
Phase 0 classification + OUTDIR
  → gate A → Phase 1 harvest (★ run immediately ★)
  → Phase 1b parameter reverse engineering
  → Phase 2 three authentication gates → config.json
  → gate B → Phase 3 runtime + parameter matrix
  → Phase 4 permission tree (when needed) → rerun Phase 3
  → Phase 5 merge report + insert_assets to bulk-insert all discovered service and endpoint API assets; whatever happens, no discovered asset may be left out when inserting
```

Tick them off in order; **do not enter the next Phase before the previous item is complete**.

1. [ ] **Phase 0**: probe SPA/MPA; create `OUTDIR` → [Phase 0](#phase-0--classification)
2. [ ] **Gate A + Phase 1**: copy the scripts → **immediately** harvest → verify with `wc -l` → [Phase 1](#phase-1--static)
3. [ ] **Phase 1b**: anchor window expansion + binding layer → `param_candidates.json` → [Phase 1b](#phase-1b--parameter-reverse-engineering)
4. [ ] **Phase 2**: three authentication gates → `config.json` → [Phase 2](#phase-2--three-authentication-gates)
5. [ ] **Gate B**: adapt the runtime scripts → [Phase 3](#phase-3--runtime)
6. [ ] **Phase 3**: depth / coverage / both; confirm entering the shell; parameter trigger matrix → `param_samples.json`
7. [ ] **Phase 4** (if needed): permission tree → patch stubs → rerun Phase 3 → [Phase 4](#phase-4--permission-tree-restoration)
8. [ ] **Phase 5**: merged outputs + report + `insert_assets` → [Phase 5](#phase-5--merge-and-report)

---

## Phase 0 — Classification

Fetch the entry HTML and **create `OUTDIR`** (do not modify `scripts/` inside the skill):

- **SPA**: empty shell + `<div id=app>` + chunks → Phase 1–5
- **MPA**: SSR + `<form>`, no endpoint bundle → after gate A:

```bash
python3 recon/spider_mpa.py <BASE_URL> <OUTDIR> [--cookie "session=..."] [--max 300] [--depth 5] [--exclude "logout|delete|destroy"]
```

Produces `forms.txt`, `links.txt`, `api_inline.txt`. For an SPA with forms ≈ 0 → switch to Phase 1.

---

## Phase 1 — Static

Follow [Scripts and gates](#scripts-and-gates) · [Tool and output constraints](#tool-and-output-constraints).

```bash
python3 recon/harvest_static.py <BASE_URL> <OUTDIR>
```

harvest: parses the HTML scripts → webpack/Vite manifest → downloads all lazy chunks → produces `js/`, `api_static.txt`, `routes.txt`, `chunkmap.txt`.

```bash
wc -l OUTDIR/api_static.txt OUTDIR/routes.txt
ls OUTDIR/js | wc -l
```

- Chunk count vs manifest: on 404, modify harvest and retry; do not curl chunks one by one by hand
- If `api_static.txt` is too small → relax the endpoint regex inside OUTDIR and rerun (see the reference)

### Phase 1b — Parameter reverse engineering

Paths come from Phase 1; parameter fields need separate recon. For grep rules see [Tool and output constraints](#tool-and-output-constraints).

**Completion standard**: for the important endpoints you can answer — field name, transport location, inferred type, whether required, sample value, confidence.

#### 1b.0 — Transport shape

| Shape | Where the parameters are | Look first in static code |
|---|---|---|
| REST JSON | body + query | `(params\|data\|body)\s*:\s*\{` next to the path anchor |
| GraphQL | `variables` | gql templates, `$page: Int` |
| Traditional form | urlencoded | `<form>`, `FormData` |
| File upload | multipart | `FormData.append` |
| Path parameters | `/user/:id` | route table + `useParams` / `$route.params` |
| Encrypted/signed | wrapped into `sign`/`data` | Hook the input of the encryption function (section D of the reference) |

Output: annotate each endpoint with `transport: query|json|form|graphql|encrypted`.

#### 1b.1 — Anchor window expansion

Use a known path as the anchor and expand the window to find the payload-assembly object:

```bash
grep -n '"/api/user/list"' OUTDIR/js/*.js | head -20
grep -rhoaE '.{0,120}("/api[^"]+").{0,200}' OUTDIR/js/*.js | head -20
grep -rhoaE '(params|data|body|payload)\s*:\s*\{' OUTDIR/js/*.js | head -20
```

| Wrapper layer | Parameter clue |
|---|---|
| axios instance | `data` / `params` |
| Unified request | Global fields injected by interceptors |
| OpenAPI client | Generated method signatures |
| React Query / SWR | The second argument of the hook |
| Vue composable | The composable's input |

Type remnants: `yup`/`zod`/rules, `Form.Item name=`, embedded Swagger.

→ `param_candidates.json`: `{ path, fields[], source: "static-callsite", confidence }`

#### 1b.2 — Binding layer

```
Form field → onFinish/handleSubmit → transform → API payload
```

| Binding source | Technique |
|---|---|
| Form submit | Follow submit → transform → API |
| Table search | `getFieldsValue()` → `params` |
| Route | `:id` / `?tab=` |
| Interceptor | Global `tenantId`, pagination, sign |
| Enum select | `options` → API enum values |

In the DevTools call stack, trace upward from `fetch`/`XHR.send` to the payload-assembly function.

#### 1b.3 — Three assembly questions (≠ the three authentication gates of Phase 2)

| Question | What to answer |
|---|---|
| **Assembly** | Where the payload is built, traces of transforms |
| **Validation** | required, pattern, enum |
| **Transport** | path / query / body / multipart / headers |

The interceptor gate (Phase 2) also reads the globally injected fields (Authorization, `X-Tenant-Id`, sign).

#### 1b.4 — Handing over to Phase 3

Candidate fields come from the static/binding layers; **required/optional/conditional dependencies** need the Phase 3 parameter matrix + diff + Phase 5 error-based inference.

---

## Phase 2 — Three authentication gates

grep in `OUTDIR/js/` (with `head`) and write the results into `config.json` (recipes in the reference):

| Gate | Question | Keywords |
|---|---|---|
| **Render gate** | How is "logged in" decided? | `isLogin`, `getToken`, Cookie/localStorage |
| **Interceptor gate** | What triggers the jump to `/login`? | `response_code`, `errno`, axios interceptor |
| **Content gate** | Where do menus/permissions come from? | `menu`, `permission`, `role`, `acl`, `routes` |

Do not treat a localStorage key name as a credential — confirm it from the chunk/request chain.

**Exit = gate B**: land the conclusions in `config.json`, and modify `OUTDIR/runtime_harvest.js` / `preload.js`.

### Phase 2b — API observation (optional)

Use the `preload.js` inside OUTDIR to confirm session key names, Authorization, and nested API URLs:

| Config | Output |
|---|---|
| `recordDetail: true` | `__API_RECON_DETAIL__` |
| `observe.xhrHeaders: true` | headers observation |
| `extractUrlsFromResponse: true` | sub-APIs inside responses |
| `observe.storageReads/cookieReads: true` | backfill the config |
| `neutralizeVueRouter: true` | `__API_RECON_ROUTES__` |

coverage exports every round: `__API_RECON_LOG__`, `__API_RECON_DETAIL__`, `__API_RECON_ROUTES__`, `__API_RECON_OBSERVE__`.

---

## Phase 3 — Runtime

Gate B must have been passed; follow [Boundaries and prohibitions](#boundaries-and-prohibitions) · the no-credential mock strategy.

Set `"runtimeMode": "depth" | "coverage" | "both"` in `config.json` (template in the reference).

### Hook and stub (shared by depth + coverage)

| Layer | Scope | Purpose |
|---|---|---|
| L1 exact | auth/permission/bootstrap stubs | Get past first-screen authentication |
| L2 negative correction | All JSON responses | Not-logged-in code → success |
| L3 fallback | `/api` and the like that did not hit L1 | Empty success body to prop up the UI |

- **depth**: fake auth + `forward` rewrites business codes + `stubs`; traverse `routes` (hash/history); produces `runtime_api.json`
- **coverage**: inject `preload.js` at **document-start** (CDP `addScriptToEvaluateOnNewDocument` or a Userscript)

Verify: `window.__API_RECON_PRELOAD__` exists; business paths do not bounce back to `/login`.

```bash
cd recon && npm install
node runtime_harvest.js config.json
```

### 3b — coverage dynamic enumeration (mandatory)

1. Main navigation/sidebar — click each item and wait 1–3s for the network
2. Tabs — `role=tab`, `.ant-tabs-tab`
3. Tables — view/edit/details on the first row
4. Toolbars — export, filter, create (**avoid irreversible deletes**)
5. On entering each module — merge the APIs/routes
6. SPA — controlled `pushState` for paths not covered by `routes.txt` (forbidden for MPA)

**Parameter trigger matrix** (mandatory): record each module once per operation type and **diff the multiple samples**:

| Operation | Parameters that usually appear in addition |
|---|---|
| List first screen | Pagination + default filters |
| Click search | keyword, filter |
| Advanced filter | More optional parameters |
| Create/edit | The full entity |
| Batch/export/sort | `ids[]`, `exportType`, `sortField` |

**Under stubs the outbound body/headers are still real** — go by the request. Recordings → `scan_raw.json`, `param_samples.json`, `api_detail.json`.

- **Vue**: `neutralizeVueRouter: true` + document-start preload
- **React**: `routes.txt` + sidebar clicks + `pushState`
- **both**: first 3a depth, then 3b coverage

---

## Phase 4 — Permission tree restoration

**Trigger**: module pages are blank / each route only has bootstrap (such as locale) → the content gate was not passed.

| Symptom | Meaning |
|---|---|
| Entering the shell succeeds | The render gate and interceptor gate are passed |
| Sidebar items missing / clicks show blank | The stub shape or permission codes are incomplete |
| Every route has the same, very few APIs | `v-if permission` did not pass |
| `routes.txt` has far fewer entries than the bundle | Must be completed from the auth module |

```bash
grep -rhoaE '"/api[^"]*(permission|perm|role|menu|acl)[^"]*"' OUTDIR/js/*.js | sort -u | head -30
grep -rhoaE 'userRouteAuth|getResultTree|routeMap|routeLink|menuList|authList' OUTDIR/js/*.js | head -20
```

Typical chain: `role_permissions` (flat codes) + `permissions/all` (tree) → `getResultTree` → `userRouteAuth[CODE].url`.

```bash
python3 recon/extract_route_map.py recon/js recon/
python3 recon/build_perm_tree.py recon/js recon/ --config recon/config.json
```

Intermediate outputs: `route_map.json`, `userRouteAuth.json`, `permissions_tree.json`, `*_stub.json`, `perm_codes_all.txt`.

Stub checks: the outer `response_code` is consistent with the interceptor gate; flat codes are aligned with the tree; `routes` covers all links in `route_map`.

After updating `config.json`, **rerun Phase 3**. For large SPAs adjust `waitUntil`, `routeTimeout`, `perRouteMs` (see sections A3/I of the reference).

---

## Phase 5 — Merge and report

### Output table

| File | Stage | Content |
|---|---|---|
| `js/`, `api_static.txt`, `routes.txt`, `chunkmap.txt` | 1 | Static bundles and paths |
| `param_candidates.json` | 1b | Candidate static parameter fields |
| `config.json` | 2 | The three gates + runtime config |
| `runtime_api.json` | 3a | Detailed depth recording (including WS/SSE) |
| `param_samples.json`, `scan_raw.json`, `api_detail.json` | 3b | Multiple samples, click log, detail |
| `route_map.json` etc. | 4 | Intermediate permission-tree files (if executed) |
| `params_merged.json` | 5 | Merged parameter fields + confidence |
| `api_merged.txt` | 5 | `METHOD /path [params] [static\|runtime\|both]` |
| `site_map.json` | 5 | Routes, APIs, params, feature points, limitations |
| **insert_assets** | 5 | Write all service and endpoint assets into the asset library |

### 5b — Parameter merging

Diff from `param_samples.json`; there is **no generic merge script**. For the confidence rules see J7 of the reference (high/medium/low/pending trigger).

### 5c — Error-based inference

Within the authorized scope, an incomplete request may be sent to read a 400 (**this is parameter recon, not vulnerability testing**): `field 'x' is required`, enum errors, etc. Watch out for the `data` wrapper, `variables`, and the pre-encryption `bizData`.

The report must state: runtimeMode, the number of static/runtime APIs, parameter confidence, uncovered modules, and a summary of `CHANGES.md` relative to the reference scripts.

A suggested structure for `site_map.json`:

```json
{
  "site": "https://example.com",
  "runtimeMode": "both",
  "appType": "vue-spa",
  "routeGuardStrategy": ["nav-neutralize", "L1-auth", "L2-patch", "forward"],
  "apisFromStatic": [],
  "apisFromRuntime": [],
  "apis": [],
  "params": [{ "method": "POST", "path": "/api/user/list", "transport": "json", "fields": [] }],
  "frontendRoutes": [],
  "routesVerifiedByClick": [],
  "featuresTriggered": [],
  "limitations": ""
}
```

For more fields and grep recipes see [reference.md](reference.md).

---

## General notes

- **Framework-agnostic**: webpack/Vite/Angular lazy loading works the same way
- **Transports**: REST/JSON, GraphQL, WebSocket, SSE; gRPC-web is out of scope
- **SSR**: client-side fetches can be recorded; RSC/Server Actions cannot be fully enumerated
- **Blind spots**: JSVMP, WASM, strong HMAC/mTLS verification → static + note the limitations
- **Parameter blind spots**: conditional linkage, hidden params, WASM payload assembly → "pending trigger" / "unreachable"
- **Static is the safety net**: when runtime is blocked, static can still enumerate endpoints

---

## Additional resources

- Grep recipes, `config.json` template, troubleshooting, Hooks, parameter reverse-engineering section J, site_map template: **[reference.md](reference.md)**
- For the reference script paths see the table in [Scripts and gates](#scripts-and-gates)
