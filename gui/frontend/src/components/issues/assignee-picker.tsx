import { createMemo, createSignal, For, Show, splitProps, type JSX } from 'solid-js';
import type { AgentWorkload } from '../../lib/api';
import type { AssigneeSelection } from '../../lib/api';
import { toneDotClass } from '../../lib/status-tone';
import { cn } from '../../lib/utils';
import { Badge } from '../ui/badge';
import { Button } from '../ui/button';
import { Input } from '../ui/input';
import { PopoverBody, PopoverContent, PopoverRoot, PopoverTrigger } from '../ui/popover';
import { RowButton } from '../ui/row-button';
import { SectionLabel } from '../ui/section-label';

export interface PickerAgent {
  readonly id: string;
  readonly slug: string;
  readonly name: string;
}

export interface PickerSquad {
  readonly id: string;
  readonly slug: string;
  readonly name: string;
  readonly leaderName: string;
}

export interface AssigneePickerProps {
  readonly value: AssigneeSelection;
  readonly agents: readonly PickerAgent[];
  readonly squads: readonly PickerSquad[];
  readonly workloads?: readonly AgentWorkload[];
  readonly projectLeadLabel?: string;
  readonly disabled?: boolean;
  readonly onSelect: (next: AssigneeSelection) => void;
}

export function assigneeDisplayLabel(value: AssigneeSelection): string {
  if (value.type === '' || value.label === '') return 'Unassigned';
  if (value.type === 'human') return value.label;
  if (value.type === 'project_lead') return `Project Lead · ${value.label}`;
  return value.label;
}

function workloadOf(
  workloads: readonly AgentWorkload[] | undefined,
  slug: string,
): AgentWorkload | undefined {
  return workloads?.find((w) => w.slug === slug);
}

function WorkloadDots(props: { readonly workload?: AgentWorkload }): JSX.Element {
  const online = (): boolean => props.workload?.online ?? false;
  const load = (): string => props.workload?.workload ?? 'idle';
  return (
    <span class="flex shrink-0 items-center gap-1" aria-hidden="true">
      <span
        class={cn('size-1.5 rounded-pill', toneDotClass(online() ? 'success' : 'neutral'))}
        title={online() ? 'online' : 'offline'}
      />
      <Show
        when={load() !== 'idle'}
        fallback={
          <span class={cn('size-1.5 rounded-pill', toneDotClass('neutral'))} title="idle" />
        }
      >
        <span
          class={cn(
            'size-1.5 rounded-pill',
            toneDotClass(load() === 'working' ? 'info' : 'warning'),
            load() === 'working' && 'animate-pulse',
          )}
          title={load()}
        />
      </Show>
    </span>
  );
}

function OptionRow(props: {
  readonly label: string;
  readonly sub?: string;
  readonly selected: boolean;
  readonly leading?: JSX.Element;
  readonly trailing?: JSX.Element;
  readonly onPick: () => void;
}): JSX.Element {
  return (
    <RowButton
      type="button"
      onClick={props.onPick}
      aria-selected={props.selected}
      class={cn(
        'w-full items-center gap-2 rounded-control px-2 py-1.5 text-left text-body transition-fast hover:bg-fg/6',
        props.selected && 'bg-accent/12',
      )}
    >
      <Show when={props.leading !== undefined}>{props.leading}</Show>
      <span class="min-w-0 flex-1 truncate font-medium text-fg">{props.label}</span>
      <Show when={props.sub !== undefined && props.sub !== ''}>
        <span class="min-w-0 shrink-0 truncate text-meta text-muted">{props.sub}</span>
      </Show>
      <Show when={props.trailing !== undefined}>{props.trailing}</Show>
      <Show when={props.selected}>
        <span class="i-mdi-check size-3.5 shrink-0 text-accent-text" aria-hidden="true" />
      </Show>
    </RowButton>
  );
}

/**
 * Interactive assignee picker: Unassigned, Human, Agent (online + workload
 * dots), Squad (Lead badge), or Project Lead.
 */
