import { For, Show, createMemo, createSignal, splitProps, type JSX } from 'solid-js';
import type { CanvasQueueJob } from '../../../../bindings/github.com/ur-wesley/fabrik/gui/models';
import { runStatusTone, type Tone } from '../../../lib/status-tone';
import { TruncateTooltip } from '../../../components/ui/action-tooltip';
import { Badge } from '../../../components/ui/badge';
import { Button } from '../../../components/ui/button';
import { EmptyState } from '../../../components/ui/empty-state';
import { RowButton } from '../../../components/ui/row-button';
import { StatusDot } from '../../../components/ui/status-dot';
import { cn } from '../../../lib/utils';
import type { CanvasThought } from '../../../types/canvas';
import type { ThreadBuildState } from '../build-flow/build-flow-model';
import { thoughtKindIcon } from '../chats-types';
import { summarizeTodos, type ChatTodoItem } from '../chat-todos';
import type { ContextArtifactItem } from './chat-artifacts-model';
import { ChatContextSection } from './chat-context-section';

export interface ChatContextPlanProps {
  readonly state: ThreadBuildState;
  readonly onOpenThought: (thoughtId: string) => void;
  readonly onOpenGantt: () => void;
  readonly planArtifacts?: readonly ContextArtifactItem[];
  readonly onOpenArtifact?: (item: ContextArtifactItem) => void;
  readonly agentTodos?: readonly ChatTodoItem[];
  readonly streaming?: boolean;
}

function planDocRevision(item: ContextArtifactItem): string | null {
  if (item.source === 'persisted' && item.revision > 1) {
    return `v${item.revision}`;
  }
  return null;
}

function planDocNeedsReview(item: ContextArtifactItem): boolean {
  if (item.source === 'persisted' || item.source === 'live') {
    return item.requestFeedback;
  }
  return false;
}

// Latest job status per thought id, picked by greatest created_at.
function latestStatusByThought(jobs: readonly CanvasQueueJob[]): Map<string, string> {
  const latest = new Map<string, CanvasQueueJob>();
  for (const job of jobs) {
    if (typeof job.thought_id !== 'string' || job.thought_id === '') {
      continue;
    }
    const current = latest.get(job.thought_id);
    if (current === undefined || job.created_at > current.created_at) {
      latest.set(job.thought_id, job);
    }
  }
  const statuses = new Map<string, string>();
  for (const [thoughtId, job] of latest) {
    statuses.set(thoughtId, job.status);
  }
  return statuses;
}

function planDotTone(status: string | undefined): Tone | null {
  if (status === 'running' || status === 'failed' || status === 'done') {
    return runStatusTone(status);
  }
  return null;
}

