# Remote Environments v2 Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Confine paired guests with per-device permissions, approve pairing on the host, discover servers on LAN/Tailscale with a random main port, open `fabrik://` links in-app, mirror live work across GUIs, and move the machine switcher to the footer.

**Architecture:** All authorization lives in `gui/internal/remoteserver` at the call dispatcher (method → capability + resource table, ID→repo resolution, list and event filters), fed by tables and resolvers from package `main` in `gui/`. Pairing approval and discovery are new remoteserver/remoteclient pieces surfaced through `ShareService` (host) and `EnvironmentService` (guest). Live mirroring is frontend store work plus small "what's running now" snapshot RPCs.

**Tech Stack:** Go 1.2x (module `gui/`, replace → `cli/`), Wails v3.1, SolidJS + Vite + bun tests, `nhooyr.io/websocket` / std TLS as in v1.

**Spec:** `.fabrik/specs/remote-environments-v2.md` (read it with this plan). v1 spec: `.fabrik/specs/remote-environments.md`.

## Global Constraints

- Shared folders are the outer limit for every device, Full access included. A project outside them is never reachable.
- Enforcement is server-side and fail-closed: unclassified method → denied; unresolvable ID → denied; unattributable event → dropped for non-Full devices.
- Denial error text starts with `permission_denied:` and names the capability or the project; every denial is written to the audit log.
- Capabilities (exact ids): `view`, `chat`, `run`, `edit`, `git_write`, `terminal`, `add_projects`, `machine_setup`. `view` is always on.
- Presets (exact ids): `full` (all projects, all caps), `work` (all projects; view, chat, run, edit, git_write, add_projects), `view` (view), `custom`.
- Approval modal default preset: `work`. Devices in a v1 `devices.json` without `permissions` load as `full`. Code-paired devices default to `work`.
- Share-level `terminal: false` stays a ceiling: effective terminal = config.Terminal && device has `terminal`.
- Discovery UDP port `7421`; probe magic `FBKD1`; probes padded to 512 bytes; reply never larger than the probe; answers only v1-allowlisted sources; discovery client runs only while Settings → Environments is visible, probing every 5 s, entries expire after 15 s.
- Main TCP port: random free port picked at first bring-up and persisted when none is configured; an explicitly saved port (e.g. `:7420`) is kept.
- Pair approval: requests only while sharing, max 3 pending, 2 min timeout, denied device id ignored 10 min, never auto-approve. SAS = first 4 bytes of HMAC-SHA256(key = clientNonce‖serverNonce, msg = fingerprint hex) as big-endian uint32 mod 1 000 000, zero-padded to 6 digits, shown as `482 913`.
- Code pairing proof: `proof = hex(HMAC-SHA256(key = sha256(code) raw bytes, msg = fingerprint hex))`; raw codes are no longer sent.
- `fabrik://` links never pair without a user click.
- Do NOT run `wails3 task common:update:build-assets` (overwrites customized NSIS/plist/nfpm); edit those files by hand.
- Headless build (`CGO_ENABLED=0 go build -tags headless .` in `gui/`) must keep building and include permissions, discovery responder and random port.
- After changing Go service signatures: regenerate with `wails3 generate bindings -clean=true -ts -i` (in `gui/`), `go generate ./...` (in `gui/`), `cd frontend && bun run gen:remote-services`.
- Repo rules: fabrik tickets for tracking, **no git commits** (skip every "Commit" step; the controller reports changed files instead), prefix shell commands with `rtk`.
- Windows dev box: loopback dials in tests use the existing `retryDial` helpers; frontend tests run with `bun test` from `gui/frontend`.

## Review Focus

1. A guest calls an ID-based method (`ChatService.Start(boardID…)`, `CanvasService.GetBoard(id)`) for a project outside its scope or outside shared folders → `permission_denied`, nothing runs. Test in Task 4.
2. A guest's list views (projects, recent repos, chats, change sets, terminals, active snapshots) never contain projects outside its scope, including after the host adds a new project. Test in Task 5.
3. Permissions tightened while the guest is connected take effect on the very next call and the next event without reconnecting. Test in Task 4.
4. A spoofed discovery reply / man-in-the-middle during approval or code pairing cannot complete pairing (SAS differs; proof fails). Tests in Tasks 9 and 10.
5. A GUI that adopts a run it started itself never shows it twice (wiki build, chat, flow run, terminal tab). Tests in Tasks 16–19.

---

## Phase A — Permissions

### Task 1: Permission model and device storage

**Files:**
- Create: `gui/internal/remoteserver/permissions.go`, `gui/internal/remoteserver/permissions_test.go`
- Modify: `gui/internal/remoteserver/devices.go` (Device, PublicDevice, new SetPermissions)
- Test: `gui/internal/remoteserver/devices_test.go`

**Interfaces:**
- Produces:
  - `type Capability string` with consts `CapView="view"`, `CapChat="chat"`, `CapRun="run"`, `CapEdit="edit"`, `CapGitWrite="git_write"`, `CapTerminal="terminal"`, `CapAddProjects="add_projects"`, `CapMachineSetup="machine_setup"`; `AllCapabilities []Capability` in that order.
  - `type Permissions struct { Preset string \`json:"preset"\`; AllProjects bool \`json:"all_projects"\`; Projects []string \`json:"projects,omitempty"\`; Caps []Capability \`json:"caps"\` }`
  - `func PresetPermissions(preset string) (Permissions, error)` for `full|work|view`.
  - `func (p Permissions) Normalize() (Permissions, error)` — dedupes/sorts caps, always adds `view`, rejects unknown caps, cleans project paths (`filepath.Clean`, absolute required), sets `Preset` to the matching preset id or `custom`.
  - `func (p Permissions) Has(c Capability) bool`
  - `func (p Permissions) AllowsRepo(repo string) bool` — `AllProjects` or repo equal to / inside one of `Projects` (case-insensitive on Windows, same rule as PathGuard).
  - `Device.Permissions *Permissions \`json:"permissions,omitempty"\``; `func (d Device) EffectivePermissions() Permissions` (nil → `full`).
  - `PublicDevice.Permissions Permissions \`json:"permissions"\`` (effective).
  - `func (s *DeviceStore) SetPermissions(id string, p Permissions) (PublicDevice, error)` — same lock + reload + atomic write pattern as `Revoke`; `ErrUnknownDevice` for unknown ids.
  - `DeviceStore.Add`/pairing paths accept a `Permissions` (see Task 9); until then new devices get `work`.

