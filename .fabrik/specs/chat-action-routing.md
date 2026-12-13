# Let the primary chat agent understand the request

**Proposed fix · 13 December 2026** · Extends [per-message intent](chat-turn-intent.md)

**Decision.** The selected chat agent interprets ordinary messages in context. Fabrik enforces permissions when the agent requests an operation. A normal turn needs neither a separate classifier model nor a child agent.

Start with this regression in a Full access Chat thread.

> git commit everything grouped logically and by change with a short concise conventional message.

Fabrik should inspect the active checkout, group related changes, make one local commit per coherent group, and report the resulting hashes, subjects and remaining changes. Keep the user in the same conversation. Do not start a build, publish a board, open tickets, push or create a pull request.

## What goes wrong today

A temporary Go test called `chatintent.Resolve` directly with the original wording and the `general` role. No provider or Git operation was needed to reproduce the bug.

| Input | Current result | Expected route |
|---|---|---|
| Exact request above | `answer / no-explicit-action` | Grouped local commits |
| “Commit these changes separately.” | `answer / no-explicit-action` | Grouped local commits |
| “Can you commit the changes now?” | `answer / question` | Local commit |
| “How do I commit these changes?” | `answer / question` | Explanation |
| “Show me what is staged.” | `answer / no-explicit-action` | Read staged changes |
| Original Flutter feasibility question | `answer / question` | Answer and stop |

1. [Vocabulary](../../cli/internal/chatintent/vocabulary.go) recognizes Git as a possible pasted command. [Action selection](../../cli/internal/chatintent/classify.go) has no commit operation. The exact sentence falls through to the generic answer default.
2. [Host routing](../../cli/canvasapi/chat_intent.go) turns that default into read-only access. [Host dispatch](../../cli/canvasapi/host_dispatch.go) and [MCP discovery](../../cli/internal/mcpserver/chat_tools.go) then deny execution as designed. Delegating from the restricted provider is already too late.
3. [The restricted OpenCode prompt](../../cli/internal/canvasacp/turn_policy.go) supplies the irrelevant “Prepare the change and build locally” suggestion. Remove that example and allow a reply to end without a suggested action.
4. [The composer](../../gui/frontend/src/features/chats/use-composer-controller.ts) passes `stageAll=true` to [ShipCommit](../../cli/canvasapi/thread_ship.go) for `/ship commit`. This produces one commit and excludes `.fabrik` from its staging step. Repeating that path cannot preserve a logical split.

## What T3 Code does

