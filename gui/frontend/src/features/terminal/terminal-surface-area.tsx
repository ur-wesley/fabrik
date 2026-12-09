import { For, Show, createEffect, createMemo, splitProps, type JSX } from 'solid-js';
import { Button } from '../../components/ui/button';
import { resolveTerminalLayout } from '../../lib/terminal-split-tree';
import { cn } from '../../lib/utils';
import { createTabHotkeys, isDeepestTabScope } from '../../lib/tab-hotkeys';
import { useTerminalStore } from '../../stores/terminal-store';
import { Capability } from '../../../bindings/github.com/ur-wesley/fabrik/gui/internal/remoteserver/models';
import { useRemotePermissions } from '../environments/use-remote-permissions';
import {
  MAX_TERMINAL_PANES,
  type TerminalDockPlacement,
  type TerminalTab,
} from '../../types/terminal';
import { GhosttySurface } from './ghostty-surface';
import { TerminalSplitLayout } from './terminal-split-layout';
import { TerminalTabBar } from './terminal-tab-bar';
import { EmptyState } from '../../components/ui/empty-state';

export interface TerminalSurfaceAreaProps {
  readonly repoPath: string | null;
  readonly compact?: boolean;
  readonly placement?: TerminalDockPlacement;
  readonly onTogglePlacement?: () => void;
  readonly onOpenFile?: (fileRef: string) => void;
  readonly class?: string;
}

