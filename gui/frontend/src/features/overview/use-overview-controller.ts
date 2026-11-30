import { createEffect, createMemo, createSignal, onCleanup, onMount } from 'solid-js';
import { toast } from 'solid-sonner';
import type { RepoFileContent } from '../../../bindings/github.com/ur-wesley/fabrik/gui/models';
import { useAppContext } from '../../context/app-context';
import { api } from '../../lib/api';
import { createAsyncDecisionPreset } from '../../lib/decision-machine';
import { FABRIK_ISSUES_CHANGED } from '../../lib/issue-events';
import { invalidateIssueQueries } from '../../lib/queries';
import { repoPathKey } from '../../lib/repo';
import { FABRIK_REPO_INITIALIZED } from '../../lib/repo-events';
import { normalizeProjectKey, useQuickReachStore } from '../../stores/quick-reach-store';
import { useTerminalStore } from '../../stores/terminal-store';
import type { ProjectOverview, RepoDirListing } from '../../types/workspace';
import {
  getOverviewCache,
  invalidateOverviewCache,
  isOverviewFresh,
  patchOverviewCache,
  type OverviewWorkspaceMeta,
  type RepoOverviewCacheEntry,
} from './overview-cache';
import {
  createOverviewNavHandlers,
  EMPTY_CANVAS_SUMMARY,
  loadOverviewMeta,
  resolveActiveMdPath,
  type OverviewBundle,
} from './overview-loaders';
import {
  buildProjectDirectory,
  summarizeIssues,
  type IssueOverviewSummary,
  type ProjectDirectorySummary,
} from './overview-model';

export type { OverviewBundle };

