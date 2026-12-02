# Spec: Remote Environments (`fabrik-server`)

Status: APPROVED (2026-12-01). User: "create fabrik tickets and start building this. make it bulletproof without missing function"
Targets: `gui/` (services extraction, new `gui/cmd/fabrik-server`, remote client, frontend), `.github/workflows/release.yml`, docs.

## 1. Intent

Let the user hand off Fabrik work (queue jobs, workflow runs, agent chats, wiki builds, etc.) to another machine they own: a VPS, a home server, a second PC. They watch and control it from the Fabrik GUI on their own computer, the way T3 Code's linked environments work: pair a machine once, then pick it from an environment switcher and use the GUI exactly as you would locally.

Why: long or parallel agent work shouldn't depend on the user's laptop being open or busy. The remote keeps running when the GUI closes; the GUI reconnects and catches up.

## 2. Goals, non-goals, anti-goals

**Goals**
- A headless server process that runs the same engine the GUI runs in-process today (canvasapi scheduler, workflow engine, ACP chats, issues, memory, graph, git, terminal).
- The GUI connects to one or more paired remotes over **Tailscale or LAN** and shows them in an environment switcher. Same screens, same features, data from the remote.
- Work on a remote keeps running when the GUI disconnects. On reconnect the GUI resumes the live stream.
- Connections are secure by default: TLS always, pinned certificate, paired devices only, no public-internet exposure.

**Non-goals (v1)**
- Multiple users or roles. Every paired device is the owner with full trust.
- Syncing the user's uncommitted local files to the remote. Remotes work on their own git clones; results come back as branches/commits.
- A hosted relay / NAT traversal service (Tailscale covers this).
- Moving a running job between environments.
- Merging several environments into one combined view. The switcher shows one environment at a time.

**Anti-goals (failure even if it "works")**
- Any way to reach a server without a paired device token, or a token visible to the webview/JS.
- A server that silently listens on a public interface.
- The frontend becoming a second codebase: remote mode must reuse the existing screens and API layer, not fork them.
- Local mode getting slower or less reliable because of the remote plumbing.

## 3. How it works today (constraints)

- GUI is Wails v3 + SolidJS. ~350 RPC methods on 14 services in `gui/rpc_*.go` (package `main`). Most are thin wrappers over `cli/canvasapi` and `gui/internal/*`.
- Wails is only imported in `gui/app.go`, `gui/main.go`, `gui/window_icon_*.go`, and `gui/internal/desktop/*`. The services themselves are Wails-free, so they can run headless.
- All backend→frontend events go through one seam: `gui/internal/events.Hub` (`Emit(name, data)`).
- The frontend calls backends only through `gui/frontend/src/lib/api/*`, which imports the generated bindings in `gui/frontend/bindings/...`.
- `fabrik listen` (`cli/internal/listen`) is a token-gated loopback-only HTTP+SSE server. It stays as-is. This feature doesn't extend it.
- Global state: `~/.fabrik/canvas.db`. Per-repo: `.fabrik/issues.db`. Each machine has its own of both.
- `github.com/coder/websocket` is already in `gui/go.sum`.

## 4. Approaches considered

| | Approach | Trade-off | Verdict |
|---|---|---|---|
| A | **Headless `fabrik-server` on the remote**, GUI talks to it over an authenticated WebSocket | Needs a services extraction and a client/proxy layer; gives durable remote work and the T3 Code feel | **Picked** |
| B | SSH remote control: GUI runs `fabrik` CLI commands over SSH | Quick, but jobs die with the connection, GUI limited to CLI output | Rejected |
| C | Hosted relay that both sides dial out to | Works behind NAT without Tailscale, but means hosting and securing a service | Deferred, could be added on top of A later |

User decision: **A, reachable via Tailscale or LAN, connections secured.**

## 5. Architecture

