import { createSignal, For, Show, type JSX } from 'solid-js';
import { Badge } from '../../components/ui/badge';
import { Button } from '../../components/ui/button';
import { IconButton } from '../../components/ui/icon-button';
import { Input } from '../../components/ui/input';
import { Kbd } from '../../components/ui/kbd';
import type { CanvasChatQueueItem } from '../../../bindings/github.com/ur-wesley/fabrik/gui/models';
import { cn } from '../../lib/utils';
import type { ChatQueueView } from './use-chat-queue';
import {
  isSlashCommandDraft,
  parseQueuedAttachmentsCount,
  queuedMoveTargets,
  type QueuedMoveTargets,
} from './chat-queue-dispatch';

/** Rows shown before the queue stack folds behind a "Show more" toggle. */
const QUEUE_VISIBLE_ROWS = 3;

export interface ChatQueueChipsProps {
  readonly items: readonly CanvasChatQueueItem[];
  readonly paused: boolean;
  readonly running: boolean;
  readonly canSteer?: boolean;
  readonly editingQueueId?: string | null;
  readonly editBlockedReason?: string | null;
  readonly onEdit: (queueID: string, text: string) => void;
  readonly onBeginEdit?: (item: CanvasChatQueueItem) => void;
  readonly onCancelEdit?: () => void;
  readonly onReorder?: (queueID: string, beforeQueueID: string) => void;
  readonly onRemove: (queueID: string) => void;
  readonly onSteer: (queueID: string) => void;
  readonly onResume: () => void;
}

interface QueueChipProps {
  readonly item: CanvasChatQueueItem;
  readonly index: number;
  readonly move: QueuedMoveTargets;
  readonly isLatestEditable: boolean;
  readonly running: boolean;
  readonly canSteer: boolean;
  readonly isEditing: boolean;
  readonly editBlockedReason: string | null;
  readonly onEdit: (queueID: string, text: string) => void;
  readonly onBeginEdit?: (item: CanvasChatQueueItem) => void;
  readonly onCancelEdit?: () => void;
  readonly onReorder?: (queueID: string, beforeQueueID: string) => void;
  readonly onRemove: (queueID: string) => void;
  readonly onSteer: (queueID: string) => void;
}

