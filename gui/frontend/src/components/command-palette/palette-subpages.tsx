import { For, Show, createMemo, splitProps, type JSX } from 'solid-js';
import { TruncateTooltip } from '../ui/action-tooltip';
import type { CanvasChatAgentId, ThinkingLevel } from '../../types/canvas';
import { CommandGroup } from '../ui/command/command-group';
import { AgentGlyph, agentGlyphName } from '../ui/agent-glyph';
import { CommandItem } from '../ui/command/command-item';
import { rankPaletteItems } from './palette-ranking';
import {
  PALETTE_AGENT_IDS,
  PALETTE_THINKING_LEVELS,
  type CommandPaletteBoard,
  type CommandPaletteBranch,
  type CommandPaletteModel,
  type PaletteSubPage,
} from './palette-types';

export interface PaletteSubpagesProps {
  readonly subPage: PaletteSubPage;
  readonly search: string;
  readonly recents: readonly string[];
  readonly models?: readonly CommandPaletteModel[];
  readonly activeModel?: string;
  readonly activeAgent?: CanvasChatAgentId;
  readonly activeThinking?: ThinkingLevel;
  readonly branches?: readonly CommandPaletteBranch[];
  readonly activeBranchId?: string | null;
  readonly boards?: readonly CommandPaletteBoard[];
  readonly activeBoardId?: string | null;
  readonly onSelectModel?: (modelId: string) => void;
  readonly onSelectAgent?: (agent: CanvasChatAgentId) => void;
  readonly onSelectThinking?: (thinking: ThinkingLevel) => void;
  readonly onSelectBranch?: (branchId: string) => void;
  readonly onSelectBoard?: (boardId: string) => void;
  readonly onCommitPick: (recentKey: string) => void;
}

const AGENT_ROLES: Readonly<Record<CanvasChatAgentId, string>> = {
  general: 'Default partner — answers directly & sets direction automatically',
  canvas: 'Board ideation, node creation & quick edits',
  discuss: 'Socratic tangent exploration & trade-offs',
  architect: 'System structure, contracts & risk review',
  dispatch: 'Task breakdown & queue execution prep',
  build: 'Direct execution — edits files & runs commands per Access Mode',
};