export function ChatContextPlan(props: ChatContextPlanProps): JSX.Element {
  const [local] = splitProps(props, [
    'state',
    'onOpenThought',
    'onOpenGantt',
    'planArtifacts',
    'onOpenArtifact',
    'agentTodos',
    'streaming',
  ]);

  const [userOpen, setUserOpen] = createSignal<boolean | null>(null);

  const agentTodoList = (): readonly ChatTodoItem[] => local.agentTodos ?? [];
  const todoSummary = createMemo(() => summarizeTodos(agentTodoList()));
  const isStreaming = (): boolean => local.streaming === true;

  const planDocs = (): readonly ContextArtifactItem[] => local.planArtifacts ?? [];
  const hasPlanDocs = (): boolean => planDocs().length > 0;

  const statuses = createMemo(() => latestStatusByThought(local.state.jobs));
  const hasRoot = (): boolean => local.state.rootId !== null;

  const hasContent = (): boolean => hasRoot() || hasPlanDocs() || agentTodoList().length > 0;

  // A plan-less thread keeps the section closed; an explicit toggle wins.
  const isOpen = (): boolean => userOpen() ?? hasContent();

  const summaryText = (): string => {
    const todos = todoSummary();
    if (agentTodoList().length > 0) {
      return `${todos.done}/${todos.total} tasks`;
    }
    if (hasPlanDocs()) {
      return `${planDocs().length} ${planDocs().length === 1 ? 'doc' : 'docs'}`;
    }
    if (local.state.subtree.length > 0) {
      return `${local.state.subtree.length} ${local.state.subtree.length === 1 ? 'node' : 'nodes'}`;
    }
    return '0';
  };

  const openRoot = (): void => {
    const rootId = local.state.rootId;
    if (rootId !== null) {
      local.onOpenThought(rootId);
    }
  };

  return (
    <ChatContextSection
      title="Plan"
      summary={summaryText()}
      ariaLabel="Plan"
      open={isOpen()}
      onOpenChange={setUserOpen}
    >
      <div class="flex flex-col gap-2">
        <div class="flex items-center gap-1.5">
          <Button
            type="button"
            size="sm"
            variant="secondary"
            class="flex-1"
            disabled={!hasRoot()}
            onClick={openRoot}
          >
            <span class="i-mdi-graph-outline size-4" aria-hidden="true" />
            <span>Show on Canvas</span>
          </Button>
          <Button
            type="button"
            size="sm"
            variant="secondary"
            class="flex-1"
            disabled={!hasRoot()}
            onClick={() => local.onOpenGantt()}
          >
            <span class="i-mdi-chart-gantt size-4" aria-hidden="true" />
            <span>Gantt</span>
          </Button>
        </div>

        <Show when={agentTodoList().length > 0}>
          <section aria-label="Agent tasks" class="flex flex-col gap-1.5">
            <h4 class="m-0 text-meta font-medium text-muted">
              Agent tasks · {todoSummary().done}/{todoSummary().total}
              <Show when={isStreaming()}>
                <span
                  class={cn('i-mdi-progress-clock ml-1 inline-block size-3.5 text-accent')}
                  aria-hidden="true"
                />
              </Show>
            </h4>
            <ul aria-label="Agent tasks" class={cn('flex flex-col gap-1')}>
              <For each={agentTodoList()}>
                {(item) => {
                  const display = (): string =>
                    item.status === 'in_progress' && (item.activeForm ?? '').trim() !== ''
                      ? (item.activeForm ?? item.content)
                      : item.content;
                  const cancelled = (): boolean =>
                    item.status === 'completed' && item.cancelled === true;
                  return (
                    <li class={cn('flex items-start gap-1.5 px-1')}>
                      <Show
                        when={item.status === 'pending'}
                        fallback={
                          <Show
                            when={item.status === 'in_progress'}
                            fallback={
                              <Show
                                when={cancelled()}
                                fallback={
                                  <span
                                    class={cn(
                                      'i-mdi-check-circle-outline mt-0.5 size-3.5 shrink-0 text-success',
                                    )}
                                    aria-hidden="true"
                                  />
                                }
                              >
                                <span
                                  class={cn(
                                    'i-mdi-minus-circle-outline mt-0.5 size-3.5 shrink-0 text-muted',
                                  )}
                                  aria-hidden="true"
                                />
                              </Show>
                            }
                          >
                            <span
                              class={cn(
                                'i-mdi-progress-clock mt-0.5 size-3.5 shrink-0 text-accent',
                              )}
                              aria-hidden="true"
                            />
                          </Show>
                        }
                      >
                        <span
                          class={cn(
                            'i-mdi-checkbox-blank-circle-outline mt-0.5 size-3.5 shrink-0 text-muted',
                          )}
                          aria-hidden="true"
                        />
                      </Show>
                      <span
                        class={cn(
                          'min-w-0 flex-1 text-body',
                          item.status === 'in_progress' && 'font-medium text-fg',
                          item.status === 'pending' && 'text-fg',
                          item.status === 'completed' && !cancelled() && 'text-muted',
                          cancelled() && 'text-muted line-through',
                        )}
                      >
                        {display()}
                      </span>
                    </li>
                  );
                }}
              </For>
            </ul>
          </section>
        </Show>

        <Show when={hasPlanDocs()}>
          <section aria-label="Plan documents" class="flex flex-col gap-1.5">
            <h4 class="m-0 text-meta font-medium text-muted">Plan documents</h4>
            <ul aria-label="Plan documents" class="flex flex-col gap-1">
              <For each={planDocs()}>
                {(item) => (
                  <li>
                    <RowButton
                      onClick={() => local.onOpenArtifact?.(item)}
                      aria-label={`Open plan document ${item.title}`}
                      class={cn(
                        'gap-2 rounded-card border border-card-line bg-card px-2 py-1.5 hover:bg-panel',
                      )}
                    >
                      <span
                        class={cn('i-mdi-file-document-edit-outline size-4 shrink-0 text-muted')}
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
                      <Show when={planDocRevision(item) !== null}>
                        <Badge variant="neutral" class="shrink-0">
                          {planDocRevision(item) ?? ''}
                        </Badge>
                      </Show>
                      <Show when={planDocNeedsReview(item)}>
                        <Badge variant="warning" class="shrink-0">
                          Review
                        </Badge>
                      </Show>
                    </RowButton>
                  </li>
                )}
              </For>
            </ul>
          </section>
        </Show>

        <Show
          when={local.state.subtree.length > 0}
          fallback={
            <Show
              when={!hasPlanDocs() && agentTodoList().length === 0}
              fallback={<span class="hidden" aria-hidden="true" />}
            >
              <EmptyState
                variant="compact"
                title="No plan yet. Type /plan or ask the agent to draft one."
              />
            </Show>
          }
        >
          <ul aria-label="Plan nodes" class="flex flex-col gap-0.5">
            <For each={local.state.subtree}>
              {(node: CanvasThought) => {
                const status = (): string | undefined => statuses().get(node.id);
                const dot = (): Tone | null => planDotTone(status());
                return (
                  <li>
                    <RowButton
                      onClick={() => local.onOpenThought(node.id)}
                      class="gap-1.5 px-1.5 py-1 text-body text-fg hover:bg-panel"
                    >
                      <span
                        class={cn(thoughtKindIcon(node.kind), 'size-3.5 shrink-0 text-muted')}
                        aria-hidden="true"
                      />
                      <span class="min-w-0 flex-1 truncate">{node.title || node.id}</span>
                      <Show when={node.issue_id}>
                        {(issueId) => (
                          <span class="shrink-0 text-code text-muted">{issueId()}</span>
                        )}
                      </Show>
                      <Show when={dot() !== null}>
                        <StatusDot tone={dot() ?? 'neutral'} pulse={status() === 'running'} />
                      </Show>
                    </RowButton>
                  </li>
                );
              }}
            </For>
          </ul>
        </Show>
      </div>
    </ChatContextSection>
  );
}