function QueueChip(props: QueueChipProps): JSX.Element {
  const [editing, setEditing] = createSignal(false);
  const [value, setValue] = createSignal('');
  const showingInlineEditor = (): boolean => editing() && props.onBeginEdit === undefined;
  const attachmentCount = (): number => parseQueuedAttachmentsCount(props.item.attachments_json);

  const startEdit = (): void => {
    if (props.onBeginEdit !== undefined) {
      props.onBeginEdit(props.item);
      return;
    }
    setValue(props.item.body);
    setEditing(true);
  };

  const commit = (): void => {
    const next = value().trim();
    setEditing(false);
    if (next !== '' && next !== props.item.body.trim()) {
      props.onEdit(props.item.id, next);
    }
  };

  const handleKeyDown = (event: KeyboardEvent): void => {
    if (event.key === 'Enter') {
      event.preventDefault();
      commit();
      return;
    }
    if (event.key === 'Escape') {
      event.preventDefault();
      setEditing(false);
    }
  };

  const steerIcon = (): string =>
    props.running && props.canSteer && !isSlashCommandDraft(props.item.body)
      ? 'i-mdi-subdirectory-arrow-right'
      : 'i-mdi-arrow-up';

  const steerLabel = (): string => {
    if (!props.running) {
      return 'Send now';
    }
    if (isSlashCommandDraft(props.item.body)) {
      return 'Move to front & run next';
    }
    return props.canSteer ? 'Steer into current turn' : 'Interrupt & send now';
  };

  return (
    <div
      role="listitem"
      class={cn(
        'flex items-start gap-2 rounded-card border border-dashed px-2.5 py-1.5 text-meta',
        props.isEditing
          ? 'border-accent-border bg-accent/6 text-fg'
          : 'border-line bg-panel/60 text-fg',
      )}
    >
      <span
        aria-hidden="true"
        class={cn(
          'mt-0.5 size-3.5 shrink-0 text-muted',
          props.item.source === 'continuation' ? 'i-mdi-autorenew' : 'i-mdi-clock-outline',
        )}
      />
      <div class="min-w-0 flex-1">
        <Show
          when={showingInlineEditor()}
          fallback={
            <>
              <p class="line-clamp-2 whitespace-pre-wrap break-words text-meta text-fg">
                {props.item.body}
              </p>
              <Show when={props.item.source === 'continuation' || attachmentCount() > 0}>
                <div class="mt-1 flex flex-wrap items-center gap-1">
                  <Show when={props.item.source === 'continuation'}>
                    <Badge variant="info">Auto-continue</Badge>
                  </Show>
                  <Show when={attachmentCount() > 0}>
                    <Badge variant="neutral">
                      {attachmentCount() === 1
                        ? '1 attachment'
                        : `${attachmentCount()} attachments`}
                    </Badge>
                  </Show>
                </div>
              </Show>
            </>
          }
        >
          <Input
            size="sm"
            aria-label="Queued message text"
            class="min-w-0 flex-1"
            value={value()}
            ref={(el) => el.focus()}
            onInput={(event) => setValue(event.currentTarget.value)}
            onKeyDown={handleKeyDown}
          />
        </Show>
      </div>
      <div class="flex shrink-0 items-center gap-0.5">
        <Show
          when={props.isEditing}
          fallback={
            <>
              <Show when={props.move.canReorder && props.onReorder !== undefined}>
                <IconButton
                  size="sm"
                  icon="i-mdi-chevron-up"
                  label="Move queued message up"
                  disabled={props.move.moveUpBeforeId === undefined}
                  onClick={() => {
                    if (props.move.moveUpBeforeId !== undefined) {
                      props.onReorder?.(props.item.id, props.move.moveUpBeforeId);
                    }
                  }}
                  class="size-6"
                />
                <IconButton
                  size="sm"
                  icon="i-mdi-chevron-down"
                  label="Move queued message down"
                  disabled={
                    props.move.moveDownBeforeId === undefined ||
                    props.move.moveDownBeforeId === null
                  }
                  onClick={() => {
                    if (
                      props.move.moveDownBeforeId !== undefined &&
                      props.move.moveDownBeforeId !== null
                    ) {
                      props.onReorder?.(props.item.id, props.move.moveDownBeforeId);
                    }
                  }}
                  class="size-6"
                />
              </Show>
              <Show when={props.item.source === 'user'}>
                <IconButton
                  size="sm"
                  icon="i-mdi-pencil-outline"
                  label={props.editBlockedReason ?? 'Edit queued message'}
                  aria-label="Edit queued message"
                  shortcut={props.isLatestEditable ? 'Alt+ArrowUp' : undefined}
                  disabled={props.editBlockedReason != null}
                  onClick={startEdit}
                  class="size-6"
                />
              </Show>
              <IconButton
                size="sm"
                icon={steerIcon()}
                label={steerLabel()}
                aria-label="Send now"
                shortcut={props.index === 0 ? 'Mod+Shift+Enter' : undefined}
                onClick={() => props.onSteer(props.item.id)}
                class="size-6"
              />
              <Show when={props.index === 0}>
                <Kbd combo="Mod+Shift+Enter" variant="inline" class="hidden sm:inline-flex" />
              </Show>
              <IconButton
                size="sm"
                icon="i-mdi-close"
                label="Remove queued message"
                onClick={() => props.onRemove(props.item.id)}
                class="size-6 hover:bg-danger-bg hover:text-danger"
              />
            </>
          }
        >
          <span class="px-1 text-meta text-accent-text">Editing in composer</span>
          <Button size="sm" variant="ghost" onClick={() => props.onCancelEdit?.()}>
            Cancel
          </Button>
        </Show>
      </div>
    </div>
  );
}

