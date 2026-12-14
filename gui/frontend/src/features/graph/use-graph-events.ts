/* oxlint-disable eslint/max-lines -- GraphView event subscriptions, live refresh and keyboard shortcuts live in one cohesive hook. */
import { createEffect, onCleanup, onMount, untrack, type Accessor, type Setter } from 'solid-js';
import { Events } from '@wailsio/runtime';
import type { CanvasQueueJob } from '../../../bindings/github.com/ur-wesley/fabrik/gui/models.js';
import type { RollupTranscriptEntry } from '../../components/graph/rollup-preview-modal';
import type { AppState } from '../../context/app-context';
import { api } from '../../lib/api';
import {
  TEAM_UPDATED_EVENT,
  type TeamAgent,
  type TeamSquad,
  type TeamSquadActivity,
} from '../../lib/api/team-api';
import { onPaletteCommand } from '../../lib/palette-events';
import { fetchCanvasChatHistory } from '../../lib/queries';
import {
  CANVAS_EVENT_DELEGATE_UPDATED,
  CANVAS_EVENT_QUEUE_STREAM,
  CANVAS_EVENT_QUEUE_UPDATED,
  type CanvasACPSession,
  type CanvasThought,
  type DelegatedTask,
} from '../../types/canvas';
import type { NewRootForm } from '../../schemas/forms';
import type { CanvasSidePanelTabId } from './canvas-chat-tabs';
import { saveGraphPrefs, type GraphPrefs } from './graph-background';
import type { LivePhaseMap, LiveTokenMap } from './graph-build-links';
import type { CanvasInteractionMode } from './graph-selection';
import { loadSquadActivity } from './graph-board-machine';
import { findSessionFor, type PlacedNode } from './graph-view-helpers';
import type { createNodeGeometryStore, WorldPos } from './node-geometry-store';
import { useRemotePermissions } from '../environments/use-remote-permissions';
import { Capability } from '../../../bindings/github.com/ur-wesley/fabrik/gui/internal/remoteserver/models';

interface ParsedQueueEventData {
  readonly boardId: string;
  readonly jobId: string;
  readonly status: string;
  readonly phase: string;
  readonly tokensIn: number;
  readonly tokensOut: number;
}

function formatRollupRole(role: string): string {
  if (role === 'user') {
    return 'User';
  }
  if (role === 'assistant') {
    return 'Assistant';
  }
  return role;
}

function readQueueEventData(raw: unknown): ParsedQueueEventData {
  if (typeof raw !== 'object' || raw === null) {
    return { boardId: '', jobId: '', status: '', phase: '', tokensIn: 0, tokensOut: 0 };
  }
  const fields = new Map<string, unknown>(Object.entries(raw));
  const boardId = fields.get('board_id');
  const jobId = fields.get('job_id');
  const status = fields.get('status');
  const phase = fields.get('phase');
  const tokensIn = fields.get('tokens_in');
  const tokensOut = fields.get('tokens_out');
  return {
    boardId: typeof boardId === 'string' ? boardId : '',
    jobId: typeof jobId === 'string' ? jobId : '',
    status: typeof status === 'string' ? status : '',
    phase: typeof phase === 'string' ? phase : '',
    tokensIn: typeof tokensIn === 'number' && Number.isFinite(tokensIn) ? tokensIn : 0,
    tokensOut: typeof tokensOut === 'number' && Number.isFinite(tokensOut) ? tokensOut : 0,
  };
}

