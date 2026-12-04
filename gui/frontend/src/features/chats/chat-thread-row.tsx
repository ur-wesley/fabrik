import { Show, type JSX } from 'solid-js';
import { Badge } from '../../components/ui/badge';
import { Button } from '../../components/ui/button';
import { ContextMenuRoot, ContextMenuTrigger } from '../../components/ui/context-menu';
import { IconButton } from '../../components/ui/icon-button';
import { Input } from '../../components/ui/input';
import { RowButton } from '../../components/ui/row-button';
import { FastTip, TruncateTip } from '../../components/ui/action-tooltip';
import { cn } from '../../lib/utils';
import { useNotificationCenter } from '../../stores/notification-center-store';
import type { ChatActivityState } from './chat-activity';
import { chatActivityFor, chatActivityLabel } from './chat-activity';
import { ChatActivityMark } from './chat-activity-mark';
import { ChatThreadContextMenu } from './chat-thread-context-menu';
import {
  activeTimeForSession,
  chatSessionTitle,
  formatChatTime,
  formatRelativeChatTime,
  isChatArchived,
  type ChatThreadItem,
} from './chats-types';

export interface ChatThreadRowProps {
  readonly item: ChatThreadItem;
  readonly activity: ChatActivityState;
  readonly active: boolean;
  readonly pinned: boolean;
  readonly confirmingDelete: boolean;
  readonly editing: boolean;
  readonly renameDraft: string;
  readonly nowMs: number;
  readonly canStop: boolean;
  readonly onArmHover: (row: HTMLLIElement, sessionId: string) => void;
  readonly onDismissHover: () => void;
  readonly onSelect: (boardId: string, sessionId: string) => void;
  readonly onOpenInGraph?: (boardId: string, thoughtId: string) => void;
  readonly onStop?: (sessionId: string) => void;
  readonly onTogglePin: (sessionId: string) => void;
  readonly onStartRename: (item: ChatThreadItem) => void;
  readonly onRenameDraftChange: (value: string) => void;
  readonly onCommitRename: (sessionId: string) => void;
  readonly onCancelRename: () => void;
  readonly onArchive: (sessionId: string, archived: boolean) => void;
  readonly onArmDelete: (sessionId: string) => void;
  readonly onClearDelete: () => void;
  readonly onConfirmDelete: (sessionId: string) => void;
}

/**
 * Single selectable, pinnable, inline-renamable row inside ChatThreadList.
 */
