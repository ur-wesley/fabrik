import { createEffect, createMemo, createSignal, For, Show, type JSX } from 'solid-js';
import { isLocalEnv } from '../../lib/api/env-runtime';
import { localOnly } from '../../lib/local-only';
import { DiffReviewPanel } from '../../components/diff-inspector/diff-fullscreen-dialog';
import { LatticeWorkspace } from '../../components/lattice';
import { TruncateTooltip } from '../../components/ui/action-tooltip';
import { Badge } from '../../components/ui/badge';
import { Button } from '../../components/ui/button';
import { RowButton } from '../../components/ui/row-button';
import { SectionLabel } from '../../components/ui/section-label';
import { cn } from '../../lib/utils';
import { useHotkeyPrefs } from '../../stores/hotkey-prefs';
import type { OverviewSubroute } from '../../types/workspace';
import { OverviewGitPage } from './git/overview-git-page';
import { OverviewHero } from './overview-hero';
import { useOverviewLayoutStore } from './overview-layout-store';
import { createOverviewLatticeViews, renderOverviewSection } from './overview-sections';
import { OverviewWikiPage } from './overview-wiki-page';
import { useOverviewController } from './use-overview-controller';

export function OverviewView(): JSX.Element {
  const ctrl = useOverviewController();
  const hotkeys = useHotkeyPrefs();
  const layout = useOverviewLayoutStore();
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
  const mainSections = createMemo(() =>
    layout.classicSections().filter((item) => item.visible && item.column === 'main'),
  );
  const sideSections = createMemo(() =>
    layout.classicSections().filter((item) => item.visible && item.column === 'side'),
  );
  const openProjectLabel = (): string => {
    const kbd = hotkeys.format('workspace.projectPicker', { emptyAsBlank: true });
    return kbd !== '' ? `Open Project (${kbd})` : 'Open Project';
  };
  const isClassicCode = (): boolean => activeSubroute() === 'code' && layout.mode() === 'classic';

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
        <div
          class={cn(
            'min-h-0 flex-1',
            isClassicCode() ? 'overflow-y-auto' : 'flex flex-col overflow-hidden',
          )}
        >
          <OverviewHero ctrl={ctrl} class={isClassicCode() ? 'sticky top-0 z-20' : 'shrink-0'} />
          <Show when={activeSubroute() === 'code'}>
            <Show
              when={layout.mode() === 'classic'}
              fallback={
                <div class="flex min-h-0 flex-1 flex-col overflow-hidden">
                  <LatticeWorkspace
                    views={overviewViews}
                    controlledState={layout.latticeState()}
                    onStateChange={layout.setLatticeState}
                    persist={false}
                    class="h-full w-full"
                  />
                </div>
              }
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
                          {(entry) => renderOverviewSection(entry.id, ctrl, { scrollable: false })}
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
                            {(entry) =>
                              renderOverviewSection(entry.id, ctrl, { scrollable: false })
                            }
                          </For>
                        </aside>
                      </div>
                    </Show>
                  </div>
                </div>
              </Show>
            </Show>
          </Show>

          <Show when={wikiVisited()}>
            <div
              class={cn(
                'flex min-h-0 flex-1 flex-col overflow-hidden',
                activeSubroute() !== 'wiki' && 'hidden',
              )}
              aria-hidden={activeSubroute() !== 'wiki'}
              inert={activeSubroute() !== 'wiki' ? true : undefined}
            >
              <OverviewWikiPage
                repo={ctrl.repo()}
                onOpenFile={(path) => ctrl.handleOpenFile(path)}
              />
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
              <OverviewGitPage
                repo={ctrl.repo()}
                active={activeSubroute() === 'git'}
                onOpenFile={(path) => ctrl.handleOpenFile(path)}
                onReviewDiff={() => ctrl.setReviewDiffOpen(true)}
              />
            </div>
          </Show>
        </div>
      </Show>

      <DiffReviewPanel
        open={ctrl.reviewDiffOpen()}
        onOpenChange={ctrl.setReviewDiffOpen}
        title="Working Tree Diff Review"
        diff=""
        repoPath={ctrl.repo()}
        defaultScope="working"
        hasJob={false}
        onOpenFile={(ref) => ctrl.handleOpenFile(ref)}
        onRevealInExplorer={localOnly((ref: string) => void ctrl.actions.revealFileInExplorer(ref))}
        onOpenInEditor={localOnly((ref: string) => void ctrl.actions.openFileInExternalEditor(ref))}
      />
    </div>
  );
}
