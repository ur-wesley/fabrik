/* oxlint-disable eslint/max-lines -- screen outlet hosts the T3 chat slot beside the classic chats screen. */
import { useLocation, useParams } from '@tanstack/solid-router';
import {
  For,
  Show,
  Suspense,
  createComputed,
  createEffect,
  createMemo,
  createSignal,
  lazy,
  on,
  onCleanup,
  untrack,
  type JSX,
  type ParentProps,
} from 'solid-js';
import { Dynamic } from 'solid-js/web';
import {
  findFirstTabsNode,
  type LatticeNode,
  type LatticeViewDefinition,
  type LatticeWorkspaceState,
} from './components/lattice/lattice-tree-helpers';
import { ScopedErrorBoundary } from './components/scoped-error-boundary';
import { PaneSkeleton } from './components/ui/pane-skeleton';
import { useAppContext } from './context/app-context';
import { useMainLayoutProps } from './context/main-layout-props';
import { ideasWriting, setIdeasMapActive, setIdeasWriting } from './stores/ideas-focus';
import { pauseIdlePrefetch } from './lib/route-prefetch';
import { isT3ChatActive } from './lib/t3-chat/settings';
import { ROUTE_SCREEN_LIST } from './stores/route-lattice-presets';
import { screenFromLocation } from './lib/canvas-route-search';
import { useRouteLatticeStore } from './stores/route-lattice-store';
import type { Screen } from './types/workspace';
import { isScreen } from './types/workspace';

// The lattice canvas pulls `@dnd-kit/*`; only fetched when Lattice mode is on.
const LazyLatticeWorkspace = lazy(() =>
  import('./components/lattice/lattice-workspace').then((m) => ({ default: m.LatticeWorkspace })),
);

const SCREEN_TITLES: Readonly<Record<Screen, string>> = {
  overview: 'Overview',
  next: 'Next',
  tasks: 'Tasks',
  team: 'Team',
  chats: 'Chats',
  graph: 'Graph',
  flows: 'Flows',
  improve: 'Improve',
  ideas: 'Ideas',
  memory: 'Memory',
  lookup: 'Lookup',
  settings: 'Settings',
};

interface PreloadableView<P extends object> {
  readonly preload: () => Promise<void>;
  readonly View: (props: P) => JSX.Element;
}

function createPreloadableView<T, P extends object>(
  loader: () => Promise<T>,
  pick: (mod: T) => (props: P) => JSX.Element,
): PreloadableView<P> {
  let resolved: ((props: P) => JSX.Element) | null = null;
  let pending: Promise<{ readonly default: (props: P) => JSX.Element }> | null = null;
  const load = (): Promise<{ readonly default: (props: P) => JSX.Element }> => {
    if (resolved !== null) {
      return Promise.resolve({ default: resolved });
    }
    if (pending === null) {
      pending = loader().then((mod) => {
        const comp = pick(mod);
        resolved = comp;
        return { default: comp };
      });
    }
    return pending;
  };
  const Lazy = lazy(load);
  return {
    preload: (): Promise<void> => load().then(() => undefined),
    View: (props: P): JSX.Element => <Dynamic component={resolved ?? Lazy} {...props} />,
  };
}

const chatsEntry = createPreloadableView(
  () => import('./features/chats/chats-view'),
  (m) => m.ChatsView,
);
const graphEntry = createPreloadableView(
  () => import('./features/graph/graph-view'),
  (m) => m.GraphView,
);
const improveEntry = createPreloadableView(
  () => import('./features/improve/improve-view'),
  (m) => m.ImproveView,
);
const ideasEntry = createPreloadableView(
  () => import('./features/ideas/ideas-view'),
  (m) => m.IdeasView,
);
const lookupEntry = createPreloadableView(
  () => import('./features/lookup/lookup-view'),
  (m) => m.LookupView,
);
const memoryEntry = createPreloadableView(
  () => import('./features/memory/memory-view'),
  (m) => m.MemoryView,
);
const nextEntry = createPreloadableView(
  () => import('./features/next/next-view'),
  (m) => m.NextView,
);
const overviewEntry = createPreloadableView(
  () => import('./features/overview/overview-view'),
  (m) => m.OverviewView,
);
const settingsEntry = createPreloadableView(
  () => import('./features/settings/settings-view'),
  (m) => m.SettingsView,
);
const tasksEntry = createPreloadableView(
  () => import('./features/tasks/tasks-view'),
  (m) => m.TasksView,
);
const teamEntry = createPreloadableView(
  () => import('./features/team/team-view'),
  (m) => m.TeamView,
);
const flowsEntry = createPreloadableView(
  () => import('./features/flows/flows-view'),
  (m) => m.FlowsView,
);

