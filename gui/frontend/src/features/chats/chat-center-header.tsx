import { For, Show, createSignal, onCleanup, type JSX } from 'solid-js';
import { Badge } from '../../components/ui/badge';
import {
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuRoot,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from '../../components/ui/dropdown-menu';
import { Input } from '../../components/ui/input';
import { FastTip } from '../../components/ui/action-tooltip';
import { IconButton } from '../../components/ui/icon-button';
import { RowButton } from '../../components/ui/row-button';
import { Button } from '../../components/ui/button';
import { formatTokens, type ScopedThoughtSummary } from './chat-center-helpers';
import { PaneHeader } from '../../components/ui/pane-header';
import { createChatShipMenu } from './chat-ship-menu';
import { createChatWorktreeMenu } from './chat-worktree-menu';
import type { SessionDiffStat } from '../../types/canvas';

export type ChatWorkbenchTab = 'canvas' | 'diff' | 'terminal';

export interface ChatCenterHeaderProps {
  readonly compact?: boolean;
  readonly boardId?: string | null;
  readonly sessionId: string | null;
  readonly headerTitle: string;
  readonly archived?: boolean;
  readonly renaming: boolean;
  readonly renameDraft: string;
  readonly confirmDelete: boolean;
  readonly liveActive: boolean;
  readonly livePhaseLabel: string;
  readonly sending: boolean;
  readonly turnCount: number;
  readonly threadTokensEst: number;
  readonly scopedThoughtsSummary?: readonly ScopedThoughtSummary[];
  readonly parentSessionId?: string | null;
  readonly parentSessionTitle?: string | null;
  readonly onSelectParent?: () => void;
  readonly diffStat?: SessionDiffStat | null;
  readonly onOpenDiff?: () => void;
  readonly onStartRename: () => void;
  readonly onRenameDraftChange: (value: string) => void;
  readonly onCommitRename: () => void;
  readonly onCancelRename: () => void;
  readonly onClearConfirmDelete: () => void;
  readonly onArmConfirmDelete: () => void;
  readonly onDelete?: (sessionId: string) => void;
  readonly onArchive?: (sessionId: string, archived: boolean) => void;
  readonly onMoveToProject?: (sessionId: string) => void;
  readonly onCancel: () => void;
  readonly onCopyTranscript: () => void;
  readonly onRegenerateTitle: () => void;
  readonly onOpenThought?: (thoughtId: string) => void;
  /** Compact workbench shortcuts: jump to the Canvas, Diff or Terminal tabs. */
  readonly onOpenCanvas?: () => void;
  readonly onOpenWorkbenchTab?: (tab: ChatWorkbenchTab) => void;
}

/**
 * Full thread header toolbar (or compact scoped-thought strip) for ChatCenterPane.
 */
export function ChatCenterHeader(props: ChatCenterHeaderProps): JSX.Element {
  const [narrow, setNarrow] = createSignal(false);
  const observeHeader = (element: HTMLDivElement): void => {
    if (typeof ResizeObserver !== 'function') return;
    const observer = new ResizeObserver(() => setNarrow(element.clientWidth < 1040));
    observer.observe(element);
    onCleanup(() => observer.disconnect());
  };
  const openDiff = (): void => {
    if (props.onOpenDiff !== undefined) props.onOpenDiff();
    else props.onOpenWorkbenchTab?.('diff');
  };
  return (
    <>
      <Show when={props.compact !== true}>
        <PaneHeader ref={observeHeader} divider="subtle" class="gap-1 px-2">
          <span class="i-mdi-forum-outline size-4 shrink-0 text-muted" aria-hidden="true" />
          <Show
            when={props.renaming}
            fallback={
              <Show
                when={props.sessionId !== null}
                fallback={
                  <span class="inline-flex min-w-0 flex-1">
                    <span
                      aria-disabled="true"
                      class="flex min-w-0 flex-1 cursor-not-allowed items-center gap-1.5 rounded-control px-1.5 py-1 opacity-50"
                    >
                      <span class="min-w-0 flex-1 truncate text-body-strong text-fg">
                        {props.headerTitle}
                      </span>
                    </span>
                  </span>
                }
              >
                <FastTip label="Click to rename thread" triggerClass="flex min-w-0 flex-1">
                  <RowButton
                    type="button"
                    aria-label="Rename thread"
                    onClick={() => props.onStartRename()}
                    class="group/title flex min-w-0 flex-1 cursor-pointer items-center gap-1.5 rounded-control px-1.5 py-1 text-left transition-colors hover:bg-panel/70"
                  >
                    <span class="min-w-0 truncate text-body-strong text-fg">
                      {props.headerTitle}
                    </span>
                    <span
                      class="i-mdi-pencil-outline size-3 shrink-0 text-muted opacity-0 transition-opacity group-hover/title:opacity-100 group-focus-visible/title:opacity-100"
                      aria-hidden="true"
                    />
                  </RowButton>
                </FastTip>
              </Show>
            }
          >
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
                    props.onCommitRename();
                  }
                  if (event.key === 'Escape') {
                    event.preventDefault();
                    props.onCancelRename();
                  }
                }}
                onBlur={() => props.onCommitRename()}
                class="h-7 text-body"
              />
              <IconButton
                label="Save title"
                aria-label="Save thread title"
                onMouseDown={(event) => event.preventDefault()}
                onClick={() => props.onCommitRename()}
                class="flex size-6 shrink-0 cursor-pointer items-center justify-center rounded-control text-muted transition-colors hover:bg-panel hover:text-fg"
              >
                <span class="i-mdi-check size-3.5" aria-hidden="true" />
              </IconButton>
              <IconButton
                label="Cancel rename"
                aria-label="Cancel rename"
                onMouseDown={(event) => event.preventDefault()}
                onClick={() => props.onCancelRename()}
                class="flex size-6 shrink-0 cursor-pointer items-center justify-center rounded-control text-muted transition-colors hover:bg-panel hover:text-fg"
              >
                <span class="i-mdi-close size-3.5" aria-hidden="true" />
              </IconButton>
            </span>
          </Show>

          <Show when={props.liveActive}>
            <FastTip
              label={props.livePhaseLabel}
              triggerClass={
                narrow()
                  ? 'inline-flex min-w-0 max-w-20 shrink-0'
                  : 'inline-flex min-w-0 max-w-44 shrink-0'
              }
            >
              <span class="inline-flex min-w-0 items-center gap-1.5 text-meta">
                <span
                  class="size-1.5 shrink-0 animate-pulse rounded-pill bg-accent"
                  aria-hidden="true"
                />
                <span class="truncate">{props.livePhaseLabel}</span>
              </span>
            </FastTip>
          </Show>

          <Show when={props.sessionId}>
            {(sid) => {
              const context = {
                get boardId() {
                  return props.boardId ?? null;
                },
                get sessionId() {
                  return sid();
                },
              };
              const ship = createChatShipMenu(context);
              const worktree = createChatWorktreeMenu(context);
              return (
                <>
                  {ship.dialogs()}
                  <Show when={!narrow()}>
                    <Show when={(props.parentSessionId ?? '').trim() !== ''}>
                      <FastTip
                        label={(props.parentSessionTitle ?? '').trim() || 'Open parent thread'}
                        triggerClass="inline-flex shrink-0"
                      >
                        <RowButton
                          type="button"
                          onClick={() => props.onSelectParent?.()}
                          aria-label={`Back to parent thread ${(props.parentSessionTitle ?? '').trim() || ''}`.trim()}
                          class="inline-flex max-w-44 cursor-pointer items-center gap-1 rounded-pill border border-line bg-card px-2 py-0.5 text-meta text-fg transition-colors hover:border-accent"
                        >
                          <span class="i-mdi-arrow-left size-3 shrink-0" aria-hidden="true" />
                          <span class="truncate font-medium">
                            {(props.parentSessionTitle ?? '').trim() || 'Plan'}
                          </span>
                        </RowButton>
                      </FastTip>
                    </Show>
                    <Show
                      when={
                        (props.parentSessionId ?? '').trim() === '' &&
                        (props.scopedThoughtsSummary?.length ?? 0) > 0
                      }
                    >
                      <FastTip
                        label={
                          (props.scopedThoughtsSummary?.[0]?.title ?? '').trim() || 'Open on Canvas'
                        }
                        triggerClass="inline-flex shrink-0"
                      >
                        <RowButton
                          type="button"
                          onClick={() => {
                            const first = props.scopedThoughtsSummary?.[0];
                            if (first !== undefined) {
                              props.onOpenThought?.(first.id);
                            }
                          }}
                          aria-label={`Back to Canvas ${(props.scopedThoughtsSummary?.[0]?.title ?? '').trim()}`}
                          class="inline-flex max-w-44 cursor-pointer items-center gap-1 rounded-pill border border-line bg-card px-2 py-0.5 text-meta text-fg transition-colors hover:border-accent"
                        >
                          <span class="i-mdi-arrow-left size-3 shrink-0" aria-hidden="true" />
                          <span class="truncate">
                            Canvas:{' '}
                            {(props.scopedThoughtsSummary?.[0]?.title ?? '').trim() || 'card'}
                          </span>
                        </RowButton>
                      </FastTip>
                    </Show>
                  </Show>
                  <Show when={props.archived === true}>
                    <Badge variant="neutral">Archived</Badge>
                  </Show>
                  <Show
                    when={props.onOpenDiff !== undefined || props.onOpenWorkbenchTab !== undefined}
                  >
                    <Show
                      when={(props.diffStat?.additions ?? 0) + (props.diffStat?.deletions ?? 0) > 0}
                      fallback={
                        <IconButton
                          icon="i-mdi-file-compare"
                          label="Open Diff workbench"
                          onClick={openDiff}
                        />
                      }
                    >
                      <FastTip label="Open Diff workbench" triggerClass="inline-flex shrink-0">
                        <RowButton
                          type="button"
                          onClick={openDiff}
                          aria-label={`Open Diff workbench, ${props.diffStat?.additions ?? 0} additions and ${props.diffStat?.deletions ?? 0} deletions`}
                          class="inline-flex cursor-pointer items-center gap-1 rounded-pill border border-line bg-card px-2 py-0.5 text-code tabular-nums"
                        >
                          <span class="text-success">+{props.diffStat?.additions ?? 0}</span>
                          <span class="text-danger">-{props.diffStat?.deletions ?? 0}</span>
                        </RowButton>
                      </FastTip>
                    </Show>
                  </Show>
                  <Show when={!narrow()}>
                    {worktree.toolbar()}
                    {ship.toolbar()}
                    <Show when={props.onOpenCanvas !== undefined}>
                      <IconButton
                        icon="i-mdi-graph-outline"
                        label="Open Canvas"
                        aria-label="Open Canvas"
                        onClick={() => props.onOpenCanvas?.()}
                      />
                    </Show>
                    <Show when={props.onOpenWorkbenchTab !== undefined}>
                      <IconButton
                        icon="i-mdi-console"
                        label="Open Terminal workbench"
                        aria-label="Open Terminal workbench"
                        onClick={() => props.onOpenWorkbenchTab?.('terminal')}
                      />
                    </Show>
                  </Show>
                  <Show when={props.sending}>
                    <IconButton
                      label="Stop running session"
                      shortcut="Escape"
                      variant="danger"
                      icon="i-mdi-stop"
                      onClick={props.onCancel}
                    />
                  </Show>
                  <Show when={props.confirmDelete}>
                    <FastTip label="Confirm delete thread" triggerClass="inline-flex shrink-0">
                      <Button
                        variant="danger"
                        size="sm"
                        aria-label="Confirm delete thread"
                        onClick={() => {
                          props.onClearConfirmDelete();
                          props.onDelete?.(sid());
                        }}
                        onBlur={() => props.onClearConfirmDelete()}
                        onKeyDown={(event) => {
                          if (event.key === 'Escape') {
                            event.preventDefault();
                            props.onClearConfirmDelete();
                          }
                        }}
                      >
                        Confirm delete
                      </Button>
                    </FastTip>
                  </Show>
                  <DropdownMenuRoot placement="bottom-end">
                    <FastTip label="Thread actions">
                      <DropdownMenuTrigger
                        aria-label="Thread actions"
                        class="flex size-7 cursor-pointer items-center justify-center rounded-control text-muted transition-colors hover:bg-panel hover:text-fg focus:outline-none"
                      >
                        <span class="i-mdi-dots-horizontal size-4" aria-hidden="true" />
                      </DropdownMenuTrigger>
                    </FastTip>
                    <DropdownMenuContent class="min-w-44">
                      <Show when={narrow()}>
                        <Show
                          when={(props.parentSessionId ?? '').trim() !== ''}
                          fallback={
                            <Show when={props.scopedThoughtsSummary?.[0]}>
                              {(thought) => (
                                <DropdownMenuItem
                                  onSelect={() => props.onOpenThought?.(thought().id)}
                                >
                                  Back to Canvas {thought().title}
                                </DropdownMenuItem>
                              )}
                            </Show>
                          }
                        >
                          <DropdownMenuItem onSelect={() => props.onSelectParent?.()}>
                            Back to parent thread {props.parentSessionTitle}
                          </DropdownMenuItem>
                        </Show>
                        {worktree.submenu()}
                        {ship.submenu()}
                        <Show when={props.onOpenCanvas !== undefined}>
                          <DropdownMenuItem onSelect={() => props.onOpenCanvas?.()}>
                            Open Canvas
                          </DropdownMenuItem>
                        </Show>
                        <Show when={props.onOpenWorkbenchTab !== undefined}>
                          <DropdownMenuItem onSelect={() => props.onOpenWorkbenchTab?.('terminal')}>
                            Open Terminal workbench
                          </DropdownMenuItem>
                        </Show>
                        <DropdownMenuSeparator />
                      </Show>
                      <DropdownMenuItem
                        iconClass="i-mdi-pencil-outline"
                        onSelect={() => props.onStartRename()}
                      >
                        Rename thread
                      </DropdownMenuItem>
                      <DropdownMenuItem
                        iconClass="i-mdi-content-copy"
                        onSelect={() => props.onCopyTranscript()}
                      >
                        Copy transcript
                      </DropdownMenuItem>
                      <DropdownMenuItem
                        iconClass="i-mdi-sparkles"
                        onSelect={() => props.onRegenerateTitle()}
                      >
                        Regenerate title
                      </DropdownMenuItem>
                      <Show when={props.onMoveToProject !== undefined}>
                        <DropdownMenuItem
                          iconClass="i-mdi-folder-move-outline"
                          onSelect={() => props.onMoveToProject?.(sid())}
                        >
                          Move to project…
                        </DropdownMenuItem>
                      </Show>
                      <DropdownMenuItem
                        iconClass={
                          props.archived === true
                            ? 'i-mdi-archive-arrow-up-outline'
                            : 'i-mdi-archive-outline'
                        }
                        onSelect={() => props.onArchive?.(sid(), !(props.archived === true))}
                      >
                        {props.archived === true ? 'Restore thread' : 'Archive thread'}
                      </DropdownMenuItem>
                      <DropdownMenuSeparator />
                      <DropdownMenuItem
                        variant="destructive"
                        iconClass="i-mdi-trash-can-outline"
                        onSelect={() => props.onArmConfirmDelete()}
                      >
                        Delete thread
                      </DropdownMenuItem>
                    </DropdownMenuContent>
                  </DropdownMenuRoot>
                </>
              );
            }}
          </Show>
        </PaneHeader>
      </Show>
      <Show
        when={
          props.compact === true &&
          ((props.scopedThoughtsSummary?.length ?? 0) > 0 || props.sending || props.turnCount > 0)
        }
      >
        <div class="flex shrink-0 flex-wrap items-center gap-1.5 border-b border-line bg-panel/40 px-3 py-1.5 text-meta">
          <For each={props.scopedThoughtsSummary ?? []}>
            {(item) => (
              <FastTip label={item.title} triggerClass="inline-flex max-w-44">
                <RowButton
                  type="button"
                  onClick={() => props.onOpenThought?.(item.id)}
                  class="inline-flex max-w-44 cursor-pointer items-center gap-1 rounded-pill border border-line bg-card px-2 py-0.5 text-body text-fg transition-colors hover:border-accent"
                >
                  <span class="capitalize text-muted">{item.kind}:</span>
                  <span class="truncate font-medium">{item.title || item.id}</span>
                </RowButton>
              </FastTip>
            )}
          </For>
          <span class="flex-1" />
          <Show when={props.turnCount > 0}>
            <span class="text-code tabular-nums text-muted">
              {props.turnCount} {props.turnCount === 1 ? 'turn' : 'turns'} · ~
              {formatTokens(props.threadTokensEst)}
            </span>
          </Show>
          <Show when={props.sending}>
            <IconButton
              label="Stop running session (Esc)"
              aria-label="Stop running session"
              onClick={() => props.onCancel()}
              class="inline-flex h-6 cursor-pointer items-center gap-1 rounded-control border border-danger/40 bg-danger-bg px-2 text-meta font-medium text-danger"
            >
              <span class="i-mdi-stop size-3" aria-hidden="true" />
              Stop
            </IconButton>
          </Show>
        </div>
      </Show>
    </>
  );
}
