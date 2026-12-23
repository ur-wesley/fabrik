import { Show, type JSX } from 'solid-js';
import { Badge } from '../../components/ui/badge';
import { Button } from '../../components/ui/button';
import { ContextMenuRoot, ContextMenuTrigger } from '../../components/ui/context-menu';
import { IconButton } from '../../components/ui/icon-button';
import { Input } from '../../components/ui/input';
import { RowButton } from '../../components/ui/row-button';
import { StatusDot } from '../../components/ui/status-dot';
import { FastTip, TruncateTip } from '../../components/ui/action-tooltip';
import { cn } from '../../lib/utils';
import { useNotificationCenter } from '../../stores/notification-center-store';
import type { SessionDiffStat } from '../../types/canvas';
import { sessionWorktreeBranch } from '../../types/canvas';
import type { ChatActivityState } from './chat-activity';
import { chatActivityFor, chatActivityLabel } from './chat-activity';
import { ChatActivityMark } from './chat-activity-mark';
import { ChatThreadContextMenu } from './chat-thread-context-menu';
import {
  activeTimeForSession,
  buildStatusLabel,
  chatSessionTitle,
  formatChatTime,
  formatDiffStat,
  formatRelativeChatTime,
  isChatArchived,
  sessionBuildStatus,
  sessionThreadKind,
  shortBranchName,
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
  readonly diffStat?: SessionDiffStat | null;
  /** 0 = root, 1 = child, 2+ = nested subagent (visual indent caps at 2). */
  readonly nestDepth?: number;
  readonly isSubagent?: boolean;
  readonly childCount?: number;
  readonly childrenExpanded?: boolean;
  readonly onToggleChildren?: (sessionId: string) => void;
  readonly onArmHover: (row: HTMLLIElement, sessionId: string) => void;
  readonly onDismissHover: () => void;
  readonly onSelect: (boardId: string, sessionId: string) => void;
  readonly onOpenInGraph?: (boardId: string, thoughtId: string) => void;
  readonly onStop?: (sessionId: string) => void;
  readonly onMoveToProject?: (sessionId: string) => void;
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
  const buildStatus = (): string => sessionBuildStatus(props.item.session);
  const buildLabel = (): string | null => buildStatusLabel(buildStatus());
  const threadKind = (): string => sessionThreadKind(props.item.session);
  const roleBadge = (): {
    readonly label: string;
    readonly variant: 'purple' | 'info' | 'success';
  } | null => {
    const kind = threadKind();
    if (kind === 'discuss') {
      return { label: 'Discuss', variant: 'purple' };
    }
    if (kind === 'architect' || kind === 'plan') {
      return { label: 'Plan', variant: 'info' };
    }
    if (kind === 'build') {
      return { label: 'Build', variant: 'success' };
    }
    if (kind === 'verify') {
      return { label: 'Verify', variant: 'success' };
    }
    return null;
  };
  const branch = (): string => sessionWorktreeBranch(props.item.session).trim();
  const diffAdd = (): number => props.diffStat?.additions ?? 0;
  const diffDel = (): number => props.diffStat?.deletions ?? 0;
  const hasDiff = (): boolean => diffAdd() > 0 || diffDel() > 0;
  const showMeta = (): boolean => branch() !== '' || hasDiff() || buildLabel() !== null;
  const buildLabelTone = (): string => {
    if (failedState()) {
      return 'text-danger';
    }
    if (needsInput()) {
      return 'text-warning';
    }
    return 'text-success';
  };
  const needsInput = (): boolean =>
    status() === 'input' ||
    buildStatus() === 'needs_input' ||
    unreadAttention() === 'inputRequired';
  const failedState = (): boolean =>
    status() === 'failed' || buildStatus() === 'failed' || buildStatus() === 'error';
  const reviewState = (): boolean =>
    status() === 'idle' &&
    (buildStatus() === 'review' ||
      buildStatus() === 'ready' ||
      buildStatus() === 'done' ||
      buildStatus() === 'success' ||
      buildStatus() === 'verified' ||
      buildStatus() === 'shipped');
  const nestDepth = (): number => props.nestDepth ?? 0;
  const isSubagent = (): boolean => props.isSubagent === true;
  const childCount = (): number => props.childCount ?? 0;
  const childrenExpanded = (): boolean => props.childrenExpanded !== false;
  const hasNestedChildren = (): boolean => childCount() > 0;
  const toggleChildren = (event: MouseEvent): void => {
    event.stopPropagation();
    props.onToggleChildren?.(props.item.session.id);
  };
  const childrenToggleLabel = (): string => {
    const count = childCount();
    const threads = count === 1 ? 'thread' : 'threads';
    return childrenExpanded()
      ? `Collapse ${count} subagent ${threads}`
      : `Expand ${count} subagent ${threads}`;
  };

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
          'group relative flex min-h-row w-full min-w-0 items-center gap-1.5 rounded-card px-2.5 py-1 transition-fast',
          nestDepth() === 1 && 'ml-3 w-auto border-l border-line pl-2',
          nestDepth() > 1 && 'ml-6 w-auto border-l border-line pl-2',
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
          <Show when={status() === 'idle' && (needsInput() || failedState() || reviewState())}>
            <span class="flex shrink-0 items-center" aria-hidden="true">
              <Show when={needsInput()}>
                <StatusDot tone="warning" />
              </Show>
              <Show when={!needsInput() && failedState()}>
                <StatusDot tone="danger" />
              </Show>
              <Show when={!needsInput() && !failedState() && reviewState()}>
                <StatusDot tone="success" />
              </Show>
            </span>
          </Show>
          <Show when={hasNestedChildren()}>
            {/* guard-allow raw-button: compact tree twisty combines a chevron and child count that IconButton's fixed square cannot fit */}
            <button
              type="button"
              aria-expanded={childrenExpanded()}
              aria-label={childrenToggleLabel()}
              class="inline-flex h-control-sm shrink-0 items-center gap-0.5 rounded-control px-1 text-code text-muted transition-fast hover:bg-fg/8 hover:text-fg"
              onClick={toggleChildren}
            >
              <span
                class={
                  childrenExpanded()
                    ? 'i-mdi-chevron-down size-3.5 shrink-0'
                    : 'i-mdi-chevron-right size-3.5 shrink-0'
                }
                aria-hidden="true"
              />
              <span class="tabular-nums">{childCount()}</span>
            </button>
          </Show>
          <RowButton
            aria-current={props.active ? 'true' : undefined}
            aria-label={`${chatSessionTitle(props.item)}${statusSuffix()}`}
            onClick={() => {
              props.onClearDelete();
              props.onSelect(props.item.boardId, props.item.session.id);
            }}
            class="min-w-0 flex-1 flex-col items-stretch gap-0.5 text-left hover:bg-transparent"
          >
            <span class="flex min-w-0 items-center gap-2">
              <Show when={nestDepth() > 0}>
                <span
                  class="i-mdi-subdirectory-arrow-right size-3 shrink-0 text-muted"
                  aria-hidden="true"
                />
              </Show>
              <TruncateTip
                title={`${chatSessionTitle(props.item)}${statusSuffix()}`}
                triggerClass="block min-w-0 flex-1 truncate text-left text-body-strong text-fg"
              >
                {`${chatSessionTitle(props.item)}${statusSuffix()}`}
              </TruncateTip>
              <Show when={isSubagent()}>
                <Badge variant="purple" class="shrink-0">
                  Subagent
                </Badge>
              </Show>
              <Show when={roleBadge() !== null}>
                <Badge variant={roleBadge()?.variant ?? 'neutral'} class="shrink-0">
                  {roleBadge()?.label ?? ''}
                </Badge>
              </Show>
              <Show when={props.item.thoughtKind === 'discuss' && roleBadge() === null}>
                <Badge variant="purple" class="shrink-0">
                  discuss
                </Badge>
              </Show>
              <Show
                when={
                  props.item.thoughtKind === 'thread' &&
                  props.item.thoughtId !== null &&
                  roleBadge() === null
                }
              >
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
            </span>
            <Show when={showMeta()}>
              <span class="flex min-w-0 flex-wrap items-center gap-x-1.5 gap-y-0.5 text-meta">
                <Show when={branch() !== ''}>
                  <span class="inline-flex min-w-0 max-w-36 items-center gap-1 text-muted">
                    <span class="i-mdi-source-branch size-3 shrink-0" aria-hidden="true" />
                    <span class="truncate">{shortBranchName(branch())}</span>
                  </span>
                </Show>
                <Show when={hasDiff()}>
                  <span class="inline-flex shrink-0 items-center gap-1 text-code tabular-nums">
                    <span class="text-success">+{diffAdd()}</span>
                    <span class="text-danger">-{diffDel()}</span>
                    <span class="sr-only">{formatDiffStat(diffAdd(), diffDel())}</span>
                  </span>
                </Show>
                <Show when={buildLabel() !== null}>
                  <span class={cn('shrink-0 truncate', buildLabelTone())}>{buildLabel()}</span>
                </Show>
              </span>
            </Show>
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
        onMoveToProject={
          props.onMoveToProject === undefined
            ? undefined
            : () => props.onMoveToProject?.(props.item.session.id)
        }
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
