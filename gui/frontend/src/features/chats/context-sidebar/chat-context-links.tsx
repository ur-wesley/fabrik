import { For, Show, createEffect, createMemo, createSignal, splitProps, type JSX } from 'solid-js';
import { EntityChip } from '../../../components/entity-links';
import { Badge } from '../../../components/ui/badge';
import { api } from '../../../lib/api';
import type { CanvasThought } from '../../../types/canvas';
import type { Observation } from '../../../types/memory';
import { EmptyState } from '../../../components/ui/empty-state';
import { ChatContextSection } from './chat-context-section';

export interface ChatContextLinksProps {
  readonly scopedThoughts: readonly CanvasThought[];
  readonly seedQuery: string;
  readonly repoPath: string | null;
}

export function ChatContextLinks(props: ChatContextLinksProps): JSX.Element {
  const [local] = splitProps(props, ['scopedThoughts', 'seedQuery', 'repoPath']);
  const [memories, setMemories] = createSignal<readonly Observation[]>([]);
  const [userOpen, setUserOpen] = createSignal<boolean | null>(null);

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

  const hasContent = (): boolean => issueIds().length > 0 || memories().length > 0;

  // Empty links collapse; an explicit toggle always wins. Counts still fill in
  // while collapsed because the memos and the memory search live above.
  const isOpen = (): boolean => userOpen() ?? hasContent();

  const summaryText = (): string => {
    if (!hasContent()) {
      return '0';
    }
    const parts: string[] = [];
    const issues = issueIds().length;
    if (issues > 0) {
      parts.push(`${issues} ${issues === 1 ? 'issue' : 'issues'}`);
    }
    const memoryCount = memories().length;
    if (memoryCount > 0) {
      parts.push(`${memoryCount} ${memoryCount === 1 ? 'memory' : 'memories'}`);
    }
    return parts.join(' · ');
  };

  return (
    <ChatContextSection
      title="Links"
      summary={summaryText()}
      ariaLabel="Linked context"
      open={isOpen()}
      onOpenChange={setUserOpen}
    >
      <div class="flex flex-col gap-3">
        <section aria-label="Linked issues" class="flex flex-col gap-1">
          <h4 class="m-0 text-meta font-medium text-muted">Linked issues</h4>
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
          <h4 class="m-0 text-meta font-medium text-muted">Related memory</h4>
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
      </div>
    </ChatContextSection>
  );
}
