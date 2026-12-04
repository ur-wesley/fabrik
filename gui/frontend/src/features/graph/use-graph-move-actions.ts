import { createSignal, type Accessor, type Setter } from 'solid-js';
import { toast } from 'solid-sonner';
import type { CanvasQueueJob } from '../../../bindings/github.com/ur-wesley/fabrik/gui/models.js';
import { api } from '../../lib/api';
import type { CanvasEdge, CanvasThought } from '../../types/canvas';
import type { GraphNodeMenuMove, GraphNodeMenuMoveProject } from './graph-node-context-menu';
import { nodeMoveLabels, nodeMoveRefusal, resolveNodeMoveSelection } from './node-move';
import type { createNodeGeometryStore } from './node-geometry-store';

export interface UseGraphMoveActionsOptions {
  readonly activeBoard: () => string;
  readonly thoughts: Accessor<readonly CanvasThought[]>;
  readonly edges: Accessor<readonly CanvasEdge[]>;
  readonly queueJobs: Accessor<readonly CanvasQueueJob[]>;
  readonly selectedIds: Accessor<ReadonlySet<string>>;
  readonly setThoughts: Setter<readonly CanvasThought[]>;
  readonly setEdges: Setter<readonly CanvasEdge[]>;
  readonly setSelectedId: Setter<string | null>;
  readonly setSelectedIds: Setter<ReadonlySet<string>>;
  readonly nodeGeo: ReturnType<typeof createNodeGeometryStore>;
}

const MAX_BOARD_TITLE = 60;
const FALLBACK_BOARD_TITLE = 'Main';

function labelOf(id: string, title: string): string {
  return title.trim() === '' ? id : title;
}

/**
 * Move-node / move-subtree context-menu actions: lazy destination loading per
 * board, create-board-on-demand, and optimistic local removal after a move.
 */
export function useGraphMoveActions(opts: UseGraphMoveActionsOptions) {
  const [projects, setProjects] = createSignal<readonly GraphNodeMenuMoveProject[]>([]);
  const [loading, setLoading] = createSignal(false);
  const [loadedBoard, setLoadedBoard] = createSignal('');

  const createBoardTitle = (id: string): string => {
    const thought = opts.thoughts().find((candidate) => candidate.id === id);
    const title = (thought?.title ?? '').trim();
    if (title === '') {
      return FALLBACK_BOARD_TITLE;
    }
    return title.length > MAX_BOARD_TITLE ? title.slice(0, MAX_BOARD_TITLE).trim() : title;
  };

  const projectTitle = (projectId: string): string => {
    const project = projects().find((candidate) => candidate.id === projectId);
    return project === undefined ? projectId : project.title;
  };

  const loadDestinations = (): void => {
    const board = opts.activeBoard();
    if (board === '' || loading() || loadedBoard() === board) {
      return;
    }
    setLoading(true);
    void (async () => {
      const boardRes = await api.canvasGetBoard(board);
      if (boardRes.isErr()) {
        setLoading(false);
        return;
      }
      const currentProjectId = boardRes.value.project_id ?? '';
      const projectsRes = await api.canvasListProjects();
      if (projectsRes.isErr()) {
        setLoading(false);
        return;
      }
      const targets = projectsRes.value.filter((project) => project.id !== currentProjectId);
      const next: GraphNodeMenuMoveProject[] = [];
      for (const project of targets) {
        const boardsRes = await api.canvasListBoards(project.id);
        if (boardsRes.isErr()) {
          continue;
        }
        next.push({
          id: project.id,
          title: labelOf(project.id, project.title),
          boards: boardsRes.value.map((dest) => ({
            id: dest.id,
            title: labelOf(dest.id, dest.title),
          })),
        });
      }
      if (opts.activeBoard() !== board) {
        setLoading(false);
        return;
      }
      setProjects(next);
      setLoadedBoard(board);
      setLoading(false);
    })();
  };

  const applyMove = async (ids: readonly string[], destBoardID: string): Promise<boolean> => {
    if (ids.length === 0) {
      return false;
    }
    const res = await api.canvasMoveThoughtsToBoard(ids, destBoardID);
    if (res.isErr()) {
      toast.error(res.error.message);
      return false;
    }
    const moved = new Set(ids);
    opts.setThoughts((prev) => prev.filter((thought) => !moved.has(thought.id)));
    opts.setEdges((prev) =>
      prev.filter((edge) => !moved.has(edge.from_id) && !moved.has(edge.to_id)),
    );
    opts.setSelectedIds((prev) => {
      if (prev.size === 0) {
        return prev;
      }
      let changed = false;
      const next = new Set<string>();
      for (const selected of prev) {
        if (moved.has(selected)) {
          changed = true;
          continue;
        }
        next.add(selected);
      }
      return changed ? next : prev;
    });
    for (const movedId of ids) {
      opts.nodeGeo.removeNode(movedId);
    }
    return true;
  };

  const pick = (
    nodeId: string,
    scope: 'node' | 'subtree',
    projectId: string,
    boardId: string | null,
  ): void => {
    const selection = resolveNodeMoveSelection(opts.edges(), nodeId, opts.selectedIds());
    const ids = scope === 'node' ? selection.nodeIds : selection.subtreeIds;
    const title = projectTitle(projectId);
    void (async () => {
      let destBoardId = boardId;
      if (destBoardId === null) {
        const createdRes = await api.canvasCreateBoard(projectId, createBoardTitle(nodeId));
        if (createdRes.isErr()) {
          toast.error(createdRes.error.message);
          return;
        }
        destBoardId = createdRes.value.id;
      }
      if (!(await applyMove(ids, destBoardId))) {
        return;
      }
      if (ids.includes(nodeId)) {
        opts.setSelectedId(null);
      }
      toast.success(`Moved ${String(ids.length)} nodes to ${title}`);
    })();
  };

  const menuFor = (id: string): GraphNodeMenuMove => {
    const selection = resolveNodeMoveSelection(opts.edges(), id, opts.selectedIds());
    const labels = nodeMoveLabels(selection);
    return {
      nodeLabel: labels.node,
      subtreeLabel: labels.subtree,
      get disabledReasons() {
        return {
          node: nodeMoveRefusal(opts.thoughts(), opts.queueJobs(), selection.nodeIds),
          subtree: nodeMoveRefusal(opts.thoughts(), opts.queueJobs(), selection.subtreeIds),
        };
      },
      get loading() {
        return loading();
      },
      get projects() {
        return projects();
      },
      onOpen: loadDestinations,
      onPick: (scope, projectId, boardId) => pick(id, scope, projectId, boardId),
      createBoardTitle: createBoardTitle(id),
    };
  };

  const menuForSelection = (): GraphNodeMenuMove | undefined => {
    const selected = opts.selectedIds();
    if (selected.size <= 1) {
      return undefined;
    }
    const [first] = selected;
    return first === undefined ? undefined : menuFor(first);
  };

  return { menuFor, menuForSelection };
}
