import { PaneSkeleton } from '../../components/ui/pane-skeleton';
import { createSettingsNavigation } from './settings-navigation';
import {
  For,
  Show,
  Suspense,
  createEffect,
  createMemo,
  createSignal,
  lazy,
  onMount,
  type JSX,
} from 'solid-js';
import { Dynamic } from 'solid-js/web';
import { Badge } from '../../components/ui/badge';
import { Button } from '../../components/ui/button';
import { IconButton } from '../../components/ui/icon-button';
import { Input } from '../../components/ui/input';
import { SectionLabel } from '../../components/ui/section-label';
import { useAppContext } from '../../context/app-context';
import { cn } from '../../lib/utils';
import { useAppUpdatesStore } from '../../stores/app-updates-store';
import { useCliStatusStore } from '../../stores/cli-status-store';
import { useHotkeyPrefs } from '../../stores/hotkey-prefs';
import { useEnvironmentsStore } from '../environments/use-environments';
import { useSettingsConfigStore } from './settings-config-store';
import { HighlightText, SettingsSearchProvider, useSettingsSearch } from './settings-highlight';
import {
  buildSettingsSearchCatalog,
  countMatchesBySection,
  totalSearchMatches,
  type SettingsSearchEntry,
} from './settings-search';
import { SECTIONS, sectionById, type SectionId, type SectionMeta } from './settings-ui';
import {
  resolveSettingsEnvContext,
  SettingsInstanceCard,
  SettingsScopeBanner,
} from './settings-scope';
import { EmptyState } from '../../components/ui/empty-state';

/**
 * A lazily loaded settings pane. The module is cached once resolved, so a revisited section
 * renders synchronously and never suspends again.
 */
interface PreloadablePane<P extends object> {
  readonly preload: () => Promise<void>;
  readonly Pane: (props: P) => JSX.Element;
}

function createPreloadablePane<P extends object>(
  loader: () => Promise<{ readonly default: (props: P) => JSX.Element }>,
): PreloadablePane<P> {
  let resolved: ((props: P) => JSX.Element) | null = null;
  let pending: Promise<{ readonly default: (props: P) => JSX.Element }> | null = null;
  const load = (): Promise<{ readonly default: (props: P) => JSX.Element }> => {
    if (resolved !== null) {
      return Promise.resolve({ default: resolved });
    }
    if (pending === null) {
      pending = loader().then((mod) => {
        resolved = mod.default;
        return mod;
      });
    }
    return pending;
  };
  const Lazy = lazy(load);
  return {
    preload: (): Promise<void> => load().then(() => undefined),
    Pane: (props: P): JSX.Element => <Dynamic component={resolved ?? Lazy} {...props} />,
  };
}

type NoProps = Record<string, never>;

const WorkspaceEntry = createPreloadablePane<NoProps>(() =>
  import('./settings-panes').then((m) => ({ default: m.WorkspacePane })),
);
const ProjectEntry = createPreloadablePane<{ readonly repo?: string }>(() =>
  import('./project-settings-pane').then((m) => ({ default: m.ProjectSettingsPane })),
);
const ShareEntry = createPreloadablePane<NoProps>(() =>
  import('../environments/share-settings').then((m) => ({ default: m.ShareSettingsPane })),
);
const CliEntry = createPreloadablePane<NoProps>(() =>
  import('./cli-pane').then((m) => ({ default: m.CliPane })),
);
const ProvidersEntry = createPreloadablePane<NoProps>(() =>
  import('./providers-pane').then((m) => ({ default: m.ProvidersPane })),
);
const UsageEntry = createPreloadablePane<NoProps>(() =>
  import('./usage-pane').then((m) => ({ default: m.UsagePane })),
);
const OrchestrationEntry = createPreloadablePane<NoProps>(() =>
  import('./orchestration-pane').then((m) => ({ default: m.OrchestrationPane })),
);
const DecisionEntry = createPreloadablePane<NoProps>(() =>
  import('./decision-pane').then((m) => ({ default: m.DecisionPane })),
);
const NotificationsEntry = createPreloadablePane<NoProps>(() =>
  import('./notifications-pane').then((m) => ({ default: m.NotificationsPane })),
);
const AboutEntry = createPreloadablePane<NoProps>(() =>
  import('./about-pane').then((m) => ({ default: m.AboutPane })),
);

interface ActivePaneProps {
  readonly active?: boolean;
}

