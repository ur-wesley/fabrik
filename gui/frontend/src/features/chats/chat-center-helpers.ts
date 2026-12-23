import { createEffect, untrack } from 'solid-js';
import type { AgentStreamEvent } from '../../components/agent-stream/agent-stream-console';
import {
  parseToolsConfigJSON,
  type ChatLiveUsageSnapshot,
} from './context-sidebar/chat-context-helpers';
import type { DelegatedTask } from '../../types/canvas';
import type { ChatCenterModel } from './use-chat-center-state';
import type { ChatWorkbenchTab } from './chat-center-header';
import {
  ACP_THINKING_OPTIONS,
  acpProviderLabel,
  normalizeCanvasACPProvider,
  type CanvasACPDiscovery,
  type CanvasACPProvider,
  type CanvasACPSession,
  type CanvasChatAgentId,
  type CanvasChatMCPStatus,
  type SessionDiffStat,
  type ThinkingLevel,
} from '../../types/canvas';

export interface ScopedThoughtSummary {
  readonly id: string;
  readonly kind: string;
  readonly title: string;
}

export interface ChatCenterPaneProps {
  readonly boardId: string | null;
  readonly repoPath?: string | null;
  readonly thoughtId?: string | null;
  readonly sessionId: string | null;
  readonly sessionTitle?: string | null;
  readonly archived?: boolean;
  readonly compact?: boolean;
  /** Home chat: the empty state shows the Home suggestion prompts instead of scope-based starters. */
  readonly homeMode?: boolean;
  readonly scopeThoughtIds?: readonly string[];
  readonly scopedThoughtsSummary?: readonly ScopedThoughtSummary[];
  readonly parentSessionId?: string | null;
  readonly parentSessionTitle?: string | null;
  readonly onSelectParent?: () => void;
  readonly diffStat?: SessionDiffStat | null;
  readonly onOpenDiff?: () => void;
  readonly initialAgent?: CanvasChatAgentId;
  readonly initialPrompt?: string;
  readonly onArchive?: (sessionId: string, archived: boolean) => void;
  readonly onDelete?: (sessionId: string) => void;
  readonly onRename?: (sessionId: string, title: string) => void | Promise<void>;
  readonly onMoveToProject?: (sessionId: string) => void;
  readonly onAutoTitle?: (sessionId: string, title: string) => void;
  readonly onBoardMutated?: () => void;
  readonly onOpenThought?: (thoughtId: string) => void;
  readonly draftToolsConfigJSON?: string;
  readonly sessionToolsConfigJSON?: string;
  readonly disabledMcpServers?: ReadonlySet<string>;
  readonly mcpServers?: readonly CanvasChatMCPStatus[];
  readonly onEnableMCPServer?: (serverName: string) => void;
  readonly onClearDraftTools?: () => void;
  readonly onSessionCreated: (boardId: string, session: CanvasACPSession) => void;
  readonly onSessionUpdated?: (session: CanvasACPSession) => void;
  readonly onStreamingChange?: (sessionId: string, active: boolean) => void;
  readonly onEventsSnapshot?: (
    sessionId: string | null,
    events: readonly AgentStreamEvent[],
    streaming: boolean,
  ) => void;
  readonly onLiveUsageSnapshot?: (
    sessionId: string | null,
    usage: ChatLiveUsageSnapshot | null,
  ) => void;
  readonly onModelsSnapshot?: (models: readonly ChatCenterModel[]) => void;
  readonly onJumpAnchorReady?: (jump: (anchorId: string) => void) => void;
  readonly onActiveOutlineChange?: (anchorId: string | null) => void;
  readonly onInsertMentionReady?: (insert: (path: string) => void) => void;
  /** Wave 5B cockpit strip hooks (optional; Wave 5B-2 wires them into the right workbench). */
  readonly onAcceptPlan?: () => void | Promise<void>;
  readonly onAcceptAndBuild?: () => void | Promise<void>;
  readonly onFocusMiniCanvas?: () => void;
  readonly onInspectDiff?: (jobId: string) => void;
  readonly onInspectDelegate?: (task: DelegatedTask) => void;
  /**
   * Chat workbench mode: when set, the header Canvas / Diff / Terminal
   * shortcuts activate the chat right-workbench tab instead of
   * navigating to the graph screen.
   */
  readonly onWorkbenchTab?: (tab: ChatWorkbenchTab) => void;
}

const TOKEN_K = 1000;
const TOKEN_K10 = 10000;

export function formatTokens(count: number): string {
  if (count < TOKEN_K) {
    return `${count}`;
  }
  if (count < TOKEN_K10) {
    return `${(count / TOKEN_K).toFixed(1)}k`;
  }
  return `${Math.round(count / TOKEN_K)}k`;
}

export function normalizeThinkingLevel(value: string | null | undefined): ThinkingLevel {
  const found = ACP_THINKING_OPTIONS.find((entry) => entry.value === (value ?? ''));
  return found !== undefined ? found.value : 'auto';
}

export function thinkingForCard(card: CanvasACPDiscovery | undefined): ThinkingLevel {
  if (card === undefined) {
    return 'auto';
  }
  if (!card.thinking_enabled) {
    return 'off';
  }
  return normalizeThinkingLevel(card.thinking_level);
}

export function providerLabel(value: CanvasACPProvider): string {
  return acpProviderLabel(value);
}

