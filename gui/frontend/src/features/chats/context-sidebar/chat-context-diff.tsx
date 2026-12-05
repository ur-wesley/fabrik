import {
  For,
  Show,
  createEffect,
  createMemo,
  createSignal,
  onCleanup,
  splitProps,
  untrack,
  type JSX,
} from 'solid-js';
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
import { SegmentedControl } from '../../../components/ui/segmented-control';
import {
  CollapsibleContent,
  CollapsibleRoot,
  CollapsibleTrigger,
} from '../../../components/ui/collapsible/collapsible';
import { subscribeSessionTurnChanges } from '../../../components/agent-stream/turn-changes-cache';
import { cn } from '../../../lib/utils';
import { findDiffFile, parseUnifiedDiff } from '../../overview/git/git-hunks';

export interface ChatContextDiffProps {
  readonly repoPath: string | null;
  readonly sessionId?: string | null;
  readonly sessionTouchedPaths?: readonly string[];
  readonly streaming?: boolean;
  readonly editRevision?: number;
}

type DiffScope = 'session' | 'all';

type DiffFileStat = NonNullable<GitDiffSnapshot['files']>[number];

function HunkLine(props: { readonly line: string }): JSX.Element {
  const line = (): string => props.line;
  const tone = (): string => {
    if (line().startsWith('+')) {
      return 'text-success';
    }
    if (line().startsWith('-')) {
      return 'text-danger';
    }
    return 'text-muted';
  };
  return <div class={cn('whitespace-pre-wrap break-all text-code', tone())}>{line()}</div>;
}

export function ChatContextDiff(props: ChatContextDiffProps): JSX.Element {
  const [local] = splitProps(props, [
    'repoPath',
    'sessionId',
    'sessionTouchedPaths',
    'streaming',
    'editRevision',
  ]);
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

  let debounceTimer = 0;
  const scheduleRefresh = (): void => {
    if (typeof window === 'undefined') {
      refreshDiff();
      return;
    }
    if (debounceTimer !== 0) {
      window.clearTimeout(debounceTimer);
    }
    debounceTimer = window.setTimeout(() => {
      debounceTimer = 0;
      refreshDiff();
    }, 350);
  };
  onCleanup(() => {
    if (typeof window !== 'undefined' && debounceTimer !== 0) {
      window.clearTimeout(debounceTimer);
      debounceTimer = 0;
    }
  });

  createEffect(() => {
    const r = (local.repoPath ?? '').trim();
    if (r !== '') {
      scheduleRefresh();
    } else {
      diffMachine.send({ type: 'RESET' });
    }
  });

  let prevStreaming = untrack(() => local.streaming) === true;
  createEffect(() => {
    const now = local.streaming === true;
    if (prevStreaming && !now) {
      scheduleRefresh();
    }
    prevStreaming = now;
  });

  let prevRevision = untrack(() => local.editRevision) ?? 0;
  createEffect(() => {
    const rev = local.editRevision ?? 0;
    if (rev > 0 && rev !== prevRevision) {
      scheduleRefresh();
    }
    prevRevision = rev;
  });

  createEffect(() => {
    const sid = (local.sessionId ?? '').trim();
    if (sid === '') {
      return;
    }
    const unsub = subscribeSessionTurnChanges(sid, () => {
      scheduleRefresh();
    });
    onCleanup(unsub);
  });

  const touchedCount = (): number => local.sessionTouchedPaths?.length ?? 0;
  const hasSession = (): boolean => touchedCount() > 0;
  const [scope, setScope] = createSignal<DiffScope>(hasSession() ? 'session' : 'all');

  createEffect(() => {
    if (!hasSession() && scope() === 'session') {
      setScope('all');
    }
  });

  const files = (): readonly DiffFileStat[] => snap()?.files ?? [];

  const touchedSet = createMemo(() => new Set(local.sessionTouchedPaths ?? []));

  const displayedFiles = createMemo(() => {
    const all = files();
    if (scope() === 'session' && hasSession()) {
      const set = touchedSet();
      return all.filter((f) => set.has(f.path));
    }
    return all;
  });

  const parsedDiff = createMemo(() => parseUnifiedDiff(snap()?.raw_diff ?? ''));

  const label = (): string => {
    if (scope() === 'session' && hasSession()) {
      return `Session · ${touchedCount()} / ${files().length}`;
    }
    return `Working tree · ${files().length}`;
  };

  return (
    <section aria-label="Working tree diff" class="flex flex-col gap-2">
      <div class="flex items-center justify-between gap-1">
        <SectionLabel as="h4">{label()}</SectionLabel>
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

      <Show when={hasSession()}>
        <SegmentedControl
          aria-label="Diff scope"
          size="sm"
          value={scope()}
          onChange={(next) => setScope(next === 'session' ? 'session' : 'all')}
          options={[
            { value: 'session', label: `Session · ${touchedCount()}` },
            { value: 'all', label: `Working tree · ${files().length}` },
          ]}
        />
      </Show>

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
          when={displayedFiles().length > 0}
          fallback={
            <p class="rounded-card border border-card-line bg-card px-2.5 py-4 text-center text-meta">
              {scope() === 'session' && hasSession()
                ? 'No session files changed in working tree.'
                : 'Working tree clean.'}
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
            <For each={displayedFiles()}>
              {(file) => {
                const diffFile = () => findDiffFile(parsedDiff(), file.path);
                return (
                  <li>
                    <CollapsibleRoot class="flex flex-col gap-1 rounded-card border border-card-line bg-card px-2 py-1.5">
                      <div class="flex items-center gap-1.5">
                        <CollapsibleTrigger class="flex size-5 shrink-0 cursor-pointer items-center justify-center rounded-control text-muted transition-fast hover:bg-panel hover:text-fg">
                          <span class="i-mdi-chevron-down size-3.5" aria-hidden="true" />
                        </CollapsibleTrigger>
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
                        <span class="shrink-0 text-code tabular-nums text-danger">
                          -{file.deletions}
                        </span>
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
                      </div>
                      <CollapsibleContent class="flex flex-col gap-1">
                        <Show
                          when={(diffFile()?.hunks.length ?? 0) > 0}
                          fallback={
                            <p class="px-1 text-meta">No inline hunks — use Inspect diff.</p>
                          }
                        >
                          <div class="max-h-48 overflow-y-auto rounded-control border border-line-subtle bg-base p-2">
                            <For each={diffFile()?.hunks ?? []}>
                              {(hunk) => (
                                <div class="flex flex-col gap-0.5 pb-2">
                                  <div class="text-code text-muted">{hunk.header}</div>
                                  <For each={hunk.lines}>{(line) => <HunkLine line={line} />}</For>
                                </div>
                              )}
                            </For>
                          </div>
                        </Show>
                      </CollapsibleContent>
                    </CollapsibleRoot>
                  </li>
                );
              }}
            </For>
          </ul>
        </Show>
      </Show>
    </section>
  );
}
