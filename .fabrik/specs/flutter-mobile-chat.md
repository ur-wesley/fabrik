# Fabrik mobile · native chat and live views from desktop clients

**Plan for review · Flutter on Android and iOS**

Open a chat on your phone while an agent works on a computer. When the agent changes a board, tap **Live Canvas** to see it update. Pinch to inspect a branch, tap **Follow desktop** to see where the desktop user is looking, then swipe down to continue typing. A second desktop connected to the same environment can share its own view with the phone.

**Release criterion.** A real Fabrik desktop client must be able to publish a changing non-chat view to a paired phone while native chat continues. Canvas and a generated document preview must work through the same viewer. A chat-only build is an internal milestone. A static screenshot or a phone that periodically fetches board data would leave the streaming requirement unmet.

## 1. Product boundary

| Owner | Responsibility |
| --- | --- |
| Flutter app | Pairing, environment switcher, chat list, transcript, composer, queue, connection recovery, and one generic live viewer accessible from a thread. |
| Fabrik desktop client | Choose what to share, render a specific view, publish changes and stop sharing. This can be the desktop hosting the environment or another authorized desktop connected to it. |
| Environment server | Own sessions, run agents, enforce access, identify the available sources for a chat and relay a selected stream to its viewer. |
| Headless environment | Serve chat independently and relay streams from attached desktops. If no client is publishing, explain that the view is unavailable. |

The desktop web UI owns rendering. Send rendered frames over a separate secure WebSocket. Flutter decodes images and handles navigation. The mobile app needs no Canvas model, graph layout engine, document renderer, Wails bindings or embedded desktop application. Adding a compatible view later should require a desktop publisher and a host resource check only.

**Proposed scope.** One active environment, one open stream per phone, foreground live updates, and read-only views. The user can change the phone's viewing area without moving the desktop user's camera. Exclude remote desktop control, arbitrary screen capture, terminal, Git operations, agent configuration and unattended permission approvals. Start with existing threads. New thread creation, uploads, push notifications and background delivery can be evaluated after the core flow works.

## 2. Chat is the home screen

### First use and return

1. **Connect.** Enter the shared computer's address and port over LAN or Tailscale. Show a friendly device name, compare six digits on the computer and phone, and approve on the host. For a headless server, support the existing console code flow. Explain expiry, denial and unreachable addresses separately.
2. **Find a chat.** Active threads appear immediately. Below them, show recently opened chats for this environment, with project, title, activity and latest known time. Deduplicate by session ID. Search the loaded list locally. Use a project and board picker to find older sessions without preloading the whole workspace.
3. **Return.** Open the last accessible thread and restore the reading position by message ID. If it disappeared, go to Chats. The header always identifies the environment. Switching environments stops both connections, clears private content and rejects delayed results from the previous connection.
4. **No active work.** Show recent chats and **Browse projects**. Distinguish an empty project from a host connection failure or insufficient access.

### Thread and composer

- Use a single scrolling transcript. Keep paragraphs selectable, allow code blocks to scroll horizontally and provide Copy. Render message text safely and require a tap before opening links. Group tool activity into expandable rows with concise titles and status. An unfamiliar event must leave the rest of the answer readable.
- Follow the live reply only while the reader is at the bottom. Scrolling up freezes the anchor and reveals **Jump to latest** with an unread count. Preserve the anchor while loading older messages, opening a stream, rotating the phone or raising the keyboard.
- Keep a draft per environment and session in memory. An idle thread offers **Send**. A running turn offers **Queue next** explicitly. Show queued, running, paused and failed states from the host. A view-only pairing shows why sending is unavailable. Never silently run a draft after reconnect.
- Show a **Needs attention** row for a live question or permission request. Display a concise description and direct the user to the desktop in the first release. Clear stale prompts after reconciliation. A stream cannot approve a request or trigger an agent operation.
- Keep Fabrik's neutral surfaces, blue accent, light and dark themes and readable monospace code. Use phone-sized text, system text scaling, labelled controls and at least 44 logical pixels per tap target. Avoid announcing every token to a screen reader. Announce completions, errors and requests for attention.

