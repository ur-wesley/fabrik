# GUI Self-Update — Tauri-style in-app updater for the Wails GUI

Status: implemented (pending first signed release) · 2026-12-06 · scope: `gui/`, `cli/canvasapi`, `.github/workflows/release.yml`, `scripts/`

## Next action

1. Generate the key, add secret `FABRIK_UPDATE_SIGNING_KEY`, commit the public key (see `docs/RELEASING-UPDATES.md`).
2. Cut an rc pre-release and run the manual e2e per OS from section 3. Note: the `include_prereleases` opt-in from section 3 was NOT implemented, so installed clients cannot discover rc builds yet.
3. Verify the NSIS installer compiles in CI (not compiled locally).

**Decisions taken:** (1) prompt-then-install UX: banner → user clicks Install → progress → restart · (2) ed25519-signed update manifest, public key embedded in the app · (3) one Install click updates the GUI-managed CLI first, then the GUI · (4) Windows installer switches to per-user scope (`%LOCALAPPDATA%\Programs\Fabrik`), so updates need no UAC prompt.

---

## 0. Findings (current state)

| Area | What exists | Gap |
| --- | --- | --- |
| Detection | `gui/internal/appupdate/appupdate.go`: `Check()` probes the GitHub release, 15 min cache, picks the platform asset (`platformAsset`), and exposes `DesktopService.CheckAppUpdate` (`gui/rpc_desktop.go:36`) | Only returns status + `DownloadURL`. Nothing downloads or installs |
| CLI updater | `cli/internal/selfupdate`: fail-closed sha256, platform swap (Windows detached helper), version verify + rollback. GUI calls it through `cli/canvasapi/cli_install.go` (`UpdateCLI`) | Binary-only. Can't handle installers or `.app` bundles, and has no signature check |
| Release | `release.yml` builds an NSIS `.exe`, a `.dmg`, an `.AppImage` and a `.deb`, plus `checksums.txt` and a provenance attestation | No signature, no manifest, no format that can be swapped on macOS (`.dmg` needs mounting) |
| Windows install | `project.nsi`: `WAILS_INSTALL_SCOPE` defaults to `machine` (Program Files) | A silent update would need elevation |
| macOS signing | Ad-hoc `codesign` only, not notarized | Fine for in-app replace: a Go HTTP download sets no quarantine xattr. Don't add one |

Wails v3 has **no built-in updater**, so we build the Tauri flow ourselves: check → download → verify signature → install → relaunch.

---

## 1. Design

### 1.1 Signed update manifest (replaces per-asset trust)

The release workflow publishes `gui-update.json` plus `gui-update.json.sig`:

```json
{
  "version": "3.3.0",
  "pub_date": "2026-12-10T12:00:00Z",
  "notes_url": "https://github.com/ur-wesley/fabrik/releases/tag/v3.3.0",
  "platforms": {
    "windows-amd64": { "asset": "fabrik-gui-windows-amd64-installer.exe", "sha256": "…", "size": 0, "kind": "nsis" },
    "darwin-arm64":  { "asset": "fabrik-gui-darwin-arm64.app.tar.gz",     "sha256": "…", "size": 0, "kind": "app-tar" },
    "linux-amd64":   { "asset": "fabrik-gui-linux-amd64.AppImage",        "sha256": "…", "size": 0, "kind": "appimage" }
  },
  "cli": { "windows-amd64": { "asset": "fabrik-windows-amd64.exe", "sha256": "…" }, "…": {} }
}
```

- **Why sign a manifest and not each asset:** the signature covers `version`. With per-asset signatures, an attacker who controls the release could serve an *older* correctly signed installer as "latest" (a downgrade or replay). Signing the manifest binds asset, hash and version together.
- The signature is raw ed25519 over the exact manifest bytes, base64-encoded in the `.sig` file. Only Go stdlib `crypto/ed25519` is used, with no new dependency.
- The client accepts the manifest only if all of these hold: the signature verifies against **any** embedded public key (a list, so keys can be rotated), `manifest.version == release tag`, the version is strictly newer than the current one (`IsNewerSemver`), and the platform entry exists.
- After download, the file's sha256 must equal the hash in the signed manifest. Size is checked too, and the existing 256 MiB cap still applies.
- The CLI hashes in the manifest let the GUI verify the CLI binary against the same signed source (see 1.4).

### 1.2 Backend: `gui/internal/appupdate` grows into check + stage + apply

