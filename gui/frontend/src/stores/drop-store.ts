/**
 * Drop scratchpad store: unsorted thoughts + shared AI triage state.
 * Reactive SolidJS store, `Result`-typed API boundary, zero `any`.
 */

import { createRoot, createSignal } from 'solid-js';
import { api } from '../lib/api';
import { createAsyncDecisionPreset } from '../lib/decision-machine';
import { fetchDropItems, fetchDropItemsByBoard, invalidateDropQueries } from '../lib/queries';
import type {
  CanvasDropItem,
  CanvasDropItemInput,
  CanvasTriageSuggestion,
} from '../../bindings/github.com/ur-wesley/fabrik/gui/models';

export const FABRIK_DROP_CHANGED = 'fabrik:drop-changed';

export function emitDropChanged(): void {
  if (typeof window !== 'undefined') {
    window.dispatchEvent(new CustomEvent(FABRIK_DROP_CHANGED));
  }
}

export interface SharedTriageState {
  readonly boardId: string;
  readonly suggestions: readonly CanvasTriageSuggestion[];
}

const [sharedTriage, setSharedTriage] = createSignal<SharedTriageState>({
  boardId: '',
  suggestions: [],
});

export function setSharedTriageSuggestions(
  boardId: string,
  suggestions: readonly CanvasTriageSuggestion[],
): void {
  setSharedTriage({ boardId, suggestions });
}

export function sharedTriageSuggestionsForBoard(
  boardId: string,
): readonly CanvasTriageSuggestion[] {
  const cur = sharedTriage();
  if (boardId === '' || cur.boardId !== boardId) {
    return [];
  }
  return cur.suggestions;
}

export function removeSharedTriageSuggestion(dropItemId: string): void {
  setSharedTriage((prev) => ({
    boardId: prev.boardId,
    suggestions: prev.suggestions.filter((s) => s.drop_item_id !== dropItemId),
  }));
}

export interface DropStoreState {
  readonly items: () => readonly CanvasDropItem[];
  readonly loading: () => boolean;
  readonly error: () => string | null;
  readonly open: () => boolean;
}

export interface DropStoreActions {
  readonly setOpen: (open: boolean) => void;
  readonly refresh: (projectID: string) => Promise<void>;
  readonly refreshByBoard: (boardID: string) => Promise<void>;
  readonly create: (projectID: string, input: CanvasDropItemInput) => Promise<boolean>;
  readonly update: (id: string, input: CanvasDropItemInput) => Promise<boolean>;
  readonly remove: (id: string) => Promise<boolean>;
}

export interface DropStore {
  readonly state: DropStoreState;
  readonly actions: DropStoreActions;
}

export interface DropStoreDeps {
  readonly loadByProject?: (projectID: string) => Promise<readonly CanvasDropItem[]>;
  readonly loadByBoard?: (boardID: string) => Promise<readonly CanvasDropItem[]>;
}

type DropFetchTarget =
  | { readonly kind: 'project'; readonly id: string }
  | { readonly kind: 'board'; readonly id: string };

function createStoreInner(initialOpen: boolean, deps?: DropStoreDeps): DropStore {
  const [items, setItems] = createSignal<readonly CanvasDropItem[]>([]);
  const [mutationError, setMutationError] = createSignal<string | null>(null);
  const [open, setOpen] = createSignal(initialOpen);

  const loadByProjectFn =
    deps?.loadByProject ?? ((projectID: string) => fetchDropItems(projectID, { fresh: true }));
  const loadByBoardFn =
    deps?.loadByBoard ?? ((boardID: string) => fetchDropItemsByBoard(boardID, { fresh: true }));

  const fetchMachine = createAsyncDecisionPreset<DropFetchTarget, readonly CanvasDropItem[]>({
    id: 'drop-store:fetch',
    run: (target) =>
      target.kind === 'project' ? loadByProjectFn(target.id) : loadByBoardFn(target.id),
    onTransition: (entry, snap) => {
      if (entry.eventType === '$OK' && snap.context.data !== null) {
        setItems(snap.context.data);
      } else if (entry.eventType === 'LOAD' || entry.eventType === 'RESET') {
        setMutationError(null);
      }
    },
  });

  const loading = (): boolean =>
    fetchMachine.status() === 'loading' || fetchMachine.status() === 'revalidating';
  const error = (): string | null => mutationError() ?? fetchMachine.context().error;

  const runLoad = async (target: DropFetchTarget): Promise<void> => {
    fetchMachine.send({ type: 'LOAD', input: target });
    await fetchMachine.tryWaitFor(
      (snap) => snap.status !== 'loading' && snap.status !== 'revalidating',
    );
  };

  const refresh = async (projectID: string): Promise<void> => {
    if (projectID.trim() === '') {
      fetchMachine.send({ type: 'RESET' });
      setMutationError(null);
      setItems([]);
      return;
    }
    await runLoad({ kind: 'project', id: projectID.trim() });
  };

  const refreshByBoard = async (boardID: string): Promise<void> => {
    if (boardID.trim() === '') {
      fetchMachine.send({ type: 'RESET' });
      setMutationError(null);
      setItems([]);
      return;
    }
    await runLoad({ kind: 'board', id: boardID });
  };

  const create = async (projectID: string, input: CanvasDropItemInput): Promise<boolean> => {
    const res = await api.canvasCreateDropItem(projectID, input);
    if (res.isOk()) {
      setItems((prev) => [...prev, res.value]);
      invalidateDropQueries();
      return true;
    }
    setMutationError(res.error.message);
    return false;
  };

  const update = async (id: string, input: CanvasDropItemInput): Promise<boolean> => {
    const res = await api.canvasUpdateDropItem(id, input);
    if (res.isOk()) {
      const next = res.value;
      setItems((prev) => prev.map((it) => (it.id === id ? next : it)));
      invalidateDropQueries();
      return true;
    }
    setMutationError(res.error.message);
    return false;
  };

  const remove = async (id: string): Promise<boolean> => {
    const res = await api.canvasDeleteDropItem(id);
    if (res.isOk()) {
      setMutationError(null);
      setItems((prev) => prev.filter((it) => it.id !== id));
      invalidateDropQueries();
      return true;
    }
    setMutationError(res.error.message);
    return false;
  };

  return {
    state: { items, loading, error, open },
    actions: { setOpen, refresh, refreshByBoard, create, update, remove },
  };
}

export function createDropStore(initialOpen = false, deps?: DropStoreDeps): DropStore {
  return createRoot(() => createStoreInner(initialOpen, deps));
}

export function unsortedItems(items: readonly CanvasDropItem[]): readonly CanvasDropItem[] {
  return items.filter((it) => it.status === 'unsorted');
}