- [ ] **Step 1: Write failing tests** in `permissions_test.go`:
  - `TestPresetPermissions`: `full` has all 8 caps and `AllProjects`; `work` has exactly view, chat, run, edit, git_write, add_projects and `AllProjects`; `view` has only `view`; unknown preset → error.
  - `TestNormalizeAddsViewAndDetectsPreset`: `{AllProjects:true, Caps:[chat]}` → caps `[chat view]` sorted by `AllCapabilities` order, `Preset=="custom"`; caps equal to `work` → `Preset=="work"`.
  - `TestNormalizeRejects`: unknown cap `"root"` → error; relative project path → error.
  - `TestAllowsRepo`: Projects `[C:\p\a]` allows `C:\p\a` and `c:\P\A\sub` on Windows (use `filepath.Join(t.TempDir(),…)` + runtime check), denies `C:\p\ab`.
  - In `devices_test.go`: `TestLegacyDeviceLoadsAsFull` (write a v1 devices.json without `permissions`, load, `EffectivePermissions().Preset=="full"`), `TestSetPermissionsPersistsAcrossReload`, `TestSetPermissionsUnknownDevice` → `ErrUnknownDevice`.
- [ ] **Step 2:** `cd gui && go test ./internal/remoteserver/ -run 'Permission|Legacy|SetPermissions'` → FAIL (undefined).
- [ ] **Step 3:** Implement as specified above.
- [ ] **Step 4:** Same command → PASS; then `go test ./internal/remoteserver/...` → PASS.

### Task 2: Method access table (generated + overrides)

**Files:**
- Modify: `gui/cmd/gen-remote-pathargs/main.go` (also emit access table; keep path-arg output unchanged)
- Create: `gui/remote_access_overrides.go` (hand-maintained), generated `gui/remote_access_gen.go`
- Create: `gui/internal/remoteserver/access.go` (types only)
- Test: `gui/cmd/gen-remote-pathargs/main_test.go`, `gui/remote_access_test.go`

**Interfaces:**
- Produces (in `remoteserver/access.go`):
  - `type ResourceKind string` consts: `ResPath="path"`, `ResProject="project"`, `ResBoard="board"`, `ResThought="thought"`, `ResBranch="branch"`, `ResEdge="edge"`, `ResChatSession="chat_session"`, `ResTerminalSession="terminal_session"`, `ResWorkflow="workflow"`, `ResWorkflowRun="workflow_run"`, `ResQueueJob="queue_job"`, `ResDropItem="drop_item"`, `ResOutcome="outcome"`, `ResImproveItem="improve_item"`, `ResWikiRun="wiki_run"`, `ResChangeSet="change_set"`.
  - `type ResourceArg struct { Index int; Kind ResourceKind; Each bool; Field string }` (`Each`: argument is a JSON array; `Field`: when set, the id is that JSON key of the argument object, or of each array element when `Each`).
  - `type Scope string` consts: `ScopeResource="resource"` (has ResourceArgs), `ScopeFiltered="filtered"` (global; result must pass a registered filter), `ScopeGlobal="global"` (no project data; allowed for any device with the cap).
  - `type MethodAccess struct { Cap Capability; Scope Scope; Resources []ResourceArg }`
  - `type AccessTable map[string]MethodAccess`
- Produces (package main): `var remoteAccess = remoteserver.AccessTable{…}` (generated) built from inference + `remoteAccessOverrides map[string]remoteserver.MethodAccess` (override wins entirely).
- Inference rules (generator):
  - Resources from parameter names (case-insensitive): existing path names → `ResPath`; `projectid`,`project` → project; `boardid`,`destboardid` → board; `thoughtid`,`rootthoughtid` → thought; `branchid`,`parentbranchid`,`winnerbranchid`,`branchaid`,`branchbid` → branch; `sessionid` → `ResChatSession` in ChatService, `ResTerminalSession` in TerminalService; `workflowid` → workflow; `runid` → workflow_run in WorkflowService, wiki_run in WorkspaceService; `jobid` → queue_job. `id`/`ids`/other → not inferred.
  - Capability: method name starting with `Get|List|Read|Search|Status|Check|Detect|Preview|Parse|Validate|To|Count|Find|Has|Is|Active|Buffer|Overview|Wiki(List|Read|Search|Status)|Diff|Log|Show|Context360|Cypher|Impact|Trace|Smart|RouteMap|DetectChanges|Compression|Most|Recent` → `view`; otherwise service default: Canvas→edit, Chat→chat, Files→view, Git→git_write, Graph→run, Home→edit, Issue→edit, Memory→edit, Scheduler→run, Terminal→terminal (reads too), Workflow→run, Workspace→**no default** (must be overridden).
  - Scope: has inferred resources → resource; otherwise unclassified.
  - Generator exits non-zero listing every method that is unclassified (no resources inferred and no override, or Workspace without cap override). The generated file header carries a comment table `method | cap | scope | resources` for review.
