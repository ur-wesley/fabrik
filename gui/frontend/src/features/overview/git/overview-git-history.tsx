import { createResource, createSignal, For, Match, Show, Switch, type JSX } from 'solid-js';
import { Badge } from '../../../components/ui/badge';
import { Button } from '../../../components/ui/button';
import { Checkbox } from '../../../components/ui/checkbox';
import { EmptyState } from '../../../components/ui/empty-state';
import { IconButton } from '../../../components/ui/icon-button';
import { Input } from '../../../components/ui/input';
import { RowButton } from '../../../components/ui/row-button';
import { SectionLabel } from '../../../components/ui/section-label';
import { Spinner } from '../../../components/ui/spinner';
import { api } from '../../../lib/api';
import type { GitCommitInfo } from '../../../lib/api/git';
import { repoFileDragAttrs } from '../../../lib/launcher';
import { GitHunkView } from './git-hunk-view';
import { parseUnifiedDiff } from './git-hunks';
import type { GitWorkbench } from './use-git-workbench';
import { useRemotePermissions } from '../../environments/use-remote-permissions';
import { Capability } from '../../../../bindings/github.com/ur-wesley/fabrik/gui/internal/remoteserver/models';

export interface OverviewGitHistoryProps {
  readonly wb: GitWorkbench;
  readonly onOpenFile: (path: string) => void;
}

function errorText(err: unknown): string {
  return err instanceof Error ? err.message : String(err);
}

function refLabel(ref: string): string {
  return ref.replace(/^HEAD -> /, '').replace(/^tag: /, '');
}

function CommitRow(props: {
  readonly commit: GitCommitInfo;
  readonly onSelect: () => void;
}): JSX.Element {
  return (
    <li>
      <RowButton
        class="flex-col items-stretch gap-0.5 px-3 py-1.5"
        onClick={() => props.onSelect()}
        data-testid="git-commit-row"
      >
        <span class="flex min-w-0 items-center gap-2">
          <span class="min-w-0 flex-1 truncate text-body text-fg">{props.commit.subject}</span>
          <For each={props.commit.refs.slice(0, 3)}>
            {(ref) => (
              <Badge
                variant={ref.startsWith('HEAD') ? 'info' : 'neutral'}
                class="max-w-40 truncate"
              >
                {refLabel(ref)}
              </Badge>
            )}
          </For>
        </span>
        <span class="flex min-w-0 items-center gap-2 text-meta text-muted">
          <code class="text-code">{props.commit.short_sha}</code>
          <span class="truncate">{props.commit.author}</span>
          <span class="ml-auto shrink-0">{props.commit.relative_time}</span>
        </span>
      </RowButton>
    </li>
  );
}

function CommitDetailView(props: {
  readonly wb: GitWorkbench;
  readonly sha: string;
  readonly onBack: () => void;
  readonly onOpenFile: (path: string) => void;
}): JSX.Element {
  const [detail] = createResource(
    () => ({ repo: props.wb.repo(), sha: props.sha }),
    async ({ repo, sha }) => {
      const res = await api.gitCommitDetail(repo, sha);
      if (res.isErr()) {
        throw res.error;
      }
      return res.value;
    },
  );
  const files = () => parseUnifiedDiff(detail()?.patch ?? '');

  return (
    <div class="flex flex-col gap-3 p-4" aria-label="Commit detail">
      <div class="flex items-center gap-2">
        <IconButton
          icon="i-mdi-arrow-left"
          label="Back to history"
          onClick={() => props.onBack()}
        />
        <code class="text-code text-muted">{props.sha.slice(0, 12)}</code>
      </div>
      <Switch>
        <Match when={detail.loading}>
          <Spinner size="sm" label="Loading commit" />
        </Match>
        <Match when={detail.error !== undefined}>
          <p class="m-0 text-body text-danger">{errorText(detail.error)}</p>
        </Match>
        <Match when={detail()}>
          {(d) => (
            <>
              <div class="flex flex-col gap-1">
                <h3 class="m-0 text-title text-fg">{d().commit.subject}</h3>
                <p class="m-0 text-meta text-muted">
                  {d().commit.author} &lt;{d().commit.author_email}&gt; ·{' '}
                  {new Date(d().commit.committed_at).toLocaleString()}
                  <Show when={d().commit.parents.length > 1}> · merge</Show>
                </p>
                <Show when={d().commit.body.trim() !== ''}>
                  <pre class="m-0 whitespace-pre-wrap text-body text-fg">{d().commit.body}</pre>
                </Show>
              </div>
              <SectionLabel as="h4">Files ({d().files.length})</SectionLabel>
              <ul class="m-0 flex list-none flex-col p-0">
                <For each={d().files}>
                  {(f) => (
                    <li>
                      <RowButton
                        class="gap-2 px-2 py-1"
                        title="Open file"
                        {...repoFileDragAttrs(props.wb.repo(), f.path, false)}
                        onClick={() => props.onOpenFile(f.path)}
                      >
                        <code class="w-4 text-code text-muted">{f.status}</code>
                        <span class="min-w-0 flex-1 truncate text-body">{f.path}</span>
                        <span class="text-meta text-success">+{f.additions}</span>
                        <span class="text-meta text-danger">-{f.deletions}</span>
                      </RowButton>
                    </li>
                  )}
                </For>
              </ul>
              <Show when={d().truncated}>
                <p class="m-0 text-meta text-warning">The patch is large and was truncated.</p>
              </Show>
              <For each={files()}>
                {(file) => (
                  <div class="flex flex-col gap-1.5">
                    <code class="text-code text-fg">{file.path}</code>
                    <For each={file.hunks}>{(hunk) => <GitHunkView hunk={hunk} />}</For>
                  </div>
                )}
              </For>
            </>
          )}
        </Match>
      </Switch>
    </div>
  );
}