### Live content inside a conversation

1. A small **Live Canvas · Office PC** or **Preview · Plan** row appears near the related message when the server can associate it reliably. Otherwise use the thread header's **Live views** menu. Keep the menu scoped to the current session. A desktop may offer a view, but cannot take over the phone screen.
2. Tapping the row opens a resizable sheet above the transcript. A swipe expands it to full screen. Keep a compact chat status strip visible, including **New reply** and **Needs attention**. A tap returns to the exact message and draft.
3. Default to the shared viewport. Pinch or pan enters **Explore** and preserves a local camera as frames arrive. **Follow desktop** restores the publisher's camera. **Fit** requests the shared content bounds. A document uses page and scroll controls in the same viewer.
4. If two desktops offer the same board, show their host-verified names. Never silently switch the source. When sharing ends, show **Sharing stopped** and a return-to-chat action. On access loss, clear the view immediately.

## 3. Native chat implementation

Create a standalone Flutter project in `mobile/`. Keep network code in plain Dart and use Flutter state objects scoped to the active environment. Keep the thread controller alive under the viewer. Start with a typed repository, immutable state and one reducer for snapshots and events. Widgets dispatch actions and render state.

| Proposed module under `mobile/lib/` | Owns |
| --- | --- |
| `environment/` | Saved hosts, pairing, secure credential storage, certificate identity, selected environment and connection generation. |
| `transport/` | Pinned HTTPS and WSS, version checks, typed RPC calls, result correlation, cancellation, replay cursor, retry and lifecycle. |
| `chat/` | Inbox, history window, live turn reducer, queue, drafts, reading anchors, permission and delivery states. |
| `views/` | Stream offers, viewer lifecycle, bounded image decoding, gestures, source status and accessible descriptions. |
| `app/` | Navigation, theme, app lifecycle, dependency construction and privacy cover when backgrounded. |

### Existing API contract

| Operation | Existing behavior to reuse |
| --- | --- |
| Pair | HTTPS `/v1/pair/request` and polling at `/v1/pair/request/{id}`. For console codes follow the existing client proof flow at `/v1/pair`. |
| Connect | Device-authenticated `/v1/ws`. Exchange protocol 1 `hello` frames. Check server ID, boot ID and compatible Fabrik major/minor versions. Development builds require a matching `dev` host. Read `$server.Permissions`. |
| Find threads | `ChatService.ListActiveSessions()` lists running turns. Resolve recent IDs via `ChatService.GetSession`. Browse with `CanvasService.ListProjects`, `CanvasService.ListBoards` and `ChatService.ListSessions`. |
| Load one thread | `ChatService.History(sessionID, 50)`, `ChatService.ActiveTurn`, `ChatService.ListQueue` and, on demand, `ChatService.ListArtifacts`. History returns a tail. Increase its limit on demand, merge by ID and preserve the anchor. Measure large histories before adding cursor pagination. |
| Participate | Call `ChatService.SendStream` once for an idle thread or `ChatService.Enqueue` for an explicit queued reply. Both require `chat`. Render the same events for desktop and phone turns. |
| Refresh | Handle `canvas-chat-session-created`, `canvas-chat-patch`, `canvas-chat-done`, `canvas-chat-error`, `canvas-chat-history-changed`, `canvas-chat-queue` and `canvas-chat-artifacts-changed`. |

### Reconciliation rules

