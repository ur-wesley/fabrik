import { For, Show, createEffect, splitProps, type JSX } from 'solid-js';
import { isLocalEnv } from '../../../lib/api/env-runtime';
import type { GitDiffSnapshot } from '../../../../bindings/github.com/ur-wesley/fabrik/gui/models';
import { Badge } from '../../../components/ui/badge';
import { Button } from '../../../components/ui/button';
import { SectionLabel } from '../../../components/ui/section-label';
import { useAppContext } from '../../../context/app-context';
import { api } from '../../../lib/api';
import { createAsyncDecisionPreset } from '../../../lib/decision-machine';
import { repoFileDragAttrs } from '../../../lib/launcher';
import { TruncateTooltip } from '../../../components/ui/action-tooltip';
import { IconButton } from '../../../components/ui/icon-button';
import { RowButton } from '../../../components/ui/row-button';
import { Spinner } from '../../../components/ui/spinner';

export interface ChatContextDiffProps {
  readonly repoPath: string | null;
}

export function ChatContextDiff(props: ChatContextDiffProps): JSX.Element {
  const [local] = splitProps(props, ['repoPath']);
  const [, actions] = useAppContext();

  const diffMachine = createAsyncDecisionPreset<string, GitDiffSnapshot>({
    id: 'chat-context-diff:load',
    run: async (repoPath) => {
      const res = await api.gitGetDiff(repoPath, 'working', false);
      if (!res.isOk()) {
        throw new Error(res.error.message);
      }
      return res.value;
    },
  });

  const snap = (): GitDiffSnapshot | null => diffMachine.context().data;
  const loading = (): boolean =>
    diffMachine.status() === 'loading' || diffMachine.status() === 'revalidating';
  const error = (): string | null => diffMachine.context().error;

  const refreshDiff = (): void => {
    const r = (local.repoPath ?? '').trim();
    if (r === '') {
      diffMachine.send({ type: 'RESET' });
      return;
    }
    diffMachine.send({ type: 'LOAD', input: r });
  };

  createEffect(() => {
    refreshDiff();
  });

  const files = () => snap()?.files ?? [];

  return (
    <section aria-label="Working tree diff" class="flex flex-col gap-2">
      <div class="flex items-center justify-between gap-1">
        <SectionLabel as="h4">Working tree · {files().length}</SectionLabel>
        <IconButton
          label="Refresh working tree diff"
          aria-label="Refresh working tree diff"
          onClick={refreshDiff}
          class="inline-flex size-6 cursor-pointer items-center justify-center rounded-control text-muted hover:bg-panel hover:text-fg"
        >
          <Show
            when={loading()}
            fallback={<span class="i-mdi-refresh size-3.5" aria-hidden="true" />}
          >
            <Spinner size="sm" />
          </Show>
        </IconButton>
      </div>

      <Show when={error() !== null}>
        <p class="rounded-card border border-card-line bg-card px-2.5 py-2 text-meta text-danger">
          {error() ?? ''}
        </p>
      </Show>

      <Show
        when={(local.repoPath ?? '').trim() !== ''}
        fallback={<p class="px-1 text-meta">Link a repository to inspect working tree changes.</p>}
      >
        <Show
          when={files().length > 0}
          fallback={
            <p class="rounded-card border border-card-line bg-card px-2.5 py-4 text-center text-meta">
              Working tree clean.
            </p>
          }
        >
          <div class="flex items-center justify-between gap-2 rounded-card border border-card-line bg-card px-2.5 py-1.5 text-code tabular-nums">
            <span class="text-success">+{snap()?.total_adds ?? 0}</span>
            <span class="text-danger">-{snap()?.total_dels ?? 0}</span>
            <span class="flex-1" />
            <Button
              type="button"
              variant="secondary"
              size="sm"
              onClick={() =>
                actions.openDiffReview?.({
                  title: 'Working Tree Diff',
                  diff: snap()?.raw_diff ?? '',
                  repoPath: (local.repoPath ?? '').trim() || undefined,
                  defaultScope: 'working',
                  hasJob: false,
                })
              }
              class="h-6 px-2 text-meta"
            >
              Inspect diff
            </Button>
          </div>

          <ul class="flex flex-col gap-1">
            <For each={files()}>
              {(file) => (
                <li class="flex items-center gap-1.5 rounded-card border border-card-line bg-card px-2 py-1.5">
                  <TruncateTooltip
                    title={file.path}
                    triggerClass="min-w-0 flex-1 truncate text-left text-code text-fg hover:text-accent-fg hover:underline"
                  >
                    <RowButton
                      type="button"
                      {...repoFileDragAttrs(local.repoPath, file.path, false)}
                      onClick={() => void actions.openEntity({ kind: 'file', id: file.path })}
                      class="min-w-0 flex-1 cursor-pointer truncate text-left text-code text-fg hover:text-accent-fg hover:underline"
                    >
                      {file.path}
                    </RowButton>
                  </TruncateTooltip>
                  <Badge variant="neutral" class="shrink-0 font-mono">
                    {file.status}
                  </Badge>
                  <span class="shrink-0 text-code tabular-nums text-success">
                    +{file.additions}
                  </span>
                  <span class="shrink-0 text-code tabular-nums text-danger">-{file.deletions}</span>
                  <Show when={isLocalEnv()}>
                    <IconButton
                      label="Reveal in Explorer"
                      aria-label={`Reveal ${file.path} in Explorer`}
                      onClick={() => void actions.revealFileInExplorer(file.path)}
                      class="flex size-5 shrink-0 cursor-pointer items-center justify-center rounded-control text-muted transition-colors hover:bg-panel hover:text-fg"
                    >
                      <span class="i-mdi-folder-open-outline size-3.5" aria-hidden="true" />
                    </IconButton>
                  </Show>
                  <Show when={isLocalEnv()}>
                    <IconButton
                      label="Open in Code Editor"
                      aria-label={`Open ${file.path} in Code Editor`}
                      onClick={() => void actions.openFileInExternalEditor(file.path)}
                      class="flex size-5 shrink-0 cursor-pointer items-center justify-center rounded-control text-muted transition-colors hover:bg-panel hover:text-fg"
                    >
                      <span class="i-mdi-open-in-new size-3.5" aria-hidden="true" />
                    </IconButton>
                  </Show>
                </li>
              )}
            </For>
          </ul>
        </Show>
      </Show>
    </section>
  );
}