const EnvironmentsEntry = createPreloadablePane<ActivePaneProps>(() =>
  import('../environments/environments-settings').then((m) => ({ default: m.EnvironmentsPane })),
);
const ShortcutsEntry = createPreloadablePane<ActivePaneProps>(() =>
  import('./shortcuts-pane').then((m) => ({ default: m.ShortcutsPane })),
);

interface PaneEntry {
  readonly preload: () => Promise<void>;
  /** `active` is an accessor so the pane is never rebuilt when the visible section changes. */
  readonly render: (active: () => boolean) => JSX.Element;
}

const PANE_ENTRIES: Readonly<Record<SectionId, PaneEntry>> = {
  workspace: { preload: WorkspaceEntry.preload, render: () => <WorkspaceEntry.Pane /> },
  project: { preload: ProjectEntry.preload, render: () => <ProjectEntry.Pane /> },
  environments: {
    preload: EnvironmentsEntry.preload,
    render: (active) => <EnvironmentsEntry.Pane active={active()} />,
  },
  'this-machine': { preload: ShareEntry.preload, render: () => <ShareEntry.Pane /> },
  cli: { preload: CliEntry.preload, render: () => <CliEntry.Pane /> },
  provider: { preload: ProvidersEntry.preload, render: () => <ProvidersEntry.Pane /> },
  usage: { preload: UsageEntry.preload, render: () => <UsageEntry.Pane /> },
  orchestration: {
    preload: OrchestrationEntry.preload,
    render: () => <OrchestrationEntry.Pane />,
  },
  decision: { preload: DecisionEntry.preload, render: () => <DecisionEntry.Pane /> },
  notifications: {
    preload: NotificationsEntry.preload,
    render: () => <NotificationsEntry.Pane />,
  },
  shortcuts: {
    preload: ShortcutsEntry.preload,
    render: (active) => <ShortcutsEntry.Pane active={active()} />,
  },
  about: { preload: AboutEntry.preload, render: () => <AboutEntry.Pane /> },
};

/**
 * Sections that must not stay mounted when another section is shown: `environments` runs LAN
 * discovery and `shortcuts` owns global key listeners. Both take an `active` flag instead.
 */
const COLD_WHEN_HIDDEN: ReadonlySet<SectionId> = new Set<SectionId>(['environments', 'shortcuts']);

function preloadSection(id: SectionId): void {
  void PANE_ENTRIES[id].preload();
}

// Remote-scoped panes work on whichever machine is active, so they belong to the machine group.
const environmentSections = (): readonly SectionMeta[] =>
  SECTIONS.filter((item) => item.scope === 'environment' || item.scope === 'remote');
const deviceSections = (): readonly SectionMeta[] =>
  SECTIONS.filter((item) => item.scope === 'local');
const environmentGroupLabel = (): string => {
  const context = resolveSettingsEnvContext();
  return context.isLocal ? 'This machine' : `Remote · ${context.machineName}`;
};

