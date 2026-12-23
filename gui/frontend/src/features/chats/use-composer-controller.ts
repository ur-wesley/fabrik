/* oxlint-disable eslint/max-lines -- Chat composer controller owns slash/mention/file/MCP/keyboard logic in one cohesive unit. */
import { createEffect, createMemo, createSignal } from 'solid-js';
import { toast } from 'solid-sonner';
import { Capability } from '../../../bindings/github.com/ur-wesley/fabrik/gui/internal/remoteserver/models';
import { api } from '../../lib/api';
import { createDebouncedSearchPreset } from '../../lib/decision-machine';
import type { CanvasChatAgentId, CanvasChatMCPStatus, CanvasProjectFile } from '../../types/canvas';
import { isCanvasChatAgentId } from '../../types/canvas';
import { cycleCanvasAgent } from './agent-picker-popover';
import { useRemotePermissions } from '../environments/use-remote-permissions';
import type { BuildFlowActionName } from './build-flow/build-flow-actions';
import { computeListEdit, type ListEdit, type ListEditKey } from './composer-list-editing';
import { applyTextareaEdit } from './composer-textarea-edit';
import {
  SLASH_COMMANDS,
  buildFlowForSlashId,
  completeSlashDraft,
  flowSlashCommand,
  type ControlSlashAction,
  type FlowSlashCommand,
  slashMenuQuery,
  slashSubmitDecision,
  type SlashCommand,
  type SlashSubmitDecision,
} from './slash-commands';
import {
  assertAttachmentBudget,
  buildPastedAttachment,
  isLargePaste,
  readFileAsAttachment,
  type ChatAttachment,
} from '../../lib/chat-attachments';
import {
  activeMentionQuery,
  extractMentionedAgents,
  extractMentionedFiles,
  extractMentionedMCPServers,
  filterMentionOptions,
  replaceActiveMention,
  type AgentMentionOption,
  type ComposerMentionOption,
  type MCPServerMention,
} from './chats-types';

import { slashArgument } from './slash-commands';
import { askBody, isAskDraft } from './chat-ask-mode';
import type { FollowUpBehavior } from '../../stores/composer-prefs';
import { isSlashCommandDraft, resolveComposerDispatchMode } from './chat-queue-dispatch';
export {
  SLASH_AGENT,
  SLASH_BUILD_FLOW,
  SLASH_COMMANDS,
  SLASH_CONTROL_IDS,
  buildFlowSlashIdFromDraft,
  completeSlashDraft,
  controlSlashForId,
  slashArgument,
  slashMenuQuery,
  slashSubmitDecision,
  type ControlSlashAction,
  type SlashCommand,
  type SlashSubmitDecision,
} from './slash-commands';

