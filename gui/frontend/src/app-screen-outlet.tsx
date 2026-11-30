import { useLocation, useParams } from '@tanstack/solid-router';
import {
  For,
  Show,
  Suspense,
  createComputed,
  createMemo,
  createSignal,
  lazy,
  onCleanup,
  onMount,
  untrack,
  type JSX,
  type ParentProps,
} from 'solid-js';
import {
  LatticeWorkspace,
  findFirstTabsNode,
  type LatticeNode,
  type LatticeViewDefinition,
  type LatticeWorkspaceState,
} from './components/lattice';
import { ScopedErrorBoundary } from './components/scoped-error-boundary';
import { useAppContext } from './context/app-context';
import { useMainLayoutProps } from './context/main-layout-props';
import { ROUTE_SCREEN_LIST } from './features/workspace/route-lattice-presets';
import { screenFromLocation } from './lib/canvas-route-search';
import { useRouteLatticeStore } from './stores/route-lattice-store';
import type { Screen } from './types/workspace';
import { isScreen } from './types/workspace';

const SCREEN_TITLES: Readonly<Record<Screen, string>> = {
  overview: 'Overview',
  next: 'Next',
  tasks: 'Tasks',
  chats: 'Chats',
  graph: 'Graph',
  flows: 'Flows',
  tracker: 'Tracker',
  improve: 'Improve',
  memory: 'Memory',
  lookup: 'Lookup',
  settings: 'Settings',
};

const loadChatsView = () => import('./features/chats/chats-view');
const loadGraphView = () => import('./features/graph/graph-view');
const loadImproveView = () => import('./features/improve/improve-view');
const loadLookupView = () => import('./features/lookup/lookup-view');
const loadMemoryView = () => import('./features/memory/memory-view');
const loadNextView = () => import('./features/next/next-view');
const loadOverviewView = () => import('./features/overview/overview-view');
const loadSettingsView = () => import('./features/settings/settings-view');
const loadTasksView = () => import('./features/tasks/tasks-view');
const loadTrackerView = () => import('./features/tracker/tracker-view');
const loadFlowsView = () => import('./features/flows/flows-view');

const PRELOADERS: readonly (readonly [Screen, () => Promise<unknown>])[] = [
  ['overview', loadOverviewView],
  ['graph', loadGraphView],
  ['chats', loadChatsView],
  ['tasks', loadTasksView],
  ['tracker', loadTrackerView],
  ['next', loadNextView],
  ['improve', loadImproveView],
  ['memory', loadMemoryView],
  ['lookup', loadLookupView],
  ['flows', loadFlowsView],
  ['settings', loadSettingsView],
];

const ChatsView = lazy(() => loadChatsView().then((m) => ({ default: m.ChatsView })));
const GraphView = lazy(() => loadGraphView().then((m) => ({ default: m.GraphView })));
const ImproveView = lazy(() => loadImproveView().then((m) => ({ default: m.ImproveView })));
const LookupView = lazy(() => loadLookupView().then((m) => ({ default: m.LookupView })));
const MemoryView = lazy(() => loadMemoryView().then((m) => ({ default: m.MemoryView })));
const NextView = lazy(() => loadNextView().then((m) => ({ default: m.NextView })));
const OverviewView = lazy(() => loadOverviewView().then((m) => ({ default: m.OverviewView })));
const SettingsView = lazy(() => loadSettingsView().then((m) => ({ default: m.SettingsView })));
const TasksView = lazy(() => loadTasksView().then((m) => ({ default: m.TasksView })));
const TrackerView = lazy(() => loadTrackerView().then((m) => ({ default: m.TrackerView })));
const FlowsView = lazy(() => loadFlowsView().then((m) => ({ default: m.FlowsView })));

interface ScreenPaneProps extends ParentProps {
  readonly screen: Screen;
  readonly active: boolean;
}

