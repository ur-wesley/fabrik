import { For, Show, createEffect, createMemo, createSignal, splitProps, type JSX } from 'solid-js';
import { cn } from '../../lib/utils';
import { Badge } from '../../components/ui/badge';
import { FastTip, TruncateTooltip } from '../../components/ui/action-tooltip';
import {
  CANVAS_CHAT_AGENTS,
  type CanvasChatAgentId,
  type CanvasChatAgentOption,
} from '../../types/canvas';
import { api, type TeamAgent, type TeamSquad } from '../../lib/api';
import { Kbd } from '../../components/ui/kbd';
import { canvasChatAgentIcon } from '../../types/canvas';
import { Command, CommandItem, CommandList } from '../../components/ui/command';
import { PopoverContent, PopoverRoot, PopoverTrigger } from '../../components/ui/popover';
import {
  AgentGlyph,
  agentGlyphForHandle,
  type AgentGlyphName,
} from '../../components/ui/agent-glyph';

export interface AgentPickerPopoverProps {
  readonly agent: CanvasChatAgentId;
  readonly onAgentChange: (value: CanvasChatAgentId) => void;
  readonly disabled?: boolean;
  readonly onCloseFocusInput?: () => void;
  /** Selected teammate ref: `agent:<slug>` or `squad:<slug>`, null for plain modes. */
  readonly teammateRef?: string | null;
  readonly onTeammateChange?: (ref: string | null) => void;
}

function scopeBadgeClass(tone: CanvasChatAgentOption['tone']): string {
  if (tone === 'purple') {
    return 'border-purple/30 bg-purple-bg text-purple';
  }
  if (tone === 'success') {
    return 'border-success/30 bg-success-bg text-success';
  }
  if (tone === 'accent') {
    return 'border-accent/30 bg-accent-bg text-accent-text';
  }
  return 'border-line bg-panel text-muted';
}

export function cycleCanvasAgent(current: CanvasChatAgentId): CanvasChatAgentId {
  const idx = CANVAS_CHAT_AGENTS.findIndex((entry) => entry.id === current);
  const next = CANVAS_CHAT_AGENTS[(idx + 1) % CANVAS_CHAT_AGENTS.length];
  return next !== undefined ? next.id : 'build';
}

export function teamAgentGlyph(
  agent: Pick<TeamAgent, 'slug' | 'builtin_template' | 'name'>,
): AgentGlyphName | null {
  return (
    agentGlyphForHandle(agent.slug) ??
    agentGlyphForHandle(agent.builtin_template) ??
    agentGlyphForHandle(agent.name)
  );
}

export function parseTeammateRef(
  ref: string | null | undefined,
): { kind: 'agent' | 'squad'; slug: string } | null {
  if (ref === null || ref === undefined || ref === '') {
    return null;
  }
  const [kind, ...rest] = ref.split(':');
  const slug = rest.join(':').trim();
  if ((kind === 'agent' || kind === 'squad') && slug !== '') {
    return { kind, slug };
  }
  return null;
}

