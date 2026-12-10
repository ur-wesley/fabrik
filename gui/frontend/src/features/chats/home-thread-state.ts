import { createMemo, createSignal } from 'solid-js';
import { pickProjectBoardForNewThread } from './chats-loader';
import type { ChatThreadItem } from './chats-types';

export interface HomeThreadStateDeps {
  readonly explicitBoardId: () => string | null | undefined;
  readonly threads: () => readonly Pick<ChatThreadItem, 'boardId' | 'isHome'>[];
  readonly selectedThread: () => Pick<ChatThreadItem, 'boardId' | 'isHome'> | null;
  readonly selectedBoardId: () => string | null;
  readonly selectedSessionId: () => string | null;
  readonly effectiveBoardId: () => string | null;
}

export interface HomeThreadState {
  readonly homeBoardIds: () => readonly string[];
  readonly setHomeBoardIds: (ids: readonly string[]) => void;
  /** Adds a board to the Home ids at once, so a just-created Home chat is Home before a refresh. */
  readonly addHomeBoardId: (id: string) => void;
  readonly isHomeBoard: (id: string | null) => boolean;
  readonly isHomeSelected: () => boolean;
  readonly centerBoardId: () => string | null;
  /** Board for a regular New thread: never a Home board unless explicitly given. */
  readonly newThreadBoardId: () => string | null;
}

/**
 * Home (Scratch board) selection state for the Chats hook: the Home board ids, whether a Home
 * board or Home thread is selected, which board the center pane shows, and the New thread board.
 */
export function createHomeThreadState(deps: HomeThreadStateDeps): HomeThreadState {
  const [homeBoardIds, setHomeBoardIds] = createSignal<readonly string[]>([]);

  const addHomeBoardId = (id: string): void => {
    setHomeBoardIds((ids) => (ids.includes(id) ? ids : [...ids, id]));
  };

  const isHomeBoard = (id: string | null): boolean => id !== null && homeBoardIds().includes(id);

  // Memoized on purpose: a thread reload replaces the selected thread object with an equal copy,
  // and a plain function would then notify every downstream effect of a change that is not one —
  // the pane's board and repo props feed an effect that clears the composer.
  const isHomeSelected = createMemo(
    (): boolean =>
      deps.selectedThread()?.isHome === true ||
      (deps.selectedSessionId() === null && isHomeBoard(deps.selectedBoardId())),
  );

  const centerBoardId = createMemo(
    (): string | null =>
      deps.selectedThread()?.boardId ??
      (isHomeBoard(deps.selectedBoardId()) ? deps.selectedBoardId() : deps.effectiveBoardId()),
  );

  const newThreadBoardId = (): string | null =>
    pickProjectBoardForNewThread(
      deps.explicitBoardId() ?? null,
      deps.selectedBoardId(),
      homeBoardIds(),
      deps.threads(),
    );

  return {
    homeBoardIds,
    setHomeBoardIds,
    addHomeBoardId,
    isHomeBoard,
    isHomeSelected,
    centerBoardId,
    newThreadBoardId,
  };
}
