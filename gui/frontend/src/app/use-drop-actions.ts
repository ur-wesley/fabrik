import { createSignal, type Accessor } from 'solid-js';
import { toast } from 'solid-sonner';
import type { CanvasDropItemInput } from '../../bindings/github.com/ur-wesley/fabrik/gui/models';
import type { AppActions } from '../context/app-context';
import { api } from '../lib/api';
import { filterDropItemsForProject } from '../lib/drop-project-scope';
import { invalidateDropQueries } from '../lib/queries';
import { type createDropStore, setSharedTriageSuggestions } from '../stores/drop-store';
import type { createGraphStore } from '../stores/graph-store';
import type { DropItem } from '../types/drop';

function restoreDropInputFor(drop: DropItem): CanvasDropItemInput {
  return {
    ProjectID: drop.project_id ?? '',
    ClearProject: false,
    BoardID: drop.board_id ?? '',
    Body: drop.body,
    Kind: drop.kind,
    Source: drop.source,
    TagsJSON: drop.tags_json,
    Status: 'unsorted',
    TargetThoughtID: drop.target_thought_id ?? '',
  };
}

export interface UseDropActionsOptions {
  readonly actions: AppActions;
  readonly dropStore: ReturnType<typeof createDropStore>;
  readonly graphStore: ReturnType<typeof createGraphStore>;
  readonly activeBoardId: Accessor<string | null>;
  readonly setActiveBoardId: (id: string | null) => void;
  readonly activeProjectId: Accessor<string | null>;
}

function handleSelectDrop(item: DropItem): void {
  void navigator.clipboard
    .writeText(item.body)
    .then(() => toast.success('Drop copied to clipboard'))
    .catch(() => toast.error('Copy failed'));
}

