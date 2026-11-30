import { For, type JSX, Show, createMemo, onCleanup, splitProps } from 'solid-js';
import { Button } from '../../components/ui/button';
import { IconButton } from '../../components/ui/icon-button';
import { Input } from '../../components/ui/input';
import { stringArraysEqual, type TicketListItem } from './ticket-templates';

const QUICK_CRITERIA_CHIPS: readonly string[] = [
  'Tests & lint pass',
  'Reproducer test passes',
  'Docs updated',
];

export interface TicketAcceptanceListProps {
  readonly items: readonly TicketListItem[];
  readonly onChangeItem: (id: string, text: string) => void;
  readonly onAddItem: (text?: string, afterId?: string) => string;
  readonly onRemoveItem: (id: string) => void;
  readonly disabled?: boolean;
}

export function TicketAcceptanceList(props: TicketAcceptanceListProps): JSX.Element {
  const [local] = splitProps(props, [
    'items',
    'onChangeItem',
    'onAddItem',
    'onRemoveItem',
    'disabled',
  ]);

  const inputRefs = new Map<string, HTMLInputElement>();

  const itemIds = createMemo(() => local.items.map((item) => item.id), undefined, {
    equals: stringArraysEqual,
  });

  const filledCount = createMemo(
    () => local.items.filter((item) => item.text.trim() !== '').length,
  );

  const availablePresets = createMemo(() => {
    const existing = new Set(local.items.map((i) => i.text.trim().toLowerCase()));
    return QUICK_CRITERIA_CHIPS.filter((chip) => !existing.has(chip.toLowerCase()));
  });

  const focusItemById = (itemId: string | undefined): void => {
    if (itemId === undefined) {
      return;
    }
    queueMicrotask(() => {
      inputRefs.get(itemId)?.focus();
    });
  };

  return (
    <div class="space-y-2 border-t border-line pt-3">
      <div class="flex items-center justify-between gap-2">
        <div class="flex items-center gap-1.5 text-body-strong text-pop-fg">
          <span class="i-mdi-checkbox-marked-outline size-3.5 text-muted" aria-hidden="true" />
          <span>Acceptance Criteria</span>
          <Show when={filledCount() > 0}>
            <span class="text-code text-muted">({filledCount()})</span>
          </Show>
        </div>
        <span class="text-meta text-muted">Enter adds next item</span>
      </div>

      <div class="space-y-1.5">
        <For each={itemIds()}>
          {(itemId, idx) => {
            const item = createMemo(() => local.items.find((i) => i.id === itemId));
            onCleanup(() => {
              inputRefs.delete(itemId);
            });
            return (
              <div class="flex items-center gap-1.5">
                <span
                  class="i-mdi-checkbox-blank-outline size-4 shrink-0 text-muted"
                  aria-hidden="true"
                />
                <Input
                  ref={(el) => {
                    inputRefs.set(itemId, el);
                  }}
                  id={idx() === 0 ? 'create-issue-acceptance' : undefined}
                  aria-label={`Acceptance criterion ${idx() + 1}`}
                  disabled={local.disabled}
                  placeholder="Add a verifiable done condition…"
                  value={item()?.text ?? ''}
                  onInput={(e) => local.onChangeItem(itemId, e.currentTarget.value)}
                  onKeyDown={(e) => {
                    const currentText = item()?.text ?? '';
                    if (e.key === 'Enter' && !e.ctrlKey && !e.metaKey) {
                      e.preventDefault();
                      const newId = local.onAddItem('', itemId);
                      focusItemById(newId);
                    } else if (
                      e.key === 'Backspace' &&
                      currentText === '' &&
                      local.items.length > 1
                    ) {
                      e.preventDefault();
                      const prevId = local.items[Math.max(0, idx() - 1)]?.id;
                      local.onRemoveItem(itemId);
                      focusItemById(prevId);
                    }
                  }}
                  class="h-8 flex-1 text-body"
                />
                <Show when={local.items.length > 1 || (item()?.text.trim() ?? '') !== ''}>
                  <IconButton
                    icon="i-mdi-close"
                    label={`Remove criterion ${idx() + 1}`}
                    variant="ghost"
                    size="md"
                    disabled={local.disabled}
                    onClick={() => local.onRemoveItem(itemId)}
                    class="shrink-0 hover:text-danger"
                  />
                </Show>
              </div>
            );
          }}
        </For>
      </div>

      <div class="flex flex-wrap items-center gap-1.5 pt-0.5">
        <Button
          type="button"
          variant="ghost"
          size="sm"
          disabled={local.disabled}
          onClick={() => {
            const newId = local.onAddItem('');
            focusItemById(newId);
          }}
          class="h-6 px-2 text-meta text-muted hover:text-fg"
        >
          <span class="i-mdi-plus size-3.5" aria-hidden="true" />
          <span>Add criterion</span>
        </Button>
        <For each={availablePresets()}>
          {(chip) => (
            <Button
              type="button"
              variant="outline"
              size="sm"
              disabled={local.disabled}
              onClick={() => local.onAddItem(chip)}
              class="h-6 px-2 text-meta text-muted hover:text-fg"
            >
              <span class="i-mdi-plus size-3" aria-hidden="true" />
              <span>{chip}</span>
            </Button>
          )}
        </For>
      </div>
    </div>
  );
}
