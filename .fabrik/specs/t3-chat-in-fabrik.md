# T3 chat inside Fabrik

Status: draft for approval. Nothing here is built. Builds on `t3code-frontend.md` (Fabrik inside T3).

## Goal

One chat for both apps. Fabrik's chat screen shows the real T3 chat in Fabrik's look, so sessions, running
work and projects are the same whether the user opens Fabrik or T3.

User decision (2026-12-24): variant C, "the T3 chat really is in Fabrik, styled like Fabrik", chosen for
easier future development.

Non-goals: porting T3's chat to SolidJS, changing T3's server, live-following between two separate windows.

## Findings

- Fabrik chat session ids are T3 thread ids, and both apps use `~/.t3` by default. Data is already shared.
- Fabrik streams only turns it started itself; its thread list is a one-shot snapshot.
- T3's server answers its pages with `frame-ancestors 'none'` and `X-Frame-Options: DENY`, so its own web UI
  cannot be framed. Our fork's build can be, when Fabrik serves it.
- T3's web client works single-origin: `/api`, `/ws`, `/oauth` and `/.well-known` can sit behind a proxy
  (its own dev server does this).
- Fabrik already obtains a T3 session token (`t3engine.issueAuthToken`).
- T3 has theme variables, custom CSS and stable `data-` attributes for styling.

## Approaches

- A. Both apps keep their own chat, synced live. Two chat UIs to maintain. Not chosen.
- B. Fabrik's chat inside T3 too. Two chats side by side in T3. Not chosen.
- **C. T3's chat inside Fabrik (chosen).** One chat UI, sync comes for free. Fabrik's composer extras go away.

## Design

### 1. Chat gate (Go)

- A loopback server built on `internal/embedserver`: persisted port, secret login, session cookie, Host and
  Origin checks. It runs in the desktop app and in `fabrik-embed`.
- It serves the fork's `apps/web/dist` and proxies only T3's API and WebSocket paths to the running T3 server.
- The T3 token is added by the proxy and never reaches the browser. The token has full T3 rights, so nothing
  passes the proxy without a valid gate session.
- `frame-ancestors` allows only Fabrik's own window origins.
- If T3 is not running, Fabrik starts it as today. If its version differs from the fork's, show a clear notice.

### 2. Fabrik mode in the T3 fork

- Active only when the chat gate says so. The same build stays normal inside the T3 desktop app.
- Shows thread list and chat. Hides the Fabrik icon and other T3 navigation Fabrik already covers.
- A Fabrik theme: colours, IBM Plex and JetBrains Mono, radii, spacing, light and dark, generated from
  Fabrik's design tokens so both stay in step. In T3 itself the theme is offered, not forced.
- Prefer theme variables and `data-` attributes over edits to T3 components, to keep rebases small.

### 3. Fabrik's chat screen

- The screen becomes a frame with loading, "T3 is not running" and Retry states.
- Fabrik's context sidebar stays outside the frame and follows the thread selected in it.
- Builds, Canvas and notifications open their thread in the frame.
- The old chat stays as a fallback behind a setting until the new one is accepted, and stays in use for remote
  Fabrik environments, which this version does not cover.

### 4. Projects and selection

- T3's project list is the shared list. Opening a project in Fabrik creates it in T3 if missing. T3 projects
  appear in Fabrik. Closing a tab in Fabrik hides it there only; nothing is deleted in T3.
- Fabrik keeps one live T3 subscription for project, thread and status changes.
- Inside one window, project and thread follow in both directions. Changes carry an origin marker so they
  cannot bounce back and forth.
- A separately opened app starts at the last known project and thread. It does not jump while in use.

## What goes away in Fabrik's chat

Flow bar, scope picker and Fabrik's own composer options. Flows and builds still start from Canvas, Flows and
Tasks. Their threads appear in the chat like any other.

## Order

1. Throwaway spike: the fork's build behind a token-adding proxy, against an isolated T3 server with its own
   data folder. Prove thread list, live streaming, sending a message and running in Fabrik's window.
   Stop and report if T3 cannot authenticate this way without server changes.
2. Chat gate with security tests.
3. Fabrik mode and theme in the fork, in parallel with 4.
4. Chat screen, context sidebar and project sync in Fabrik.
5. Combined test, then the user's acceptance, then removal of the old local chat.

## Risks

- T3 updates can break the patch or the proxied paths. The rebase script must run the combined test.
- The gate exposes a powerful token's rights to anything holding a gate session, hence the strict checks.
- The desktop app must ship or locate the fork's build (about 290 MB unpacked). For now it uses a configured
  folder; packaging is decided after acceptance.
