import { createResource, For, Show, type JSX } from 'solid-js';
import { Badge } from '../../../components/ui/badge';
import { Button } from '../../../components/ui/button';
import { SectionLabel } from '../../../components/ui/section-label';
import { api } from '../../../lib/api';
import { cn } from '../../../lib/utils';
import type { OverviewController } from '../use-overview-controller';

export interface OverviewGitSummaryProps {
  readonly ctrl: OverviewController;
  readonly onOpenWorkbench: () => void;
  readonly class?: string;
}

/** Compact git status for the classic overview layout; links to /overview/git. */
export function OverviewGitSummary(props: OverviewGitSummaryProps): JSX.Element {
  const git = () => props.ctrl.overview()?.git ?? null;
  const [status] = createResource(
    () => {
      const info = props.ctrl.overview();
      const repo = props.ctrl.repo();
      return info?.git.is_git === true && repo !== '' ? { repo, at: info.generated_at } : undefined;
    },
    async ({ repo }) => {
      const res = await api.gitRepoStatus(repo);
      return res.isOk() ? res.value : null;
    },
  );
  const commits = () => (git()?.recent_commits ?? []).slice(0, 3);

  return (
    <Show when={git()?.is_git === true}>
      <section
        aria-label="Git summary"
        class={cn('flex flex-col gap-2 py-4 first:pt-0', props.class)}
      >
        <div class="flex items-center gap-2">
          <SectionLabel as="h2" class="flex-1">
            Git
          </SectionLabel>
          <Button variant="ghost" size="sm" onClick={() => props.onOpenWorkbench()}>
            Open workbench
            <span class="i-mdi-arrow-right size-4" aria-hidden="true" />
          </Button>
        </div>
        <div class="flex flex-wrap items-center gap-1.5 text-body">
          <span class="i-mdi-source-branch size-4 text-muted" aria-hidden="true" />
          <span class="min-w-0 truncate font-medium text-fg">
            {status()?.branch || git()?.branch || '(detached)'}
          </span>
          <Show when={status()}>
            {(s) => (
              <Show when={s().upstream !== ''}>
                <Badge variant={s().ahead > 0 ? 'info' : 'neutral'} title="Commits to push">
                  ↑{s().ahead}
                </Badge>
                <Badge variant={s().behind > 0 ? 'warning' : 'neutral'} title="Commits to pull">
                  ↓{s().behind}
                </Badge>
              </Show>
            )}
          </Show>
        </div>
        <Show
          when={status()}
          fallback={
            <p class="m-0 text-meta text-muted">
              {(git()?.dirty_files ?? 0) === 0
                ? 'Working tree clean'
                : `${git()?.dirty_files ?? 0} changed files`}
            </p>
          }
        >
          {(s) => (
            <p
              class="m-0 flex flex-wrap gap-x-3 text-meta text-muted"
              data-testid="git-summary-counts"
            >
              <Show when={!s().clean} fallback={<span>Working tree clean</span>}>
                <span>{s().staged.length} staged</span>
                <span>{s().unstaged.length} modified</span>
                <span>{s().untracked.length} untracked</span>
                <Show when={s().conflicted.length > 0}>
                  <span class="text-danger">{s().conflicted.length} conflicted</span>
                </Show>
              </Show>
            </p>
          )}
        </Show>
        <Show when={commits().length > 0}>
          <ul class="m-0 flex list-none flex-col gap-1 p-0">
            <For each={commits()}>
              {(c) => (
                <li class="flex min-w-0 items-baseline gap-2 text-meta">
                  <code class="shrink-0 text-code text-muted">{c.sha.slice(0, 7)}</code>
                  <span class="min-w-0 flex-1 truncate text-fg">{c.subject}</span>
                  <span class="shrink-0 text-muted">{c.relative_time}</span>
                </li>
              )}
            </For>
          </ul>
        </Show>
      </section>
    </Show>
  );
}