```
appupdate/
  appupdate.go     // Check (existing), now driven by the manifest
  manifest.go      // fetch + verify gui-update.json(.sig); embedded pubkeys
  download.go      // stream to staging dir with progress callback, sha256 verify
  apply.go         // Apply(): dispatch by kind
  apply_windows.go // nsis
  apply_darwin.go  // app-tar
  apply_linux.go   // appimage / unsupported (.deb)
```

The staging dir is `<UserCacheDir>/fabrik/updates/<version>/`. It is cleaned on the next successful start.

State machine, exposed to the frontend:
`idle → checking → available → downloading(pct) → verifying → ready → applying → (process exits)`, plus `error(msg)` and `unsupported(reason)` at any point.

New `DesktopService` RPCs (`gui/rpc_desktop.go`):
- `CheckAppUpdate(force)`: existing. It now also reports `can_self_update` and `unsupported_reason`.
- `DownloadAppUpdate()`: starts the background download. Progress goes out as a Wails event `app-update:progress`.
- `InstallAppUpdate()`: updates the CLI, then applies the GUI update and quits. It refuses unless the state is `ready`.

### 1.3 Per-platform apply

| Platform | Install type | Apply strategy |
| --- | --- | --- |
| Windows | NSIS, per-user | Copy the staged installer to temp and spawn it detached with `/S /UPDATE /D=<current install dir>`, then the GUI quits. NSIS `.onInit` waits for the old process to exit (by PID or a mutex), and when `/UPDATE` is set, `.onInstSuccess` relaunches `fabrik-gui.exe`. |
| macOS | `.app` bundle | Extract `.app.tar.gz` into a staging dir **next to** the current bundle (same volume, so `rename` is atomic). Rename current → `fabrik-gui.app.old`, staged → `fabrik-gui.app`, then `open -n` the new bundle and quit. On the next start, delete `.old`. If the parent dir isn't writable, report `unsupported` and fall back to the "Download" link. |
| Linux | AppImage (`$APPIMAGE` set) | Write the new file next to `$APPIMAGE`, `chmod +x`, `rename` it over the old one, `exec` the new path. |
| Linux | `.deb` / other | `unsupported("installed via package manager")`. The banner shows "Download" and the release link, no Install button. |
| Dev builds | non-semver version | `status: dev`. Never offers an install (existing behavior). |

Rollback: on Windows the installer runs atomically. On macOS and Linux, keep the previous copy (`fabrik-gui.app.old` or `<AppImage>.old`) until the new version has started cleanly and called `appupdate.ConfirmStartup()`. After that, Settings → About offers "Restore previous version" for one release cycle. Automatic crash-loop detection and rollback are out of scope for v1.

### 1.4 CLI in the same flow

`InstallAppUpdate()` order:
1. Resolve the GUI-managed CLI path. This is the same path the GUI auto-installer already uses.
2. Call `canvasapi.UpdateCLI` with `WantVersion = manifest.version` and `ExactVersion = true`. Add an optional `ExpectedSHA256` to `selfupdate.Config` so the hash from the signed manifest is checked on top of the `.sha256` file.
3. If the CLI update fails, **abort before touching the GUI** and show the error. Mismatched versions are worse than an older pair.
4. Apply the GUI update.

If the user's CLI is **not** GUI-managed (npm/go install on PATH), skip it and show a notice: "CLI at <path> is vX; update it with `fabrik self-update`."

### 1.5 Frontend (SolidJS)

- `features/app-update/` gets a store, a banner and an About-pane card:
  - **Banner** (shell top, dismissible per version): "Fabrik 3.3.0 is available · Release notes · Install".
  - **Install dialog** steps: "Downloading… 42%" → "Verifying…" → "Ready. Fabrik will restart." The **Restart now** button shows a warning if agent runs or terminals are active ("N agent runs in progress will be interrupted").
  - **Settings → About**: current/latest version, "Check for updates", last checked time, auto-check toggle (default on).
- Check timing: 10 s after startup, then every 6 h. The existing 15 min cache in `Check` stays.
- Mock handlers go in `lib/api/mock/` for every new RPC, so `FABRIK_CANVAS_FAKE=1` covers the whole flow.

### 1.6 Release pipeline (`release.yml`)

