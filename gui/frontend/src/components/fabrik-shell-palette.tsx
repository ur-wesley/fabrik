/* oxlint-disable eslint/max-lines -- palette routes chat and new-chat actions to the active surface. */
import { createEffect, createMemo, type Accessor, type JSX } from 'solid-js';
import { localOnly } from '../lib/local-only';
import { isChatAvailable } from '../lib/embed';
import { toast, Toaster, useSonner, type ToastT } from 'solid-sonner';
import type { AppActions, AppState } from '../context/app-context';
import { ideasWriting } from '../stores/ideas-focus';
import { cn } from '../lib/utils';
import { dispatchPaletteCommand } from '../lib/palette-events';
import type { createGraphStore } from '../stores/graph-store';
import type { useNotificationPrefs } from '../stores/notification-prefs';
import type { useTerminalStore } from '../stores/terminal-store';
import { useAppUpdatesStore } from '../stores/app-updates-store';
import { getWorkbenchScreenPolicy, useWorkbenchStore } from '../stores/workbench-prefs';
import type { CanvasBoard, CanvasModel } from '../types/canvas';
import type { Screen } from '../types/workspace';
import type { useShellPaletteData } from '../app/use-shell-palette-data';
import { CommandPalette } from './command-palette/command-palette';
import { routeChatOpen, routeNewChat } from '../lib/chat-open-route';
import { requestNewHomeChat } from '../lib/home-chat-intent';
import { isT3ChatActive } from '../lib/t3-chat/settings';
import { repoPathKey, toRecentRepo } from '../lib/repo';
import { resolvedTheme } from '../lib/theme';
import { ScopedErrorBoundary } from './scoped-error-boundary';
import { Capability } from '../../bindings/github.com/ur-wesley/fabrik/gui/internal/remoteserver/models';
import { useRemotePermissions } from '../features/environments/use-remote-permissions';
import { requestProjectPickerIntent } from '../features/workspace/project-picker-intent';
import { requestMoveChatToProject } from '../lib/move-chat-intent';

export interface FabrikShellOverlaysProps {
  readonly state: AppState;
  readonly actions: AppActions;
  readonly activeBoardId: Accessor<string | null>;
  readonly setActiveBoardId: (id: string | null) => void;
  readonly providers: Accessor<readonly string[]>;
  readonly activeProvider: Accessor<string>;
  readonly queuePaused: boolean;
  readonly onOpenReviewDiff: () => void;
  readonly nodes: readonly { readonly id: string; readonly title: string; readonly kind: string }[];
  readonly issues: readonly {
    readonly id: string;
    readonly title: string;
    readonly status: string;
  }[];
  readonly threads: ReturnType<ReturnType<typeof useShellPaletteData>['paletteThreads']>;
  readonly models: readonly CanvasModel[];
  readonly branches: readonly {
    readonly id: string;
    readonly name: string;
    readonly status: string;
  }[];
  readonly boards: readonly CanvasBoard[];
  readonly graphStore: ReturnType<typeof createGraphStore>;
  readonly notificationStore: ReturnType<typeof useNotificationPrefs>;
  readonly terminalStore: ReturnType<typeof useTerminalStore>;
  readonly onQuickCapture: (body: string) => void;
  readonly onNavigate: (screen: Screen) => void;
  readonly onSelectNode: (id: string) => void;
  readonly onSelectIssue: (id: string) => void;
  readonly onSpinDiscuss: (query: string) => void;
  readonly onToggleQueue: () => void;
  readonly onSwitchProvider: (provider: string) => void;
}

/** Toasts are suppressed while writing; only errors that arrived meanwhile are replayed afterwards. */
interface HeldErrorToast {
  readonly title: ToastT['title'];
  readonly description: ToastT['description'];
}

function IdeasToastGate(): null {
  const { toasts } = useSonner();
  const seen = new Map<ToastT['id'], ToastT['type']>();
  let held: HeldErrorToast[] = [];
  let wasWriting = false;

  const holdOrDrop = (item: ToastT): void => {
    if (seen.get(item.id) === item.type) {
      return;
    }
    seen.set(item.id, item.type);
    if (item.type === 'error') {
      held.push({ title: item.title, description: item.description });
    }
    toast.dismiss(item.id);
  };

  createEffect(() => {
    const writing = ideasWriting();
    if (writing === wasWriting) {
      return;
    }
    wasWriting = writing;
    if (writing) {
      seen.clear();
      for (const item of toast.getToasts()) {
        holdOrDrop(item);
      }
      return;
    }
    const pending = held;
    held = [];
    seen.clear();
    for (const item of pending) {
      if (item.title === undefined) {
        continue;
      }
      toast.error(
        item.title,
        item.description === undefined ? undefined : { description: item.description },
      );
    }
  });

  createEffect(() => {
    if (!ideasWriting()) {
      return;
    }
    for (const item of toasts()) {
      holdOrDrop(item);
    }
  });

  return null;
}

