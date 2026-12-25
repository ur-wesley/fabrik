# Fabrik UI inside T3 Code

Status: draft for approval. Nothing is built yet.

## Goal

Use Fabrik's screens (tasks, graph, memory, wiki, flows, ideas) inside the T3 Code desktop window, and
have them stay in sync with Fabrik without porting each change.

Non-goals: rewriting Fabrik in React, T3 mobile or hosted web, contributing upstream, remote access.

## Findings

Read from the T3 source (`pingdotgg/t3code` at `411777be`), its docs, Wails v3.1.0 and this repo.

| Fact | Consequence |
|---|---|
| A T3 custom frontend replaces the whole web UI; there is no panel plugin API | A Fabrik entry in T3's sidebar needs a T3 fork |
| T3 is React, Fabrik is SolidJS | Components cannot be dropped in |
| T3's CSP has `frame-src 'self' blob: http: https:` | An iframe to a loopback Fabrik server is allowed |
| T3's right panel has a built-in browser surface | Fabrik can be opened there with no fork |
| Wails has a `server` build tag that serves assets, bindings and events over HTTP; `gui/build/Taskfile.yml` has `build:server` | Fabrik's existing UI can probably be served unchanged |
| Wails server mode rejects cross-origin `/wails/runtime` calls and sends no CORS headers | Fabrik must load from its own origin, so not from `t3code://app` |
| `fabrik-server` (tag `headless`) has pairing and RPC over `/v1/ws`, not this UI | It is a different binary; do not extend it for this |
| `engine.lock` allows one Fabrik engine at a time | A second process conflicts with the open desktop app |
| Installed T3 is 0.1.17; `t3engine.PinnedT3Version` is 0.1.16 | The fork must match the installed app, not the pin |

## Approaches

- **A. Iframe (recommended).** Fabrik serves its own UI on loopback; T3 shows it. One Fabrik codebase, so
  Fabrik changes appear after a Fabrik rebuild. The T3 patch stays small. Cost: two visual styles, and
  shortcuts and theme need a small bridge.
- **B. Port screens to React in the fork.** Looks native, but every screen exists twice and must be kept in
  step by hand. This defeats the sync goal.
- **C. Select Fabrik's build as the custom frontend.** Replaces T3's UI entirely, and its backend calls
  fail from `t3code://app` without a new transport.

## Phase 0: spike (throwaway)

Answer these before writing product code:

1. Does `build:server` compile and start on Windows with the current `main.go` (tray, dock, single instance)?
2. Does `isWailsRuntime()` return true there, and do bindings and events work in a plain browser?
3. Does it render in T3's built-in browser panel?
4. Does it render in an iframe under `t3code://app`? Check local-network prompts, clipboard, drag and drop,
   and whether `frame-ancestors 'self' t3code:` is honoured.

Stop if 1 or 2 fails for reasons that need a Wails patch. If only 4 fails, ship Phase 1 alone.

## Phase 1: Fabrik served on loopback (no T3 fork)

1. Add a server-mode entry point that skips window, tray, dock and deep links, and takes the engine lock.
   Start with "desktop app or embedded server, not both"; show the lock holder when it is taken.
2. Bind `127.0.0.1` only, on a persisted free port. Never set `WebSocketAllowAllOrigins`.
3. Require a per-install secret: exchanged once for an HttpOnly cookie and checked on assets, runtime and
   event routes. The API can start terminals, and loopback is open to every local user and process.
4. Send `frame-ancestors 'self' t3code:` so ordinary websites cannot frame Fabrik.
5. Add an embedded mode (`?host=t3`) that hides window controls and the chat screens, since T3 has chat.
   Guard `Window`, `Browser` and `Clipboard` runtime calls that have no native window.
6. Add a command that starts the server and prints the URL.

Tests first: secret missing/wrong/valid, foreign Origin and Host rejected, loopback-only bind, lock
conflict message, embedded-mode chrome.

Done when: opening the URL in T3's browser panel shows live tasks, and an issue changed by CLI updates there.

## Phase 2: Fabrik entry in a T3 fork

1. Fork T3 outside this repo and branch from the tag matching the installed version.
   Requires Node 26.15.1, pnpm and T3's `vp` tool; this machine has Node 25.9.0 and neither of the others.
2. Add a `/fabrik` route modelled on `_chat.workflows.tsx`, holding one iframe.
3. Add one icon in `SidebarUtilityMenu` (`components/sidebar/SidebarChrome.tsx`).
4. Show a "Fabrik is not running" state with Retry.
5. Bridge by `postMessage` with strict origin checks both ways: theme, current project path, and
   "open this T3 thread". No commands and no secrets over the bridge.
6. Build with `vp build` in `apps/web`, then View > Use Custom Frontend… > `apps/web/dist`.

Done when: the sidebar icon opens Fabrik on the current project, and T3 chat still works.
Undo at any time: View > Restore Bundled Frontend.

## Phase 3: keep it current

- **Fabrik changes:** rebuild Fabrik. The T3 fork is untouched.
- **T3 updates:** find the new version's tag, rebase the patch, `vp i`, `vp run check`, rebuild. If no tag
  matches, use the bundled frontend until one does.
- Script those steps, and keep the T3 patch in new files apart from the sidebar edit and generated routes.

## Later, if wanted

Serve the UI from the running desktop process so both windows work together. This removes the lock
limitation but needs Fabrik's own HTTP transport, because Wails server mode is a separate build.

## Risks

- A custom frontend runs with T3's full desktop permissions. Only use a fork you build yourself.
- T3 changes quickly, so expect rebase conflicts in the sidebar file.
- Server mode is untested in this repo; Phase 0 exists to find that out cheaply.