1. **Join mid-turn.** Buffer incoming events before loading snapshots. Key saved messages by server, session and message ID. Build a provisional answer from the active turn. For that turn apply buffered patches only above `last_index`. The host coalesces text and caps the snapshot at 500 events or 2 MiB. Never infer the index from the array length. Treat live text as provisional until history confirms it.
2. **Manage races.** Deduplicate live updates by session, turn and index. On the first patch of an unfamiliar turn, refresh the history tail to pick up the desktop user's message. When the turn changes during loading, refresh the active turn and history together. If a patch index is missing, refresh the active turn. Global event sequence numbers may skip because of access filtering. A global gap alone does not establish a missing chat patch.
3. **Finish once.** On completion or failure, reconcile provisional rows with persisted history. A late RPC result must never append a second reply. A rejected send must leave the existing turn active. On rewind or history rewrite, replace the loaded window and remove rows cut by the host.
4. **Protect drafts.** Serialize sends per thread. Keep the submitted copy separate from the next draft. On a busy rejection offer **Queue next** with the original text. On an uncertain send or enqueue, show **Delivery unknown**, refresh history and queue, and require explicit resend. Two identical texts are not proof of duplicate delivery.
5. **Come back from sleep.** Stop view traffic when backgrounded. Reconnect chat first with bounded exponential backoff and jitter. Use `since_seq` only with the matching in-memory state. On cold start, changed `boot_id` or `resync`, rebuild from snapshots. Refresh grants, inbox, current thread and queue on resume. Reopen a visible stream with a fresh frame after reauthorization. Never cancel host work when closing a screen.
6. **Limit work.** Batch token rendering once per display frame, build rows lazily and retain full live state only for the open chat. Coalesce inbox changes. Measure the existing broadcast traffic during concurrent sessions. If unrelated traffic is material, add an opt-in server filter for chat lifecycle events and the selected thread, with identical replay filtering.

## 4. Client-published live views

### How a stream reaches the phone

```text
Desktop A hosting Fabrik        Desktop B paired to the same environment
  SolidJS view renderer          SolidJS view renderer
         | local Go bridge              | authenticated publisher socket
         +-------------------+----------+
                             v
                  Environment server
                  session + access checks
                  live source directory
                    |                 |
              /v1/ws             /v1/views
              chat + offers      selected stream only
                    |                 |
                    v                 v
                 Flutter chat     generic viewer
```

All streaming interfaces below are proposed additions. Today the host has a JSON RPC and event socket and no remote Canvas page. The shared Go server can coordinate desktop and headless environments. The desktop asset bundle is excluded from headless builds.

### Publish from a desktop

1. **Offer.** Add **Share live view** to the Canvas and artifact context actions. Pick a linked chat and preview the exact content boundary. Offer the current view until stopped, or allow the desktop to offer a thread's Canvas automatically while sharing is enabled for that project. Default to explicit sharing. Display the source, audience, active viewer count and **Stop** on the desktop.
2. **Register.** A local desktop calls the Go sharing bridge. A desktop working on another environment routes its offer through that environment's authenticated publisher connection. The host resolves the session, owning board and artifact relationship. It assigns the source ID and verified device name. Registration sends metadata only.
3. **Request.** When a phone joins, pass its viewport, scale and supported format to the publisher. Render only with a subscriber. While the desktop stays connected, keep an active share independent of the selected tab. Mount a small dedicated renderer that remains bound to the chosen resource. Never retarget it on navigation.
4. **Update.** Coalesce changes in the source model, render a complete first frame, then push updated frames on changes. Follow camera movement while the desktop viewport is attached. When that viewport unmounts, preserve the last camera, keep content live and label follow mode unavailable. Stop explicitly on project change, logout, resource deletion, source failure or host shutdown.
5. **Leave.** On the last viewer leaving, stop rendering, close image buffers and release source subscriptions. Keep only the offer until withdrawn or expired. Remove stale offers when the publisher disconnects. The phone must not keep a desktop generating frames after it leaves.

### Two publishers prove the boundary

**Canvas.** Start from the desktop graph stage's placed nodes, edge geometry, fold state, activity, selection and world rectangle. Reuse its layout results. For an on-demand compact view reuse the chat mini-canvas scope and layout logic. Build an isolated web canvas that draws the approved content with readable card text and status. Exclude menus, sidebars, private drafts, tooltips and unrelated tabs. The first implementation targets matching content and position, with a simplified presentation optimized for phone legibility.

