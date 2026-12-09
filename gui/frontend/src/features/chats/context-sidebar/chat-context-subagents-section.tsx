import {
  For,
  Show,
  createMemo,
  createResource,
  createSignal,
  onCleanup,
  onMount,
  splitProps,
  type JSX,
} from 'solid-js';
import { AgentGlyph } from '../../../components/ui/agent-glyph';
import { EmptyState } from '../../../components/ui/empty-state';
import { SelectField, type SelectFieldOption } from '../../../components/ui/select';
import { api } from '../../../lib/api';
import {
  BUILD_SUBAGENTS,
  buildSubagentModelSelectOptions,
  normalizeSubagentModels,
  qualifiedProviderModelOptions,
  subagentModelSummaryLabel,
  type BuildSubagentId,
  type BuildSubagentOption,
  type SubagentModelMap,
  type SubagentModelSelectOption,
} from '../../../lib/build-orchestration';
import { shortModelLabel } from '../../../lib/format-metrics';
import { fetchCanvasACPDiscovery, invalidateCanvasACPQueries } from '../../../lib/queries';
import { queryClient } from '../../../lib/query-client';
import { cn } from '../../../lib/utils';
import {
  CANVAS_ACP_CONFIG_CHANGED_EVENT,
  acpProviderLabel,
  type CanvasACPDiscovery,
  type CanvasConfigPublic,
} from '../../../types/canvas';

export interface ChatContextSubagentsSectionProps {
  readonly subagentOverrides: Readonly<Record<string, string>>;
  readonly query: string;
  readonly saving: boolean;
  readonly showTopDivider: boolean;
  readonly onChangeModel: (
    agent: BuildSubagentId,
    nextModel: string,
    globalDefault: string,
  ) => void;
}

interface GlobalSubagentSettings {
  readonly subagentModels: SubagentModelMap;
  readonly fastModel: string;
  readonly providerModels: readonly SubagentModelSelectOption[];
}

const EMPTY_SETTINGS: GlobalSubagentSettings = {
  subagentModels: {},
  fastModel: '',
  providerModels: [],
};

const CONFIG_QUERY_KEY = ['canvas', 'config'] as const;
const CONFIG_STALE_MS = 30_000;

async function fetchGlobalConfig(): Promise<CanvasConfigPublic | null> {
  const config = await queryClient
    .fetchQuery({
      queryKey: CONFIG_QUERY_KEY,
      queryFn: async (): Promise<CanvasConfigPublic> => {
        const res = await api.canvasGetConfig();
        if (res.isErr()) {
          throw new Error(res.error.message);
        }
        return res.value;
      },
      staleTime: CONFIG_STALE_MS,
      retry: false,
    })
    .catch(() => null);
  return config;
}

async function fetchACPDiscovery(): Promise<readonly CanvasACPDiscovery[]> {
  const discovery = await fetchCanvasACPDiscovery().catch(() => []);
  return discovery;
}

/** Enabled providers with the configured default first, matching the settings card order. */
function orderedDiscovery(
  discovery: readonly CanvasACPDiscovery[],
  defaultProvider: string,
): readonly CanvasACPDiscovery[] {
  const enabled = discovery.filter((entry) => entry.enabled && entry.provider.trim() !== '');
  return [
    ...enabled.filter((entry) => entry.provider.trim() === defaultProvider),
    ...enabled.filter((entry) => entry.provider.trim() !== defaultProvider),
  ];
}

function providerModelOptions(
  discovery: readonly CanvasACPDiscovery[],
  provider: string,
): readonly SubagentModelSelectOption[] {
  const card = discovery.find((entry) => entry.provider.trim() === provider);
  const models = card?.available_models ?? [];
  const out: SubagentModelSelectOption[] = [];
  for (const model of models) {
    if (model.id.trim() !== '') {
      out.push({ value: model.id, label: model.label.trim() !== '' ? model.label : model.id });
    }
  }
  return out;
}

async function loadGlobalSubagentSettings(): Promise<GlobalSubagentSettings> {
  const [config, discovery] = await Promise.all([fetchGlobalConfig(), fetchACPDiscovery()]);
  const defaultProvider = (config?.acp?.default_provider ?? 'opencode').trim();
  const ordered = orderedDiscovery(discovery, defaultProvider);
  const providers = ordered.map((entry) => ({
    value: entry.provider.trim(),
    label: acpProviderLabel(entry.provider),
  }));
  return {
    subagentModels: normalizeSubagentModels(config?.build?.subagent_models),
    fastModel: (config?.build?.fast_subagent_model ?? '').trim(),
    providerModels: qualifiedProviderModelOptions(providers, (provider) =>
      providerModelOptions(ordered, provider),
    ),
  };
}

