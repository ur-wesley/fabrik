import {
  Show,
  createEffect,
  createMemo,
  createSignal,
  on,
  onCleanup,
  onMount,
  splitProps,
  untrack,
  type JSX,
} from 'solid-js';
import { toast } from 'solid-sonner';
import { RichMarkdown } from '../../components/markdown/rich-markdown';
import { Spinner } from '../../components/ui/spinner';
import { type WikiPageContent } from '../../lib/api/workspace';
import { Progress } from '../../components/ui/progress';
import { cn } from '../../lib/utils';
import type { ACPModelSelection } from '../../lib/use-acp-model-selection';
import { WikiAskPanel } from './overview-wiki-ask';
import { createWikiAskController } from './wiki-ask-controller';
import { WikiBuildPanel } from './overview-wiki-build-panel';
import {
  extractHashAnchorFromClick,
  observeWikiHeadings,
  scrollWikiAnchor,
} from './overview-wiki-header';
import {
  startWikiAIBuild,
  startWikiQuickBuild,
  WikiModelPicker,
} from './overview-wiki-header-actions';
import { WikiEmptyState, WikiPrevNextFooter, WikiSourceFiles } from './overview-wiki-panels';
import { WikiLeftSidebarShell, WikiRightSidebarShell } from './overview-wiki-sidebars';
import {
  askOpen,
  clearNavigateRequest,
  manifest,
  navigateRequest,
  resetWikiUiState,
  setActivePage,
  setAskOpen,
  setManifest,
  setStatus,
  status,
} from './wiki-ui-store';
import { useWikiBuild, type WikiBuildState } from './wiki-build-store';
import {
  createWikiManifestMachine,
  createWikiPageMachine,
  type WikiPageLoadInput,
} from './overview-wiki-machines';
import {
  createLoadingBar,
  fetchWikiPage,
  PREFETCH_DEBOUNCE_MS,
  wikiPageCache as pageCache,
} from './wiki-reader-loading';
import { WIKI_ARTICLE_CLASS, observeWikiArticleStyle } from './wiki-article-style';
import { buildWikiTree, repoLinkTarget, resolveWikiLink } from './wiki-tree';

export interface OverviewWikiReaderProps {
  readonly repo: string;
  readonly acp: ACPModelSelection;
  readonly onOpenFile?: (path: string) => void;
  readonly fullHeight?: boolean;
  /** False while the wiki tab is mounted but hidden; a deferred load replays when it turns true. */
  readonly active?: boolean;
}