Subscribe to graph model revisions, persisted layout updates, local drag completion and viewport changes. Treat `canvas-board-changed` as a refresh hint. It can carry only a session and patch, and chat events alone cannot cover all desktop edits. Exercise edits from another window and an agent. If a committed change fails to reach the publisher, add a board-scoped change notification at the shared mutation boundary and reload that board on the publisher. Avoid polling from the phone.

**Document preview.** Start with a text or Markdown artifact registered to the chat. The publisher loads the recorded artifact through `ChatService.ReadArtifact`, renders a read-only page at the requested width and pushes a replacement on artifact revision. Use the same viewer for page changes and scroll position. Exclude arbitrary paths and external resources. Show **Preview unavailable** for unsupported types. This second publisher must need no new Flutter feature screen.

**Future views.** A diff, task board or flow diagram can plug into the same desktop contract. Each publisher declares its resource binding, allowed camera controls, accessible description, update triggers and disposal behavior. A live website or interactive remote control would need separate design and approval.

## 5. Stream protocol and operating limits

Keep chat on the existing connection. Add a dedicated binary WebSocket at `/v1/views` on the same host and port. Use the existing device authentication and pinned identity. Add optional `view_stream_v1` support to the host hello. Clients that lack it continue with compatible chat. Keep stream bytes out of the global event history, the RPC writer and persistent stores.

| Proposed exchange | Direction and meaning |
| --- | --- |
| `offer`, `withdraw` | Publisher → host. Identify session, kind, board or artifact, and display controls. Host verifies the relationship and keeps a short-lived source registration. |
| `$server.ListViews(session_id)` | Phone → host over chat RPC. Return only eligible offers, source IDs, labels, kind and controls. A scoped `chat-views-changed` hint prompts refresh. Re-list after reconnect. |
| `open` | Phone → host on the view socket. Supply source ID, session ID, viewport, pixel scale and supported format. Check eligibility again. Bind a new stream ID to both endpoints. |
| `start`, `ready` | Host → publisher, then publisher → viewer through host. Agree on version, bounds, initial camera, content revision and dimensions. Show a loading state until the first complete frame. |
| `frame`, `ack` | Publisher → viewer, then viewer → publisher through host. Each binary message carries a length-prefixed bounded JSON header and encoded image bytes. Include stream ID, frame sequence, content revision, camera request ID, dimensions and format. Acknowledge after display. |
| `viewport`, `follow`, `refresh` | Viewer → publisher via host. Bounded viewing requests only. Apply gestures locally first and request a sharper frame for the settled camera. Discard frames for an obsolete request. |
| `stop`, `ended`, `error` | Either endpoint may close. Host reports a stable reason such as source offline, access changed, unsupported format, timeout or sharing stopped. Chat stays connected. |

Implement the new server builtin explicitly. The existing dispatcher rejects unknown `$server.` methods. Use the normal scoped event path for change hints containing only session identity. Keep source names and content out of broadcast hints. A reconnect always requests the latest complete frame. Never replay a backlog of images.

### Example session across three devices

1. A desktop called **Studio** connects to a headless environment called **Build box**. The phone pairs with **Build box** independently. Both open the same thread.
2. Studio offers the thread's board. Build box verifies the session and board, records the offer and sends a scoped change hint. The phone shows **Live Canvas · Studio**. No image bytes have moved yet.
3. The user taps the row. Build box starts a stream to that phone. Studio sends frame 1. The phone displays it and acknowledges it. As the agent changes three nodes, Studio replaces pending work with the latest revision. The phone may skip intermediate frames but must show the final state.
4. The user zooms into a branch while the chat finishes. The phone sends a new camera request and ignores frames from the previous camera. The chat completion appears in the status strip without closing the view.
5. The user taps **New reply**. Flutter closes only the stream, Studio releases its renderer, and the transcript opens on the completed answer. Reopening the offer starts with a fresh frame.

### Starting budgets to validate on hardware

