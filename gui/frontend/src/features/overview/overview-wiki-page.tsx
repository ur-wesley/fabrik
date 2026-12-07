import { Show, splitProps, type JSX } from 'solid-js';
import { STORAGE_WIKI_MODEL_PREFS_KEY } from '../../core/constants';
import { createACPModelSelection } from '../../lib/use-acp-model-selection';
import { WikiHeaderActions } from './overview-wiki-header-actions';
import { OverviewWikiReader } from './overview-wiki-reader';
import { activePage } from './wiki-ui-store';

export interface OverviewWikiPageProps {
  readonly repo: string;
  readonly onOpenFile: (path: string) => void;
  /** False while the wiki tab is mounted but hidden; a deferred page load replays when true. */
  readonly active?: boolean;
}

function WikiBreadcrumb(): JSX.Element {
  return (
    <div class="flex min-w-0 items-center gap-2 overflow-hidden">
      <span class="i-mdi-book-open-variant size-4 shrink-0 text-accent-text" aria-hidden="true" />
      <span class="shrink-0 text-body-strong text-fg">Wiki</span>
      <Show when={activePage()}>
        {(page) => (
          <>
            <Show when={page().parentTitle}>
              {(parent) => (
                <>
                  <span class="shrink-0 text-muted" aria-hidden="true">
                    ›
                  </span>
                  <span class="shrink-0 truncate text-muted">{parent()}</span>
                </>
              )}
            </Show>
            <span class="shrink-0 text-muted" aria-hidden="true">
              ›
            </span>
            <span class="truncate text-fg">{page().title}</span>
          </>
        )}
      </Show>
    </div>
  );
}

export function OverviewWikiPage(props: OverviewWikiPageProps): JSX.Element {
  const [local] = splitProps(props, ['repo', 'onOpenFile', 'active']);
  const acp = createACPModelSelection({ storageKey: STORAGE_WIKI_MODEL_PREFS_KEY });

  return (
    <section
      aria-label="Repository wiki"
      class="flex min-h-0 w-full flex-1 flex-col overflow-hidden bg-base"
    >
      <div
        role="group"
        aria-label="Wiki header"
        class="flex min-h-10 shrink-0 flex-wrap items-center justify-between gap-x-3 gap-y-1.5 border-b border-line bg-panel/30 px-4 py-1.5 sm:px-6"
      >
        <div class="flex min-w-0 items-center gap-2 overflow-hidden">
          <WikiBreadcrumb />
        </div>
        <div class="ml-auto flex min-w-0 max-w-full flex-wrap items-center justify-end gap-2">
          <WikiHeaderActions repo={local.repo} acp={acp} />
        </div>
      </div>

      <div class="flex min-h-0 flex-1 flex-col overflow-hidden">
        <OverviewWikiReader
          repo={local.repo}
          acp={acp}
          active={local.active}
          onOpenFile={local.onOpenFile}
          fullHeight
        />
      </div>
    </section>
  );
}