const PRELOADER_BY_SCREEN: Readonly<Record<Screen, () => Promise<void>>> = {
  overview: overviewEntry.preload,
  graph: graphEntry.preload,
  chats: chatsEntry.preload,
  tasks: tasksEntry.preload,
  team: teamEntry.preload,
  next: nextEntry.preload,
  improve: improveEntry.preload,
  ideas: ideasEntry.preload,
  memory: memoryEntry.preload,
  lookup: lookupEntry.preload,
  flows: flowsEntry.preload,
  settings: settingsEntry.preload,
};

export function preloadScreenModule(screen: Screen): Promise<void> {
  return PRELOADER_BY_SCREEN[screen]().catch(() => undefined);
}

const ChatsView = chatsEntry.View;
const GraphView = graphEntry.View;
const ImproveView = improveEntry.View;
const IdeasView = ideasEntry.View;
const LookupView = lookupEntry.View;
const MemoryView = memoryEntry.View;
const NextView = nextEntry.View;
const OverviewView = overviewEntry.View;
const SettingsView = settingsEntry.View;
const TasksView = tasksEntry.View;
const TeamView = teamEntry.View;
const FlowsView = flowsEntry.View;

interface ScreenPaneProps extends ParentProps {
  readonly screen: Screen;
  readonly active: boolean;
}

/** Writing on the Ideas sheet keeps the rest of the workspace out of sight and out of tab order. */
export function screenPaneActive(pane: Screen, active: boolean, writing: boolean): boolean {
  if (writing) {
    return pane === 'ideas';
  }
  return active;
}

function ScreenPane(props: ScreenPaneProps): JSX.Element {
  const active = (): boolean => screenPaneActive(props.screen, props.active, ideasWriting());
  return (
    <div
      data-screen-pane={props.screen}
      class={
        active() ? 'flex h-full w-full min-h-0 min-w-0 flex-1 flex-col overflow-hidden' : 'hidden'
      }
      aria-hidden={!active()}
      inert={!active() ? true : undefined}
    >
      <ScopedErrorBoundary
        scope={`screen:${props.screen}`}
        title={`${SCREEN_TITLES[props.screen]} view failed to render`}
        variant="panel"
      >
        <Suspense fallback={<PaneSkeleton label={`Loading ${SCREEN_TITLES[props.screen]}`} />}>
          {props.children}
        </Suspense>
      </ScopedErrorBoundary>
    </div>
  );
}

function collectVisibleLayoutScreens(state: LatticeWorkspaceState, out: Set<Screen>): void {
  const walk = (node: LatticeNode): void => {
    if (node.kind === 'tabs') {
      for (const tabId of node.tabs) {
        if (isScreen(tabId)) {
          out.add(tabId);
        }
      }
      return;
    }
    for (const child of node.children) {
      walk(child);
    }
  };
  walk(state.root);
  for (const win of state.floating) {
    walk(win.node);
  }
}

function findFocusedActiveScreen(state: LatticeWorkspaceState): Screen | null {
  const targetId = state.focusedNodeId;
  const search = (node: LatticeNode): string | null => {
    if (node.kind === 'tabs') {
      return node.id === targetId ? node.activeTab : null;
    }
    for (const child of node.children) {
      const hit = search(child);
      if (hit !== null) {
        return hit;
      }
    }
    return null;
  };
  const inRoot = search(state.root);
  if (inRoot !== null && isScreen(inRoot)) {
    return inRoot;
  }
  const fallbackTab = findFirstTabsNode(state.root)?.activeTab ?? null;
  return fallbackTab !== null && isScreen(fallbackTab) ? fallbackTab : null;
}

const HEAVY_UNMOUNT_SCREENS: ReadonlySet<Screen> = new Set(['lookup']);
const MAX_WARM_HIDDEN_SCREENS = 6;

export function updateMountedScreens(
  current: Screen,
  latticeEnabled: boolean,
  latticeState: LatticeWorkspaceState,
  warmHistory: readonly Screen[],
): { readonly mounted: ReadonlySet<Screen>; readonly nextWarm: readonly Screen[] } {
  const visible = new Set<Screen>([current]);
  if (latticeEnabled) {
    collectVisibleLayoutScreens(latticeState, visible);
  }
  let nextWarm = warmHistory.filter((s) => !HEAVY_UNMOUNT_SCREENS.has(s) && !visible.has(s));
  if (!HEAVY_UNMOUNT_SCREENS.has(current)) {
    nextWarm = [current, ...nextWarm];
  }
  const keptHidden = nextWarm.filter((s) => !visible.has(s)).slice(0, MAX_WARM_HIDDEN_SCREENS);
  const mounted = new Set<Screen>(visible);
  for (const s of keptHidden) {
    mounted.add(s);
  }
  return {
    mounted,
    nextWarm: [...[...visible].filter((s) => !HEAVY_UNMOUNT_SCREENS.has(s)), ...keptHidden],
  };
}