export function ChatContextSubagentsSection(props: ChatContextSubagentsSectionProps): JSX.Element {
  const [local] = splitProps(props, [
    'subagentOverrides',
    'query',
    'saving',
    'showTopDivider',
    'onChangeModel',
  ]);

  const [refreshNonce, setRefreshNonce] = createSignal(0);
  const [globalSettings] = createResource(refreshNonce, loadGlobalSubagentSettings);

  const onConfigChanged = (): void => {
    invalidateCanvasACPQueries();
    setRefreshNonce((nonce) => nonce + 1);
  };

  onMount(() => {
    window.addEventListener(CANVAS_ACP_CONFIG_CHANGED_EVENT, onConfigChanged);
    onCleanup(() => {
      window.removeEventListener(CANVAS_ACP_CONFIG_CHANGED_EVENT, onConfigChanged);
    });
  });

  const settings = (): GlobalSubagentSettings => globalSettings() ?? EMPTY_SETTINGS;
  const fastModel = (): string => settings().fastModel;
  const providerModels = (): readonly SubagentModelSelectOption[] => settings().providerModels;
  const globalOverride = (id: BuildSubagentId): string => settings().subagentModels[id] ?? '';
  const overrideCount = (): number => Object.keys(local.subagentOverrides).length;

  const matched = createMemo<readonly BuildSubagentOption[]>(() => {
    const q = local.query.trim().toLowerCase();
    if (q === '') {
      return BUILD_SUBAGENTS;
    }
    return BUILD_SUBAGENTS.filter(
      (entry) =>
        entry.id.includes(q) ||
        entry.label.toLowerCase().includes(q) ||
        entry.capability.toLowerCase().includes(q) ||
        entry.desc.toLowerCase().includes(q),
    );
  });

  return (
    <div
      class={cn('flex flex-col gap-1', local.showTopDivider && 'border-t border-line-subtle pt-2')}
    >
      <div class="flex items-center justify-between gap-1 text-dense text-muted">
        <span class="font-semibold tracking-wider uppercase">Thread subagents</span>
        <Show when={overrideCount() > 0}>
          <span class="font-mono tabular-nums">{overrideCount()} overridden</span>
        </Show>
      </div>
      <Show
        when={matched().length > 0}
        fallback={<EmptyState variant="compact" title="No matching subagents" />}
      >
        <ul class="divide-y divide-line-subtle" aria-label="Thread subagent models">
          <For each={matched()}>
            {(entry) => {
              const entryGlobal = (): string => globalOverride(entry.id);
              const currentOverride = (): string => local.subagentOverrides[entry.id] ?? '';
              const globalSummary = (): string =>
                subagentModelSummaryLabel(entry, entryGlobal(), fastModel());
              const options = (): readonly SelectFieldOption[] =>
                buildSubagentModelSelectOptions({
                  entry,
                  currentValue: currentOverride(),
                  fastModel: fastModel(),
                  providerModels: providerModels(),
                  shortLabelFn: shortModelLabel,
                }).map((option) =>
                  option.value === ''
                    ? { value: '', label: `Global (${globalSummary()})` }
                    : option,
                );
              return (
                <li class="flex items-center justify-between gap-2 py-1.5">
                  <div class="flex min-w-0 flex-1 items-center gap-1.5">
                    <Show when={currentOverride() !== ''}>
                      <span class="size-1.5 shrink-0 rounded-pill bg-accent" aria-hidden="true" />
                    </Show>
                    <AgentGlyph name={entry.id} class="size-3.5 shrink-0 text-muted" />
                    <span class="truncate text-body text-fg">{entry.label}</span>
                  </div>
                  <SelectField
                    value={currentOverride()}
                    options={options()}
                    disabled={local.saving}
                    aria-label={`Thread model for ${entry.label}`}
                    onChange={(next) => local.onChangeModel(entry.id, next, entryGlobal())}
                    class="h-control-md w-40 shrink-0"
                  />
                </li>
              );
            }}
          </For>
        </ul>
      </Show>
    </div>
  );
}