export function useDropActions(opts: UseDropActionsOptions) {
  const { actions, dropStore, graphStore, activeBoardId, setActiveBoardId, activeProjectId } = opts;
  const [sorting, setSorting] = createSignal(false);

  const scopedDropItems = (): readonly DropItem[] => {
    const pid = activeProjectId();
    const mapped = dropStore.state.items().map((it) => ({
      id: it.id,
      project_id: it.project_id,
      board_id: it.board_id ?? null,
      body: it.body,
      kind: it.kind,
      source: it.source,
      tags_json: it.tags_json,
      status: it.status,
      target_thought_id: it.target_thought_id ?? null,
      created_at: it.created_at,
      updated_at: it.updated_at,
    }));
    return filterDropItemsForProject(mapped, pid);
  };

  const drawerItems = (): readonly DropItem[] => scopedDropItems();

  const handleCreateDrop = (body: string, scopedProjectId = ''): void => {
    const scoped = scopedProjectId.trim();
    const bid = scoped !== '' ? (activeBoardId() ?? '') : '';
    void dropStore.actions
      .create(scoped, {
        ProjectID: scoped,
        ClearProject: scoped === '',
        BoardID: bid,
        Body: body,
        Kind: 'note',
        Source: 'hotkey',
        TagsJSON: '[]',
        Status: 'unsorted',
        TargetThoughtID: '',
      })
      .then((ok) => {
        if (!ok) {
          toast.error('Failed to save drop');
        }
      });
  };

  const handleUpdateDrop = (
    item: DropItem,
    body: string,
    kind: string,
    scopedProjectId: string,
  ): void => {
    const trimmed = body.trim();
    if (trimmed === '') {
      toast.error('Drop text must not be empty');
      return;
    }
    const scoped = scopedProjectId.trim();
    const boardForScoped = scoped !== '' ? (item.board_id ?? activeBoardId() ?? '') : '';
    void dropStore.actions
      .update(item.id, {
        ProjectID: scoped,
        ClearProject: scoped === '',
        BoardID: boardForScoped,
        Body: trimmed,
        Kind: kind,
        Source: item.source,
        TagsJSON: item.tags_json,
        Status: item.status,
        TargetThoughtID: item.target_thought_id ?? '',
      })
      .then((ok) => {
        if (!ok) {
          toast.error('Failed to update drop');
        } else {
          void dropStore.actions.refresh(activeProjectId() ?? '');
        }
      });
  };

  const handleDeleteDrop = async (id: string): Promise<boolean> => {
    return dropStore.actions.remove(id);
  };

  const handleRestoreDrop = (item: DropItem): void => {
    const scoped = (item.project_id ?? '').trim();
    void dropStore.actions.create(scoped, {
      ProjectID: scoped,
      ClearProject: scoped === '',
      BoardID: item.board_id ?? activeBoardId() ?? '',
      Body: item.body,
      Kind: item.kind,
      Source: item.source,
      TagsJSON: item.tags_json,
      Status: 'unsorted',
      TargetThoughtID: item.target_thought_id ?? '',
    });
  };

  const handleDropItems = (
    bodies: readonly string[],
    source: string,
    scopedProjectId = '',
  ): void => {
    const scoped = scopedProjectId.trim();
    const bid = scoped !== '' ? (activeBoardId() ?? '') : '';
    for (const body of bodies) {
      if (body.trim() === '') {
        continue;
      }
      void dropStore.actions.create(scoped, {
        ProjectID: scoped,
        ClearProject: scoped === '',
        BoardID: bid,
        Body: body.trim(),
        Kind: 'note',
        Source: source,
        TagsJSON: '[]',
        Status: 'unsorted',
        TargetThoughtID: '',
      });
    }
  };

  const handleAutoSort = (): void => {
    const bid = activeBoardId();
    if (bid === null || bid === '') {
      toast.error('No canvas board');
      return;
    }
    setSorting(true);
    void api.canvasSchedulerTriage(bid).then((res) => {
      setSorting(false);
      if (res.isOk()) {
        setSharedTriageSuggestions(bid, res.value);
        toast.success(`${res.value.length} triage suggestions`);
        actions.setScreen('next');
      } else {
        toast.error(`AI triage failed: ${res.error.message}`);
      }
    });
  };

  const handlePromoteToRoot = (item: DropItem): void => {
    void (async () => {
      let bid = activeBoardId();
      if (bid === null || bid === '') {
        const pid = activeProjectId();
        if (pid === null || pid === '') {
          toast.error('No canvas project');
          return;
        }
        const boardsRes = await api.canvasListBoards(pid);
        if (boardsRes.isErr()) {
          toast.error(`Board load failed: ${boardsRes.error.message}`);
          return;
        }
        let board = boardsRes.value[0];
        if (board === undefined) {
          const created = await api.canvasCreateBoard(pid, 'Main');
          if (created.isErr()) {
            toast.error(`Board create failed: ${created.error.message}`);
            return;
          }
          board = created.value;
        }
        bid = board.id;
        setActiveBoardId(board.id);
      }
      const title = item.body.length > 60 ? `${item.body.slice(0, 60)}…` : item.body;
      const createdThought = await api.canvasCreateThought(bid, {
        BranchID: '',
        Kind: 'root',
        Title: title,
        Body: item.body,
        FileRefsJSON: '[]',
        MetaJSON: '{}',
      });
      if (createdThought.isErr()) {
        toast.error(createdThought.error.message);
        return;
      }
      const sent = await handleDeleteDrop(item.id);
      if (!sent) {
        toast.error('Drop was sent to Graph but could not be deleted from the scratchpad');
      }
      toast.success('Sent to Graph as Root-Node', {
        action: {
          label: 'Open Graph',
          onClick: () => actions.setScreen('graph'),
        },
      });
      await graphStore.actions.refresh(bid);
      window.dispatchEvent(new CustomEvent('fabrik:graph-changed'));
    })();
  };

  const handleRestoreDrops = async (
    drops: readonly DropItem[],
    projectID: string | null,
  ): Promise<void> => {
    const fallback = projectID ?? '';
    for (const drop of drops) {
      const scoped =
        (drop.project_id ?? '').trim() !== '' ? drop.project_id.trim() : fallback.trim();
      await dropStore.actions.create(scoped, {
        ...restoreDropInputFor(drop),
        ProjectID: scoped,
      });
    }
  };

  const handleClearAllDrops = (): void => {
    const snapshot = drawerItems().filter((drop) => drop.status === 'unsorted');
    if (snapshot.length === 0) {
      return;
    }
    const pid = activeProjectId();
    void (async () => {
      for (const drop of snapshot) {
        const res = await api.canvasDeleteDropItem(drop.id);
        if (res.isErr()) {
          toast.error(`Clear failed: ${res.error.message}`);
          return;
        }
      }
      invalidateDropQueries();
      await dropStore.actions.refresh(pid ?? '');
      toast('Scratchpad cleared', {
        description: `${snapshot.length} drops removed`,
        duration: 6000,
        action: {
          label: 'Undo',
          onClick: () => {
            void handleRestoreDrops(snapshot, pid);
          },
        },
      });
    })();
  };

  const handleQuickCapture = (body: string): void => {
    const pid = activeProjectId() ?? '';
    const bid = pid !== '' ? (activeBoardId() ?? '') : '';
    void dropStore.actions
      .create(pid, {
        ProjectID: pid,
        ClearProject: pid === '',
        BoardID: bid,
        Body: body,
        Kind: 'note',
        Source: 'palette',
        TagsJSON: '[]',
        Status: 'unsorted',
        TargetThoughtID: '',
      })
      .then((ok) => {
        if (ok) {
          toast.success('Saved to scratchpad');
        } else {
          toast.error('Failed to save drop');
        }
      });
  };

  return {
    sorting,
    scopedDropItems,
    drawerItems,
    handleCreateDrop,
    handleUpdateDrop,
    handleSelectDrop,
    handleDeleteDrop,
    handleRestoreDrop,
    handleDropItems,
    handleAutoSort,
    handlePromoteToRoot,
    handleClearAllDrops,
    handleQuickCapture,
  };
}
