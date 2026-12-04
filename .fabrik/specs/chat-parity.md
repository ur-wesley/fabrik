# Chat Parity: a Fully Managed, Chat-Centric Workflow

Status: draft, 2026-12-03. Implemented by four plans:

| # | Plan | Gaps closed |
|---|------|-------------|
| 1 | `chat-parity-1-queue-plan.md` | message queue, steering mid-turn |
| 2 | `chat-parity-2-checkpoints-plan.md` | per-turn checkpoints, turn diff in chat, keep/undo per file and hunk, edit & resend, retry, fork, provider switch |
| 3 | `chat-parity-3-isolation-ship-plan.md` | worktree per thread, commit / push / PR from chat, honest "Ask" mode |
| 4 | `chat-parity-4-chat-home-plan.md` | Chats as home screen, rich `@` mentions, repo slash commands, live todo checklist |

Plans 1, 3 and 4 are independent. Plan 2 Task 1 (transcript replay) is reused by Plan 2's fork and provider switch only.

## Goal

Working in the Fabrik GUI should feel like Cursor or OpenCode: the conversation is the center. You can keep typing while the agent works, see and undo what each turn changed, go back and edit an earlier message, isolate a thread on its own branch, and ship from the chat. All of this uses the stores Fabrik already has.

## What already exists (do not rebuild)

- Composer: workflow slash commands (`slash-commands.ts`), `@` mentions for agents/MCP/files (`chat-mentions.ts`), attachments and image paste, model/thinking/agent pickers, access modes (`types/canvas/acp-chat.ts:182`).
- Interactive question and permission cards (`interactive-prompt-card.tsx`), wired for Claude and OpenCode.
- Stop/interrupt, context meter, compaction, subagent roster, build-flow stage bar.
- Desktop notifications + calm sounds for "chat ready" and "input required" (`lib/alert-coordinator`, `stores/notification-prefs.ts`). The earlier audit listed this as missing; it is not. Out of scope.
- Git workbench in Overview (`gui/internal/gitdiff`, `GitService`), including `ApplyPatch(repo, patch, cached, reverse)` used for hunk-level discard.
- `DiffInspector` (`components/diff-inspector/diff-inspector.tsx`) renders any raw unified diff string.
- Scheduler job worktrees (`cli/internal/scheduler/worktree.go`) under `<repo>/.fabrik/worktrees/<id>`.

## Requirements

### R1 Queue and steer (Plan 1)
- R1.1 While a turn runs, Enter in the composer queues the message instead of being refused. The queue is persisted per session in `canvas.db`, so it survives a window switch, a reload, and remote clients.
- R1.2 When a turn ends (done, error, or interrupt), the backend starts the next queued message automatically. The queued text and attachments are sent exactly as typed.
- R1.3 Queued items show above the composer as chips: text preview, ✎ edit, ✕ remove, ⤴ "Send now".
- R1.4 "Send now" (steer) moves the item to the head of the queue and interrupts the running turn. The next turn starts with that item.
- R1.5 After an app restart with queued items and no active turn, nothing starts by itself. The chip row shows "N queued · Resume".
- R1.6 A turn that ends with an error pauses the queue (same "Resume" state). Cancel/Stop also pauses it.

### R2 Checkpoints, turn diff, rewind (Plan 2)
- R2.1 When the session's working directory is a git repo with a HEAD commit, the backend snapshots the full working tree (tracked + untracked, `.gitignore` respected) before and after every turn. Snapshots never touch the user's index, HEAD, branch, or stash. They live as commits under `refs/fabrik/checkpoints/<sessionID>/<userMessageID>/{before,after}`.
- R2.2 Non-git or HEAD-less directories: no snapshots, turn runs normally, undo/diff UI is hidden for that turn.
- R2.3 Each assistant turn that changed files ends with a **Changes card**: file list with +/− counts, "Review" (opens the turn diff in `DiffInspector`), "Undo turn".
- R2.4 In the review view, each file has Keep (no-op, collapses it) and Undo file. Each hunk has Reject hunk (reverse-apply via existing `GitService.ApplyPatch`).
- R2.5 "Undo turn" restores every path that differs between the turn's `before` and `after` snapshots to its `before` content (files added in the turn are deleted). The confirm dialog lists the paths, because manual edits made during the turn are reverted too.
- R2.6 User message actions: **Edit** (inline editor; on submit rewinds to before this message, then sends the new text), **Rewind to here** (rewind without sending; the text goes back into the composer). Assistant turn action: **Retry** (rewind to the preceding user message and resend its text). Each rewind has a "Also restore files" checkbox, default on, shown only when a checkpoint exists.
- R2.7 Rewind deletes that user message and everything after it, resets the provider-side session, and marks the session `replay_pending`. The next turn prepends a bounded transcript of the remaining messages so the agent keeps context.
- R2.8 **Fork from here** (any message): new thread with the same board/provider/model/agent/access mode, messages copied up to and including that message's turn, `replay_pending` set, title `Fork: <original title>`. Files are not touched.
- R2.9 Provider can change mid-thread (removes `providerLocked`). Switching resets the provider session and sets `replay_pending`. Refused while a turn runs.
- R2.10 Transcript replay budget: at most the last 30 messages, each body truncated to 2,000 chars, total at most 24,000 chars, oldest dropped first.

