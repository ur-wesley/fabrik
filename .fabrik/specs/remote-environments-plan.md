# Remote Environments Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Pair the Fabrik GUI with other machines (VPS via headless `fabrik-server`, or another PC's GUI via "Share this machine") over Tailscale/LAN, and use every GUI screen against them securely.

**Architecture:** Server logic lives in Wails-free `gui/internal/remoteserver` (bind policy, TLS + pinning, pairing, device tokens, reflection dispatcher, event broadcaster with replay, path guard, audit). Two hosts start it: the GUI (in-process, same service instances) and `fabrik-server` (the `gui` package built with `-tags headless`, `CGO_ENABLED=0`). The GUI's `gui/internal/remoteclient` keeps pinned WebSocket connections to every paired environment. The frontend routes every service call through a generated proxy that picks local Wails bindings or `EnvironmentService.Invoke`.

**Tech Stack:** Go 1.27, Wails v3.1, `github.com/coder/websocket` (already in go.sum), `github.com/zalando/go-keyring`, `github.com/mdp/qrterminal/v3` (terminal QR), `qrcode` npm (GUI QR), SolidJS + Vite + bun.

**Spec:** `.fabrik/specs/remote-environments.md`

## Global Constraints

- All server state in `<canvasapi.GlobalDir()>/server/` (dir 0700, files 0600): `config.yaml`, `cert.pem`, `key.pem`, `devices.json`, `pending-pairs.json`, `audit.log`, `engine.lock`. GUI environments in `<canvasapi.GlobalDir()>/environments.json` (no tokens).
- Default port `7420`. Protocol version `1`. App versions must match on major.minor.
- TLS 1.3 only (`MinVersion: tls.VersionTLS13`). Self-signed ECDSA P-256, validity 10 years. Fingerprint = lowercase hex SHA-256 of leaf DER (64 chars).
- Bind/peer allowlist: loopback, `100.64.0.0/10`, `fd7a:115c:a1e0::/48`, `10.0.0.0/8`, `172.16.0.0/12`, `192.168.0.0/16`, `fc00::/7`. Unspecified (`0.0.0.0`, `::`) and everything else refused. No override flag.
- Pair code: 16 random bytes, base32 (RFC 4648, no padding, lowercase), shown as `fbk-` + code. Expires 10 min, single use. Per-IP: 5 failed redeems in 10 min → that IP gets 429 for 15 min. Global: 20 failed redeems in 10 min → all pending codes invalidated + audit `pair_lockdown`.
- Pair link: `fabrik://pair?u=<url-escaped wss://host:port>&fp=<fingerprint>&c=<fbk-code>`.
- Device token: 32 random bytes, base64url no padding, prefixed `fbt_`. Server stores only lowercase hex SHA-256; compare with `subtle.ConstantTimeCompare`. Client stores in OS keychain service `io.w4y.fabrik.remote`, account = environment id.
- WebSocket: path `/v1/ws`, `Authorization: Bearer <token>` on upgrade; client `hello` within 10 s; read limit 32 MiB per frame; ping every 30 s, close if no pong in 10 s; max 64 in-flight calls per connection (excess → error `busy`).
- Event replay ring: last 5000 events or 10 min, whichever is smaller.
- Client reconnect backoff: 1 s doubling to 30 s, ±20% jitter.
- No Wails import may be reachable from `gui/internal/remoteserver`, `gui/internal/remoteclient`, or any file built with `-tags headless`.
- Repo conventions: `cd gui && go test ./... && go vet ./...`; frontend `cd gui/frontend && bun run test` and `bun run typecheck` (check `package.json` script names). Commit only with user approval (repo is in Conservative profile) — implementers stage nothing; the controller commits.

## Review Focus

1. **Remote revoked while connected:** the live socket must close within 3 s of `devices revoke` (or GUI Revoke) and the client must show `revoked`, not loop reconnecting. Test in Task 8.
2. **Server restarted with a new cert (rotate) or reinstalled:** client must show `pin-mismatch` and never connect. Test in Task 11.
3. **GUI closed for > 10 min while jobs ran:** reconnect gets `resync`, frontend reloads data, no stale "running" job. Tests in Tasks 6 and 11.
4. **Path args escaping roots** (`..`, symlink out of root, other drive letter on Windows, UNC paths): refused before the service runs. Test in Task 5.
5. **Second engine on the same machine** (GUI started while `fabrik-server` runs, or two GUIs): blocking notice, no second scheduler on `canvas.db`. Test in Task 9 and Task 13.

---

### Task 1: Headless build split

