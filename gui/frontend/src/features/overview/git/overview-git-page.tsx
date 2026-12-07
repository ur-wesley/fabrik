import { Match, Switch, type JSX } from 'solid-js';
import { EmptyState } from '../../../components/ui/empty-state';
import { Spinner } from '../../../components/ui/spinner';
import { GitConfirmDialog } from './git-confirm-dialog';
import { OverviewGitChanges } from './overview-git-changes';
import { OverviewGitHistory } from './overview-git-history';
import { OverviewGitSyncBar } from './overview-git-sync-bar';
import { createGitWorkbench } from './use-git-workbench';

export interface OverviewGitPageProps {
  readonly repo: string;
  readonly onOpenFile: (path: string) => void;
  /** Opens the full working-tree DiffReviewPanel. */
  readonly onReviewDiff?: () => void;
  /** False while the page is mounted but hidden; turning true reloads state. */
  readonly active?: boolean;
  /** Debounce before an automatic AI commit message draft. */
  readonly draftDebounceMs?: number;
}

export function OverviewGitPage(props: OverviewGitPageProps): JSX.Element {
  const wb = createGitWorkbench({
    repo: () => props.repo,
    active: () => props.active ?? true,
  });

  return (
    <section
      aria-label="Git workbench"
      class="flex min-h-0 w-full flex-1 flex-col overflow-hidden bg-base"
    >
      <Switch>
        <Match when={wb.state() === 'no-repo'}>
          <EmptyState
            icon="i-mdi-source-branch"
            title="No repository open"
            hint="Open a repository to use the git workbench."
          />
        </Match>
        <Match when={wb.state() === 'not-git'}>
          <EmptyState
            icon="i-mdi-source-branch-remove"
            title="Not a git repository"
            hint="This folder is not tracked by git. The code and wiki tabs still work."
          />
        </Match>
        <Match when={wb.state() === 'loading' && wb.status() === null}>
          <div class="flex flex-1 items-center justify-center">
            <Spinner size="md" label="Loading git status" />
          </div>
        </Match>
        <Match when={true}>
          <OverviewGitSyncBar wb={wb} />
          <div class="grid min-h-0 flex-1 grid-cols-1 overflow-hidden lg:grid-cols-[minmax(0,1fr)_minmax(0,1.2fr)]">
            <div class="min-h-0 overflow-y-auto border-line lg:border-r">
              <OverviewGitChanges
                wb={wb}
                onOpenFile={props.onOpenFile}
                onReviewDiff={props.onReviewDiff}
                draftDebounceMs={props.draftDebounceMs}
                active={props.active ?? true}
              />
            </div>
            <div class="min-h-0 overflow-y-auto">
              <OverviewGitHistory wb={wb} onOpenFile={props.onOpenFile} />
            </div>
          </div>
        </Match>
      </Switch>
      <GitConfirmDialog request={wb.confirm()} onClose={() => wb.setConfirm(null)} />
    </section>
  );
}