### R3 Isolation and shipping (Plan 3)
- R3.1 New-thread option "Isolated (worktree)". It creates `<repo>/.fabrik/worktrees/chat-<sessionID>` on branch `fabrik/chat-<slug>-<short id>` from current HEAD. The agent's working directory becomes the worktree.
- R3.2 The thread header shows a branch chip. The chip menu has: Open folder, Merge into `<base>` (fast-forward or merge commit, refused when dirty), Remove worktree (refused when dirty unless confirmed).
- R3.3 Archiving a thread never deletes its worktree. Deleting a thread whose worktree is dirty asks for confirmation.
- R3.4 Chat header **Ship** menu: Commit… (AI message via existing `GenerateCommitMessage`, editable), Push, Create PR… (`gh pr create`; title/body prefilled from the thread title and the plan; draft toggle). Each acts on the thread's working directory (the worktree when isolated). After a PR is created, its URL is posted into the thread as a system note.
- R3.5 If `gh` is missing or not authenticated, Create PR is disabled with the reason as tooltip.
- R3.6 Access modes are honest per provider. "Ask" is offered only where the adapter implements interactive permissions (Claude, OpenCode). For Cursor and Antigravity the Ask segment is disabled with the tooltip "Not supported by <Provider> — use Auto or Read-only". A stored `ask` on those providers runs as `auto`, and the picker shows Auto.

### R4 Chat as home (Plan 4)
- R4.1 `DEFAULT_SCREEN` becomes `'chats'`. Chats moves to the first sidebar slot.
- R4.2 New `@` mention kinds: `@issue:<id>`, `@memory:<id>`, `@symbol:<name>`, `@diff` (working tree), `@url:<https url>`. On send, the backend expands each into a bounded context block for that turn only (issue title+body+notes, memory observation, `graph context360` summary, `git diff` capped at 20,000 chars, URL not fetched — passed as a reference line). Unknown ids expand to a one-line "not found" note, never an error.
- R4.3 The `/` menu also lists repo commands from `.claude/commands/*.md`, `.cursor/commands/*.md`, `.opencode/command/*.md`, and Fabrik skills (`fabrik list skills`). Picking one inserts `/<name> `. On send, the backend expands the command for the provider: a command file sends its body (frontmatter stripped, `$ARGUMENTS` replaced by the typed text). A skill sends `Follow the Fabrik skill "<name>" (load it with \`fabrik show skill <name>\`).` plus the typed text. The persisted user message stays as typed. Built-in ids win on name clashes. Repo commands win over skills.
- R4.4 Agent todo lists (Claude `TodoWrite`, OpenCode `todowrite`, Cursor `updateTodos`) are normalized into a `todos` patch event. The chat shows a sticky checklist above the composer for the active turn, collapsed to "3/7 done" after the turn ends.

## Non-goals
- Real-time co-editing, in-chat browser/app preview (separate spec later), cloud background agents.
- Per-hunk keep/reject *before* the agent writes (Cursor's pre-apply review). Fabrik reviews after the write and undoes on demand.

## Decisions
- Queue lives in the backend (not a frontend array) because remote clients and reloads must see the same queue.
- Checkpoints use git plumbing with a temporary index (`GIT_INDEX_FILE`), not file copies: cheap, dedupes content, respects `.gitignore`, and reuses `git diff` for the turn diff.
- One transcript-replay mechanism serves rewind, fork and provider switch.
- Cursor/Antigravity Ask is hidden rather than emulated: their headless CLIs have no permission callback.
