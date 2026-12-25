import {
  For,
  Show,
  createEffect,
  createMemo,
  createSignal,
  on,
  splitProps,
  type JSX,
} from 'solid-js';
import { toast } from 'solid-sonner';
import type { ResultAsync } from '@ur-wesley/ts-prelude/result';
import { Badge } from '../../components/ui/badge';
import { Button } from '../../components/ui/button';
import { Card, CardContent } from '../../components/ui/card';
import { EmptyState } from '../../components/ui/empty-state';
import { Spinner } from '../../components/ui/spinner';
import { Switch } from '../../components/ui/switch';
import { Textarea } from '../../components/ui/textarea';
import {
  Dialog,
  DialogBody,
  DialogContent,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '../../components/ui/dialog';
import { api, type AgentWorkload, type TeamAgent } from '../../lib/api';
import { cn } from '../../lib/utils';
import { availabilityBadge, isArchived, slugifyName, workloadBadge } from './team-model';
import { AgentEditorDrawer } from './agent-editor-drawer';

export interface AgentsTabProps {
  readonly revision: number;
  /** Hidden when the host provides its own chat (embedded mode). */
  readonly onChat?: (prompt: string) => void;
}

export function AgentsTab(props: AgentsTabProps): JSX.Element {
  const [local] = splitProps(props, ['revision', 'onChat']);
  const [agents, setAgents] = createSignal<readonly TeamAgent[]>([]);
  const [workloads, setWorkloads] = createSignal<readonly AgentWorkload[]>([]);
  const [loading, setLoading] = createSignal(true);
  const [showArchived, setShowArchived] = createSignal(false);
  const [editing, setEditing] = createSignal<TeamAgent | 'new' | null>(null);
  const [draftOpen, setDraftOpen] = createSignal(false);
  const [draftText, setDraftText] = createSignal('');
  const [drafting, setDrafting] = createSignal(false);

  const load = async (): Promise<void> => {
    setLoading(true);
    const [aRes, wRes] = await Promise.all([
      api.listAgents(showArchived()),
      api.listAgentWorkloads(),
    ]);
    if (aRes.isErr()) {
      toast.error(`Could not load agents: ${aRes.error.message}`);
    } else {
      setAgents(aRes.value);
    }
    if (wRes.isOk()) {
      setWorkloads(wRes.value);
    }
    setLoading(false);
  };

  createEffect(
    on([() => local.revision, showArchived], () => {
      void load();
    }),
  );

  const workloadById = createMemo(() => {
    const map = new Map<string, AgentWorkload>();
    for (const w of workloads()) {
      map.set(w.agent_id, w);
    }
    return map;
  });

  const mutate = async (label: string, run: () => ResultAsync<unknown, Error>): Promise<void> => {
    const result = await run();
    if (result.isErr()) {
      toast.error(`${label} failed: ${result.error.message}`);
      return;
    }
    await load();
  };

  const editingAgent = (): TeamAgent | null => {
    const current = editing();
    return current === null || current === 'new' ? null : current;
  };

  const handleArchive = (agent: TeamAgent): Promise<void> =>
    mutate(isArchived(agent.archived_at) ? 'Restore' : 'Archive', () =>
      isArchived(agent.archived_at) ? api.restoreAgent(agent.id) : api.archiveAgent(agent.id),
    );

  const handleDuplicate = async (agent: TeamAgent): Promise<void> => {
    const slug = slugifyName(`${agent.slug}-copy`, `${agent.slug}-2`);
    const result = await api.duplicateAgent(agent.id, `${agent.name} copy`, slug);
    if (result.isErr()) {
      toast.error(`Duplicate failed: ${result.error.message}`);
      return;
    }
    toast.success(`Duplicated as ${result.value.slug}`);
    await load();
  };

  const handleDraft = async (): Promise<void> => {
    const text = draftText().trim();
    if (text === '') {
      return;
    }
    setDrafting(true);
    const result = await api.draftAgentWithAI(text);
    setDrafting(false);
    if (result.isErr()) {
      toast.error(`Draft failed: ${result.error.message}`);
      return;
    }
    setDraftText('');
    setDraftOpen(false);
    setEditing(result.value);
  };

  return (
    <div class="flex min-h-0 flex-1 flex-col overflow-hidden">
      <div class="flex shrink-0 flex-wrap items-center gap-2 px-3 py-2">
        <div class="flex items-center gap-2 text-meta">
          <Switch
            aria-label="Show archived agents"
            checked={showArchived()}
            onChange={(checked) => setShowArchived(checked)}
          />
          <span>Archived</span>
        </div>
        <span class="flex-1" />
        <Button type="button" variant="ghost" size="sm" onClick={() => setDraftOpen(true)}>
          <span class="i-mdi-auto-fix size-4" aria-hidden="true" />
          <span>Draft with AI</span>
        </Button>
        <Button type="button" variant="primary" size="sm" onClick={() => setEditing('new')}>
          <span class="i-mdi-plus size-4" aria-hidden="true" />
          <span>New agent</span>
        </Button>
      </div>
      <div class="min-h-0 flex-1 overflow-y-auto px-3 pb-3">
        <Show
          when={!loading()}
          fallback={
            <div class="flex items-center justify-center py-10">
              <Spinner size="md" />
            </div>
          }
        >
          <Show
            when={agents().length > 0}
            fallback={
              <EmptyState title="No agents" hint="Seed defaults or create your first teammate." />
            }
          >
            <div class="grid grid-cols-1 gap-2 md:grid-cols-2">
              <For each={agents()}>
                {(agent) => {
                  const workload = (): AgentWorkload | undefined => workloadById().get(agent.id);
                  const avail = () => availabilityBadge(workload()?.online ?? false);
                  const work = () =>
                    workloadBadge(
                      workload() ?? {
                        agent_id: agent.id,
                        slug: agent.slug,
                        online: false,
                        workload: 'idle',
                        active_jobs: 0,
                        queued_jobs: 0,
                      },
                    );
                  return (
                    <Card data-testid={`agent-card-${agent.slug}`}>
                      <CardContent class="flex flex-col gap-2 p-3">
                        <div class="flex min-w-0 items-center gap-2">
                          <span class="truncate text-body-strong text-fg">{agent.name}</span>
                          <Show when={agent.role === 'lead'}>
                            <Badge variant="purple">lead</Badge>
                          </Show>
                          <span class="truncate text-code text-muted">{agent.slug}</span>
                          <span class="flex-1" />
                          <Badge variant={avail().tone} dot>
                            {avail().label}
                          </Badge>
                          <Badge variant={work().tone} dot>
                            {work().label}
                          </Badge>
                        </div>
                        <Show when={agent.description !== ''}>
                          <p class="line-clamp-2 text-meta text-muted">{agent.description}</p>
                        </Show>
                        <div class="flex flex-wrap items-center gap-1">
                          <Show when={local.onChat !== undefined}>
                            <Button
                              type="button"
                              variant="ghost"
                              size="sm"
                              onClick={() => local.onChat?.(`@${agent.slug} `)}
                            >
                              <span class="i-mdi-forum-outline size-3.5" aria-hidden="true" />
                              <span>Chat</span>
                            </Button>
                          </Show>
                          <Button
                            type="button"
                            variant="ghost"
                            size="sm"
                            onClick={() => setEditing(agent)}
                          >
                            <span class="i-mdi-pencil-outline size-3.5" aria-hidden="true" />
                            <span>Edit</span>
                          </Button>
                          <Button
                            type="button"
                            variant="ghost"
                            size="sm"
                            onClick={() => void handleDuplicate(agent)}
                          >
                            <span class="i-mdi-content-copy size-3.5" aria-hidden="true" />
                            <span>Duplicate</span>
                          </Button>
                          <Button
                            type="button"
                            variant="ghost"
                            size="sm"
                            onClick={() => void handleArchive(agent)}
                            class={cn(isArchived(agent.archived_at) && 'text-success')}
                          >
                            <span
                              class={cn(
                                'size-3.5',
                                isArchived(agent.archived_at)
                                  ? 'i-mdi-restore'
                                  : 'i-mdi-archive-outline',
                              )}
                              aria-hidden="true"
                            />
                            <span>{isArchived(agent.archived_at) ? 'Restore' : 'Archive'}</span>
                          </Button>
                        </div>
                      </CardContent>
                    </Card>
                  );
                }}
              </For>
            </div>
          </Show>
        </Show>
      </div>
      <Show when={editing() !== null}>
        <AgentEditorDrawer
          agent={editingAgent()}
          onClose={() => setEditing(null)}
          onSaved={() => {
            setEditing(null);
            void load();
          }}
        />
      </Show>
      <Dialog open={draftOpen()} onOpenChange={(open) => setDraftOpen(open)}>
        <DialogContent size="md">
          <DialogHeader>
            <DialogTitle>Draft agent with AI</DialogTitle>
          </DialogHeader>
          <DialogBody>
            <Textarea
              aria-label="Agent description"
              value={draftText()}
              placeholder="A careful reviewer who checks error handling and tests…"
              onInput={(event) => setDraftText(event.currentTarget.value)}
              class="min-h-24"
            />
          </DialogBody>
          <DialogFooter>
            <Button type="button" variant="ghost" size="sm" onClick={() => setDraftOpen(false)}>
              Cancel
            </Button>
            <Button
              type="button"
              variant="primary"
              size="sm"
              disabled={draftText().trim() === '' || drafting()}
              onClick={() => void handleDraft()}
            >
              <Show when={drafting()} fallback={<span>Draft</span>}>
                <Spinner size="md" />
              </Show>
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </div>
  );
}
