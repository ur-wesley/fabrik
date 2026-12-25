import { createEffect, createSignal, type JSX } from 'solid-js';
import { ResizableSplitPane } from '../../components/layout';
import { useAppContext } from '../../context/app-context';
import {
  CHAT_SIDEBARS_NARROW_QUERY,
  STORAGE_T3_CHAT_SIDEBAR_KEY,
  splitPaneKey,
} from '../../core/constants';
import { readBoolean, writeBoolean } from '../../core/storage';
import { createAppHotkey } from '../../lib/hotkeys';
import { t3SelectedThreadId } from '../../lib/t3-chat/store';
import { T3ChatContext } from './t3-chat-context';
import { T3ChatFramePane } from './t3-chat-frame-pane';
import { useT3ChatFrame } from './use-t3-chat-frame';

export interface T3ChatWorkspaceProps {
  /** True while the chats screen is visible (not merely mounted). */
  readonly active: boolean;
  /** Test seam for the child-ready timeout, read once at mount. */
  readonly readyTimeoutMs?: number;
}

function initialSidebarCollapsed(): boolean {
  const narrow =
    typeof window !== 'undefined' &&
    typeof window.matchMedia === 'function' &&
    window.matchMedia(CHAT_SIDEBARS_NARROW_QUERY).matches;
  return narrow || readBoolean(STORAGE_T3_CHAT_SIDEBAR_KEY, false);
}

/**
 * The T3 chat screen: the chat iframe beside Fabrik's context sidebar. Lives in the
 * shell, outside the screen outlet, so switching Fabrik screens hides it without
 * unmounting the iframe.
 */
export function T3ChatWorkspace(props: T3ChatWorkspaceProps): JSX.Element {
  const [state, actions] = useAppContext();
  // oxlint-disable-next-line solid/reactivity -- a fixed test seam, read once
  const frame = useT3ChatFrame(props.readyTimeoutMs);
  const [sidebarCollapsed, setSidebarCollapsed] = createSignal(initialSidebarCollapsed());

  createEffect(() => {
    writeBoolean(STORAGE_T3_CHAT_SIDEBAR_KEY, sidebarCollapsed());
  });

  createAppHotkey('workspace.toggleChatContext', () => {
    if (props.active) {
      setSidebarCollapsed((prev) => !prev);
    }
  });

  return (
    <div class="flex h-full min-h-0 w-full overflow-hidden bg-base" data-testid="t3-chat-workspace">
      <ResizableSplitPane
        storageKey={splitPaneKey('t3-chat')}
        defaultSizes={[76, 24]}
        minSize={220}
        minSizes={[320, 260]}
        collapsedIndices={sidebarCollapsed() ? [1] : []}
        class="min-h-0 flex-1"
      >
        <T3ChatFramePane frame={frame} onOpenSettings={() => actions.openSettings('provider')} />
        <div
          class="flex h-full min-h-0 w-full flex-col overflow-hidden rounded-card"
          data-testid="t3-chat-context-pane"
        >
          <T3ChatContext
            threadId={t3SelectedThreadId()}
            repoPath={state.currentRepo}
            active={props.active}
            collapsed={sidebarCollapsed()}
            onToggleCollapse={() => setSidebarCollapsed((prev) => !prev)}
          />
        </div>
      </ResizableSplitPane>
    </div>
  );
}
