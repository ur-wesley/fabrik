import { For, Show, createMemo, splitProps, type JSX } from 'solid-js';
import { FastTip } from '../../components/ui/action-tooltip';
import { createTabHotkeys, isDeepestTabScope, slotToIndex, stepIndex } from '../../lib/tab-hotkeys';
import { cn } from '../../lib/utils';
import { Tabs, TabsList, TabsTrigger } from '../../components/ui/tabs';
import type {
  CanvasACPDiscovery,
  CanvasACPProviderConfig,
  CanvasConfigPublic,
  CanvasProviderVersion,
} from '../../types/canvas';
import { enabledCount, providerConfigOf, type ProviderId } from './provider-card';
import { buildProviderList, discoveryFor } from './settings-config-store';
import { HighlightText, useSettingsSearch } from './settings-highlight';

export function parseArgsText(text: string): string[] {
  return text
    .split(/[\s]+/u)
    .map((s) => s.trim())
    .filter((s) => s !== '');
}

export function parseEnvText(text: string): Record<string, string> {
  const out: Record<string, string> = {};
  for (const line of text.split(/\r?\n/u)) {
    const trimmed = line.trim();
    if (trimmed === '' || trimmed.startsWith('#')) {
      continue;
    }
    const eq = trimmed.indexOf('=');
    if (eq <= 0) {
      continue;
    }
    const key = trimmed.slice(0, eq).trim();
    const value = trimmed.slice(eq + 1);
    if (key !== '') {
      out[key] = value;
    }
  }
  return out;
}

function providerDotClass(
  discovering: boolean,
  ready: boolean,
  installed: boolean,
  updateAvailable: boolean,
): string {
  if (discovering) {
    return 'animate-pulse bg-warning';
  }
  if (!installed) {
    return 'bg-danger';
  }
  if (updateAvailable) {
    return 'bg-warning';
  }
  return ready ? 'bg-success' : 'bg-muted';
}

export function ProvidersSegmentedTabs(props: {
  readonly active: ProviderId;
  readonly onSelect: (next: ProviderId) => void;
  readonly config: CanvasConfigPublic;
  readonly discovery: readonly CanvasACPDiscovery[] | null;
  readonly discovering: boolean;
  readonly versions?: Readonly<Partial<Record<ProviderId, CanvasProviderVersion>>>;
  readonly matchingProviders?: ReadonlySet<ProviderId>;
}): JSX.Element {
  const [local] = splitProps(props, [
    'active',
    'onSelect',
    'config',
    'discovery',
    'discovering',
    'versions',
    'matchingProviders',
  ]);
  const search = useSettingsSearch();
  const hasQuery = (): boolean => search.query().trim() !== '';
  const providers = createMemo(() => buildProviderList(local.discovery));

  createTabHotkeys({
    mode: 'browser',
    isEnabled: (e) => isDeepestTabScope('settings-providers', e?.target),
    onStepTab: (delta) => {
      const list = providers();
      const idx = list.findIndex((p) => p.id === local.active);
      const nextIdx = stepIndex(idx, list.length, delta);
      const target = nextIdx >= 0 ? list[nextIdx] : undefined;
      if (target !== undefined) {
        local.onSelect(target.id);
      }
    },
    onSelectSlot: (slot) => {
      const list = providers();
      const idx = slotToIndex(slot, list.length);
      const target = idx >= 0 ? list[idx] : undefined;
      if (target !== undefined) {
        local.onSelect(target.id);
      }
    },
  });

  return (
    <Tabs
      value={local.active}
      onChange={(next) => {
        const target = providers().find((entry) => entry.id === next);
        if (target !== undefined) {
          local.onSelect(target.id);
        }
      }}
    >
      <TabsList aria-label="Providers" class="max-w-full overflow-x-auto no-scrollbar">
        <For each={providers()}>
          {(entry) => {
            const cfg = (): CanvasACPProviderConfig => providerConfigOf(local.config, entry.id);
            const disc = (): CanvasACPDiscovery | null => discoveryFor(local.discovery, entry.id);
            const ver = (): CanvasProviderVersion | null => local.versions?.[entry.id] ?? null;
            const models = (): number => (disc()?.available_models ?? []).length;
            const selected = (): boolean => local.active === entry.id;
            const enabled = (): number => enabledCount(cfg(), disc()?.available_models ?? []);
            const installed = (): boolean => {
              const currentVer = ver();
              return currentVer !== null ? currentVer.installed : (disc()?.installed ?? true);
            };
            const updateAvailable = (): boolean => ver()?.update_available === true;
            const ready = (): boolean =>
              cfg().enabled &&
              (disc() === null || ((disc()?.installed ?? false) && !(disc()?.fallback ?? true)));
            const matchesSearch = (): boolean =>
              hasQuery() && (local.matchingProviders?.has(entry.id) ?? false);
            return (
              <TabsTrigger
                value={entry.id}
                aria-label={entry.title}
                class={cn(
                  'shrink-0 gap-2 px-3',
                  matchesSearch() && 'rounded-control ring-1 ring-accent/45',
                  hasQuery() && !matchesSearch() && 'opacity-50',
                )}
              >
                <span
                  class={cn(
                    'size-2 shrink-0 rounded-pill',
                    providerDotClass(local.discovering, ready(), installed(), updateAvailable()),
                  )}
                  aria-hidden="true"
                />
                <span class="text-body-strong">
                  <HighlightText text={entry.title} />
                </span>
                <Show when={updateAvailable()}>
                  <FastTip
                    label={`Update available: v${ver()?.installed_version || '?'} -> v${ver()?.latest_version || 'latest'}`}
                  >
                    <span
                      class="i-mdi-alert-outline size-3.5 shrink-0 text-warning"
                      aria-label="Update available"
                      data-testid={`provider-tab-update-warning-${entry.id}`}
                    />
                  </FastTip>
                </Show>
                <span class="rounded-pill border border-line bg-base px-1.5 py-0.5 text-meta tabular-nums text-muted">
                  {cfg().enabled ? String(enabled()) : 'Off'}
                </span>
                <Show when={selected() && models() > 0}>
                  <span class="text-meta tabular-nums text-muted">/ {models()}</span>
                </Show>
              </TabsTrigger>
            );
          }}
        </For>
      </TabsList>
    </Tabs>
  );
}
