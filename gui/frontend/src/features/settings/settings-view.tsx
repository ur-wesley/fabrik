import { For, Show, createEffect, createMemo, createSignal, onMount, type JSX } from 'solid-js';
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
import { AboutPane } from './about-pane';
import { EnvironmentsPane } from '../environments/environments-settings';
import { ShareSettingsPane } from '../environments/share-settings';
import { CliPane } from './cli-pane';
import { DecisionPane } from './decision-pane';
import { NotificationsPane } from './notifications-pane';
import { OrchestrationPane } from './orchestration-pane';
import { ProjectSettingsPane } from './project-settings-pane';
import { ProvidersPane } from './providers-pane';
import { WorkspacePane } from './settings-panes';
import { useSettingsConfigStore } from './settings-config-store';
import { HighlightText, SettingsSearchProvider, useSettingsSearch } from './settings-highlight';
import {
  buildSettingsSearchCatalog,
  countMatchesBySection,
  totalSearchMatches,
} from './settings-search';
import { SECTIONS, sectionById, type SectionId, type SectionMeta } from './settings-ui';
import {
  resolveSettingsEnvContext,
  SettingsInstanceCard,
  SettingsScopeBanner,
} from './settings-scope';
import { ShortcutsPane } from './shortcuts-pane';
import { EmptyState } from '../../components/ui/empty-state';

const environmentSections = (): readonly SectionMeta[] =>
  SECTIONS.filter((item) => item.scope === 'environment');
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

  const renderSectionButton = (item: SectionMeta): JSX.Element => {
    const count = (): number => matchCounts()[item.id];
    const dimmed = (): boolean => hasQuery() && count() === 0;
    return (
      <Button
        variant={section() === item.id ? 'secondary' : 'ghost'}
        size="sm"
        aria-current={section() === item.id ? 'page' : undefined}
        onClick={() => {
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

  const catalog = createMemo(() =>
    buildSettingsSearchCatalog({
      config: configStore.config(),
      discovery: configStore.discovery(),
      cliStatus: cliStore.status(),
      openTabs: state.openTabs,
      recentRepos: state.recentRepos,
      hotkeyFormat: (id) => hotkeyStore.format(id),
    }),
  );

  const matchCounts = createMemo(() => countMatchesBySection(catalog(), query()));
  const totalMatches = createMemo(() => totalSearchMatches(matchCounts()));
  const currentSectionMatches = (): number => matchCounts()[section()];
  const matchingSections = createMemo(() => SECTIONS.filter((item) => matchCounts()[item.id] > 0));

  const scrollToFirstMatch = (): void => {
    const container = scrollContainer();
    if (container === undefined || !hasQuery()) {
      return;
    }
    queueMicrotask(() => {
      const first = container.querySelector('[data-search-match="true"]');
      if (first instanceof HTMLElement && typeof first.scrollIntoView === 'function') {
        first.scrollIntoView({ block: 'nearest', behavior: 'smooth' });
      }
    });
  };

  createEffect(() => {
    const activeQuery = query();
    const activeSec = section();
    if (activeQuery !== '' && matchCounts()[activeSec] > 0) {
      scrollToFirstMatch();
    }
  });

  const handleSearchKeyDown = (event: KeyboardEvent): void => {
    if (event.key === 'Escape' && search.query() !== '') {
      event.preventDefault();
      event.stopPropagation();
      search.clearQuery();
      return;
    }
    if (event.key === 'Enter' && hasQuery()) {
      const firstMatchSection = matchingSections()[0];
      if (currentSectionMatches() === 0 && firstMatchSection !== undefined) {
        event.preventDefault();
        actions.openSettings(firstMatchSection.id);
      } else if (currentSectionMatches() > 0) {
        event.preventDefault();
        scrollToFirstMatch();
      }
    }
  };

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
              data-search-input
              value={search.query()}
              onInput={(event) => search.setQuery(event.currentTarget.value)}
              onKeyDown={handleSearchKeyDown}
              placeholder="Search settings…"
              aria-label="Search settings"
              class="h-8 w-full pr-7 pl-8 text-body"
            />
            <Show when={search.query() !== ''}>
              <IconButton
                icon="i-mdi-close"
                label="Clear settings search"
                size="sm"
                onClick={() => search.clearQuery()}
                class="absolute top-1/2 right-1 -translate-y-1/2"
              />
            </Show>
          </div>
          <Show when={hasQuery()}>
            <p class="px-1 text-meta tabular-nums text-muted" data-testid="settings-search-summary">
              {totalMatches() === 0
                ? 'No matches'
                : `${totalMatches()} ${totalMatches() === 1 ? 'match' : 'matches'}`}
            </p>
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
                    <Button
                      type="button"
                      variant="secondary"
                      size="sm"
                      onClick={() => search.clearQuery()}
                    >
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
                        onClick={() => actions.openSettings(target.id)}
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

          <Show when={section() === 'workspace'}>
            <WorkspacePane />
          </Show>
          <Show when={section() === 'project'}>
            <ProjectSettingsPane />
          </Show>
          <Show when={section() === 'environments'}>
            <EnvironmentsPane />
          </Show>
          <Show when={section() === 'this-machine'}>
            <ShareSettingsPane />
          </Show>
          <Show when={section() === 'cli'}>
            <CliPane />
          </Show>
          <Show when={section() === 'provider'}>
            <ProvidersPane />
          </Show>
          <Show when={section() === 'orchestration'}>
            <OrchestrationPane />
          </Show>
          <Show when={section() === 'decision'}>
            <DecisionPane />
          </Show>
          <Show when={section() === 'notifications'}>
            <NotificationsPane />
          </Show>
          <Show when={section() === 'shortcuts'}>
            <ShortcutsPane />
          </Show>
          <Show when={section() === 'about'}>
            <AboutPane />
          </Show>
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