- Overrides must cover at least: every `id`/`ids` method (e.g. `CanvasService.GetBoard` → board, `CanvasService.RenameProject` → project, `CanvasService.MoveThoughtsToBoard` → thought Each + board, `CanvasService.SetPositions` → edit, `[{Index:0, Kind: ResThought, Each: true, Field: <the thought-id key of CanvasPosition>}]` (implementer reads the struct; if positions are not thought-keyed, use the matching kind), `HomeService.*ChangeSet(id)` → change_set; global lists → `ScopeFiltered` (`CanvasService.ListProjects`, `CanvasService.MostRecentProject`, `WorkspaceService.GetRecentRepos`, `HomeService.ListChangeSets`, `TerminalService.ActiveCounts`, `WorkspaceService.WikiActiveBuilds`, `WorkflowService.ListActiveRuns`, `ChatService.ListActiveSessions` (Tasks 16–18 add the last three)); truly global, project-free methods → `ScopeGlobal` (`ChatService.ACPDiscovery`, `ChatService.ListModels`, `ChatService.ACPUsage`, `ChatService.CheckProviderVersions`, `WorkflowService.ParseYAML|ToYAML|ValidateDefinition|PreviewCron`, `TerminalService.DetectShells`, `WorkspaceService.GetAppVersion|CheckCLI|CheckRTK`, `CanvasService.GetConfig`); machine setup (`ChatService.InstallOrUpdateProvider|UpdateAllProviders`, `WorkspaceService.InstallOrUpdateRTK|InstallGitHooks*|RegisterFabrikMCP|Save*Settings|SetConfig*`, `CanvasService.ResetConfig`, `CanvasService.TestDecisionModel`, `SchedulerService.RecoverOrphans`) → `machine_setup` + global; `WorkspaceService.InitProject|AddProject*`, `ServerInfoService.CloneRepo` → `add_projects`; Workspace wiki builds → `run`; Workspace reads → `view`.
  - `ServerInfoService` methods are classified too (`Info` global view, `SuggestDirectories` global view — already confined to roots, `CloneRepo` add_projects resource path).

- [ ] **Step 1: Write failing tests:**
  - `main_test.go`: `TestInferAccess` on a fixture source: `func (s *ChatService) Start(boardID, provider string)` → `{chat, resource, [{0, board}]}`; `func (s *TerminalService) Write(sessionID, data string)` → `{terminal, resource, [{0, terminal_session}]}`; `func (s *GitService) GetLog(repoPath, ref string)` → view/path; `func (s *WorkspaceService) Foo()` → unclassified error listing `WorkspaceService.Foo`.
  - `remote_access_test.go`: `TestEveryRemoteMethodClassified` — build the dispatcher method list exactly as `startRemoteServer` does (`remoteServiceMap(true)` + ServerInfoService), assert each method has an entry in `remoteAccess`, each `ScopeResource` entry has ≥1 resource, each `ScopeFiltered` method has a filter in `remoteResultFilters` (Task 5; until Task 5 lands, assert against a placeholder set and tighten in Task 5). `TestDeniedMethodsStayDenied`: methods in `remoteDeniedMethods` are absent from the dispatcher.
- [ ] **Step 2:** `cd gui && go test ./cmd/gen-remote-pathargs/ && go test -run 'TestEveryRemoteMethodClassified|TestDeniedMethodsStayDenied' .` → FAIL.
- [ ] **Step 3:** Implement generator inference + overrides file; run `go generate ./...` until it exits 0 (add overrides for everything it lists).
- [ ] **Step 4:** Tests → PASS. The controller reviews the generated comment table line by line before marking this task done.

### Task 3: Resource resolver (ID → repo path)

**Files:**
- Create: `gui/remote_access_resolve.go`, `gui/remote_access_resolve_test.go`

**Interfaces:**
- Consumes: `remoteserver.ResourceKind` (Task 2); canvasapi getters `GetProject`, `GetBoard`, `GetThought`, `GetBranch`, `GetEdge`, `GetACPSession`, `GetQueueJob`, `GetDropItem`, `GetOutcome`, `GetImproveItem`, workflow/run getters, change-set getter, terminal session lookup on `coreServices.terminal`, wiki run registry (Task 16; until then `ResWikiRun` resolves via `WikiCancelBuild`'s run map or returns error).
- Produces:
  - `type accessResolver struct { core *coreServices }`
  - `func (r accessResolver) RepoFor(kind remoteserver.ResourceKind, id string) (string, error)` — returns the owning project's absolute repo path (cleaned). `ResPath` returns the path itself. Project without `RepoPath` → error `errNoRepo`. Workflow with nil `ProjectID` → `""` + `errGlobalWorkflow` (treated as global: allowed only for `view` cap).
  - `remoteserver.Resolver` interface (declare in `remoteserver/access.go`): `RepoFor(kind ResourceKind, id string) (string, error)`.

- [ ] **Step 1: Failing tests** with `useTempCanvasDir(t)`: create project with repo `dir/a`, board, thought, chat session (fake provider), queue job; assert `RepoFor` returns `dir/a` for each kind; unknown id → error; project without repo → `errNoRepo`.
- [ ] **Step 2:** `go test -run TestAccessResolver .` → FAIL.
- [ ] **Step 3:** Implement with a small TTL cache (5 s, keyed kind+id) to keep list-heavy UIs cheap.
- [ ] **Step 4:** PASS.

### Task 4: Enforcement at the dispatcher

**Files:**
- Modify: `gui/internal/remoteserver/server.go` (Deps), `conn.go` (handleCall, per-call permission lookup), `audit.go` (denial entries)
- Create: `gui/internal/remoteserver/authorize.go`, `authorize_test.go`
- Modify: `gui/server_host.go` (wire `Access`, `Resolver`)

**Interfaces:**
- Consumes: Tasks 1–3.
- Produces:
  - `Deps.Access AccessTable`, `Deps.Resolver Resolver`, `Deps.Filters map[string]ResultFilter` (Task 5), `Deps.EventScope EventScoper` (Task 5). `New` errors if `Access` or `Resolver` is nil.
  - `func authorize(perms Permissions, cfg Config, guard *PathGuard, acc MethodAccess, args []json.RawMessage, res Resolver) error` — order: classified? → cap (`terminal` also needs `cfg.Terminal`) → for each resource arg (each element when `Each`): resolve repo → `guard.CheckPath(repo)` → `perms.AllowsRepo(repo)`. Errors: `ErrPermissionDenied` wrapped as `permission_denied: capability <cap>` / `permission_denied: project <repo>` / `permission_denied: unknown method`.
  - `conn.handleCall` reads the device's current permissions from `s.devices` on every call (in-memory, refreshed by the existing revocation/reload path) so changes apply immediately; denials call `s.audit.Log("denied", dev, method, reason)`.
  - Existing `guard.CheckArgs` path check stays (defense in depth).

- [ ] **Step 1: Failing tests** in `authorize_test.go` with a fake resolver:
  - `TestAuthorizeUnclassifiedDenied`, `TestAuthorizeMissingCap` (`work` device calling a `terminal` method → `permission_denied: capability terminal`), `TestAuthorizeTerminalCeiling` (`full` device, `cfg.Terminal=false` → denied), `TestAuthorizeProjectOutsideScope` (Projects `[A]`, board in `B` → `permission_denied: project`), `TestAuthorizeOutsideSharedFolders` (`full` device, board repo outside roots → denied), `TestAuthorizeEachArray` (one id of three out of scope → denied), `TestAuthorizeUnresolvable` → denied.
  - In `server_test.go`: `TestPermissionChangeAppliesToNextCall` — connect a `full` device, call a terminal method OK, `SetPermissions(view)`, next call → `permission_denied`, connection stays open. `TestDenialAudited` — audit log contains `denied`.
- [ ] **Step 2:** `go test ./internal/remoteserver/ -run 'Authorize|PermissionChange|DenialAudited'` → FAIL.
- [ ] **Step 3:** Implement; wire `server_host.go` with `remoteAccess` and `accessResolver{core}`.
- [ ] **Step 4:** PASS; `go test ./internal/remoteserver/... && go test -run 'Remote|Server|Share' .` → PASS.

### Task 5: Result filters and event filtering

**Files:**
- Create: `gui/internal/remoteserver/filters.go`, `filters_test.go`; `gui/remote_access_filters.go`, `gui/remote_access_filters_test.go`
- Modify: `gui/internal/remoteserver/conn.go` (`runCall` applies filter; `forward` + replay apply event filter)

**Interfaces:**
- Produces:
  - `type ResultFilter func(raw json.RawMessage, allow func(repo string) bool) (json.RawMessage, error)` — `allow` = shared-folder guard && device `AllowsRepo`.
  - `type EventScoper func(name string, data json.RawMessage) (repo string, global bool, err error)`.
  - package main: `var remoteResultFilters map[string]remoteserver.ResultFilter` covering every `ScopeFiltered` method (typed decode → drop entries whose repo is not allowed → re-encode); `func remoteEventScope(r accessResolver) remoteserver.EventScoper` — attributes by top-level JSON keys in this order: `repo_path`, `repoPath`, `repo`, `board_id`, `boardId`, `session_id`, `project_id`, `run_id`, `workflow_id`, `job_id`; `global` for names in `remoteGlobalEvents` (allowlist: `env:*` is never sent; include engine/scheduler status events without project data — implementer lists them from `events` emitters and the controller reviews).
  - conn: events for which scoper returns `err != nil` or a repo not allowed are skipped for this device; `full` devices still need the shared-folder check, but unattributable non-global events ARE delivered to `full` devices (spec).
- [ ] **Step 1: Failing tests:**
  - `TestListProjectsFiltered`: projects in `A` (allowed) and `B` → result has only `A`; `TestRecentReposFiltered`; `TestFilterAddsNothingForUnknownShape` (filter on malformed JSON → error → call rejected, not passed through).
  - `TestEventFilteredByRepo` (event with `repo_path` in B not forwarded to a device scoped to A; forwarded to a device scoped to A for A), `TestEventUnattributableDroppedForScoped`, `TestEventUnattributableDeliveredToFull`, `TestReplayFiltered` (since_seq replay uses the same filter).
  - Tighten `TestEveryRemoteMethodClassified` to require a filter for every `ScopeFiltered` method.
- [ ] **Step 2:** run → FAIL. **Step 3:** implement. **Step 4:** run → PASS.

### Task 6: Permission APIs: builtin, host service, headless CLI

**Files:**
- Modify: `gui/internal/remoteserver/conn.go` (builtin), `protocol.go` (const), `server.go` (`SetDevicePermissions`)
- Modify: `gui/rpc_share.go`, `gui/server_cli.go`, `gui/internal/remoteclient/conn.go` (no change expected; builtin goes through `Call`)
- Test: `server_test.go`, `rpc_share_test.go`, `server_cli_test.go`

**Interfaces:**
- Produces:
  - Builtin `$server.Permissions` → `PermissionsView{ Permissions; Roots []string; Terminal bool; DeviceID, DeviceName string }` (effective, terminal ceiling applied).
  - `func (s *Server) SetDevicePermissions(id string, p Permissions) (PublicDevice, error)` (normalizes; emits nothing to the device beyond enforcement).
  - `ShareService.SetDevicePermissions(id string, p remoteserver.Permissions) (remoteserver.PublicDevice, error)`; `ShareService.ListShareProjects() []ShareProject` (`{ID, Title, RepoPath}` of canvas projects whose repo is inside shared roots) for the editor.
  - CLI: `fabrik-server devices permissions <device-id|name> [--preset full|work|view] [--allow cap,…] [--deny cap,…] [--projects all|<abs path>,…]` prints the resulting permissions; `fabrik-server pair --preset full|work|view` (default `work`).
- [ ] **Step 1: Failing tests:** `TestBuiltinPermissions` (view preset device gets `{preset:"view", caps:["view"]}`); `TestShareSetDevicePermissions` round-trip via `ListDevices`; `TestCLIDevicesPermissions` (`--preset view --allow chat` → caps view+chat, preset custom); `TestCLIPairPreset` stores preset on redeem (needs Task 9's Permissions param on redeem — if Task 9 not done, pass perms through `PairCodes.Create(perms)` here and Task 9 reuses it).
- [ ] **Step 2–4:** fail → implement → pass; regenerate bindings + remote services.

### Task 7: Host UI — device permissions

**Files:**
- Create: `gui/frontend/src/features/environments/device-permissions-dialog.tsx` (+ `.test.tsx`), `permission-presets.ts` (+ test)
- Modify: `gui/frontend/src/features/environments/share-settings.tsx` (devices list shows preset badge + **Edit permissions**)

**Interfaces:**
- Consumes: `ShareService.SetDevicePermissions`, `ShareService.ListShareProjects`, `PublicDevice.permissions`.
- Produces: `permission-presets.ts` exports `CAPABILITIES: readonly {id, label, hint}[]` (labels: View, Chat with agents, Run work, Edit project data, Git write, Terminal, Add projects, Machine setup), `PRESETS` (`full|work|view` with labels "Full access", "Work on projects", "View only"), `presetOf(caps, allProjects): 'full'|'work'|'view'|'custom'`. `PermissionsEditor` component (reused by Task 11's approval modal): props `{ value: Permissions; projects: ShareProject[]; onChange(p) }`.
- [ ] **Step 1: Failing tests:** `presetOf` cases; dialog renders preset radio + 8 toggles with View disabled-on; choosing "View only" unticks others; selecting specific projects sets `all_projects=false`; Save calls `SetDevicePermissions` with the edited value; badge shows "Work on projects".
- [ ] **Step 2–4:** fail → implement → pass (`bun test src/features/environments`), `bun run check`.

### Task 8: Guest UI — permission-aware gating

**Files:**
- Create: `gui/frontend/src/features/environments/use-remote-permissions.ts` (+ test)
- Modify: places that start chats, run flows/wiki builds, edit issues/memory/graph/boards, git write actions, terminal dock "new terminal", project add/clone, settings machine-setup actions (CLI/RTK/hooks/MCP/provider installs); `gui/frontend/src/lib/api/env-runtime.ts` (map `permission_denied:` errors to a toast "Not permitted on <machine>")

**Interfaces:**
- Produces: `useRemotePermissions(): { can(cap: Capability): boolean; allowsRepo(repo: string): boolean; loaded: boolean }` — local env → all true; remote → from `invokeRemote('$server.Permissions', [])`, refetched on env switch, `env:resync`, and every 30 s while remote; `isPermissionDenied(err): boolean`.
- Gating rule: hidden when the whole surface is unusable (e.g. terminal dock button), disabled with `title="Not permitted on <machine>"` for single actions.
- [ ] **Step 1: Failing tests:** hook returns all-true locally; remote `view` → `can('chat')` false; denied error → toast text; terminal "new" button absent for a remote without terminal; chat composer send disabled with hint.
- [ ] **Step 2–4:** fail → implement → pass; full `bun test` and `bun run check`.

## Phase B — Pairing with host approval

### Task 9: Server: approval requests and code proof

**Files:**
- Create: `gui/internal/remoteserver/approval.go`, `approval_test.go`, `sas.go`, `sas_test.go`
- Modify: `server.go` (routes, Deps.Approver), `pairing.go` (proof redeem, permissions on redeem)

**Interfaces:**
- Produces:
  - `func SAS(clientNonce, serverNonce []byte, fingerprint string) string` → `"482 913"` format.
  - `func CodeProof(code, fingerprint string) string` (client side helper, exported for remoteclient) and `PairCodes.RedeemProof(proof, deviceName, deviceID, ip string, fingerprint string, now time.Time, devices *DeviceStore) (token string, dev Device, err error)`; `PairCodes.Create(perms Permissions)` stores the preset with the pending code (hash + perms in pending-pairs.json).
  - `POST /v1/pair` body becomes `{proof, device_name, device_id}` (raw `code` rejected with 400).
  - `type PairApprovalRequest struct { ID, DeviceName, DeviceID, IP, Code string; ExpiresAt time.Time }`
  - `type Approver interface { PairRequested(req PairApprovalRequest); PairRequestClosed(id string) }` in `Deps.Approver` (nil → headless).
  - `POST /v1/pair/request` `{device_name, device_id, client_nonce(hex 32B)}` → `{request_id, server_nonce}` or 501 `approval_unavailable` (no Approver or not accepting) / 429 limits.
  - `GET /v1/pair/request/{id}` long-poll (≤ 25 s per poll) → `{status:"pending"}` | `{status:"approved", token, device, server_id}` | `{status:"denied"}` | `{status:"expired"}`.
  - `func (s *Server) DecidePairRequest(id string, allow bool, perms Permissions) error`.
  - Limits from Global Constraints; per-IP limiter reuses v1 pairing limiter.
- [ ] **Step 1: Failing tests:** `TestSASDeterministicAndFormat` (client nonce bytes `0x00..0x1f`, server nonce `0x20..0x3f`, fingerprint `strings.Repeat("ab",32)` → `"122 383"`; same nonces with `strings.Repeat("cd",32)` → `"727 265"`) and `TestSASDiffersOnFingerprint`; `TestCodeProofRedeem` ok; `TestCodeProofWrongFingerprintFails` (proof computed with another fingerprint → `ErrPairInvalid`); `TestRawCodeRejected`; `TestApprovalFlowApproved` (request → Approver sees code equal to client-computed SAS → Decide allow with `view` → poll returns token; device has `view`); `TestApprovalDenied`, `TestApprovalExpires` (inject clock), `TestApprovalMaxPending` (4th → 429), `TestDeniedDeviceIgnored` (second request within 10 min → 429), `TestApprovalUnavailableHeadless` (nil Approver → 501).
- [ ] **Step 2–4:** fail → implement → pass.

### Task 10: Client: approval pairing and proof pairing

**Files:**
- Modify: `gui/internal/remoteclient/pairlink.go` (Pair uses proof), create `approval.go`, `approval_test.go`
- Modify: `gui/rpc_environments.go` (+ tests)

**Interfaces:**
- Produces:
  - `remoteclient.Pair(ctx, link PairLink, deviceName, deviceID string) (...)` now sends `CodeProof(link.Code, link.Fingerprint)`.
  - `remoteclient.PairWithCode(ctx, baseURL, code, deviceName, deviceID string) (PairResult, fingerprintSeen string, err error)` — TOFU TLS dial capturing the leaf fingerprint, proof bound to it, then pins it.
  - `remoteclient.StartApproval(ctx, baseURL, deviceName, deviceID string) (*PendingApproval, error)`; `(*PendingApproval).Code() string`; `.Wait(ctx) (PairResult, error)` (returns `ErrApprovalDenied`, `ErrApprovalExpired`, `ErrApprovalUnavailable`); all requests after the first reuse the fingerprint seen on the first connection (reject if it changes).
  - EnvironmentService: `StartPairRequest(baseURL, name string) (PairRequestView{RequestID, Code, Fingerprint string}, error)`, `AwaitPairRequest(requestID string) (EnvironmentView, error)`, `CancelPairRequest(requestID string) error`, `AddWithCode(baseURL, code, name string) (EnvironmentView, error)`.
- [ ] **Step 1: Failing tests:** against an in-process `remoteserver` with a test Approver: approval happy path stores env + token in keychain fake; `TestApprovalMITMCodesDiffer` — a TLS relay with its own cert between client and server: client's `Code()` ≠ code the Approver receives; `TestPairWithCodeThroughRelayFails`; unavailable → `ErrApprovalUnavailable`.
- [ ] **Step 2–4:** fail → implement → pass; regenerate bindings + services.

### Task 11: Host and guest approval UI

**Files:**
- Modify: `gui/rpc_share.go` (Approver impl → events `share:pair-request`, `share:pair-request-closed`; `ShareService.DecidePairRequest(id string, allow bool, perms remoteserver.Permissions) error`; show/focus main window on request, also when hidden in tray)
- Create: `gui/frontend/src/features/environments/pair-request-modal.tsx` (+ test) mounted in `environment-overlays.tsx`
- Modify: `gui/frontend/src/features/environments/add-environment-form.tsx` (approval wait view with the 6-digit code, Cancel, fallback to code field on `approval_unavailable`)

**Interfaces:**
- Consumes: Task 7 `PermissionsEditor`, Task 9/10 APIs.
- Modal copy: title "<device> wants to connect", body "<ip> · check that the other screen shows **482 913**", preset picker defaulting to Work on projects, buttons **Allow** / **Deny**; closes on `share:pair-request-closed`.
- [ ] **Step 1: Failing tests:** modal shows code and default preset `work`; Allow calls `DecidePairRequest(id,true,perms)`; Deny → `(id,false,…)`; closed event removes it; guest form shows code while waiting and switches to code entry on unavailable.
- [ ] **Step 2–4:** fail → implement → pass; Go test `TestShareApproverEmitsAndFocuses` with a fake window.

## Phase C — Random port and discovery

### Task 12: Random main port

**Files:**
- Modify: `gui/internal/remoteserver/config.go`, `server.go` (bind resolves port 0 → actual, reports it), `gui/rpc_share.go` (suggestions bare IPs, persist chosen port), `gui/server_cli.go` (`--addr ip` w/o port), `docs/REMOTE.md`, `README.md`
- Test: `config_test.go`, `server_test.go`, `rpc_share_test.go`, `server_cli_test.go`

**Interfaces:**
- Produces: `func ResolveListenAddr(cfgAddr string) (host string, port string, persistNeeded bool, err error)` — `"10.0.0.5"` → port `"0"` + persistNeeded; `"10.0.0.5:7420"` kept. After `Start`, `Server.Addr()` returns the real port; callers persist `host:port` into config when `persistNeeded`.
- [ ] **Step 1: Failing tests:** `TestResolveListenAddrBareHost`; `TestServerPicksAndReportsPort` (Addr has non-zero port); `TestShareKeepsSaved7420`; `TestSharePersistsRandomPort` (second bring-up reuses the same port); `TestSuggestedAddrsBareIPs`; CLI `start --addr 127.0.0.1` persists the port.
- [ ] **Step 2–4:** fail → implement → pass; grep docs for `7420` and update.

### Task 13: Discovery responder

**Files:**
- Create: `gui/internal/remoteserver/discovery.go`, `discovery_test.go`
- Modify: `config.go` (`Discovery *bool \`yaml:"discovery,omitempty"\``, default true), `server.go` (start/stop responder with the server), `gui/rpc_share.go` + `share-settings.tsx` (toggle "Let other machines find this one")

**Interfaces:**
- Produces: `const DiscoveryPort = 7421`; `type DiscoveryReply struct { V int \`json:"v"\`; ServerID string \`json:"server_id"\`; Name string \`json:"name"\`; Host string \`json:"host"\`; Port int \`json:"port"\`; Fingerprint string \`json:"fp"\`; AppVersion string \`json:"app_version"\`; Nonce string \`json:"nonce"\`; Approval bool \`json:"approval"\` }` (Approval = GUI host with an Approver); `func EncodeProbe(nonce [16]byte) []byte` (magic + nonce + zero padding to 512); `type Responder`, `func StartResponder(ctx, listenUDP func() (net.PacketConn, error), info func() DiscoveryReply, allow func(ip string) bool) (*Responder, error)`, `Close()`. Per-IP limit 5 replies / 10 s.
- [ ] **Step 1: Failing tests** using a loopback PacketConn (inject `listenUDP`): valid probe → reply with echoed nonce and correct port; probe < 512 bytes → no reply; wrong magic → no reply; disallowed source (inject `allow` false) → no reply; 6th probe in 10 s from one IP → no reply; reply size ≤ 512.
- [ ] **Step 2–4:** fail → implement → pass; headless build passes.

### Task 14: Discovery client and Settings list

**Files:**
- Create: `gui/internal/remoteclient/discovery.go`, `discovery_test.go`, `gui/internal/remoteclient/tailscale.go` (+ test)
- Modify: `gui/rpc_environments.go` (`StartDiscovery() error`, `StopDiscovery()`, `Discovered() []DiscoveredServer`, event `env:discovered`)
- Create: `gui/frontend/src/features/environments/discovered-list.tsx` (+ test); Modify: `environments-settings.tsx`

**Interfaces:**
- Produces: `type DiscoveredServer struct { ServerID, Name, Address, Fingerprint, AppVersion, Via string; Approval, Paired, Reachable bool; LastSeen time.Time }` (`Via`: "lan"|"tailscale"; `Address` = bind host:port, or probed IP:port when the bind host is a wildcard; `Reachable=false` when bind host is specific and not the probed IP → UI label "LAN only"); `func TailscalePeers(ctx) ([]netip.Addr, error)` via `tailscale status --json` (online peers' first 100.x IPv4; missing binary → `ErrNoTailscale`); `func ProbeTargets(ifaces) []netip.AddrPort` (directed broadcast of each up private IPv4 + peers, port 7421).
- Behavior: `StartDiscovery` is idempotent, probes every 5 s, prunes after 15 s, stops on `StopDiscovery` or when the settings pane unmounts (frontend calls Stop in `onCleanup`); also stops automatically after 10 min without a Start refresh as a safety net.
- UI: section "Found on your network" with name, address, via badge, "Paired" badge or **Pair** button; Pair → `Approval` true → approval flow (Task 11 guest view); false → code entry (`AddWithCode`). Note line when `ErrNoTailscale`: "Tailscale not found — showing LAN only".
- [ ] **Step 1: Failing tests:** `TestProbeTargetsPrivateOnly` (public iface excluded); `TestTailscalePeersParse` (fixture JSON, offline peer excluded); `TestDiscoverCollectsAndExpires` with fake responder + fake clock; `TestPairedFlagByServerID`; frontend: list renders entries, Pair branches by `approval`, Stop called on unmount, no Start when pane not visible.
- [ ] **Step 2–4:** fail → implement → pass.

## Phase D — Deeplinks

### Task 15: `fabrik://` registration and in-app handling

**Files:**
- Modify: `gui/build/windows/nsis/project.nsi` (+ `wails_tools.nsh` usage) install/uninstall, `gui/build/darwin/Info.plist` + `Info.dev.plist` (`CFBundleURLTypes` scheme `fabrik`), `gui/build/linux/desktop` (`MimeType=x-scheme-handler/fabrik;`, `Exec=… %u`), `gui/build/linux/nfpm/scripts/postinstall.sh` (`update-desktop-database`/`xdg-mime default` if present), `gui/build/config.yml` (`protocols: [{scheme: fabrik, description: "Fabrik link"}]`)
- Create: `gui/deeplink.go` (!headless), `gui/deeplink_test.go`; Modify: `gui/main.go` (SingleInstance `UniqueID: "io.fabrik.gui"`, `OnSecondInstanceLaunch`, cold-start `os.Args`, `events.Common.ApplicationLaunchedWithUrl`)
- Create: `gui/frontend/src/features/environments/deeplink-handler.ts` (+ test)

**Interfaces:**
- Produces: `func extractDeepLink(args []string) (string, bool)` (first arg with `fabrik://` prefix, case-insensitive scheme); `func (a *App) handleDeepLink(raw string)` → focus/show window, emit `deeplink:open {url}`; queue the URL until the frontend signals ready (`EnvironmentService.DeepLinkReady()` returns and clears pending links) so cold-start links are not lost.
- Frontend: `pair` host → open Settings → Environments with pair dialog prefilled from `ParsePairLink`-equivalent parse (`EnvironmentService.ParsePairLink(raw) (PairLinkView, error)` — add it), showing host, fingerprint (short form) and **Pair**; nothing pairs until clicked. Other/malformed → toast "Unsupported Fabrik link".
- [ ] **Step 1: Failing tests:** `TestExtractDeepLink` (args with flags, uppercase scheme, none); `TestDeepLinkQueuedUntilReady`; frontend: event opens dialog prefilled and does not call `Add` until click; malformed → toast.
- [ ] **Step 2–4:** fail → implement → pass. Manual check (controller notes for user): install build, click a link in a browser.

## Phase E — Live mirroring

### Task 16: Wiki builds — adopt foreign runs + snapshot

**Files:**
- Modify: engine wiki build run tracking (where `WikiStartBuild` spawns the build; `cli/canvasapi` or `gui/rpc_workspace.go`), add `WorkspaceService.WikiActiveBuilds() ([]WikiBuildSnapshot, error)`
- Modify: `gui/frontend/src/features/overview/wiki-build-store.ts` (+ tests)

**Interfaces:**
- Produces: `type WikiBuildSnapshot struct { RepoPath, RunID, Mode, Provider, Model, Stage, CurrentSlug, CurrentTitle string; TotalPages, CompletedPages int; StartedAt time.Time; Pages []WikiBuildPageSnapshot }` registered in a run registry updated from the same progress events; removed on done/error/cancel. Store: `hydrateWikiBuilds()` called on init, env switch and `env:resync`; `handleProgress` creates state for unknown runs (`mode` from event or snapshot) instead of returning.
- [ ] **Step 1: Failing tests:** Go: registry has the run while active and not after done. FE: `adopts a run started elsewhere` (progress for unknown run → state created, activity shown); `does not duplicate own run` (local start then events with same run id → one entry); `hydrate restores mid-run state`; `resync rehydrates`.
- [ ] **Step 2–4:** fail → implement → pass; filter + classification entries from Task 2/5 for `WikiActiveBuilds`.

### Task 17: Chats — live list and adopted streams

**Files:**
- Modify: `gui/rpc_chat.go` (`ChatService.ListActiveSessions() ([]ActiveChatSession, error)`; ensure a `canvas-board-changed` or new `canvas-chat-session-created` event fires on Start), frontend `features/chats/use-chats-threads.ts`, `stores/chat-activity-store.ts` (+ tests)

**Interfaces:**
- Produces: `type ActiveChatSession struct { SessionID, BoardID, RepoPath, Title, Provider string; StartedAt time.Time }`. Chats list refreshes on session-created events; chat-activity adopts patches for unknown sessions (shows activity marker); opening such a chat loads transcript + `ActiveTurn` then streams.
- [ ] **Step 1: Failing tests:** session created by another GUI appears in list without manual refresh; patch for unknown session marks it active; opening hydrates from `ActiveTurn`; own session not duplicated.
- [ ] **Step 2–4:** fail → implement → pass.

### Task 18: Flows and queue — adopt + snapshot

**Files:**
- Modify: `gui/rpc_workflows.go` (`WorkflowService.ListActiveRuns() ([]canvasapi.CanvasWorkflowRun, error)`), `stores/flow-store-active-runs.ts`, `stores/queue-store-listeners.ts` (+ tests)
- [ ] **Step 1: Failing tests:** step-stream for unknown run creates an active run entry; hydrate on init/env switch/resync; queue job started remotely appears via existing board refresh (add test proving it; fix if it fails); no duplicates.
- [ ] **Step 2–4:** fail → implement → pass.

### Task 19: Terminals — sessions from other GUIs

**Files:**
- Modify: `stores/terminal-store/*` (+ tests), terminal dock component that lists tabs

**Interfaces:**
- Behavior: on init/env switch/resync and on `terminal-state` events for unknown sessions, create a tab (title from session, `customTitle=false`) for sessions of the current repo; opening loads `Buffer` then streams output; closing the tab only detaches unless the user picks "Close session" (verify existing close semantics; if closing a tab kills the session today, keep that for own tabs but adopted tabs detach). Full control: typing/resizing allowed (permission `terminal` gates it remotely, Task 8).
- [ ] **Step 1: Failing tests:** state event for unknown session in current repo adds exactly one tab; reload restores it once; buffer replay before live output; own tab not duplicated.
- [ ] **Step 2–4:** fail → implement → pass.

### Task 20: Connected devices indicator

**Files:**
- Modify: `gui/internal/remoteserver/server.go` (`ConnectedDevices() []ConnectedDevice` from `conns`; callback on register/unregister), `gui/rpc_share.go` (`ShareState.Connected []ConnectedDevice`, publish on change), frontend footer indicator component in `features/environments/` (+ tests)

**Interfaces:**
- Produces: `type ConnectedDevice struct { DeviceID, Name, IP string; Since time.Time }` (one entry per device even with several connections). Footer shows "N connected" only while sharing and N>0; hover lists names.
- [ ] **Step 1: Failing tests:** Go: connect two conns of one device + one of another → 2 entries; disconnect updates. FE: indicator hidden at 0, shows "2 connected", tooltip names.
- [ ] **Step 2–4:** fail → implement → pass.

## Phase F — Footer switcher

### Task 21: Switcher at the left of the footer

**Files:**
- Modify: `gui/frontend/src/features/workspace/header-bar.tsx` (remove `EnvSwitcher`), `features/workspace/footer-bar.tsx` (leftmost slot; place the Task 20 indicator right after it), `features/environments/env-switcher.tsx` (compact variant: status dot, truncated name max 16ch, chevron; menu opens upward) + tests
- [ ] **Step 1: Failing tests:** footer renders switcher first; header no longer renders it; menu has `data-side="top"` (or equivalent placement prop); existing switcher tests pass against the footer.
- [ ] **Step 2–4:** fail → implement → pass.

### Task 22: Docs and end-to-end

**Files:**
- Modify: `docs/REMOTE.md`, `README.md` (permissions, approval pairing, discovery, deeplinks, random port, firewall note: Windows prompts for UDP 7421 on first share)
- Modify: `gui/remote_e2e_test.go`: `TestE2EScopedGuest` — host with projects A (allowed) and B; guest paired via approval with `work` + Projects [A]: ListProjects shows only A; `ChatService.Start(boardOfB)` denied; events from B not received; tighten to `view` mid-session → next write denied.
- [ ] **Step 1:** write the e2e test → run → FAIL until wiring complete; **Step 2:** fix gaps; **Step 3:** full verification: `go test ./internal/... ./cmd/...`, `go test -skip TestParityGraphV3 .`, headless build, `bun test`, `bun run check`, WSL Linux run of `./internal/remoteserver/...` and headless e2e.
