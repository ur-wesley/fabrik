import { onCleanup, onMount, type Accessor } from 'solid-js';
import { createShortcut } from '@solid-primitives/keyboard';
import { createAppHotkey, isHotkeyEventConsumed, isHotkeyRecording } from '../../lib/hotkeys';
import { createNavigationHotkeys } from '../../lib/navigation-hotkeys';
import type { NavHistoryState, NavSnapshot } from '../../lib/nav-history';
import { withRouterSyncMuted } from '../../lib/router-sync-mute';
import { findVisibleSearchInput, focusSearch, isEditable } from '../../lib/shortcuts';
import { requestNewHomeChat } from '../../features/chats/home-chat-intent';
import { createTabHotkeys, hasActiveTabScope } from '../../lib/tab-hotkeys';
import { fabrikRouter } from '../../router';
import { FABRIK_FOCUS_QUICK_REACH } from '../../stores/quick-reach-store';
import { useTerminalStore } from '../../stores/terminal-store';
import { useWorkbenchStore } from '../../stores/workbench-prefs';
import type { CanvasDeepLink } from '../../types/canvas';
import type { Screen } from '../../types/workspace';
import {
  buildRouterSearch,
  type FabrikRouterSearch,
  type parseCanvasSearch,
} from '../../lib/canvas-route-search';

export interface UseAppShortcutsOptions {
  readonly currentRepo: Accessor<string | null>;
  readonly screen: Accessor<Screen>;
  readonly dropDrawerOpen: Accessor<boolean>;
  readonly canvasLink: Accessor<CanvasDeepLink>;
  readonly pickerOpen: Accessor<boolean>;
  readonly commandPaletteOpen: Accessor<boolean>;
  readonly searchQuery: Accessor<string>;
  readonly navHistory: Accessor<NavHistoryState>;
  readonly setNavHistory: (next: NavHistoryState) => void;
  readonly currentRouterSearch: () => ReturnType<typeof parseCanvasSearch>;
  readonly navigateScreenRoute: (
    nextScreen: Screen,
    opts?: { readonly replace?: boolean; readonly search?: FabrikRouterSearch },
  ) => void;
  readonly applyNavSnapshot: (snap: NavSnapshot) => void;
  readonly goBack: () => void;
  readonly goForward: () => void;
  readonly setPicker: (open: boolean) => void;
  readonly stepTab: (delta: number) => void;
  readonly closeTab: (path: string) => void;
  readonly reopenTab: () => void;
  readonly selectTabSlot: (slot: number) => void;
  readonly toggleDropDrawer: () => void;
  readonly toggleCommandPalette: () => void;
  readonly setCommandPaletteOpen: (open: boolean) => void;
  readonly requestNewRoot: () => void;
  readonly setSearchQuery: (query: string) => void;
  readonly setScreen: (screen: Screen) => void;
}

function createPopStateHandler(opts: UseAppShortcutsOptions) {
  return (event: PopStateEvent): void => {
    const state: unknown = event.state;
    if (typeof state !== 'object' || state === null) {
      return;
    }
    const raw: unknown = Reflect.get(state, 'fabrikNav');
    if (typeof raw !== 'number') {
      return;
    }
    const hist = opts.navHistory();
    const entry = hist.entries[raw];
    if (entry === undefined) {
      return;
    }
    opts.setNavHistory({ entries: hist.entries, index: raw });
    opts.applyNavSnapshot(entry);
  };
}

function createMouseUpHandler(opts: UseAppShortcutsOptions) {
  return (event: MouseEvent): void => {
    if (opts.commandPaletteOpen() || opts.pickerOpen()) {
      return;
    }
    if (event.button === 3) {
      event.preventDefault();
      opts.goBack();
    }
    if (event.button === 4) {
      event.preventDefault();
      opts.goForward();
    }
  };
}