export function TerminalSurfaceArea(props: TerminalSurfaceAreaProps): JSX.Element {
  const [local] = splitProps(props, [
    'repoPath',
    'compact',
    'placement',
    'onTogglePlacement',
    'onOpenFile',
    'class',
  ]);
  const store = useTerminalStore();
  const perms = useRemotePermissions();
  let rootEl: HTMLDivElement | undefined;

  const repo = (): string => local.repoPath ?? '';
  const tabs = () => store.tabsForRepo(repo());
  // Key <For> by primitive tab ID strings so metadata updates (title/unread/focus)
  // never unmount and re-boot mounted Ghostty WASM instances.
  const tabIds = createMemo<readonly string[]>(() => tabs().map((t) => t.id));
  const activeTab = () => store.activeTabForRepo(repo());

  const findTab = (tabId: string): TerminalTab | undefined => tabs().find((t) => t.id === tabId);

  // Every terminal call reaches the engine, so all of it waits for CapTerminal: a restricted remote
  // never detects shells, lists sessions or wakes a dormant tab (and never toasts a denial).
  const canTerminal = (): boolean => perms.can(Capability.CapTerminal);

  createEffect(() => {
    if (canTerminal()) {
      void store.ensureInitialized();
    }
  });

  // Sessions other GUIs started on this engine appear as tabs of the repo whose dock is shown.
  createEffect(() => {
    const currentRepo = repo();
    if (canTerminal() && currentRepo !== '') {
      void store.adoptRepoSessions(currentRepo);
    }
  });

  createEffect(() => {
    const currentRepo = repo();
    const active = activeTab();
    if (canTerminal() && currentRepo !== '' && active !== null) {
      void store.ensureInitialized().then(() => store.wakeTabIfDormant(currentRepo, active.id));
    }
  });

  createTabHotkeys({
    mode: 'terminal',
    isEnabled: (e) => repo() !== '' && isDeepestTabScope('terminal', e?.target),
    onNewTab: () => handleNewTab(),
    onCloseTab: () => {
      const active = activeTab();
      const currentRepo = repo();
      if (active === null || currentRepo === '') {
        return;
      }
      const willEmpty = tabs().length <= 1 && active.panes.length <= 1;
      void store.closePane(currentRepo, active.id, active.focusedSessionId).then(() => {
        if (willEmpty) {
          rootEl?.focus();
        }
      });
    },
    onReopenTab: () => {
      const currentRepo = repo();
      if (currentRepo !== '') {
        void store.reopenTab(currentRepo);
      }
    },
    onStepTab: (delta) => {
      const currentRepo = repo();
      if (currentRepo !== '') {
        store.stepTab(currentRepo, delta);
      }
    },
    onStepPane: (delta) => {
      const active = activeTab();
      const currentRepo = repo();
      if (active !== null && currentRepo !== '') {
        store.focusAdjacentPane(currentRepo, active.id, delta);
      }
    },
    onSelectSlot: (slot) => {
      const currentRepo = repo();
      if (currentRepo !== '') {
        store.selectTabSlot(currentRepo, slot);
      }
    },
  });

  const handleNewTab = (opts?: { shellId?: string; command?: string; title?: string }): void => {
    const currentRepo = repo();
    if (currentRepo === '') {
      return;
    }
    void store.createTab(currentRepo, opts);
  };

  const handleSplit = (direction: 'horizontal' | 'vertical', targetSessionId?: string): void => {
    const active = activeTab();
    const currentRepo = repo();
    if (active === null || currentRepo === '') {
      return;
    }
    void store.splitTab(currentRepo, active.id, direction, targetSessionId);
  };

  const handleSendInterrupt = (): void => {
    const active = activeTab();
    if (active === null) {
      return;
    }
    void store.sendSignal(active.focusedSessionId, 'INT');
  };

  const handleRestartFocused = (): void => {
    const active = activeTab();
    const currentRepo = repo();
    if (active === null || currentRepo === '') {
      return;
    }
    void store.restartSession(currentRepo, active.id, active.focusedSessionId);
  };

  const handleCloseFocusedPane = (): void => {
    const active = activeTab();
    const currentRepo = repo();
    if (active === null || currentRepo === '') {
      return;
    }
    const willEmpty = tabs().length <= 1 && active.panes.length <= 1;
    void store.closePane(currentRepo, active.id, active.focusedSessionId).then(() => {
      if (willEmpty) {
        rootEl?.focus();
      }
    });
  };

  const handleToggleSplitDirection = (): void => {
    const active = activeTab();
    const currentRepo = repo();
    if (active === null || currentRepo === '') {
      return;
    }
    store.toggleSplitDirection(currentRepo, active.id);
  };

  return (
    <div
      ref={(el) => {
        rootEl = el;
      }}
      data-tab-scope="terminal"
      tabIndex={-1}
      class={cn('flex min-h-0 flex-1 flex-col overflow-hidden bg-base outline-none', local.class)}
    >
      <TerminalTabBar
        repoPath={repo()}
        tabs={tabs()}
        activeTabId={activeTab()?.id ?? null}
        onSelectTab={(tabId) => store.selectTab(repo(), tabId)}
        onNewTab={handleNewTab}
        onCloseTab={(tabId) => void store.closeTab(repo(), tabId)}
        onCloseSession={(tabId) => void store.closeTab(repo(), tabId, { killSessions: true })}
        onRenameTab={(tabId, title) => store.renameTab(repo(), tabId, title)}
        onSplitRight={() => handleSplit('horizontal')}
        onSplitDown={() => handleSplit('vertical')}
        onToggleSplitDirection={handleToggleSplitDirection}
        onCloseFocusedPane={handleCloseFocusedPane}
        onSendInterrupt={handleSendInterrupt}
        onRestartFocused={handleRestartFocused}
        compact={local.compact}
        placement={local.placement}
        onTogglePlacement={local.onTogglePlacement}
      />

      <Show
        when={repo() !== ''}
        fallback={
          <EmptyState
            class="flex-1"
            icon="i-mdi-console"
            title="Open a project tab to launch its terminal"
          />
        }
      >
        <Show
          when={tabIds().length > 0}
          fallback={
            <EmptyState
              class="flex-1"
              icon="i-mdi-console"
              title="No open terminal sessions for this project"
              action={
                <Button
                  size="sm"
                  variant="secondary"
                  disabled={!canTerminal()}
                  title={perms.deniedTitle(Capability.CapTerminal)}
                  onClick={() => handleNewTab()}
                >
                  <span class="i-mdi-plus size-3.5" aria-hidden="true" />
                  <span>Open Terminal</span>
                </Button>
              }
            />
          }
        >
          <div class="relative flex min-h-0 flex-1 overflow-hidden">
            <For each={tabIds()}>
              {(tabId) => {
                const tab = () => findTab(tabId);
                const isTabActive = (): boolean => tabId === activeTab()?.id;
                const panes = () => tab()?.panes ?? [];
                const isSplit = (): boolean => panes().length > 1;
                const canSplit = (): boolean => panes().length < MAX_TERMINAL_PANES;
                return (
                  <div
                    class={cn(
                      'min-h-0 min-w-0 flex-1 overflow-hidden',
                      isTabActive() ? 'flex' : 'hidden',
                    )}
                  >
                    <TerminalSplitLayout
                      layout={resolveTerminalLayout(
                        tab() ?? { panes: [], splitDirection: 'horizontal' },
                      )}
                      paneIds={panes()}
                      minPanePx={120}
                      onResizeSplit={(splitId, ratio) =>
                        store.resizeSplit(repo(), tabId, splitId, ratio)
                      }
                      renderPane={(sid) => (
                        <Show
                          when={!sid.startsWith('dormant:')}
                          fallback={
                            <div class="flex flex-1 items-center justify-center text-meta text-muted">
                              Restoring terminal session…
                            </div>
                          }
                        >
                          <GhosttySurface
                            sessionId={sid}
                            repoPath={repo()}
                            active={isTabActive()}
                            focused={
                              isTabActive() && (!isSplit() || tab()?.focusedSessionId === sid)
                            }
                            isSplit={isSplit()}
                            canSplit={canSplit()}
                            onFocusPane={() => store.focusPane(repo(), tabId, sid)}
                            onRestart={() => void store.restartSession(repo(), tabId, sid)}
                            onClosePane={() => void store.closePane(repo(), tabId, sid)}
                            onSplitRight={() => handleSplit('horizontal', sid)}
                            onSplitDown={() => handleSplit('vertical', sid)}
                            onToggleSplitDirection={handleToggleSplitDirection}
                            onSendInterrupt={() => void store.sendSignal(sid, 'INT')}
                            onOpenFile={local.onOpenFile}
                          />
                        </Show>
                      )}
                    />
                  </div>
                );
              }}
            </For>
          </div>
        </Show>
      </Show>
    </div>
  );
}
