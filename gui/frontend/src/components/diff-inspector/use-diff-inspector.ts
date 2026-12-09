import { createEffect, createMemo, createSignal } from 'solid-js';
import { toast } from 'solid-sonner';
import type { GitDiffSnapshot } from '../../../bindings/github.com/ur-wesley/fabrik/gui/models';
import { Capability } from '../../../bindings/github.com/ur-wesley/fabrik/gui/internal/remoteserver/models';
import { api } from '../../lib/api';
import { writeClipboardText } from '../../lib/clipboard';
import { trackSignals } from '../../lib/utils';
import { useRemotePermissions } from '../../features/environments/use-remote-permissions';
import {
  createAsyncDecisionPreset,
  createConfirmGatePreset,
  createDebouncedSearchPreset,
} from '../../lib/decision-machine';
import {
  getDiffPrefsStore,
  type DiffLayoutMode,
  type DiffLineGranularity,
  type DiffScope,
} from '../../stores/diff-prefs';
import {
  filterDiffDocuments,
  findDiffSearchMatches,
  parseDiffDocuments,
  type DiffDocumentFile,
} from './diff-model';
import type { LoadedFilePair } from './pierre-file-diff';
import { useDiffVirtualizer } from './use-diff-virtualizer';

const SEARCH_DEBOUNCE_MS = 150;
const GRANULARITY_ORDER: readonly DiffLineGranularity[] = ['word-alt', 'char', 'none'];

export async function copyClipboard(text: string, label: string): Promise<void> {
  if (text === '') {
    toast.error(`No ${label.toLowerCase()} to copy`);
    return;
  }
  try {
    await writeClipboardText(text);
    toast.success(`${label} copied`);
  } catch {
    toast.error('Copy failed');
  }
}

export interface UseDiffInspectorOptions {
  readonly diff: () => string;
  readonly mode: () => DiffLayoutMode | undefined;
  readonly repoPath: () => string | undefined;
  readonly defaultScope: () => DiffScope | undefined;
  readonly hasJob: () => boolean | undefined;
  readonly onOpenFile: () => ((fileRef: string) => void) | undefined;
  readonly onFileCountChange: () => ((count: number) => void) | undefined;
}