export function useAppShortcuts(opts: UseAppShortcutsOptions): void {
  const terminalStore = useTerminalStore();

  createAppHotkey(
    'workspace.toggleTerminal',
    () => {
      void terminalStore.toggleDock(opts.currentRepo());
    },
    { stopPropagation: true },
  );

  createAppHotkey(
    'workspace.newTerminalTab',
    () => {
      const repo = opts.currentRepo();
      if (repo !== null && repo !== '') {
        void terminalStore.openDock(repo).then(() => terminalStore.createTab(repo));
      } else {
        void terminalStore.toggleDock(repo);
      }
    },
    { stopPropagation: true },
  );

  onMount(() => {
    const loc = fabrikRouter.state.location;
    const firstSegment = loc.pathname.split('/').filter(Boolean)[0];
    if (loc.pathname === '/' || loc.pathname === '' || firstSegment === undefined) {
      withRouterSyncMuted(() => {
        opts.navigateScreenRoute(opts.screen(), {
          replace: true,
          search: buildRouterSearch({
            repo: opts.currentRepo(),
            dropDrawerOpen: opts.dropDrawerOpen(),
            canvas: opts.canvasLink(),
            screen: opts.screen(),
            prev: opts.currentRouterSearch(),
          }),
        });
      });
    }
    const onPopState = createPopStateHandler(opts);
    const onMouseUp = createMouseUpHandler(opts);
    void terminalStore.ensureInitialized();
    window.addEventListener('popstate', onPopState);
    window.addEventListener('mouseup', onMouseUp);
    onCleanup(() => {
      window.removeEventListener('popstate', onPopState);
      window.removeEventListener('mouseup', onMouseUp);
    });
  });

  createAppHotkey('workspace.navBack', () => {
    opts.goBack();
  });
  createAppHotkey('workspace.navForward', () => {
    opts.goForward();
  });

  createTabHotkeys({
    mode: 'browser',
    isEnabled: (e) =>
      !opts.commandPaletteOpen() &&
      !opts.pickerOpen() &&
      document.querySelector('[role="dialog"]') === null &&
      !hasActiveTabScope(e?.target),
    onCloseTab: () => {
      const repo = opts.currentRepo();
      if (repo !== null) {
        opts.closeTab(repo);
      }
    },
    onReopenTab: () => {
      opts.reopenTab();
    },
    onStepTab: (delta) => {
      opts.stepTab(delta);
    },
    onSelectSlot: (slot) => {
      opts.selectTabSlot(slot);
    },
  });

  createAppHotkey('workspace.projectPicker', () => {
    opts.setPicker(!opts.pickerOpen());
  });
  createAppHotkey(
    'search.focus',
    (e) => {
      if (focusSearch() && e !== null) {
        e.preventDefault();
      }
    },
    { preventDefault: false },
  );
  createAppHotkey('workspace.dropDrawer', () => {
    opts.toggleDropDrawer();
  });
  createAppHotkey('workspace.quickReach', () => {
    window.dispatchEvent(new CustomEvent(FABRIK_FOCUS_QUICK_REACH));
  });
  createAppHotkey('workspace.openHome', () => {
    opts.setScreen('chats');
    requestNewHomeChat();
  });
  createAppHotkey('workspace.commandPalette', () => {
    opts.toggleCommandPalette();
  });
  createAppHotkey('workspace.newRoot', () => {
    opts.requestNewRoot();
  });
  createAppHotkey('workspace.toggleWorkbench', () => {
    useWorkbenchStore().toggleForScreen(opts.screen());
  });

  createShortcut(
    ['ESCAPE'],
    (e) => {
      if (isHotkeyRecording() || isHotkeyEventConsumed(e)) {
        return;
      }
      if (opts.commandPaletteOpen()) {
        opts.setCommandPaletteOpen(false);
        return;
      }
      if (opts.pickerOpen()) {
        opts.setPicker(false);
        return;
      }
      if (e !== null && !isEditable(e.target) && opts.searchQuery() !== '') {
        opts.setSearchQuery('');
      }
    },
    { preventDefault: false },
  );

  createAppHotkey(
    'search.quickFocus',
    (e) => {
      if (e === null || isEditable(e.target)) {
        return;
      }
      const input = findVisibleSearchInput();
      if (input && document.activeElement !== input) {
        e.preventDefault();
        focusSearch();
      }
    },
    { preventDefault: false, allowInEditable: false },
  );

  for (const key of ['ArrowDown', 'ArrowUp', 'Enter'] as const) {
    createShortcut(
      [key],
      (e) => {
        if (isHotkeyRecording() || isHotkeyEventConsumed(e)) {
          return;
        }
        const rawTarget = e === null ? null : e.target;
        const target = rawTarget instanceof HTMLElement ? rawTarget : null;
        const onBody = target === null || target === document.body;
        if (onBody && opts.screen() === 'tasks') {
          if (e !== null) {
            e.preventDefault();
          }
          window.dispatchEvent(new CustomEvent<string>('fabrik:board-nav', { detail: key }));
        }
      },
      { preventDefault: false },
    );
  }

  createNavigationHotkeys(
    (s) => {
      opts.setScreen(s);
    },
    () => opts.commandPaletteOpen() || opts.pickerOpen(),
  );
}