function setsEqual(a: ReadonlySet<Screen>, b: ReadonlySet<Screen>): boolean {
  if (a.size !== b.size) {
    return false;
  }
  for (const item of a) {
    if (!b.has(item)) {
      return false;
    }
  }
  return true;
}

function isTestEnvironment(): boolean {
  if (typeof navigator !== 'undefined' && /happy-dom|jsdom/iu.test(navigator.userAgent)) {
    return true;
  }
  return import.meta.env?.MODE === 'test';
}

export function AppScreenOutlet(): JSX.Element {
  const location = useLocation();
  const params = useParams({ strict: false });
  const [, appActions] = useAppContext();
  const layout = useMainLayoutProps();
  const routeLattice = useRouteLatticeStore();

  const initialFallback = untrack(() => layout.fallbackScreen());
  let fallbackChanged = false;
  const screen = createMemo<Screen>(() => {
    const current = layout.fallbackScreen();
    if (current !== initialFallback) {
      fallbackChanged = true;
    }
    if (fallbackChanged && isScreen(current)) {
      return current;
    }
    const urlPath = location().pathname;
    const urlParam = params().screen;
    if (urlPath !== '/' || urlParam !== undefined) {
      return screenFromLocation(urlPath, urlParam, isScreen(current) ? current : 'overview');
    }
    return isScreen(current) ? current : 'overview';
  });
  const canvas = layout.canvas;
  const repo = layout.currentRepo;

  const [mountedScreens, setMountedScreens] = createSignal<ReadonlySet<Screen>>(
    new Set([screen()]),
  );

  const applyMountedScreens = (target: ReadonlySet<Screen>): void => {
    setMountedScreens((prev) => (setsEqual(prev, target) ? prev : target));
  };

  // Evicting a warm screen tears its DOM down, which is far too expensive to run inside the
  // frame that paints the new route. Newly required screens mount synchronously; any
  // eviction lands on the next animation frame, so the mount set stays bounded to
  // `MAX_WARM_HIDDEN_SCREENS` one frame later.
  let pruneFrameId = 0;

  const cancelScheduledPrune = (): void => {
    if (
      pruneFrameId !== 0 &&
      typeof window !== 'undefined' &&
      typeof window.cancelAnimationFrame === 'function'
    ) {
      window.cancelAnimationFrame(pruneFrameId);
    }
    pruneFrameId = 0;
  };

  const schedulePrune = (target: ReadonlySet<Screen>): void => {
    cancelScheduledPrune();
    if (typeof window === 'undefined' || typeof window.requestAnimationFrame !== 'function') {
      applyMountedScreens(target);
      return;
    }
    pruneFrameId = window.requestAnimationFrame(() => {
      pruneFrameId = 0;
      applyMountedScreens(target);
    });
  };

  let warmHistory: readonly Screen[] = [];
  let lastActivatedScreen: Screen | null = null;
  let wasLatticeEnabled = untrack(() => routeLattice.enabled());

  // Screen activation writes lattice state, so it lives in its own effect: keeping it in
  // the computed below made every Lattice-mode switch run the computed twice synchronously.
  createEffect(
    on([screen, () => routeLattice.enabled()], ([current, enabled]) => {
      const isNewScreen = current !== lastActivatedScreen || !wasLatticeEnabled;
      lastActivatedScreen = current;
      wasLatticeEnabled = enabled;
      if (enabled && isNewScreen) {
        routeLattice.activateScreen(current);
      }
    }),
  );

  // A screen change means a transition is settling: hold background warmup off it.
  createEffect(on(screen, () => pauseIdlePrefetch(400), { defer: true }));

  // Leaving Ideas by any route ends writing mode so the shell chrome comes back.
  createEffect(
    on(
      screen,
      (current) => {
        if (current !== 'ideas') {
          setIdeasWriting(false);
          setIdeasMapActive(false);
        }
      },
      { defer: true },
    ),
  );

  createComputed(() => {
    const current = screen();
    const enabled = routeLattice.enabled();
    const currentLayout = enabled ? routeLattice.state() : untrack(() => routeLattice.state());
    const { mounted, nextWarm } = updateMountedScreens(
      current,
      enabled,
      currentLayout,
      warmHistory,
    );
    warmHistory = nextWarm;
    if (isTestEnvironment()) {
      applyMountedScreens(mounted);
      return;
    }
    // Union first: the active screen paints immediately instead of waiting on the teardown
    // of the screen being evicted.
    setMountedScreens((prev) => {
      const union = new Set<Screen>(prev);
      for (const id of mounted) {
        union.add(id);
      }
      return setsEqual(prev, union) ? prev : union;
    });
    schedulePrune(mounted);
  });

  onCleanup(() => {
    cancelScheduledPrune();
    routeLattice.registerContext(null);
  });

  const renderScreenBody = (id: Screen): JSX.Element => {
    switch (id) {
      case 'overview':
        return <OverviewView />;
      case 'next':
        return (
          <NextView
            projectId={layout.activeProjectId() ?? undefined}
            boardId={layout.activeBoardId() ?? undefined}
            repoPath={repo() ?? undefined}
          />
        );
      case 'tasks':
        return (
          <TasksView
            projectId={layout.activeProjectId() ?? undefined}
            boardId={layout.activeBoardId() ?? undefined}
          />
        );
      case 'team':
        return <TeamView />;
      case 'chats':
        return (
          <Show
            when={!isT3ChatActive()}
            fallback={<div class="h-full w-full" data-testid="t3-chat-screen-slot" />}
          >
            <ChatsView
              projectId={layout.activeProjectId() ?? undefined}
              boardId={layout.activeBoardId() ?? undefined}
              repoPath={repo() ?? undefined}
              initialSessionId={canvas().sessionId}
            />
          </Show>
        );
      case 'graph':
        return (
          <GraphView
            boardId={layout.activeBoardId() ?? undefined}
            initialNodeId={canvas().thoughtId}
            repoPath={repo() ?? undefined}
          />
        );
      case 'flows':
        return <FlowsView repoPath={repo() ?? undefined} />;
      case 'improve':
        return (
          <ImproveView
            boardId={layout.activeBoardId() ?? undefined}
            repoPath={repo() ?? undefined}
          />
        );
      case 'ideas':
        return <IdeasView />;
      case 'memory':
        return (
          <MemoryView
            createModalOpen={layout.createMemoryOpen()}
            onOpenChangeCreateModal={layout.setCreateMemoryOpen}
          />
        );
      case 'lookup':
        return <LookupView />;
      case 'settings':
        return <SettingsView />;
      default:
        return <OverviewView />;
    }
  };

  const views = createMemo<readonly LatticeViewDefinition[]>(() =>
    ROUTE_SCREEN_LIST.map((meta) => ({
      id: meta.id,
      title: SCREEN_TITLES[meta.id],
      icon: meta.icon,
      render: (ctx) => (
        <Show when={mountedScreens().has(meta.id)}>
          <ScreenPane screen={meta.id} active={ctx.isActive}>
            {renderScreenBody(meta.id)}
          </ScreenPane>
        </Show>
      ),
    })),
  );

  const handleWorkspaceChange = (next: LatticeWorkspaceState): void => {
    const prev = routeLattice.state();
    routeLattice.setState(next);
    const focused = findFocusedActiveScreen(next);
    const prevFocused = findFocusedActiveScreen(prev);
    if (focused !== null && focused !== screen() && focused !== prevFocused) {
      appActions.setScreen(focused);
    }
  };

  return (
    <Show
      when={routeLattice.enabled()}
      fallback={
        <For each={ROUTE_SCREEN_LIST}>
          {(entry) => (
            <Show when={mountedScreens().has(entry.id)}>
              <ScreenPane screen={entry.id} active={screen() === entry.id}>
                {renderScreenBody(entry.id)}
              </ScreenPane>
            </Show>
          )}
        </For>
      }
    >
      <Suspense fallback={<PaneSkeleton label="Loading workspace" />}>
        <LazyLatticeWorkspace
          views={views()}
          controlledState={routeLattice.state()}
          onStateChange={handleWorkspaceChange}
          zoomMode={routeLattice.zoomMode()}
          onZoomModeChange={routeLattice.setZoomMode}
          showZoomBar={false}
          hideSingleRootHeader={routeLattice.hideSingleHeader()}
          onContextReady={(ctx) => routeLattice.registerContext(ctx)}
          persist={false}
        />
      </Suspense>
    </Show>
  );
}