- **macOS build:** also run `tar -czf fabrik-gui-darwin-arm64.app.tar.gz -C bin fabrik-gui.app`, so the `.dmg` stays for first installs.
- **Windows build:** set `WAILS_INSTALL_SCOPE=user` and add `/UPDATE` handling to `project.nsi` (wait for the old process, relaunch on success).
- **New step in the `release` job**, after `create checksums.txt`: `node scripts/make-update-manifest.mjs --version … --dist dist`. It writes `gui-update.json`, then signs it with `FABRIK_UPDATE_SIGNING_KEY` (Node `crypto.sign(null, data, ed25519Key)`). The step **fails the release** if the secret is missing or any platform asset is absent.
- Verify-after-sign step: re-check the signature with the committed public key, which catches a mismatched secret.
- The manifest and `.sig` are added to `dist/` before the draft release is created, so they are covered by the attestation too.

### 1.7 Key management

- `scripts/gen-update-key.mjs` prints a new key pair (private key as PKCS8 PEM, public key as raw base64).
- Public keys live in `gui/internal/appupdate/update-pubkeys.txt` (one base64 key per line, `#` comments), `go:embed`ed by the app and read by the CI verify step.
- Rotation: ship a release that embeds the old and new keys, switch the CI secret to the new key, then drop the old key one release later.
- **Losing the private key means no more auto-updates** for installed clients. Users would have to reinstall manually. Back it up offline.

---

## 2. Phases (one PR each, under 400 lines where possible)

| # | Slice | Contents | Depends on |
| --- | --- | --- | --- |
| 1 | Release signing | key scripts, `make-update-manifest.mjs`, release.yml manifest + sign + verify, macOS `.app.tar.gz` | — |
| 2 | Windows per-user + `/UPDATE` | `project.nsi` scope + wait/relaunch, release.yml env | — |
| 3 | Backend verify + download | `manifest.go`, `download.go`, pubkeys, state machine, `DownloadAppUpdate` RPC + progress event, tests | 1 |
| 4 | Backend apply | `apply_{windows,darwin,linux}.go`, `ConfirmStartup`, staging cleanup, CLI-first ordering, `selfupdate.Config.ExpectedSHA256` | 2, 3 |
| 5 | Frontend | store, banner, install dialog, About card, mocks, active-run warning | 3 (UI), 4 (install) |
| 6 | Docs + bootstrap | README/install docs; release note telling ≤3.2.x users to reinstall once (no updater, and machine→user migration on Windows) | 1–5 |

**Bootstrap reality:** versions ≤ 3.2.x have no installer. The first version with this feature must be installed by hand, and every version after that updates itself. On Windows, a per-machine install should be uninstalled before installing per-user, otherwise two copies exist. The new installer detects the old `HKLM` uninstall key and offers to remove it.

---

## 3. Testing

- **Unit (Go):** manifest signature valid / tampered byte / unknown key / version ≠ tag / downgrade / missing platform. Download: sha256 mismatch, size mismatch, cap exceeded, progress callbacks. Apply on macOS and Linux against a temp dir (rename + `.old` + `ConfirmStartup` cleanup). Windows apply builds the right installer args. CLI failure aborts the GUI apply.
- **Test seam:** `FABRIK_UPDATE_FEED` env override (manifest base URL) plus an injectable key list, so e2e can run against a local `httptest` feed signed with a test key. Ignored unless the build is non-release, or the key list is test-only.
- **Frontend (vitest):** store transitions, banner dismissal per version, dialog progress, unsupported state hides Install.
- **Manual e2e per OS:** cut a pre-release `vX.Y.Z-rc.1`, install it, publish `rc.2`, then click Install and confirm the restart lands on rc.2 with the CLI also on rc.2. Pre-releases need `Check` to opt in (`include_prereleases` setting, default off).

## 4. Risks

| Risk | Mitigation |
| --- | --- |
| Signing key leak | Key only in a GitHub environment secret limited to tag-triggered release runs. Rotation via the multi-key list |
| Signing key loss | Offline backup, documented in PLAYBOOK.md |
| macOS `/Applications` not writable (standard user) | Report `unsupported` and fall back to the download link. No sudo prompt in v1 |
| New version crashes on start | `.old` kept and "Restore previous version" offered (macOS/Linux). On Windows, reinstall the previous installer from the release page |
| Update interrupts an agent run | Restart warning lists active runs. Install is never automatic |
| Release missing a platform asset | Manifest step fails the release (fail-closed), so a draft release never publishes |

## 5. Out of scope (v1)

Delta updates · notarization / Developer ID signing · `.deb`/apt repo auto-update · headless `fabrik-server` self-update · forced/mandatory updates.
