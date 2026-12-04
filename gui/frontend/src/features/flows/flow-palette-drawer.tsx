import { For, Show, splitProps, type JSX } from 'solid-js';
import { Sidebar } from '../../components/layout/sidebar';
import { TruncateTooltip } from '../../components/ui/action-tooltip';
import { Input } from '../../components/ui/input';
import { RowButton } from '../../components/ui/row-button';
import { DEFAULT_SPLIT_WIDTHS, splitPaneKey } from '../../core/constants';
import { cn } from '../../lib/utils';
import type { CatalogAgent, CatalogNativeTool, CatalogSkill } from '../../types/flow';
import { FlowIcon } from './flow-icon';
import { resolveFlowIcon } from './flow-icons';

export interface FlowPaletteDrawerProps {
  readonly open: boolean;
  readonly agents: readonly CatalogAgent[];
  readonly nativeTools: readonly CatalogNativeTool[];
  readonly skills: readonly CatalogSkill[];
  readonly filter: string;
  readonly selectedNodeId: string | null;
  readonly selectedNodeSkills?: readonly string[];
  readonly onFilter: (value: string) => void;
  readonly onAddNode: (
    kind: string,
    title: string,
    extra?: { readonly description?: string; readonly skills?: readonly string[] },
  ) => void;
  readonly onToggleSkill: (skillId: string) => void;
}

export const FLOW_NODE_DND_MIME = 'application/fabrik-flow-node';

function onDragNode(e: DragEvent, kind: string, title: string, description: string): void {
  if (!e.dataTransfer) {
    return;
  }
  e.dataTransfer.setData(FLOW_NODE_DND_MIME, JSON.stringify({ kind, title, description }));
  e.dataTransfer.effectAllowed = 'copy';
}

function agentNodeKind(agentId: string): string {
  return agentId.startsWith('subagent.') ? agentId : `subagent.${agentId}`;
}

