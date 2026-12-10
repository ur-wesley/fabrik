import { For, Show, createSignal, splitProps, type JSX } from 'solid-js';
import { TruncateTooltip } from '../../../components/ui/action-tooltip';
import { Badge } from '../../../components/ui/badge';
import { EmptyState } from '../../../components/ui/empty-state';
import { RowButton } from '../../../components/ui/row-button';
import { cn } from '../../../lib/utils';
import {
  artifactKindBadgeVariant,
  artifactKindIcon,
  artifactKindLabel,
} from '../../../lib/artifact-kinds';
import type { ContextArtifactItem } from './chat-artifacts-model';
import { ChatContextSection } from './chat-context-section';

export interface ChatContextArtifactsProps {
  readonly artifacts: readonly ContextArtifactItem[];
  readonly onOpenArtifact: (item: ContextArtifactItem) => void;
}

function revisionLabel(item: ContextArtifactItem): string | null {
  if (item.source === 'persisted' && item.revision > 1) {
    return `v${item.revision}`;
  }
  return null;
}

function needsReview(item: ContextArtifactItem): boolean {
  if (item.source === 'persisted' || item.source === 'live') {
    return item.requestFeedback;
  }
  return false;
}

export function ChatContextArtifacts(props: ChatContextArtifactsProps): JSX.Element {
  const [local] = splitProps(props, ['artifacts', 'onOpenArtifact']);
  const [userOpen, setUserOpen] = createSignal<boolean | null>(null);

  // An artifact-less thread keeps the section closed; an explicit toggle wins.
  const isOpen = (): boolean => userOpen() ?? local.artifacts.length > 0;

  return (
    <ChatContextSection
      title="Artifacts"
      summary={String(local.artifacts.length)}
      ariaLabel="Session artifacts"
      open={isOpen()}
      onOpenChange={setUserOpen}
    >
      <Show
        when={local.artifacts.length > 0}
        fallback={
          <EmptyState
            variant="compact"
            title="No artifacts yet — plans, docs, diagrams, and widgets appear here"
          />
        }
      >
        <ul class="flex flex-col gap-1">
          <For each={local.artifacts}>
            {(item) => (
              <li>
                <RowButton
                  onClick={() => local.onOpenArtifact(item)}
                  aria-label={`Open artifact ${item.title}`}
                  class={cn(
                    'gap-2 rounded-card border border-card-line bg-card px-2 py-1.5 hover:bg-panel',
                  )}
                >
                  <span
                    class={cn(artifactKindIcon(item.kind), 'size-4 shrink-0 text-muted')}
                    aria-hidden="true"
                  />
                  <span class="flex min-w-0 flex-1 flex-col">
                    <TruncateTooltip
                      title={item.title}
                      triggerClass="truncate text-body-strong text-fg"
                    >
                      {item.title}
                    </TruncateTooltip>
                    <Show when={item.subtitle.trim() !== ''}>
                      <span class="truncate text-code text-muted">{item.subtitle}</span>
                    </Show>
                  </span>
                  <Badge variant={artifactKindBadgeVariant(item.kind)} class="shrink-0">
                    {artifactKindLabel(item.kind)}
                  </Badge>
                  <Show when={revisionLabel(item) !== null}>
                    <Badge variant="neutral" class="shrink-0">
                      {revisionLabel(item) ?? ''}
                    </Badge>
                  </Show>
                  <Show when={needsReview(item)}>
                    <Badge variant="warning" class="shrink-0">
                      Review
                    </Badge>
                  </Show>
                </RowButton>
              </li>
            )}
          </For>
        </ul>
      </Show>
    </ChatContextSection>
  );
}