function openNewT3ChatIfActive(actions: AppActions, projectPath: string | null): boolean {
  if (!isT3ChatActive()) {
    return false;
  }
  routeNewChat({
    projectPath,
    navigate: () => actions.setScreen('chats'),
  });
  return true;
}

export function FabrikShellOverlays(props: FabrikShellOverlaysProps): JSX.Element {
  const workbenchStore = useWorkbenchStore();
  const appUpdatesStore = useAppUpdatesStore();
  const perms = useRemotePermissions();
  // Passing undefined hides a palette action, so a restricted remote never offers (or fires) a
  // terminal command, and its shell list stays empty instead of asking the engine.
  const canTerminal = (): boolean => perms.can(Capability.CapTerminal);
  const canAddProjects = (): boolean => perms.can(Capability.CapAddProjects);
  // Embedded hosts (T3) bring their own chat, so chat palette actions are hidden there too.
  const canChat = (): boolean => perms.can(Capability.CapChat) && isChatAvailable();
  const canClassicChat = (): boolean => canChat() && !isT3ChatActive();
  const paletteProjects = createMemo(() => {
    const openKeys = new Set(props.state.openTabs.map(repoPathKey));
    return [
      ...props.state.openTabs.map((path) => ({ ...toRecentRepo(path), open: true })),
      ...props.state.recentRepos
        .filter((repo) => !openKeys.has(repoPathKey(repo.path)))
        .map((repo) => ({ ...repo, open: false })),
    ];
  });

  return (
    <>
      <ScopedErrorBoundary
        scope="overlay:command-palette"
        title="Command palette failed"
        variant="compact"
        onDismiss={() => props.actions.setCommandPaletteOpen(false)}
      >
        <CommandPalette
          open={props.state.commandPaletteOpen}
          onOpenChange={props.actions.setCommandPaletteOpen}
          activeScreen={props.state.screen}
          boardId={props.activeBoardId()}
          repoPath={props.state.currentRepo}
          projects={paletteProjects()}
          onSelectProject={(path) => {
            props.actions.setCurrentRepo(path);
          }}
          onOpenProjectPicker={() => {
            requestProjectPickerIntent({ mode: 'browse' });
            // Let the palette dialog finish closing (and restore focus) before
            // the picker dialog grabs focus.
            setTimeout(() => props.actions.setPicker(true), 0);
          }}
          onNewProject={
            canAddProjects()
              ? () => {
                  requestProjectPickerIntent({ mode: 'create' });
                  setTimeout(() => props.actions.setPicker(true), 0);
                }
              : undefined
          }
          onMoveChatToProject={
            canClassicChat()
              ? () => {
                  if (props.state.screen !== 'chats') {
                    requestMoveChatToProject();
                    props.actions.setScreen('chats');
                    return;
                  }
                  dispatchPaletteCommand({ type: 'chats-move-to-project' });
                }
              : undefined
          }
          nodes={props.nodes}
          issues={props.issues}
          threads={isChatAvailable() ? props.threads : []}
          models={props.models}
          branches={props.branches}
          boards={props.boards.map((b) => ({ id: b.id, title: b.title || b.id }))}
          activeBoardId={props.activeBoardId()}
          providers={props.providers()}
          activeProvider={props.activeProvider()}
          queuePaused={props.queuePaused}
          soundsEnabled={props.notificationStore.prefs().soundsEnabled}
          onQuickCapture={props.onQuickCapture}
          onNavigate={props.onNavigate}
          onOpenOverviewSubroute={(subroute) => {
            props.actions.openOverview?.(subroute);
          }}
          onSelectNode={props.onSelectNode}
          onSelectIssue={props.onSelectIssue}
          onSelectThread={
            isChatAvailable()
              ? (boardId, sessionId) => {
                  routeChatOpen({
                    threadId: sessionId,
                    navigate: () => {
                      props.actions.navigateCanvas({ boardId, sessionId });
                      props.actions.setScreen('chats');
                    },
                  });
                }
              : undefined
          }
          onSelectFile={(filePath) => {
            void props.actions.openEntity({ kind: 'file', id: filePath });
          }}
          onRevealFileInExplorer={localOnly((filePath: string) => {
            void props.actions.revealFileInExplorer(filePath);
          })}
          onOpenFileInEditor={localOnly((filePath: string) => {
            void props.actions.openFileInExternalEditor(filePath);
          })}
          onSelectMemory={(obsId) => {
            void props.actions.openEntity({ kind: 'observation', id: obsId });
          }}
          onSelectModel={
            canClassicChat()
              ? (modelId) => {
                  dispatchPaletteCommand({ type: 'chats-switch-model', model: modelId });
                }
              : undefined
          }
          onSelectAgent={
            canClassicChat()
              ? (agent) => {
                  dispatchPaletteCommand({ type: 'chats-switch-agent', agent });
                }
              : undefined
          }
          onSelectThinking={
            canClassicChat()
              ? (thinking) => {
                  dispatchPaletteCommand({ type: 'chats-switch-thinking', thinking });
                }
              : undefined
          }
          onSelectBranch={(branchId) => {
            if (props.state.screen !== 'graph') {
              props.actions.setScreen('graph');
            }
            dispatchPaletteCommand({ type: 'graph-select-branch', branchId });
          }}
          onSelectBoard={(boardId) => {
            props.actions.navigateCanvas({ boardId });
            props.setActiveBoardId(boardId);
            void props.graphStore.actions.refresh(boardId);
            dispatchPaletteCommand({ type: 'graph-select-board', boardId });
          }}
          onNewChatThread={
            isChatAvailable()
              ? () => {
                  if (openNewT3ChatIfActive(props.actions, props.state.currentRepo)) {
                    return;
                  }
                  if (props.state.screen !== 'chats') {
                    props.actions.setScreen('chats');
                  }
                  dispatchPaletteCommand({ type: 'chats-new-thread' });
                }
              : undefined
          }
          onNewHomeChat={
            isChatAvailable()
              ? () => {
                  if (openNewT3ChatIfActive(props.actions, props.state.currentRepo)) {
                    return;
                  }
                  props.actions.setScreen('chats');
                  requestNewHomeChat();
                }
              : undefined
          }
          onToggleChatThreads={
            canClassicChat()
              ? () => {
                  dispatchPaletteCommand({ type: 'chats-toggle-threads' });
                }
              : undefined
          }
          onToggleChatContext={
            canClassicChat()
              ? () => {
                  dispatchPaletteCommand({ type: 'chats-toggle-context' });
                }
              : undefined
          }
          onNewCanvasNode={(kind) => {
            if (props.state.screen !== 'graph') {
              props.actions.setScreen('graph');
            }
            dispatchPaletteCommand({ type: 'graph-new-node', kind });
          }}
          onOpenBoardChat={
            isChatAvailable()
              ? () => {
                  if (openNewT3ChatIfActive(props.actions, props.state.currentRepo)) {
                    return;
                  }
                  if (props.state.screen !== 'graph') {
                    props.actions.setScreen('graph');
                  }
                  dispatchPaletteCommand({ type: 'graph-open-board-chat' });
                }
              : undefined
          }
          onFitCanvasView={() => {
            dispatchPaletteCommand({ type: 'graph-fit' });
          }}
          onToggleCanvasMinimap={() => {
            dispatchPaletteCommand({ type: 'graph-toggle-minimap' });
          }}
          onSpinDiscuss={props.onSpinDiscuss}
          onToggleQueue={props.onToggleQueue}
          onToggleSounds={() => {
            props.notificationStore.toggleSounds();
            toast.message(
              props.notificationStore.prefs().soundsEnabled
                ? 'Calm sounds unmuted'
                : 'Calm sounds muted',
            );
          }}
          onToggleNotifications={() => {
            dispatchPaletteCommand({ type: 'notifications-toggle' });
          }}
          onMarkAllNotificationsRead={() => {
            dispatchPaletteCommand({ type: 'notifications-mark-all-read' });
          }}
          onSwitchProvider={props.onSwitchProvider}
          onReviewDiff={() => {
            props.onOpenReviewDiff();
          }}
          onToggleTerminal={
            canTerminal()
              ? () => {
                  void props.terminalStore.toggleDock(props.state.currentRepo);
                }
              : undefined
          }
          onNewTerminalTab={
            canTerminal()
              ? () => {
                  const repo = props.state.currentRepo;
                  if (repo !== null && repo !== '') {
                    void props.terminalStore
                      .openDock(repo)
                      .then(() => props.terminalStore.createTab(repo));
                  } else {
                    void props.terminalStore.openDock(null);
                  }
                }
              : undefined
          }
          onSplitTerminal={
            canTerminal()
              ? () => {
                  const repo = props.state.currentRepo;
                  if (repo === null || repo === '') {
                    return;
                  }
                  const active = props.terminalStore.activeTabForRepo(repo);
                  if (active !== null) {
                    void props.terminalStore
                      .openDock(repo)
                      .then(() => props.terminalStore.splitTab(repo, active.id, 'horizontal'));
                  } else {
                    void props.terminalStore.openDock(repo);
                  }
                }
              : undefined
          }
          onSplitTerminalDown={
            canTerminal()
              ? () => {
                  const repo = props.state.currentRepo;
                  if (repo === null || repo === '') {
                    return;
                  }
                  const active = props.terminalStore.activeTabForRepo(repo);
                  if (active !== null) {
                    void props.terminalStore
                      .openDock(repo)
                      .then(() => props.terminalStore.splitTab(repo, active.id, 'vertical'));
                  } else {
                    void props.terminalStore.openDock(repo);
                  }
                }
              : undefined
          }
          onCloseTerminalPane={
            canTerminal()
              ? () => {
                  const repo = props.state.currentRepo;
                  if (repo === null || repo === '') {
                    return;
                  }
                  const active = props.terminalStore.activeTabForRepo(repo);
                  if (active !== null) {
                    void props.terminalStore.closePane(repo, active.id, active.focusedSessionId);
                  }
                }
              : undefined
          }
          onMaximizeTerminal={
            canTerminal()
              ? () => {
                  props.terminalStore.toggleMaximize();
                }
              : undefined
          }
          onToggleRightSidebar={
            getWorkbenchScreenPolicy(props.state.screen).enabled
              ? () => {
                  workbenchStore.toggleForScreen(props.state.screen);
                }
              : undefined
          }
          onOpenRightTab={
            getWorkbenchScreenPolicy(props.state.screen).enabled
              ? (tab) => {
                  workbenchStore.openTabForScreen(props.state.screen, tab);
                }
              : undefined
          }
          rightWorkbenchTabs={getWorkbenchScreenPolicy(props.state.screen).allowedTabs}
          shells={canTerminal() ? props.terminalStore.shells() : []}
          onOpenShell={
            canTerminal()
              ? (shell) => {
                  const repo = props.state.currentRepo;
                  if (repo !== null && repo !== '') {
                    void props.terminalStore.openDock(repo).then(() =>
                      props.terminalStore.createTab(repo, {
                        shellId: shell.id,
                        title: shell.label,
                      }),
                    );
                  } else {
                    void props.terminalStore.openDock(null);
                  }
                }
              : undefined
          }
          onOpenAbout={() => {
            props.actions.openSettings('about');
          }}
          onCreateIssue={() => {
            window.dispatchEvent(new CustomEvent('fabrik:create-issue'));
          }}
          onOpenTeam={() => {
            props.onNavigate('team');
          }}
          onCheckUpdates={() => {
            void appUpdatesStore.checkAll(true).then((sum) => {
              if (sum.totalCount === 0) {
                toast.success('Fabrik, CLI, and providers are up to date');
                return;
              }
              const parts: string[] = [];
              if (sum.app.updateAvailable) {
                parts.push('App');
              }
              if (sum.cli.countable) {
                parts.push('CLI');
              }
              for (const entry of sum.providers.outdatedEnabled) {
                parts.push(entry.provider);
              }
              toast.info(
                `${sum.totalCount} ${sum.totalCount === 1 ? 'update' : 'updates'} available (${parts.join(', ')})`,
              );
            });
          }}
          onReload={() => {
            globalThis.location.reload();
          }}
        />
      </ScopedErrorBoundary>

      {/* egui toast.rs parity: bottom-right, max 3 stacked (MAX_TOASTS),
        auto-dismiss ~4s (INFO_TTL). egui keeps errors sticky until
        cleared; Wails auto-dismisses them too (no global tick loop). */}
      <IdeasToastGate />
      <Toaster
        class={cn(ideasWriting() && 'hidden')}
        theme={resolvedTheme()}
        position="bottom-right"
        richColors
        visibleToasts={3}
        gap={8}
        duration={4000}
      />
    </>
  );
}