```
┌──────────── Your PC ────────────┐            ┌──────── Remote (VPS / PC) ────────┐
│ Fabrik GUI (Wails)              │            │ fabrik-server (headless)           │
│  frontend                       │            │  services (same Go code as GUI)    │
│   └ api layer ─► bindings proxy │            │   └ canvasapi engine, scheduler,   │
│        ├ local  → Wails binding │  wss://    │     flows, ACP agents, git, pty    │
│        └ remote → RemoteService ├──TLS+pin──►│  dispatcher (allowlist)            │
│  RemoteService (Go)             │◄─events────┤  event broadcaster (+replay)       │
│   token in OS keychain          │            │  ~/.fabrik/canvas.db, repo clones  │
└─────────────────────────────────┘            └────────────────────────────────────┘
          (over Tailscale 100.x / LAN only)
```

### 5.1 Services extraction (prerequisite)

> **Implementation note (plan, 2026-12-01):** instead of moving ~350 methods into a new package, the `gui` package builds headless with `-tags headless`. Wails-importing files (`app.go`, `main.go`, `window_icon_*`, `rpc_desktop.go`, `internal/desktop/notify*`) are tagged `!headless`. A shared untagged `core_services.go` constructs the remote-capable services for both hosts. Same outcome, much smaller diff, bindings untouched. `fabrik-server` = `CGO_ENABLED=0 go build -tags headless` of `gui/`. Device store is `devices.json` (atomic writes) rather than SQLite. Pending pair codes are shared via `pending-pairs.json` so `fabrik-server pair` works without a control socket. Frame limit is 32 MiB. A `ServerInfoService` (roots, hostname, version, `CloneRepo`) exists only on servers. See `.fabrik/specs/remote-environments-plan.md`.


Move the remote-capable service structs from `gui/rpc_*.go` (package `main`) into a Wails-free package, `gui/internal/services`. Both the GUI and the server construct them.

- Each service gets its dependencies (events emitter, runner, terminal manager, …) through a constructor, the same way `NewApp` wires them today.
- **Local-only services stay in `main`:** `DesktopService`, `QuickReachService` (launcher), `GuiStateService`, plus any method that opens OS dialogs or windows (`SelectDirectory`, `SelectCLIBinary`, open-in-editor/explorer). They're registered in the GUI only.
- Wails bindings must still come out the same (service names unchanged). Verify with `wails3 generate bindings` and `rpc_cli_parity_test.go`.
- This step is a pure refactor and ships on its own: no behaviour change.

### 5.1b Server core package and two hosts

All server logic (5.3–5.7, 5.10) lives in one Wails-free package, `gui/internal/remoteserver`. Two hosts start it:

1. **GUI "Share this machine" (v1).** A GUI install can act as a remote with no extra install. Settings → Environments → This machine → *Allow remote connections* starts `remoteserver` inside the GUI process, using the **same service instances and event hub** the local window uses. Local window and remote clients drive one engine and see the same events, so they can't conflict.
   - While sharing is on, closing the window **hides to the system tray** instead of quitting. Tray menu: Open Fabrik, Sharing on/off, Quit. Quit stops sharing (clients see `offline`).
   - Sharing on/off, bind address and port persist in `~/.fabrik/server/config.yaml`. Sharing auto-starts with the GUI when it was on.
   - The panel shows address, fingerprint, *Pair a device* (link + QR), paired devices with *Revoke*.
2. **`fabrik-server` headless binary (v1)** for machines without a screen (5.2).

**Single-engine lock:** `remoteserver` takes an exclusive lock file `~/.fabrik/server/engine.lock`. Both the GUI (sharing or not, since it always runs the engine in-process) and `fabrik-server` take it at start. If the GUI finds the lock held by a running `fabrik-server`, it shows a blocking notice ("A Fabrik server is running on this machine; stop it or connect to it as an environment") instead of starting a second engine on the same `canvas.db`.

**Later (not v1):** "always on" background-service mode for desktop PCs, where the GUI's `local` environment connects to the local `fabrik-server` over loopback instead of running the engine in-process.

### 5.2 `fabrik-server` binary

