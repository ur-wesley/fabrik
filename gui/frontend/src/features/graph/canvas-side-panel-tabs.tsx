import { For, Show, type JSX } from 'solid-js';
import { ActionTipButton, FastTip } from '../../components/ui/action-tooltip';
import { cn } from '../../lib/utils';
import { useNotificationCenter } from '../../stores/notification-center-store';
import { chatActivityFor, type ChatActivityState } from '../chats/chat-activity';
import { ChatActivityMark } from '../chats/chat-activity-mark';
import type { CanvasThought } from '../../types/canvas';
import type { CanvasChatTab, CanvasSidePanelTabId } from './canvas-chat-tabs';
import { PaneHeader } from '../../components/ui/pane-header';
import { DOC_TAB_CLASS, docTabClass } from '../../components/ui/tabs/doc-tab-classes';

export interface CanvasSidePanelTabsProps {
  readonly selectedThought: CanvasThought | null;
  readonly chatTabs: readonly CanvasChatTab[];
  readonly activeTabId: CanvasSidePanelTabId;
  readonly activity: ChatActivityState;
  readonly activeSessionId: string | null;
  readonly hasActiveChatTab: boolean;
  readonly showChatContext: boolean;
  readonly onSelectTab: (tabId: CanvasSidePanelTabId) => void;
  readonly onCloseTab: (tabId: CanvasSidePanelTabId) => void;
  readonly onNewBoardChat: () => void;
  readonly onToggleChatContext: () => void;
  readonly onPopOutChat: (sessionId: string) => void;
  readonly onClosePanel: () => void;
}

export function CanvasSidePanelTabs(props: CanvasSidePanelTabsProps): JSX.Element {
  const notificationCenter = useNotificationCenter();
  return (
    <PaneHeader>
      <div class="flex min-w-0 flex-1 items-center gap-1 overflow-x-auto">
        <Show when={props.selectedThought !== null}>
          <FastTip
            label={`Open node ${props.selectedThought?.title.trim() || props.selectedThought?.id || 'Node'}`}
            triggerClass="max-w-36 shrink-0"
          >
            {/* guard-allow raw-button: document tab trigger inside the docTabClass strip */}
            <button
              type="button"
              onClick={() => props.onSelectTab('node')}
              class={docTabClass(props.activeTabId === 'node', 'max-w-36')}
            >
              <span class="i-mdi-card-text-outline size-3.5 shrink-0" aria-hidden="true" />
              <span class="truncate">
                {props.selectedThought?.title.trim() || props.selectedThought?.id || 'Node'}
              </span>
            </button>
          </FastTip>
        </Show>

        <For each={props.chatTabs}>
          {(tab) => {
            const isActive = (): boolean => props.activeTabId === tab.tabId;
            const sid = (): string => tab.sessionId ?? '';
            return (
              <div class={docTabClass(isActive(), 'group max-w-44 pl-2 pr-1')}>
                <FastTip label={`Open chat ${tab.title}`} triggerClass="min-w-0 flex-1">
                  {/* guard-allow raw-button: document tab trigger inside the docTabClass strip */}
                  <button
                    type="button"
                    onClick={() => props.onSelectTab(tab.tabId)}
                    class="flex min-w-0 flex-1 cursor-pointer items-center gap-1.5 text-left"
                  >
                    <Show
                      when={
                        sid() !== '' &&
                        (chatActivityFor(props.activity, sid()) !== 'idle' ||
                          notificationCenter.sessionAttention(sid()) !== null)
                      }
                      fallback={
                        <span class="i-mdi-forum-outline size-3.5 shrink-0" aria-hidden="true" />
                      }
                    >
                      <ChatActivityMark
                        activity={props.activity}
                        sessionId={sid()}
                        class="size-3.5"
                      />
                    </Show>
                    <span class="truncate">{tab.title}</span>
                  </button>
                </FastTip>
                <ActionTipButton
                  label={`Close ${tab.title}`}
                  ariaLabel={`Close ${tab.title}`}
                  onClick={(event: MouseEvent) => {
                    event.stopPropagation();
                    props.onCloseTab(tab.tabId);
                  }}
                  class={DOC_TAB_CLASS.closeButton}
                >
                  <span class="i-mdi-close size-3" aria-hidden="true" />
                </ActionTipButton>
              </div>
            );
          }}
        </For>
      </div>

      <ActionTipButton
        label="New chat tab"
        ariaLabel="New canvas chat"
        onClick={() => props.onNewBoardChat()}
        class="flex size-7 shrink-0 cursor-pointer items-center justify-center rounded-control text-muted transition-colors hover:bg-panel hover:text-fg"
      >
        <span class="i-mdi-plus size-4" aria-hidden="true" />
      </ActionTipButton>

      <Show when={props.hasActiveChatTab}>
        <ActionTipButton
          label={props.showChatContext ? 'Back to chat' : 'Inspect chat context'}
          ariaLabel="Toggle chat context"
          ariaPressed={props.showChatContext}
          onClick={() => props.onToggleChatContext()}
          class={cn(
            'flex size-7 shrink-0 cursor-pointer items-center justify-center rounded-control transition-colors',
            props.showChatContext
              ? 'bg-accent-bg text-accent-fg'
              : 'text-muted hover:bg-panel hover:text-fg',
          )}
        >
          <span class="i-mdi-layers-outline size-3.5" aria-hidden="true" />
        </ActionTipButton>
      </Show>

      <Show when={props.activeSessionId}>
        {(sid) => (
          <ActionTipButton
            label="Open in full Chats view"
            ariaLabel="Expand in Chats"
            onClick={() => props.onPopOutChat(sid())}
            class="flex size-7 shrink-0 cursor-pointer items-center justify-center rounded-control text-muted transition-colors hover:bg-panel hover:text-fg"
          >
            <span class="i-mdi-open-in-new size-3.5" aria-hidden="true" />
          </ActionTipButton>
        )}
      </Show>

      <ActionTipButton
        label="Close panel"
        ariaLabel="Close workbench"
        onClick={() => props.onClosePanel()}
        class="flex size-7 shrink-0 cursor-pointer items-center justify-center rounded-control text-muted transition-colors hover:bg-panel hover:text-fg"
      >
        <span class="i-mdi-chevron-right size-4" aria-hidden="true" />
      </ActionTipButton>
    </PaneHeader>
  );
}