export interface UseGraphEventsOptions {
  readonly appState: AppState;
  readonly consumeNewRoot: () => void;
  readonly boardIdProp: () => string | undefined;
  readonly repoPathProp: () => string | undefined;
  readonly initialNodeIdProp: () => string | null | undefined;
  readonly activeBoard: () => string;
  readonly boardId: Accessor<string>;
  readonly setBoardId: Setter<string>;
  readonly setRepoPath?: Setter<string>;
  readonly repoPath?: Accessor<string>;
  readonly setSquadActivity?: Setter<readonly TeamSquadActivity[]>;
  readonly thoughts: Accessor<readonly CanvasThought[]>;
  readonly visibleThoughts: Accessor<readonly CanvasThought[]>;
  readonly sessions: Accessor<readonly CanvasACPSession[]>;
  readonly queueJobs: Accessor<readonly CanvasQueueJob[]>;
  readonly setQueueJobs: Setter<readonly CanvasQueueJob[]>;
  readonly setBoardDelegates: Setter<readonly DelegatedTask[]>;
  readonly setTeamAgents: Setter<readonly TeamAgent[]>;
  readonly setTeamSquads: Setter<readonly TeamSquad[]>;
  readonly setLiveTokens: Setter<LiveTokenMap>;
  readonly setLivePhases: Setter<LivePhaseMap>;
  readonly prefs: Accessor<GraphPrefs>;
  readonly setPrefs: Setter<GraphPrefs>;
  readonly pan: Accessor<WorldPos>;
  readonly zoom: Accessor<number>;
  readonly nodeGeo: ReturnType<typeof createNodeGeometryStore>;
  readonly fallbackPos: (id: string) => WorldPos | undefined;
  readonly centerOnThought: (pos: WorldPos) => void;
  readonly fitToContent: (nodes: readonly PlacedNode[]) => void;
  readonly placedSnapshot: () => readonly PlacedNode[];
  readonly selectedId: Accessor<string | null>;
  readonly setSelectedId: Setter<string | null>;
  readonly selectedIds: Accessor<ReadonlySet<string>>;
  readonly setSelectedIds: Setter<ReadonlySet<string>>;
  readonly selectedEdgeId: Accessor<string | null>;
  readonly setSelectedEdgeId: Setter<string | null>;
  readonly connectMode: Accessor<boolean>;
  readonly setConnectMode: Setter<boolean>;
  readonly setConnectFromId: Setter<string | null>;
  readonly rootOpen: Accessor<boolean>;
  readonly setRootOpen: Setter<boolean>;
  readonly setNewRootPos: Setter<WorldPos | null>;
  readonly setNewRootKind: Setter<NewRootForm['kind']>;
  readonly activePanelTab?: Accessor<CanvasSidePanelTabId>;
  readonly setActivePanelTab: (tab: 'node') => void;
  readonly setActiveBranchId: Setter<string | null>;
  readonly rollupId: Accessor<string | null>;
  readonly setRollupTranscript: Setter<readonly RollupTranscriptEntry[]>;
  readonly resolveBoard: () => Promise<void>;
  readonly loadBoard?: (board: string, silent?: boolean) => Promise<void>;
  readonly refreshBoard: (board: string, silent?: boolean) => Promise<void>;
  readonly resetBoardTransientState: (opts?: { readonly keepSelection?: string | null }) => void;
  readonly cancelBoardMachine: () => void;
  readonly restoreTabsForBoard: (board: string) => void;
  readonly selectMultiple: (
    ids: readonly string[],
    options?: { readonly additive?: boolean },
  ) => void;
  readonly interactionMode: Accessor<CanvasInteractionMode>;
  readonly setInteractionMode: Setter<CanvasInteractionMode>;
  readonly setSpacePanning: Setter<boolean>;
  readonly clearSelection: () => void;
  readonly deleteEdgeUndo: (edgeId: string) => void;
  readonly deleteSelectedNodes: () => void;
  readonly deleteThoughtUndo: (thoughtId: string) => void;
  readonly openBoardChat: () => void;
  readonly handleSelectBranch: (id: string | null) => void;
  readonly createThoughtAt: (
    kind: string,
    title: string,
    body: string,
    at: WorldPos,
  ) => Promise<boolean>;
  readonly cleanupViewport: () => void;
}

/**
 * Side-effects, Wails queue subscriptions, palette commands, and keyboard shortcuts for GraphView.
 */
