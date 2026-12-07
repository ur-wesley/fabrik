import {
  createEffect,
  createMemo,
  createSignal,
  For,
  lazy,
  Show,
  Suspense,
  type JSX,
} from 'solid-js';
import { isLocalEnv } from '../../lib/api/env-runtime';
import { localOnly } from '../../lib/local-only';
import { TruncateTooltip } from '../../components/ui/action-tooltip';
import { Badge } from '../../components/ui/badge';
import { Button } from '../../components/ui/button';
import { RowButton } from '../../components/ui/row-button';
import { SectionLabel } from '../../components/ui/section-label';
import { cn } from '../../lib/utils';
import { useHotkeyPrefs } from '../../stores/hotkey-prefs';
import type { OverviewSubroute } from '../../types/workspace';
import { OverviewHero } from './overview-hero';
import { useOverviewLayoutStore } from './overview-layout-store';
import { isOverviewSectionRenderedInClassic } from './overview-outline-model';
import { OverviewOutlineSidebar } from './overview-outline-sidebar';
import { createOverviewLatticeViews, renderOverviewSection } from './overview-sections';
import { useOverviewController } from './use-overview-controller';
import { useOverviewOutline } from './use-overview-outline';

// The diff review, the wiki, the git workbench and the lattice are only needed once the user
// asks for them; loading them up front made the first Overview paint wait for all of them.
const LazyDiffReviewPanel = lazy(() =>
  import('../../components/diff-inspector/diff-fullscreen-dialog').then((m) => ({
    default: m.DiffReviewPanel,
  })),
);
const LazyLatticeWorkspace = lazy(() =>
  import('../../components/lattice').then((m) => ({ default: m.LatticeWorkspace })),
);
const LazyOverviewWikiPage = lazy(() =>
  import('./overview-wiki-page').then((m) => ({ default: m.OverviewWikiPage })),
);
const LazyOverviewGitPage = lazy(() =>
  import('./git/overview-git-page').then((m) => ({ default: m.OverviewGitPage })),
);

