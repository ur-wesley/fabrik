import { For, Show, createMemo, createSignal, splitProps, type JSX } from 'solid-js';
import { TruncateTooltip } from '../../components/ui/action-tooltip';
import { IconButton } from '../../components/ui/icon-button';
import { Badge } from '../../components/ui/badge';
import { Button } from '../../components/ui/button';
import { Input } from '../../components/ui/input';
import { Switch } from '../../components/ui/switch';
import { cn } from '../../lib/utils';
import {
  type CanvasACPProvider,
  type CanvasACPProviderConfig,
  type CanvasModel,
} from '../../types/canvas';
import { HighlightText, searchRowClass, useSettingsSearch } from './settings-highlight';
import { matchesSearchQuery } from './settings-search';
import { SettingCard } from './settings-ui';
import { EmptyState } from '../../components/ui/empty-state';

export function isModelEnabled(cfg: CanvasACPProviderConfig, modelId: string): boolean {
  if (cfg.model_access === 'allowlist') {
    return (cfg.enabled_models ?? []).includes(modelId);
  }
  return !(cfg.disabled_models ?? []).includes(modelId);
}

export function enabledCount(cfg: CanvasACPProviderConfig, models: readonly CanvasModel[]): number {
  let n = 0;
  for (const m of models) {
    if (isModelEnabled(cfg, m.id)) {
      n += 1;
    }
  }
  return n;
}

export function catalogIds(
  available: readonly CanvasModel[],
  cfg: CanvasACPProviderConfig,
): readonly { readonly id: string; readonly label: string }[] {
  const seen = new Set<string>();
  const out: { readonly id: string; readonly label: string }[] = [];
  for (const m of available) {
    if (!seen.has(m.id)) {
      seen.add(m.id);
      out.push({ id: m.id, label: m.label !== '' ? m.label : m.id });
    }
  }
  const extra: readonly (string | undefined)[] = [
    ...(cfg.enabled_models ?? []),
    ...(cfg.disabled_models ?? []),
    cfg.default_model !== '' ? cfg.default_model : undefined,
  ];
  for (const id of extra) {
    if (typeof id === 'string' && id !== '' && !seen.has(id)) {
      seen.add(id);
      out.push({ id, label: id });
    }
  }
  return out;
}

export function ProviderModelsCard(props: {
  readonly provider: CanvasACPProvider;
  readonly title: string;
  readonly cfg: CanvasACPProviderConfig;
  readonly available: readonly CanvasModel[];
  readonly totalModels: number;
  readonly enabledN: number;
  readonly saving: boolean;
  readonly onToggleModel: (provider: CanvasACPProvider, modelId: string) => void;
  readonly onEnableAll: (provider: CanvasACPProvider) => void;
  readonly onDisableAll: (provider: CanvasACPProvider) => void;
}): JSX.Element {
  const [local] = splitProps(props, [
    'provider',
    'title',
    'cfg',
    'available',
    'totalModels',
    'enabledN',
    'saving',
    'onToggleModel',
    'onEnableAll',
    'onDisableAll',
  ]);
  const search = useSettingsSearch();
  const [filter, setFilter] = createSignal('');
  const [enabledOnly, setEnabledOnly] = createSignal(false);
  const highlightQuery = (): string => {
    const f = filter().trim();
    const g = search.query().trim();
    if (f !== '' && g !== '') return `${f} ${g}`;
    return f !== '' ? f : g;
  };

  const rows = createMemo(() => {
    const q = filter().trim().toLowerCase();
    let all = catalogIds(local.available, local.cfg);
    if (enabledOnly()) {
      all = all.filter((m) => isModelEnabled(local.cfg, m.id));
    }
    if (q === '') {
      return all;
    }
    return all.filter((m) => m.id.toLowerCase().includes(q) || m.label.toLowerCase().includes(q));
  });

  return (
    <SettingCard>
      <div class="flex flex-wrap items-center gap-2 border-b border-line px-4 py-3">
        <div class="relative">
          <Input
            value={filter()}
            onInput={(event) => {
              setFilter(event.currentTarget.value);
            }}
            placeholder="Filter models…"
            aria-label={`Filter ${local.title} models`}
            class="h-8 w-56 pr-7 text-body"
          />
          <Show when={filter() !== ''}>
            <IconButton
              label="Clear model filter"
              aria-label="Clear model filter"
              onClick={() => setFilter('')}
              class="absolute top-1/2 right-1 flex size-5 -translate-y-1/2 cursor-pointer items-center justify-center rounded-control text-muted hover:text-fg"
            >
              <span class="i-mdi-close size-3.5" aria-hidden="true" />
            </IconButton>
          </Show>
        </div>
        <span class="text-meta tabular-nums text-muted">
          {local.enabledN} / {local.totalModels} enabled
        </span>
        <Show when={local.enabledN === 0}>
          <Badge variant="warning">All disabled</Badge>
        </Show>
        <span class="flex-1" />
        <Button
          type="button"
          variant={enabledOnly() ? 'secondary' : 'ghost'}
          size="sm"
          onClick={() => {
            setEnabledOnly(!enabledOnly());
          }}
        >
          Enabled only
        </Button>
        <Button
          type="button"
          variant="ghost"
          size="sm"
          disabled={local.saving}
          onClick={() => {
            local.onEnableAll(local.provider);
          }}
        >
          Enable all
        </Button>
        <Button
          type="button"
          variant="ghost"
          size="sm"
          disabled={local.saving}
          onClick={() => {
            local.onDisableAll(local.provider);
          }}
        >
          Disable all
        </Button>
      </div>
      <Show
        when={rows().length > 0}
        fallback={<EmptyState variant="compact" title="No models match this filter" />}
      >
        <ul class="max-h-80 divide-y divide-line overflow-y-auto">
          <For each={rows()}>
            {(row) => {
              const on = (): boolean => isModelEnabled(local.cfg, row.id);
              const isDef = (): boolean => local.cfg.default_model === row.id;
              const isGlobalMatch = (): boolean =>
                search.query().trim() !== '' &&
                matchesSearchQuery(search.query(), local.title, row.label, row.id);
              return (
                <li
                  data-search-match={isGlobalMatch() ? 'true' : undefined}
                  class={cn(
                    'flex items-center gap-3 bg-base px-4 py-2',
                    searchRowClass(search.query(), isGlobalMatch()),
                  )}
                >
                  <span class="min-w-0 flex-1">
                    <TruncateTooltip
                      title={row.label}
                      triggerClass="block truncate text-body text-fg"
                    >
                      <HighlightText text={row.label} query={highlightQuery()} />
                    </TruncateTooltip>
                    <Show when={row.label !== row.id}>
                      <TruncateTooltip
                        title={row.id}
                        triggerClass="block truncate text-code text-muted"
                      >
                        <HighlightText text={row.id} query={highlightQuery()} />
                      </TruncateTooltip>
                    </Show>
                  </span>
                  <Show when={isDef()}>
                    <Badge variant="info">Default</Badge>
                  </Show>
                  <Switch
                    checked={on()}
                    disabled={local.saving}
                    aria-label={`Toggle ${row.id}`}
                    onChange={() => {
                      local.onToggleModel(local.provider, row.id);
                    }}
                  />
                </li>
              );
            }}
          </For>
        </ul>
      </Show>
    </SettingCard>
  );
}
