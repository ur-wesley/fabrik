# Remote environments v2: footer switcher, live mirroring, deeplinks, discovery

Status: draft for approval (pairing option ii chosen; permissions added). Builds on `remote-environments.md` (v1, shipped uncommitted in main).

## Why

v1 lets one Fabrik GUI drive another machine. Using it with two GUIs shows four gaps:

1. The machine switcher sits in the header; the user wants it at the left end of the footer.
2. Work started from a remote GUI (example: a wiki update) is invisible on the sharing machine's own
   window. The user wants to watch it live there: wiki builds, chats, and the other running things.
3. `fabrik://pair?...` links must be opened by the app itself instead of being copy-pasted.
4. Machines should be found on the LAN and over Tailscale without knowing their port. Searching runs
   only while the Environments settings page is open, never in the background, and never pops anything up.
5. Guests are not really confined. The v1 path guard only checks path arguments; about 80 RPCs take
   IDs (projects, boards, chat sessions, workflows, runs, jobs) and list calls return everything. A
   guest can list every host project (`CanvasService.ListProjects`, `WorkspaceService.GetRecentRepos`)
   and start an agent on any board (`ChatService.Start(boardID…)`), even outside the shared folders.
   The user wants guests confined, with an "all permissions" option plus fine-grained settings.

## Goals

- G1 Switcher at the left end of the footer, removed from the header.
- G2 Every GUI viewing an engine (the sharing host itself, or any client viewing it) shows live
  activity regardless of which GUI started it, and catches up when it opens or reconnects mid-run.
- G3 Clicking a `fabrik://` link opens or focuses Fabrik and lands in a prefilled pair dialog.
- G4 Settings → Environments lists Fabrik servers found on the LAN and on the Tailscale tailnet,
  whatever port they listen on, with a Pair action.
- G5 The server's main port defaults to a random free port chosen on first start and kept afterwards.
- G6 Pairing a discovered server needs no typing on GUI hosts: the host approves with a matching code.
- G7 Every paired device has permissions, enforced on the server for every call, list and event:
  which projects it can reach and what it may do there, with a one-click "Full access" preset.

## Non-goals

- Per-user accounts or roles beyond per-device permissions.
- Approving individual operations at run time (permissions are set up front, edited any time).
- Showing which device started a run (attribution). Possible later.
- Discovery over the public internet, mDNS/Bonjour.
- Background discovery or "new device found" notifications.
- Changing the v1 security model (TLS pinning, device tokens, path guard, allowlisted networks).

## Anti-goals (failure even if it works)

- A web page silently pairing the user's GUI with a hostile server through a `fabrik://` link.
- A spoofed discovery reply leading the user to pair with an attacker.
- Discovery answering on public interfaces or to non-allowlisted peers.
- Duplicate runs, chats or terminal tabs when a GUI adopts work it also started.

## Approaches considered

Mirroring (picked: **B**):
- A. Stores adopt events from runs they did not start. Cheap, but a GUI that opens mid-run sees
  nothing until the next event.
- **B. A + per-kind "what's running now" snapshots** loaded on start, on environment switch and on
  resync, so late joiners catch up. Chats already have `ChatService.ActiveTurn`.
- C. Central engine activity log with its own view. Uniform but a new surface; more than asked.

Discovery (picked: **A**):
- **A. Fixed UDP discovery port** answered by every server; the reply carries the real (random) port.
  Clients probe LAN broadcast addresses and each Tailscale peer.
- B. mDNS/DNS-SD. Multicast does not cross Tailscale; Windows' own mDNS service competes for 5353.