**Files:**
- Modify: `gui/app.go`, `gui/main.go`, `gui/window_icon_other.go`, `gui/window_icon_windows.go`, `gui/rpc_desktop.go`, `gui/internal/desktop/notify*.go` (non-test): add `//go:build !headless` (combine with existing OS tags using `&&`).
- Modify: `gui/helpers.go`: move the desktop-notifier aliases (`DesktopNotificationRequest`, `DesktopNotificationClickEvent`, `DesktopOSNotificationStatus`, `EventNameNotificationClicked`) into `gui/rpc_desktop.go` if they reference Wails-dependent files; keep `desktop.EditorInfo`/`FilePreview`/`RepoFileContent`/`RepoBinaryContent` (Wails-free). If `desktop.EventNotificationClicked` is defined in `notify.go`, move the constant into a new untagged `gui/internal/desktop/events.go`.
- Create: `gui/core_services.go` (untagged): `type coreServices struct` holding `Workspace, Issues, Memory, Graph, Git, Terminal, Canvas, Chat, Scheduler, Workflows, Home` + `runner`, `terminals`; `func newCoreServices(ctx context.Context, hub *events.Hub, appVersion string) *coreServices`; `func (c *coreServices) remoteServiceMap(terminalEnabled bool) map[string]any` keyed by Go type name (`"CanvasService"` …), omitting `TerminalService` when disabled; `func (c *coreServices) shutdown()`.
- Create: `gui/remote_denied.go` (untagged): `var remoteDeniedMethods = map[string]bool{...}` — every method on a core service that calls `pickDir`, `pickCLIFile`, `browserOpen`, opens an editor/explorer, or installs/selects the local CLI binary (grep `rpc_workspace.go`, `rpc_git*.go` for `pickDir|pickCLIFile|browserOpen|OpenIn|Reveal|Explorer|Editor`). At minimum: `WorkspaceService.SelectDirectory`, `WorkspaceService.SelectCLIBinary`, `WorkspaceService.ClearCustomCLIPath`.
- Modify: `gui/app.go`: `NewApp` builds `coreServices` and assigns fields from it (App keeps the same exported fields so Wails bindings are unchanged).
- Create: `gui/main_headless.go` (`//go:build headless`): `func main()` that calls `runServerCLI(os.Args[1:])` (defined in Task 10; for now a stub in `gui/server_cli.go` tagged `headless` printing usage and exiting 2).
- Modify: `gui/Taskfile.yml`: task `build:server` → `CGO_ENABLED=0 go build -tags headless -trimpath -ldflags="-s -w" -o bin/fabrik-server .`
- Test: `gui/core_services_test.go`

**Interfaces:**
- Produces: `newCoreServices`, `(*coreServices).remoteServiceMap(bool) map[string]any`, `remoteDeniedMethods`, `(*coreServices).shutdown()`.

- [ ] **Step 1: Write failing tests** `TestRemoteServiceMapNames` (keys exactly `CanvasService, ChatService, GitService, GraphService, HomeService, IssueService, MemoryService, SchedulerService, TerminalService, WorkflowService, WorkspaceService`; `TerminalService` absent when `false`), `TestRemoteDeniedMethodsExist` (every entry `Svc.Method` resolves via `reflect` on the map value).
- [ ] **Step 2:** `cd gui && go test -run 'TestRemote' .` → FAIL (undefined).
- [ ] **Step 3:** Implement as above.
- [ ] **Step 4:** `cd gui && go test ./... && go vet ./...` → PASS. `CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -tags headless -o /dev/null .` → success. Also `GOOS=windows` and `GOOS=darwin`. Bindings unchanged: if `wails3` is on PATH run `wails3 generate bindings -d frontend/bindings` and `git diff --exit-code frontend/bindings`; else note it was skipped.

---

### Task 2: Network policy + TLS certificate

**Files:**
- Create: `gui/internal/remoteserver/netpolicy.go`, `netpolicy_test.go`, `cert.go`, `cert_test.go`

**Interfaces:**
- Produces:
  - `func AllowedIP(ip net.IP) bool`
  - `func ValidateBindAddr(addr string) error` (host must parse as IP and `AllowedIP`; port 1–65535; hostnames rejected with message `bind address must be an IP on loopback, Tailscale or a private LAN`)
  - `func AllowedPeer(remoteAddr string) bool`
  - `func DetectTailscaleIP(ctx context.Context) (string, error)` (runs `tailscale ip -4`, 3 s timeout, validates result is in `100.64.0.0/10`)
  - `func LoadOrCreateCert(dir string, hosts []string) (tls.Certificate, string, error)` (returns cert + fingerprint; creates `cert.pem`/`key.pem` 0600 if missing; SANs from hosts (IPs as IP SANs) + `localhost` + `os.Hostname()`)
  - `func RotateCert(dir string, hosts []string) (string, error)`
  - `func Fingerprint(der []byte) string`
  - `func ServerTLSConfig(cert tls.Certificate) *tls.Config`
  - `func PinnedClientTLSConfig(fingerprint string) *tls.Config` (`InsecureSkipVerify: true` + `VerifyPeerCertificate` comparing `Fingerprint(rawCerts[0])` with constant-time compare; error `ErrPinMismatch`)
  - `var ErrPinMismatch = errors.New("remote certificate does not match the paired fingerprint")`

- [ ] **Step 1: Failing tests:** table `TestAllowedIP` (true: `127.0.0.1`, `::1`, `100.64.0.1`, `100.127.255.254`, `fd7a:115c:a1e0::1`, `10.1.2.3`, `172.16.0.1`, `172.31.255.255`, `192.168.1.10`, `fd00::1`; false: `0.0.0.0`, `::`, `8.8.8.8`, `100.128.0.1`, `172.32.0.1`, `169.254.1.1`, `2001:db8::1`); `TestValidateBindAddr` (ok `100.101.102.103:7420`; err `0.0.0.0:7420`, `example.com:7420`, `10.0.0.1:0`, `10.0.0.1:70000`); `TestAllowedPeer` (`"8.8.8.8:5000"` false, `"[::1]:5000"` true, garbage false); `TestLoadOrCreateCertStable` (second call returns same fingerprint; files mode 0600 on non-Windows); `TestRotateCertChangesFingerprint`; `TestPinnedClientTLS` (httptest TLS server with our cert: correct pin succeeds, wrong pin fails with `ErrPinMismatch` via `errors.Is`); `TestServerTLSMin13`.
- [ ] **Step 2:** `cd gui && go test ./internal/remoteserver/` → FAIL.
- [ ] **Step 3:** Implement.
- [ ] **Step 4:** Tests PASS; `go vet ./internal/remoteserver/`.

