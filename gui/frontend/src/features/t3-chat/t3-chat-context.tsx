import { Show, createEffect, createMemo, createSignal, onCleanup, type JSX } from 'solid-js';
import { api } from '../../lib/api';
import { t3SelectedThreadId, t3ShellRefreshNonce } from '../../lib/t3-chat/store';
import type { CanvasACPSession } from '../../types/canvas';
import { ChatMiniContext } from '../chats/chat-mini-context';
import { ChatSidebar } from '../chats/chat-sidebar-shell';
import { CHAT_CONTEXT_PANE_ID } from '../chats/chat-sidebars';
import type { ChatThreadItem } from '../chats/chats-types';

export interface T3ChatContextProps {
  readonly threadId: string | null;
  readonly repoPath: string | null;
  readonly active: boolean;
  readonly collapsed: boolean;
  readonly onToggleCollapse: () => void;
}

/**
 * Fabrik's right context sidebar beside the T3 frame. Everything here works with a
 * thread id alone: the session is resolved from ChatService and the sidebar hides
 * the classic-composer-only scope picker and tools sections.
 */
export function T3ChatContext(props: T3ChatContextProps): JSX.Element {
  const [session, setSession] = createSignal<CanvasACPSession | null>(null);
  let requestSeq = 0;

  createEffect(() => {
    const threadId = props.threadId;
    // Refresh when a shell event names the selected thread.
    void t3ShellRefreshNonce();
    requestSeq += 1;
    const seq = requestSeq;
    setSession((prev) => (threadId !== null && prev?.id === threadId ? prev : null));
    if (threadId === null || threadId === '') {
      return;
    }
    void api.canvasGetACPSession(threadId).then((res) => {
      if (seq !== requestSeq) {
        return;
      }
      // A missing thread simply leaves the sidebar empty; the chat stays usable.
      setSession(res.isOk() && res.value.id === threadId ? res.value : null);
    });
  });

  onCleanup(() => {
    requestSeq += 1;
  });

  const thread = createMemo<ChatThreadItem | null>(() => {
    const current = session();
    if (current === null) {
      return null;
    }
    return {
      session: current,
      boardId: current.board_id,
      boardTitle: '',
      projectId: '',
      projectTitle: '',
      thoughtId: null,
      thoughtTitle: '',
      thoughtKind: 'thread',
      isHome: false,
    };
  });

  const refreshNonce = createMemo(() => t3ShellRefreshNonce());

  return (
    <Show
      when={thread() !== null}
      fallback={
        <ChatSidebar
          side="right"
          collapsed={props.collapsed}
          tabScope="chat-context"
          onToggle={props.onToggleCollapse}
          paneId={CHAT_CONTEXT_PANE_ID}
          expandLabel="Expand chat context"
          collapseLabel="Collapse chat context"
          railIcon=""
        >
          <div
            class="flex h-full w-full items-center justify-center p-3 text-center text-meta text-muted"
            data-testid="t3-chat-context-empty"
          >
            Select a chat to see its context
          </div>
        </ChatSidebar>
      }
    >
      <ChatMiniContext
        boardId={thread()?.boardId ?? null}
        repoPath={props.repoPath}
        sessionId={t3SelectedThreadId()}
        thread={thread()}
        active={() => props.active}
        collapsed={props.collapsed}
        onToggleCollapse={props.onToggleCollapse}
        t3Mode={true}
        refreshNonce={refreshNonce()}
      />
    </Show>
  );
}
