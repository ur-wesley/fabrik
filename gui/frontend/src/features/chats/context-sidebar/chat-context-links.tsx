import { For, Show, createEffect, createMemo, createSignal, splitProps, type JSX } from 'solid-js';
import { EntityChip } from '../../../components/entity-links';
import { Badge } from '../../../components/ui/badge';
import { SectionLabel } from '../../../components/ui/section-label';
import { api } from '../../../lib/api';
import type { CanvasThought } from '../../../types/canvas';
import type { Observation } from '../../../types/memory';
import { EmptyState } from '../../../components/ui/empty-state';

export interface ChatContextLinksProps {
  readonly scopedThoughts: readonly CanvasThought[];
  readonly seedQuery: string;
  readonly repoPath: string | null;
}

export function ChatContextLinks(props: ChatContextLinksProps): JSX.Element {
  const [local] = splitProps(props, ['scopedThoughts', 'seedQuery', 'repoPath']);
  const [memories, setMemories] = createSignal<readonly Observation[]>([]);

  const issueIds = createMemo<readonly string[]>(() => {
    const seen = new Set<string>();
    const out: string[] = [];
    for (const t of local.scopedThoughts) {
      const id = (t.issue_id ?? '').trim();
      if (id !== '' && !seen.has(id)) {
        seen.add(id);
        out.push(id);
      }
    }
    return out;
  });

  let searchSeq = 0;
  createEffect(() => {
    const q = local.seedQuery.trim();
    const repo = (local.repoPath ?? '').trim();
    if (q === '' || q === 'Untitled thread' || repo === '') {
      setMemories([]);
      return;
    }
    const seq = ++searchSeq;
    void api.searchMemory(repo, q, { limit: 5, offset: 0 }).then((res) => {
      if (seq !== searchSeq) {
        return;
      }
      setMemories(res.isOk() ? res.value : []);
    });
  });

  return (
    <>
      <section aria-label="Linked issues" class="flex flex-col gap-1">
        <SectionLabel as="h4">Linked issues · {issueIds().length}</SectionLabel>
        <Show
          when={issueIds().length > 0}
          fallback={<EmptyState variant="compact" title="No Fabrik issues linked" />}
        >
          <ul class="flex flex-col gap-1">
            <For each={issueIds()}>
              {(id) => (
                <li class="rounded-card border border-card-line bg-card px-2 py-1.5">
                  <EntityChip entity={{ kind: 'issue', id }} label={id} class="max-w-full" />
                </li>
              )}
            </For>
          </ul>
        </Show>
      </section>

      <section aria-label="Related memory" class="flex flex-col gap-1">
        <SectionLabel as="h4">Related memory · {memories().length}</SectionLabel>
        <Show
          when={memories().length > 0}
          fallback={<EmptyState variant="compact" title="No matching observations" />}
        >
          <ul class="flex flex-col gap-1">
            <For each={memories()}>
              {(obs) => (
                <li class="flex items-center justify-between gap-1.5 rounded-card border border-card-line bg-card px-2 py-1.5">
                  <div class="min-w-0 flex-1">
                    <EntityChip
                      entity={{ kind: 'observation', id: obs.id }}
                      label={obs.title || obs.id}
                      class="max-w-full"
                    />
                  </div>
                  <Badge variant="neutral" class="shrink-0">
                    {obs.kind}
                  </Badge>
                </li>
              )}
            </For>
          </ul>
        </Show>
      </section>
    </>
  );
}
