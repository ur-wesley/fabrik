import { createEffect, onCleanup, onMount, type Accessor } from 'solid-js';
import { createShortcut } from '@solid-primitives/keyboard';
import { Capability } from '../../../bindings/github.com/ur-wesley/fabrik/gui/internal/remoteserver/models';
import { useRemotePermissions } from '../../features/environments/use-remote-permissions';
import { createAppHotkey, isHotkeyEventConsumed, isHotkeyRecording } from '../../lib/hotkeys';
import { createNavigationHotkeys } from '../../lib/navigation-hotkeys';
import type { NavHistoryState, NavSnapshot } from '../../lib/nav-history';
import { withRouterSyncMuted } from '../../lib/router-sync-mute';
import { findVisibleSearchInput, focusSearch, isEditable } from '../../lib/shortcuts';
import { requestNewHomeChat } from '../../features/chats/home-chat-intent';
import { routeNewChat } from '../../lib/chat-open-route';
import { isT3ChatActive } from '../../lib/t3-chat/settings';
import { isChatAvailable } from '../../lib/embed';
import { createTabHotkeys, hasActiveTabScope } from '../../lib/tab-hotkeys';
import { fabrikRouter } from '../../router';
import { FABRIK_FOCUS_QUICK_REACH } from '../../stores/quick-reach-store';
import { useTerminalStore } from '../../stores/terminal-store';
import { useWorkbenchStore } from '../../stores/workbench-prefs';
import type { CanvasDeepLink } from '../../types/canvas';
import type { Screen } from '../../types/workspace';
import type { SectionId as SettingsSectionId } from '../../features/settings/settings-sections';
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
  ) => Promise<void> | void;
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
  readonly openSettings: (section?: SettingsSectionId) => void;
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
  const perms = useRemotePermissions();

  createAppHotkey(
    'workspace.toggleTerminal',
    () => {
      if (!perms.can(Capability.CapTerminal)) {
        return;
      }
      void terminalStore.toggleDock(opts.currentRepo());
    },
    { stopPropagation: true },
  );

  createAppHotkey(
    'workspace.newTerminalTab',
    () => {
      const repo = opts.currentRepo();
      if (!perms.can(Capability.CapTerminal)) {
        return;
      }
      if (repo !== null && repo !== '') {
        void terminalStore.openDock(repo).then(() => terminalStore.createTab(repo));
      } else {
        void terminalStore.toggleDock(repo);
      }
    },
    { stopPropagation: true },
  );

  // Terminal init asks the engine for its shells, so it waits for the permission to be known: on a
  // restricted remote it must never fire, and on a permitted one it runs as soon as it loads.
  createEffect(() => {
    if (perms.can(Capability.CapTerminal)) {
      void terminalStore.ensureInitialized();
    }
  });

  onMount(() => {
    const loc = fabrikRouter.state.location;
    const firstSegment = loc.pathname.split('/').filter(Boolean)[0];
    if (loc.pathname === '/' || loc.pathname === '' || firstSegment === undefined) {
      void withRouterSyncMuted(() =>
        opts.navigateScreenRoute(opts.screen(), {
          replace: true,
          search: buildRouterSearch({
            repo: opts.currentRepo(),
            dropDrawerOpen: opts.dropDrawerOpen(),
            canvas: opts.canvasLink(),
            screen: opts.screen(),
            prev: opts.currentRouterSearch(),
          }),
        }),
      );
    }
    const onPopState = createPopStateHandler(opts);
    const onMouseUp = createMouseUpHandler(opts);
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
  createAppHotkey('workspace.openUsage', () => {
    opts.openSettings('usage');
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
  if (isChatAvailable()) {
    createAppHotkey('workspace.openHome', () => {
      if (isT3ChatActive()) {
        routeNewChat({ navigate: () => opts.setScreen('chats') });
        return;
      }
      opts.setScreen('chats');
      requestNewHomeChat();
    });
  }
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

  createNavigationHotkeys(
    (s) => {
      opts.setScreen(s);
    },
    () => opts.commandPaletteOpen() || opts.pickerOpen(),
  );
}