export function OverviewView(): JSX.Element {
  const ctrl = useOverviewController();
  const hotkeys = useHotkeyPrefs();
  const layout = useOverviewLayoutStore();
  const outline = useOverviewOutline(ctrl, layout);
  const overviewViews = createOverviewLatticeViews(ctrl);
  const dir = () => ctrl.directorySummary();
  const activeSubroute = (): OverviewSubroute => ctrl.state.overviewSubroute ?? 'code';
  const [wikiVisited, setWikiVisited] = createSignal(activeSubroute() === 'wiki');
  createEffect(() => {
    if (activeSubroute() === 'wiki') {
      setWikiVisited(true);
    }
  });
  const [gitVisited, setGitVisited] = createSignal(activeSubroute() === 'git');
  createEffect(() => {
    if (activeSubroute() === 'git') {
      setGitVisited(true);
    }
  });

  const sectionAvailability = outline.sectionAvailability;

  const mainSections = createMemo(() =>
    layout
      .classicSections()
      .filter(
        (item) =>
          item.visible &&
          item.column === 'main' &&
          isOverviewSectionRenderedInClassic(item.id, sectionAvailability()),
      ),
  );
  const sideSections = createMemo(() =>
    layout
      .classicSections()
      .filter(
        (item) =>
          item.visible &&
          item.column === 'side' &&
          isOverviewSectionRenderedInClassic(item.id, sectionAvailability()),
      ),
  );

  const openProjectLabel = (): string => {
    const kbd = hotkeys.format('workspace.projectPicker', { emptyAsBlank: true });
    return kbd !== '' ? `Open Project (${kbd})` : 'Open Project';
  };

  return (
    <div class="flex h-full min-h-0 w-full flex-1 flex-col overflow-hidden bg-base text-fg">
      <Show
        when={ctrl.repo() !== ''}
        fallback={
          <div class="min-h-0 flex-1 overflow-y-auto">
            <div class="mx-auto flex w-full max-w-4xl flex-col gap-6 px-6 py-10">
              <div class="flex flex-wrap items-center justify-between gap-4 border-b border-line pb-6">
                <div>
                  <h1 class="m-0 text-heading text-fg">Welcome to Fabrik</h1>
                  <p class="mt-1 text-body text-muted">
                    Open a repository to browse files, read rendered Markdown docs, inspect git
                    history, and track issues, graph symbols, and canvas boards.
                  </p>
                </div>
                <div class="flex items-center gap-2">
                  <Show when={isLocalEnv()}>
                    <Button variant="secondary" size="sm" onClick={() => ctrl.handleBrowseFolder()}>
                      <span class="i-mdi-folder-open-outline size-4" aria-hidden="true" />
                      <span>Browse Folder</span>
                    </Button>
                  </Show>
                  <Button variant="primary" size="sm" onClick={() => ctrl.actions.setPicker(true)}>
                    <span class="i-mdi-magnify size-4" aria-hidden="true" />
                    <span>{openProjectLabel()}</span>
                  </Button>
                </div>
              </div>

              <Show when={dir().items.length > 0}>
                <section class="flex flex-col gap-2">
                  <div class="flex items-center justify-between">
                    <SectionLabel as="h3">Recent & Known Projects</SectionLabel>
                    <Badge variant="neutral" class="tnum">
                      {dir().totalKnownCount} projects
                    </Badge>
                  </div>
                  <ul class="divide-y divide-line border-t border-line">
                    <For each={dir().items}>
                      {(proj) => (
                        <li>
                          <RowButton
                            onClick={() => ctrl.handleSwitchProject(proj.path)}
                            class="cursor-pointer justify-between gap-3 rounded-none px-1.5 py-2.5 text-body transition-colors hover:bg-panel/60"
                          >
                            <div class="min-w-0 flex-1">
                              <div class="font-medium text-fg">{proj.name}</div>
                              <TruncateTooltip
                                title={proj.path}
                                triggerClass="block truncate font-mono text-muted"
                              >
                                {proj.path}
                              </TruncateTooltip>
                            </div>
                            <span
                              class="i-mdi-arrow-right size-4 shrink-0 text-muted"
                              aria-hidden="true"
                            />
                          </RowButton>
                        </li>
                      )}
                    </For>
                  </ul>
                </section>
              </Show>
            </div>
          </div>
        }
      >
        <div class="flex min-h-0 flex-1 flex-col overflow-hidden">
          <OverviewHero ctrl={ctrl} class="shrink-0" />
          <div
            class={cn(
              'flex min-h-0 flex-1 flex-row overflow-hidden',
              activeSubroute() !== 'code' && 'hidden',
            )}
            aria-hidden={activeSubroute() !== 'code'}
            inert={activeSubroute() !== 'code' ? true : undefined}
          >
            <OverviewOutlineSidebar
              open={layout.outlineOpen()}
              onOpenChange={layout.setOutlineOpen}
              model={outline.outlineModel()}
              activeSectionId={outline.activeSectionId()}
              activeHeadingId={outline.activeHeadingId()}
              visibleSectionIds={outline.visibleSectionIds()}
              visibleHeadingIds={outline.visibleHeadingIds()}
              activeDocLabel={outline.activeDocLabel()}
              onSelectSection={outline.handleJumpSection}
              onSelectHeading={outline.handleJumpHeading}
            />
            <Show
              when={layout.mode() === 'classic'}
              fallback={
                <div
                  ref={(el) => {
                    outline.setLatticeHostEl(el);
                  }}
                  class="flex min-h-0 flex-1 flex-col overflow-hidden"
                >
                  <Suspense fallback={null}>
                    <LazyLatticeWorkspace
                      views={overviewViews}
                      controlledState={layout.latticeState()}
                      onStateChange={layout.setLatticeState}
                      persist={false}
                      class="h-full w-full"
                    />
                  </Suspense>
                </div>
              }
            >
              <div
                ref={(el) => {
                  outline.setClassicScrollEl(el);
                }}
                class="min-h-0 flex-1 overflow-y-auto"
              >
                <Show
                  when={mainSections().length > 0 || sideSections().length > 0}
                  fallback={
                    <div class="mx-auto flex w-full max-w-2xl flex-col items-center gap-3 px-6 py-12 text-center">
                      <p class="m-0 text-body text-muted">
                        All overview sections are currently hidden.
                      </p>
                      <Button variant="secondary" size="sm" onClick={() => layout.resetConfig()}>
                        Restore default sections
                      </Button>
                    </div>
                  }
                >
                  <div class="mx-auto flex w-full max-w-[1680px] flex-col gap-5 px-4 py-5 sm:px-6">
                    <div
                      class={cn(
                        'grid grid-cols-1 items-start gap-6',
                        mainSections().length > 0 &&
                          sideSections().length > 0 &&
                          'lg:grid-cols-[minmax(0,1fr)_19rem] xl:grid-cols-[minmax(0,1fr)_21rem]',
                      )}
                    >
                      <Show when={mainSections().length > 0}>
                        <div class="flex min-w-0 flex-col gap-5">
                          <For each={mainSections()}>
                            {(entry) => (
                              <div
                                data-overview-section={entry.id}
                                data-overview-highlighted={
                                  outline.highlightedSectionId() === entry.id ? 'true' : undefined
                                }
                                class={cn(
                                  'scroll-mt-4 rounded-card transition-base',
                                  outline.highlightedSectionId() === entry.id &&
                                    'ring-1 ring-accent/60',
                                )}
                              >
                                {renderOverviewSection(entry.id, ctrl, { scrollable: false })}
                              </div>
                            )}
                          </For>
                        </div>
                      </Show>
                      <Show when={sideSections().length > 0}>
                        <div class="min-w-0">
                          <aside
                            aria-label="About repository"
                            class="flex flex-col divide-y divide-line-subtle"
                          >
                            <For each={sideSections()}>
                              {(entry) => (
                                <div
                                  data-overview-section={entry.id}
                                  data-overview-highlighted={
                                    outline.highlightedSectionId() === entry.id ? 'true' : undefined
                                  }
                                  class={cn(
                                    'scroll-mt-4 py-4 first:pt-0 transition-base',
                                    outline.highlightedSectionId() === entry.id &&
                                      'rounded-card ring-1 ring-accent/60',
                                  )}
                                >
                                  {renderOverviewSection(entry.id, ctrl, {
                                    scrollable: false,
                                    compactPadding: true,
                                  })}
                                </div>
                              )}
                            </For>
                          </aside>
                        </div>
                      </Show>
                    </div>
                  </div>
                </Show>
              </div>
            </Show>
          </div>

          <Show when={wikiVisited()}>
            <div
              class={cn(
                'flex min-h-0 flex-1 flex-col overflow-hidden',
                activeSubroute() !== 'wiki' && 'hidden',
              )}
              aria-hidden={activeSubroute() !== 'wiki'}
              inert={activeSubroute() !== 'wiki' ? true : undefined}
            >
              <Suspense fallback={null}>
                <LazyOverviewWikiPage
                  repo={ctrl.repo()}
                  active={ctrl.state.screen === 'overview' && activeSubroute() === 'wiki'}
                  onOpenFile={(path) => ctrl.handleOpenFile(path)}
                />
              </Suspense>
            </div>
          </Show>

          <Show when={gitVisited()}>
            <div
              class={cn(
                'flex min-h-0 flex-1 flex-col overflow-hidden',
                activeSubroute() !== 'git' && 'hidden',
              )}
              aria-hidden={activeSubroute() !== 'git'}
              inert={activeSubroute() !== 'git' ? true : undefined}
            >
              <Suspense fallback={null}>
                <LazyOverviewGitPage
                  repo={ctrl.repo()}
                  active={ctrl.state.screen === 'overview' && activeSubroute() === 'git'}
                  onOpenFile={(path) => ctrl.handleOpenFile(path)}
                  onReviewDiff={() => ctrl.setReviewDiffOpen(true)}
                />
              </Suspense>
            </div>
          </Show>
        </div>
      </Show>

      <Show when={ctrl.reviewDiffOpen()}>
        <Suspense fallback={null}>
          <LazyDiffReviewPanel
            open={ctrl.reviewDiffOpen()}
            onOpenChange={ctrl.setReviewDiffOpen}
            title="Working Tree Diff Review"
            diff=""
            repoPath={ctrl.repo()}
            defaultScope="working"
            hasJob={false}
            onOpenFile={(ref) => ctrl.handleOpenFile(ref)}
            onRevealInExplorer={localOnly(
              (ref: string) => void ctrl.actions.revealFileInExplorer(ref),
            )}
            onOpenInEditor={localOnly(
              (ref: string) => void ctrl.actions.openFileInExternalEditor(ref),
            )}
          />
        </Suspense>
      </Show>
    </div>
  );
}