export interface UseComposerControllerOptions {
  readonly boardId: () => string | null | undefined;
  readonly repoPath: () => string | null | undefined;
  readonly sessionId?: () => string | null | undefined;
  readonly mcpServers?: () => readonly CanvasChatMCPStatus[] | undefined;
  readonly onEnableMCPServer?: (serverName: string) => void;
  readonly projectFiles: () => readonly CanvasProjectFile[] | undefined;
  readonly draft: () => string;
  readonly onDraftChange: (value: string) => void;
  readonly agent: () => CanvasChatAgentId;
  readonly onAgentChange: (value: CanvasChatAgentId) => void;
  readonly sending: () => boolean;
  readonly canSend: () => boolean;
  readonly onSend: () => void;
  /** Sends the draft while a turn runs with the resolved follow-up mode. Falls back to `onSend`. */
  readonly onSendWithMode?: (mode: 'queue' | 'steer') => void;
  readonly followUpBehavior?: () => FollowUpBehavior;
  readonly canSteer?: () => boolean;
  readonly isEditingQueued?: () => boolean;
  readonly onSaveQueuedEdit?: (steerAfter: boolean) => void;
  readonly onCancelQueuedEdit?: () => void;
  readonly onSteerNextQueued?: () => boolean;
  readonly onEditLatestQueued?: () => boolean;
  readonly onCancel: () => void;
  readonly onChatCommand?: (id: string, arg: string) => void;
  readonly onSpinDiscuss: (topic?: string) => void;
  readonly onCopyTranscript: () => void;
  readonly onCommitRename: (title: string) => void;
  readonly onBuildFlow?: (name: BuildFlowActionName) => void;
  /** Opens the rewind dialog on the latest turn (`/rewind`, double-Esc). */
  readonly onRewind?: () => void;
  /** Compacts the thread's context (`/compact [focus]`). */
  readonly onCompact?: (instructions: string) => void | Promise<void>;
  /** Runs agent-switching slash commands (flow or agent kinds). Without it they fall back to flow/send. */
  readonly onSlashSubmit?: (decision: SlashSubmitDecision, text: string) => void;
  /** Runs `/skip`, `/mode` and `/why`. They are handled here even without it and never sent. */
  readonly onFlowCommand?: (cmd: FlowSlashCommand) => void;
  readonly onAddAttachments: (items: readonly ChatAttachment[]) => void;
  /** Attachments already on the draft, so the total payload cap spans every added file. */
  readonly attachments?: () => readonly ChatAttachment[];
  readonly focusInput: () => void;
  /** Gates smart list editing (Shift+Enter, Tab, Shift+Tab). Defaults to on. */
  readonly markdownEnabled?: () => boolean;
  /** The composer textarea. Edits go through it so native undo records them. */
  readonly textarea?: () => HTMLTextAreaElement | undefined;
}

/**
 * Capability each mutating slash command needs on the active machine. They change the repo (git
 * write), the checkout (edit), the queue or the thread, so a restricted remote must never reach
 * the backend and collect one refusal toast per attempt. Read-only commands (`/copy`, `/clear`,
 * `/tangent`) and the flow toggles (`/skip`, `/mode`, `/why`) stay ungated.
 */
const MUTATING_SLASH_CAPS: Readonly<Record<string, Capability>> = {
  ship: Capability.CapGitWrite,
  'link-files': Capability.CapEdit,
  'canvas publish': Capability.CapEdit,
  canvas: Capability.CapChat,
  worktree: Capability.CapEdit,
  pause: Capability.CapRun,
  resume: Capability.CapRun,
  retry: Capability.CapRun,
  delegate: Capability.CapRun,
  rewind: Capability.CapChat,
  'new-project': Capability.CapAddProjects,
  rename: Capability.CapChat,
  build: Capability.CapChat,
  do: Capability.CapChat,
  verify: Capability.CapChat,
};

function toMCPServerMention(server: CanvasChatMCPStatus): MCPServerMention {
  return {
    name: server.name,
    source: server.source,
    transport: server.transport,
    enabled: server.enabled,
    available: server.available,
    repoLocal: server.repo_local,
    probeState: server.probe_state,
  };
}

/**
 * Slash/mention menus, file/MCP search, paste/drop attachments, and keyboard navigation for ChatComposer.
 */