- New `gui/cmd/fabrik-server`, built from the `gui` module with **no Wails import**, `CGO_ENABLED=0`, so it runs on a bare Linux VPS (no GTK/WebKit). Targets: linux amd64/arm64, windows amd64, darwin arm64/amd64.
- On start it does what the GUI does headlessly today: `RecoverOrphans`, start the flow trigger manager (`CanvasStartFlowTriggerManager(ctx, "server", 0)`), construct services with the event hub pointed at the broadcaster.
- Notifications that the GUI would show as OS toasts (`SetFlowNotifyHandler`) become events to connected clients, plus a log line.
- Commands:
  - `fabrik-server start [--addr <ip:port>] [--root <dir>]...`: run in the foreground.
  - `fabrik-server pair`: print a new one-time pairing code (talks to the running server over a local unix socket / named pipe).
  - `fabrik-server devices list | revoke <id>`
  - `fabrik-server service install|uninstall`: systemd **user** unit on Linux (with `loginctl enable-linger` hint); Task Scheduler "at logon" on Windows; launchd agent on macOS.
  - `fabrik-server status`
- Config and state live in `~/.fabrik/server/` (`config.yaml`, `cert.pem`/`key.pem`, `devices.db`, `audit.log`), mode 0700/0600.

### 5.3 Network and bind policy

- No default wildcard bind. `--addr` is required on first start, or the server auto-picks the Tailscale IP if `tailscale ip -4` succeeds.
- Allowed bind addresses: loopback; Tailscale CGNAT `100.64.0.0/10` and `fd7a:115c:a1e0::/48`; private LAN `10/8`, `172.16/12`, `192.168/16`, IPv6 ULA `fc00::/7`. **Anything else is refused** (including `0.0.0.0`/`::`). There is no override flag in v1.
- Peer check: incoming connections from a remote address outside those ranges are dropped before TLS.
- Default port: `7420` (configurable).

### 5.4 Transport security

- **TLS 1.3 always.** No plaintext mode.
- On first start the server generates a self-signed ECDSA P-256 certificate (SANs: hostname, bind IPs, Tailscale MagicDNS name if known). Its SHA-256 fingerprint is shown by `pair` and `status`.
- **Certificate pinning:** the pairing code carries the fingerprint, so the GUI pins the right cert from the very first connection, with no trust-on-first-use window. The GUI refuses any other cert for that environment.
- Cert rotation: `fabrik-server cert rotate` makes a new cert. Paired devices see a pin mismatch and must re-pair (clear error message, never a silent accept).
- Optional later: use `tailscale cert` for a real MagicDNS cert. Pinning still applies.

### 5.5 Pairing and device tokens

1. User runs `fabrik-server pair` on the remote. It prints:
   - a link `fabrik://pair?u=wss://100.101.102.103:7420&fp=<sha256>&c=<code>`
   - the same thing as a short text block, and a QR in the terminal.
2. In the GUI: **Settings → Environments → Add** and paste the link. Or type URL + code; the fingerprint is then shown for the user to compare and confirm.
3. The GUI opens the pinned TLS connection and sends `{code, deviceName, deviceId}`.
4. The server checks the code: 128-bit random, single use, expires after **10 minutes**, max **5 failed attempts per code**, global pairing rate limit. It then returns a **device token** (256-bit random).
5. Server stores only `sha256(token)` plus device id, name, created/last-seen and last IP in `devices.db`. The GUI stores the token in the **OS keychain** (Windows Credential Manager / macOS Keychain / Secret Service). Use `github.com/zalando/go-keyring` (builder may swap). The token never reaches the webview.
6. Revocation: `fabrik-server devices revoke <id>` closes that device's live connections immediately. **Forget environment** in the GUI deletes the local token and asks the server to revoke it if reachable.

### 5.6 Protocol