export function useGraphEvents(opts: UseGraphEventsOptions): void {
  // Write shortcuts (delete, create) do nothing on a remote machine without edit.
  const perms = useRemotePermissions();

  // A hidden Graph screen stays mounted with its subscriptions: events are recorded as dirty
  // and the board is reloaded once when the screen comes back.
  const isLiveScreen = (): boolean => opts.appState.screen === 'graph';
  let dirtyWhileHidden = false;

  const refreshDelegatesForBoard = async (board: string): Promise<void> => {
    try {
      const res = await api.canvasChatListBoardDelegates(board);
      if (res.isOk() && untrack(opts.activeBoard) === board) {
        opts.setBoardDelegates(res.value);
      }
    } catch {
      /* keep the current board delegates */
    }
  };

  const refreshSquadActivityForBoard = async (board: string): Promise<void> => {
    const setSquadActivity = opts.setSquadActivity;
    if (setSquadActivity === undefined) {
      return;
    }
    try {
      const squadIds = [
        ...new Set(
          untrack(opts.queueJobs)
            .map((job) => (job.squad_id ?? '').trim())
            .filter((squadId) => squadId !== ''),
        ),
      ];
      const repo = (opts.repoPath?.() ?? '').trim();
      const rows = await loadSquadActivity(squadIds, repo);
      if (untrack(opts.activeBoard) === board) {
        setSquadActivity(rows);
      }
    } catch {
      /* keep the current squad activity */
    }
  };

  const refreshTeamData = async (): Promise<void> => {
    try {
      const [agentsRes, squadsRes] = await Promise.all([
        api.listAgents(false),
        api.listSquads(false),
      ]);
      if (agentsRes.isOk()) {
        opts.setTeamAgents(agentsRes.value);
      }
      if (squadsRes.isOk()) {
        opts.setTeamSquads(squadsRes.value);
      }
    } catch {
      /* keep the current team registry */
    }
  };

  const onTeamUpdated = (): void => {
    untrack(() => {
      if (!isLiveScreen()) {
        dirtyWhileHidden = true;
        return;
      }
      void refreshTeamData();
    });
  };

  createEffect(() => {
    const branchId = opts.appState.canvas.branchId;
    if (branchId !== null && branchId !== '') {
      opts.setActiveBranchId(branchId);
    }
  });

  createEffect(() => {
    const thoughtId = opts.appState.canvas.thoughtId;
    if (thoughtId === null || thoughtId === '') {
      return;
    }
    if (!opts.thoughts().some((thought) => thought.id === thoughtId)) {
      return;
    }
    opts.setSelectedId(thoughtId);
    opts.setSelectedIds(new Set([thoughtId]));
    if (opts.activePanelTab?.() !== 'swarm') {
      opts.setActivePanelTab('node');
    }
    const pos = opts.nodeGeo.getPos(thoughtId) ?? opts.fallbackPos(thoughtId) ?? null;
    if (pos !== null) {
      opts.centerOnThought(pos);
    }
  });

  createEffect(() => {
    saveGraphPrefs(opts.prefs());
  });

  createEffect(() => {
    const id = opts.rollupId();
    if (id === null) {
      return;
    }
    const sid = findSessionFor(opts.sessions(), id);
    if (sid === null) {
      return;
    }
    let cancelled = false;
    onCleanup(() => {
      cancelled = true;
    });
    void (async () => {
      // History unavailable leaves the rollup transcript empty.
      const messages = await fetchCanvasChatHistory(sid, 100).catch(() => null);
      if (messages === null || cancelled || opts.rollupId() !== id) {
        return;
      }
      opts.setRollupTranscript(
        messages.map((message) => ({
          role: formatRollupRole(message.role),
          body: message.body,
        })),
      );
    })();
  });

  createEffect(() => {
    if (opts.appState.newRootTrigger > 0) {
      opts.consumeNewRoot();
      opts.setNewRootKind('idea');
      opts.setNewRootPos(null);
      opts.setRootOpen(true);
    }
  });

  createEffect(() => {
    const override = opts.boardIdProp();
    const nextRepo = (opts.repoPathProp() ?? '').trim();
    if (nextRepo !== '') {
      opts.setRepoPath?.(nextRepo);
    }
    const targetBoard = (override ?? '').trim();
    if (targetBoard === '') {
      if (opts.boardId() !== '' || opts.thoughts().length > 0) {
        opts.cancelBoardMachine();
        opts.resetBoardTransientState();
        opts.setBoardId('');
        opts.restoreTabsForBoard('');
      }
      return;
    }
    if (targetBoard !== opts.boardId()) {
      const initial = opts.initialNodeIdProp() ?? null;
      opts.resetBoardTransientState({ keepSelection: initial });
      opts.setBoardId(targetBoard);
      opts.restoreTabsForBoard(targetBoard);
      if (isLiveScreen()) {
        void (opts.loadBoard ?? opts.refreshBoard)(targetBoard);
      } else {
        dirtyWhileHidden = true;
      }
    }
  });

  // One catch-up reload when the graph screen becomes visible again.
  createEffect(() => {
    if (!isLiveScreen() || !dirtyWhileHidden) {
      return;
    }
    dirtyWhileHidden = false;
    const board = untrack(opts.activeBoard);
    if (board !== '') {
      void opts.refreshBoard(board, false);
    }
  });

  onMount(() => {
    void opts.resolveBoard();
    const onGraphChanged = (): void => {
      const board = opts.activeBoard();
      if (!isLiveScreen()) {
        dirtyWhileHidden = true;
        return;
      }
      if (board !== '') {
        void opts.refreshBoard(board, true);
      }
    };
    let offQueueUpdated: (() => void) | undefined;
    let offQueueStream: (() => void) | undefined;
    let offDelegateUpdated: (() => void) | undefined;
    let offTeamUpdated: (() => void) | undefined;
    try {
      offQueueUpdated = Events.On(CANVAS_EVENT_QUEUE_UPDATED, (payload) => {
        untrack(() => {
          if (!isLiveScreen()) {
            dirtyWhileHidden = true;
            return;
          }
          const data = readQueueEventData(payload.data);
          const board = opts.activeBoard();
          if (board === '' || (data.boardId !== '' && data.boardId !== board)) {
            return;
          }
          if (data.jobId !== '') {
            const jid = data.jobId;
            if (data.tokensIn > 0 || data.tokensOut > 0) {
              opts.setLiveTokens((prev) => ({
                ...prev,
                [jid]: {
                  in: Math.max(prev[jid]?.in ?? 0, data.tokensIn),
                  out: Math.max(prev[jid]?.out ?? 0, data.tokensOut),
                },
              }));
            }
            if (data.status !== '') {
              const nextStatus = data.status;
              opts.setQueueJobs((prev) =>
                prev.map((job) => (job.id === jid ? { ...job, status: nextStatus } : job)),
              );
              if (nextStatus !== 'running') {
                opts.setLivePhases((prev) => {
                  if (prev[jid] === undefined) {
                    return prev;
                  }
                  const next = { ...prev };
                  delete next[jid];
                  return next;
                });
              }
            }
          }
          void opts.refreshBoard(board, true);
          void refreshSquadActivityForBoard(board);
        });
      });
      offQueueStream = Events.On(CANVAS_EVENT_QUEUE_STREAM, (payload) => {
        untrack(() => {
          if (!isLiveScreen()) {
            dirtyWhileHidden = true;
            return;
          }
          const data = readQueueEventData(payload.data);
          if (data.jobId === '') {
            return;
          }
          const jobIds = new Set(opts.queueJobs().map((job) => job.id));
          if (jobIds.size > 0 && !jobIds.has(data.jobId)) {
            return;
          }
          const jid = data.jobId;
          if (data.tokensIn > 0 || data.tokensOut > 0) {
            opts.setLiveTokens((prev) => ({
              ...prev,
              [jid]: {
                in: Math.max(prev[jid]?.in ?? 0, data.tokensIn),
                out: Math.max(prev[jid]?.out ?? 0, data.tokensOut),
              },
            }));
          }
          const nextPhase = data.phase.trim();
          if (nextPhase !== '') {
            opts.setLivePhases((prev) =>
              prev[jid] === nextPhase ? prev : { ...prev, [jid]: nextPhase },
            );
          }
        });
      });
      offDelegateUpdated = Events.On(CANVAS_EVENT_DELEGATE_UPDATED, (payload) => {
        untrack(() => {
          if (!isLiveScreen()) {
            dirtyWhileHidden = true;
            return;
          }
          const board = opts.activeBoard();
          if (board === '') {
            return;
          }
          const eventBoard = readQueueEventData(payload.data).boardId;
          if (eventBoard !== '' && eventBoard !== board) {
            return;
          }
          void refreshDelegatesForBoard(board);
          void refreshSquadActivityForBoard(board);
        });
      });
      offTeamUpdated = Events.On(TEAM_UPDATED_EVENT, () => onTeamUpdated());
    } catch {
      /* vite dev: no Wails event bus */
    }
    const onKeyDown = (event: KeyboardEvent): void => {
      if (opts.appState.screen !== 'graph') {
        return;
      }
      const target = event.target instanceof HTMLElement ? event.target : null;
      const tag = target?.tagName ?? '';
      if (tag === 'INPUT' || tag === 'TEXTAREA' || tag === 'SELECT' || target?.isContentEditable) {
        return;
      }
      const inDialog = document.querySelector('[role="dialog"]') !== null;
      if ((event.ctrlKey || event.metaKey) && (event.key === 'a' || event.key === 'A')) {
        if (inDialog) {
          return;
        }
        event.preventDefault();
        const all = opts.visibleThoughts().map((thought) => thought.id);
        opts.selectMultiple(all);
        return;
      }
      if (!inDialog && !event.ctrlKey && !event.metaKey && !event.altKey) {
        if (event.key === 'v' || event.key === 'V') {
          opts.setInteractionMode('select');
          return;
        }
        if (event.key === 'h' || event.key === 'H') {
          opts.setInteractionMode('pan');
          return;
        }
        if (event.key === ' ' && opts.interactionMode() === 'select') {
          event.preventDefault();
          opts.setSpacePanning(true);
          return;
        }
      }
      if (event.key === 'Escape') {
        if (opts.connectMode()) {
          opts.setConnectMode(false);
          opts.setConnectFromId(null);
          return;
        }
        if (opts.selectedEdgeId() !== null) {
          opts.setSelectedEdgeId(null);
          return;
        }
        if (opts.rootOpen()) {
          opts.setRootOpen(false);
          opts.setNewRootPos(null);
          return;
        }
        if (inDialog) {
          return;
        }
        if (opts.selectedIds().size > 0 || opts.selectedId() !== null) {
          opts.clearSelection();
        }
        return;
      }
      if (inDialog) {
        return;
      }
      if (event.key === 'Delete' || event.key === 'Backspace') {
        if (!perms.can(Capability.CapEdit)) {
          return;
        }
        const edgeId = opts.selectedEdgeId();
        if (edgeId !== null) {
          event.preventDefault();
          opts.deleteEdgeUndo(edgeId);
          return;
        }
        if (opts.selectedIds().size > 1) {
          event.preventDefault();
          opts.deleteSelectedNodes();
          return;
        }
        const current = opts.selectedId();
        if (current !== null) {
          event.preventDefault();
          opts.deleteThoughtUndo(current);
        }
      }
    };
    const offPalette = onPaletteCommand((cmd) => {
      if (!isLiveScreen()) {
        return;
      }
      if (cmd.type === 'graph-fit') {
        opts.fitToContent(opts.placedSnapshot());
      } else if (cmd.type === 'graph-toggle-minimap') {
        opts.setPrefs((prev) =>
          prev.showMinimap
            ? { ...prev, showMinimap: false }
            : { ...prev, showMinimap: true, minimapMinimized: false },
        );
      } else if (cmd.type === 'graph-open-board-chat') {
        opts.openBoardChat();
      } else if (cmd.type === 'graph-select-branch') {
        opts.handleSelectBranch(cmd.branchId);
      } else if (cmd.type === 'graph-new-node') {
        if (!perms.can(Capability.CapEdit)) {
          return;
        }
        if (cmd.kind === 'root' || cmd.kind === 'idea') {
          opts.setNewRootKind(cmd.kind);
          opts.setNewRootPos(null);
          opts.setRootOpen(true);
        } else {
          void opts.createThoughtAt(cmd.kind, `New ${cmd.kind}`, '', {
            x: -opts.pan().x / opts.zoom() + 140,
            y: -opts.pan().y / opts.zoom() + 140,
          });
        }
      }
    });
    const onKeyUp = (event: KeyboardEvent): void => {
      if (event.key === ' ') {
        opts.setSpacePanning(false);
      }
    };
    const onBlur = (): void => {
      opts.setSpacePanning(false);
    };
    window.addEventListener('fabrik:graph-changed', onGraphChanged);
    window.addEventListener(TEAM_UPDATED_EVENT, onTeamUpdated);
    window.addEventListener('keydown', onKeyDown);
    window.addEventListener('keyup', onKeyUp);
    window.addEventListener('blur', onBlur);
    onCleanup(() => {
      offPalette();
      offQueueUpdated?.();
      offQueueStream?.();
      offDelegateUpdated?.();
      offTeamUpdated?.();
      window.removeEventListener('fabrik:graph-changed', onGraphChanged);
      window.removeEventListener(TEAM_UPDATED_EVENT, onTeamUpdated);
      window.removeEventListener('keydown', onKeyDown);
      window.removeEventListener('keyup', onKeyUp);
      window.removeEventListener('blur', onBlur);
      opts.cleanupViewport();
    });
  });
}