- Start with independently decodable PNG frames from the desktop web renderer and a generic Flutter image viewer. Prefer event-driven updates for mostly static boards and documents. Validate the Wails web-to-Go byte transfer on a real desktop before committing to the bridge. Measure any serialization overhead. Send binary image payloads on the network.
- Target 1,280 pixels on the long edge initially, a hard limit of 2 megapixels and 2 MiB per encoded frame, and one frame in flight plus the newest pending revision. Reduce resolution before retrying an oversize image. Cap both header length and decoded dimensions. Keep a single visible image and dispose of replaced images.
- During motion aim for up to five updates per second, coalesce rapid changes and send a final sharp frame when motion settles. Start with a 1 MiB/s per-viewer bandwidth budget. Under pressure, reduce frame rate and resolution first. Do not send unchanged images. An idle connection needs only a heartbeat.
- Give each viewer a bounded queue and independent cancellation. A slow viewer must never block the publisher, another viewer or a chat write. Start with one phone per shared source for the first implementation and return a clear busy state to another viewer. Benchmark multiple sources concurrently.
- Proposed LAN targets on a representative phone are a first image within two seconds of tapping an offered view, a settled desktop edit visible within one second and less than 100 ms additional p95 chat display latency during heavy view traffic. Measure against chat alone. If full frames miss these targets, test changed tiles or another negotiated image format before considering video.
- Include a short accessible description and location with the frame. Offer a text summary of the visible content on request for screen reader users. Image streams alone cannot provide selectable document text or full desktop accessibility.

### Authority and lifecycle

- Pair each phone independently with the environment. Store credentials in platform secure storage. Persist only host identity, pin, display preferences and bounded recent session IDs. Keep transcripts, drafts and frames in memory. Exclude tokens, message bodies, rendered images and artifact contents from logs.
- Prefer project-scoped `view` for following and add `chat` for sending. The host's current `work` default grants additional operations. Show the effective grants during setup and provide a narrow mobile pairing preset. Treat chat authority as a host permission, independent of which controls appear on the phone.
- Restrict publication to the local sharing desktop and explicitly enabled, trusted paired desktops. A remote publisher must have access to the same resource. Apply shared roots, current project grants, session ownership and the share's audience to listing, subscribing and delivery. A publisher can supply arbitrary pixels, so host metadata checks alone cannot validate what those pixels depict. Show the verified publisher and restrict who can publish.
- Recheck both endpoints when grants, scope or sharing change and before forwarding data. Invalidate active streams on revocation, project moves, server identity changes or session removal. Clear the last image on the phone. A lost or stalled connection must expire through a heartbeat timeout. Stop retries on revoked access, changed certificates or incompatible versions.
- If chat disconnects, suspend the viewer until the environment is verified again. If only the viewer fails, keep the draft, transcript, queue and live answer intact. Never fall back to streaming the whole desktop.

## 6. Delivery plan

Estimates are initial engineering ranges for one developer with an Android device, iPhone, Mac and desktop test host. Re-estimate after the first experiment. Store review, public hosting and background push infrastructure are excluded.

| Phase | Estimate | Demonstration required before moving on |
| --- | --- | --- |
| 1. Prove both transports | 2–3 days | Pair a test phone, read a real thread and transfer a changing desktop-rendered sample view concurrently. Measure Wails transfer cost, image decode, network traffic and chat latency. Confirm the exact pairing and version handshake on both OSes. |
| 2. Native chat reader | 3–5 days | Reach an active thread from a cold start, join mid-answer, read older messages, reopen after sleep and end with the desktop transcript. Verify a second environment cannot inherit its state. |
| 3. Native participation | 3–4 days | Send a message, queue during a running turn, handle a competing desktop send, see pending attention, and recover from an unknown delivery outcome. Exercise view-only grants throughout. |
| 4. Desktop publishing and host relay | 4–6 days | Implement scoped offers, audience selection, publisher lifecycle, authenticated view socket and backpressure. Prove both a local host and a paired desktop publishing through a headless host. |
| 5. Canvas and document live views | 4–6 days | From chat, open a real board, follow desktop movement, inspect independently, see an agent edit, switch to a revised document, and return to the same draft. No per-view Flutter implementation. |
| 6. Release validation | 3–5 days | Test actual Android and iOS builds across LAN and Tailscale, flaky networks, revocation, host restart, suspended desktops and long sessions. Compare measured results with the operating budgets. |