/**
 * Normalizes a discovery card's provider id. A blank id is ignored instead of
 * collapsing to `opencode`, so malformed cards never masquerade as OpenCode.
 */
export function discoveryProviderId(value: string | null | undefined): CanvasACPProvider | null {
  const clean = (value ?? '').trim();
  return clean === '' ? null : normalizeCanvasACPProvider(clean);
}

/**
 * Finds a discovery card by canonical provider id, matching aliases such as
 * `claudeAgent` -> `claude` and dynamic provider slugs.
 */
export function discoveryCardForProvider(
  list: readonly CanvasACPDiscovery[],
  provider: CanvasACPProvider,
): CanvasACPDiscovery | undefined {
  const wanted = normalizeCanvasACPProvider(provider);
  return list.find((entry) => discoveryProviderId(entry.provider) === wanted);
}

/**
 * Enabled provider ids from discovery in order, keeping dynamic providers that
 * are not part of the core list and removing duplicates.
 */
export function enabledDiscoveryProviderIds(
  list: readonly CanvasACPDiscovery[],
): readonly CanvasACPProvider[] {
  const out: CanvasACPProvider[] = [];
  const seen = new Set<string>();
  for (const entry of list) {
    if (!entry.enabled) {
      continue;
    }
    const id = discoveryProviderId(entry.provider);
    if (id === null || seen.has(id)) {
      continue;
    }
    seen.add(id);
    out.push(id);
  }
  return out;
}

function composerInputElement(): HTMLTextAreaElement | null {
  const element =
    document.querySelector<HTMLTextAreaElement>('textarea[data-composer-input="true"]') ??
    document.getElementById('chats-composer-input');
  return element instanceof HTMLTextAreaElement ? element : null;
}

/** Focuses the composer field, caret after the draft, so a refilled draft continues where it stopped. */
function focusComposerAtEnd(element: HTMLTextAreaElement): void {
  element.focus();
  const end = element.value.length;
  try {
    element.setSelectionRange(end, end);
  } catch {
    /* a field without a selection range still gets the focus */
  }
}

export function focusComposerInput(): void {
  const element = composerInputElement();
  if (element === null) {
    return;
  }
  focusComposerAtEnd(element);
  // A closing dialog restores focus to its now-deleted trigger, or to the body, one frame later.
  // Take the composer back, but never steal focus the user has already moved elsewhere.
  if (typeof requestAnimationFrame !== 'function') {
    return;
  }
  requestAnimationFrame(() => {
    const active = document.activeElement;
    if (active !== null && active !== document.body && active.isConnected) {
      return;
    }
    const current = composerInputElement();
    if (current !== null) {
      focusComposerAtEnd(current);
    }
  });
}

export function buildStarterPrompts(scoped: readonly ScopedThoughtSummary[]): readonly string[] {
  if (scoped.length > 0) {
    const kind = (scoped[0]?.kind ?? '').toLowerCase();
    if (kind === 'feature' || kind === 'spec') {
      return [
        'Review this feature and challenge missing edge cases or acceptance criteria',
        'Split this feature into buildable, ordered tasks',
        'Identify files and risks in the codebase before we build',
      ];
    }
    if (kind === 'task' || kind === 'todo-draft') {
      return [
        'Clarify exact implementation steps and test plan for this task',
        'Is this task small enough or should we split it further?',
        'Find related symbols and constraints before building',
      ];
    }
    return [
      'Challenge this idea and ask 3 clarifying questions',
      'Shape this into a concrete Feature with acceptance criteria',
      'Propose a split into buildable tasks',
    ];
  }
  return [
    'Explain how this project works',
    'Draft a spec for the selected thread',
    'Find risks before we build this',
  ];
}

export function computeDisabledMcpServers(
  disabledSet: ReadonlySet<string> | undefined,
  sessionId: string | null,
  sessionToolsJSON: string | undefined,
  draftToolsJSON: string | undefined,
): ReadonlySet<string> {
  const out = new Set<string>();
  if (disabledSet !== undefined) {
    for (const name of disabledSet) {
      out.add(name.trim().toLowerCase());
    }
  }
  const rawTools = sessionId !== null && sessionId !== '' ? sessionToolsJSON : draftToolsJSON;
  const parsed = parseToolsConfigJSON(rawTools);
  for (const [name, enabled] of Object.entries(parsed.mcp)) {
    if (!enabled) {
      out.add(name.trim().toLowerCase());
    }
  }
  return out;
}

export function buildMentionInsertText(current: string, path: string): string {
  const clean = path.trim();
  if (clean === '') {
    return current;
  }
  const sep = current === '' || /\s$/u.test(current) ? '' : ' ';
  return `${current}${sep}@${clean} `;
}

export function registerCenterPaneBridges(input: {
  readonly initialPrompt: () => string | null | undefined;
  readonly getDraft: () => string;
  readonly setDraft: (next: string) => void;
  readonly onInsertMentionReady: () => ((insert: (path: string) => void) => void) | undefined;
}): void {
  createEffect(() => {
    const prompt = (input.initialPrompt() ?? '').trim();
    if (prompt !== '' && untrack(() => input.getDraft().trim()) === '') {
      input.setDraft(prompt);
    }
  });
  createEffect(() => {
    input.onInsertMentionReady()?.((path: string) => {
      input.setDraft(buildMentionInsertText(input.getDraft(), path));
      focusComposerInput();
    });
  });
}
