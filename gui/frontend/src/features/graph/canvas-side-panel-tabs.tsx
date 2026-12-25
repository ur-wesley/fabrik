import { For, Show, type JSX } from 'solid-js';
import { FastTip } from '../../components/ui/action-tooltip';
import { IconButton } from '../../components/ui/icon-button';
import { isChatAvailable } from '../../lib/embed';
import { cn } from '../../lib/utils';
import { useNotificationCenter } from '../../stores/notification-center-store';
import { chatActivityFor, type ChatActivityState } from '../chats/chat-activity';
import { ChatActivityMark } from '../chats/chat-activity-mark';
import type { CanvasThought } from '../../types/canvas';
import type { CanvasChatTab, CanvasSidePanelTabId } from './canvas-chat-tabs';
import { PaneHeader } from '../../components/ui/pane-header';
import { DOC_TAB_CLASS, docTabClass } from '../../components/ui/tabs/doc-tab-classes';
import { DocTabList, DocTabTrigger } from '../../components/ui/tabs';

export interface CanvasSidePanelTabsProps {
  readonly selectedThought: CanvasThought | null;
  readonly chatTabs: readonly CanvasChatTab[];
  readonly activeTabId: CanvasSidePanelTabId;
  readonly activity: ChatActivityState;
  readonly activeSessionId: string | null;
  readonly hasActiveChatTab: boolean;
  readonly showChatContext: boolean;
  readonly swarmActiveCount?: number;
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
      <DocTabList class="flex-1">
        <Show when={props.selectedThought !== null}>
          <FastTip
            label={`Open node ${props.selectedThought?.title.trim() || props.selectedThought?.id || 'Node'}`}
            triggerClass="max-w-36 shrink-0"
          >
            <DocTabTrigger
              active={props.activeTabId === 'node'}
              onClick={() => props.onSelectTab('node')}
              class="max-w-36"
            >
              <span class="i-mdi-card-text-outline size-3.5 shrink-0" aria-hidden="true" />
              <span class="truncate">
                {props.selectedThought?.title.trim() || props.selectedThought?.id || 'Node'}
              </span>
            </DocTabTrigger>
          </FastTip>
        </Show>

        <FastTip label="Open Swarm board" triggerClass="max-w-32 shrink-0">
          <DocTabTrigger
            active={props.activeTabId === 'swarm'}
            data-testid="canvas-swarm-tab"
            onClick={() => props.onSelectTab('swarm')}
            class="max-w-32"
          >
            <span class="relative inline-flex shrink-0">
              <span class="i-mdi-account-group-outline size-3.5 text-purple" aria-hidden="true" />
              <Show when={(props.swarmActiveCount ?? 0) > 0}>
                <span
                  class="absolute -right-0.5 -top-0.5 size-1.5 animate-pulse rounded-pill bg-success"
                  aria-hidden="true"
                />
              </Show>
            </span>
            <span class="truncate">Swarm</span>
            <Show when={(props.swarmActiveCount ?? 0) > 0}>
              <span class="tnum shrink-0 rounded-pill bg-purple-bg px-1.5 py-px text-dense font-medium text-purple">
                {props.swarmActiveCount}
              </span>
            </Show>
          </DocTabTrigger>
        </FastTip>

        <For each={props.chatTabs}>
          {(tab) => {
            const isActive = (): boolean => props.activeTabId === tab.tabId;
            const sid = (): string => tab.sessionId ?? '';
            return (
              <div class={docTabClass(isActive(), 'group max-w-44 pl-2 pr-1')}>
                <FastTip label={`Open chat ${tab.title}`} triggerClass="min-w-0 flex-1">
                  <DocTabTrigger onClick={() => props.onSelectTab(tab.tabId)}>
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
                      <ChatActivityMark activity={props.activity} sessionId={sid()} size="sm" />
                    </Show>
                    <span class="truncate">{tab.title}</span>
                  </DocTabTrigger>
                </FastTip>
                <IconButton
                  label={`Close ${tab.title}`}
                  aria-label={`Close ${tab.title}`}
                  onClick={(event: MouseEvent) => {
                    event.stopPropagation();
                    props.onCloseTab(tab.tabId);
                  }}
                  class={DOC_TAB_CLASS.closeButton}
                >
                  <span class="i-mdi-close size-3" aria-hidden="true" />
                </IconButton>
              </div>
            );
          }}
        </For>
      </DocTabList>

      <Show when={isChatAvailable()}>
        <IconButton
          label="New chat tab"
          aria-label="New canvas chat"
          onClick={() => props.onNewBoardChat()}
          class="flex size-7 shrink-0 cursor-pointer items-center justify-center rounded-control text-muted transition-colors hover:bg-panel hover:text-fg"
        >
          <span class="i-mdi-plus size-4" aria-hidden="true" />
        </IconButton>
      </Show>

      <Show when={props.hasActiveChatTab && isChatAvailable()}>
        <IconButton
          label={props.showChatContext ? 'Back to chat' : 'Inspect chat context'}
          aria-label="Toggle chat context"
          active={props.showChatContext}
          onClick={() => props.onToggleChatContext()}
          class={cn(
            'flex size-7 shrink-0 cursor-pointer items-center justify-center rounded-control transition-colors',
            props.showChatContext
              ? 'bg-accent-bg text-accent-fg'
              : 'text-muted hover:bg-panel hover:text-fg',
          )}
        >
          <span class="i-mdi-layers-outline size-3.5" aria-hidden="true" />
        </IconButton>
      </Show>

      <Show when={isChatAvailable() ? props.activeSessionId : null}>
        {(sid) => (
          <IconButton
            label="Open in full Chats view"
            aria-label="Expand in Chats"
            onClick={() => props.onPopOutChat(sid())}
            class="flex size-7 shrink-0 cursor-pointer items-center justify-center rounded-control text-muted transition-colors hover:bg-panel hover:text-fg"
          >
            <span class="i-mdi-open-in-new size-3.5" aria-hidden="true" />
          </IconButton>
        )}
      </Show>

      <IconButton
        label="Close panel"
        aria-label="Close workbench"
        onClick={() => props.onClosePanel()}
        class="flex size-7 shrink-0 cursor-pointer items-center justify-center rounded-control text-muted transition-colors hover:bg-panel hover:text-fg"
      >
        <span class="i-mdi-chevron-right size-4" aria-hidden="true" />
      </IconButton>
    </PaneHeader>
  );
}