function ScreenPane(props: ScreenPaneProps): JSX.Element {
  return (
    <div
      data-screen-pane={props.screen}
      class={
        props.active
          ? 'flex h-full w-full min-h-0 min-w-0 flex-1 flex-col overflow-hidden'
          : 'hidden'
      }
      aria-hidden={!props.active}
      inert={!props.active ? true : undefined}
    >
      <ScopedErrorBoundary
        scope={`screen:${props.screen}`}
        title={`${SCREEN_TITLES[props.screen]} view failed to render`}
        variant="panel"
      >
        <Suspense
          fallback={
            <div class="flex flex-1 items-center justify-center text-xs text-muted">
              Loading view…
            </div>
          }
        >
          {props.children}
        </Suspense>
      </ScopedErrorBoundary>
    </div>
  );
}

function isTestEnvironment(): boolean {
  if (typeof navigator !== 'undefined' && /happy-dom|jsdom/iu.test(navigator.userAgent)) {
    return true;
  }
  return import.meta.env?.MODE === 'test';
}

function preloadRemainingScreens(active: Screen): void {
  for (const [id, loader] of PRELOADERS) {
    if (id !== active) {
      void loader().catch(() => {});
    }
  }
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

export function AppScreenOutlet(): JSX.Element {
  const location = useLocation();
  const params = useParams({ strict: false });
  const [, appActions] = useAppContext();
  const layout = useMainLayoutProps();
  const routeLattice = useRouteLatticeStore();

  const initialFallback = untrack(() => layout.fallbackScreen());
  let fallbackChanged = false;
  const screen = (): Screen => {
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
  };
  const canvas = layout.canvas;
  const repo = layout.currentRepo;

  const [mountedScreens, setMountedScreens] = createSignal<ReadonlySet<Screen>>(
    new Set([screen()]),
  );

  let lastActivatedScreen: Screen | null = null;
  let wasLatticeEnabled = untrack(() => routeLattice.enabled());

  createComputed(() => {
    const current = screen();
    const enabled = routeLattice.enabled();
    if (enabled && (current !== lastActivatedScreen || !wasLatticeEnabled)) {
      lastActivatedScreen = current;
      routeLattice.activateScreen(current);
    }
    wasLatticeEnabled = enabled;
    setMountedScreens((prev) => {
      const next = new Set(prev);
      const beforeSize = next.size;
      next.add(current);
      if (enabled) {
        collectVisibleLayoutScreens(routeLattice.state(), next);
      }
      return next.size === beforeSize ? prev : next;
    });
  });

  createComputed(() => {
    if (!routeLattice.enabled()) {
      return;
    }
    const currentLayout = routeLattice.state();
    setMountedScreens((prev) => {
      const next = new Set(prev);
      const beforeSize = next.size;
      collectVisibleLayoutScreens(currentLayout, next);
      return next.size === beforeSize ? prev : next;
    });
  });

  onMount(() => {
    if (isTestEnvironment()) {
      return;
    }
    const active = screen();
    const win = window as Window & {
      readonly requestIdleCallback?: (
        cb: () => void,
        opts?: { readonly timeout: number },
      ) => number;
      readonly cancelIdleCallback?: (handle: number) => void;
    };
    if (typeof win.requestIdleCallback === 'function') {
      const idleId = win.requestIdleCallback(() => preloadRemainingScreens(active), {
        timeout: 600,
      });
      onCleanup(() => {
        win.cancelIdleCallback?.(idleId);
      });
      return;
    }
    const timer = window.setTimeout(() => preloadRemainingScreens(active), 150);
    onCleanup(() => {
      window.clearTimeout(timer);
    });
  });

  onCleanup(() => {
    routeLattice.registerContext(null);
  });

  const renderScreenBody = (id: Screen): JSX.Element => {
    switch (id) {
      case 'overview':
        return <OverviewView />;
      case 'next':
        return <NextView />;
      case 'tasks':
        return <TasksView />;
      case 'chats':
        return (
          <ChatsView
            projectId={layout.activeProjectId() ?? undefined}
            boardId={layout.activeBoardId() ?? undefined}
            repoPath={repo() ?? undefined}
            initialSessionId={canvas().sessionId}
          />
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
      case 'tracker':
        return (
          <TrackerView
            boardId={layout.activeBoardId() ?? undefined}
            repoPath={repo() ?? undefined}
          />
        );
      case 'improve':
        return (
          <ImproveView
            boardId={layout.activeBoardId() ?? undefined}
            repoPath={repo() ?? undefined}
          />
        );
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
      <LatticeWorkspace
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
    </Show>
  );
}