**Total planning range is 19–29 developer days.** The largest uncertainty is the cost and fidelity of rendering a desktop view for a smaller viewport. Phase 1 should settle whether image streaming is viable before investing in more publishers.

### Verification matrix

| Scenario | Expected result |
| --- | --- |
| Desktop starts a chat before the phone connects. The turn ends during snapshot loading. | The final answer appears once and the thread returns to idle. |
| A long turn exceeds the host snapshot cap, then history is rewritten. | The phone converges on persisted history without resurrecting removed messages. |
| The phone sends as the desktop starts a turn, then loses connectivity. | The desktop turn continues. A draft or uncertain send is recoverable without automatic duplication. |
| The user reads an old message, opens Canvas and receives a reply. | The status strip updates and returning preserves the original message anchor and draft. |
| Desktop A and desktop B offer the same board. B closes while being followed. | The viewer ends with B identified. A requires an explicit selection. |
| A document becomes much larger or a board is dragged continuously on a slow link. | Memory and queues stay bounded, the final revision arrives and chat remains responsive. |
| A project is removed from either device's grants mid-stream. | No further frames are delivered. The offer disappears and inaccessible content clears. |
| A headless host has no publisher, or a compatible legacy host lacks the extension. | The reason is visible and chat remains usable. |
| Phone locks, publisher sleeps, or the host restarts. | No orphaned renderer remains. After resume chat reconciles first and any continuing view gets a fresh first frame. |

Use shared sanitized fixtures for Go and Dart protocol tests. Add reducer tests for event ordering, widget tests for navigation and reading position, and end-to-end runs with a real publisher, environment and phone. Record release size, peak memory, bytes per idle minute, time to first chat content, frame latency, and p95 chat latency with and without a stream.

### Implementation map and quality gates

- **Connection and policy.** Start from [approval](../../gui/internal/remoteclient/approval.go), [client reconnect](../../gui/internal/remoteclient/conn.go), [wire types](../../gui/internal/remoteserver/protocol.go), [socket dispatch](../../gui/internal/remoteserver/conn.go), [routes](../../gui/internal/remoteserver/server.go), [device grants](../../gui/internal/remoteserver/permissions.go) and [resource resolution](../../gui/remote_access_resolve.go).
- **Chat.** Match [chat methods](../../gui/rpc_chat.go), [queue semantics](../../gui/rpc_chat_queue.go), [turn snapshots](../../cli/canvasapi/acp_chat.go), [event names](../../gui/helpers.go) and [desktop live updates](../../gui/frontend/src/features/chats/use-chat-live-stream.ts).
- **Streaming.** Add a Go stream registry and relay beside the remote server. Connect [host setup](../../gui/server_host.go), [local sharing](../../gui/rpc_share.go), [remote desktop connections](../../gui/rpc_environments.go) and [event filtering](../../gui/remote_access_filters.go). Keep the web renderer outside the headless build.
- **Desktop views.** Start from [Canvas stage](../../gui/frontend/src/features/graph/graph-canvas-stage.tsx), [viewport](../../gui/frontend/src/features/graph/use-graph-viewport.ts), [thread scope](../../gui/frontend/src/features/chats/context-sidebar/chat-context-mini-canvas-model.ts) and [artifact context](../../gui/frontend/src/features/chats/context-sidebar/chat-context-artifacts.tsx). Put the publishing controls in the relevant feature using existing primitives and the decision machine for asynchronous share state.
- **Validation during implementation.** In `mobile/` run `flutter analyze`, `flutter test`, device integration tests and Android and iOS release builds. In `gui/` run `go test ./...`, `go vet ./...`, desktop and headless builds. In `gui/frontend/` run `bun run guard`, `bun run check` and `bun test`. Regenerate bindings and access metadata if Go service signatures change. In `cli/` run `go test ./...`, `go vet ./...` and `go build ./cmd/fabrik`.
