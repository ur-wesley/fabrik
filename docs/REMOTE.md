# Remote environments

Hand Fabrik work to a machine you own (a VPS, a home server, a second PC).
Pair it once, then pick it in the footer switcher and use the app as usual.
The remote keeps running when your GUI closes, and the GUI catches up when it reconnects.

**Next action:** pick your setup.
- Tailscale VPS: [Quick start](#quick-start-tailscale-vps)
- VPS sandbox with every provider: [VPS sandbox](#vps-sandbox-docker--all-providers)
- Second PC on the same LAN: [Second PC on LAN](#second-pc-on-lan)
- Not sure how to connect: [Pairing](#pairing)

## Quick start (Tailscale VPS)

1. Install Tailscale on the VPS and on your PC. Sign both into the same tailnet.
2. On the VPS, get its Tailscale address:
   ```bash
   tailscale ip -4        # e.g. 100.101.102.103
   ```
3. On the VPS, install the server (Linux or macOS):
   ```bash
   curl -fsSL https://raw.githubusercontent.com/ur-wesley/fabrik/main/install/fabrik-server.sh | sh
   ```
   Windows: download `fabrik-server-windows-amd64.exe` from the GitHub release and put it on your `PATH` as `fabrik-server.exe`.
4. On the VPS, log in to the agent CLIs you use (Claude, OpenCode, Cursor, ...) over SSH.
   Agent logins live on the VPS, so the remote runs them.
5. Start the server and leave it running in one SSH session:
   ```bash
   fabrik-server start --addr 100.101.102.103 --root ~/fabrik-projects
   ```
   Without a port, the server picks a random free port on the first start and saves it. Run `fabrik-server status` to see the address and port.
6. In a second SSH session on the VPS, create a pair code:
   ```bash
   fabrik-server pair
   ```
   Copy the `fabrik://pair?...` link (or scan the QR code). It works once and expires after 10 minutes.
7. On your PC, open the link. Fabrik opens **Settings → Environments** with the pair dialog filled in.
   Click **Pair**. The link carries the certificate fingerprint, so the GUI pins it from the first connection.
8. Pick the environment in the footer switcher (bottom left).
9. Keep the server running after logout:
   ```bash
   # stop the foreground server (Ctrl+C), then:
   fabrik-server service install
   loginctl enable-linger $USER     # Linux only: keep it running after logout
   ```

`--addr` is saved to `config.yaml`, so later runs and the service use the same address.
Without `--addr`, the server uses your Tailscale IP if `tailscale ip -4` works.

## VPS sandbox (Docker + all providers)

Run the whole remote as one hardened container. The image ships `fabrik-server`, the `fabrik` CLI, rtk, Go/Node/Bun/Python/uv, Playwright + Chromium, `@playwright/mcp` (`playwright-mcp`), `Xvfb` (`DISPLAY=:99`), opt-in `x11vnc`/`noVNC`, `t3code` (`t3`), Superlogical Rex (`rex`), and all four ACP providers. Projects and provider logins live in volumes, so they survive image updates.

### Tailscale sidecar (recommended)

1. On the VPS, install Docker Engine 24+ with the Compose plugin (Compose v2.24+; the host-network override uses `!reset`).
2. Create a Tailscale auth key (admin console → **Settings → Keys**), then run:
   ```bash
   export TS_AUTHKEY=tskey-auth-...
   export FABRIK_SANDBOX_NAME=fabrik-vps
   curl -fsSL https://raw.githubusercontent.com/ur-wesley/fabrik/main/install/fabrik-sandbox.sh | sh
   ```
   The script writes `~/.fabrik-sandbox/.env`, pulls `ghcr.io/ur-wesley/fabrik-sandbox`, starts the stack, and runs `fabrik-server doctor`.
3. Check the stack:
   ```bash
   cd ~/.fabrik-sandbox
   docker compose ps
   docker compose exec fabrik-sandbox fabrik-server doctor
   ```
4. Log in to the providers you use. Logins persist in the `fabrik-home` volume:
   ```bash
   docker compose exec fabrik-sandbox fabrik-server providers status
   docker compose exec fabrik-sandbox fabrik-server providers login claude
   ```
   Log in once per provider: `providers login` takes `claude`, `opencode`, `cursor`, or `antigravity`.
5. Pair from your PC with full access:
   ```bash
   docker compose exec fabrik-sandbox fabrik-server pair --preset full
   ```
   Open the link, then pick the sandbox in the footer switcher.

No ports are published. The container shares the Tailscale sidecar's network namespace, so the only reachable address is the tailnet one. The sandbox drops all capabilities (`cap_drop: ALL`), sets `no-new-privileges`, runs as uid/gid 1000 under `tini`, and keeps `/home/fabrik` and `/workspace` in named volumes.

> **Left `TS_AUTHKEY` empty?** Authenticate the sidecar, then restart the sandbox:
>
> ```bash
> cd ~/.fabrik-sandbox
> docker compose exec tailscale tailscale up
> docker compose restart fabrik-sandbox
> ```
>
> `fabrik-sandbox` keeps the network namespace it started in, so it only gets the tailnet address after the restart.

### Updating the ACP providers

Providers update two ways: from Fabrik (`fabrik-server providers install`, or the GUI) or natively inside the container with each CLI's own updater.

```bash
docker compose exec fabrik-sandbox claude update
docker compose exec fabrik-sandbox opencode update
docker compose exec fabrik-sandbox agy update
docker compose exec fabrik-sandbox cursor-agent update
```

Native updates land in `/home/fabrik` — Claude's versioned binaries in `~/.local/share/claude/versions/`, OpenCode in `~/.opencode/bin/`, Antigravity in `~/.local/bin/` — so they survive image upgrades in the `fabrik-home` volume. The provider bin dirs come before `~/.local/bin` on `PATH`, and on start the sandbox only seeds a provider the volume does not already own, so an update is never replaced by the image copy.

### Host-network mode

Use this when Tailscale already runs on the VPS:

```bash
export FABRIK_SANDBOX_MODE=hostnet
export FABRIK_SANDBOX_NAME=fabrik-vps
curl -fsSL https://raw.githubusercontent.com/ur-wesley/fabrik/main/install/fabrik-sandbox.sh | sh
```

Or run the compose files directly:

```bash
cd ~/.fabrik-sandbox
docker compose -f compose.yml -f compose.hostnet.yml up -d
```

The override hides the Tailscale sidecar behind an inactive profile and gives `fabrik-sandbox` the host network namespace. `fabrik-server` then binds the host's Tailscale address (`--addr auto`).

### Docker inside the sandbox (`--profile dind`)

The sandbox includes the Docker CLI but never mounts the host's `/var/run/docker.sock`. Enable the optional rootless daemon instead:

```bash
# .env
DOCKER_HOST=tcp://dind:2375

docker compose --profile dind up -d
```

`dind` runs `docker:27-dind-rootless` on a dedicated `dind-net` network. Because `fabrik-sandbox` shares the Tailscale namespace and Tailscale attaches to that network, the sandbox reaches `dind:2375` directly. Set `FABRIK_SANDBOX_DIND=1` when using the install script to do the same.

### Host-directory persistence (`compose.persist.yml` & Dokploy)

By default, `compose.yml` stores `/home/fabrik`, `/workspace`, and `/var/lib/tailscale` in Docker named volumes (`fabrik-home`, `fabrik-workspace`, `tailscale-state`). Deleting or renaming a Compose or Dokploy stack removes or detaches those named volumes.

To bind those three paths to stable host directories instead, add `compose.persist.yml`:

```bash
mkdir -p /var/lib/fabrik-sandbox/home /var/lib/fabrik-sandbox/workspace /var/lib/fabrik-sandbox/tailscale
chown -R 1000:1000 /var/lib/fabrik-sandbox/home /var/lib/fabrik-sandbox/workspace
docker compose -f compose.yml -f compose.persist.yml up -d
```

Set `FABRIK_PERSIST_DIR` in `.env` to change the base directory from `/var/lib/fabrik-sandbox`.

If you manage the stack in Dokploy (or your own Compose file) with explicit host mounts:
- Mount host directories to `/home/fabrik`, `/workspace`, and `/var/lib/tailscale`.
- Ensure the host directories for `/home/fabrik` and `/workspace` are owned by `1000:1000` (`fabrik` uid/gid). At startup the entrypoint checks writability of `/home/fabrik` and `$FABRIK_DATA_DIR` and exits with a `chown -R 1000:1000` hint if ownership is wrong.

### Provider credentials via environment

`compose.yml` loads `.env` (`env_file` optional) and forwards the following keys only when they are set:

- `ANTHROPIC_API_KEY`, `CLAUDE_CODE_OAUTH_TOKEN`
- `OPENAI_API_KEY`, `OPENCODE_API_KEY`
- `GEMINI_API_KEY`, `GOOGLE_API_KEY`
- `CURSOR_API_KEY`
- `GH_TOKEN`, `GITHUB_TOKEN`

Leave keys unset (not empty `KEY=`) when you prefer interactive OAuth logins via `fabrik-server providers login`.

### Sandbox settings

| Variable | Default | Effect |
|---|---|---|
| `TS_AUTHKEY` | none | Tailscale auth key. Required for sidecar mode |
| `FABRIK_SANDBOX_NAME` | `fabrik-vps` | Tailnet hostname |
| `FABRIK_SANDBOX_TAG` | `latest` | Image tag pulled from `ghcr.io/ur-wesley/fabrik-sandbox` (pin a release version to match the GUI) |
| `FABRIK_SANDBOX_MODE` | `tailscale` | `tailscale` sidecar or `hostnet` |
| `FABRIK_MEM_LIMIT` | `8g` | Container memory limit |
| `FABRIK_CPUS` | `4` | Container CPU limit |
| `FABRIK_SERVER_ADDR` | `auto` | Address passed to `fabrik-server start` |
| `FABRIK_SERVER_ADVERTISE_ADDR` | none | Optional certificate SAN address |
| `FABRIK_SANDBOX_DIND` | `0` | `1` starts the rootless DinD sidecar |
| `FABRIK_SHM_SIZE` | `1gb` | Shared memory size (`/dev/shm`) for Chromium |
| `FABRIK_SANDBOX_DISPLAY` | `1` | `1` starts `Xvfb` on `DISPLAY=:99` for headed browser runs |
| `FABRIK_DISPLAY_RES` | `1440x900x24` | `Xvfb` screen resolution (used when `FABRIK_SANDBOX_DISPLAY=1`) |
| `FABRIK_SANDBOX_NOVNC` | `0` | `1` starts `x11vnc` + `noVNC` on port `6080` for live browser viewing |
| `FABRIK_SANDBOX_REX` | `1` | `1` starts the Superlogical Rex server on boot (`0` disables) |
| `FABRIK_SANDBOX_REX_MODE` | `tailscale` | `tailscale` (built-in `tsnet` node) or `loopback` (`127.0.0.1:7297` via `/v1/tunnel`) |
| `FABRIK_SANDBOX_REX_ADDR` | `127.0.0.1:7297` | Loopback bind address used when `FABRIK_SANDBOX_REX_MODE=loopback` |
| `REX_TAILSCALE_HOSTNAME` | `<FABRIK_SANDBOX_NAME>-rex` | Tailnet device name for Rex in `tailscale` mode |
| `REX_TAILSCALE_AUTHKEY` | none | Separate Tailscale auth key for Rex's built-in `tsnet` node (cleared before launching child processes) |
| `REX_TAILSCALE_ADVERTISE_TAG` | none | Optional ACL tag for tagged auth keys (e.g. `tag:ci`) |
| `REX_TAILSCALE_ALLOW_TAILNET_MEMBERS` | `0` | `1` authorizes tailnet members on a tagged Rex node |
| `REX_LOG_LEVEL` | none | Optional Rex server log level (`debug`, `info`, `warn`, `error`) |
| `FABRIK_FIRST_START_UPDATE_PROVIDERS` | `1` | Update ACP providers on first container start (`0` disables) |
| `FABRIK_PERSIST_DIR` | `/var/lib/fabrik-sandbox` | Host base dir used by `compose.persist.yml` (`home/`, `workspace/`, `tailscale/`) |

### Browser testing (Cursor-style Playwright MCP + headed Xvfb)

`playwright`, `@playwright/mcp`, Chromium (`PLAYWRIGHT_BROWSERS_PATH=/opt/fabrik/playwright`), and `Xvfb` (`DISPLAY=:99`) are preinstalled. On first start the sandbox seeds `~/.cursor/mcp.json` with `playwright-mcp --browser=chromium --no-sandbox`, so ACP agents can browse, click, read console/network output, and take screenshots with no extra setup.

To watch a run live:

1. Set `FABRIK_SANDBOX_NOVNC=1` in `.env` and restart (`docker compose up -d`).
2. Forward port `6080` via the GUI footer **Ports** popover, then open `http://127.0.0.1:<localPort>/vnc.html`.

The VNC view is loopback-only through the pinned tunnel — never exposed publicly.

Fabrik's own frontend checks run the same way inside the sandbox:

```bash
bun test
bun run build                        # bench-navigation.ts serves the built frontend
VITE_FABRIK_MOCK=1 bun run dev
bun scripts/bench-navigation.ts
```

`bench-navigation.ts` navigates the production bundle, so run `bun run build` first; without `dist/index.html` it stops and tells you to build. It finds the sandbox Chromium automatically and uses `FABRIK_BROWSER_HEADED=1` for headed runs under `Xvfb`.

### Connecting a local Rex client

Superlogical **Rex** (`rex`) is preinstalled and starts automatically by default in built-in Tailscale (`tsnet`) mode. Its state and session snapshots live in `~/.local/state/rex` inside the `fabrik-home` volume, so enrollment and sessions survive restarts and image upgrades. No `/dev/net/tun` device or sidecar changes are required.

#### Tailscale mode (default)

1. For headless enrollment, set a separate auth key in `.env` (`REX_TAILSCALE_AUTHKEY=tskey-auth-...`) before starting the stack. The entrypoint pipes it to `rex server run --tailscale-auth-key-file -` and clears `REX_TAILSCALE_AUTHKEY` from the environment before launching Rex or `fabrik-server`.
   - For tagged keys, also set `REX_TAILSCALE_ADVERTISE_TAG=tag:...` and `REX_TAILSCALE_ALLOW_TAILNET_MEMBERS=1`.
   - If you leave `REX_TAILSCALE_AUTHKEY` unset, sign in interactively once after boot:
     ```bash
     docker compose exec fabrik-sandbox rex server status
     docker compose exec fabrik-sandbox rex server tailscale login
     ```
     Logs are written to `~/.local/state/rex/server.log`.
2. Generate a pairing QR code on the sandbox:
   ```bash
   docker compose exec fabrik-sandbox rex server tailscale pair
   ```
3. Connect from your local Rex client (scan the QR code in the macOS/iOS app, or add the host via CLI):
   ```bash
   rex hosts add fabrik-vps tailnet://<rex-hostname>.<tailnet>.ts.net
   ```
   By default `<rex-hostname>` is `<FABRIK_SANDBOX_NAME>-rex` (override with `REX_TAILSCALE_HOSTNAME`).

#### Loopback mode (via Fabrik port forwarding)

To avoid registering a second Tailscale device, run Rex strictly on loopback and forward port `7297` through Fabrik's pinned TLS 1.3 tunnel:

1. In `.env`, set `FABRIK_SANDBOX_REX_MODE=loopback` (and optionally `FABRIK_SANDBOX_REX_ADDR=127.0.0.1:7297`; non-loopback addresses are refused).
2. Restart the stack (`docker compose up -d`).
3. Forward port `7297` via the GUI footer **Ports** popover, then point your local Rex client at `http://127.0.0.1:<localPort>`.

#### Disabling Rex

Set `FABRIK_SANDBOX_REX=0` in `.env` and restart (`docker compose up -d`).

### Running other tools (e.g. `t3code`) in the sandbox

`t3` (`t3code`) is preinstalled and symlinked to `~/.local/bin/t3`. `~/.bun/bin` is also on `PATH`, and `/home/fabrik` persists in the `fabrik-home` volume, so installs and logins survive restarts.

```bash
t3 serve    # inside a Fabrik Terminal tab, or under tmux
```

Then forward its listening port via the footer **Ports** popover (`/v1/tunnel` → `http://127.0.0.1:<localPort>`). Alternatively `t3 connect` works too, but note it uses an outbound Cloudflare tunnel outside the tailnet-only boundary.

## Second PC on LAN

Use this when both machines are on the same network and you do not use Tailscale.

1. On the host PC (the one with the work): **Settings → This machine**.
2. Turn on **Share this machine**.
3. Pick the **Address** (a LAN IP such as `192.168.1.20`), or type a **Custom address** as a bare IP. The port is random and chosen at the first start. The **Address in use** row shows the running address and port.
4. Under **Shared folders**, add the folders remote projects may live in. Each must be a specific folder, such as `C:\Projects` or `/srv/projects`. A shared folder cannot be your home folder, a folder that contains it, a file system root, or a folder that contains Fabrik's data dir (its `server/` state holds the TLS key and device store). Sharing is refused with `shared folder <root> would expose <protected>; choose a more specific folder`.
5. On the second PC, open **Settings → Environments**. The host appears under **Found on your network** (see [Discovery](#discovery-and-firewall)). Click **Pair**, then approve on the host (see [Pairing](#pairing), way 1).

While sharing is on, closing the window hides Fabrik to the system tray instead of quitting.
Quit from the tray menu to stop sharing. Clients then show **Offline**.

## Pairing

Three ways. Pick the one that fits the machine you are pairing with.

| Way | Use it when | Who acts |
|---|---|---|
| 1. Discovered machine, approved on the host | The host is a GUI and both machines are on your LAN or tailnet | Click **Pair** on the client, then **Allow** on the host, after checking the code |
| 2. Pair link, QR or `fabrik://` link | You can copy a link or scan a QR from the host | Host creates the link, client clicks it and then **Pair** |
| 3. Headless pair code | The host is `fabrik-server` with no window | Host runs `fabrik-server pair`, client types the code |

### Way 1: discovered machine, approved on the host

1. On the client: **Settings → Environments**. Wait a few seconds for the host to appear under **Found on your network**, labelled "via LAN" or "via Tailscale".
2. Click **Pair** next to the host. The client shows "Waiting for approval on <host>", with the six-digit code, such as `482 913`, and the text "Check that the other screen shows the same code, then allow it there."
3. On the host, a dialog opens titled "<device name> wants to connect". Its text reads "<ip> · check that the other screen shows 482 913".
4. Check that the two codes match. If they differ, click **Deny**. Someone else may be in the middle.
5. Pick the access preset (default **Work on projects**), then click **Allow**.
6. The client connects. Nothing else to type.

Notes:
- The host must be sharing. Requests are refused while sharing is off.
- At most 3 requests wait at once. A request times out after 2 minutes.
- After a **Deny**, the same device is ignored for 10 minutes.
- Requests never auto-approve. You always click **Allow**.
- A headless host cannot show the window. Its answer is "approval not available", and the client switches to the code field. Use way 3.

### Way 2: pair link, QR or `fabrik://` link

1. On the host, create a link:
   - GUI: **Settings → This machine → Pair a device**. Copy the link or show the QR.
   - Headless: `fabrik-server pair`.
2. On the client, either:
   - Paste the link into **Settings → Environments → Add environment**, then click **Add environment**, or
   - Click the `fabrik://pair?...` link. Fabrik opens or focuses itself with the pair dialog filled in.
3. Click **Pair**. A `fabrik://` link never pairs on its own. The click is always yours.

Links work once and last 10 minutes. Devices paired this way get **Work on projects** unless you change it (see [Permissions](#permissions)).

### Way 3: headless pair code

1. On the server:
   ```bash
   fabrik-server pair                  # Work on projects
   fabrik-server pair --preset view    # or full, work, view
   ```
2. On the client, **Settings → Environments → Add environment**, and enter the code and the server address.
3. The client sends a proof built from the code and the server's certificate fingerprint. The raw code never travels over the network.

## Permissions

Every paired device has its own permissions. The server checks them on every call, every list and every live event, so a device sees and does only what it is allowed.

### Presets

| Preset | Projects | Capabilities |
|---|---|---|
| **Full access** | All projects in shared folders | All nine |
| **Work on projects** | All projects in shared folders | View, chat, run, edit, git write, add projects |
| **View only** | All projects in shared folders | View |
| **Custom** | Chosen projects (shows as Custom) | Any mix you pick |

Defaults:
- Approval (way 1) starts at **Work on projects**.
- Pair codes and links (ways 2 and 3) give **Work on projects**.
- Devices paired before this version (v1) keep **Full access**, so nothing breaks on upgrade. Tighten them in the host's device list.

### The nine capabilities

| Capability | What it allows |
|---|---|
| View | See projects, chats, wiki, graph, history and files. Always on: without it the device is useless, so revoke instead |
| Chat with agents | Send messages to agents in shared projects |
| Run work | Start agent runs, flows, wiki builds, queue jobs and scheduled work |
| Edit project data | Change tasks, notes, memory and canvas content, and write files |
| Git write | Commit, push, branch, stash and discard in shared repos |
| Terminal | Open terminals and run commands on this machine. Also needs the host's **Allow terminal access** setting on |
| Add projects | Create projects inside shared folders and clone repositories |
| Machine setup | Install or update agent CLIs, RTK, git hooks, MCP registration and engine settings |
| Port forwarding | Forward remote listening ports to `127.0.0.1` on this machine. Also needs the server's port forwarding setting on (`--no-ports` turns it off) |

### Project scope and shared folders

- **All projects** means every project inside the shared folders.
- **Chosen projects** limits the device to the projects you list. Anything else is denied, even inside a shared folder.
- Shared folders are the outer limit for every device, Full access included. A project outside them is never reachable.
- A denied call returns `permission_denied:` with the capability or project named. Each denial is written to the audit log.

### Edit later

In the GUI (host):
1. **Settings → This machine → Paired devices**. Each device shows its preset.
2. Click **Edit permissions**.
3. Pick an **Access preset**, or set project access and capability toggles.
4. Save. Open connections change at once. No reconnect needed.

From the server, headless:

```bash
fabrik-server devices list                              # find the device id or name
fabrik-server devices permissions laptop --preset work   # reset to a preset
fabrik-server devices permissions laptop --deny terminal # take one capability away
fabrik-server devices permissions laptop --allow git_write
fabrik-server devices permissions laptop --projects /srv/projects/app,/srv/projects/lib
fabrik-server devices permissions laptop --projects all  # back to all projects
```

- `--preset` runs first. Then `--allow` and `--deny`, then `--projects`. Without flags the command only prints the current permissions.
- Capability names: `view`, `chat`, `run`, `edit`, `git_write`, `terminal`, `add_projects`, `machine_setup`, `port_forward`.
- Project paths must be absolute and inside a shared folder.

## Discovery and firewall

Discovery finds Fabrik servers on your LAN and tailnet, on whatever TCP port the server uses (discovery itself is always UDP 7421). It is a convenience. Pairing still needs your approval or a code.

### When it runs

- Only while **Settings → Environments** is open on the client. It probes every 5 seconds and stops when you leave the page.
- Entries disappear about 15 seconds after the host stops answering.
- Nothing runs in the background, and nothing pops up.
- Hosts answer all the time while sharing is on. Turn that off with **Let other machines find this one** in **Settings → This machine**, or with `discovery: false` in `config.yaml` (there is no CLI flag).

### What it uses

- UDP port **7421**. The server listens on all its addresses for probes, and only answers probes from loopback, Tailscale and private LAN addresses. Other sources are ignored.
- The client sends probes to the broadcast address of each private network it is on, and to each online Tailscale peer.
- Tailscale peers are found with the `tailscale` command. If it is not installed or not on the `PATH`, the client shows "Tailscale not found — showing LAN only". Install the Tailscale app on the client so it can find tailnet machines.
- A host bound to a LAN IP but found over Tailscale is marked **LAN only** when this machine cannot reach its bind address.
- If two machines answer with the same identity, the entry shows "Several machines claim this identity" and **Pair** is disabled until only one answers.

### Firewall

Allow these on the host:

| Port | Protocol | Why |
|---|---|---|
| 7421 | UDP | Discovery. Clients find the host |
| Server port (`fabrik-server status` shows it) | TCP | The connection itself |

- **Windows:** the first time you turn on **Share this machine**, Windows asks whether to allow Fabrik through the firewall. Allow it on private networks. Without it, discovery cannot reach the host.
- **macOS:** when sharing starts, the firewall may ask to allow incoming connections for Fabrik. Allow them.
- **Linux (ufw):** `sudo ufw allow 7421/udp` and `sudo ufw allow <server-port>/tcp`.
- **Linux (firewalld):** `sudo firewall-cmd --add-port=7421/udp --permanent` and the TCP port, then `sudo firewall-cmd --reload`.
- **Tailscale:** the tailnet interface is usually allowed already. If discovery finds nothing over Tailscale, check the Tailscale firewall rules and the host's Tailscale status.

## Random port

- On the first start, the server picks a free random TCP port and saves it in `config.yaml`. Later starts reuse it.
- The GUI shows it under **Address in use** in **Settings → This machine**. The server shows it in `fabrik-server status`.
- A port you set yourself (`--addr ip:port`, or **Custom share address** with a port) stays as you set it.
- Pair links always carry the real port.

## Live mirroring

Work started on one GUI shows up on every GUI that views the same machine. Watching does not start anything twice.

| What | Where it shows up |
|---|---|
| Wiki builds | Wiki view shows the active build, with its stage and page |
| Chats | The chat list shows sessions with an active turn. Open one to see the transcript and live output |
| Flows and queue jobs | Flow runs and the board queue show active and finished jobs |
| Terminals | Terminal sessions created by another GUI appear as tabs in the terminal dock |

- Opening a GUI in the middle of a run catches up with what is running now.
- Any GUI that views a terminal can type into it, resize it and close it, like the GUI that started it. The last resize wins.
- Closing a terminal tab here does not kill the session. **Close session** does.
- Cancel and stop work from any GUI with the same permissions as starting it.

## Connected indicator

While sharing is on, the footer shows **N connected** next to the switcher. Hover it to see the device names.

## Switching environments

1. Click the environment name at the left of the footer.
2. The app reloads and shows that environment's projects, chats and runs.
3. `This machine` is always there and cannot be removed.

Only one environment is shown at a time. Work on other environments keeps running.

## What runs where

| Thing | Where it runs | Notes |
|---|---|---|
| Queue jobs, workflows, agent chats | Remote | Keep running when your GUI is closed |
| Agent CLIs and their logins | Remote | Install and log in on the remote |
| Project git clones | Remote | Remotes work on their own clones |
| Results | Come back via git | Push from the remote, pull on your PC. No file sync |
| Terminal tab | Remote | Needs the host's terminal setting on (`--no-terminal` or `terminal: false` turns it off) and the device's Terminal capability |

Local-only actions are hidden on remote environments:
open in editor, reveal in file explorer, OS folder dialogs, CLI install,
Quick Reach, and drag & drop of files.
To add a project on a remote, pick a folder under the server's roots, or **Clone from git URL**.

### Clone from git URL

- Accepts `https://`, `ssh://`, and `user@host:path` URLs.
- The clone uses the server's own git credentials.
- The SSH host key for the git host must already be known on the server (see troubleshooting).

## Port forwarding

Remote dev servers keep running on the remote. Forward a port and it appears on your PC at `127.0.0.1:<local port>`.

- While a device with the **Port forwarding** capability is connected, the server scans its listening TCP ports every 2 seconds and reports new, changed and closed ports.
- The footer **Ports** popover lists remote ports. Click **Forward** to map one (Fabrik picks a free local port), or add a manual forward for a port Fabrik did not discover.
- Tunnels run inside the existing pinned TLS 1.3 connection (`/v1/tunnel`), so there is no extra firewall port. HTTP, WebSocket, HMR and plain TCP databases all work.
- The tunnel target is `127.0.0.1` or `::1` on the remote only. The server refuses its own port. Each device gets 64 concurrent tunnels; revoking the device or stopping the server closes them immediately.
- Server-wide switch: `--no-ports` turns forwarding off, `--ports` (the default) turns it on. The device still needs the capability.

## Commands

```bash
fabrik-server start [--addr ip[:port]|auto] [--advertise-addr ip] [--root dir]... [--no-terminal] [--ports|--no-ports]
fabrik-server pair [--preset full|work|view]
fabrik-server devices list
fabrik-server devices permissions <id|name> [--preset full|work|view] [--allow cap,...] [--deny cap,...] [--projects all|<abs path>,...]
fabrik-server devices revoke <id>
fabrik-server cert rotate
fabrik-server providers status
fabrik-server providers install <all|claude|opencode|cursor|antigravity>
fabrik-server providers login <claude|opencode|cursor|antigravity>
fabrik-server doctor
fabrik-server status
fabrik-server service install
fabrik-server service uninstall
fabrik-server version
```

- `--root` may be repeated. It replaces the saved roots. Default: `~/fabrik-projects`. Each root must be a specific folder: not your home folder, not a folder containing it, not a file system root, and not a folder containing Fabrik's data dir. The server refuses to start otherwise.
- `--terminal` and `--no-terminal` cannot be used together.
- The address must be loopback, Tailscale (`100.64.0.0/10`), or private LAN. `0.0.0.0` and `::` are refused. `--addr auto` picks the machine's Tailscale IPv4 address.
- `--advertise-addr` adds a certificate SAN when the listening address is behind a proxy or sidecar. It passes the same loopback/Tailscale/private-LAN check.
- `--no-ports` disables port forwarding for every device; `--ports` re-enables it. They cannot be used together.
- `providers status` lists the four ACP CLIs and their versions; `providers install <all|claude|opencode|cursor|antigravity>` (re)installs one or all of them; `providers login <claude|opencode|cursor|antigravity>` opens that provider's login flow. `doctor` checks the toolchain, providers, volumes and Tailscale address.
- Port: a random free port, chosen at the first start and saved in `config.yaml`. Pass `--addr ip:port` to pin a specific port.

## Managing devices

List paired devices and their presets:

```bash
fabrik-server devices list
```

Revoke one (on the server):

```bash
fabrik-server devices revoke <id>
```

Live connections from that device close within a few seconds.
In the GUI host, use **This machine → Paired devices → Revoke**.

On the device that was revoked, **Forget** the environment (it asks the server to revoke too, if reachable).
To connect again, pair with a new link.

## Rotating the certificate

```bash
fabrik-server cert rotate     # prints the new fingerprint
# restart the running server so it uses the new certificate
```

Every paired device now shows **Certificate changed** and must be forgotten and paired again.
This is expected after a rotation. If you did not rotate, do not re-pair. Investigate first.

## Running as a service

**Linux (systemd user unit)**

```bash
fabrik-server service install       # writes ~/.config/systemd/user/fabrik-server.service and enables it
loginctl enable-linger $USER        # keep it running after logout
systemctl --user status fabrik-server
```

Remove it with `fabrik-server service uninstall`.

**macOS (LaunchAgent)**

```bash
fabrik-server service install       # writes ~/Library/LaunchAgents/io.w4y.fabrik.server.plist and loads it
```

**Windows (Task Scheduler, at logon)**

```powershell
fabrik-server service install       # creates the scheduled task "FabrikServer"
schtasks /Run /TN FabrikServer      # start it now, or sign out and back in
```

The service runs `fabrik-server start` with no flags, so run `start --addr ...` once first to save the address and roots.

## Troubleshooting

Next step first: check `fabrik-server status` on the server, then find your symptom below.

| You see | Meaning | Fix |
|---|---|---|
| `connecting` | First connection or a retry is starting | Wait a few seconds. If it stays, check the server is running |
| `connected` | Fine | Nothing to do |
| `reconnecting` | Link dropped. Retrying with backoff (1 s up to 30 s) | Wait. Work keeps running on the server |
| `offline` | Server unreachable | `fabrik-server status` on the server. `tailscale status` on both sides. Check the address (LAN IPs can change) and firewall for the server port |
| `version-mismatch`: "Server is vX, this app is vY" | Major or minor version differs | Update the older side. Re-run the install script with `FABRIK_SERVER_VERSION=vX.Y.Z` for the server |
| `pin-mismatch`: "Certificate changed" | Server certificate is not the pinned one | If you rotated it: Forget, then pair again. If not: do not connect until you know why |
| `revoked`: "Device revoked" | The device was revoked on the server | Forget the environment, then add it again with a new `fabrik-server pair` link |
| `permission_denied: ...` | The device lacks the capability, or the project is outside its scope | Ask the host to check the device's permissions (**Edit permissions**, or `fabrik-server devices permissions`) |
| Discovery shows nothing | The host is not sharing, discovery is off, a firewall blocks UDP 7421, or you are not on the same LAN or tailnet | Check **Share this machine** and **Let other machines find this one** on the host. Allow UDP 7421 (see Firewall). Keep **Settings → Environments** open while you look: discovery runs only there |
| "Discovery unavailable (port 7421 in use)" | Another Fabrik on this machine holds UDP 7421 | Quit the other Fabrik (GUI or `fabrik-server`). Sharing still works; pair with the address or a link |
| Discovery shows "LAN only" next to a host | The host's LAN address is not reachable from this machine | Pair over the Tailscale address (`fabrik-server start --addr <tailscale-ip>`), or use a link |
| "Tailscale not found — showing LAN only" | The `tailscale` command is missing from this machine | Install Tailscale on this machine so tailnet hosts are found. LAN discovery works without it |
| "Several machines claim this identity" | Two machines answer discovery with the same identity (often a copied data dir) | Pair by link or code with the one you mean. Do not copy `server/` between machines |
| Approval: "This machine can't approve requests" | The host is headless, or has no window | Run `fabrik-server pair` on the host and enter the code on the client |
| Approval: "Request denied" | The host clicked **Deny**. The host then ignores that device for 10 minutes | Wait 10 minutes, or check the codes match and try again |
| Approval: "Request expired" | No decision within 2 minutes | Click **Pair** again and tell the host to look |
| Approval: "Too many requests" | The host allows 5 requests from one address in 10 minutes | Wait up to 10 minutes, then try again |
| `certificate` or code mismatch during approval | The codes on the two screens differ | Click **Deny** on the host. Someone may be between the two machines. Check the network before trying again |
| `pairing code invalid or expired` / "Pair code expired" | Codes are single use and last 10 minutes | Run `fabrik-server pair` again |
| `too many attempts, wait 15 minutes` | 5 failed attempts from one IP within 10 minutes | Wait 15 minutes. Check `audit.log` for `pair_ip_blocked` |
| Pairing refused after many failures | 20 failures from any IPs within 10 minutes (`pair_lockdown`) clears all pending codes | Run `fabrik-server pair` again. Check `audit.log` |
| `another Fabrik engine is running (kind=... pid=...)` | Another engine holds `engine.lock` on this machine | `fabrik-server status` shows who. Stop it: `systemctl --user stop fabrik-server` (Linux), or quit the GUI. Or connect to it as an environment |
| `clone failed: ... the server needs git access to this host` | The server does not know the git host's SSH key, or has no credentials | On the server: `ssh -T git@<host>` once (accept the host key), then retry the clone |
| `no --addr given and Tailscale not found` | No saved address and no Tailscale IP | Pass `--addr <ip>` |

## Security notes

- **TLS 1.3 only.** There is no plaintext mode. The server uses a self-signed ECDSA P-256 certificate.
- **Certificate pinning.** The pair link, or the certificate the client sees during approval, sets the fingerprint. The GUI refuses any other certificate for that environment.
- **Numeric comparison.** Approval shows the same six-digit code on both screens. The code is derived from both nonces and both sides' view of the certificate. A man in the middle has a different certificate, so the codes differ.
- **Proofs, not raw codes.** A pair code is 128 bits and random. The client sends `HMAC-SHA256(key = SHA-256(code), msg = the server certificate fingerprint it saw, as hex)`, never the code itself. A relaying attacker presents a different certificate, so the proof fails. Codes cannot be brute-forced.
- **Approval is never automatic.** Requests reach you only while sharing is on. You click **Allow** each time. A denied device is ignored for 10 minutes.
- **Network allowlist.** The server binds only to loopback, Tailscale (`100.64.0.0/10`, `fd7a:115c:a1e0::/48`), or private LAN ranges. Connections from other ranges are dropped before TLS. There is no public-internet bind. Discovery answers only the same ranges.
- **Paired devices only.** Every request needs a device token. The server stores only its SHA-256 hash.
- **Token storage.** The GUI keeps the token in the OS keychain. It never reaches the webview.
- **Per-device permissions.** Enforced on the server for every call, list and event. Unknown methods are denied. Changes apply at once to open connections.
- **Path confinement.** Paths must stay inside the shared folders. `..` and symlink escapes are refused. Paths nested in request payloads are checked too. A shared folder that would expose Fabrik's own state or the home folder is refused.
- **Terminal access.** Needs both the host's terminal setting and the device's Terminal capability. When the host setting is off, the terminal service is not offered and terminal output and state events are not streamed to paired devices.
- **Port forwarding.** Targets are limited to `127.0.0.1` or `::1` on the remote and never the server's own port. Tunnels are multiplexed inside the pinned TLS 1.3 connection, so they add no listening port on the remote or on your PC. Each device is capped at 64 streams; revoking it closes them immediately.
- **Revocation.** Revoke in **Paired devices** or with `fabrik-server devices revoke <id>`. Open connections close within seconds.
- **Audit log.** `audit.log` records pairing, approvals and denials (by a hash of the request id, never the id itself), connections, auth failures, permission denials, revocations and certificate rotation. It never records call payloads. Location: `<data dir>/server/audit.log`.

## Files and locations

On Windows, the `0600` modes below are not enforced by ACLs. The state files (`key.pem`, `devices.json`, `config.yaml`, `audit.log`) rely on the user profile's ACLs, so keep the profile private to your account.

The server state dir is `<data dir>/server/`. The data dir is the first that applies:

1. `$FABRIK_MEMORY_DIR` if set
2. `$FABRIK_DATA_DIR` if set
3. Default: Windows `%AppData%\io.w4y.fabrik`, macOS `~/Library/Application Support/io.w4y.fabrik`, Linux `~/.config/io.w4y.fabrik`

| File | In `server/` | What it is |
|---|---|---|
| `config.yaml` | yes | Address and saved port, roots, terminal setting, port forwarding, share toggle, discovery (`discovery: false` turns it off) |
| `cert.pem`, `key.pem` | yes | TLS certificate and private key (mode 0600) |
| `devices.json` | yes | Paired devices, their permissions, and token hashes only |
| `pending-pairs.json` | yes | Unused pair codes (hashed) |
| `audit.log` | yes | JSON lines audit log |
| `engine.lock` | yes | Lock held by the running engine (server or GUI) |
| `server-id` | yes | Stable server identifier |
| `environments.json` | no, in the data dir | Environments known to the GUI. No tokens |
| Device token | OS keychain | Service `io.w4y.fabrik.remote`, one entry per environment |
| systemd unit | `~/.config/systemd/user/fabrik-server.service` | Linux service |
| LaunchAgent | `~/Library/LaunchAgents/io.w4y.fabrik.server.plist` | macOS service |
| Scheduled task | Task Scheduler: `FabrikServer` | Windows service |
| Binary (install script) | `~/.local/bin/fabrik-server` | Override with `FABRIK_SERVER_INSTALL_DIR` |

Install script environment variables:

| Variable | Effect |
|---|---|
| `FABRIK_SERVER_VERSION` | Release tag to install, e.g. `v3.0.0`. Default: latest |
| `FABRIK_SERVER_INSTALL_DIR` | Install directory. Default: `~/.local/bin` |
| `FABRIK_SERVER_SKIP_CHECKSUM` | `1` skips SHA-256 verification. Not recommended |

The install script verifies the binary against `checksums.txt` from the same release and refuses to install on a mismatch.
