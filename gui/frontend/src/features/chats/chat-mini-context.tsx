import { Show, Suspense, createEffect, createSignal, lazy, onCleanup, type JSX } from 'solid-js';
import { Dynamic } from 'solid-js/web';
import type { AgentStreamEvent } from '../../components/agent-stream/agent-stream-console';
import { useHotkeyPrefs } from '../../stores/hotkey-prefs';
import type { CanvasACPSession, CanvasChatMCPStatus, DelegatedTask } from '../../types/canvas';
import { ChatSidebar } from './chat-sidebar-shell';
import { CHAT_CONTEXT_PANE_ID } from './chat-sidebars';
import type { ChatThreadItem } from './chats-types';
import type {
  ChatLiveUsageSnapshot,
  ContextModelMeta,
} from './context-sidebar/chat-context-helpers';
import { ChatContextCollapsedActions } from './context-sidebar/chat-context-collapsed-actions';
import {
  loadContextTab,
  saveContextTab,
  type ContextTab,
} from './context-sidebar/chat-context-tabs';

export interface ChatMiniContextProps {
  readonly boardId: string | null;
  readonly repoPath?: string | null;
  readonly sessionId: string | null;
  readonly thread: ChatThreadItem | null;
  readonly events?: readonly AgentStreamEvent[];
  readonly streaming?: boolean;
  readonly models?: readonly ContextModelMeta[];
  readonly liveUsage?: ChatLiveUsageSnapshot | null;
  readonly draftToolsConfigJSON?: string;
  readonly onDraftToolsConfigChange?: (nextJSON: string) => void;
  readonly onMcpServersChange?: (servers: readonly CanvasChatMCPStatus[]) => void;
  readonly activeOutlineAnchorId?: string | null;
  readonly onJumpToOutline?: (anchorId: string) => void;
  readonly collapsed?: boolean;
  /** False while the chats screen is hidden: event-driven refreshes pause until it returns. */
  readonly active?: () => boolean;
  readonly onToggleCollapse?: () => void;
  readonly onSessionUpdated?: (session: CanvasACPSession) => void;
  readonly onInsertMention?: (filePath: string) => void;
  readonly onSessionCompacted?: () => void;
  readonly requestedTab?: ContextTab | null;
  readonly requestedTabNonce?: number;
  readonly inspectedDelegates?: readonly DelegatedTask[];
  readonly activePeerTabId?: string | null;
  readonly onSelectPeerTab?: (taskId: string | null) => void;
  readonly onClosePeerTab?: (taskId: string) => void;
  /** T3 chat frame mode: hide classic-composer-only sections (scope, tools). */
  readonly t3Mode?: boolean;
  /** Bumped when a host shell event reports the selected thread changed. */
  readonly refreshNonce?: number;
}

/**
 * Cached lazy component: the module is fetched on the first mount, and every later mount reads the
 * resolved component synchronously, so re-expanding the pane has no Suspense flash.
 */
function createPreloadable<T, P extends object>(
  loader: () => Promise<T>,
  pick: (mod: T) => (props: P) => JSX.Element,
): (props: P) => JSX.Element {
  let resolved: ((props: P) => JSX.Element) | null = null;
  let pending: Promise<{ readonly default: (props: P) => JSX.Element }> | null = null;
  const load = (): Promise<{ readonly default: (props: P) => JSX.Element }> => {
    if (resolved !== null) {
      return Promise.resolve({ default: resolved });
    }
    if (pending === null) {
      pending = loader().then((mod) => {
        const comp = pick(mod);
        resolved = comp;
        return { default: comp };
      });
    }
    return pending;
  };
  const Lazy = lazy(load);
  return (props: P): JSX.Element => <Dynamic component={resolved ?? Lazy} {...props} />;
}

// The context sidebar owns the outline, artifacts, plan and terminal tabs (with the ghostty
// surface), so it is fetched only once the pane is actually open.
const ChatContextSidebar = createPreloadable(
  () => import('./context-sidebar/chat-context-sidebar'),
  (m) => m.ChatContextSidebar,
);

interface CollapsedContextRailProps {
  readonly onToggle?: () => void;
}

/**
 * The 40px strip a collapsed context pane shows. Rendering it here keeps the collapse instant while
 * the sidebar module is still loading; its tab actions hand the tab over before that mount.
 */
function CollapsedContextRail(props: CollapsedContextRailProps): JSX.Element {
  return (
    <ChatSidebar
      side="right"
      collapsed
      tabScope="chat-context"
      onToggle={props.onToggle}
      paneId={CHAT_CONTEXT_PANE_ID}
      expandLabel="Expand chat context"
      collapseLabel="Collapse chat context"
      shortcut={
        useHotkeyPrefs().format('workspace.toggleChatContext', { emptyAsBlank: true }) || undefined
      }
      railIcon=""
      railActions={
        <ChatContextCollapsedActions
          activeTab={loadContextTab()}
          onOpenTab={(next) => {
            saveContextTab(next);
            props.onToggle?.();
          }}
        />
      }
    />
  );
}

function isTestEnvironment(): boolean {
  if (typeof navigator !== 'undefined' && /happy-dom|jsdom/iu.test(navigator.userAgent)) {
    return true;
  }
  return import.meta.env?.MODE === 'test';
}

export function ChatMiniContext(props: ChatMiniContextProps): JSX.Element {
  const [expandedOnce, setExpandedOnce] = createSignal(false);
  // Let the primary thread list + composer frame commit and paint before mounting the
  // secondary context sidebar body (101 KB chunk + multi-tab subscriptions).
  const [mountReady, setMountReady] = createSignal(isTestEnvironment());

  createEffect(() => {
    if (props.collapsed !== true) {
      setExpandedOnce(true);
    }
  });

  createEffect(() => {
    if (mountReady() || (props.collapsed === true && !expandedOnce())) {
      return;
    }
    if (typeof window === 'undefined' || typeof window.requestAnimationFrame !== 'function') {
      setMountReady(true);
      return;
    }
    let raf2 = 0;
    const raf1 = window.requestAnimationFrame(() => {
      raf2 = window.requestAnimationFrame(() => {
        setMountReady(true);
      });
    });
    onCleanup(() => {
      window.cancelAnimationFrame(raf1);
      window.cancelAnimationFrame(raf2);
    });
  });

  // A collapsed pane that was never opened keeps the lightweight rail and never loads the sidebar;
  // after the first expansion the real sidebar stays mounted so toggling stays instant.
  const showSidebar = (): boolean => (props.collapsed !== true || expandedOnce()) && mountReady();

  return (
    <Show
      when={showSidebar()}
      fallback={<CollapsedContextRail onToggle={props.onToggleCollapse} />}
    >
      <Suspense fallback={<CollapsedContextRail onToggle={props.onToggleCollapse} />}>
        <ChatContextSidebar {...props} />
      </Suspense>
    </Show>
  );
}