/**
 * Pending messages for the open chat, shown directly above the composer: edit, reorder, drop, or send one now. While
 * the drain is paused (a turn was stopped) and nothing is running, a Resume row lets the queue continue.
 */
export function ChatQueueChips(props: ChatQueueChipsProps): JSX.Element {
  const [showAll, setShowAll] = createSignal(false);
  const visibleItems = (): readonly CanvasChatQueueItem[] =>
    showAll() ? props.items : props.items.slice(0, QUEUE_VISIBLE_ROWS);
  const hiddenCount = (): number => Math.max(0, props.items.length - QUEUE_VISIBLE_ROWS);
  const latestEditableId = (): string | null => {
    for (let index = props.items.length - 1; index >= 0; index -= 1) {
      const entry = props.items[index];
      if (entry?.source === 'user') {
        return entry.id;
      }
    }
    return null;
  };

  return (
    <Show when={props.items.length > 0}>
      <div class="pointer-events-auto mx-auto w-full max-w-3xl px-4 pb-1">
        <Show when={props.paused && !props.running}>
          <div class="mb-1 flex items-center gap-2 px-1">
            <span class="text-meta text-muted">{props.items.length} queued</span>
            <Button size="sm" variant="ghost" onClick={() => props.onResume()}>
              Resume
            </Button>
          </div>
        </Show>
        <div role="list" aria-label="Queued messages" class="flex flex-col gap-1">
          <For each={visibleItems()}>
            {(item, index) => (
              <QueueChip
                item={item}
                index={index()}
                move={queuedMoveTargets(props.items, index())}
                isLatestEditable={latestEditableId() === item.id}
                running={props.running}
                canSteer={props.canSteer === true}
                isEditing={props.editingQueueId === item.id}
                editBlockedReason={props.editBlockedReason ?? null}
                onEdit={props.onEdit}
                onBeginEdit={props.onBeginEdit}
                onCancelEdit={props.onCancelEdit}
                onReorder={props.onReorder}
                onRemove={props.onRemove}
                onSteer={props.onSteer}
              />
            )}
          </For>
        </div>
        <Show when={props.items.length > QUEUE_VISIBLE_ROWS}>
          <div class="mt-1 flex justify-center">
            <Button size="sm" variant="ghost" onClick={() => setShowAll((v) => !v)}>
              {showAll() ? 'Show fewer' : `Show ${hiddenCount()} more queued`}
            </Button>
          </div>
        </Show>
      </div>
    </Show>
  );
}

export interface ChatQueueStripProps {
  readonly queue: ChatQueueView;
  readonly running: boolean;
  readonly editingQueueId?: string | null;
  readonly editBlockedReason?: string | null;
  readonly onBeginEdit?: (item: CanvasChatQueueItem) => void;
  readonly onCancelEdit?: () => void;
}

/** Wires a session's queue view to the chips: the queue owns the mutations, the chips only render and call back. */
export function ChatQueueStrip(props: ChatQueueStripProps): JSX.Element {
  return (
    <ChatQueueChips
      items={props.queue.items()}
      paused={props.queue.paused()}
      running={props.running}
      canSteer={props.queue.canSteer()}
      editingQueueId={props.editingQueueId}
      editBlockedReason={props.editBlockedReason}
      onEdit={(queueID, text) => void props.queue.edit(queueID, text)}
      onBeginEdit={props.onBeginEdit}
      onCancelEdit={props.onCancelEdit}
      onReorder={(queueID, beforeQueueID) => void props.queue.reorder(queueID, beforeQueueID)}
      onRemove={(queueID) => void props.queue.remove(queueID)}
      onSteer={(queueID) => void props.queue.steer(queueID)}
      onResume={() => void props.queue.resume()}
    />
  );
}