export function AgentPickerPopover(props: AgentPickerPopoverProps): JSX.Element {
  const [local] = splitProps(props, [
    'agent',
    'onAgentChange',
    'disabled',
    'onCloseFocusInput',
    'teammateRef',
    'onTeammateChange',
  ]);
  let contentRef: HTMLDivElement | undefined;
  const [open, setOpen] = createSignal(false);
  // cmdk highlight; reset to the current agent each time the picker opens.
  const [highlighted, setHighlighted] = createSignal<string>('');
  // Set on select/Escape so focus returns to the composer input instead of the trigger.
  let restoreInputFocus = false;
  const [agents, setAgents] = createSignal<readonly TeamAgent[]>([]);
  const [squads, setSquads] = createSignal<readonly TeamSquad[]>([]);
  const [teamsLoaded, setTeamsLoaded] = createSignal(false);

  const teammate = () => parseTeammateRef(local.teammateRef ?? null);

  const teammateLabel = createMemo(() => {
    const parsed = teammate();
    if (parsed === null) {
      return null;
    }
    if (parsed.kind === 'agent') {
      const found = agents().find((a) => a.slug === parsed.slug);
      return found?.name ?? parsed.slug;
    }
    const found = squads().find((s) => s.slug === parsed.slug);
    return found?.name ?? parsed.slug;
  });

  const leadName = (squad: TeamSquad): string => {
    const lead = agents().find((a) => a.id === squad.leader_id);
    return lead?.name ?? lead?.slug ?? 'Unassigned';
  };

  const selectedTeammateGlyph = (): AgentGlyphName | null => {
    const parsed = teammate();
    if (parsed === null || parsed.kind !== 'agent') {
      return null;
    }
    const found = agents().find((a) => a.slug === parsed.slug);
    return found !== undefined ? teamAgentGlyph(found) : agentGlyphForHandle(parsed.slug);
  };

  const ensureTeams = (): void => {
    if (teamsLoaded()) {
      return;
    }
    setTeamsLoaded(true);
    void api.listAgents(false).then((result) => {
      if (result.isOk()) {
        setAgents(result.value);
      }
    });
    void api.listSquads(false).then((result) => {
      if (result.isOk()) {
        setSquads(result.value);
      }
    });
  };

  createEffect(() => {
    if (open()) {
      ensureTeams();
    }
  });

  const currentOption = (): CanvasChatAgentOption => {
    const matched = CANVAS_CHAT_AGENTS.find((entry) => entry.id === local.agent);
    if (matched !== undefined) return matched;
    const first = CANVAS_CHAT_AGENTS[0];
    if (first !== undefined) return first;
    return {
      id: 'discuss',
      label: 'Discuss',
      scope: 'ping-pong',
      tone: 'purple',
      desc: '',
    };
  };

  const handleOpenChange = (next: boolean): void => {
    if (next) {
      restoreInputFocus = false;
      setHighlighted(local.teammateRef ?? local.agent);
    }
    setOpen(next);
  };

  const selectAgent = (id: CanvasChatAgentId): void => {
    restoreInputFocus = true;
    local.onTeammateChange?.(null);
    local.onAgentChange(id);
    setOpen(false);
  };

  const selectTeammate = (ref: string): void => {
    restoreInputFocus = true;
    local.onTeammateChange?.(ref);
    setOpen(false);
  };

  // cmdk only reacts to keys while focus is inside its root; with no search input
  // there is nothing else to focus, so move focus onto the root when opening.
  const focusCommandRoot = (): void => {
    const root = contentRef?.querySelector<HTMLElement>('[cmdk-root]');
    if (root === null || root === undefined) return;
    root.tabIndex = -1;
    root.focus();
  };

  const triggerLabel = (): string =>
    teammateLabel() ?? `${currentOption().label} (${currentOption().scope})`;

  return (
    <div class="relative shrink-0">
      <PopoverRoot open={open()} onOpenChange={handleOpenChange} placement="top-start" gutter={8}>
        <FastTip
          label={`${triggerLabel()} · Shift+Tab to cycle`}
          disabled={local.disabled === true}
          triggerClass="inline-flex shrink-0"
        >
          <PopoverTrigger
            aria-label="Select primary agent"
            disabled={local.disabled === true}
            class={cn(
              'flex h-control-md cursor-pointer items-center gap-1 rounded-control border border-transparent px-2 text-meta font-medium text-muted transition-fast hover:bg-panel hover:text-fg disabled:cursor-not-allowed disabled:opacity-50',
              open() && 'bg-panel text-fg',
            )}
          >
            <Show
              when={selectedTeammateGlyph()}
              fallback={
                <span
                  class={cn(canvasChatAgentIcon(currentOption().id), 'size-3.5 shrink-0')}
                  aria-hidden="true"
                />
              }
            >
              {(name) => <AgentGlyph name={name()} class="size-3.5 shrink-0" />}
            </Show>
            <span class="hidden @md/composer:inline">
              {teammateLabel() ?? currentOption().label}
            </span>
            <Show when={teammate() !== null}>
              <Badge variant="purple" class="hidden @md/composer:inline-flex">
                {teammate()?.kind === 'squad' ? 'squad' : 'teammate'}
              </Badge>
            </Show>
            <span class="i-mdi-chevron-down size-3 shrink-0 opacity-60" aria-hidden="true" />
          </PopoverTrigger>
        </FastTip>

        <PopoverContent
          size="sm"
          class="gap-1 overflow-hidden p-1"
          onOpenAutoFocus={(event: Event) => {
            event.preventDefault();
            focusCommandRoot();
          }}
          onEscapeKeyDown={() => {
            restoreInputFocus = true;
          }}
          onCloseAutoFocus={(event: Event) => {
            if (!restoreInputFocus) return;
            event.preventDefault();
            local.onCloseFocusInput?.();
          }}
        >
          <div
            ref={(el) => {
              contentRef = el;
            }}
            class="flex min-h-0 flex-col"
          >
            <div class="flex items-center justify-between px-2 py-1">
              <span class="font-mono text-label">Primary Agent</span>
              <Kbd combo="Shift+Tab" />
            </div>
            <Command
              label="Primary agents"
              shouldFilter={false}
              value={highlighted()}
              onValueChange={(value) => {
                setHighlighted(value);
              }}
            >
              <CommandList class="max-h-80 overflow-y-auto p-0">
                <p class="px-2 pb-0.5 pt-1 text-label">Modes</p>
                <For each={CANVAS_CHAT_AGENTS}>
                  {(entry) => (
                    <CommandItem
                      value={entry.id}
                      keywords={[entry.label, entry.scope]}
                      onSelect={() => {
                        selectAgent(entry.id);
                      }}
                      class={cn(
                        'items-start rounded-card py-1.5',
                        entry.id === local.agent && teammate() === null && 'bg-panel/80',
                      )}
                    >
                      <span
                        class={cn(canvasChatAgentIcon(entry.id), 'mt-0.5 size-4 shrink-0')}
                        aria-hidden="true"
                      />
                      <span class="min-w-0 flex-1">
                        <span class="flex items-center gap-1.5">
                          <span class="text-meta font-semibold text-fg">{entry.label}</span>
                          <span
                            class={cn(
                              'rounded-pill border px-1.5 py-px text-code',
                              scopeBadgeClass(entry.tone),
                            )}
                          >
                            {entry.scope}
                          </span>
                        </span>
                        <TruncateTooltip
                          title={`${entry.label} — ${entry.desc}`}
                          triggerClass="mt-0.5 block truncate text-meta"
                        >
                          {entry.desc}
                        </TruncateTooltip>
                      </span>
                      <Show when={entry.id === local.agent && teammate() === null}>
                        <span
                          class="i-mdi-check mt-0.5 size-3.5 shrink-0 text-accent"
                          aria-hidden="true"
                        />
                      </Show>
                    </CommandItem>
                  )}
                </For>
                <Show when={agents().length > 0}>
                  <p class="px-2 pb-0.5 pt-2 text-label">Teammates</p>
                </Show>
                <For each={agents()}>
                  {(agent) => {
                    const ref = () => `agent:${agent.slug}`;
                    return (
                      <CommandItem
                        value={ref()}
                        keywords={[agent.name, agent.slug, agent.description]}
                        onSelect={() => {
                          selectTeammate(ref());
                        }}
                        class={cn(
                          'items-start rounded-card py-1.5',
                          ref() === local.teammateRef && 'bg-panel/80',
                        )}
                      >
                        <Show
                          when={teamAgentGlyph(agent)}
                          fallback={
                            <span
                              class="i-mdi-robot-outline mt-0.5 size-4 shrink-0 text-accent"
                              aria-hidden="true"
                            />
                          }
                        >
                          {(name) => <AgentGlyph name={name()} class="mt-0.5 size-4 shrink-0" />}
                        </Show>
                        <span class="min-w-0 flex-1">
                          <span class="flex items-center gap-1.5">
                            <span class="text-meta font-semibold text-fg">{agent.name}</span>
                            <span class="rounded-pill border border-line bg-panel px-1.5 py-px text-code text-muted">
                              {agent.slug}
                            </span>
                          </span>
                          <Show when={agent.description !== ''}>
                            <TruncateTooltip
                              title={agent.description}
                              triggerClass="mt-0.5 block truncate text-meta"
                            >
                              {agent.description}
                            </TruncateTooltip>
                          </Show>
                        </span>
                        <Show when={ref() === local.teammateRef}>
                          <span
                            class="i-mdi-check mt-0.5 size-3.5 shrink-0 text-accent"
                            aria-hidden="true"
                          />
                        </Show>
                      </CommandItem>
                    );
                  }}
                </For>
                <Show when={squads().length > 0}>
                  <p class="px-2 pb-0.5 pt-2 text-label">Squads</p>
                </Show>
                <For each={squads()}>
                  {(squad) => {
                    const ref = () => `squad:${squad.slug}`;
                    return (
                      <CommandItem
                        value={ref()}
                        keywords={[squad.name, squad.slug, squad.description]}
                        onSelect={() => {
                          selectTeammate(ref());
                        }}
                        class={cn(
                          'items-start rounded-card py-1.5',
                          ref() === local.teammateRef && 'bg-panel/80',
                        )}
                      >
                        <span
                          class="i-mdi-account-group-outline mt-0.5 size-4 shrink-0 text-purple"
                          aria-hidden="true"
                        />
                        <span class="min-w-0 flex-1">
                          <span class="flex items-center gap-1.5">
                            <span class="text-meta font-semibold text-fg">{squad.name}</span>
                            <Badge variant="purple">lead: {leadName(squad)}</Badge>
                          </span>
                          <Show when={squad.description !== ''}>
                            <TruncateTooltip
                              title={squad.description}
                              triggerClass="mt-0.5 block truncate text-meta"
                            >
                              {squad.description}
                            </TruncateTooltip>
                          </Show>
                        </span>
                        <Show when={ref() === local.teammateRef}>
                          <span
                            class="i-mdi-check mt-0.5 size-3.5 shrink-0 text-accent"
                            aria-hidden="true"
                          />
                        </Show>
                      </CommandItem>
                    );
                  }}
                </For>
              </CommandList>
            </Command>
          </div>
        </PopoverContent>
      </PopoverRoot>
    </div>
  );
}