function SettingsShell(): JSX.Element {
  const [state, actions] = useAppContext();
  const search = useSettingsSearch();
  const configStore = useSettingsConfigStore();
  const cliStore = useCliStatusStore();
  const updatesStore = useAppUpdatesStore();
  const hotkeyStore = useHotkeyPrefs();
  const envStore = useEnvironmentsStore();
  const [scrollContainer, setScrollContainer] = createSignal<HTMLDivElement | undefined>(undefined);
  const [visitedSections, setVisitedSections] = createSignal<ReadonlySet<SectionId>>(
    new Set<SectionId>([state.settingsSection]),
  );

  onMount(() => {
    configStore.ensureLoaded();
    if (cliStore.status() === null) {
      void cliStore.check();
    }
    // Settings can open directly; load the environment list so remote names are available.
    if (envStore.environments().length === 0 || envStore.activeEnvironment() === undefined) {
      void envStore.refresh();
    }
  });

  const section = (): SectionId => state.settingsSection;
  const query = (): string => search.query().trim();
  const hasQuery = (): boolean => query() !== '';

  // Panes stay mounted after the first visit so switching back paints without a reload.
  createEffect(() => {
    const current = section();
    setVisitedSections((prev) => (prev.has(current) ? prev : new Set([...prev, current])));
  });

  const mountedSections = createMemo((): readonly SectionId[] => {
    const current = section();
    const warm = [...visitedSections()].filter((id) => id !== current && !COLD_WHEN_HIDDEN.has(id));
    return [current, ...warm];
  });

  const renderSectionButton = (item: SectionMeta): JSX.Element => {
    const count = (): number => matchCounts()[item.id];
    const dimmed = (): boolean => hasQuery() && count() === 0;
    return (
      <Button
        variant={section() === item.id ? 'secondary' : 'ghost'}
        size="sm"
        aria-current={section() === item.id ? 'page' : undefined}
        onPointerEnter={() => preloadSection(item.id)}
        onFocus={() => preloadSection(item.id)}
        onClick={() => {
          search.select(undefined);
          actions.openSettings(item.id);
        }}
        class={cn(
          'h-9 w-auto shrink-0 justify-between gap-2 rounded-card px-2.5 text-left md:w-full',
          dimmed() && 'opacity-50',
        )}
      >
        <span class="flex min-w-0 items-center gap-2.5">
          <span class={cn(item.icon, 'size-4 shrink-0')} aria-hidden="true" />
          <span class="truncate text-body-strong">
            <HighlightText text={item.label} />
          </span>
        </span>
        <Show when={hasQuery() && count() > 0}>
          <Badge data-testid={`settings-nav-count-${item.id}`} variant="info" class="shrink-0">
            {count()}
          </Badge>
        </Show>
        <Show
          when={!hasQuery() && item.id === 'about' && updatesStore.summary().app.updateAvailable}
        >
          <Badge data-testid="settings-nav-update-about" variant="warning" class="shrink-0">
            1
          </Badge>
        </Show>
        <Show
          when={!hasQuery() && item.id === 'cli' && updatesStore.summary().cli.needsLocalAction}
        >
          <Badge
            data-testid="settings-nav-update-cli"
            variant={updatesStore.summary().cli.isCritical ? 'danger' : 'warning'}
            class="shrink-0"
          >
            !
          </Badge>
        </Show>
        <Show
          when={
            !hasQuery() &&
            item.id === 'provider' &&
            updatesStore.summary().providers.outdatedEnabled.length > 0
          }
        >
          <Badge data-testid="settings-nav-update-provider" variant="warning" class="shrink-0">
            {updatesStore.summary().providers.outdatedEnabled.length}
          </Badge>
        </Show>
      </Button>
    );
  };

  // Indexing every section costs ~55 ms cold. Only build it while the search box has text.
  const catalog = createMemo((): readonly SettingsSearchEntry[] => {
    if (state.screen !== 'settings' || !hasQuery()) {
      return [];
    }
    return buildSettingsSearchCatalog({
      config: configStore.config(),
      discovery: configStore.discovery(),
      cliStatus: cliStore.status(),
      openTabs: state.openTabs,
      recentRepos: state.recentRepos,
      hotkeyFormat: (id) => hotkeyStore.format(id),
    });
  });

  const matchCounts = createMemo(() => countMatchesBySection(catalog(), query()));
  const totalMatches = createMemo(() => totalSearchMatches(matchCounts()));
  const currentSectionMatches = (): number => matchCounts()[section()];
  const matchingSections = createMemo(() => SECTIONS.filter((item) => matchCounts()[item.id] > 0));

  const navigation = createSettingsNavigation(search, catalog, section, {
    container: scrollContainer,
    open: (id) => actions.openSettings(id),
  });
  return (
    <div class="flex h-full min-h-0 w-full flex-col bg-base text-fg md:flex-row">
      <nav
        aria-label="Settings sections"
        class="flex shrink-0 flex-col gap-2 border-b border-line-subtle bg-sunken px-3 py-2.5 md:w-56 md:overflow-y-auto md:border-r md:border-b-0 md:px-3 md:py-5"
      >
        <div class="flex flex-col gap-1">
          <div class="relative">
            <span
              class="i-mdi-magnify pointer-events-none absolute top-1/2 left-2.5 size-3.5 -translate-y-1/2 text-field-ph"
              aria-hidden="true"
            />
            <Input
              ref={navigation.ref}
              data-search-input
              value={search.query()}
              onInput={(event) => search.setQuery(event.currentTarget.value)}
              onKeyDown={navigation.keyDown}
              placeholder="Search settings…"
              aria-label="Search settings"
              class="h-8 w-full pr-7 pl-8 text-body"
            />
            <Show when={search.query() !== ''}>
              <IconButton
                icon="i-mdi-close"
                label="Clear settings search"
                size="sm"
                onClick={navigation.clear}
                class="absolute top-1/2 right-1 -translate-y-1/2"
              />
            </Show>
          </div>
          <Show when={hasQuery()}>
            <div class="flex items-center gap-1">
              <p
                role="status"
                class="mr-auto px-1 text-meta tabular-nums"
                data-testid="settings-search-summary"
              >
                {navigation.summary()}
              </p>
              <Show when={totalMatches() > 0}>
                <IconButton
                  size="sm"
                  label="Previous match"
                  shortcut="Shift+Enter"
                  icon="i-mdi-chevron-up"
                  onClick={() => navigation.step(-1)}
                />
                <IconButton
                  size="sm"
                  label="Next match"
                  shortcut="Enter"
                  icon="i-mdi-chevron-down"
                  onClick={() => navigation.step(1)}
                />
                <IconButton
                  size="sm"
                  label="Focus matched setting"
                  disabled={!navigation.target()}
                  icon="i-mdi-target"
                  onClick={navigation.focus}
                />
              </Show>
            </div>
          </Show>
        </div>

        <SettingsInstanceCard onOpenEnvironments={() => actions.openSettings('environments')} />

        <SectionLabel as="p" class="px-2.5 pt-1 pb-1">
          {environmentGroupLabel()}
        </SectionLabel>
        <div class="flex gap-1 overflow-x-auto md:flex-col md:overflow-x-visible">
          <For each={environmentSections()}>{renderSectionButton}</For>
        </div>

        <SectionLabel as="p" class="px-2.5 pt-1 pb-1">
          This device
        </SectionLabel>
        <div class="flex gap-1 overflow-x-auto md:flex-col md:overflow-x-visible">
          <For each={deviceSections()}>{renderSectionButton}</For>
        </div>
      </nav>

      <div ref={setScrollContainer} class="min-h-0 flex-1 overflow-y-auto surface-workspace">
        <div class="mx-auto w-full max-w-3xl px-8 py-6">
          <SettingsScopeBanner
            section={sectionById(section())}
            onOpenEnvironments={() => actions.openSettings('environments')}
          />
          <Show when={hasQuery() && currentSectionMatches() === 0}>
            <div
              data-testid="settings-search-empty-section"
              class="surface-banner mb-6 flex flex-wrap items-center justify-between gap-3 rounded-floating px-4 py-3 text-body"
            >
              <Show
                when={matchingSections().length > 0}
                fallback={
                  <>
                    <EmptyState
                      variant="compact"
                      class="px-0 py-0"
                      title={<>No settings match “{query()}”</>}
                    />
                    <Button type="button" variant="secondary" size="sm" onClick={navigation.clear}>
                      Clear search
                    </Button>
                  </>
                }
              >
                <div class="flex flex-wrap items-center gap-2">
                  <span class="text-muted">
                    No matches in {sectionById(section()).label}. Jump to:
                  </span>
                  <For each={matchingSections()}>
                    {(target) => (
                      <Button
                        type="button"
                        variant="secondary"
                        size="sm"
                        data-testid={`settings-search-jump-${target.id}`}
                        onClick={() => {
                          search.select(undefined);
                          actions.openSettings(target.id);
                        }}
                        class="h-7 gap-1.5"
                      >
                        <span class={cn(target.icon, 'size-3.5')} aria-hidden="true" />
                        <span>{target.label}</span>
                        <span class="tabular-nums text-accent-text">
                          ({matchCounts()[target.id]})
                        </span>
                      </Button>
                    )}
                  </For>
                </div>
              </Show>
            </div>
          </Show>

          <For each={mountedSections()}>
            {(id) => (
              <div
                data-settings-pane={id}
                class={cn(
                  section() !== id && 'hidden',
                  '[&_[data-search-active]]:ring-2 [&_[data-search-active]]:ring-inset [&_[data-search-active]]:ring-accent',
                )}
                aria-hidden={section() !== id}
                inert={section() !== id ? true : undefined}
              >
                <Suspense fallback={<PaneSkeleton label="Loading settings" variant="settings" />}>
                  {PANE_ENTRIES[id].render(() => section() === id)}
                </Suspense>
              </div>
            )}
          </For>
        </div>
      </div>
    </div>
  );
}

export function SettingsView(): JSX.Element {
  return (
    <SettingsSearchProvider>
      <SettingsShell />
    </SettingsSearchProvider>
  );
}
