import { createMemo, createSignal } from 'solid-js';
import { toast } from 'solid-sonner';
import type { ResultAsync } from '@ur-wesley/ts-prelude/result';
import { api } from '../../lib/api';
import { messageOf } from '../../lib/error-message';
import type { Idea, IdeaPosition, IdeaSnapshot } from '../../types/ideas';
import {
  addIdeaTag,
  applyPositions,
  dismissIdeaQuestion,
  linkIdeas,
  pruneActiveTags,
  removeIdea,
  removeIdeaTag,
  setIdeaPrivate,
  unlinkIdeas,
  visitIdea,
  visibleTagNames,
} from './ideas-model';
import { filterIdeasByTags, searchIdeas } from './map/map-model';
import { placeNewIdeas } from './map/placement';

export type IdeasViewMode = 'map' | 'list';

const EMPTY_SNAPSHOT: IdeaSnapshot = { ideas: [], links: [] };

/** Snapshot state, tag/search filters and optimistic mutations with rollback. */
export function useIdeasData() {
  const [snapshot, setSnapshot] = createSignal<IdeaSnapshot>(EMPTY_SNAPSHOT);
  const [loading, setLoading] = createSignal(true);
  const [loaded, setLoaded] = createSignal(false);
  const [error, setError] = createSignal<string | null>(null);
  const [selectedId, setSelectedId] = createSignal<string | null>(null);
  const [activeTags, setActiveTags] = createSignal<readonly string[]>([]);
  const [query, setQuery] = createSignal('');
  const [viewMode, setViewMode] = createSignal<IdeasViewMode>('map');

  const persistedPlacements = new Set<string>();
  let refreshSeq = 0;
  let refreshPending = false;
  let held = false;
  let mutationSeq = 0;
  let openMutations = 0;
  let reloadAfterMutations = false;
  let disposed = false;

  const selectedIdea = createMemo<Idea | null>(() => {
    const id = selectedId();
    return id === null ? null : (snapshot().ideas.find((idea) => idea.id === id) ?? null);
  });
  const allTags = createMemo(() => visibleTagNames(snapshot().ideas));
  const visibleIdeas = createMemo(() =>
    filterIdeasByTags(searchIdeas(snapshot().ideas, query()), activeTags()),
  );

  const applySnapshot = (incoming: IdeaSnapshot): void => {
    const fresh = placeNewIdeas(incoming).filter(
      (position) => !persistedPlacements.has(position.id),
    );
    const next = fresh.length > 0 ? applyPositions(incoming, fresh) : incoming;
    setSnapshot(next);
    setSelectedId((current) =>
      current !== null && next.ideas.some((idea) => idea.id === current) ? current : null,
    );
    setActiveTags((current) => pruneActiveTags(current, visibleTagNames(next.ideas)));
    if (fresh.length === 0) {
      return;
    }
    for (const position of fresh) {
      persistedPlacements.add(position.id);
    }
    void persistPlacements(fresh);
  };

  const forgetPlacements = (positions: readonly IdeaPosition[]): void => {
    for (const position of positions) {
      persistedPlacements.delete(position.id);
    }
  };

  const persistPlacements = async (positions: readonly IdeaPosition[]): Promise<void> => {
    try {
      const result = await api.ideasSetPositions(positions);
      if (result.isOk()) {
        return;
      }
      forgetPlacements(positions);
      toast.error(`Could not save idea positions: ${result.error.message}`);
    } catch (reason: unknown) {
      forgetPlacements(positions);
      toast.error(`Could not save idea positions: ${messageOf(reason)}`);
    }
  };

  /** Loads the snapshot. While held (sheet open or dragging) the refresh waits for release. */
  const load = async (force = false): Promise<void> => {
    if (!force && held) {
      refreshPending = true;
      return;
    }
    const seq = ++refreshSeq;
    const mutationsBefore = mutationSeq;
    const result = await api.ideasList();
    if (seq !== refreshSeq || disposed) {
      return;
    }
    if (mutationSeq !== mutationsBefore || openMutations > 0) {
      // The answer may predate a change the user just made; ask again once that is stored.
      reloadAfterMutations = true;
      settleMutations();
      return;
    }
    if (result.isErr()) {
      setError(result.error.message);
      setLoading(false);
      return;
    }
    setError(null);
    applySnapshot(result.value);
    setLoaded(true);
    setLoading(false);
  };

  const refresh = (): Promise<void> => load(false);

  /** Holding stops background refreshes; releasing flushes one that arrived meanwhile. */
  const setHeld = (value: boolean): void => {
    if (disposed || held === value) {
      return;
    }
    held = value;
    if (!held && refreshPending) {
      refreshPending = false;
      void load(true);
    }
  };

  const dispose = (): void => {
    disposed = true;
  };

  const settleMutations = (): void => {
    if (openMutations > 0 || !reloadAfterMutations || disposed) {
      return;
    }
    reloadAfterMutations = false;
    void load(true);
  };

  /**
   * Shows a change at once and stores it. When storing fails the user is told and the stored
   * state is loaded again, which also keeps other changes made in the meantime.
   */
  const mutate = async (
    next: IdeaSnapshot,
    store: () => ResultAsync<void, Error>,
    failure: string,
  ): Promise<boolean> => {
    if (next === snapshot()) {
      return false;
    }
    setSnapshot(next);
    mutationSeq += 1;
    openMutations += 1;
    const result = await store();
    openMutations -= 1;
    if (result.isErr()) {
      toast.error(`${failure}: ${result.error.message}`);
      reloadAfterMutations = true;
    }
    settleMutations();
    return result.isOk();
  };

  const move = (positions: readonly IdeaPosition[]): void => {
    void mutate(
      applyPositions(snapshot(), positions),
      () => api.ideasSetPositions(positions),
      'Could not move ideas',
    );
  };

  const link = (aId: string, bId: string): void => {
    void mutate(
      linkIdeas(snapshot(), aId, bId),
      () => api.ideasLink(aId, bId),
      'Could not link ideas',
    );
  };

  const unlink = (aId: string, bId: string): void => {
    void mutate(
      unlinkIdeas(snapshot(), aId, bId),
      () => api.ideasUnlink(aId, bId),
      'Could not remove the link',
    );
  };

  const togglePrivate = (id: string): void => {
    const idea = snapshot().ideas.find((item) => item.id === id);
    if (idea === undefined) {
      return;
    }
    const isPrivate = !idea.private;
    void mutate(
      setIdeaPrivate(snapshot(), id, isPrivate),
      () => api.ideasSetPrivate(id, isPrivate),
      'Could not change privacy',
    );
  };

  const restore = async (id: string): Promise<void> => {
    const result = await api.ideasRestore(id);
    if (result.isErr()) {
      toast.error(`Could not restore the idea: ${result.error.message}`);
      return;
    }
    await load(true);
  };

  const remove = async (id: string): Promise<void> => {
    setSelectedId((current) => (current === id ? null : current));
    const deleted = await mutate(
      removeIdea(snapshot(), id),
      () => api.ideasDelete(id),
      'Could not delete the idea',
    );
    if (!deleted) {
      return;
    }
    toast('Idea deleted', {
      action: {
        label: 'Undo',
        onClick: () => {
          void restore(id);
        },
      },
    });
  };

  const addTag = (id: string, name: string): void => {
    void mutate(
      addIdeaTag(snapshot(), id, name),
      () => api.ideasAddTag(id, name),
      'Could not add the tag',
    );
  };

  const removeTag = (id: string, name: string): void => {
    void mutate(
      removeIdeaTag(snapshot(), id, name),
      () => api.ideasRemoveTag(id, name),
      'Could not remove the tag',
    );
  };

  const dismissQuestion = (id: string): void => {
    void mutate(
      dismissIdeaQuestion(snapshot(), id),
      () => api.ideasDismissQuestion(id),
      'Could not dismiss the question',
    );
  };

  const visit = (id: string): void => {
    void mutate(
      visitIdea(snapshot(), id, new Date().toISOString()),
      () => api.ideasVisit(id),
      'Could not record the visit',
    );
  };

  /** Looking at an idea counts as a visit, so it stops fading and leaves "Look back". */
  const select = (id: string | null): void => {
    if (id === selectedId()) {
      return;
    }
    setSelectedId(id);
    if (id !== null) {
      visit(id);
    }
  };

  const toggleTag = (tag: string): void => {
    setActiveTags((current) =>
      current.includes(tag) ? current.filter((item) => item !== tag) : [...current, tag],
    );
  };

  const clearTags = (): void => {
    setActiveTags([]);
  };

  return {
    snapshot,
    setSnapshot,
    loading,
    loaded,
    error,
    selectedId,
    selectedIdea,
    activeTags,
    query,
    viewMode,
    allTags,
    visibleIdeas,
    select,
    setQuery,
    toggleTag,
    clearTags,
    setViewMode,
    load,
    refresh,
    setHeld,
    dispose,
    move,
    link,
    unlink,
    togglePrivate,
    remove: (id: string): void => void remove(id),
    restore,
    addTag,
    removeTag,
    dismissQuestion,
    visit,
  };
}

export type IdeasData = ReturnType<typeof useIdeasData>;
