import { For, Show, createMemo, createSignal, splitProps, type JSX } from 'solid-js';
import { Badge } from '../../../components/ui/badge';
import { Input } from '../../../components/ui/input';
import { SectionLabel } from '../../../components/ui/section-label';
import { IconButton } from '../../../components/ui/icon-button';
import { RowButton } from '../../../components/ui/row-button';
import { cn } from '../../../lib/utils';
import type { CanvasThought } from '../../../types/canvas';
import { TruncateTip, TruncateTooltip } from '../../../components/ui/action-tooltip';
import { thoughtKindIcon } from '../chats-types';
import { EmptyState } from '../../../components/ui/empty-state';

export interface ChatContextScopeProps {
  readonly scopedThoughts: readonly CanvasThought[];
  readonly allThoughts: readonly CanvasThought[];
  readonly constraints: readonly CanvasThought[];
  readonly canEditScope: boolean;
  readonly onUpdateScope: (nextIds: readonly string[]) => void;
  readonly onOpenThought: (thoughtId: string) => void;
}

export function ChatContextScope(props: ChatContextScopeProps): JSX.Element {
  const [local] = splitProps(props, [
    'scopedThoughts',
    'allThoughts',
    'constraints',
    'canEditScope',
    'onUpdateScope',
    'onOpenThought',
  ]);

  const [picking, setPicking] = createSignal(false);
  const [query, setQuery] = createSignal('');

  const scopedSet = createMemo(() => new Set(local.scopedThoughts.map((t) => t.id)));

  const candidateThoughts = createMemo(() => {
    const q = query().trim().toLowerCase();
    return local.allThoughts
      .filter((t) => !scopedSet().has(t.id) && (t.archived_at ?? '') === '')
      .filter((t) => {
        if (q === '') {
          return true;
        }
        return (
          t.title.toLowerCase().includes(q) ||
          t.kind.toLowerCase().includes(q) ||
          t.id.toLowerCase().includes(q)
        );
      })
      .slice(0, 8);
  });

  const addThought = (thoughtId: string): void => {
    const next = [...local.scopedThoughts.map((t) => t.id), thoughtId];
    local.onUpdateScope(next);
    setPicking(false);
    setQuery('');
  };

  const removeThought = (thoughtId: string): void => {
    const next = local.scopedThoughts.map((t) => t.id).filter((id) => id !== thoughtId);
    local.onUpdateScope(next);
  };

  return (
    <>
      <section aria-label="Scoped thoughts" class="flex flex-col gap-1">
        <div class="flex items-center justify-between gap-1">
          <SectionLabel as="h4">Scoped nodes · {local.scopedThoughts.length}</SectionLabel>
          <Show when={local.canEditScope}>
            <IconButton
              label={picking() ? 'Close node picker' : 'Link Canvas node to scope'}
              aria-label={picking() ? 'Close node picker' : 'Link Canvas node to scope'}
              onClick={() => setPicking((prev) => !prev)}
              class="inline-flex size-6 cursor-pointer items-center justify-center rounded-control text-muted hover:bg-panel hover:text-fg"
            >
              <span
                class={cn('size-3.5', picking() ? 'i-mdi-close' : 'i-mdi-plus')}
                aria-hidden="true"
              />
            </IconButton>
          </Show>
        </div>

        <Show when={picking()}>
          <div class="flex flex-col gap-1 rounded-card border border-card-line bg-card p-2">
            <Input
              type="text"
              value={query()}
              onInput={(e) => setQuery(e.currentTarget.value)}
              placeholder="Filter board nodes…"
              aria-label="Filter board nodes"
              class="h-7 text-meta"
            />
            <Show
              when={candidateThoughts().length > 0}
              fallback={<EmptyState variant="compact" title="No matching unlinked nodes" />}
            >
              <ul class="flex max-h-36 flex-col gap-0.5 overflow-y-auto">
                <For each={candidateThoughts()}>
                  {(cand) => (
                    <li>
                      <RowButton
                        type="button"
                        onClick={() => addThought(cand.id)}
                        class="flex w-full cursor-pointer items-center gap-1.5 rounded-control px-1.5 py-1 text-left text-body text-fg hover:bg-panel"
                      >
                        <span
                          class={cn(thoughtKindIcon(cand.kind), 'size-3.5 shrink-0 text-muted')}
                          aria-hidden="true"
                        />
                        <span class="min-w-0 flex-1 truncate">{cand.title || cand.id}</span>
                        <span class="shrink-0 text-code text-muted">{cand.kind}</span>
                      </RowButton>
                    </li>
                  )}
                </For>
              </ul>
            </Show>
          </div>
        </Show>

        <Show
          when={local.scopedThoughts.length > 0}
          fallback={<p class="px-1 text-meta">Board-wide thread (no specific nodes scoped).</p>}
        >
          <ul class="flex flex-col gap-1.5">
            <For each={local.scopedThoughts}>
              {(node) => (
                <li class="rounded-card border border-card-line bg-card px-2.5 py-2">
                  <div class="flex items-start gap-1.5">
                    <span
                      class={cn(thoughtKindIcon(node.kind), 'mt-0.5 size-4 shrink-0 text-muted')}
                      aria-hidden="true"
                    />
                    <RowButton
                      type="button"
                      onClick={() => local.onOpenThought(node.id)}
                      class="min-w-0 flex-1 cursor-pointer text-left text-meta font-medium text-fg hover:text-accent-fg hover:underline"
                    >
                      <TruncateTip title={node.title || node.id} triggerClass="block truncate">
                        {node.title || node.id}
                      </TruncateTip>
                    </RowButton>
                    <Show when={local.canEditScope}>
                      <IconButton
                        label="Remove from scope"
                        aria-label={`Remove ${node.title || node.id} from scope`}
                        onClick={() => removeThought(node.id)}
                        class="flex size-5 shrink-0 cursor-pointer items-center justify-center rounded-control text-muted transition-colors hover:bg-panel hover:text-danger"
                      >
                        <span class="i-mdi-close size-3" aria-hidden="true" />
                      </IconButton>
                    </Show>
                  </div>
                  <p class="mt-1 flex flex-wrap items-center gap-1 text-meta">
                    <Badge variant="neutral">{node.kind}</Badge>
                    <span class="font-mono">{node.id}</span>
                  </p>
                  <Show when={node.body.trim() !== ''}>
                    <p class="mt-1 line-clamp-3 text-meta">{node.body}</p>
                  </Show>
                </li>
              )}
            </For>
          </ul>
        </Show>
      </section>

      <section aria-label="Active constraints" class="flex flex-col gap-1">
        <SectionLabel as="h4">Constraints · {local.constraints.length}</SectionLabel>
        <Show
          when={local.constraints.length > 0}
          fallback={<EmptyState variant="compact" title="No active constraints on this branch" />}
        >
          <ul class="flex flex-col gap-1">
            <For each={local.constraints}>
              {(entry) => (
                <li class="rounded-card border border-card-line bg-card px-2.5 py-1.5">
                  <p class="flex items-center gap-1.5 text-meta font-medium text-fg">
                    <span
                      class="i-mdi-shield-lock-outline size-3.5 shrink-0 text-muted"
                      aria-hidden="true"
                    />
                    <TruncateTooltip
                      title={entry.title}
                      triggerClass="min-w-0 flex-1 truncate text-left"
                    >
                      <RowButton
                        type="button"
                        onClick={() => local.onOpenThought(entry.id)}
                        class="min-w-0 w-full flex-1 cursor-pointer truncate text-left hover:text-accent-fg hover:underline"
                      >
                        {entry.title}
                      </RowButton>
                    </TruncateTooltip>
                  </p>
                  <Show when={entry.body.trim() !== ''}>
                    <p class="mt-0.5 line-clamp-2 text-meta">{entry.body}</p>
                  </Show>
                </li>
              )}
            </For>
          </ul>
        </Show>
      </section>
    </>
  );
}