function StashPanel(props: { readonly wb: GitWorkbench }): JSX.Element {
  const perms = useRemotePermissions();
  const [message, setMessage] = createSignal('');
  const [untracked, setUntracked] = createSignal(true);
  const busy = () => props.wb.busy() !== null;
  const dirty = () => props.wb.status()?.clean === false;

  const push = async (): Promise<void> => {
    const ok = await props.wb.stashPush(message(), untracked());
    if (ok) {
      setMessage('');
    }
  };

  return (
    <section aria-label="Stash" class="flex flex-col gap-2 border-b border-line p-4">
      <SectionLabel as="h3">Stash ({props.wb.stashes().length})</SectionLabel>
      <div class="flex flex-wrap items-center gap-2">
        <Input
          class="min-w-40 flex-1"
          size="sm"
          value={message()}
          placeholder="Stash message (optional)"
          aria-label="Stash message"
          onInput={(e) => setMessage(e.currentTarget.value)}
        />
        <Checkbox
          checked={untracked()}
          onChange={setUntracked}
          label="Include untracked"
          size="sm"
        />
        <Button
          size="sm"
          variant="secondary"
          disabled={busy() || !dirty()}
          onClick={() => void push()}
        >
          <span class="i-mdi-archive-arrow-down-outline size-4" aria-hidden="true" />
          Stash
        </Button>
      </div>
      <ul class="m-0 flex list-none flex-col gap-0.5 p-0">
        <For each={props.wb.stashes()}>
          {(entry) => (
            <li
              class="flex items-center gap-2 rounded-control px-2 py-1 hover:bg-fg/6"
              data-testid="git-stash-row"
            >
              <code class="shrink-0 text-code text-muted">{entry.ref}</code>
              <span class="min-w-0 flex-1 truncate text-body text-fg" title={entry.message}>
                {entry.message}
              </span>
              <Show when={entry.branch !== ''}>
                <span class="shrink-0 text-meta text-muted">{entry.branch}</span>
              </Show>
              <Button
                size="sm"
                variant="ghost"
                disabled={busy() || !perms.can(Capability.CapGitWrite)}
                onClick={() => void props.wb.stashApply(entry.index)}
              >
                Apply
              </Button>
              <Button
                size="sm"
                variant="ghost"
                disabled={busy() || !perms.can(Capability.CapGitWrite)}
                onClick={() => void props.wb.stashPop(entry.index)}
              >
                Pop
              </Button>
              <IconButton
                icon="i-mdi-delete-outline"
                label="Drop stash"
                size="sm"
                variant="danger"
                disabled={busy() || !perms.can(Capability.CapGitWrite)}
                onClick={() => props.wb.stashDrop(entry)}
              />
            </li>
          )}
        </For>
      </ul>
    </section>
  );
}

/** Stash list plus paged commit history with a per-commit detail view. */
export function OverviewGitHistory(props: OverviewGitHistoryProps): JSX.Element {
  const [selected, setSelected] = createSignal<string | null>(null);

  return (
    <div class="flex min-h-0 flex-col">
      <StashPanel wb={props.wb} />
      <section aria-label="History" class="flex min-h-0 flex-col">
        <Show
          when={selected()}
          fallback={
            <>
              <h2 class="m-0 px-4 pt-3 pb-1 text-body-strong text-fg">History</h2>
              <Show
                when={props.wb.commits().length > 0}
                fallback={
                  <Show when={!props.wb.loadingLog()} fallback={<Spinner size="sm" class="m-4" />}>
                    <EmptyState variant="compact" title="No commits yet" />
                  </Show>
                }
              >
                <ul class="m-0 flex list-none flex-col p-1">
                  <For each={props.wb.commits()}>
                    {(c) => <CommitRow commit={c} onSelect={() => setSelected(c.sha)} />}
                  </For>
                </ul>
                <Show when={props.wb.hasMoreCommits()}>
                  <Button
                    class="mx-4 mb-4"
                    size="sm"
                    variant="ghost"
                    disabled={props.wb.loadingLog()}
                    onClick={() => void props.wb.loadMoreCommits()}
                  >
                    Load more
                  </Button>
                </Show>
              </Show>
            </>
          }
        >
          {(sha) => (
            <CommitDetailView
              wb={props.wb}
              sha={sha()}
              onBack={() => setSelected(null)}
              onOpenFile={props.onOpenFile}
            />
          )}
        </Show>
      </section>
    </div>
  );
}
