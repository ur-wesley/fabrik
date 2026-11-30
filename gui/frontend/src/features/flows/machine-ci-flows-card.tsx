import { StatusBadge } from '../../components/ui/status-badge';
import { For, Show, createMemo, createSignal, onMount, splitProps, type JSX } from 'solid-js';
import { toast } from 'solid-sonner';
import { TruncateTooltip } from '../../components/ui/action-tooltip';
import { Badge } from '../../components/ui/badge';
import { loadWorkflows, startRun, useFlowStore } from '../../stores/flow-store';
import type { WorkflowRecord } from '../../types/flow';
import { Spinner } from '../../components/ui/spinner';
import { Button } from '../../components/ui/button';

export interface MachineCiFlowsCardProps {
  readonly repoPath: string;
  readonly onOpenFlows: (slug?: string) => void;
}

function isMachineCiPreferred(wf: WorkflowRecord): number {
  if (wf.slug === 'local-ci-gate') return 0;
  if (wf.slug === 'pre-push-hygiene') return 1;
  if (wf.slug === 'worktree-clean-ci') return 2;
  if (wf.scope === 'repo') return 3;
  if (wf.scope === 'global') return 4;
  return 5;
}

export function MachineCiFlowsCard(props: MachineCiFlowsCardProps): JSX.Element {
  const [local] = splitProps(props, ['repoPath', 'onOpenFlows']);
  const store = useFlowStore();
  const [launchingSlug, setLaunchingSlug] = createSignal<string | null>(null);

  onMount(() => {
    void loadWorkflows();
  });

  const sortedWorkflows = createMemo(() =>
    store.workflows().toSorted((a, b) => isMachineCiPreferred(a) - isMachineCiPreferred(b)),
  );

  const handleRun = async (wf: WorkflowRecord): Promise<void> => {
    if (launchingSlug() !== null) return;
    setLaunchingSlug(wf.slug);
    try {
      const outcome = await startRun(wf.slug, local.repoPath);
      if (!outcome.ok) {
        toast.error(outcome.error ?? `Failed to start ${wf.title || wf.slug}`);
        return;
      }
      toast.success(`Started ${outcome.workflowTitle}`, {
        description: wf.description || 'Running local flow steps…',
        action: {
          label: 'Open in Flows',
          onClick: () => local.onOpenFlows(wf.slug),
        },
      });
    } finally {
      setLaunchingSlug(null);
    }
  };

  return (
    <section class="flex flex-col gap-2 rounded-card border border-card-line bg-card p-2.5">
      <div class="flex items-center justify-between gap-2">
        <div class="flex items-center gap-1.5">
          <span class="i-mdi-sitemap-outline size-3.5 text-muted" aria-hidden="true" />
          <span class="text-body-strong text-fg">Machine CI Flows</span>
        </div>
        <div class="flex items-center gap-1.5">
          <Show when={store.runStatus()}>{(st) => <StatusBadge kind="run" value={st()} />}</Show>
          <Button
            variant="ghost"
            size="sm"
            onClick={() => local.onOpenFlows(store.activeSlug() ?? undefined)}
            class="text-accent-text"
          >
            Open Flows
          </Button>
        </div>
      </div>

      <Show
        when={sortedWorkflows().length > 0}
        fallback={<p class="text-meta">Loading CI flows…</p>}
      >
        <div class="flex flex-col gap-1.5">
          <For each={sortedWorkflows()}>
            {(wf) => {
              const isRunningThis = () =>
                launchingSlug() === wf.slug ||
                (store.activeSlug() === wf.slug && store.runStatus() === 'running');
              return (
                <div class="flex items-start justify-between gap-2 rounded-control border border-line bg-panel/40 px-2 py-1.5">
                  <div class="min-w-0 flex-1">
                    <div class="flex items-center gap-1.5">
                      <TruncateTooltip
                        title={wf.title || wf.slug}
                        triggerClass="min-w-0 truncate text-body-strong text-fg"
                      >
                        {wf.title || wf.slug}
                      </TruncateTooltip>
                      <Badge variant="neutral" class="shrink-0">
                        {wf.scope}
                      </Badge>
                    </div>
                    <Show when={wf.description}>
                      <p class="mt-0.5 line-clamp-2 text-meta leading-snug">{wf.description}</p>
                    </Show>
                  </div>
                  <Button
                    variant="outline"
                    size="sm"
                    disabled={isRunningThis()}
                    aria-label={`Run ${wf.title || wf.slug}`}
                    onClick={() => void handleRun(wf)}
                    class="shrink-0"
                  >
                    <Show
                      when={isRunningThis()}
                      fallback={<span class="i-mdi-play size-3.5" aria-hidden="true" />}
                    >
                      <Spinner size="sm" />
                    </Show>
                    <span>{isRunningThis() ? 'Running' : 'Run'}</span>
                  </Button>
                </div>
              );
            }}
          </For>
        </div>
      </Show>
    </section>
  );
}
