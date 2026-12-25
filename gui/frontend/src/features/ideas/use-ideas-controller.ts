import { createEffect, createMemo, createSignal, on, onCleanup, onMount } from 'solid-js';
import { toast } from 'solid-sonner';
import { api } from '../../lib/api';
import { subscribeIdeasChanged } from '../../lib/api/ideas';
import { ensureProjectBoardForRepo } from '../../lib/canvas-project';
import { messageOf } from '../../lib/error-message';
import { isChatAvailable } from '../../lib/embed';
import { routeNewChat } from '../../lib/chat-open-route';
import { requestNewHomeChat } from '../../lib/home-chat-intent';
import { isT3ChatActive } from '../../lib/t3-chat/settings';
import { useOptionalAppContext } from '../../context/app-context';
import { ideasSettingsVersion } from '../../stores/ideas-settings-version';
import type { CanvasProject } from '../../types/canvas';
import type {
  Idea,
  IdeaAIStatusView,
  IdeaContinuation,
  IdeaPosition,
  IdeaSettings,
  IdeaSheet,
  IdeaSnapshot,
  SaveIdeaSheetInput,
  IdeaSaveOutcome,
} from '../../types/ideas';
import { buildThinkFurtherPrompt, thinkFurtherNeighbours } from './idea-chat';
import { applyPositions, lastSheetId, reviewIdeas } from './ideas-model';
import { ideaTitle } from './map/map-model';
import { placeNewIdeas } from './map/placement';
import { rearrangeIdeas } from './map/rearrange';
import { useIdeaNudges } from './use-idea-nudges';
import { useIdeasData } from './use-ideas-data';

export type { IdeasViewMode } from './use-ideas-data';
export type IdeasPromoteKind = 'task' | 'thought';
export type IdeasNoticeAction = 'ok' | 'off';

export interface IdeasSheetState {
  /** null starts a new sheet. */
  readonly sheet: IdeaSheet | null;
  readonly initialText: string;
  readonly focusIdeaId: string | null;
  readonly continuation: IdeaContinuation | null;
}

export interface IdeasNotice {
  /** Provider that would receive text; empty when no provider is available. */
  readonly provider: string;
  readonly unavailable: string;
}

export interface IdeasPromoteRequest {
  readonly ideaId: string;
  readonly kind: IdeasPromoteKind;
}

const FALLBACK_SETTINGS: IdeaSettings = {
  ai_enabled: true,
  notice_seen: false,
  provider: '',
  model: '',
  daily_limit: 100,
  auto_nudges: false,
};

/** Without a provider the notice is only information; once per app start is enough. */
let unavailableNoticeShown = false;

export function resetIdeasNoticeForTest(): void {
  unavailableNoticeShown = false;
}

function hasPosition(idea: Idea): idea is Idea & { readonly x: number; readonly y: number } {
  return typeof idea.x === 'number' && typeof idea.y === 'number';
}

async function reloadIdeaSheet(sheetId: string): Promise<IdeaSheet | null> {
  const result = await api.ideasGetSheet(sheetId);
  return result.isOk() ? result.value : null;
}

async function exportIdeasMarkdown(): Promise<void> {
  const result = await api.ideasExportMarkdown();
  if (result.isErr()) {
    toast.error(`Export failed: ${result.error.message}`);
    return;
  }
  if (result.value === 0) {
    toast('Nothing exported');
    return;
  }
  toast.success(`Exported ${result.value} ${result.value === 1 ? 'sheet' : 'sheets'}`);
}

function noticeFor(status: IdeaAIStatusView): IdeasNotice | null {
  if (status.settings.notice_seen) {
    return null;
  }
  const provider = status.resolved_provider.trim();
  if (provider === '' || status.unavailable_reason.trim() !== '') {
    if (unavailableNoticeShown) {
      return null;
    }
    return { provider: '', unavailable: status.unavailable_reason.trim() };
  }
  return { provider, unavailable: '' };
}

