import { For, Show, createSignal, type JSX } from 'solid-js';
import type { UsageAndErrorAnalytics } from '../../../../bindings/github.com/ur-wesley/fabrik/cli/canvasapi/models';
import type { UsageSquadStat } from '../../../../bindings/github.com/ur-wesley/fabrik/cli/internal/canvasstore/models';
import { Badge } from '../../../components/ui/badge';
import { Button } from '../../../components/ui/button';
import { EmptyState } from '../../../components/ui/empty-state';
import { SegmentedControl } from '../../../components/ui/segmented-control';
import { SectionLabel } from '../../../components/ui/section-label';
import { cn } from '../../../lib/utils';
import { formatCompactNumber, formatUsd } from './usage-format';

function SquadRows(props: { readonly squads: readonly UsageSquadStat[] }): JSX.Element {
  const [expanded, setExpanded] = createSignal<string | null>(null);
  const sorted = (): UsageSquadStat[] =>
    [...props.squads].toSorted((a, b) => b.cost_usd - a.cost_usd);
  return (
    <Show
      when={sorted().length > 0}
      fallback={<EmptyState variant="compact" title="No squad usage yet" />}
    >
      <ul class="surface-card flex flex-col gap-1 rounded-card px-3 py-2.5">
        <For each={sorted()}>
          {(squad) => (
            <li class="border-b border-line-subtle pb-1.5 last:border-b-0 last:pb-0">
              <Button
                type="button"
                variant="ghost"
                size="sm"
                aria-expanded={expanded() === squad.squad_id}
                onClick={() =>
                  setExpanded((prev) => (prev === squad.squad_id ? null : squad.squad_id))
                }
                class="flex h-auto w-full items-center gap-2 px-1 py-1 text-left text-body"
              >
                <span class="min-w-0 flex-1 truncate font-medium text-fg" title={squad.squad_id}>
                  {squad.squad_id}
                </span>
                <span class="shrink-0 tabular-nums text-muted">
                  {formatCompactNumber(squad.tokens_in + squad.tokens_out)}
                </span>
                <span class="shrink-0 tabular-nums text-fg">{formatUsd(squad.cost_usd)}</span>
                <span
                  class={cn(
                    'i-mdi-chevron-down size-3.5 shrink-0 text-muted transition-fast',
                    expanded() === squad.squad_id ? '' : '-rotate-90',
                  )}
                  aria-hidden="true"
                />
              </Button>
              <Show when={expanded() === squad.squad_id}>
                <ul class="mt-1 flex flex-col gap-1 pl-5">
                  <For
                    each={[...(squad.members ?? [])].toSorted((a, b) => b.cost_usd - a.cost_usd)}
                  >
                    {(member) => (
                      <li class="flex items-center gap-2 text-body">
                        <span
                          class="min-w-0 flex-1 truncate text-code text-fg"
                          title={member.agent_id}
                        >
                          {member.agent_id}
                        </span>
                        <Show when={member.is_leader}>
                          <Badge variant="purple">Lead</Badge>
                        </Show>
                        <span class="shrink-0 tabular-nums text-muted">
                          {formatCompactNumber(member.tokens_in + member.tokens_out)}
                        </span>
                        <span class="shrink-0 tabular-nums text-fg">
                          {formatUsd(member.cost_usd)}
                        </span>
                      </li>
                    )}
                  </For>
                </ul>
              </Show>
            </li>
          )}
        </For>
      </ul>
    </Show>
  );
}

/** Agents / Squads leaderboard with expandable squad member breakdown (Lead badge). */
export function UsageLeaderboardCard(props: {
  readonly analytics: UsageAndErrorAnalytics | null;
}): JSX.Element {
  const [mode, setMode] = createSignal<'agents' | 'squads'>('agents');
  const agents = (): {
    readonly id: string;
    readonly tokens: number;
    readonly cost: number;
    readonly events: number;
  }[] =>
    [...(props.analytics?.by_agent ?? [])]
      .map((entry) => ({
        id: entry.agent_id,
        tokens: entry.tokens_in + entry.tokens_out,
        cost: entry.cost_usd,
        events: entry.events,
      }))
      .toSorted((a, b) => b.cost - a.cost);

  return (
    <div class="flex flex-col gap-3" data-testid="usage-leaderboard">
      <div class="flex flex-wrap items-center justify-between gap-2">
        <SectionLabel as="h3">Agents / Squads leaderboard</SectionLabel>
        <SegmentedControl
          options={[
            { value: 'agents', label: 'Agents' },
            { value: 'squads', label: 'Squads' },
          ]}
          value={mode()}
          onChange={(next) => setMode(next === 'squads' ? 'squads' : 'agents')}
          size="sm"
          aria-label="Leaderboard scope"
          data-testid="usage-leaderboard-mode"
        />
      </div>
      <Show
        when={mode() === 'agents'}
        fallback={<SquadRows squads={props.analytics?.by_squad ?? []} />}
      >
        <Show
          when={agents().length > 0}
          fallback={<EmptyState variant="compact" title="No agent usage yet" />}
        >
          <ul class="surface-card flex flex-col gap-1.5 rounded-card px-3 py-2.5">
            <For each={agents()}>
              {(agent) => (
                <li class="flex items-center gap-2 text-body">
                  <span class="min-w-0 flex-1 truncate text-code text-fg" title={agent.id}>
                    {agent.id}
                  </span>
                  <span class="shrink-0 tabular-nums text-muted">{agent.events} turns</span>
                  <span class="shrink-0 tabular-nums text-muted">
                    {formatCompactNumber(agent.tokens)}
                  </span>
                  <span class="shrink-0 tabular-nums text-fg">{formatUsd(agent.cost)}</span>
                </li>
              )}
            </For>
          </ul>
        </Show>
      </Show>
    </div>
  );
}