---

### Task 3: Device store, pairing codes, audit log

**Files:**
- Create: `gui/internal/remoteserver/devices.go`, `pairing.go`, `audit.go`, matching `_test.go`
- Shared helper: `gui/internal/remoteserver/atomicfile.go` (`writeFileAtomic(path string, data []byte, perm os.FileMode) error`, temp + fsync + rename)

**Interfaces:**
- Produces:
  - `type Device struct { ID, Name, TokenHash string; CreatedAt, LastSeenAt time.Time; LastIP string }` (JSON snake_case)
  - `type DeviceStore struct` — `func OpenDeviceStore(dir string) (*DeviceStore, error)`; `List() []Device` (no TokenHash in returned copies… keep field but `json:"-"` for API output via `PublicDevice`); `Verify(token string) (Device, bool)` (reloads `devices.json` when mtime changed); `Touch(id, ip string, at time.Time)`; `Revoke(id string) error` (`ErrUnknownDevice`); `add(name, deviceID string) (token string, Device, error)` (unexported, used by pairing)
  - `type PairCodes struct` — `func OpenPairCodes(dir string) *PairCodes`; `Create(now time.Time) (code string, expires time.Time, error)` (persists hash + expiry into `pending-pairs.json` so the `fabrik-server pair` CLI process and the running server share codes); `Redeem(code, deviceName, deviceID, ip string, now time.Time, devices *DeviceStore) (token string, Device, error)`; errors `ErrPairInvalid`, `ErrPairRateLimited`
  - `type Audit struct` — `func OpenAudit(dir string) (*Audit, error)`; `Log(event string, fields map[string]any)` (JSON line with `at` RFC3339Nano + `event`; never logs tokens or codes); `Close() error`
- Device ID from the client is a UUID; re-pairing with an existing device ID replaces that device's token.

- [ ] **Step 1: Failing tests:** `TestPairRedeemOnce` (second redeem → `ErrPairInvalid`); `TestPairExpires` (now+10m+1s → invalid); `TestPairCrossProcess` (Create via one `OpenPairCodes`, redeem via a fresh `OpenPairCodes` on same dir); `TestPairPerIPRateLimit` (5 wrong codes from `10.0.0.5` → 6th call even with a valid code returns `ErrPairRateLimited`; other IP still works; after 15 min works); `TestPairGlobalLockdown` (20 wrong from varied IPs → previously valid code now invalid); `TestVerifyToken` (token from redeem verifies; altered last char fails; store file contains no plaintext token); `TestRevokeReloads` (revoke via second `OpenDeviceStore` instance → first instance `Verify` false after mtime change); `TestAuditNoSecrets` (log fields with `token` key are dropped/redacted); file modes 0600 (skip on Windows).
- [ ] **Step 2:** run → FAIL. **Step 3:** implement. **Step 4:** PASS.

---

### Task 4: Reflection dispatcher

**Files:**
- Create: `gui/internal/remoteserver/dispatch.go`, `dispatch_test.go`

**Interfaces:**
- Produces:
  - `type Dispatcher struct`; `func NewDispatcher(services map[string]any, denied map[string]bool) *Dispatcher`
  - `func (d *Dispatcher) Has(method string) bool`; `Methods() []string` (sorted `Svc.Method`, exported methods only, denied excluded)
  - `func (d *Dispatcher) Call(ctx context.Context, method string, args []json.RawMessage) (json.RawMessage, error)`
  - `var ErrUnknownMethod`, `ErrBadArgs`
- Rules: first param `context.Context` is injected (not counted in args); arg count must match exactly (else `ErrBadArgs`); JSON `null` for pointer/slice/map → zero value; returns supported: `()`, `(error)`, `(T)`, `(T, error)`; a returned non-nil error becomes the call error (message preserved); panics are recovered into an error `internal error in <method>` and logged.

- [ ] **Step 1: Failing tests** with a fake service (`Echo(s string) string`, `Add(a, b int) (int, error)`, `Fail() error`, `WithCtx(ctx context.Context, n int) int`, `Ptr(p *struct{X int}) int`, `Boom()` panics): call each; unknown method → `ErrUnknownMethod`; denied method → `ErrUnknownMethod`; wrong arg count / wrong type → `ErrBadArgs`; `Methods()` excludes unexported and denied; ctx cancellation visible inside `WithCtx`.
- [ ] **Step 2–4:** FAIL → implement → PASS.

---

### Task 5: Path guard + generated path-arg table

**Files:**
- Create: `gui/internal/remoteserver/pathguard.go`, `pathguard_test.go`
- Create: `gui/cmd/gen-remote-pathargs/main.go` (go/ast over `gui/rpc_*.go`)
- Create (generated): `gui/remote_pathargs_gen.go` (untagged, `package main`, `//go:generate go run ./cmd/gen-remote-pathargs`)
- Test: `gui/remote_pathargs_test.go` (regenerate into temp, compare bytes → fails when stale)