/** Ideas screen controller: data hook plus sheet session, dialogs, review, promote and layout. */
export function useIdeasController() {
  const data = useIdeasData();
  const app = useOptionalAppContext();
  const [sheet, setSheet] = createSignal<IdeasSheetState | null>(null);
  const [focusIds, setFocusIds] = createSignal<readonly string[]>([]);
  const [reviewIds, setReviewIds] = createSignal<readonly string[] | null>(null);
  const [notice, setNotice] = createSignal<IdeasNotice | null>(null);
  const [aiStatus, setAIStatus] = createSignal<IdeaAIStatusView | null>(null);
  const [promoteRequest, setPromoteRequest] = createSignal<IdeasPromoteRequest | null>(null);
  const [promoteProjects, setPromoteProjects] = createSignal<readonly CanvasProject[] | null>(null);
  const [rearrangeUndo, setRearrangeUndo] = createSignal<readonly IdeaPosition[] | null>(null);
  const [rearranging, setRearranging] = createSignal(false);
  const [closedSheetId, setClosedSheetId] = createSignal<string | null>(null);
  let disposed = false;

  /** The sheet "Continue writing" opens: the one just left, otherwise the latest one. */
  const continueSheetId = createMemo(() => {
    const ideas = data.snapshot().ideas;
    const closed = closedSheetId();
    return ideas.some((idea) => idea.sheet_id === closed) ? closed : lastSheetId(ideas);
  });

  /** Fixed when "Look back" opens: handling one idea must not pull in the next. */
  const reviewList = createMemo(() => {
    const ideas = data.snapshot().ideas;
    return (reviewIds() ?? []).flatMap((id) => ideas.find((idea) => idea.id === id) ?? []);
  });
  const keepReviewed = (id: string): void => {
    setReviewIds((ids) => ids?.filter((item) => item !== id) ?? null);
    data.visit(id);
  };

  createEffect(() => {
    data.setHeld(sheet() !== null || rearranging());
  });

  onCleanup(() => {
    disposed = true;
    data.dispose();
  });

  const loadAIStatus = async (): Promise<void> => {
    const result = await api.ideasAIStatus();
    if (disposed || result.isErr()) {
      return;
    }
    setAIStatus(result.value);
    if (notice() === null) {
      setNotice(noticeFor(result.value));
    }
  };

  createEffect(on(ideasSettingsVersion, () => void loadAIStatus(), { defer: true }));

  const nudges = useIdeaNudges(() => void loadAIStatus());
  /** Changes with the selection and with the text, not with every reload of the map. */
  const nudgeKey = createMemo(() => {
    const idea = data.selectedIdea();
    return idea === null || idea.private || sheet() !== null ? '' : `${idea.id}:${idea.revision}`;
  });
  const autoNudges = createMemo(() => {
    const settings = aiStatus()?.settings;
    return settings?.auto_nudges === true && settings.ai_enabled && settings.notice_seen;
  });
  createEffect(
    on([nudgeKey, autoNudges], ([key, auto]) => {
      const id = data.selectedIdea()?.id;
      if (key === '' || id === undefined) {
        nudges.clear();
        return;
      }
      void nudges.open(id, auto ? 'later' : 'nothing');
    }),
  );

  const openNewSheet = (initialText = ''): void => {
    setFocusIds([]);
    setSheet({ sheet: null, initialText, focusIdeaId: null, continuation: null });
  };

  onMount(() => {
    const unsubscribe = subscribeIdeasChanged(() => {
      if (!disposed) {
        void data.refresh();
        void loadAIStatus();
      }
    });
    onCleanup(unsubscribe);
    void data.load().then(() => {
      if (
        disposed ||
        sheet() !== null ||
        data.error() !== null ||
        data.snapshot().ideas.length > 0
      ) {
        return;
      }
      openNewSheet('');
    });
    void loadAIStatus();
  });

  /** Opens a stored sheet; without an idea the caret goes to the end. False when it stayed shut. */
  const openStoredSheet = async (
    sheetId: string,
    focusIdeaId: string | null,
    continuation: IdeaContinuation | null = null,
  ): Promise<boolean> => {
    if (sheet() !== null) {
      return false;
    }
    const result = await api.ideasGetSheet(sheetId);
    if (result.isErr()) {
      toast.error(`Could not open sheet: ${result.error.message}`);
      return false;
    }
    if (disposed || sheet() !== null) {
      return false;
    }
    setFocusIds([]);
    setSheet({ sheet: result.value, initialText: '', focusIdeaId, continuation });
    return true;
  };

  const openSheetForIdea = async (
    id: string,
    continuation: IdeaContinuation | null = null,
  ): Promise<void> => {
    const idea = data.snapshot().ideas.find((item) => item.id === id);
    if (idea !== undefined && (await openStoredSheet(idea.sheet_id, id, continuation))) {
      data.visit(id);
    }
  };

  const continueWriting = async (): Promise<void> => {
    const sheetId = continueSheetId();
    if (sheetId !== null) {
      await openStoredSheet(sheetId, null);
    }
  };

  /** Passed straight to IdeaSheet; safe after unmount because a late flush still needs the backend. */
  const saveSheet = async (input: SaveIdeaSheetInput): Promise<IdeaSaveOutcome> => {
    const result = await api.ideasSaveSheet(input);
    if (result.isErr()) {
      return { kind: 'failed' };
    }
    const outcome = result.value;
    if (outcome.kind === 'saved' && sheet() === null && !disposed) {
      // A save from an unmounted sheet finished after close: pick up its ideas.
      void data.load(true);
    }
    return outcome;
  };

  const closeSheet = (ideaIds: readonly string[]): void => {
    setSheet(null);
    void (async () => {
      await data.load(true);
      if (!disposed) {
        const written = data.snapshot().ideas.find((idea) => ideaIds.includes(idea.id));
        setClosedSheetId(written?.sheet_id ?? null);
        setFocusIds([...ideaIds]);
      }
    })();
  };

  const thinkFurther = (id: string): void => {
    if (!isChatAvailable()) {
      return;
    }
    const idea = data.snapshot().ideas.find((item) => item.id === id);
    if (idea === undefined) {
      return;
    }
    const neighbours = thinkFurtherNeighbours(id, data.snapshot());
    if (isT3ChatActive()) {
      // T3's new-thread message carries only the project path; the prompt is not carried over.
      routeNewChat({
        navigate: () => app?.[1].setScreen('chats'),
      });
      return;
    }
    app?.[1].setScreen('chats');
    requestNewHomeChat(buildThinkFurtherPrompt(idea, neighbours));
  };

  const cancelPromote = (): void => {
    setPromoteRequest(null);
    setPromoteProjects(null);
  };

  const startPromote = (ideaId: string, kind: IdeasPromoteKind): void => {
    setPromoteRequest({ ideaId, kind });
    setPromoteProjects(null);
    void api.canvasListProjects().then((result) => {
      if (disposed) {
        return;
      }
      if (result.isErr()) {
        setPromoteProjects([]);
        toast.error(`Could not load projects: ${result.error.message}`);
        return;
      }
      setPromoteProjects(result.value);
    });
  };

  const promoteToTask = async (idea: Idea, project: CanvasProject): Promise<void> => {
    const repo = (project.repo_path ?? '').trim();
    if (repo === '') {
      toast.error('Pick a project with a repository for a task');
      return;
    }
    const created = await api.createIssue(repo, {
      title: ideaTitle(idea) || 'Idea',
      body: idea.body,
      acceptance: '',
      priority: 2,
      kind: 'task',
    });
    if (created.isErr()) {
      toast.error(`Could not create the task: ${created.error.message}`);
      return;
    }
    const marked = await api.ideasSetPromoted(idea.id, 'task', created.value.id);
    if (marked.isErr()) {
      toast.error(`Task created, but the idea was not marked: ${marked.error.message}`);
      return;
    }
    toast.success(`Turned into task ${created.value.id}`);
    await data.load(true);
  };

  const promoteToCanvas = async (idea: Idea, project: CanvasProject): Promise<void> => {
    const repo = (project.repo_path ?? '').trim();
    if (repo === '') {
      toast.error('Pick a project with a repository');
      return;
    }
    const board = await ensureProjectBoardForRepo(repo);
    if (board === null) {
      toast.error('Could not find a canvas board for this project');
      return;
    }
    const created = await api.canvasCreateThought(board.boardId, {
      BranchID: '',
      Kind: 'idea',
      Title: ideaTitle(idea) || 'Idea',
      Body: idea.body,
      FileRefsJSON: '[]',
      MetaJSON: '{}',
    });
    if (created.isErr()) {
      toast.error(`Could not add the idea to the canvas: ${created.error.message}`);
      return;
    }
    const marked = await api.ideasSetPromoted(idea.id, 'thought', created.value.id);
    if (marked.isErr()) {
      toast.error(`Thought created, but the idea was not marked: ${marked.error.message}`);
      return;
    }
    toast.success('Added to canvas');
    await data.load(true);
  };

  const confirmPromote = async (project: CanvasProject): Promise<void> => {
    const request = promoteRequest();
    if (request === null) {
      return;
    }
    const idea = data.snapshot().ideas.find((item) => item.id === request.ideaId);
    cancelPromote();
    if (idea === undefined) {
      return;
    }
    if (request.kind === 'task') {
      await promoteToTask(idea, project);
      return;
    }
    await promoteToCanvas(idea, project);
  };

  const snapshotForRearrange = (): IdeaSnapshot => {
    const base = data.snapshot();
    const unplaced = placeNewIdeas(base);
    return unplaced.length > 0 ? applyPositions(base, unplaced) : base;
  };

  const showWholeMap = (): void => {
    setFocusIds([]);
    setFocusIds(data.snapshot().ideas.map((idea) => idea.id));
  };

  const rearrange = async (): Promise<void> => {
    if (rearranging() || data.snapshot().ideas.length === 0) {
      return;
    }
    setRearranging(true);
    const base = snapshotForRearrange();
    const previous: IdeaPosition[] = base.ideas.filter(hasPosition).map((idea) => ({
      id: idea.id,
      x: idea.x,
      y: idea.y,
      pinned: idea.pinned,
    }));
    try {
      const positions = await rearrangeIdeas(base);
      const saved = await api.ideasSetPositions(positions);
      if (saved.isErr()) {
        toast.error(`Could not save the layout: ${saved.error.message}`);
        return;
      }
      data.setSnapshot((current) => applyPositions(current, positions));
      setRearrangeUndo(previous);
      showWholeMap();
    } catch (reason: unknown) {
      toast.error(`Rearrange failed: ${messageOf(reason)}`);
    } finally {
      setRearranging(false);
    }
  };

  const undoRearrange = async (): Promise<void> => {
    const previous = rearrangeUndo();
    if (previous === null) {
      return;
    }
    setRearrangeUndo(null);
    const saved = await api.ideasSetPositions(previous);
    if (saved.isErr()) {
      toast.error(`Could not undo the layout: ${saved.error.message}`);
      return;
    }
    data.setSnapshot((current) => applyPositions(current, previous));
    showWholeMap();
  };

  const dismissNotice = async (action: IdeasNoticeAction): Promise<void> => {
    const current = notice();
    if (current === null) {
      return;
    }
    if (current.provider === '') {
      // No provider: say so, set nothing.
      unavailableNoticeShown = true;
      setNotice(null);
      return;
    }
    const settings = aiStatus()?.settings ?? FALLBACK_SETTINGS;
    const next: IdeaSettings = {
      ...settings,
      notice_seen: true,
      ai_enabled: action === 'off' ? false : settings.ai_enabled,
    };
    const result = await api.ideasSaveSettings(next);
    if (result.isErr()) {
      toast.error(`Could not save the AI notice: ${result.error.message}`);
      return;
    }
    setNotice(null);
    const status = aiStatus();
    if (status !== null) {
      setAIStatus({ ...status, settings: result.value });
    }
  };

  return {
    snapshot: data.snapshot,
    loading: data.loading,
    loaded: data.loaded,
    error: data.error,
    selectedId: data.selectedId,
    selectedIdea: data.selectedIdea,
    activeTags: data.activeTags,
    query: data.query,
    viewMode: data.viewMode,
    allTags: data.allTags,
    visibleIdeas: data.visibleIdeas,
    sheet,
    focusIds,
    showReview: () => reviewIds() !== null,
    reviewList,
    notice,
    aiStatus,
    refreshAIStatus: loadAIStatus,
    openAISettings: () => app?.[1].openSettings('provider'),
    waitingForAI: () =>
      data.snapshot().ideas.filter((idea) => !idea.private && idea.ai_status === 'pending').length,
    nudges: nudges.state,
    askForNudges: (id: string) => void nudges.ask(id),
    promoteRequest,
    promoteProjects,
    rearrangeUndo,
    rearranging,
    loadSnapshot: data.load,
    setQuery: data.setQuery,
    toggleTag: data.toggleTag,
    clearTags: data.clearTags,
    setViewMode: data.setViewMode,
    select: data.select,
    openNewSheet,
    openSheetForIdea,
    canContinue: () => continueSheetId() !== null,
    continueWriting,
    saveSheet,
    reloadSheet: reloadIdeaSheet,
    closeSheet,
    moveIdeas: data.move,
    linkPair: data.link,
    unlinkPair: data.unlink,
    togglePrivate: data.togglePrivate,
    deleteIdea: data.remove,
    restoreIdea: data.restore,
    addTag: data.addTag,
    removeTag: data.removeTag,
    dismissQuestion: data.dismissQuestion,
    visit: data.visit,
    thinkFurther,
    startPromote,
    cancelPromote,
    confirmPromote,
    rearrange,
    undoRearrange,
    openReview: () => setReviewIds(reviewIdeas(data.snapshot().ideas).map((idea) => idea.id)),
    closeReview: () => setReviewIds(null),
    keepReviewed,
    exportMarkdown: exportIdeasMarkdown,
    dismissNotice,
  };
}

export type IdeasController = ReturnType<typeof useIdeasController>;
