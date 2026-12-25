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
import { TruncateTip } from '../../../components/ui/action-tooltip';
import { Badge, type BadgeVariant } from '../../../components/ui/badge';
import { EmptyState } from '../../../components/ui/empty-state';
import { IconButton } from '../../../components/ui/icon-button';
import { Input } from '../../../components/ui/input';
import { SegmentedControl } from '../../../components/ui/segmented-control';
import { Spinner } from '../../../components/ui/spinner';
import { Switch } from '../../../components/ui/switch';
import { api } from '../../../lib/api';
import { BUILD_SUBAGENTS, type BuildSubagentId } from '../../../lib/build-orchestration';
import { resetToolOverrides } from './chat-tools-config';
import { createAsyncDecisionPreset } from '../../../lib/decision-machine';
import { cn } from '../../../lib/utils';
import type {
  CanvasACPSession,
  CanvasChatMCPStatus,
  CanvasChatSessionToolsState,
  CanvasChatSkillStatus,
} from '../../../types/canvas';
import {
  applyClientToolsOverrides,
  applySubagentModelOverride,
  applyToolsConfigOverride,
  parseToolsConfigJSON,
} from './chat-context-helpers';
import { ChatContextMCPRow } from './chat-context-mcp-row';
import { ChatContextSection } from './chat-context-section';
import { ChatContextSubagentsSection } from './chat-context-subagents-section';

export interface ChatContextToolsProps {
  readonly sessionId: string | null;
  readonly repoPath: string | null;
  readonly toolsConfigJSON: string;
  readonly refreshNonce?: number;
  readonly recheckNonce?: number;
  readonly onDraftToolsConfigChange?: (nextJSON: string) => void;
  readonly onSessionUpdated?: (session: CanvasACPSession) => void;
  readonly onMcpServersChange?: (servers: readonly CanvasChatMCPStatus[]) => void;
  readonly onSummaryChange?: (summary: {
    readonly activeSkills: number;
    readonly activeMCP: number;
    readonly overrideCount: number;
  }) => void;
  /** T3 chat frame mode: only subagents are relevant without the classic composer. */
  readonly t3Mode?: boolean;
}

type ToolsFilter = 'all' | 'mcp' | 'skills' | 'subagents';

function skillScopeVariant(scope: string): BadgeVariant {
  if (scope === 'workspace') {
    return 'success';
  }
  if (scope === 'user') {
    return 'info';
  }
  return 'neutral';
}

const SKILL_SCOPE_RANK: Readonly<Record<string, number>> = {
  workspace: 0,
  user: 1,
  fabrik: 2,
};

function skillScopeRank(scope: string): number {
  return SKILL_SCOPE_RANK[scope] ?? 3;
}

function isToolsFilter(value: string): value is ToolsFilter {
  return value === 'all' || value === 'mcp' || value === 'skills' || value === 'subagents';
}