export function useDiffInspector(opts: UseDiffInspectorOptions) {
  const prefsStore = getDiffPrefsStore();
  const perms = useRemotePermissions();
  // Stage, unstage and discard all write to the repo, so a remote needs git_write for them.
  const canGitWrite = (): boolean => perms.can(Capability.CapGitWrite);
  const gitWriteDeniedTitle = (): string | undefined => perms.deniedTitle(Capability.CapGitWrite);
  const [scope, setScope] = createSignal<DiffScope>(opts.defaultScope() ?? 'job');
  const [fileFilter, setFileFilter] = createSignal('');
  const [activePath, setActivePath] = createSignal<string | null>(null);
  const [focusedPath, setFocusedPath] = createSignal<string | null>(null);
  const [collapsedPaths, setCollapsedPaths] = createSignal<ReadonlySet<string>>(new Set());
  const [loadedPairs, setLoadedPairs] = createSignal<Readonly<Record<string, LoadedFilePair>>>({});
  const [loadingContextPath, setLoadingContextPath] = createSignal<string | null>(null);
  const [hunkCursor, setHunkCursor] = createSignal(0);
  const [searchOpen, setSearchOpen] = createSignal(false);
  const [searchQuery, setSearchQuery] = createSignal('');
  const [searchIndex, setSearchIndex] = createSignal(0);

  const searchDebouncer = createDebouncedSearchPreset<string, string>({
    id: 'diff-inspector:search',
    debounceMs: SEARCH_DEBOUNCE_MS,
    initialData: '',
    run: async (q) => q,
  });
  const debouncedSearch = (): string => searchDebouncer.data();

  const gitDiffMachine = createAsyncDecisionPreset<
    {
      readonly repo: string;
      readonly scope: Exclude<DiffScope, 'job'>;
      readonly ignoreWs: boolean;
    },
    GitDiffSnapshot
  >({
    id: 'diff-inspector:git-diff',
    run: async (target) => {
      const res = await api.gitGetDiff(target.repo, target.scope, target.ignoreWs);
      if (!res.isOk()) {
        throw new Error(res.error.message);
      }
      return res.value;
    },
    onTransition: (entry) => {
      if (entry.eventType === '$OK') {
        setLoadedPairs({});
      }
    },
  });

  const gitSnap = (): GitDiffSnapshot | null => gitDiffMachine.context().data;
  const gitLoading = (): boolean =>
    gitDiffMachine.status() === 'loading' || gitDiffMachine.status() === 'revalidating';
  const gitError = (): string | null => gitDiffMachine.context().error;

  createEffect(() => {
    const q = searchQuery();
    if (!searchOpen() || q.trim() === '') {
      searchDebouncer.clear();
      return;
    }
    searchDebouncer.search(q);
  });

  const repo = (): string => (opts.repoPath() ?? '').trim();
  const hasRepo = (): boolean => repo() !== '';
  const hasJob = (): boolean => opts.hasJob() !== false;

  createEffect(() => {
    const mode = opts.mode();
    if (mode !== undefined && mode !== prefsStore.prefs().mode) {
      prefsStore.update({ mode });
    }
  });

  const refreshGitDiff = async (): Promise<void> => {
    const r = repo();
    const sc = scope();
    if (r === '' || sc === 'job') {
      gitDiffMachine.send({ type: 'RESET' });
      return;
    }
    gitDiffMachine.send({
      type: 'LOAD',
      input: { repo: r, scope: sc, ignoreWs: prefsStore.prefs().ignoreWhitespace },
    });
    await gitDiffMachine.tryWaitFor(
      (snap) => snap.status !== 'loading' && snap.status !== 'revalidating',
    );
  };

  createEffect(() => {
    const sc = scope();
    const r = repo();
    const ignoreWs = prefsStore.prefs().ignoreWhitespace;
    trackSignals(ignoreWs);
    discardGate.disarm();
    if (sc !== 'job' && r !== '') {
      void refreshGitDiff();
    } else {
      gitDiffMachine.send({ type: 'RESET' });
    }
  });

  const activeRawDiff = createMemo((): string => {
    if (scope() === 'job') {
      return opts.diff();
    }
    return gitSnap()?.raw_diff ?? '';
  });

  const allDocs = createMemo((): readonly DiffDocumentFile[] => {
    const stats = scope() === 'job' ? undefined : (gitSnap()?.files ?? undefined);
    return parseDiffDocuments(activeRawDiff(), stats);
  });

  const treeDocs = createMemo((): readonly DiffDocumentFile[] =>
    filterDiffDocuments(allDocs(), fileFilter()),
  );

  const visibleDocs = createMemo((): readonly DiffDocumentFile[] => {
    const focus = focusedPath();
    if (focus !== null) {
      return allDocs().filter((d) => d.path === focus);
    }
    return treeDocs();
  });

  const totals = createMemo(() => {
    let adds = 0;
    let dels = 0;
    let hunks = 0;
    for (const doc of allDocs()) {
      adds += doc.additions;
      dels += doc.deletions;
      hunks += doc.hunkCount;
    }
    return { adds, dels, hunks };
  });

  createEffect(() => {
    opts.onFileCountChange()?.(allDocs().length);
  });

  const searchMatches = createMemo(() =>
    searchOpen() ? findDiffSearchMatches(visibleDocs(), debouncedSearch()) : [],
  );

  const virt = useDiffVirtualizer({
    visibleDocs,
    collapsedPaths,
    setCollapsedPaths,
    loadedPairs,
    activePath,
    setActivePath,
    mode: () => prefsStore.prefs().mode,
    wrap: () => prefsStore.prefs().wrap,
    totalsHunks: () => totals().hunks,
    searchMatches,
    hunkCursor,
    setHunkCursor,
    searchIndex,
    setSearchIndex,
    activeRawDiff,
  });

  createEffect(() => {
    const docs = allDocs();
    const cur = activePath();
    if (cur === null || !docs.some((d) => d.path === cur)) {
      setActivePath(docs[0]?.path ?? null);
    }
    if (focusedPath() !== null && !docs.some((d) => d.path === focusedPath())) {
      setFocusedPath(null);
    }
  });

  const loadFilePair = async (path: string): Promise<LoadedFilePair | null> => {
    const existing = loadedPairs()[path];
    if (existing !== undefined) {
      return existing;
    }
    const r = repo();
    if (r === '') {
      return null;
    }
    const sc = scope() === 'job' ? 'working' : scope();
    setLoadingContextPath(path);
    const res = await api.gitGetFilePair(r, path, sc);
    setLoadingContextPath(null);
    if (!res.isOk()) {
      toast.error(`Context load failed: ${res.error.message}`);
      return null;
    }
    if (res.value.binary || res.value.too_large) {
      toast.message(res.value.binary ? 'Binary file' : 'File exceeds 512 KB context limit');
      return null;
    }
    const pair: LoadedFilePair = {
      oldContent: res.value.old_content,
      newContent: res.value.new_content,
    };
    setLoadedPairs((prev) => {
      const next: Record<string, LoadedFilePair> = { ...prev, [path]: pair };
      const keys = Object.keys(next);
      if (keys.length > 20) {
        const dropCount = keys.length - 20;
        for (let i = 0; i < dropCount; i += 1) {
          const dropKey = keys[i];
          if (dropKey !== undefined && dropKey !== path) {
            delete next[dropKey];
          }
        }
      }
      return next;
    });
    return pair;
  };

  const toggleCollapse = (path: string): void => {
    setCollapsedPaths((prev) => {
      const next = new Set(prev);
      if (next.has(path)) {
        next.delete(path);
      } else {
        next.add(path);
      }
      return next;
    });
  };

  const allCollapsed = (): boolean =>
    visibleDocs().length > 0 && visibleDocs().every((doc) => collapsedPaths().has(doc.path));

  const toggleAllCollapsed = (): void => {
    if (allCollapsed()) {
      setCollapsedPaths(new Set<string>());
      return;
    }
    setCollapsedPaths(new Set(visibleDocs().map((doc) => doc.path)));
  };

  const handleStageToggle = async (doc: DiffDocumentFile): Promise<void> => {
    const r = repo();
    if (r === '' || !canGitWrite()) {
      return;
    }
    const isStagedScope = scope() === 'staged' || doc.staged;
    const res = isStagedScope
      ? await api.gitUnstageFile(r, doc.path)
      : await api.gitStageFile(r, doc.path);
    if (res.isOk()) {
      toast.success(isStagedScope ? `Unstaged ${doc.name}` : `Staged ${doc.name}`);
      await refreshGitDiff();
    } else {
      toast.error(res.error.message);
    }
  };

  const performDiscardFile = async (docPath: string): Promise<void> => {
    const r = repo();
    if (r === '' || !canGitWrite()) {
      return;
    }
    const res = await api.gitDiscardFile(r, docPath);
    if (res.isOk()) {
      const label = allDocs().find((d) => d.path === docPath)?.name ?? docPath;
      toast.success(`Discarded ${label}`);
      await refreshGitDiff();
    } else {
      toast.error(`Discard failed: ${res.error.message}`);
    }
  };

  const discardGate = createConfirmGatePreset({
    id: 'diff-inspector:discard',
    timeoutMs: 3000,
    onConfirm: (docPath) => {
      void performDiscardFile(docPath);
    },
  });

  const handleDiscardFile = (doc: DiffDocumentFile): void => {
    if (repo() === '' || !canGitWrite()) {
      return;
    }
    discardGate.trigger(doc.path);
  };

  const cycleGranularity = (): void => {
    const cur = prefsStore.prefs().lineDiffType;
    const idx = GRANULARITY_ORDER.indexOf(cur);
    const next = GRANULARITY_ORDER[(idx + 1) % GRANULARITY_ORDER.length] ?? 'word-alt';
    prefsStore.update({ lineDiffType: next });
  };

  const openAtLine = (path: string, line?: number): void => {
    const ref = line !== undefined && line > 0 ? `${path}:${line}` : path;
    opts.onOpenFile()?.(ref);
  };

  return {
    prefsStore,
    scope,
    setScope,
    fileFilter,
    setFileFilter,
    activePath,
    focusedPath,
    setFocusedPath,
    collapsedPaths,
    loadedPairs,
    loadingContextPath,
    hunkCursor,
    searchOpen,
    setSearchOpen,
    searchQuery,
    setSearchQuery,
    searchIndex,
    setSearchIndex,
    gitSnap,
    gitLoading,
    gitError,
    activeVirtualizer: virt.activeVirtualizer,
    hasRepo,
    hasJob,
    refreshGitDiff,
    activeRawDiff,
    allDocs,
    treeDocs,
    totals,
    searchMatches,
    fileWindow: virt.fileWindow,
    windowedDocs: virt.windowedDocs,
    scrollToFile: virt.scrollToFile,
    stepHunk: virt.stepHunk,
    stepSearchMatch: virt.stepSearchMatch,
    loadFilePair,
    toggleCollapse,
    allCollapsed,
    toggleAllCollapsed,
    handleStageToggle,
    canGitWrite,
    gitWriteDeniedTitle,
    discardGate,
    handleDiscardFile,
    cycleGranularity,
    openAtLine,
    attachSectionMeasure: virt.attachSectionMeasure,
    setScrollHostRef: virt.setScrollHostRef,
    setContentHostRef: virt.setContentHostRef,
    clearViewportRefs: virt.clearViewportRefs,
  };
}