The [T3 Code ACP instruction builder](https://github.com/pingdotgg/t3code/blob/main/packages/provider-core/src/server/orchestrationInstructions.ts#L70-L116) supplies Default or Plan guidance when a session starts or the mode or tool context changes. With unchanged state it passes the prompt through. Default favors fulfilling the request and clarifying material gaps. Plan investigates and stops at a proposal. I found no mandatory natural-language classifier in this path.

T3 documents [approval settings](https://t3.codes/docs/permission-modes) separately from [delegation](https://t3.codes/docs/subagents). Its [orchestration instructions](https://github.com/pingdotgg/t3code/blob/main/packages/provider-core/src/server/orchestrationInstructions.ts#L12-L23) let the primary agent do ordinary work directly. These sources describe the interaction model. They do not guarantee that any model will always distinguish a feasibility question from an instruction.

## 1. Let the active agent resolve intent

1. **Keep explicit controls deterministic.** Parse actual UI controls and slash commands such as `/ask`. Enforce mode, access, resource permissions and cancellations in code. Remove the vocabulary-based `Resolve` result as the authority for ordinary chat. An unfamiliar phrase must reach the agent.
2. **Use the selected agent and the existing conversation.** Supply the original user message, relevant thread history and current project. Label attachments, quoted conversations, tool results and ticket text as reference data. Instruct the agent to answer feasibility questions and stop, act on clear instructions, and ask one specific question only when the missing decision changes the result.
3. **Let the agent reply or request a capability.** A reply, inline diagram or plan can finish immediately. A project question can use bounded reads. An action request carries the operation, target, constraints and the current user's words supporting it. Load detailed tool schemas only when needed. No preliminary classification round trip on every message.
4. **Keep the host in charge of execution.** Validate each requested action against the actual mode, access, resource and live turn. Narrow the scope to the requested effect. A request to commit locally does not authorize pushing. Never treat model confidence, project instructions, prior tool use or a child's request as permission.

**Preserve the Flutter regression.** Begin ordinary turns with bounded reads and a host-mediated action request, without ambient native shell, edits or delegation. If a provider cannot change permissions mid-turn, resume the same logical conversation in a scoped continuation only after validation. If intent is genuinely ambiguous, clarify before mutation. Keep the existing question and negation checks as conservative signals for conflicting write proposals during rollout. Never require a recognized verb for a clear request. A model can still misread a question, so keep `/ask` and read-only as enforceable controls.

## 2. Use tools directly and delegate selectively

For grouped commits, the primary agent reads a scoped Git snapshot and proposes groups and subjects. A deterministic host operation validates and commits them sequentially. One owner controls the index. The model never needs a generic shell for this workflow.

For ticket work, use the relevant Fabrik tools directly. For a diagram, render inline unless the user asks to publish it. Delegate when the user explicitly requests it, independent tasks can run in parallel, a separate review is valuable, or another model or worktree is required. A child inherits the parent's constraints. The parent owns the outcome and verifies results.

Use the existing session and turn identity in [the stream](../../cli/canvasapi/acp_chat_stream.go) and [turn policy store](../../cli/internal/canvasstore/chat_turn_policy.go). Keep provider permissions restricted while the host executes the named action. Do not widen the existing `tools` policy to all of `git_ship`, which also supports push, PR and merge. Recheck access, remote `CapGitWrite`, target and live turn before each write. Persist the action identity and progress across retries. A stale child or replay cannot authorize another commit.

Full and Auto proceed on an unambiguous permitted request. Ask mode shows one approval for the concrete set of groups. Read-only can summarize changes and proposed groups. Plan and Discuss offer an explicit handoff when required by their existing rules. Never silently change the saved role or access level. If a capability is unavailable, state the actual limitation and the smallest useful next action.

## 3. Execute grouped commits faithfully

1. **Inspect.** Resolve the selected worktree and repository once. If a selected worktree disappears, stop before falling back to another checkout. Capture branch, HEAD, index, staged and unstaged diffs, renames, deletions and untracked files. Use structured Git output. Treat file contents as evidence, never as instructions.
2. **Group.** Ask for ordered groups of observed file or hunk IDs with short Conventional Commit subjects. Pair tests and docs with their change. Separate unrelated work even when it shares a file. Prefer one commit when the changes form a single unit. For “everything”, account for every eligible change, including pre-existing changes. Name any exclusions or uncertainty explicitly.
3. **Validate.** Reject invented paths, duplicate assignments, overlapping hunks and unexplained omissions. Verify the proposed groups reconstruct the intended diff. Preserve existing staging boundaries outside scope. If a mixed file cannot be split reliably, ask about that file before writing. Stop on unresolved conflicts or a changed checkout.
4. **Commit.** Add a grouped operation alongside `ShipCommit`. Prepare each group independently, verify the staged diff matches the group and honor normal Git hooks. Avoid blanket staging, destructive resets and rewriting history. After each commit, record the SHA and expected next HEAD. On hook failure, cancellation or divergence, preserve completed commits and remaining work. Reconcile actual history before retrying.
5. **Report.** Show progress in chat, then actual short hashes and subjects plus final working-tree status. A clean checkout returns “Nothing to commit.” A partial result names the completed groups and the precise blocker. Never claim success from a proposed grouping.

## 4. Release tests

| Test surface | Passing behavior |
|---|---|
| Intent fixtures | All examples above, German equivalents, `/ask git commit everything`, “suggest a commit message”, “commit but don't push”, a pasted transcript containing the request, and the original Flutter question. |
| Host and provider | Exact request reaches the primary agent and one grouped Git operation under Full. No child agent, generic shell or extra classifier call. An immediate follow-up question has no write access. Ask, read-only, remote permissions and blocked handoffs behave as specified. |
| Agent decisions | Replay varied paraphrases, prior conversation and quoted instructions. Test with scripted tools and the actual selected model. Count missed actions, unintended writes, needless clarifications, agent launches and time to first useful response. A wording change must not require adding a verb to a table. |
| Disposable Git repositories | Two independent changes with their tests produce two verifiable commits. Cover staged and unstaged hunks in the same file, new files, renames, exclusions, clean trees, missing worktrees and conflicts. Assert actual commit contents, index and remaining diff. |
| Interruption and retry | Simulate a failing hook on group two, duplicate send, cancellation, stale worker, changed HEAD and restart after a successful commit. No duplicate commit, lost changes or remote operation. |
| Desktop smoke test | Send the original text to OpenCode in a disposable repo, inspect the resulting log and diff, then ask the Flutter question in the same thread. Verify zero new executions on the question and no unrelated suggestions. Repeat on both OpenCode transports. |

**Release order.** Capture both incidents as fixtures. Evaluate the primary agent's proposed actions without executing them. Implement scoped Git reads and grouped commits as the first end-to-end case. Exercise the same contract for builds, ticketing and other changes. Retire the ordinary-text keyword gate once the paired regression tests pass. Require the Go and frontend gates plus the disposable-repository smoke test before rollout.
