import { createSignal, For, Show, type JSX } from 'solid-js';
import { Button } from '../../components/ui/button';
import { IconButton } from '../../components/ui/icon-button';
import { Input } from '../../components/ui/input';
import type { CanvasChatQueueItem } from '../../../bindings/github.com/ur-wesley/fabrik/gui/models';
import type { ChatQueueView } from './use-chat-queue';

/** How much of a queued body a chip shows; the full text is in the edit field. */
const BODY_PREVIEW_CHARS = 80;

export interface ChatQueueChipsProps {
  readonly items: readonly CanvasChatQueueItem[];
  readonly paused: boolean;
  readonly running: boolean;
  readonly onEdit: (queueID: string, text: string) => void;
  readonly onRemove: (queueID: string) => void;
  readonly onSteer: (queueID: string) => void;
  readonly onResume: () => void;
}

/** The head of a queued body, flat, so a multi-line message stays one chip row. */
function bodyPreview(body: string): string {
  return body.replace(/\s+/gu, ' ').slice(0, BODY_PREVIEW_CHARS).trim();
}

interface QueueChipProps {
  readonly item: CanvasChatQueueItem;
  readonly onEdit: (queueID: string, text: string) => void;
  readonly onRemove: (queueID: string) => void;
  readonly onSteer: (queueID: string) => void;
}

function QueueChip(props: QueueChipProps): JSX.Element {
  const [editing, setEditing] = createSignal(false);
  const [value, setValue] = createSignal('');

  const startEdit = (): void => {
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

  return (
    <div
      role="listitem"
      class="flex items-center gap-1.5 rounded-pill border border-line bg-panel py-0.5 pl-2 pr-0.5 text-meta text-fg"
    >
      <span class="i-mdi-send-clock-outline size-3.5 shrink-0 text-muted" aria-hidden="true" />
      <Show
        when={editing()}
        fallback={<span class="min-w-0 flex-1 truncate">{bodyPreview(props.item.body)}</span>}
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
      <IconButton
        size="sm"
        icon="i-mdi-pencil-outline"
        label="Edit queued message"
        onClick={startEdit}
        class="size-6"
      />
      <IconButton
        size="sm"
        icon="i-mdi-send-clock-outline"
        label="Send now"
        onClick={() => props.onSteer(props.item.id)}
        class="size-6"
      />
      <IconButton
        size="sm"
        icon="i-mdi-close"
        label="Remove queued message"
        onClick={() => props.onRemove(props.item.id)}
        class="size-6 hover:bg-danger-bg hover:text-danger"
      />
    </div>
  );
}

/**
 * Pending messages for the open chat, shown directly above the composer: edit, drop, or send one now. While the
 * drain is paused (a turn was stopped) and nothing is running, a Resume row lets the queue continue.
 */
export function ChatQueueChips(props: ChatQueueChipsProps): JSX.Element {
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
          <For each={props.items}>
            {(item) => (
              <QueueChip
                item={item}
                onEdit={props.onEdit}
                onRemove={props.onRemove}
                onSteer={props.onSteer}
              />
            )}
          </For>
        </div>
      </div>
    </Show>
  );
}

export interface ChatQueueStripProps {
  readonly queue: ChatQueueView;
  readonly running: boolean;
}

/** Wires a session's queue view to the chips: the queue owns the mutations, the chips only render and call back. */
export function ChatQueueStrip(props: ChatQueueStripProps): JSX.Element {
  return (
    <ChatQueueChips
      items={props.queue.items()}
      paused={props.queue.paused()}
      running={props.running}
      onEdit={(queueID, text) => void props.queue.edit(queueID, text)}
      onRemove={(queueID) => void props.queue.remove(queueID)}
      onSteer={(queueID) => void props.queue.steer(queueID)}
      onResume={() => void props.queue.resume()}
    />
  );
}