export function AssigneePicker(props: AssigneePickerProps): JSX.Element {
  const [local] = splitProps(props, [
    'value',
    'agents',
    'squads',
    'workloads',
    'projectLeadLabel',
    'disabled',
    'onSelect',
  ]);
  const [open, setOpen] = createSignal(false);
  const [query, setQuery] = createSignal('');

  const filteredAgents = createMemo((): readonly PickerAgent[] => {
    const q = query().trim().toLowerCase();
    if (q === '') return local.agents;
    return local.agents.filter(
      (a) => a.name.toLowerCase().includes(q) || a.slug.toLowerCase().includes(q),
    );
  });

  const filteredSquads = createMemo((): readonly PickerSquad[] => {
    const q = query().trim().toLowerCase();
    if (q === '') return local.squads;
    return local.squads.filter(
      (s) => s.name.toLowerCase().includes(q) || s.slug.toLowerCase().includes(q),
    );
  });

  const pick = (next: AssigneeSelection): void => {
    local.onSelect(next);
    setOpen(false);
    setQuery('');
  };

  const isSelected = (type: string, id: string): boolean =>
    local.value.type === type && local.value.id === id;

  return (
    <PopoverRoot open={open()} onOpenChange={setOpen}>
      <PopoverTrigger
        as={Button}
        variant="secondary"
        size="sm"
        disabled={local.disabled}
        class="h-7 max-w-full gap-1.5 px-2 text-body"
        aria-label="Change assignee"
      >
        <span class="i-mdi-account-outline size-3.5 shrink-0 text-muted" aria-hidden="true" />
        <span class="min-w-0 flex-1 truncate text-left font-medium">
          {assigneeDisplayLabel(local.value)}
        </span>
        <span class="i-mdi-chevron-down size-3.5 shrink-0 text-muted" aria-hidden="true" />
      </PopoverTrigger>
      <PopoverContent size="md" class="max-h-80 overflow-y-auto">
        <PopoverBody class="flex flex-col gap-1">
          <Input
            aria-label="Filter assignees"
            placeholder="Filter agents & squads…"
            value={query()}
            onInput={(e) => setQuery(e.currentTarget.value)}
            class="mb-1 h-7 text-body"
          />
          <OptionRow
            label="Unassigned"
            sub="no owner"
            selected={local.value.type === ''}
            leading={
              <span
                class="flex size-5 shrink-0 items-center justify-center rounded-pill bg-fg/8"
                aria-hidden="true"
              >
                <span class="i-mdi-account-off-outline size-3 text-muted" />
              </span>
            }
            onPick={() => pick({ type: '', id: '', label: 'Unassigned' })}
          />
          <OptionRow
            label="Human"
            sub="you"
            selected={local.value.type === 'human'}
            leading={
              <span
                class="flex size-5 shrink-0 items-center justify-center rounded-pill bg-accent/12 text-accent-text"
                aria-hidden="true"
              >
                <span class="i-mdi-account size-3" />
              </span>
            }
            onPick={() => pick({ type: 'human', id: 'me', label: 'Human' })}
          />
          <Show when={filteredAgents().length > 0}>
            <SectionLabel>Agents</SectionLabel>
            <For each={filteredAgents()}>
              {(agent) => (
                <OptionRow
                  label={agent.name}
                  sub={`@${agent.slug}`}
                  selected={isSelected('agent', agent.slug)}
                  leading={<WorkloadDots workload={workloadOf(local.workloads, agent.slug)} />}
                  onPick={() => pick({ type: 'agent', id: agent.slug, label: agent.name })}
                />
              )}
            </For>
          </Show>
          <Show when={filteredSquads().length > 0}>
            <SectionLabel>Squads</SectionLabel>
            <For each={filteredSquads()}>
              {(squad) => (
                <OptionRow
                  label={squad.name}
                  sub={`@${squad.slug}`}
                  selected={isSelected('squad', squad.slug)}
                  leading={
                    <span
                      class="flex size-5 shrink-0 items-center justify-center rounded-pill bg-purple/12 text-purple"
                      aria-hidden="true"
                    >
                      <span class="i-mdi-account-group size-3" />
                    </span>
                  }
                  trailing={
                    <Badge variant="purple" class="shrink-0">
                      Lead · {squad.leaderName}
                    </Badge>
                  }
                  onPick={() => pick({ type: 'squad', id: squad.slug, label: squad.name })}
                />
              )}
            </For>
          </Show>
          <SectionLabel>Project</SectionLabel>
          <OptionRow
            label="Project Lead"
            sub={local.projectLeadLabel ?? 'from settings'}
            selected={local.value.type === 'project_lead'}
            leading={
              <span
                class="flex size-5 shrink-0 items-center justify-center rounded-pill bg-warning/12 text-warning"
                aria-hidden="true"
              >
                <span class="i-mdi-star-outline size-3" />
              </span>
            }
            onPick={() =>
              pick({
                type: 'project_lead',
                id: 'project_lead',
                label: local.projectLeadLabel ?? 'Project Lead',
              })
            }
          />
        </PopoverBody>
      </PopoverContent>
    </PopoverRoot>
  );
}