export function useComposerController(opts: UseComposerControllerOptions) {
  const perms = useRemotePermissions();
  const [forceSlash, setForceSlash] = createSignal(false);
  const [forceMention, setForceMention] = createSignal(false);
  const [menuIndex, setMenuIndex] = createSignal(0);
  const [pasteCounter, setPasteCounter] = createSignal(0);
  const [pickedFilePaths, setPickedFilePaths] = createSignal<readonly string[]>([]);
  const [fetchedMcpServers, setFetchedMcpServers] = createSignal<readonly MCPServerMention[]>([]);
  const [caretIndex, setCaretIndex] = createSignal<number | undefined>(undefined);
  const [pendingCaret, setPendingCaret] = createSignal<number | null>(null);
  let loadedMcpKey: string | null = null;
  let lastEscAt = 0;

  const fileSearch = createDebouncedSearchPreset<
    { readonly boardId: string; readonly repoPath: string; readonly searchText: string },
    readonly CanvasProjectFile[]
  >({
    id: 'composer-files',
    debounceMs: 80,
    initialData: [],
    run: async ({ boardId, repoPath, searchText }) => {
      const res = await api.canvasListProjectFiles(boardId, repoPath, searchText, 24);
      if (!res.isOk()) {
        throw res.error;
      }
      return res.value;
    },
  });

  const attachFiles = async (files: FileList | readonly File[]): Promise<void> => {
    const list = Array.from(files);
    if (list.length === 0) {
      return;
    }
    const accepted: ChatAttachment[] = [];
    for (const file of list) {
      try {
        assertAttachmentBudget([...(opts.attachments?.() ?? []), ...accepted], {
          name: file.name,
          size: file.size,
        });
      } catch (err) {
        // One message, then stop: every later file would breach the same cap.
        toast.error(err instanceof Error ? err.message : `Failed to attach ${file.name}`);
        break;
      }
      try {
        accepted.push(await readFileAsAttachment(file));
      } catch (err) {
        toast.error(err instanceof Error ? err.message : `Failed to attach ${file.name}`);
      }
    }
    if (accepted.length > 0) {
      opts.onAddAttachments(accepted);
    }
  };

  const handlePaste = (event: ClipboardEvent): void => {
    const data = event.clipboardData;
    if (data === null) {
      return;
    }
    const files: File[] = [];
    for (const item of Array.from(data.items)) {
      if (item.kind === 'file') {
        const f = item.getAsFile();
        if (f !== null) {
          files.push(f);
        }
      }
    }
    if (files.length > 0) {
      event.preventDefault();
      void attachFiles(files);
      return;
    }
    const text = data.getData('text/plain');
    if (text !== '' && isLargePaste(text)) {
      event.preventDefault();
      const nextIdx = pasteCounter() + 1;
      const att = buildPastedAttachment(text, nextIdx);
      try {
        assertAttachmentBudget(opts.attachments?.() ?? [], att);
      } catch (err) {
        toast.error(err instanceof Error ? err.message : 'Paste exceeds the attachment limit');
        return;
      }
      setPasteCounter(nextIdx);
      opts.onAddAttachments([att]);
      toast.message(`Large paste attached as ${att.name}`);
    }
  };

  const filteredSlash = createMemo((): readonly SlashCommand[] => {
    const draft = opts.draft();
    const head = slashMenuQuery(draft) ?? (forceSlash() && !draft.startsWith('/') ? '' : null);
    if (head === null) {
      return [];
    }
    return head === '' ? SLASH_COMMANDS : SLASH_COMMANDS.filter((cmd) => cmd.id.startsWith(head));
  });

  createEffect(() => {
    const bid = (opts.boardId() ?? '').trim();
    const sid = (opts.sessionId?.() ?? '').trim();
    const repo = (opts.repoPath() ?? '').trim();
    const query = activeMentionQuery(opts.draft(), caretIndex());
    const open = forceMention() || query !== null;
    const hasMentionedMCP = extractMentionedMCPServers(opts.draft()).length > 0;
    const mcpKey = `${sid}::${repo}`;
    const parentMCPs = opts.mcpServers?.();
    if (
      (open || hasMentionedMCP) &&
      (parentMCPs === undefined || parentMCPs.length === 0) &&
      loadedMcpKey !== mcpKey
    ) {
      loadedMcpKey = mcpKey;
      void api.canvasChatGetSessionTools(sid, repo).then((res) => {
        if (loadedMcpKey !== mcpKey) {
          return;
        }
        if (res.isOk()) {
          setFetchedMcpServers((res.value.mcp ?? []).map(toMCPServerMention));
          return;
        }
        void api.canvasDiscoverMCPConnectors(repo).then((discRes) => {
          if (loadedMcpKey === mcpKey && discRes.isOk()) {
            setFetchedMcpServers(discRes.value);
          }
        });
      });
    }
    if (opts.projectFiles() !== undefined || !open || (bid === '' && repo === '')) {
      return;
    }
    fileSearch.search({ boardId: bid, repoPath: repo, searchText: query ?? '' });
  });

  let preloadedFilesKey: string | null = null;
  createEffect(() => {
    const bid = (opts.boardId() ?? '').trim();
    const repo = (opts.repoPath() ?? '').trim();
    if (opts.projectFiles() !== undefined || (bid === '' && repo === '')) {
      return;
    }
    const key = `${bid}::${repo}`;
    if (preloadedFilesKey === key) {
      return;
    }
    preloadedFilesKey = key;
    fileSearch.search({ boardId: bid, repoPath: repo, searchText: '' });
  });

  const activeMcpServers = createMemo<readonly MCPServerMention[]>(() => {
    const parent = opts.mcpServers?.();
    if (parent !== undefined && parent.length > 0) {
      return parent.map(toMCPServerMention);
    }
    return fetchedMcpServers();
  });

  const availableFiles = createMemo<readonly CanvasProjectFile[]>(
    () => opts.projectFiles() ?? fileSearch.data(),
  );

  const knownFilePathSet = createMemo<ReadonlySet<string>>(() => {
    const set = new Set<string>(pickedFilePaths());
    for (const file of availableFiles()) {
      set.add(file.path);
    }
    return set;
  });

  const filteredMentions = createMemo((): readonly ComposerMentionOption[] => {
    if (filteredSlash().length > 0) {
      return [];
    }
    const query = activeMentionQuery(opts.draft(), caretIndex());
    if (!forceMention() && query === null) {
      return [];
    }
    return filterMentionOptions(query ?? '', availableFiles(), activeMcpServers());
  });

  const mentionedAgents = createMemo(() => extractMentionedAgents(opts.draft()));
  const mentionedFiles = createMemo(() => extractMentionedFiles(opts.draft(), knownFilePathSet()));

  const closeMenus = (): void => {
    setForceSlash(false);
    setForceMention(false);
    setMenuIndex(0);
  };

  /**
   * True when a mutating slash command is not permitted on the active machine. It warns once and
   * keeps the draft, so nothing is sent and no backend refusal toast follows.
   */
  const slashDenied = (id: string): boolean => {
    const cap = MUTATING_SLASH_CAPS[id];
    if (cap === undefined || perms.can(cap)) {
      return false;
    }
    toast.warning(perms.deniedTitle(cap) ?? 'Not permitted on this machine');
    return true;
  };

  /** Accepts a slash menu item: completes the command in the draft, never runs or sends. */
  const acceptSlash = (id: string): void => {
    opts.onDraftChange(completeSlashDraft(id, opts.draft()));
    closeMenus();
    opts.focusInput();
  };

  const runSlash = (id: string): void => {
    const draft = opts.draft();
    const arg =
      draft.startsWith('/') && draft.includes(' ')
        ? draft.slice(draft.indexOf(' ') + 1).trim()
        : '';
    const flow = buildFlowForSlashId(id);
    if (flow !== null) {
      opts.onBuildFlow?.(flow);
      opts.onDraftChange('');
    } else if (id === 'accept' || id === 'canvas' || id === 'link-files' || id === 'new-project') {
      opts.onChatCommand?.(id, arg);
    } else if (id === 'tangent') {
      opts.onSpinDiscuss(arg);
    } else if (id === 'rename' && arg !== '') {
      opts.onCommitRename(arg);
    } else if (id === 'copy') {
      opts.onCopyTranscript();
    } else if (id === 'clear') {
      opts.onDraftChange('');
    } else if (id === 'rewind') {
      opts.onDraftChange('');
      opts.onRewind?.();
    } else if (id === 'compact') {
      const instructions = slashArgument(draft);
      opts.onDraftChange('');
      closeMenus();
      opts.focusInput();
      void opts.onCompact?.(instructions);
      return;
    }
    if (draft.startsWith('/')) {
      opts.onDraftChange('');
    }
    closeMenus();
    opts.focusInput();
  };

  /**
   * Control-plane slash commands (`/worktree`, `/ship`, `/pause`, `/resume`,
   * `/retry`, `/delegate`). These call typed `api` methods directly and never
   * reach the agent. `/build`, `/do` and `/verify` are NOT control commands:
   * they dispatch tracked prompts through the normal flow/agent path.
   */
  const runControlSlash = (action: ControlSlashAction, arg: string): void => {
    const boardID = (opts.boardId() ?? '').trim();
    const sessionID = (opts.sessionId?.() ?? '').trim();
    if (boardID === '' || sessionID === '') {
      toast.warning('Open a thread to run control commands.');
      return;
    }
    const [sub, ...rest] = arg.split(/\s+/u).filter((part) => part !== '');
    const restText = rest.join(' ').trim();
    switch (action) {
      case 'worktree': {
        const op = (sub ?? 'status').toLowerCase();
        if (op === 'create') {
          const slug = restText !== '' ? restText : 'thread';
          void api
            .createChatWorktree(boardID, sessionID, slug)
            .then((res) =>
              res.isOk()
                ? toast.success(`Worktree ready on ${res.value.branch}`)
                : toast.error(res.error.message || 'Worktree create failed'),
            );
        } else if (op === 'status') {
          void api.getChatWorktreeStatus(boardID, sessionID).then((res) => {
            if (res.isErr()) {
              toast.error(res.error.message || 'Worktree status failed');
              return;
            }
            const status = res.value;
            if (status.path === '') {
              toast.message(
                status.branch !== ''
                  ? `${status.branch} (shared checkout)${status.dirty ? ' · dirty' : ' · clean'} · +${status.ahead_count}/-${status.behind_count}`
                  : 'No isolated worktree',
              );
              return;
            }
            toast.message(
              `${status.branch}${status.dirty ? ' · dirty' : ' · clean'} · +${status.ahead_count}/-${status.behind_count}`,
            );
          });
        } else if (op === 'remove') {
          void api
            .removeChatWorktree(boardID, sessionID, false)
            .then((res) =>
              res.isOk()
                ? toast.success('Worktree removed')
                : toast.error(res.error.message || 'Worktree remove failed'),
            );
        } else {
          toast.warning(`Unknown /worktree action "${op}". Use create, status or remove.`);
        }
        break;
      }
      case 'ship': {
        const op = (sub ?? '').toLowerCase();
        if (op === 'commit') {
          if (restText === '') {
            toast.warning('Usage: /ship commit <message>');
            break;
          }
          void api
            .shipChatCommit(boardID, sessionID, restText, true)
            .then((res) =>
              res.isOk()
                ? toast.success(`Committed ${res.value.commit_sha.slice(0, 7)}`)
                : toast.error(res.error.message || 'Ship commit failed'),
            );
        } else if (op === 'push') {
          void api
            .shipChatPush(boardID, sessionID, true)
            .then((res) =>
              res.isOk()
                ? toast.success(`Pushed ${res.value.pushed_branch}`)
                : toast.error(res.error.message || 'Ship push failed'),
            );
        } else if (op === 'pr') {
          const title = restText !== '' ? restText : 'Ship thread work';
          void api.getChatShipCapabilities(boardID, sessionID).then((capRes) => {
            if (capRes.isErr()) {
              toast.error(capRes.error.message || 'Ship status failed');
              return;
            }
            void api
              .shipChatCreatePR({
                boardID,
                sessionID,
                title,
                body: '',
                base: capRes.value.base_branch,
                draft: false,
              })
              .then((res) =>
                res.isOk()
                  ? toast.success(`PR opened: ${res.value.url}`)
                  : toast.error(res.error.message || 'Ship PR failed'),
              );
          });
        } else if (op === 'merge') {
          void api.shipChatMergeWorktree(boardID, sessionID, true).then((res) => {
            if (res.isErr()) {
              toast.error(res.error.message || 'Ship merge failed');
              return;
            }
            if (res.value.merged) {
              toast.success('Worktree merged');
              return;
            }
            toast.message('Nothing to merge');
          });
        } else {
          toast.warning('Usage: /ship [commit|push|pr|merge].');
        }
        break;
      }
      case 'pause': {
        void api
          .canvasSchedulerPauseBoard(boardID, false)
          .then((res) =>
            res.isOk()
              ? toast.success('Board paused')
              : toast.error(res.error.message || 'Pause failed'),
          );
        break;
      }
      case 'resume': {
        void api
          .canvasSchedulerResumeBoard(boardID)
          .then((res) =>
            res.isOk()
              ? toast.success('Board resumed')
              : toast.error(res.error.message || 'Resume failed'),
          );
        break;
      }
      case 'retry': {
        if ((sub ?? '') === '') {
          toast.warning('Usage: /retry <run-id> — pick a run in Tracker.');
          break;
        }
        void api
          .canvasSchedulerRetryRun(boardID, sub ?? '')
          .then((res) =>
            res.isOk()
              ? toast.success('Retry queued')
              : toast.error(res.error.message || 'Retry failed'),
          );
        break;
      }
      case 'delegate': {
        const rawAgent = (sub ?? 'general').trim() || 'general';
        const agent = isCanvasChatAgentId(rawAgent) ? rawAgent : 'build';
        if (restText === '') {
          toast.warning('Usage: /delegate <agent> <task>.');
          break;
        }
        void api
          .startChatDelegate({
            board_id: boardID,
            parent_session_id: sessionID,
            task: restText,
            agent,
            provider: '',
            model: '',
          })
          .then((res) =>
            res.isOk()
              ? toast.success(`Delegated to ${res.value.agent}`)
              : toast.error(res.error.message || 'Delegate failed'),
          );
        break;
      }
    }
  };

  /**
   * Submits the draft. Build-flow slash commands run locally and never reach the agent.
   */
  const submitDraft = (followUpMode?: 'queue' | 'steer'): void => {
    const draft = opts.draft();
    // Answer-only needs a question to answer: keep the draft and hint instead of spending a turn.
    if (isAskDraft(draft) && askBody(draft) === '') {
      toast.warning('Add the question after /ask.');
      closeMenus();
      opts.focusInput();
      return;
    }
    const flowCmd = flowSlashCommand(draft);
    if (flowCmd !== null) {
      opts.onFlowCommand?.(flowCmd);
      opts.onDraftChange('');
      closeMenus();
      opts.focusInput();
      return;
    }
    const decision = slashSubmitDecision(draft);
    if (
      decision.kind === 'local' &&
      decision.id === 'canvas' &&
      slashArgument(draft) === 'publish' &&
      slashDenied('canvas publish')
    ) {
      closeMenus();
      return;
    }
    if (decision.kind !== 'send' && slashDenied(decision.id)) {
      closeMenus();
      return;
    }
    if (decision.kind === 'local') {
      runSlash(decision.id);
      return;
    }
    if (decision.kind === 'control') {
      runControlSlash(decision.action, decision.args);
      opts.onDraftChange('');
      closeMenus();
      opts.focusInput();
      return;
    }
    if (
      (decision.kind === 'flow' || decision.kind === 'agent') &&
      opts.onSlashSubmit !== undefined
    ) {
      opts.onSlashSubmit(decision, draft.trim());
      opts.onDraftChange('');
      closeMenus();
      opts.focusInput();
      return;
    }
    if (decision.kind === 'flow') {
      runSlash(decision.id);
      return;
    }
    if (opts.canSend()) {
      const mentioned = extractMentionedMCPServers(draft);
      if (mentioned.length > 0) {
        const known = activeMcpServers();
        for (const name of mentioned) {
          const match = known.find(
            (srv) => srv.name.trim().toLowerCase() === name.trim().toLowerCase(),
          );
          if (match === undefined) {
            continue;
          }
          if (match.repoLocal === true && match.probeState === 'untrusted') {
            toast.warning(
              `@mcp:${match.name} is repo-local and untrusted — trust & connect it in the Context sidebar before use.`,
            );
          } else if (match.available === false) {
            toast.warning(`@mcp:${match.name} is currently unavailable.`);
          } else if (!match.enabled) {
            toast.warning(
              `@mcp:${match.name} is disabled for this session.`,
              opts.onEnableMCPServer !== undefined
                ? {
                    action: {
                      label: 'Enable',
                      onClick: () => opts.onEnableMCPServer?.(match.name),
                    },
                  }
                : undefined,
            );
          }
        }
      }
      if (followUpMode !== undefined && opts.onSendWithMode !== undefined) {
        opts.onSendWithMode(followUpMode);
      } else {
        opts.onSend();
      }
    }
  };

  const insertMention = (option: ComposerMentionOption, caretOverride?: number): number => {
    const handle = option.kind === 'agent' ? option.agent.handle : option.handle;
    if (option.kind === 'file') {
      setPickedFilePaths((prev) =>
        prev.includes(option.file.path) ? prev : [...prev, option.file.path],
      );
    }
    const current = opts.draft();
    const caret = caretOverride ?? caretIndex() ?? current.length;
    const { nextDraft, nextCaret } = replaceActiveMention(current, handle, caret);
    opts.onDraftChange(nextDraft);
    setPendingCaret(nextCaret);
    setCaretIndex(nextCaret);
    closeMenus();
    opts.focusInput();
    return nextCaret;
  };

  const removePattern = (pattern: RegExp): void => {
    opts.onDraftChange(opts.draft().replace(pattern, '').replace(/^\s+/u, ''));
    opts.focusInput();
  };

  const removeMention = (agent: AgentMentionOption): void =>
    removePattern(new RegExp(`\\s*${agent.handle}\\b`, 'giu'));

  const removeFileMention = (filePath: string): void => {
    const escaped = filePath.replace(/[.*+?^${}()|[\]\\]/gu, '\\$&');
    removePattern(new RegExp(`\\s*@${escaped}(?=\\s|$|[.,;:])`, 'giu'));
  };

  const applyListEdit = (edit: ListEdit): void => {
    const el = opts.textarea?.();
    if (el !== undefined) {
      applyTextareaEdit(el, edit);
      opts.onDraftChange(el.value);
    } else {
      const draft = opts.draft();
      opts.onDraftChange(draft.slice(0, edit.start) + edit.text + draft.slice(edit.end));
    }
    setCaretIndex(edit.caret);
  };

  /**
   * Shift+Enter continues a list item, Tab indents and Shift+Tab outdents.
   * Returns true when it consumed the key. Lines that are not list items
   * return false, so the key keeps its default behaviour.
   */
  const handleListKey = (event: KeyboardEvent): boolean => {
    if (
      opts.markdownEnabled?.() === false ||
      event.isComposing ||
      event.ctrlKey ||
      event.metaKey ||
      event.altKey
    ) {
      return false;
    }
    let key: ListEditKey;
    if (event.key === 'Enter' && event.shiftKey) {
      key = 'newline';
    } else if (event.key === 'Tab') {
      key = event.shiftKey ? 'outdent' : 'indent';
    } else {
      return false;
    }
    const draft = opts.draft();
    const el = opts.textarea?.();
    const start = el?.selectionStart ?? caretIndex() ?? draft.length;
    const end = el?.selectionEnd ?? start;
    const edit = computeListEdit(draft, start, end, key);
    if (edit === null) {
      return false;
    }
    event.preventDefault();
    applyListEdit(edit);
    return true;
  };

  const handleComposerKeyDown = (event: KeyboardEvent): void => {
    const slashList = filteredSlash();
    if (slashList.length > 0) {
      if (event.key === 'ArrowDown' || event.key === 'ArrowUp') {
        event.preventDefault();
        const delta = event.key === 'ArrowDown' ? 1 : slashList.length - 1;
        setMenuIndex((prev) => (prev + delta) % slashList.length);
        return;
      }
      if (event.key === 'Enter' || event.key === 'Tab') {
        event.preventDefault();
        const picked = slashList[menuIndex() % slashList.length];
        if (picked !== undefined) {
          // Enter/Tab in the menu only completes the command; the next Enter submits it.
          acceptSlash(picked.id);
        }
        return;
      }
      if (event.key === 'Escape') {
        event.preventDefault();
        closeMenus();
        return;
      }
    }
    const mentionList = filteredMentions();
    if (mentionList.length > 0) {
      if (event.key === 'ArrowDown' || event.key === 'ArrowUp') {
        event.preventDefault();
        const delta = event.key === 'ArrowDown' ? 1 : mentionList.length - 1;
        setMenuIndex((prev) => (prev + delta) % mentionList.length);
        return;
      }
      if (event.key === 'Enter' || event.key === 'Tab') {
        event.preventDefault();
        const picked = mentionList[menuIndex() % mentionList.length];
        if (picked !== undefined) {
          insertMention(picked);
        }
        return;
      }
      if (event.key === 'Escape') {
        event.preventDefault();
        closeMenus();
        return;
      }
    }
    if (handleListKey(event)) {
      return;
    }
    if (event.key === 'Tab' && event.shiftKey) {
      event.preventDefault();
      opts.onAgentChange(cycleCanvasAgent(opts.agent()));
      return;
    }
    if (slashList.length === 0 && mentionList.length === 0) {
      if (event.key === 'Escape' && opts.isEditingQueued?.() === true) {
        event.preventDefault();
        opts.onCancelQueuedEdit?.();
        return;
      }
      if (
        (event.metaKey || event.ctrlKey) &&
        event.shiftKey &&
        !event.altKey &&
        event.key === 'Enter'
      ) {
        if (opts.onSteerNextQueued?.() === true) {
          event.preventDefault();
          return;
        }
      }
      if (
        event.altKey &&
        !event.ctrlKey &&
        !event.metaKey &&
        !event.shiftKey &&
        event.key === 'ArrowUp'
      ) {
        const el = opts.textarea?.();
        const atCaretStart = el !== undefined && el.selectionStart === 0 && el.selectionEnd === 0;
        if (
          opts.isEditingQueued?.() !== true &&
          (opts.draft() === '' || atCaretStart) &&
          opts.onEditLatestQueued?.() === true
        ) {
          event.preventDefault();
          return;
        }
      }
      if (event.key === 'Enter' && !event.shiftKey && !event.altKey) {
        const isMod = event.metaKey || event.ctrlKey;
        if (opts.isEditingQueued?.() === true) {
          event.preventDefault();
          opts.onSaveQueuedEdit?.(isMod);
          return;
        }
        const dispatch = resolveComposerDispatchMode({
          running: opts.sending(),
          alternateModifier: isMod,
          followUpBehavior: opts.followUpBehavior?.() ?? 'queue',
          canSteer: opts.canSteer?.() ?? false,
          isSlashCommand: isSlashCommandDraft(opts.draft()),
          hasAttachments: (opts.attachments?.().length ?? 0) > 0,
        });
        event.preventDefault();
        submitDraft(dispatch === 'steer' || dispatch === 'queue' ? dispatch : undefined);
        return;
      }
    }
    if (event.key === 'Escape' && opts.sending()) {
      event.preventDefault();
      opts.onCancel();
      return;
    }
    if (event.key === 'Escape' && !opts.sending() && opts.onRewind !== undefined) {
      // Double-Esc on an empty composer rewinds to the latest turn; a single Esc keeps
      // its existing behavior (menus already closed above, so this only tracks timing).
      if (opts.draft() !== '') {
        lastEscAt = 0;
        return;
      }
      const now = Date.now();
      if (now - lastEscAt < 600) {
        lastEscAt = 0;
        event.preventDefault();
        opts.onDraftChange('');
        opts.onRewind();
        return;
      }
      lastEscAt = now;
    }
  };

  return {
    forceSlash,
    setForceSlash,
    forceMention,
    setForceMention,
    menuIndex,
    setMenuIndex,
    caretIndex,
    setCaretIndex,
    pendingCaret,
    setPendingCaret,
    availableFiles,
    knownFilePathSet,
    attachFiles,
    handlePaste,
    filteredSlash,
    filteredMentions,
    mentionedAgents,
    mentionedFiles,
    runSlash,
    acceptSlash,
    submitDraft,
    insertMention,
    removeMention,
    removeFileMention,
    handleComposerKeyDown,
  };
}