export function PaletteSubpages(props: PaletteSubpagesProps): JSX.Element {
  const [local] = splitProps(props, [
    'subPage',
    'search',
    'recents',
    'models',
    'activeModel',
    'activeAgent',
    'activeThinking',
    'branches',
    'activeBranchId',
    'boards',
    'activeBoardId',
    'onSelectModel',
    'onSelectAgent',
    'onSelectThinking',
    'onSelectBranch',
    'onSelectBoard',
    'onCommitPick',
  ]);

  const rankedModels = createMemo(() =>
    rankPaletteItems(local.models ?? [], local.search, {
      getText: (m) => `${m.label} ${m.id}`,
      getId: (m) => `model:${m.id}`,
      recents: local.recents,
      limit: 20,
    }),
  );

  const rankedAgents = createMemo(() =>
    rankPaletteItems(PALETTE_AGENT_IDS, local.search, {
      getText: (a) => `${a} ${AGENT_ROLES[a]}`,
      getId: (a) => `agent:${a}`,
      recents: local.recents,
      limit: 10,
    }),
  );

  const rankedThinking = createMemo(() =>
    rankPaletteItems(PALETTE_THINKING_LEVELS, local.search, {
      getText: (t) => t,
      getId: (t) => `thinking:${t}`,
      recents: local.recents,
      limit: 10,
    }),
  );

  const rankedBranches = createMemo(() =>
    rankPaletteItems(local.branches ?? [], local.search, {
      getText: (b) => `${b.name} ${b.status} ${b.id}`,
      getId: (b) => `branch:${b.id}`,
      recents: local.recents,
      limit: 20,
    }),
  );

  const rankedBoards = createMemo(() =>
    rankPaletteItems(local.boards ?? [], local.search, {
      getText: (b) => `${b.title} ${b.id}`,
      getId: (b) => `board:${b.id}`,
      recents: local.recents,
      limit: 20,
    }),
  );

  return (
    <>
      <Show when={local.subPage === 'models'}>
        <CommandGroup heading="Switch model">
          <For each={rankedModels()}>
            {(item) => (
              <CommandItem
                value={`sub-model-${item.id}`}
                onSelect={() => {
                  local.onSelectModel?.(item.id);
                  local.onCommitPick(`model:${item.id}`);
                }}
              >
                <span
                  class="i-mdi-creation-outline size-4 shrink-0 text-muted"
                  aria-hidden="true"
                />
                <TruncateTooltip title={item.label} triggerClass="min-w-0 flex-1 truncate">
                  {item.label || item.id}
                </TruncateTooltip>
                <Show when={item.id !== item.label}>
                  <span class="hidden max-w-44 truncate text-code text-muted sm:inline">
                    {item.id}
                  </span>
                </Show>
                <Show when={item.id === local.activeModel}>
                  <span class="i-mdi-check size-4 shrink-0 text-success" aria-hidden="true" />
                </Show>
              </CommandItem>
            )}
          </For>
        </CommandGroup>
      </Show>

      <Show when={local.subPage === 'agents'}>
        <CommandGroup heading="Switch primary agent">
          <For each={rankedAgents()}>
            {(agent) => (
              <CommandItem
                value={`sub-agent-${agent}`}
                onSelect={() => {
                  local.onSelectAgent?.(agent);
                  local.onCommitPick(`agent:${agent}`);
                }}
              >
                <Show
                  when={agentGlyphName(agent)}
                  fallback={
                    <span
                      class="i-mdi-robot-outline size-4 shrink-0 text-purple"
                      aria-hidden="true"
                    />
                  }
                >
                  {(name) => <AgentGlyph name={name()} class="size-4 shrink-0" />}
                </Show>
                <span class="font-medium capitalize">{agent}</span>
                <span class="min-w-0 flex-1 truncate text-meta">{AGENT_ROLES[agent]}</span>
                <Show when={agent === local.activeAgent}>
                  <span class="i-mdi-check size-4 shrink-0 text-success" aria-hidden="true" />
                </Show>
              </CommandItem>
            )}
          </For>
        </CommandGroup>
      </Show>

      <Show when={local.subPage === 'thinking'}>
        <CommandGroup heading="Switch thinking level">
          <For each={rankedThinking()}>
            {(level) => (
              <CommandItem
                value={`sub-thinking-${level}`}
                onSelect={() => {
                  local.onSelectThinking?.(level);
                  local.onCommitPick(`thinking:${level}`);
                }}
              >
                <span
                  class="i-mdi-head-cog-outline size-4 shrink-0 text-muted"
                  aria-hidden="true"
                />
                <span class="flex-1 capitalize">{level}</span>
                <Show when={level === local.activeThinking}>
                  <span class="i-mdi-check size-4 shrink-0 text-success" aria-hidden="true" />
                </Show>
              </CommandItem>
            )}
          </For>
        </CommandGroup>
      </Show>

      <Show when={local.subPage === 'branches'}>
        <CommandGroup heading="Switch Canvas branch">
          <For each={rankedBranches()}>
            {(branch) => (
              <CommandItem
                value={`sub-branch-${branch.id}`}
                onSelect={() => {
                  local.onSelectBranch?.(branch.id);
                  local.onCommitPick(`branch:${branch.id}`);
                }}
              >
                <span class="i-mdi-source-branch size-4 shrink-0 text-muted" aria-hidden="true" />
                <TruncateTooltip
                  title={branch.name || branch.id}
                  triggerClass="min-w-0 flex-1 truncate"
                >
                  {branch.name || branch.id}
                </TruncateTooltip>
                <span class="rounded-pill border border-line bg-panel px-1.5 py-px text-code text-muted">
                  {branch.status}
                </span>
                <Show when={branch.id === local.activeBranchId}>
                  <span class="i-mdi-check size-4 shrink-0 text-success" aria-hidden="true" />
                </Show>
              </CommandItem>
            )}
          </For>
        </CommandGroup>
      </Show>

      <Show when={local.subPage === 'boards'}>
        <CommandGroup heading="Switch Canvas board">
          <For each={rankedBoards()}>
            {(board) => (
              <CommandItem
                value={`sub-board-${board.id}`}
                onSelect={() => {
                  local.onSelectBoard?.(board.id);
                  local.onCommitPick(`board:${board.id}`);
                }}
              >
                <span
                  class="i-mdi-view-dashboard-outline size-4 shrink-0 text-muted"
                  aria-hidden="true"
                />
                <TruncateTooltip
                  title={board.title || board.id}
                  triggerClass="min-w-0 flex-1 truncate"
                >
                  {board.title || board.id}
                </TruncateTooltip>
                <Show when={board.id === local.activeBoardId}>
                  <span class="i-mdi-check size-4 shrink-0 text-success" aria-hidden="true" />
                </Show>
              </CommandItem>
            )}
          </For>
        </CommandGroup>
      </Show>
    </>
  );
}