export function useOverviewController() {
  const [state, actions] = useAppContext();
  const terminalStore = useTerminalStore();
  const quickReachStore = useQuickReachStore();
  const [reviewDiffOpen, setReviewDiffOpen] = createSignal(false);
  const [currentDir, setCurrentDir] = createSignal('');
  const [selectedMdPath, setSelectedMdPath] = createSignal<string | null>(null);
  const [cacheVersion, setCacheVersion] = createSignal(0);

  const updateCache = (targetRepo: string, patch: Partial<RepoOverviewCacheEntry>): void => {
    patchOverviewCache(targetRepo, patch);
    setCacheVersion((v) => v + 1);
  };

  const overviewMachine = createAsyncDecisionPreset<
    string,
    { readonly repo: string; readonly overview: ProjectOverview | null }
  >({
    id: 'overview:project',
    run: async (targetRepo) => {
      const res = await api.projectOverview(targetRepo);
      const ov = res.isOk() ? res.value : null;
      if (ov !== null) {
        updateCache(targetRepo, { overview: ov, overviewUpdatedAt: Date.now() });
      }
      return { repo: targetRepo, overview: ov };
    },
  });

  const metaMachine = createAsyncDecisionPreset<
    string,
    { readonly repo: string; readonly meta: OverviewWorkspaceMeta }
  >({
    id: 'overview:meta',
    run: async (targetRepo) => {
      const nextMeta = await loadOverviewMeta(targetRepo);
      updateCache(targetRepo, { meta: nextMeta, metaUpdatedAt: Date.now() });
      return { repo: targetRepo, meta: nextMeta };
    },
  });

  const dirMachine = createAsyncDecisionPreset<
    { readonly repo: string; readonly relDir: string },
    { readonly repo: string; readonly listing: RepoDirListing }
  >({
    id: 'overview:dir',
    run: async (target) => {
      const res = await api.listRepoDir(target.repo, target.relDir);
      if (res.isErr()) {
        throw res.error;
      }
      if (target.relDir === '') {
        updateCache(target.repo, { rootDir: res.value });
      }
      return { repo: target.repo, listing: res.value };
    },
  });

  const mdMachine = createAsyncDecisionPreset<
    { readonly repo: string; readonly path: string },
    { readonly repo: string; readonly path: string; readonly doc: RepoFileContent }
  >({
    id: 'overview:markdown',
    run: async (target) => {
      const res = await api.readRepoFile(target.repo, target.path);
      if (res.isErr()) {
        throw res.error;
      }
      const ovReadme = getOverviewCache(target.repo)?.overview?.readme_path;
      if (
        target.path === ovReadme ||
        (ovReadme === undefined && /^readme\.(?:md|mdx|markdown)$/iu.test(target.path))
      ) {
        updateCache(target.repo, { readmePath: target.path, readmeDoc: res.value });
      }
      return { repo: target.repo, path: target.path, doc: res.value };
    },
  });

  const graphBuildMachine = createAsyncDecisionPreset<string, boolean>({
    id: 'overview:graph-build',
    run: async (targetRepo) => {
      const res = await api.buildGraph(targetRepo, false, 0);
      if (res.isErr()) {
        throw res.error;
      }
      toast.success(`Indexed ${res.value.nodes} symbols across ${res.value.files} files`);
      return true;
    },
  });

  const repo = (): string => (state.currentRepo ?? '').trim();
  const isOverviewActive = (): boolean => state.screen === 'overview';

  const cachedEntry = (): RepoOverviewCacheEntry | null => {
    cacheVersion();
    const r = repo();
    return r === '' ? null : getOverviewCache(r);
  };

  const overview = (): ProjectOverview | null => {
    const r = repo();
    if (r === '') {
      return null;
    }
    const key = repoPathKey(r);
    const data = overviewMachine.context().data;
    if (data !== null && repoPathKey(data.repo) === key && data.overview !== null) {
      return data.overview;
    }
    return cachedEntry()?.overview ?? null;
  };

  const meta = (): OverviewWorkspaceMeta | null => {
    const r = repo();
    if (r === '') {
      return null;
    }
    const key = repoPathKey(r);
    const data = metaMachine.context().data;
    if (data !== null && repoPathKey(data.repo) === key) {
      return data.meta;
    }
    return cachedEntry()?.meta ?? null;
  };

  const bundle = (): OverviewBundle | null => {
    const r = repo();
    if (r === '') {
      return null;
    }
    const ov = overview();
    const m = meta();
    if (ov === null && m === null) {
      return null;
    }
    return {
      repo: r,
      overview: ov,
      issues: m?.issues ?? [],
      readyIds: m?.readyIds ?? [],
      graphStatus: m?.graphStatus ?? null,
      memStats: m?.memStats ?? null,
      memContext: m?.memContext ?? null,
      recentObservations: m?.recentObservations ?? [],
      boards: m?.boards ?? [],
      activeBoardId: m?.activeBoardId ?? null,
      canvasSummary: m?.canvasSummary ?? EMPTY_CANVAS_SUMMARY,
    };
  };

  const dirListing = (): RepoDirListing | null => {
    const r = repo();
    const relDir = currentDir();
    if (r === '') {
      return null;
    }
    const key = repoPathKey(r);
    const data = dirMachine.context().data;
    if (data !== null && repoPathKey(data.repo) === key && data.listing.rel_dir === relDir) {
      return data.listing;
    }
    return relDir === '' ? (cachedEntry()?.rootDir ?? null) : null;
  };

  const activeMdPath = createMemo((): string =>
    resolveActiveMdPath({
      selectedMdPath: selectedMdPath(),
      overview: overview(),
      currentDir: currentDir(),
      dirListing: dirListing(),
    }),
  );

  const markdownDoc = (): RepoFileContent | null => {
    const r = repo();
    const mdPath = activeMdPath();
    if (r === '' || mdPath === '') {
      return null;
    }
    const key = repoPathKey(r);
    const data = mdMachine.context().data;
    if (data !== null && repoPathKey(data.repo) === key && data.path === mdPath) {
      return data.doc;
    }
    const cached = cachedEntry();
    return cached !== null && cached.readmeDoc !== null && cached.readmePath === mdPath
      ? cached.readmeDoc
      : null;
  };

  const refresh = (): void => {
    const r = repo();
    if (r === '') {
      overviewMachine.send({ type: 'RESET' });
      metaMachine.send({ type: 'RESET' });
      dirMachine.send({ type: 'RESET' });
      mdMachine.send({ type: 'RESET' });
      return;
    }
    invalidateIssueQueries(r);
    invalidateOverviewCache(r, 'all');
    setCacheVersion((v) => v + 1);
    overviewMachine.send({ type: 'LOAD', input: r });
    metaMachine.send({ type: 'LOAD', input: r });
    dirMachine.send({ type: 'LOAD', input: { repo: r, relDir: currentDir() } });
    const mdPath = activeMdPath();
    if (mdPath !== '') {
      mdMachine.send({ type: 'LOAD', input: { repo: r, path: mdPath } });
    }
  };

  let lastRepoKey = '';
  createEffect(() => {
    const r = repo();
    const key = repoPathKey(r);
    if (key === lastRepoKey) {
      return;
    }
    lastRepoKey = key;
    setCurrentDir('');
    setSelectedMdPath(null);
    if (r === '') {
      overviewMachine.send({ type: 'RESET' });
      metaMachine.send({ type: 'RESET' });
      dirMachine.send({ type: 'RESET' });
      mdMachine.send({ type: 'RESET' });
    }
  });

  createEffect(() => {
    if (!isOverviewActive()) {
      return;
    }
    const r = repo();
    if (r === '') {
      return;
    }
    const cached = getOverviewCache(r);
    if (cached === null || cached.overview === null || !isOverviewFresh(cached.overviewUpdatedAt)) {
      overviewMachine.send({ type: 'LOAD', input: r });
    }
    if (cached === null || cached.meta === null || !isOverviewFresh(cached.metaUpdatedAt)) {
      metaMachine.send({ type: 'LOAD', input: r });
    }
  });

  createEffect(() => {
    if (!isOverviewActive()) {
      return;
    }
    const r = repo();
    const relDir = currentDir();
    if (r === '') {
      return;
    }
    if (relDir === '') {
      const cached = getOverviewCache(r);
      if (cached !== null && cached.rootDir !== null && isOverviewFresh(cached.overviewUpdatedAt)) {
        return;
      }
    }
    dirMachine.send({ type: 'LOAD', input: { repo: r, relDir } });
  });

  createEffect(() => {
    if (!isOverviewActive()) {
      return;
    }
    const r = repo();
    const mdPath = activeMdPath();
    if (r === '' || mdPath === '') {
      return;
    }
    const cached = getOverviewCache(r);
    if (
      cached !== null &&
      cached.readmeDoc !== null &&
      cached.readmePath === mdPath &&
      isOverviewFresh(cached.overviewUpdatedAt)
    ) {
      return;
    }
    mdMachine.send({ type: 'LOAD', input: { repo: r, path: mdPath } });
  });

  const handleIssuesRefresh = (event: Event): void => {
    const detail: unknown = Reflect.get(event, 'detail');
    const r = repo();
    if (r === '') {
      return;
    }
    if (typeof detail === 'string' && detail !== '' && repoPathKey(detail) !== repoPathKey(r)) {
      return;
    }
    invalidateOverviewCache(r, 'meta');
    if (isOverviewActive()) {
      metaMachine.send({ type: 'LOAD', input: r });
    }
  };

  const handleGraphRefresh = (): void => {
    const r = repo();
    if (r === '') {
      return;
    }
    const hadGraph = overview()?.has_graph_db === true;
    invalidateOverviewCache(r, hadGraph ? 'meta' : 'all');
    if (isOverviewActive()) {
      metaMachine.send({ type: 'LOAD', input: r });
      if (!hadGraph) {
        overviewMachine.send({ type: 'LOAD', input: r });
      }
    }
  };

  const handleRepoInitialized = (event: Event): void => {
    const detail: unknown = Reflect.get(event, 'detail');
    const r = repo();
    if (r === '') {
      return;
    }
    if (typeof detail === 'string' && detail !== '' && repoPathKey(detail) !== repoPathKey(r)) {
      return;
    }
    invalidateOverviewCache(r, 'all');
    setCacheVersion((v) => v + 1);
    if (isOverviewActive()) {
      refresh();
    }
  };

  onMount(() => {
    window.addEventListener(FABRIK_ISSUES_CHANGED, handleIssuesRefresh);
    window.addEventListener('fabrik:graph-changed', handleGraphRefresh);
    window.addEventListener(FABRIK_REPO_INITIALIZED, handleRepoInitialized);
    onCleanup(() => {
      window.removeEventListener(FABRIK_ISSUES_CHANGED, handleIssuesRefresh);
      window.removeEventListener('fabrik:graph-changed', handleGraphRefresh);
      window.removeEventListener(FABRIK_REPO_INITIALIZED, handleRepoInitialized);
    });
  });

  const overviewLoading = (): boolean =>
    overviewMachine.status() === 'loading' || overviewMachine.status() === 'revalidating';
  const metaLoading = (): boolean =>
    metaMachine.status() === 'loading' || metaMachine.status() === 'revalidating';
  const loading = (): boolean => overviewLoading() || metaLoading();
  const dirLoading = (): boolean =>
    dirMachine.status() === 'loading' || dirMachine.status() === 'revalidating';
  const mdLoading = (): boolean =>
    mdMachine.status() === 'loading' || mdMachine.status() === 'revalidating';
  const buildingGraph = (): boolean =>
    graphBuildMachine.status() === 'loading' || graphBuildMachine.status() === 'revalidating';

  const issueSummary = createMemo((): IssueOverviewSummary => {
    const b = bundle();
    return summarizeIssues(b?.issues ?? [], b?.readyIds ?? []);
  });

  const directorySummary = createMemo((): ProjectDirectorySummary =>
    buildProjectDirectory({
      openTabs: state.openTabs,
      recentRepos: state.recentRepos,
      siblings: overview()?.sibling_repos ?? [],
      currentRepo: state.currentRepo,
    }),
  );

  const openDir = (relPath: string): void => {
    setCurrentDir(relPath);
  };

  const navigateUpDir = (): void => {
    const cur = currentDir();
    if (cur === '') {
      return;
    }
    const idx = cur.lastIndexOf('/');
    setCurrentDir(idx < 0 ? '' : cur.slice(0, idx));
  };

  const selectMarkdownFile = (relPath: string): void => {
    setSelectedMdPath(relPath);
  };

  const handleBuildGraph = (): void => {
    const r = repo();
    if (r === '' || buildingGraph()) {
      return;
    }
    graphBuildMachine.send({ type: 'LOAD', input: r });
    void graphBuildMachine
      .tryWaitFor((snap) => snap.status !== 'loading' && snap.status !== 'revalidating')
      .then(() => {
        if (graphBuildMachine.status() === 'error') {
          const err = graphBuildMachine.context().error;
          if (err !== null) {
            toast.error(err);
          }
          return;
        }
        refresh();
      });
  };

  const navHandlers = createOverviewNavHandlers({
    repo,
    actions,
    openTerminalDock: (targetRepo) => terminalStore.openDock(targetRepo),
    runTerminalTask: async ({ repo: targetRepo, title, command, workingDir }) => {
      await terminalStore.openDock(targetRepo);
      const tab = await terminalStore.createTab(targetRepo, {
        title,
        command,
        workingDir,
      });
      if (tab === null) {
        toast.error(`Failed to start terminal for ${title}`);
      }
    },
    pinTaskToQuickReach: async (task, workingDir) => {
      await quickReachStore.actions.ensureLoaded();
      const projectKey = normalizeProjectKey(repo());
      const saved = await quickReachStore.actions.upsertItem({
        label: task.name,
        kind: 'command',
        target: task.command,
        working_dir: workingDir,
        open_with: 'terminal',
        project_key: projectKey,
      });
      if (saved !== null) {
        toast.success(`Pinned "${task.name}" to Quick Reach`);
      }
    },
  });

  return {
    state,
    actions,
    repo,
    bundle,
    overview,
    meta,
    overviewLoading,
    metaLoading,
    loading,
    dirLoading,
    mdLoading,
    buildingGraph,
    currentDir,
    dirListing,
    activeMdPath,
    markdownDoc,
    issueSummary,
    directorySummary,
    reviewDiffOpen,
    setReviewDiffOpen,
    refresh,
    openDir,
    navigateUpDir,
    selectMarkdownFile,
    handleBuildGraph,
    openGitWorkbench: (): void => actions.openOverview?.('git'),
    ...navHandlers,
  };
}

export type OverviewController = ReturnType<typeof useOverviewController>;