export function ChatContextTools(props: ChatContextToolsProps): JSX.Element {
  const [local] = splitProps(props, [
    'sessionId',
    'repoPath',
    'toolsConfigJSON',
    'refreshNonce',
    'recheckNonce',
    'onDraftToolsConfigChange',
    'onSessionUpdated',
    'onMcpServersChange',
    'onSummaryChange',
    't3Mode',
  ]);

  const [open, setOpen] = createSignal(true);
  const [query, setQuery] = createSignal('');
  const [filter, setFilter] = createSignal<ToolsFilter>('all');
  const [optimisticConfig, setOptimisticConfig] = createSignal<string | null>(null);
  const [recheckedState, setRecheckedState] = createSignal<CanvasChatSessionToolsState | null>(
    null,
  );
  const [saving, setSaving] = createSignal(false);
  const [retryingMCP, setRetryingMCP] = createSignal<string | null>(null);

  const toolsMachine = createAsyncDecisionPreset<
    { readonly sessionId: string; readonly repoPath: string; readonly nonce: number },
    CanvasChatSessionToolsState
  >({
    id: 'chat-context-tools:load',
    run: async ({ sessionId, repoPath }) => {
      const res = await api.canvasChatGetSessionTools(sessionId, repoPath);
      if (!res.isOk()) {
        throw new Error(res.error.message);
      }
      return res.value;
    },
  });

  createEffect(() => {
    const sid = (local.sessionId ?? '').trim();
    const repo = (local.repoPath ?? '').trim();
    const nonce = local.refreshNonce ?? 0;
    setOptimisticConfig(null);
    setRecheckedState(null);
    toolsMachine.send({
      type: 'LOAD',
      input: { sessionId: sid, repoPath: repo, nonce },
      force: true,
    });
  });

  const effectiveConfigJSON = (): string => optimisticConfig() ?? local.toolsConfigJSON;

  const resolvedState = createMemo<CanvasChatSessionToolsState | null>(() => {
    const raw = recheckedState() ?? toolsMachine.context().data;
    if (raw === null) {
      return null;
    }
    return applyClientToolsOverrides(raw, effectiveConfigJSON());
  });

  const skills = createMemo<readonly CanvasChatSkillStatus[]>(() => resolvedState()?.skills ?? []);

  /**
   * Deterministic skills order: scope priority, then title. `enabled` is
   * deliberately not part of the key, so toggling a skill never moves its row.
   */
  const sortedSkills = createMemo<readonly CanvasChatSkillStatus[]>(() =>
    skills().toSorted((a, b) => {
      const byScope = skillScopeRank(a.scope) - skillScopeRank(b.scope);
      if (byScope !== 0) {
        return byScope;
      }
      return (a.title || a.id).localeCompare(b.title || b.id, undefined, { sensitivity: 'base' });
    }),
  );

  const mcpServers = createMemo<readonly CanvasChatMCPStatus[]>(() => resolvedState()?.mcp ?? []);
  const discoveryWarnings = createMemo<readonly string[]>(
    () => resolvedState()?.discovery_warnings ?? [],
  );
  const subagentOverrides = createMemo<Readonly<Record<string, string>>>(
    () => parseToolsConfigJSON(effectiveConfigJSON()).subagentModels,
  );

  const activeSkillsCount = createMemo(() => skills().filter((s) => s.enabled).length);
  const activeMCPCount = createMemo(() => mcpServers().filter((m) => m.enabled).length);
  const overrideCount = createMemo(
    () =>
      skills().filter((s) => s.overridden).length +
      mcpServers().filter((m) => m.overridden).length +
      Object.keys(subagentOverrides()).length,
  );

  const sectionSummary = (): string =>
    `${activeMCPCount()}/${mcpServers().length} MCP · ${activeSkillsCount()}/${skills().length} skills`;

  createEffect(() => {
    local.onSummaryChange?.({
      activeSkills: activeSkillsCount(),
      activeMCP: activeMCPCount(),
      overrideCount: overrideCount(),
    });
  });

  createEffect(() => {
    if (resolvedState() !== null) {
      local.onMcpServersChange?.(mcpServers());
    }
  });

  const filteredMCP = createMemo(() => {
    const q = query().trim().toLowerCase();
    if (q === '') {
      return mcpServers();
    }
    return mcpServers().filter(
      (item) =>
        item.name.toLowerCase().includes(q) ||
        item.source.toLowerCase().includes(q) ||
        item.transport.toLowerCase().includes(q),
    );
  });

  const filteredSkills = createMemo(() => {
    const q = query().trim().toLowerCase();
    if (q === '') {
      return sortedSkills();
    }
    return sortedSkills().filter(
      (item) =>
        item.id.toLowerCase().includes(q) ||
        item.title.toLowerCase().includes(q) ||
        item.description.toLowerCase().includes(q) ||
        item.scope.toLowerCase().includes(q),
    );
  });

  const loading = (): boolean =>
    toolsMachine.status() === 'loading' || toolsMachine.status() === 'revalidating';
  const loadError = (): string | null => toolsMachine.context().error;

  const commitConfig = async (nextJSON: string): Promise<void> => {
    const sid = (local.sessionId ?? '').trim();
    const repo = (local.repoPath ?? '').trim();
    if (sid === '') {
      setOptimisticConfig(nextJSON);
      local.onDraftToolsConfigChange?.(nextJSON);
      return;
    }
    const prevJSON = effectiveConfigJSON();
    setOptimisticConfig(nextJSON);
    setSaving(true);
    const res = await api.canvasChatSetSessionTools(sid, repo, nextJSON);
    setSaving(false);
    if (!res.isOk()) {
      setOptimisticConfig(prevJSON);
      toast.error(`Tools update failed: ${res.error.message}`);
      return;
    }
    setOptimisticConfig(null);
    local.onSessionUpdated?.(res.value);
    toolsMachine.send({
      type: 'LOAD',
      input: { sessionId: sid, repoPath: repo, nonce: local.refreshNonce ?? 0 },
      force: true,
    });
  };

  const handleToggleMCP = (item: CanvasChatMCPStatus, nextEnabled: boolean): void => {
    if (!item.available) {
      return;
    }
    const nextJSON = applyToolsConfigOverride({
      raw: effectiveConfigJSON(),
      kind: 'mcp',
      key: item.name,
      nextEnabled,
      defaultEnabled: item.default_enabled,
    });
    void commitConfig(nextJSON);
  };

  const handleRetryMCP = async (item: CanvasChatMCPStatus | null): Promise<void> => {
    const sid = (local.sessionId ?? '').trim();
    const repo = (local.repoPath ?? '').trim();
    const targetName = item?.name ?? '';
    setRetryingMCP(targetName === '' ? '*' : targetName);
    const res = await api.canvasChatRecheckSessionMCP(sid, repo, targetName);
    setRetryingMCP(null);
    if (!res.isOk()) {
      toast.error(`Retry failed: ${res.error.message}`);
      return;
    }
    setRecheckedState(res.value);
    if (item === null) {
      toast.success('MCP servers rechecked');
      return;
    }
    const recheckedItem = res.value.mcp?.find((m) => m.name === item.name);
    if (recheckedItem?.available === true) {
      toast.success(`${item.name} connected`);
      return;
    }
    const reason = recheckedItem?.error ?? '';
    toast.error(`${item.name} still unavailable`, {
      description: reason !== '' ? reason : undefined,
    });
  };

  createEffect(
    on(
      () => local.recheckNonce ?? 0,
      (nonce) => {
        if (nonce > 0) {
          void handleRetryMCP(null);
        }
      },
      { defer: true },
    ),
  );

  const handleToggleSkill = (item: CanvasChatSkillStatus, nextEnabled: boolean): void => {
    const nextJSON = applyToolsConfigOverride({
      raw: effectiveConfigJSON(),
      kind: 'skills',
      key: item.id,
      nextEnabled,
      defaultEnabled: item.default_enabled,
    });
    void commitConfig(nextJSON);
  };

  const handleReset = (): void => {
    void commitConfig(resetToolOverrides(effectiveConfigJSON()));
  };

  const handleSubagentModelChange = (
    agent: BuildSubagentId,
    nextModel: string,
    globalDefault: string,
  ): void => {
    const raw = effectiveConfigJSON();
    void commitConfig(applySubagentModelOverride({ raw, agent, nextModel, globalDefault }));
  };

  const totalItems = (): number => skills().length + mcpServers().length + BUILD_SUBAGENTS.length;

  return (
    <ChatContextSection
      title={local.t3Mode === true ? 'Subagents' : 'Tools & Subagents'}
      ariaLabel="Session tools and subagents"
      summary={sectionSummary()}
      open={open()}
      onOpenChange={setOpen}
      actions={
        <>
          <Show when={loading() || saving()}>
            <Spinner size="sm" class="text-muted" />
          </Show>
          <Show when={overrideCount() > 0}>
            <IconButton
              icon="i-mdi-restore"
              label="Reset session tool and subagent overrides"
              size="sm"
              disabled={saving()}
              onClick={handleReset}
            />
          </Show>
        </>
      }
    >
      <div class="flex flex-col gap-2 rounded-card border border-card-line bg-card px-2.5 py-2">
        <Show when={loadError() !== null}>
          <p role="alert" class="text-meta text-danger">
            {loadError() ?? ''}
          </p>
        </Show>

        <Show when={discoveryWarnings().length > 0}>
          <div
            role="status"
            class="flex flex-col gap-0.5 rounded-control border border-warning/30 bg-warning-bg px-2 py-1 text-dense text-warning"
          >
            <For each={discoveryWarnings()}>
              {(warning) => <span class="truncate">{warning}</span>}
            </For>
          </div>
        </Show>

        <Show when={local.t3Mode !== true && totalItems() > 6}>
          <div class="flex flex-col gap-1.5">
            <Input
              type="text"
              size="sm"
              value={query()}
              onInput={(e) => setQuery(e.currentTarget.value)}
              placeholder="Filter skills, MCP & subagents…"
              aria-label="Filter skills, MCP servers and subagents"
            />
            <SegmentedControl
              size="sm"
              fullWidth
              aria-label="Filter tool type"
              value={filter()}
              onChange={(next) => {
                if (isToolsFilter(next)) {
                  setFilter(next);
                }
              }}
              options={[
                { value: 'all', label: `All (${totalItems()})` },
                { value: 'mcp', label: `MCP (${mcpServers().length})` },
                { value: 'skills', label: `Skills (${skills().length})` },
                { value: 'subagents', label: `Agents (${BUILD_SUBAGENTS.length})` },
              ]}
            />
          </div>
        </Show>

        <Show when={local.t3Mode !== true && (filter() === 'all' || filter() === 'mcp')}>
          <div class="flex flex-col gap-1">
            <div class="flex items-center justify-between gap-1 text-dense text-muted">
              <h4 class="m-0 text-meta font-medium text-muted">MCP Servers</h4>
              <div class="flex items-center gap-1">
                <span class="font-mono tabular-nums">
                  {activeMCPCount()} / {mcpServers().length} on
                </span>
                <IconButton
                  icon={retryingMCP() === '*' ? undefined : 'i-mdi-refresh'}
                  label="Recheck all MCP servers"
                  size="sm"
                  disabled={retryingMCP() !== null}
                  onClick={() => void handleRetryMCP(null)}
                >
                  <Show when={retryingMCP() === '*'}>
                    <Spinner size="sm" class="text-muted" />
                  </Show>
                </IconButton>
              </div>
            </div>
            <Show
              when={filteredMCP().length > 0}
              fallback={<EmptyState variant="compact" title="No matching MCP servers" />}
            >
              <ul class="divide-y divide-line-subtle" aria-label="Session MCP servers">
                <For each={filteredMCP()}>
                  {(item) => (
                    <ChatContextMCPRow
                      item={item}
                      repoPath={(local.repoPath ?? '').trim()}
                      saving={saving()}
                      retrying={retryingMCP() === item.name}
                      anyRetrying={retryingMCP() !== null}
                      onToggle={handleToggleMCP}
                      onRetry={(target) => void handleRetryMCP(target)}
                    />
                  )}
                </For>
              </ul>
            </Show>
          </div>
        </Show>

        <Show when={local.t3Mode !== true && (filter() === 'all' || filter() === 'skills')}>
          <div
            class={cn(
              'flex flex-col gap-1',
              filter() === 'all' && 'border-t border-line-subtle pt-2',
            )}
          >
            <div class="flex items-center justify-between text-dense text-muted">
              <h4 class="m-0 text-meta font-medium text-muted">Skills</h4>
              <span class="font-mono tabular-nums">
                {activeSkillsCount()} / {skills().length} on
              </span>
            </div>
            <Show
              when={filteredSkills().length > 0}
              fallback={<EmptyState variant="compact" title="No matching skills" />}
            >
              <ul
                class="max-h-56 divide-y divide-line-subtle overflow-y-auto pr-0.5"
                aria-label="Session skills"
              >
                <For each={filteredSkills()}>
                  {(item) => (
                    <li class="flex items-center justify-between gap-2 py-1.5">
                      <div class="flex min-w-0 flex-1 flex-col gap-0.5">
                        <div class="flex items-center gap-1.5">
                          <Show when={item.overridden}>
                            <span
                              class="size-1.5 shrink-0 rounded-pill bg-accent"
                              aria-hidden="true"
                            />
                          </Show>
                          <TruncateTip
                            title={
                              item.description !== ''
                                ? `${item.title} — ${item.description}`
                                : item.id
                            }
                            triggerClass="min-w-0 truncate text-body text-fg"
                          >
                            {item.title || item.id}
                          </TruncateTip>
                        </div>
                        <div class="flex flex-wrap items-center gap-1">
                          <Badge variant={skillScopeVariant(item.scope)}>{item.scope}</Badge>
                          <span class="truncate font-mono text-code text-muted">{item.id}</span>
                        </div>
                      </div>
                      <Switch
                        size="sm"
                        checked={item.enabled}
                        disabled={saving()}
                        aria-label={`Toggle skill ${item.id}`}
                        onChange={(next) => handleToggleSkill(item, next)}
                      />
                    </li>
                  )}
                </For>
              </ul>
            </Show>
          </div>
        </Show>

        <Show when={local.t3Mode === true || filter() === 'all' || filter() === 'subagents'}>
          <ChatContextSubagentsSection
            subagentOverrides={subagentOverrides()}
            query={query()}
            saving={saving()}
            showTopDivider={local.t3Mode !== true && filter() === 'all'}
            onChangeModel={handleSubagentModelChange}
          />
        </Show>
      </div>
    </ChatContextSection>
  );
}