- One WebSocket per GUI↔server link at `wss://host:port/v1/ws`. The device token goes in the `Authorization: Bearer` header of the upgrade request. Wrong or unknown token → 401 and an audit entry.
- Handshake frame: `{type:"hello", protocol:1, appVersion}` from both sides. **Version rule:** protocol must match exactly, and app major.minor must match. Otherwise the GUI shows "Server is vX, GUI is vY, update the server" and doesn't proceed.
- Frames (JSON):
  - `{type:"call", id, method:"SchedulerService.CancelJob", args:[…]}` → `{type:"result", id, ok, value | error}`
  - `{type:"cancel", id}` for cancellable calls (matches the bindings' `CancellablePromise`).
  - `{type:"event", seq, name, data}` server → client.
  - `{type:"resume", sinceSeq}` client → server after reconnect.
- **Dispatcher:** reflection over the registered service structs, the same name→method mapping Wails uses. Args are decoded from JSON into the Go parameter types. A `context.Context` first param is filled with a per-call ctx cancelled by `cancel`/disconnect, but only for short calls. Long-running work already runs detached in the engine and survives disconnects.
- **Method allowlist:** built from the services registered in the server (5.1). Local-only methods simply don't exist there. Unknown method → error, never a fallback.
- **Limits:** 16 MiB max frame (attachments go through chunked `UploadAttachment`-style calls if needed), per-connection call concurrency cap, idle ping/pong 30 s.

### 5.7 Events, replay and reconnect

- The server's `events.Hub` target is a broadcaster that stamps each event with a monotonic `seq` and keeps a ring buffer (default last 5,000 events or 10 minutes).
- On reconnect the client sends `resume` with its last `seq`. The server replays from the buffer. If the gap is too old, it replies `{type:"resync"}` and the GUI reloads the current screen's data from scratch.
- High-rate stream events (`CanvasQueueStreamEvent`, terminal output) are buffered too. Terminal output already has its own ring buffer (`gui/internal/terminal/ringbuffer.go`), and reattaching uses that.

### 5.8 GUI client (Go side)

- New `EnvironmentService` (local-only, in `main`):
  - `List()`, `Add(pairLink | url+code)`, `Rename`, `Forget`, `SetActive(id)`, `Status()`.
  - `Invoke(envID, method, argsJSON) (resultJSON, error)` and `Cancel(envID, callID)`.
- Environments persist in `~/.fabrik/environments.json` (id, name, url, fingerprint, deviceId; **no token**). `local` is always present and can't be removed.
- Connection manager per remote: dial with pinned TLS, auto-reconnect with backoff (1 s → 30 s), resume via `seq`.
- Remote events are re-emitted into Wails **with their original names only for the active environment**, so existing frontend listeners work unchanged. Plus `env:status` (`connecting | connected | reconnecting | offline | version-mismatch | pin-mismatch | revoked`) for every environment.
- Remote notifications (flow done/failed, queue finished) raise local OS notifications for **all** paired environments, tagged with the environment name, even when it isn't active.

### 5.9 Frontend

- **Bindings proxy:** a script run after `wails3 generate bindings` writes `gui/frontend/src/lib/api/remote-bindings/*`. These mirror every service module's exports and route each call:
  - active env `local` → the original generated binding
  - remote → `EnvironmentService.Invoke(activeEnv, "Service.Method", args)`
  
  A Vite alias points `bindings/github.com/ur-wesley/fabrik/gui/index.js` at the proxy, so `src/lib/api/*` and features don't change. Types stay the generated ones. Local-only services are not proxied and their callers check `isLocalEnv()`.
- **Environment switcher** in the top bar: name + status dot. Switching saves the choice and reloads the app shell. This is the simplest way to guarantee no cross-environment state leaks in stores and caches. (Per-store env scoping is a possible later optimisation.)
- **Settings → Environments:** list, add (paste link), rename, forget, status, server version, fingerprint, last seen.
- **Remote-aware UI:**
  - Local-only actions (open in editor, file explorer, OS dialogs, QuickReach launcher) are hidden or disabled with a "local only" hint on remote envs.
  - Directory pickers use the existing `SuggestDirectories` RPC (remote-capable) instead of OS dialogs.
  - "Add project" on a remote: pick an existing folder under the server's roots, or **clone a git URL** into a root (uses the remote's own git credentials).
  - A persistent banner when the active remote is offline. Read-only cached view isn't required. Show the offline state and reconnect progress.