**Interfaces:**
- Produces:
  - `type PathGuard struct { Roots []string }`; `func NewPathGuard(roots []string) (*PathGuard, error)` (roots must be absolute, exist, are `EvalSymlinks`-resolved; created if missing with 0700)
  - `func (g *PathGuard) CheckPath(p string) error` — absolute: resolve symlinks of the longest existing prefix, must be within a root (case-insensitive on Windows, reject UNC `\\` and other-volume paths); relative: must satisfy `filepath.IsLocal`. Empty string allowed.
  - `type PathArgs map[string][]int` — method → indexes of string params that are paths
  - `func (g *PathGuard) CheckArgs(method string, args []json.RawMessage, table PathArgs) error` — checks indexed string args; and for every arg that decodes to a JSON object (recursively, incl. arrays), checks string values whose key is one of `repo, repo_path, repoPath, repo_root, root, cwd, dir, path, file_path, workdir, worktree_path`.
  - `var ErrPathOutsideRoots`
  - Generated: `var remotePathArgs = remoteserver.PathArgs{ "WorkspaceService.ProjectOverview": {0}, ... }` — a param is a path when its name (case-insensitive) is one of `repo, repopath, reporoot, root, dir, path, cwd, workdir, initialdir, fallbackroot, projectroot, reldir, filepath, relpath`.

- [ ] **Step 1: Failing tests:** inside root ok; `root/../etc` refused; symlink inside root pointing outside refused (skip on Windows if symlink creation fails); relative `a/b` ok, `../x` refused; Windows-only: `D:\x` when root on `C:` refused, `\\server\share` refused, case-different root prefix ok; `CheckArgs` refuses nested `{"repo_path":"/etc"}`; generator test asserts `remotePathArgs["WorkspaceService.ProjectOverview"]` contains `0` and file is up to date.
- [ ] **Step 2–4:** FAIL → implement → `go generate ./...` in `gui` → PASS.

---

### Task 6: Event broadcaster with replay

**Files:**
- Create: `gui/internal/remoteserver/broadcast.go`, `broadcast_test.go`

**Interfaces:**
- Produces:
  - `type Event struct { Seq uint64 \`json:"seq"\`; Name string \`json:"name"\`; Data json.RawMessage \`json:"data"\`; At time.Time \`json:"-"\` }`
  - `func NewBroadcaster(maxEvents int, maxAge time.Duration) *Broadcaster`
  - `func (b *Broadcaster) Emit(name string, data any)` (satisfies `events.Emitter`; marshal errors dropped + logged)
  - `func (b *Broadcaster) Subscribe(sinceSeq uint64) (replay []Event, live <-chan Event, resync bool, cancel func())` — `sinceSeq == 0` → no replay, no resync; seq older than oldest retained → `resync=true`, empty replay. Slow subscriber (channel buffer 1024 full) is dropped: channel closed, so the connection forces a client resume.
  - `func (b *Broadcaster) LastSeq() uint64`

- [ ] **Step 1: Failing tests:** seq monotonic; replay after N; resync when ring overflowed (maxEvents=3); resync by age (inject clock: `b.now func() time.Time`); slow subscriber closed; concurrent Emit race-free (`go test -race` if CGO available, else skip note).
- [ ] **Step 2–4:** FAIL → implement → PASS.

---

### Task 7: Protocol types + server (HTTP, pairing endpoint, WebSocket)

**Files:**
- Create: `gui/internal/remoteserver/protocol.go` (frame types, shared by client), `server.go`, `server_test.go`, `config.go`, `config_test.go`

