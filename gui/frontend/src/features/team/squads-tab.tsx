import { For, Show, createEffect, createSignal, on, splitProps, type JSX } from 'solid-js';
import { toast } from 'solid-sonner';
import { Badge } from '../../components/ui/badge';
import { Button } from '../../components/ui/button';
import { Card, CardContent } from '../../components/ui/card';
import { EmptyState } from '../../components/ui/empty-state';
import { Spinner } from '../../components/ui/spinner';
import { Switch } from '../../components/ui/switch';
import { api, type TeamAgent, type TeamSquad } from '../../lib/api';
import { isArchived } from './team-model';
import { SquadDetailDrawer } from './squad-detail-drawer';

export interface SquadsTabProps {
  readonly revision: number;
}

export function SquadsTab(props: SquadsTabProps): JSX.Element {
  const [local] = splitProps(props, ['revision']);
  const [squads, setSquads] = createSignal<readonly TeamSquad[]>([]);
  const [agents, setAgents] = createSignal<readonly TeamAgent[]>([]);
  const [counts, setCounts] = createSignal<ReadonlyMap<string, number>>(new Map());
  const [loading, setLoading] = createSignal(true);
  const [showArchived, setShowArchived] = createSignal(false);
  const [selected, setSelected] = createSignal<TeamSquad | 'new' | null>(null);

  const load = async (): Promise<void> => {
    setLoading(true);
    const [sRes, aRes] = await Promise.all([api.listSquads(showArchived()), api.listAgents(true)]);
    if (sRes.isErr()) {
      toast.error(`Could not load squads: ${sRes.error.message}`);
    } else {
      setSquads(sRes.value);
    }
    if (aRes.isOk()) {
      setAgents(aRes.value);
    }
    const next = new Map<string, number>();
    await Promise.all(
      (sRes.isOk() ? sRes.value : []).map(async (squad) => {
        const members = await api.listSquadMembers(squad.id);
        if (members.isOk()) {
          next.set(squad.id, members.value.length);
        }
      }),
    );
    setCounts(next);
    setLoading(false);
  };

  createEffect(
    on([() => local.revision, showArchived], () => {
      void load();
    }),
  );

  const leadName = (squad: TeamSquad): string => {
    const lead = agents().find((a) => a.id === squad.leader_id);
    return lead?.name ?? lead?.slug ?? 'Unassigned';
  };

  const selectedSquad = (): TeamSquad | null => {
    const current = selected();
    return current === null || current === 'new' ? null : current;
  };

  const handleArchive = async (squad: TeamSquad): Promise<void> => {
    const result = await api.archiveSquad(squad.id);
    if (result.isErr()) {
      toast.error(`Archive failed: ${result.error.message}`);
      return;
    }
    toast.success('Squad archived; open work moved to the former lead');
    await load();
  };

  return (
    <div class="flex min-h-0 flex-1 flex-col overflow-hidden">
      <div class="flex shrink-0 flex-wrap items-center gap-2 px-3 py-2">
        <div class="flex items-center gap-2 text-meta">
          <Switch
            aria-label="Show archived squads"
            checked={showArchived()}
            onChange={(checked) => setShowArchived(checked)}
          />
          <span>Archived</span>
        </div>
        <span class="flex-1" />
        <Button type="button" variant="primary" size="sm" onClick={() => setSelected('new')}>
          <span class="i-mdi-plus size-4" aria-hidden="true" />
          <span>New squad</span>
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
            when={squads().length > 0}
            fallback={
              <EmptyState title="No squads" hint="Create a delivery squad to coordinate agents." />
            }
          >
            <div class="grid grid-cols-1 gap-2 md:grid-cols-2">
              <For each={squads()}>
                {(squad) => (
                  <Card data-testid={`squad-card-${squad.slug}`}>
                    <CardContent class="flex flex-col gap-2 p-3">
                      <div class="flex min-w-0 items-center gap-2">
                        <span class="truncate text-body-strong text-fg">{squad.name}</span>
                        <Badge variant="purple">lead: {leadName(squad)}</Badge>
                        <span class="flex-1" />
                        <Badge variant="neutral">{counts().get(squad.id) ?? 0} members</Badge>
                        <Badge variant="info">
                          {squad.handoff_mode === 'direct' ? 'direct' : 'leader'}
                        </Badge>
                      </div>
                      <Show when={squad.description !== ''}>
                        <p class="line-clamp-2 text-meta text-muted">{squad.description}</p>
                      </Show>
                      <div class="flex flex-wrap items-center gap-1">
                        <Button
                          type="button"
                          variant="ghost"
                          size="sm"
                          onClick={() => setSelected(squad)}
                        >
                          <span class="i-mdi-pencil-outline size-3.5" aria-hidden="true" />
                          <span>Open</span>
                        </Button>
                        <Show when={!isArchived(squad.archived_at)}>
                          <Button
                            type="button"
                            variant="ghost"
                            size="sm"
                            onClick={() => void handleArchive(squad)}
                          >
                            <span class="i-mdi-archive-outline size-3.5" aria-hidden="true" />
                            <span>Archive</span>
                          </Button>
                        </Show>
                      </div>
                    </CardContent>
                  </Card>
                )}
              </For>
            </div>
          </Show>
        </Show>
      </div>
      <Show when={selected() !== null}>
        <SquadDetailDrawer
          squad={selectedSquad()}
          agents={agents()}
          onClose={() => setSelected(null)}
          onSaved={() => {
            setSelected(null);
            void load();
          }}
        />
      </Show>
    </div>
  );
}