export function FlowPaletteDrawer(props: FlowPaletteDrawerProps): JSX.Element {
  const [local] = splitProps(props, [
    'open',
    'agents',
    'nativeTools',
    'skills',
    'filter',
    'selectedNodeId',
    'selectedNodeSkills',
    'onFilter',
    'onAddNode',
    'onToggleSkill',
  ]);
  const q = () => local.filter.trim().toLowerCase();
  const filteredTools = () =>
    local.nativeTools.filter(
      (t) =>
        !q() ||
        t.title.toLowerCase().includes(q()) ||
        t.kind.toLowerCase().includes(q()) ||
        t.description.toLowerCase().includes(q()),
    );
  const triggers = () => filteredTools().filter((t) => t.kind.startsWith('trigger.'));
  const tools = () => filteredTools().filter((t) => !t.kind.startsWith('trigger.'));
  const agents = () =>
    local.agents.filter(
      (a) =>
        !q() ||
        a.title.toLowerCase().includes(q()) ||
        a.id.toLowerCase().includes(q()) ||
        a.category.toLowerCase().includes(q()) ||
        a.description.toLowerCase().includes(q()),
    );
  const skills = () =>
    local.skills.filter(
      (s) =>
        !q() ||
        s.title.toLowerCase().includes(q()) ||
        s.id.toLowerCase().includes(q()) ||
        s.summary.toLowerCase().includes(q()),
    );

  return (
    <Sidebar
      side="left"
      mode="docked"
      open={local.open}
      resizable
      defaultSize={DEFAULT_SPLIT_WIDTHS['flow-palette'] ?? 288}
      minSize={220}
      maxSize={480}
      storageKey={splitPaneKey('flow-palette')}
      ariaLabel="Flow palette"
      class="bg-panel/40"
    >
      <div class="flex min-h-0 flex-1 flex-col overflow-y-auto p-3">
        <Input
          type="search"
          size="sm"
          value={local.filter}
          placeholder="Search tools, agents, skills…"
          class="mb-3 h-8 shrink-0"
          onInput={(e) => local.onFilter(e.currentTarget.value)}
        />
        <p class="mb-3 text-meta">Click or drag onto canvas to add nodes.</p>

        <section class="mb-4">
          <h2 class="mb-2 text-label">Triggers (on:) ({triggers().length})</h2>
          <ul class="flex flex-col gap-1">
            <For each={triggers()}>
              {(tool) => (
                <li>
                  <RowButton
                    draggable={true}
                    aria-label={tool.title}
                    class={cn(
                      'flex w-full cursor-grab items-start gap-2 rounded-control border border-accent/35 bg-card px-2 py-1.5 text-left text-body text-fg transition-colors hover:border-accent active:cursor-grabbing',
                    )}
                    onDragStart={(e) => onDragNode(e, tool.kind, tool.title, tool.description)}
                    onClick={() =>
                      local.onAddNode(tool.kind, tool.title, { description: tool.description })
                    }
                  >
                    <FlowIcon
                      kind={tool.kind}
                      iconClass={resolveFlowIcon(tool.kind, tool.icon)}
                      class="mt-0.5 size-4 shrink-0"
                      toneClass="text-accent-text"
                    />
                    <span class="min-w-0 flex-1">
                      <span class="block truncate text-body-strong">{tool.title}</span>
                      <Show when={tool.description}>
                        <TruncateTooltip
                          title={tool.description}
                          triggerClass="block truncate text-meta"
                        >
                          {tool.description}
                        </TruncateTooltip>
                      </Show>
                    </span>
                    <span class="shrink-0 text-meta">+</span>
                  </RowButton>
                </li>
              )}
            </For>
          </ul>
        </section>

        <section class="mb-4">
          <h2 class="mb-2 text-label">Actions &amp; Control ({tools().length})</h2>
          <ul class="flex flex-col gap-1">
            <For each={tools()}>
              {(tool) => (
                <li>
                  <RowButton
                    draggable={true}
                    aria-label={tool.title}
                    class={cn(
                      'flex w-full cursor-grab items-start gap-2 rounded-control border border-card-line bg-card px-2 py-1.5 text-left text-body text-fg transition-colors hover:border-accent/60 active:cursor-grabbing',
                    )}
                    onDragStart={(e) => onDragNode(e, tool.kind, tool.title, tool.description)}
                    onClick={() =>
                      local.onAddNode(tool.kind, tool.title, { description: tool.description })
                    }
                  >
                    <FlowIcon
                      kind={tool.kind}
                      iconClass={resolveFlowIcon(tool.kind, tool.icon)}
                      class="mt-0.5 size-4 shrink-0"
                      toneClass="text-muted"
                    />
                    <span class="min-w-0 flex-1">
                      <span class="block truncate text-body-strong">{tool.title}</span>
                      <Show when={tool.description}>
                        <TruncateTooltip
                          title={tool.description}
                          triggerClass="block truncate text-meta"
                        >
                          {tool.description}
                        </TruncateTooltip>
                      </Show>
                    </span>
                    <span class="shrink-0 text-meta">+</span>
                  </RowButton>
                </li>
              )}
            </For>
          </ul>
        </section>

        <section class="mb-4">
          <h2 class="mb-2 text-label">Agents ({agents().length})</h2>
          <ul class="flex flex-col gap-1">
            <For each={agents()}>
              {(agent) => (
                <li>
                  <RowButton
                    draggable={true}
                    aria-label={agent.title}
                    class={cn(
                      'flex w-full cursor-grab items-start gap-2 rounded-control border border-card-line bg-card px-2 py-1.5 text-left text-body text-fg transition-colors hover:border-accent/60 active:cursor-grabbing',
                    )}
                    onDragStart={(e) =>
                      onDragNode(e, agentNodeKind(agent.id), agent.title, agent.description)
                    }
                    onClick={() =>
                      local.onAddNode(agentNodeKind(agent.id), agent.title, {
                        description: agent.description,
                      })
                    }
                  >
                    <FlowIcon
                      kind={agent.id}
                      iconClass={resolveFlowIcon(agent.id, agent.icon)}
                      class="mt-0.5 size-4 shrink-0"
                      toneClass="text-muted"
                    />
                    <span class="min-w-0 flex-1">
                      <span class="block truncate text-body-strong">{agent.title}</span>
                      <Show when={agent.description}>
                        <TruncateTooltip
                          title={agent.description}
                          triggerClass="block truncate text-meta"
                        >
                          {agent.description}
                        </TruncateTooltip>
                      </Show>
                    </span>
                    <span class="shrink-0 text-meta">+</span>
                  </RowButton>
                </li>
              )}
            </For>
          </ul>
        </section>

        <section>
          <h2 class="mb-1 text-label">Skills ({skills().length})</h2>
          <p class="mb-2 text-meta">
            {local.selectedNodeId
              ? 'Click to attach/detach on selected node.'
              : 'Click to create an agent with skill.'}
          </p>
          <ul class="flex flex-col gap-1">
            <For each={skills()}>
              {(skill) => {
                const attached = () => local.selectedNodeSkills?.includes(skill.id) ?? false;
                return (
                  <li>
                    <RowButton
                      aria-label={skill.title || skill.id}
                      class={cn(
                        'flex w-full items-start justify-between gap-2 rounded-control border px-2 py-1.5 text-left text-body transition-colors',
                        attached()
                          ? 'border-accent bg-accent/15 text-fg'
                          : 'border-card-line bg-card text-muted hover:border-accent/60 hover:text-fg',
                      )}
                      onClick={() => {
                        if (local.selectedNodeId) {
                          local.onToggleSkill(skill.id);
                        } else {
                          local.onAddNode('subagent.agent', skill.title || skill.id, {
                            description: skill.summary,
                            skills: [skill.id],
                          });
                        }
                      }}
                    >
                      <span class="min-w-0 flex-1">
                        <span class="block truncate text-body-strong">
                          [{skill.id}] {skill.title}
                        </span>
                        <Show when={skill.summary}>
                          <TruncateTooltip
                            title={skill.summary}
                            triggerClass="block truncate text-meta"
                          >
                            {skill.summary}
                          </TruncateTooltip>
                        </Show>
                      </span>
                      <Show when={attached()}>
                        <span class="shrink-0 text-meta font-semibold text-accent-text">ON</span>
                      </Show>
                    </RowButton>
                  </li>
                );
              }}
            </For>
          </ul>
        </section>
      </div>
    </Sidebar>
  );
}
