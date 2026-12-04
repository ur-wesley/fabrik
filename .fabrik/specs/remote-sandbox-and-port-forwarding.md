# Spec: VPS Sandbox Server & Remote Port Forwarding

Status: APPROVED (2026-12-04). Builds on `remote-environments.md` (v1) and `remote-environments-v2.md` (v2).
Targets: `gui/internal/remoteserver/`, `gui/internal/remoteclient/`, `gui/`, `gui/frontend/`, `docker/sandbox/`, `install/`, `.github/workflows/release.yml`, `docs/REMOTE.md`.

## 1. Intent

Make `fabrik-server` a full-power remote VPS sandbox environment with live port forwarding back to the local Fabrik GUI:
1. Run `fabrik-server` inside a hardened, non-root Debian container with all 4 ACP providers (`claude`, `opencode`, `cursor-agent`, `agy`), `fabrik` CLI + `rtk`, full dev/test toolchains (Go, Node.js, Bun, Python/`uv`, Playwright + Chromium headless browser deps), persistent volumes for projects & provider auth, and optional rootless DinD (`--profile dind`).
2. Add container-safe `--advertise-addr` networking (keeping the Tailscale/LAN-only invariant), `fabrik-server providers` + `fabrik-server doctor` CLI commands, and sandbox metadata in `ServerInfo`.
3. Forward remote listening TCP ports back to `127.0.0.1:<localPort>` on the GUI machine over a new authenticated `/v1/tunnel` binary WebSocket endpoint (same TLS 1.3 pinned connection, zero extra firewall ports, full HTTP/WS/HMR/DB support), surfaced via a VS Code-style **Ports** control in the GUI footer.

## 2. Architecture & Security Invariants

- **Whole-server sandbox (Model 1):** `fabrik-server` runs inside a non-root container (`uid 1000`, `cap_drop: [ALL]`, `no-new-privileges:true`, `tini` PID 1) attached to a Tailscale sidecar (`network_mode: "service:tailscale"`) or host network.
- **No public exposure:** `--advertise-addr` is validated via `ValidateListenAddr` (loopback, Tailscale `100.64.0.0/10` / `fd7a:115c:a1e0::/48`, private LAN RFC1918, ULA `fc00::/7` only).
- **Port forwarding capability (`CapPortForward = "port_forward"`):**
  - 9th capability on `Permissions`, included in `full` preset and toggleable in `custom` (mirroring `CapTerminal`).
  - Server-wide ceiling `Config.PortForward` (`*bool`, nil => `true`, controllable via `--ports` / `--no-ports` and `ShareService.SetSharePortForward`).
- **Hard SSRF barrier on `/v1/tunnel`:**
  - `host` must be `127.0.0.1` or `::1` only (default `127.0.0.1`).
  - `port` must be `1..65535` and must NOT equal the server's own listening TCP port.
  - Per-device cap of 64 concurrent tunnel streams; `RevokeDevice` and `Server.Close()` immediately tear down all live tunnels.
  - Uses `websocket.NetConn(ctx, ws, websocket.MessageBinary)` with 1 MiB read limit and 32 KiB `io.CopyBuffer` chunks.
- **Live port discovery:**
  - Pure Go `/proc/net/tcp` & `/proc/net/tcp6` parser on Linux (`ports_linux.go`) + best-effort `lsof`/`netstat` fallback on macOS/Windows (`ports_other.go`).
  - `PortWatcher` polls every 2s only while at least one authorized (`CapPortForward`) client is connected, emitting `remote-ports-changed` (gated on `cfg.PortForwardEnabled() && perms.Has(CapPortForward)`).
  - Local `PortForwardService` emits host-local `ports:forwards-changed` (`ports:` added to `remoteHostLocalPrefixes`).

## 3. Phases

1. **Phase 1 — Remote server core (`gui/internal/remoteserver/`):** `CapPortForward`, `PortForward` & `AdvertiseAddr` config, `/v1/tunnel` binary WebSocket proxy, `/proc/net/tcp{,6}` port scanner & `PortWatcher`, revocation cleanup, discovery/cert SAN advertise support, unit & integration tests.
2. **Phase 2 — Server CLI, ServerInfo & access classification (`gui/`):** `ServerInfo` sandbox/tool fields + `ListListeningPorts`, `remote_access_overrides.go` + `remote_access_filters.go` + `go generate ./...`, `fabrik-server start --advertise-addr/--no-ports/--addr auto`, `fabrik-server providers` + `doctor`, `ShareService.SetSharePortForward`.
3. **Phase 3 — GUI client tunnel engine & local `PortForwardService` (`gui/internal/remoteclient/`, `gui/`):** `DialTunnel`, `PortForwardManager`, `PortForwardService`, wiring into `App` & `EnvironmentService`, Wails bindings + `bun run gen:remote-services`.
4. **Phase 4 — Frontend Ports UI & permissions (`gui/frontend/`):** `ports-store.ts`, `PortsPill`, `PortsPopover`, footer integration, `CapPortForward` in `permission-presets.ts` & `share-settings.tsx`, Sandbox badge, guard/typecheck/check/tests.
5. **Phase 5 — VPS sandbox container, release CI & docs (`docker/sandbox/`, `install/`, `.github/workflows/release.yml`, `docs/REMOTE.md`):** Multi-stage multi-arch `Dockerfile`, `install-providers.sh`, `entrypoint.sh`, `compose.yml` (+ Tailscale sidecar + `--profile dind` rootless DinD), `compose.hostnet.yml`, `install/fabrik-sandbox.sh`, release job `build-sandbox-image`, docs.

## 4. Quality Gates

- `cd gui && go vet ./... && go vet -tags headless ./... && go test ./... && go test -tags headless ./...`
- `cd gui && CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -tags headless -o /tmp/fabrik-server-linux .`
- `cd cli && go vet ./... && go test ./... && go build ./cmd/fabrik`
- `cd gui/frontend && bun run gen:remote-services -- --check && bun run guard && bun run typecheck && bun run check && bun test`
- `docker compose -f docker/sandbox/compose.yml config --quiet` (if Docker installed)