Permissions (picked: **A**, Claude's call):
- **A. Server-side classification of every method + ID-to-project resolution + list/event filtering.**
  One authoritative check at the dispatcher; fail-closed for anything unclassified.
- B. A separate engine/database per share holding only the shared projects. Strong isolation, but
  splits the user's own data and breaks the host GUI seeing the same work (G2).
- C. Hide things in the guest UI only. Not a security boundary; rejected.

Footer move and deeplinks have one sensible way each (below).

## Design

### 1. Footer switcher

- `EnvSwitcher` moves from `features/workspace/header-bar.tsx` to the leftmost slot of
  `features/workspace/footer-bar.tsx`. Compact form: status dot, machine name (truncated), chevron;
  the menu opens upward. All existing switcher behavior and tests carry over.

### 2. Live mirroring (2B)

Principle: each live-activity store treats engine events as the truth, not its own local starts.

- **Adopt foreign runs.** When an event arrives for a run/session the store does not know, it creates
  the state from the event instead of dropping it. Runs started locally keep working as today; a
  start that later sees its own events must not create a duplicate (match by run/session id; a
  local start that has no id yet adopts the first matching event exactly as today).
- **Snapshots.** Each kind gets a "what's running now" read, called on store init, on environment
  switch and on event resync (`resync` / BootID change from v1):
  - Wiki builds: new `WorkspaceService.WikiActiveBuilds() []WikiBuildSnapshot` (repo, run id, mode,
    provider, model, stage, totals, current page, started at). Engine keeps active build state.
  - Chats: sessions with an active turn appear in the chats list (list refresh on
    `canvas-board-changed` and on new-session events); opening one uses `ChatService.ActiveTurn`
    plus the transcript, then live patches. A chat started remotely shows up in the list without a
    manual refresh.
  - Flows/workflows: active runs from `WorkflowService.ListRuns`/a new active-runs read feed
    `flow-store-active-runs`; step stream/log events for unknown runs are adopted.
  - Queue/scheduler jobs: verify the existing board refresh already covers remote starts; fix gaps.
  - Terminals: sessions created by another GUI show in the terminal dock as tabs (from
    `TerminalService.List` + `terminal-state` events); opening one loads `Buffer` then streams output.
    The tab survives as a normal tab; closing a tab here does not kill the session unless the user
    chooses Close session (same as today's semantics for local tabs — builder verifies).
- **Both directions.** The same logic serves a client watching a remote, the host watching work from
  clients, and two clients watching each other through the same host.
- **Controls.** Observers can cancel/stop through the existing RPCs; no new permission model.
- **Connected devices indicator.** While sharing, the footer shows "N connected" next to the switcher
  with a hover list of device names. `ListDevices` returns paired devices, not live connections, so the
  server tracks live connections and ShareService status exposes their device names. (Claude's call.)
- **Terminal control (Claude's call).** Any GUI viewing a terminal has full control: it can type,
  resize and close, exactly like the GUI that started it. Several writers on one shell are allowed;
  the last resize wins. The user owns every paired machine, so a read-only mode adds friction for
  no safety gain.

### 3. Deeplinks (`fabrik://`)

- Registration, edited by hand (do NOT run `wails3 task common:update:build-assets`; it overwrites the
  customized NSIS/plist/nfpm files):
  - Windows NSIS: `CUSTOM_PROTOCOL_ASSOCIATE` for `fabrik` on install, remove on uninstall.
  - macOS `Info.plist`: `CFBundleURLTypes` with scheme `fabrik`.
  - Linux `.desktop`: `MimeType=x-scheme-handler/fabrik;` and `Exec=... %u`; postinstall runs
    `update-desktop-database`/`xdg-mime default` when available.
  - `build/config.yml`: add `protocols:` so future asset regenerations keep it.
- Delivery: Wails `SingleInstance` (UniqueID `io.fabrik.gui`) forwards a second launch's args to the
  running app; cold start reads `os.Args`; macOS uses `ApplicationLaunchedWithUrl`. All three feed one
  handler that focuses the window and emits a frontend event.
- Handling: `fabrik://pair?...` → parse with `remoteclient.ParsePairLink`; open Settings → Environments
  with the pair dialog prefilled (host, fingerprint, code) and one **Pair** button. Never pair without
  that click (anti-goal: hostile web page). Unknown or malformed `fabrik://` links show a toast and do
  nothing else.
- Single instance also means a second plain launch focuses the existing window.

### 4. Discovery (4A) and random port (G5)

- **Random main port.** When no port is configured, the server picks a free random TCP port on its
  bind address (OS-assigned) on first start and persists it (`server/config.yml` for fabrik-server, the
  share settings for the GUI). Existing configs with an explicit port (e.g. 7420) keep it.
  `fabrik-server start --addr <ip>` without a port uses the persisted/random one; `--addr ip:port`
  stays explicit. Pair links use the actual port. Docs drop "7420".
  - (Claude's call) The GUI's suggested addresses become bare IPs (no `:7420`); the port is chosen
    at bring-up and shown in the share settings. A share config already saved with `:7420` keeps it,
    so devices paired during v1 testing keep working; nothing was released with 7420, so no
    migration is needed.
- **Discovery responder.** Every running server (GUI share and fabrik-server) listens on fixed UDP port
  **7421**. (Claude's call on binding:) the socket binds the wildcard address so it receives both LAN
  broadcasts and Tailscale unicast probes regardless of which single address the TCP server is bound
  to; it answers only probes whose source is in the v1 allowlist (loopback, Tailscale, private LAN),
  silently drops everything else, rate-limits per source IP, and never replies larger than the probe
  (probes are padded to 512 bytes) so it cannot be used for amplification. On by default,
  `discovery: false` turns it off.
  - The reply carries the TCP bind host and port. The client connects to the bind host when the
    server is bound to a specific address, or to the address it probed when the server is bound to
    a wildcard. A server bound to its LAN IP is still listed when found over Tailscale, marked
    "LAN only" if its bind host is not reachable from this machine.
  - Probe: `FBKD1` magic + 16-byte nonce. Reply (JSON, < 1 KiB): protocol version, server id, display
    name (hostname or configured name), TCP port, cert fingerprint, app version, echoed nonce.
- **Discovery client.** Runs only while Settings → Environments is visible: probe every 5 s, stop when
  the pane closes. Targets: the directed broadcast address of each up private IPv4 interface, and
  each online peer from `tailscale status --json` (IPv4 100.x). No Tailscale CLI → LAN only, with a
  short note. Results: name, address:port, "Paired" badge when the server id matches a saved
  environment, otherwise **Pair**. Entries vanish after ~15 s without a reply.
- **Pairing a discovered server.** Discovery replies are unauthenticated, so pairing must not trust
  the fingerprint they carry. Pairing from discovery binds the code to the certificate the client
  actually saw: the client sends `proof = HMAC-SHA256(key=code, msg=fingerprint_seen)` instead of the
  raw code; the server checks it against its own fingerprint. A relaying attacker presents a
  different certificate, so the proof fails; codes are 128-bit, so the proof cannot be brute-forced.
  Link pairing (fingerprint from the link) keeps working.
- **Approve on the host (user decision: option ii).** Clicking **Pair** on a discovered GUI host sends
  a pair request over TLS (no pin yet): device name, device id, client nonce. The host GUI shows a
  modal: "<device name> (<ip>) wants to connect — check code 482 913", a permission preset picker
  (section 5), and **Allow** / **Deny**. The client shows the same 6-digit code while it waits.
  - Code = first 6 decimal digits of HMAC-SHA256(key = client nonce ‖ server nonce,
    msg = certificate fingerprint as seen by each side). A relaying attacker has a different
    certificate, so the two screens show different codes (numeric comparison, like Bluetooth).
  - On Allow the server issues the device token over the same TLS connection; the client pins the
    fingerprint it saw. On Deny, timeout (2 min) or window closed, the client gets a clear refusal.
  - Abuse limits: requests only while sharing, at most 3 pending, per-IP limits reuse the v1 pairing
    limiter, a denied device id is ignored for 10 minutes. Requests never auto-approve.
  - Headless servers have no window: the request is answered "approval not available", and the
    client's dialog switches to the code field (`fabrik-server pair` code + HMAC proof above).

### 5. Guest permissions (G7)

- **Model.** Each paired device stores a permission set on the server (devices.json, next to the token
  hash):
  - **Projects:** "All projects in shared folders" or a chosen list of projects. Shared folders remain
    the outer limit; a project outside them is never reachable whatever the setting.
  - **Capabilities** (each on/off):
    1. View: browse projects, issues, wiki, graph, history, files (always on; without it the device is
       useless, so revoke instead).
    2. Chat with agents: start/send/cancel chats.
    3. Run work: flows, wiki builds, queue/scheduler jobs, improve loops.
    4. Edit project data: issues, memory, graph, canvas boards/thoughts, file writes.
    5. Git write: commit, branch, stash, push, discard.
    6. Terminal: create, type into and close terminals.
    7. Add projects: add folders inside shared folders, clone repositories.
    8. Machine setup: install/update agent CLIs, RTK, git hooks, MCP host registration, engine settings.
  - **Presets:** Full access (all projects, all capabilities), Work on projects (all projects, 1–5 and
    7), View only (1), Custom. The approval modal defaults to **Work on projects** (Claude's call: the
    paired device is usually the user's own; terminal and machine setup reach outside project
    scope, so they are opt-in).
- **Enforcement (server, authoritative, fail-closed).**
  - Every remote-callable method is classified in a generated/maintained table:
    capability + how to find its project (path argument, project id, board id, session id,
    workflow id, run id, job id, changeset id, terminal session id, or "global"). A test fails if any
    remote-callable method is unclassified; unclassified methods are denied at runtime.
  - ID arguments are resolved to the owning project's repo path through the engine and checked
    against the device's project scope (and the shared folders). Unresolvable ID → denied.
  - List methods are filtered to the device's projects (recent repos, canvas projects, boards,
    chats, queue/jobs, runs, terminals, active snapshots from section 2, home/change sets).
  - Events are filtered per device: an event goes to a scoped device only if it can be attributed to
    an allowed project, or the event kind is on a small allowlist of global events (e.g. engine
    status). Unattributable events are dropped for scoped devices and delivered to Full access ones.
  - Denials return a typed error (`permission_denied`, naming the capability or project) and are
    written to the audit log.
  - Permission changes apply immediately to open connections (no reconnect needed).
- **Guest UI.** The builtin `$server.Permissions` call returns the device's effective permissions;
  the GUI hides or disables what is not allowed, with a short "not permitted on <machine>" hint.
  Server-side enforcement is the real boundary; the UI only avoids dead buttons.
- **Host UI.** Settings → This machine → Paired devices: each device shows its preset; **Edit
  permissions** opens projects + capability toggles. The approval modal includes the preset picker.
- **Headless.** `fabrik-server devices permissions <device> --preset full|work|view` and
  `--allow/--deny <capability>` and `--projects <path,…|all>`; devices paired via code default to
  Work on projects (`fabrik-server pair --preset` overrides).
- **Existing v1 devices** get Full access on upgrade, so nothing breaks silently; the host's devices
  list shows the preset so it can be tightened.

## Constraints

- Go module `gui/`, Wails v3.1, SolidJS frontend; headless build (`-tags headless`, CGO off) must keep
  building and must include the discovery responder and random-port logic.
- v1 invariants hold: allowlisted networks only, TLS 1.3 pinning, hashed device tokens, path guard.
- Repo rules: fabrik/bd tickets for tracking, no commits unless asked, `rtk` prefix.
- Implementation by Haiku subagents (user request); controller verifies tests itself.

## Left to the builder

- Exact component layout of the compact footer switcher.
- Where active wiki build state lives in the engine and the snapshot struct's exact fields.
- Whether flows need a new active-runs RPC or `ListRuns` filtering suffices.
- Discovery rate-limit numbers, reply field names.
- How live connections are tracked for the connected-devices indicator.

- Exact method → capability/resource classification (reviewed in the plan; fail-closed default).
- Which global events are on the allowlist.
