import { For, Show, createSignal, splitProps, type JSX } from 'solid-js';
import { toast } from 'solid-sonner';
import { Badge } from '../../components/ui/badge';
import { Button } from '../../components/ui/button';
import { EmptyState } from '../../components/ui/empty-state';
import {
  PopoverBody,
  PopoverContent,
  PopoverHeader,
  PopoverRoot,
  PopoverTrigger,
} from '../../components/ui/popover';
import { writeClipboardText } from '../../lib/clipboard';
import type { FlowTriggerStatusInfo, WorkflowTriggerEventItem } from '../../types/flow';

export interface FlowTriggerStatusPopoverProps {
  readonly status: FlowTriggerStatusInfo | null;
  readonly events: readonly WorkflowTriggerEventItem[];
  readonly repoPath: string;
  readonly onRefresh: () => void;
  readonly onInstallHooks: () => void;
  readonly onUninstallHooks: () => void;
}

function triggerOutcomeVariant(outcome: string): 'success' | 'danger' | 'neutral' {
  if (outcome === 'fired') return 'success';
  if (outcome === 'failed' || outcome === 'rejected') return 'danger';
  return 'neutral';
}

export function FlowTriggerStatusPopover(props: FlowTriggerStatusPopoverProps): JSX.Element {
  const [local] = splitProps(props, [
    'status',
    'events',
    'repoPath',
    'onRefresh',
    'onInstallHooks',
    'onUninstallHooks',
  ]);
  const [open, setOpen] = createSignal(false);

  const armedCount = () => local.status?.armed_count ?? 0;
  const hooksSynced = () => local.status?.git_hooks?.all_synced ?? true;

  return (
    <PopoverRoot
      open={open()}
      onOpenChange={(next) => {
        setOpen(next);
        if (next) local.onRefresh();
      }}
    >
      <PopoverTrigger
        aria-label="Trigger runtime status"
        class="inline-flex h-7 cursor-pointer items-center gap-1.5 rounded-control border border-field-line bg-field px-2.5 text-meta text-fg outline-hidden transition-fast hover:border-accent/60 focus-visible:ring-2 focus-visible:ring-accent"
      >
        <span
          class={
            local.status?.running
              ? 'i-mdi-lightning-bolt size-3.5 text-success'
              : 'i-mdi-lightning-bolt-outline size-3.5 text-muted'
          }
          aria-hidden="true"
        />
        <span class="tnum">Triggers: {armedCount()} armed</span>
        <Show when={!hooksSynced()}>
          <Badge variant="warning">Hooks out of sync</Badge>
        </Show>
      </PopoverTrigger>
      <PopoverContent size="lg" class="gap-2.5">
        <PopoverHeader
          title="Local Actions Runtime"
          actions={
            <Badge variant={local.status?.running ? 'success' : 'neutral'}>
              {local.status?.running ? `Running (${local.status.host})` : 'Stopped'}
            </Badge>
          }
        />
        <PopoverBody class="flex max-h-96 flex-col gap-3">
          <Show when={local.status?.webhook_base_url}>
            {(url) => (
              <div class="flex items-center justify-between gap-2 rounded-control border border-card-line bg-card px-2.5 py-1.5">
                <div class="min-w-0">
                  <div class="text-label">Loopback Webhook Server</div>
                  <div class="truncate text-code text-fg">{url()}</div>
                </div>
                <Button
                  size="sm"
                  variant="ghost"
                  onClick={() =>
                    void writeClipboardText(url()).then(() => toast.success('Copied webhook URL'))
                  }
                >
                  Copy
                </Button>
              </div>
            )}
          </Show>

          <Show when={local.repoPath}>
            <div class="flex flex-col gap-1.5 rounded-control border border-card-line bg-card p-2.5">
              <div class="flex items-center justify-between gap-2">
                <span class="text-label">Git Hooks</span>
                <div class="flex items-center gap-1">
                  <Button size="sm" variant="outline" onClick={() => local.onInstallHooks()}>
                    Install / Sync
                  </Button>
                  <Button
                    size="sm"
                    variant="ghost"
                    class="text-danger"
                    onClick={() => local.onUninstallHooks()}
                  >
                    Uninstall
                  </Button>
                </div>
              </div>
              <div class="flex flex-wrap gap-1">
                <For each={local.status?.git_hooks?.hooks ?? []}>
                  {(h) => (
                    <Badge variant={h.installed ? 'success' : 'neutral'}>
                      {h.event}
                      {h.blocking ? ' (blocking)' : ''}
                    </Badge>
                  )}
                </For>
              </div>
            </div>
          </Show>

          <div class="flex flex-col gap-1">
            <span class="text-label">Armed Triggers ({armedCount()})</span>
            <Show
              when={(local.status?.armed_triggers?.length ?? 0) > 0}
              fallback={<EmptyState variant="compact" title="No workflows armed yet" />}
            >
              <For each={local.status?.armed_triggers ?? []}>
                {(trig) => (
                  <div class="flex items-center justify-between gap-2 rounded-control border border-card-line bg-card px-2 py-1 text-meta">
                    <div class="min-w-0 flex-1">
                      <div class="truncate text-body-strong text-fg">{trig.workflow_name}</div>
                      <div class="truncate text-code text-muted">
                        {trig.kind.replace('trigger.', '')} · {trig.summary}
                      </div>
                    </div>
                    <Show when={trig.next_run_at}>
                      {(nxt) => <span class="shrink-0 text-code text-muted">{nxt()}</span>}
                    </Show>
                  </div>
                )}
              </For>
            </Show>
          </div>

          <Show when={local.events.length > 0}>
            <div class="flex flex-col gap-1">
              <span class="text-label">Recent Trigger Events</span>
              <For each={local.events.slice(0, 6)}>
                {(ev) => (
                  <div class="flex items-center justify-between gap-2 rounded-control border border-card-line bg-card px-2 py-1 text-meta">
                    <span class="min-w-0 flex-1 truncate text-fg">
                      {ev.workflow_slug} · {ev.event_name}
                    </span>
                    <Badge variant={triggerOutcomeVariant(ev.outcome)}>{ev.outcome}</Badge>
                  </div>
                )}
              </For>
            </div>
          </Show>
        </PopoverBody>
      </PopoverContent>
    </PopoverRoot>
  );
}