export function ChatThreadRow(props: ChatThreadRowProps): JSX.Element {
  const notificationCenter = useNotificationCenter();
  const status = () => chatActivityFor(props.activity, props.item.session.id);
  const unreadAttention = () => notificationCenter.sessionAttention(props.item.session.id);
  const statusSuffix = (): string => {
    const label = chatActivityLabel(status());
    if (label !== '') {
      return ` — ${label}`;
    }
    const attn = unreadAttention();
    if (attn === 'inputRequired') {
      return ' — Input needed';
    }
    if (attn === 'error') {
      return ' — Failed';
    }
    if (attn === 'taskDone') {
      return ' — Reply ready';
    }
    return '';
  };
  const showStop = (): boolean => (status() === 'working' || status() === 'input') && props.canStop;
  const archived = (): boolean => isChatArchived(props.item.session);
  const activeTime = (): string => activeTimeForSession(props.item.session);

  return (
    <ContextMenuRoot>
      <ContextMenuTrigger
        as="li"
        onContextMenu={() => props.onDismissHover()}
        onMouseEnter={(event: MouseEvent & { currentTarget: HTMLLIElement }) =>
          props.onArmHover(event.currentTarget, props.item.session.id)
        }
        onMouseLeave={() => props.onDismissHover()}
        onFocusIn={(event: FocusEvent & { currentTarget: HTMLLIElement }) =>
          props.onArmHover(event.currentTarget, props.item.session.id)
        }
        onFocusOut={(event: FocusEvent & { currentTarget: HTMLLIElement }) => {
          const next = event.relatedTarget;
          if (next instanceof Node && event.currentTarget.contains(next)) {
            return;
          }
          props.onDismissHover();
        }}
        onKeyDown={(event: KeyboardEvent) => {
          if (event.key === 'Escape') {
            props.onDismissHover();
          }
        }}
        class={cn(
          'group relative flex h-row w-full items-center gap-1.5 rounded-card px-2.5 transition-fast',
          props.active
            ? 'bg-surface text-fg shadow-xs ring-1 ring-accent/30'
            : 'text-fg hover:bg-fg/5',
        )}
      >
        <Show
          when={!props.editing}
          fallback={
            <span class="flex min-w-0 flex-1 items-center gap-1">
              <Input
                type="text"
                aria-label="Thread title"
                value={props.renameDraft}
                ref={(element) => {
                  element.focus();
                  element.select();
                }}
                onInput={(event) => props.onRenameDraftChange(event.currentTarget.value)}
                onKeyDown={(event) => {
                  if (event.key === 'Enter') {
                    event.preventDefault();
                    props.onCommitRename(props.item.session.id);
                  }
                  if (event.key === 'Escape') {
                    event.preventDefault();
                    props.onCancelRename();
                  }
                }}
                onBlur={() => props.onCommitRename(props.item.session.id)}
                class="h-7 text-body"
              />
              <IconButton
                size="sm"
                icon="i-mdi-check"
                label="Save title"
                aria-label="Save thread title"
                onMouseDown={(event) => event.preventDefault()}
                onClick={() => props.onCommitRename(props.item.session.id)}
                class="shrink-0"
              />
              <IconButton
                size="sm"
                icon="i-mdi-close"
                label="Cancel rename"
                onMouseDown={(event) => event.preventDefault()}
                onClick={() => props.onCancelRename()}
                class="shrink-0"
              />
            </span>
          }
        >
          <ChatActivityMark activity={props.activity} sessionId={props.item.session.id} />
          <RowButton
            aria-current={props.active ? 'true' : undefined}
            aria-label={`${chatSessionTitle(props.item)}${statusSuffix()}`}
            onClick={() => {
              props.onClearDelete();
              props.onSelect(props.item.boardId, props.item.session.id);
            }}
            class="min-w-0 flex-1 gap-2 text-left hover:bg-transparent"
          >
            <TruncateTip
              title={`${chatSessionTitle(props.item)}${statusSuffix()}`}
              triggerClass="block min-w-0 flex-1 truncate text-left text-body-strong text-fg"
            >
              {`${chatSessionTitle(props.item)}${statusSuffix()}`}
            </TruncateTip>
            <Show when={props.item.thoughtKind === 'discuss'}>
              <Badge variant="purple" class="shrink-0">
                discuss
              </Badge>
            </Show>
            <Show when={props.item.thoughtKind === 'thread' && props.item.thoughtId !== null}>
              <Badge variant="neutral" class="shrink-0">
                thread
              </Badge>
            </Show>
            <FastTip label={formatChatTime(activeTime())} triggerClass="inline-flex shrink-0">
              <time
                dateTime={activeTime()}
                class={cn(
                  'shrink-0 text-code text-muted tabular-nums',
                  !props.confirmingDelete && 'group-hover:hidden group-focus-within:hidden',
                )}
              >
                {formatRelativeChatTime(activeTime(), props.nowMs)}
              </time>
            </FastTip>
          </RowButton>
          <Show when={showStop()}>
            <IconButton
              size="sm"
              icon="i-mdi-stop-circle-outline"
              label="Stop running session"
              variant="danger"
              onClick={(event) => {
                event.stopPropagation();
                props.onStop?.(props.item.session.id);
              }}
              class="shrink-0"
            />
          </Show>
          <span
            class={cn(
              'shrink-0 items-center gap-0.5',
              props.confirmingDelete ? 'flex' : 'hidden group-hover:flex group-focus-within:flex',
            )}
          >
            <IconButton
              size="sm"
              icon={props.pinned ? 'i-mdi-pin' : 'i-mdi-pin-outline'}
              label={props.pinned ? 'Unpin thread' : 'Pin thread'}
              active={props.pinned}
              onClick={() => props.onTogglePin(props.item.session.id)}
            />
            <Show when={props.item.thoughtId !== null && props.onOpenInGraph !== undefined}>
              <IconButton
                size="sm"
                icon="i-mdi-graph-outline"
                label="Open node in Graph"
                onClick={() => {
                  const tid = props.item.thoughtId;
                  if (tid !== null) {
                    props.onOpenInGraph?.(props.item.boardId, tid);
                  }
                }}
              />
            </Show>
            <IconButton
              size="sm"
              icon="i-mdi-pencil-outline"
              label="Rename thread"
              onClick={() => props.onStartRename(props.item)}
            />
            <IconButton
              size="sm"
              icon={archived() ? 'i-mdi-archive-arrow-up-outline' : 'i-mdi-archive-outline'}
              label={archived() ? 'Unarchive thread' : 'Archive thread'}
              onClick={() => {
                props.onClearDelete();
                props.onArchive(props.item.session.id, !archived());
              }}
            />
            <Show
              when={!props.confirmingDelete}
              fallback={
                <Button
                  variant="danger"
                  size="sm"
                  aria-label="Confirm delete thread"
                  onClick={() => {
                    props.onClearDelete();
                    props.onConfirmDelete(props.item.session.id);
                  }}
                  onBlur={() => props.onClearDelete()}
                  onKeyDown={(event) => {
                    if (event.key === 'Escape') {
                      event.preventDefault();
                      props.onClearDelete();
                    }
                  }}
                >
                  Confirm
                </Button>
              }
            >
              <IconButton
                size="sm"
                icon="i-mdi-trash-can-outline"
                label="Delete thread"
                onClick={() => props.onArmDelete(props.item.session.id)}
              />
            </Show>
          </span>
        </Show>
      </ContextMenuTrigger>
      <ChatThreadContextMenu
        active={props.active}
        pinned={props.pinned}
        archived={archived()}
        showStop={showStop()}
        confirmingDelete={props.confirmingDelete}
        onOpen={() => {
          props.onClearDelete();
          props.onSelect(props.item.boardId, props.item.session.id);
        }}
        onTogglePin={() => props.onTogglePin(props.item.session.id)}
        onRename={() => props.onStartRename(props.item)}
        onStop={
          props.onStop === undefined ? undefined : () => props.onStop?.(props.item.session.id)
        }
        onToggleArchive={() => {
          props.onClearDelete();
          props.onArchive(props.item.session.id, !archived());
        }}
        onDelete={() => {
          if (props.confirmingDelete) {
            props.onClearDelete();
            props.onConfirmDelete(props.item.session.id);
            return;
          }
          props.onArmDelete(props.item.session.id);
        }}
      />
    </ContextMenuRoot>
  );
}
