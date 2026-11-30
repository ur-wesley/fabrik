import { For, type JSX, Show, createMemo, createSignal, splitProps } from 'solid-js';
import { Badge } from '../../components/ui/badge';
import { Button } from '../../components/ui/button';
import { IconButton } from '../../components/ui/icon-button';
import { Input } from '../../components/ui/input';

export interface TicketLabelsInputProps {
  readonly id?: string;
  readonly labels: readonly string[];
  readonly suggestions: readonly string[];
  readonly onChange: (next: readonly string[]) => void;
  readonly disabled?: boolean;
}

export function TicketLabelsInput(props: TicketLabelsInputProps): JSX.Element {
  const [local] = splitProps(props, ['id', 'labels', 'suggestions', 'onChange', 'disabled']);
  const [draft, setDraft] = createSignal('');

  const addLabel = (raw: string): void => {
    const clean = raw.trim().toLowerCase();
    if (clean === '') {
      return;
    }
    if (!local.labels.includes(clean)) {
      local.onChange([...local.labels, clean]);
    }
  };

  const commitDraft = (): void => {
    const parts = draft().split(',');
    let next = [...local.labels];
    for (const part of parts) {
      const clean = part.trim().toLowerCase();
      if (clean !== '' && !next.includes(clean)) {
        next = [...next, clean];
      }
    }
    if (next.length !== local.labels.length) {
      local.onChange(next);
    }
    setDraft('');
  };

  const removeLabel = (target: string): void => {
    local.onChange(local.labels.filter((l) => l !== target));
  };

  const filteredSuggestions = createMemo(() => {
    const q = draft().trim().toLowerCase();
    return local.suggestions
      .filter((s) => !local.labels.includes(s) && (q === '' || s.includes(q)))
      .slice(0, 6);
  });

  return (
    <div class="space-y-1.5">
      <div class="flex min-h-8 flex-wrap items-center gap-1.5 rounded-card border border-field-line bg-field px-2 py-1 transition-fast hover:border-fg/22 focus-within:border-accent focus-within:ring-2 focus-within:ring-accent/45">
        <For each={local.labels}>
          {(lbl) => (
            <Badge variant="neutral" class="gap-0.5 pr-0.5 text-fg">
              <span>{lbl}</span>
              <IconButton
                icon="i-mdi-close"
                label={`Remove label ${lbl}`}
                tooltip={false}
                variant="ghost"
                size="sm"
                disabled={local.disabled}
                onClick={() => removeLabel(lbl)}
                class="size-4 hover:text-danger"
              />
            </Badge>
          )}
        </For>
        <Input
          id={local.id}
          disabled={local.disabled}
          placeholder={local.labels.length === 0 ? 'auth, backend, ui…' : 'Add label…'}
          value={draft()}
          onInput={(e) => {
            const val = e.currentTarget.value;
            if (val.includes(',')) {
              const parts = val.split(',');
              const trailing = parts.pop() ?? '';
              for (const part of parts) {
                addLabel(part);
              }
              setDraft(trailing);
              return;
            }
            setDraft(val);
          }}
          onKeyDown={(e) => {
            if ((e.ctrlKey || e.metaKey) && e.key === 'Enter') {
              if (draft().trim() !== '') {
                commitDraft();
              }
            } else if (e.key === 'Enter') {
              if (draft().trim() !== '') {
                e.preventDefault();
                e.stopPropagation();
                commitDraft();
              }
            } else if (e.key === 'Backspace' && draft() === '' && local.labels.length > 0) {
              const last = local.labels.at(-1);
              if (last !== undefined) {
                removeLabel(last);
              }
            }
          }}
          onBlur={() => {
            if (draft().trim() !== '') {
              commitDraft();
            }
          }}
          class="h-6 min-w-24 flex-1 border-0 bg-transparent px-1 py-0 text-body focus-visible:ring-0"
        />
      </div>

      <Show when={filteredSuggestions().length > 0}>
        <div class="flex flex-wrap items-center gap-1">
          <span class="text-meta text-muted">Suggested:</span>
          <For each={filteredSuggestions()}>
            {(suggestion) => (
              <Button
                type="button"
                variant="outline"
                size="sm"
                disabled={local.disabled}
                onClick={() => addLabel(suggestion)}
                class="h-6 gap-0.5 px-2 text-meta text-muted hover:border-accent hover:text-fg"
              >
                <span class="i-mdi-plus size-3" aria-hidden="true" />
                <span>{suggestion}</span>
              </Button>
            )}
          </For>
        </div>
      </Show>
    </div>
  );
}