// The wiki body: navigation, the page, the build panel and the Ask section. The header
// (search, status, Generate) lives in the wiki subroute header and talks to this reader through wiki-ui-store.
export function OverviewWikiReader(props: OverviewWikiReaderProps): JSX.Element {
  const [local] = splitProps(props, ['repo', 'acp', 'onOpenFile', 'fullHeight', 'active']);
  const active = (): boolean => local.active !== false;
  const [activeSlug, setActiveSlug] = createSignal('index');
  const [activeAnchor, setActiveAnchor] = createSignal('');
  const [page, setPage] = createSignal<WikiPageContent | null>(null);
  const [barVisible, setBarVisible] = createSignal(false);
  const build = useWikiBuild(() => local.repo.trim());
  const building = (): boolean => build.active();
  // AI build state for the progress panel; kept for the store's retention window after finishing.
  const aiBuild = (): WikiBuildState | null => {
    const s = build.state();
    return s?.mode === 'ai' ? s : null;
  };

  const ask = createWikiAskController(() => local.repo);
  const [sourcesOpen, setSourcesOpen] = createSignal(false);

  let articleContainer: HTMLDivElement | undefined;

  const orderedPages = createMemo(() => {
    const list = [...(manifest()?.pages ?? [])];
    list.sort((a, b) => a.order - b.order);
    return list;
  });

  let prefetchTimer: ReturnType<typeof setTimeout> | undefined;
  const bar = createLoadingBar(setBarVisible);

  onCleanup(() => {
    bar.dispose();
    clearTimeout(prefetchTimer);
  });

  // Warms the cache without touching any visible state.
  const prefetch = (slug: string): void => {
    const repo = local.repo.trim();
    if (repo === '' || slug === '') {
      return;
    }
    fetchWikiPage(repo, slug).catch(() => {});
  };

  const schedulePrefetch = (slug: string): void => {
    clearTimeout(prefetchTimer);
    prefetchTimer = setTimeout(() => prefetch(slug), PREFETCH_DEBOUNCE_MS);
  };

  const prefetchNeighbors = (slug: string): void => {
    const list = orderedPages();
    const idx = list.findIndex((p) => p.slug === slug);
    if (idx < 0) {
      return;
    }
    const next = list[idx + 1];
    const prev = list[idx - 1];
    if (next !== undefined) {
      prefetch(next.slug);
    }
    if (prev !== undefined) {
      prefetch(prev.slug);
    }
  };

  const applyLoadedPage = (nextPage: WikiPageContent): void => {
    setPage(nextPage);
    setActiveSlug(nextPage.slug);
    setActiveAnchor(nextPage.headings?.[0]?.anchor ?? '');
    prefetchNeighbors(nextPage.slug);
  };

  const manifestMachine = createWikiManifestMachine({
    onManifest: (nextManifest, repo) => {
      pageCache.noteGeneratedAt(repo, nextManifest.provenance.generated_at);
      setManifest(nextManifest);
    },
    onStatus: (nextStatus) => setStatus(nextStatus),
    onListError: () => {
      setManifest(null);
      setPage(null);
    },
  });

  const pageMachine = createWikiPageMachine({
    onLoaded: (input: WikiPageLoadInput, nextPage: WikiPageContent) => {
      applyLoadedPage(nextPage);
      if (input.anchor !== '') {
        window.setTimeout(
          () => scrollWikiAnchor(articleContainer, input.anchor, setActiveAnchor),
          60,
        );
      }
    },
    onError: (input, error) => {
      if (input.fallbackSlug !== '') {
        setActiveSlug(input.fallbackSlug);
        toast.error(error instanceof Error ? error.message : String(error));
      }
    },
  });

  // Everything the reader and header show belongs to one repo; a repo switch starts from nothing.
  const resetForRepo = (): void => {
    const repo = local.repo.trim();
    manifestMachine.send({ type: 'CANCEL', repo });
    pageMachine.send({ type: 'CANCEL', repo });
    resetWikiUiState();
    pageCache.clear();
    clearTimeout(prefetchTimer);
    bar.reset();
    setActiveSlug('index');
    setActiveAnchor('');
    setPage(null);
    ask.reset();
    setSourcesOpen(false);
  };

  const loadWiki = async (preferredSlug?: string): Promise<void> => {
    const repo = local.repo.trim();
    if (repo === '') {
      return;
    }
    const slug = preferredSlug ?? activeSlug();
    const endBar = bar.begin();
    try {
      manifestMachine.send({ type: 'LOAD', repo, slug });
      await manifestMachine.tryWaitFor((s) => s.status !== 'loading');
      // A newer load or a repo switch has taken over while this one was in flight.
      if (local.repo.trim() !== repo || manifestMachine.context().slug !== slug) {
        return;
      }
      if (!manifestMachine.context().ok) {
        pageMachine.send({ type: 'CANCEL', repo });
        return;
      }
      pageMachine.send({ type: 'LOAD', repo, slug, anchor: '', fallbackSlug: '' });
      await pageMachine.tryWaitFor((s) => s.status !== 'loading');
    } finally {
      endBar();
    }
  };

  // A repo switch while the tab is hidden only resets state; its page load waits for visibility.
  let wikiDirty = false;

  createEffect(
    on(
      () => local.repo,
      () => {
        resetForRepo();
        if (!untrack(active)) {
          wikiDirty = true;
          return;
        }
        wikiDirty = false;
        void loadWiki('index');
      },
    ),
  );

  createEffect(
    on(
      active,
      (isActive, wasActive) => {
        if (!isActive || wasActive !== false || !wikiDirty) {
          return;
        }
        wikiDirty = false;
        void loadWiki('index');
      },
      { defer: true },
    ),
  );

  // Publishes the breadcrumb data; the parent comes from the manifest record of this page.
  createEffect(() => {
    const current = page();
    if (current === null) {
      setActivePage(null);
      return;
    }
    const pages = manifest()?.pages ?? [];
    const parentSlug = pages.find((p) => p.slug === current.slug)?.parent_slug ?? '';
    const parent = parentSlug !== '' ? pages.find((p) => p.slug === parentSlug) : undefined;
    setActivePage({
      slug: current.slug,
      title: current.title,
      parentTitle: parent?.title ?? null,
    });
  });

  createEffect(() => {
    if (page() === null) {
      return;
    }
    const dispose = observeWikiHeadings(articleContainer, setActiveAnchor);
    onCleanup(dispose);
    onCleanup(observeWikiArticleStyle(articleContainer));
  });

  onMount(() => {
    const offFinished = build.onFinished((s) =>
      untrack(() => {
        // A page read still in flight predates this build; its result must not be applied.
        pageMachine.send({ type: 'CANCEL', repo: local.repo.trim() });
        pageCache.clear();
        if (s.mode === 'deterministic') {
          if (s.stage === 'error') {
            toast.error(`Wiki build failed: ${s.error}`);
          } else if (s.result !== undefined) {
            toast.success(
              `Wiki built (${s.result.mode_used}): ${s.result.pages_total} pages, ${s.result.indexed_chunks} search chunks`,
            );
            void loadWiki(activeSlug());
          }
          return;
        }
        if (s.stage === 'done') {
          const target = [s.provider, s.model].filter((part) => part !== '').join('/');
          toast.success(
            target !== ''
              ? `Wiki built (${target}): ${s.totalPages} pages`
              : `Wiki built: ${s.totalPages} pages`,
          );
          void loadWiki(activeSlug());
        } else if (s.stage === 'error') {
          toast.error(`Wiki build failed: ${s.error !== '' ? s.error : 'unknown error'}`);
        } else if (s.stage === 'cancelled') {
          toast.info('Wiki build cancelled');
        }
      }),
    );
    onCleanup(offFinished);
  });

  const scrollToAnchor = (anchor: string): void => {
    scrollWikiAnchor(articleContainer, anchor, setActiveAnchor);
  };

  const selectPage = async (slug: string, anchor?: string): Promise<void> => {
    const repo = local.repo.trim();
    if (repo === '') {
      return;
    }
    const previousSlug = page()?.slug ?? activeSlug();
    setActiveSlug(slug);
    const scrollSoon = (): void => {
      if (anchor !== undefined && anchor !== '') {
        window.setTimeout(() => scrollToAnchor(anchor), 60);
      }
    };
    const cached = pageCache.get(repo, slug);
    if (cached !== undefined) {
      pageMachine.send({ type: 'CANCEL', repo });
      applyLoadedPage(cached);
      scrollSoon();
      return;
    }
    // The current article stays on screen until the new one is ready.
    const endBar = bar.begin();
    try {
      pageMachine.send({
        type: 'LOAD',
        repo,
        slug,
        anchor: anchor ?? '',
        fallbackSlug: previousSlug,
      });
      await pageMachine.tryWaitFor((s) => s.status !== 'loading');
    } finally {
      endBar();
    }
  };

  // In-page anchors scroll; wiki links (`*.md`) load their page; repo-relative citations open the file.
  const handleArticleClick = (event: MouseEvent): void => {
    const anchor = extractHashAnchorFromClick(event);
    if (anchor !== null) {
      scrollToAnchor(anchor);
      return;
    }
    if (!(event.target instanceof Element)) {
      return;
    }
    const link = event.target.closest('a[href]');
    if (!(link instanceof HTMLAnchorElement)) {
      return;
    }
    const href = link.getAttribute('href') ?? '';
    // Web and mail/phone links keep their default action, as an external link does.
    if (/^(?:https?|mailto|tel):/iu.test(href.trim())) {
      return;
    }
    // Every other link is handled here, so a local link that resolves to nothing cannot navigate the app.
    event.preventDefault();
    const slug = resolveWikiLink(href, page()?.path ?? `${activeSlug()}.md`);
    if (slug !== null) {
      void selectPage(slug);
      return;
    }
    const path = repoLinkTarget(href);
    if (path !== null) {
      local.onOpenFile?.(path);
    }
  };

  // Header search results and the llms.txt action arrive here as navigation requests.
  createEffect(() => {
    const request = navigateRequest();
    if (request === null) {
      return;
    }
    untrack(() => {
      clearNavigateRequest();
      void selectPage(request.slug, request.anchor);
    });
  });

  const handleCancelBuild = async (): Promise<void> => {
    try {
      await build.cancel();
    } catch (err) {
      toast.error(`Failed to cancel build: ${err instanceof Error ? err.message : String(err)}`);
    }
  };

  const navTree = createMemo(() => buildWikiTree(manifest()?.pages ?? []));

  const prevNext = createMemo(() => {
    const list = orderedPages();
    const idx = list.findIndex((p) => p.slug === (page()?.slug ?? activeSlug()));
    return {
      prev: idx > 0 ? list[idx - 1] : undefined,
      next: idx >= 0 && idx + 1 < list.length ? list[idx + 1] : undefined,
    };
  });

  const renderAskPanel = (embedded = false): JSX.Element => (
    <WikiAskPanel
      repo={local.repo}
      question={ask.question()}
      loading={ask.loading()}
      turns={ask.turns()}
      pages={orderedPages()}
      fullHeight={local.fullHeight}
      embedded={embedded}
      onQuestionChange={ask.setQuestion}
      onSubmit={(override) => void ask.submit(override)}
      onRetryTurn={(id) => void ask.retryTurn(id)}
      onClear={ask.reset}
      onClose={() => setAskOpen(false)}
      onNavigateCitation={(slug, anchor) => void selectPage(slug, anchor)}
      onArticleClick={handleArticleClick}
    />
  );

  return (
    <div class={cn('flex flex-col', local.fullHeight && 'min-h-0 flex-1 overflow-hidden')}>
      <Show when={aiBuild()}>
        {(s) => (
          <WikiBuildPanel
            state={s()}
            elapsedMs={build.elapsedMs()}
            onCancel={() => void handleCancelBuild()}
            onRetryFailed={() =>
              void build.startAI({ provider: s().provider, model: s().model, fresh: false })
            }
          />
        )}
      </Show>

      <Show
        when={manifest() !== null && status()?.exists !== false}
        fallback={
          <>
            <Show when={askOpen()}>{renderAskPanel(false)}</Show>
            <div class={cn(local.fullHeight && 'flex-1 overflow-y-auto')}>
              <WikiEmptyState
                building={building()}
                modelPicker={<WikiModelPicker acp={local.acp} disabled={building()} />}
                onGenerate={() => void startWikiAIBuild(build, local.acp, local.repo, false)}
                onQuick={() => void startWikiQuickBuild(build, local.repo, false)}
              />
            </div>
          </>
        }
      >
        <div
          class={cn(
            'flex flex-row',
            local.fullHeight ? 'min-h-0 flex-1 overflow-hidden' : 'min-h-[32rem] items-stretch',
          )}
        >
          <WikiLeftSidebarShell
            nodes={navTree()}
            activeSlug={activeSlug()}
            onSelect={(slug) => void selectPage(slug)}
            onPrefetch={schedulePrefetch}
            fullHeight={local.fullHeight}
          />

          <div
            ref={(el) => {
              articleContainer = el;
            }}
            onClick={handleArticleClick}
            class={cn(
              'relative min-w-0 flex-1 px-6 py-6 sm:px-10',
              local.fullHeight && 'min-h-0 overflow-y-auto',
            )}
          >
            <Show when={barVisible()}>
              <Progress
                indeterminate
                size="xs"
                aria-label="Loading wiki page"
                class="sticky inset-x-0 top-0 z-10"
              />
            </Show>
            <div class="mx-auto w-full max-w-4xl">
              <Show
                when={page() !== null}
                fallback={
                  <div class="flex min-h-[24rem] items-center gap-2 py-8 text-meta text-muted">
                    <Spinner size="md" />
                    <span>Loading wiki page…</span>
                  </div>
                }
              >
                <WikiSourceFiles
                  files={page()?.source_files ?? []}
                  repo={local.repo}
                  open={sourcesOpen()}
                  onToggle={() => setSourcesOpen(!sourcesOpen())}
                  onOpenFile={local.onOpenFile}
                />
                <RichMarkdown
                  class={cn(WIKI_ARTICLE_CLASS, 'mx-auto w-full max-w-[75ch]')}
                  source={page()?.body ?? page()?.markdown ?? ''}
                  repoPath={local.repo}
                  outlineScopeId={`wiki:${page()?.slug ?? activeSlug()}`}
                />
                <WikiPrevNextFooter
                  prev={prevNext().prev}
                  next={prevNext().next}
                  onSelect={(slug) => void selectPage(slug)}
                />
              </Show>
            </div>
          </div>

          <WikiRightSidebarShell
            headings={page()?.headings ?? []}
            activeAnchor={activeAnchor()}
            onSelectAnchor={scrollToAnchor}
            renderAsk={() => renderAskPanel(true)}
          />
        </div>
      </Show>
    </div>
  );
}