### 5.10 Server-side confinement

- `roots` in `config.yaml` (default `~/fabrik-projects`). Every RPC arg that is a repo/file path is normalized and must be inside a root, otherwise the call is refused. A paired device is trusted, but this stops accidents and traversal bugs.
- The terminal service is enabled (it's equivalent to what agents already do), and `config.yaml: terminal: false` turns it off.
- Audit log (`audit.log`, JSON lines): pair success/failure, connect/disconnect with device + IP, auth failures, revocations, cert rotation. No call payloads.

### 5.11 Agents on the remote

- The remote uses its own installed agent CLIs and logins (Claude, Cursor, OpenCode, …). The existing ACP discovery (`acp_discovery.go`) already reports what's available. The GUI shows it per environment in the model/provider picker.
- First-time login on a remote is done over SSH or the remote terminal tab. The setup guide covers this.

## 6. Delivery phases

1. **Services extraction** (5.1). Pure refactor, all existing tests green, bindings unchanged.
2. **Server core** (`gui/internal/remoteserver`): bind policy, TLS + cert gen, pairing, device store, auth, dispatcher + allowlist, broadcaster + replay, audit log, path confinement. Unit-tested in isolation.
3. **`fabrik-server` binary:** commands, service install, release workflow job (linux/windows/darwin), install script.
4. **GUI client:** `EnvironmentService`, keychain, connection manager, event re-emit, notifications.
4b. **GUI host mode:** "Share this machine" (embedded `remoteserver`), tray hide-on-close, engine lock, pairing panel.
5. **Frontend:** bindings proxy generator + Vite alias, switcher, Settings → Environments, pair flow, local-only gating, remote project add/clone, offline banner.
6. **Docs:** "Run Fabrik on a VPS / another PC" guide (Tailscale + LAN paths, agent login, service install, revoking a device).

Each phase is usable or testable on its own. Phases 2–3 can be tested with a small Go test client before any GUI work.

## 7. Testing

- **Unit:** bind/peer IP policy table, pairing code lifecycle (expiry, single-use, attempt limit), token hashing/verify, pin mismatch, version handshake, dispatcher arg decoding and unknown-method rejection, path confinement (incl. `..`, symlinks, Windows drive letters), replay/resync.
- **Integration (Go):** start the server in-process on `127.0.0.1`, pair, call `CanvasService.ListProjects`, enqueue a fake-provider job (`FABRIK_CANVAS_FAKE=1`), receive queue events, disconnect mid-run, reconnect, assert resume and job completion.
- **Frontend:** proxy routes local vs remote; switcher persistence; local-only gating.
- **Manual:** GUI on Windows ↔ server on a Linux VPS over Tailscale; GUI ↔ second PC over LAN.

## 8. Left to the builder

- Exact package layout inside `gui/internal/services` and constructor shapes.
- Keychain library choice (go-keyring suggested).
- QR rendering library for the terminal.
- Ring buffer sizes and backoff constants (defaults above are suggestions).
- Whether `fabrik server` in the main CLI execs `fabrik-server` as a convenience alias (nice to have).

## 9. Calls I made (not discussed, please check)

- Separate `fabrik-server` binary from the `gui` module (not a subcommand of the `cli` binary). The services depend on `gui/internal/*`, and building it Wails-free keeps it CGO-free for VPSes.
- No public-internet binds at all in v1. Tailscale/LAN only, with no override.
- Single-owner trust model: every paired device has full access.
- GUI hosts the server in-process via "Share this machine" (v1); always-on background service for desktop PCs is later.
- Switching environment reloads the app shell instead of keeping several environments live in the UI.
- Terminal enabled on remotes by default (can be turned off).
- Remote work happens on remote git clones. Results flow back via git push/pull, never by file sync.