**Interfaces:**
- Consumes: Tasks 2–6.
- Produces:
  - `const ProtocolVersion = 1`
  - Frames (JSON, `type` discriminator): `Hello{Type:"hello", Protocol int, AppVersion string, ServerID string}`, `Call{Type:"call", ID string, Method string, Args []json.RawMessage}`, `Result{Type:"result", ID string, OK bool, Value json.RawMessage, Error string}`, `Cancel{Type:"cancel", ID string}`, `EventFrame{Type:"event", Seq uint64, Name string, Data json.RawMessage}`, `Resume{Type:"resume", SinceSeq uint64}`, `Resync{Type:"resync", LastSeq uint64}`, `Bye{Type:"bye", Reason string}` (reasons: `revoked`, `version-mismatch`, `shutdown`)
  - `func CompatibleVersions(a, b string) bool` (major.minor equal; `dev` compatible only with `dev`)
  - `type Config struct { Addr string; Roots []string; Terminal bool }` + `LoadConfig(dir) (Config, error)` / `SaveConfig(dir, Config) error` (`config.yaml`; defaults: `Roots: [~/fabrik-projects]`, `Terminal: true`, `Addr: ""`)
  - `type Deps struct { Dispatcher *Dispatcher; Broadcaster *Broadcaster; PathArgs PathArgs; AppVersion string }`
  - `func New(dir string, cfg Config, deps Deps) (*Server, error)` — opens cert, devices, pair codes, audit, path guard
  - `func (s *Server) Start(ctx context.Context) error` (validates `cfg.Addr` via `ValidateBindAddr`; listener wraps accept with `AllowedPeer` drop; TLS via `ServerTLSConfig`)
  - `func (s *Server) Addr() string`, `Fingerprint() string`, `URL() string` (`wss://host:port`), `Close() error` (sends `Bye{shutdown}`), `PairLink(code string) string`, `CreatePairCode() (string, time.Time, error)`, `Devices() []PublicDevice`, `RevokeDevice(id string) error` (closes that device's sockets with `Bye{revoked}`)
  - HTTP: `POST /v1/pair` body `{code, device_name, device_id}` → `200 {token, device:{...}, server_id}`; 400 bad JSON, 403 invalid code, 429 rate limited. `GET /v1/ws` (401 bad token; audit `auth_fail`). Everything else 404. Request body limit 64 KiB on `/v1/pair`.
  - Connection loop: wait `Hello` ≤10 s; reply `Hello`; on incompatible → `Bye{version-mismatch}` close. `Resume` → replay or `Resync`. Each `Call` runs in its own goroutine with a ctx cancelled by `Cancel{id}` or disconnect, after `PathGuard.CheckArgs`; max 64 in-flight → `Result{OK:false, Error:"busy"}`. Built-in call `$server.RevokeSelf` (no args, handled by the server, not the dispatcher) revokes the calling device and closes with `Bye{revoked}`. Revocation watcher: every 1 s check that the connection's device still verifies; if not → `Bye{revoked}` + close. `Touch` device on connect.

- [ ] **Step 1: Failing tests** (in-process server on `127.0.0.1:0`, fake services): pair → token; ws with bad token 401; hello/version mismatch gets `Bye{version-mismatch}`; call `Echo` returns value; call with path outside root refused with `path outside allowed roots`; unknown method error; cancel propagates ctx cancel; 65th concurrent call gets `busy`; emitted event arrives as `EventFrame`; reconnect with `Resume{seq}` replays missed events; revoke closes socket with `Bye{revoked}` within 3 s; `$server.RevokeSelf` revokes the caller; `ValidateBindAddr` failure from `Start` with `0.0.0.0:0`; config round-trip.
- [ ] **Step 2–4:** FAIL → implement → PASS (`go test ./internal/remoteserver/ -count=1`).

---

### Task 8: Engine lock

**Files:**
- Create: `gui/internal/remoteserver/enginelock.go`, `enginelock_test.go` (+ `enginelock_windows.go` / `enginelock_unix.go` for the OS lock primitive: `LockFileEx` on Windows, `flock` on unix, both via `golang.org/x/sys`)

**Interfaces:**
- Produces: `type LockInfo struct { PID int; Host string; Kind string /* "gui"|"server" */; Since time.Time }`; `func AcquireEngineLock(dir, kind string) (release func(), holder LockInfo, err error)`; `var ErrEngineLocked`. Holder info is written into the lock file after acquiring; on `ErrEngineLocked` the returned `holder` is read from the file.

- [ ] **Step 1: Failing tests:** acquire → second acquire (same process, separate fd) fails with `ErrEngineLocked` and holder.Kind == first kind; after release, acquire succeeds; stale file without held lock is acquirable.
- [ ] **Step 2–4:** FAIL → implement → PASS (verify Linux cross-compile: `GOOS=linux CGO_ENABLED=0 go vet ./internal/remoteserver/`).

---

### Task 9: `fabrik-server` CLI

**Files:**
- Create: `gui/server_cli.go` (`//go:build headless`, replaces Task 1 stub), `gui/server_host.go` (untagged: `func startRemoteServer(ctx context.Context, core *coreServices, hub *events.Hub, appVersion string, cfg remoteserver.Config) (*remoteserver.Server, *remoteserver.Broadcaster, error)` — creates broadcaster, adds it as a hub target (see Task 12 multi-emitter; in headless the broadcaster is the only target), dispatcher from `core.remoteServiceMap(cfg.Terminal)` + `remoteDeniedMethods`, `remotePathArgs`)
- Create: `gui/internal/remoteserver/service_unit.go`, `service_unit_test.go`
- Test: `gui/server_cli_test.go` (`//go:build headless`), run with `go test -tags headless -run TestServerCLI .`

**Interfaces:**
- Consumes: Tasks 1–8.
- Produces CLI (stdlib `flag`, subcommands):
  - `fabrik-server start [--addr ip:port] [--root dir]... [--no-terminal]` — loads config, flags override and are saved; if `--addr` empty and config empty → `DetectTailscaleIP` + `:7420`, else error `no --addr given and Tailscale not found; pass --addr <LAN-or-Tailscale-IP>:7420`. Acquires engine lock (`kind=server`), `canvasapi.SchedulerRecoverOrphans()`, `canvasapi.CanvasStartFlowTriggerManager(ctx, "server", 0)`, `canvasapi.SetFlowNotifyHandler` → emit `canvas:flow-notify` (use existing `CanvasEventFlowNotify` const) to hub. Prints URL + fingerprint. Graceful shutdown on SIGINT/SIGTERM: server Close, `core.shutdown()`, `canvasapi.CanvasStopFlowTriggerManager()`, `canvasapi.Shutdown()`, release lock.
  - `fabrik-server pair` — creates code via `OpenPairCodes` (works whether or not the server runs; warns if not running), reads URL/fingerprint from `config.yaml` + cert, prints link, plain block (URL, fingerprint, code, expiry) and terminal QR of the link (`qrterminal.GenerateHalfBlock`).
  - `fabrik-server devices list` (table: id, name, created, last seen, last IP) / `devices revoke <id>`
  - `fabrik-server cert rotate` (warns all devices must re-pair)
  - `fabrik-server status` (config, fingerprint, whether engine lock held + holder, device count)
  - `fabrik-server service install|uninstall` — uses `service_unit.go`:
    - `func ServiceUnit(goos, exePath string, args []string) (path string, content string, err error)` — linux: `~/.config/systemd/user/fabrik-server.service` (`Restart=on-failure`, `ExecStart=<exe> start`); darwin: `~/Library/LaunchAgents/io.w4y.fabrik.server.plist` (`RunAtLoad`, `KeepAlive`); windows: returns the `schtasks /Create /TN FabrikServer /SC ONLOGON /RL LIMITED /TR "<exe> start" /F` command line as content and empty path.
    - install writes the file and runs `systemctl --user daemon-reload && systemctl --user enable --now fabrik-server` / `launchctl load -w` / `schtasks`; prints `loginctl enable-linger $USER` hint on linux.
  - `fabrik-server version`
- [ ] **Step 1: Failing tests:** `TestServiceUnitLinux/Darwin/Windows` (content contains exe path and `start`); `TestServerCLIPairWithoutServer` (temp `FABRIK_DATA_DIR`, run `runServerCLI([]string{"pair"})` with a config holding `127.0.0.1:7420` → output contains `fabrik://pair?` and `fbk-`); `TestServerCLIStartRejectsPublicAddr`.
- [ ] **Step 2–4:** FAIL → implement → PASS; `CGO_ENABLED=0 GOOS=linux go build -tags headless -o /dev/null .` succeeds.

---

### Task 10: Release + install script

**Files:**
- Modify: `.github/workflows/release.yml` — new job `build-server` (ubuntu runner, matrix `linux/amd64`, `linux/arm64`, `darwin/amd64`, `darwin/arm64`, `windows/amd64`): build frontend not needed; `cd gui && CGO_ENABLED=0 GOOS=$os GOARCH=$arch go build -tags headless -trimpath -ldflags="-s -w -X main.AppVersion=${VERSION}" -o dist/fabrik-server-$os-$arch[.exe] .`; upload; add to `release` job `needs` and assets.
- Modify: CI workflow (the one running `go test` for gui; find under `.github/workflows/`) — add step `CGO_ENABLED=0 GOOS=linux go build -tags headless -o /dev/null .` and `go test -tags headless -run TestServerCLI .`.
- Create: `install/fabrik-server.sh` (detect os/arch, download latest release asset from GitHub `ur-wesley/fabrik`, install to `~/.local/bin/fabrik-server`, `chmod +x`, print next steps: `fabrik-server start --addr <ip>:7420`, `fabrik-server service install`, `fabrik-server pair`).
- [ ] Verify: `actionlint` if available, else YAML parse with `python -c "import yaml,sys;yaml.safe_load(open(sys.argv[1]))" .github/workflows/release.yml`; `bash -n install/fabrik-server.sh`.

---

### Task 11: GUI remote client

**Files:**
- Create: `gui/internal/remoteclient/envstore.go`, `keychain.go`, `pairlink.go`, `conn.go`, `client_test.go`

**Interfaces:**
- Consumes: `remoteserver` protocol types, `PinnedClientTLSConfig`, `CompatibleVersions`, `ProtocolVersion`.
- Produces:
  - `type Environment struct { ID, Name, URL, Fingerprint, DeviceID, ServerID string; AddedAt time.Time }`
  - `type EnvStore struct` — `OpenEnvStore(path string) (*EnvStore, error)`; `List() []Environment`; `Get(id)`; `Put(Environment) error`; `Delete(id) error` (atomic write, 0600)
  - `type TokenStore interface { Get(envID string) (string, error); Set(envID, token string) error; Delete(envID string) error }`; `func NewKeychainTokenStore() TokenStore` (go-keyring, service `io.w4y.fabrik.remote`); `func NewMemoryTokenStore() TokenStore` (tests)
  - `type PairLink struct { URL, Fingerprint, Code string }`; `func ParsePairLink(s string) (PairLink, error)` (accepts the full `fabrik://pair?...` link; validates `wss://` scheme, 64-hex fingerprint, `fbk-` code)
  - `func Pair(ctx context.Context, link PairLink, deviceName, deviceID string) (token string, serverID string, err error)` (POST `/v1/pair` over pinned TLS)
  - `type Status string` consts `connecting, connected, reconnecting, offline, version-mismatch, pin-mismatch, revoked`
  - `type Conn struct`; `func Dial(env Environment, token string, appVersion string, onEvent func(remoteserver.EventFrame), onStatus func(Status, string), onResync func()) *Conn` (starts background loop: dial with backoff per Global Constraints; send `Hello`, then `Resume{lastSeq}`; terminal statuses `version-mismatch`, `pin-mismatch`, `revoked` stop reconnecting; a 401 on upgrade → `revoked`)
  - `func (c *Conn) Invoke(ctx context.Context, method string, args []json.RawMessage) (json.RawMessage, error)` (error `ErrNotConnected` when offline — no queueing; ctx cancel sends `Cancel`)
  - `func (c *Conn) Status() Status`; `Close()`
- [ ] **Step 1: Failing tests** against a real in-process `remoteserver.Server` on `127.0.0.1:0` (fake services): `ParsePairLink` valid/invalid table; pair + dial + invoke Echo; wrong fingerprint → status `pin-mismatch` and no further dials; server version `9.9.0` vs client `2.1.0` → `version-mismatch`; revoke → `revoked`; server restart (Close + new Server same dir/port) → client goes `reconnecting` then `connected` and receives events emitted after reconnect plus replayed missed ones; ring overflow while disconnected → `onResync` called; `EnvStore` round-trip; token never written to env file.
- [ ] **Step 2–4:** FAIL → implement → PASS.

---

### Task 12: GUI EnvironmentService + event routing

**Files:**
- Create: `gui/rpc_environments.go` (`//go:build !headless`), `gui/rpc_environments_test.go`
- Create: `gui/internal/events/multi.go` — `type Multi struct` with `Add(Emitter) (remove func())`, `Emit` fans out (used by hub target so GUI emits reach both Wails and the share broadcaster)
- Modify: `gui/app.go` — register `Environments` service; at startup connect to every stored environment.

**Interfaces:**
- Consumes: Task 11.
- Produces (Wails RPC, all JSON-friendly):
  - `type EnvironmentView struct { ID, Name, URL, Fingerprint string; Status string; StatusDetail string; ServerVersion string; Active bool; Local bool }`
  - `List() []EnvironmentView` (`local` first, always present, `Local: true`)
  - `Add(pairLink string, name string) (EnvironmentView, error)` (device name = `os.Hostname()`, device id = persistent UUID in `<GlobalDir>/device-id`)
  - `Rename(id, name string) error`, `Forget(id string) error` (best-effort `Invoke("$server.RevokeSelf")` with 3 s timeout if connected, then delete token + env regardless), `SetActive(id string) error` (persists in `<GlobalDir>/environments.json` field `active`), `Active() string`
  - `Invoke(envID, method, argsJSON string) (string, error)` (argsJSON = JSON array; returns raw JSON result; refuses `envID == "local"`)
  - Events: `env:status` `{id, status, detail}` for every env; remote `EventFrame`s re-emitted with their original `Name`/data **only for the active env**; remote `canvas:flow-notify` events from **any** env → local `desktop.Notifier.NotifyOS` with `Subtitle: "<env name> · Flows"`; `onResync` for the active env → emit `env:resync` `{id}`.
- [ ] **Step 1: Failing tests** (inject a fake `connFactory`): List always has local first; SetActive unknown id error; event from inactive env not re-emitted but flow-notify still notifies; `env:resync` emitted for active env; Invoke on local refused.
- [ ] **Step 2–4:** FAIL → implement → PASS.

---

### Task 13: GUI host mode ("Share this machine") + engine lock + tray

**Files:**
- Create: `gui/rpc_share.go` (`//go:build !headless`), `gui/rpc_share_test.go`
- Modify: `gui/app.go` (engine lock at `NewApp`; share auto-start), `gui/main.go` (tray + close-to-tray)

**Interfaces:**
- Consumes: `startRemoteServer` (Task 9), `AcquireEngineLock` (Task 8), `events.Multi` (Task 12).
- Produces (Wails RPC):
  - `type ShareState struct { Enabled bool; Running bool; Addr string; URL string; Fingerprint string; Error string; Roots []string; Terminal bool; SuggestedAddrs []string }` (`SuggestedAddrs`: Tailscale IP first, then private LAN IPs of up interfaces, each with `:7420`)
  - `GetShareState() ShareState`, `SetSharing(enabled bool, addr string) (ShareState, error)` (persists in server `config.yaml` + `share_enabled` flag in the same file), `SetShareRoots(roots []string) (ShareState, error)`, `SetShareTerminal(on bool) (ShareState, error)`, `CreatePairCode() (PairCodeView, error)` with `PairCodeView{ Link, Code string; ExpiresAt time.Time }`, `ListDevices() []remoteserver.PublicDevice`, `RevokeDevice(id string) error`, `EngineLockConflict() *remoteserver.LockInfo` (non-nil when the GUI could not take the lock)
  - Engine lock: `NewApp` calls `AcquireEngineLock(dir, "gui")`. On `ErrEngineLocked`: do **not** call `RecoverOrphans`/start flow triggers/scheduler; store holder; frontend shows blocking notice (Task 15) with the holder's kind/PID. Release on `Shutdown`.
  - Event: `share:state` on every change.
  - Tray (Wails v3 `app.SystemTray.New()`): menu Open Fabrik / Sharing: On|Off (toggle) / Quit. When sharing is enabled, window close hook cancels close and hides the window; Quit calls `app.Quit()`. When sharing is off, close behaves as today.
- [ ] **Step 1: Failing tests:** SetSharing with `0.0.0.0:7420` → error and Running false; SetSharing on `127.0.0.1:0` → Running, URL `wss://127.0.0.1:<port>`, fingerprint 64 hex; CreatePairCode link parses with `remoteclient.ParsePairLink`; a `remoteclient` paired against it can invoke `CanvasService.ListProjects` (with `FABRIK_DATA_DIR` temp + `FABRIK_CANVAS_FAKE=1`); SetSharing(false) closes sockets; second `AcquireEngineLock("gui")` in-test reports conflict.
- [ ] **Step 2–4:** FAIL → implement → PASS. Manual: run GUI, enable sharing, close window → tray icon remains, Quit exits.

---

### Task 14: Frontend service proxy

**Files:**
- Create: `gui/frontend/scripts/gen-remote-services.ts` (bun) → writes `gui/frontend/src/lib/api/services.gen.ts`
- Create: `gui/frontend/src/lib/api/env-runtime.ts` (+ `.test.ts`)
- Modify: the 15 files in `gui/frontend/src/lib/api/` that import services from `bindings/github.com/ur-wesley/fabrik/gui/index.js` → import the same names from `./services.gen` (type/model imports unchanged).
- Modify: `gui/frontend/package.json` — script `gen:remote-services`; run it in the existing bindings-generation script/Taskfile step; add a test that fails when `services.gen.ts` is stale.

**Interfaces:**
- Produces:
  - `env-runtime.ts`: `getActiveEnv(): string` (initialized from `EnvironmentService.Active()` before app mount; `'local'` default), `isLocalEnv(): boolean`, `setActiveEnv(id: string): Promise<void>` (calls `EnvironmentService.SetActive` then `window.location.reload()`), `invokeRemote<T>(method: string, args: unknown[]): Promise<T>` (JSON.stringify args → `EnvironmentService.Invoke(env, method, json)` → JSON.parse; `null`/empty → `null`)
  - `services.gen.ts`: for each remote-capable service module (`CanvasService, ChatService, GitService, GraphService, HomeService, IssueService, MemoryService, SchedulerService, TerminalService, WorkflowService, WorkspaceService`), export an object with every exported function of the generated binding: `(...args) => isLocalEnv() ? Binding.Fn(...args) : invokeRemote('<Service>.<Fn>', args)` preserving the binding's TypeScript signature (`typeof Binding.Fn`). Local-only services (`DesktopService, QuickReachService, GuiStateService, EnvironmentService, ShareService`) are re-exported unchanged.
  - Remote results are plain JSON; models that bindings wrap with `$models.X.createFrom` must be passed through the same `createFrom` — the generator copies the binding's return-type conversion when present (inspect generated binding bodies for `$$createType` usage and replicate).
- [ ] **Step 1: Failing tests:** `env-runtime.test.ts` — local routes to binding mock, remote routes to `invokeRemote` with `'SchedulerService.CancelJob'` and args array; stale-check test for `services.gen.ts`.
- [ ] **Step 2–4:** FAIL → implement → `bun run test` + typecheck PASS.

---

### Task 15: Frontend environments UI

**Files:**
- Create: `gui/frontend/src/features/environments/` — `env-switcher.tsx` (top bar: active name + status dot, dropdown of envs with status, "Manage…"), `environments-settings.tsx` (Settings section: list with status/version/fingerprint/last seen, Add (paste link + optional name), Rename, Forget with confirm), `share-settings.tsx` ("This machine": toggle, address select from `SuggestedAddrs` + custom, roots editor, terminal toggle, fingerprint, *Pair a device* dialog with link, copy button, QR (`qrcode` npm, render to canvas), 10-min countdown; devices list with Revoke + confirm), `env-status-banner.tsx` (offline/reconnecting banner for the active remote; blocking panels for `version-mismatch`, `pin-mismatch`, `revoked` with "Forget & re-pair" action), `engine-lock-notice.tsx` (blocking notice when `ShareService.EngineLockConflict()` non-null), `use-environments.ts` (store subscribing to `env:status`, `share:state`, `env:resync` → reload current route data via `window.location.reload()`), tests.
- Modify: top bar component (find window chrome: `src/features/workspace/window-chrome.tsx`) to mount the switcher; settings router to add the two sections; app root to mount banner + lock notice.

- [ ] **Step 1: Failing tests:** switcher lists envs with status; Add with invalid link shows inline error from backend; share toggle calls `SetSharing`; pair dialog renders link + countdown; banner visible when active env status `offline`; lock notice renders holder kind.
- [ ] **Step 2–4:** FAIL → implement (reuse existing UI primitives in `src/components/`; follow existing settings section patterns) → `bun run test` + typecheck + format check PASS.

---

### Task 16: Remote-aware features + server info + clone

**Files:**
- Create: `gui/server_info.go` (untagged): `type ServerInfoService struct`; `Info() ServerInfo` with `ServerInfo{ Hostname, OS, Arch, AppVersion string; Roots []string; Terminal bool }`; `CloneRepo(url, parentDir, name string) (string, error)` (validates parentDir via the path guard roots, url scheme `https://`, `ssh://` or `git@host:path`, name `filepath.IsLocal` and no separators; runs `git clone -- <url> <dest>` with 10 min timeout, ctx from call); registered only in `remoteServiceMap` (both hosts).
- Modify: `remoteServiceMap` to include `ServerInfoService`; regenerate path args + `services.gen.ts` (ServerInfoService remote-only: proxy always remote).
- Modify frontend: hide/disable local-only actions when `!isLocalEnv()` — open in editor/explorer, OS folder dialogs (`SelectDirectory`), CLI install/select, QuickReach launcher entry points, files-dropped intake; project add flow on remote: folder picker using `WorkspaceService.SuggestDirectories` rooted at `ServerInfo.Roots`, and "Clone from git URL" form calling `CloneRepo`.
- [ ] **Step 1: Failing tests:** Go `TestCloneRepoValidation` (rejects `file://`, `../x`, parent outside roots; clones a local bare repo via `file`-less path? → use a test-only allow of local path through an unexported hook) ; frontend tests that the editor button is hidden on remote and clone form calls `CloneRepo`.
- [ ] **Step 2–4:** FAIL → implement → PASS.

---

### Task 17: Docs

**Files:**
- Create: `docs/REMOTE.md` — Tailscale path and LAN path; VPS: install script, agent CLI logins over SSH, `fabrik-server start --addr`, `service install`, linger; second PC: Settings → This machine; pairing; switching; revoking; cert rotate; troubleshooting table for each status (`pin-mismatch`, `version-mismatch`, `revoked`, `offline`); security model summary.
- Modify: `README.md` — short "Remote environments" section linking `docs/REMOTE.md`.
- [ ] Verify links resolve.

---

### Task 18: End-to-end verification

**Files:**
- Create: `gui/remote_e2e_test.go` (untagged, `!headless`-independent: uses `newCoreServices` + `startRemoteServer` + `remoteclient`)
- [ ] Test `TestRemoteE2E`: temp `FABRIK_DATA_DIR`, `FABRIK_CANVAS_FAKE=1`; start server on `127.0.0.1:0` with a temp root; pair; create project + board via `CanvasService`; enqueue a fake job via `SchedulerService`; disconnect client mid-run; reconnect; assert queue events replayed and job reaches a terminal status; revoke → `revoked`.
- [ ] Run full gates: `cd gui && go test ./... && go vet ./...`, `CGO_ENABLED=0 GOOS=linux go build -tags headless -o /dev/null .`, `cd gui/frontend && bun run test && bun run typecheck`, `cd cli && go test ./...`.
- [ ] Manual checklist (report results): GUI ↔ `fabrik-server` on a Linux box over Tailscale; GUI ↔ second PC GUI sharing over LAN; rotate cert → pin-mismatch shown.
