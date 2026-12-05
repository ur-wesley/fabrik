import {
  createEffect,
  createMemo,
  createSignal,
  For,
  on,
  onCleanup,
  Show,
  type JSX,
} from 'solid-js';
import { toast } from 'solid-sonner';
import {
  createDecisionMachine,
  invokeTask,
  type MachineSnapshot,
} from '../../lib/decision-machine';
import { cn } from '../../lib/utils';
import { Button } from '../../components/ui/button';
import {
  Dialog,
  DialogBody,
  DialogContent,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '../../components/ui/dialog';
import { PierreFileDiff } from '../../components/diff-inspector/pierre-file-diff';
import { parseDiffDocuments } from '../../components/diff-inspector/diff-model';
import { api } from '../../lib/api';
import type { CanvasChangedFile, CanvasTurnChanges } from '../../lib/api/canvas-chat-turns';
import {
  invalidateTurnChanges,
  loadTurnChanges,
  subscribeTurnChanges,
} from '../../components/agent-stream/turn-changes-cache';
import {
  buildHunkPatch,
  findDiffFile,
  parseUnifiedDiff,
  type GitDiffFile,
  type GitDiffHunk,
} from '../overview/git/git-hunks';

export interface TurnReviewDialogProps {
  readonly open: boolean;
  readonly sessionId: string;
  readonly userMessageId: string;
  readonly repoPath: string;
  readonly onClose: () => void;
}

interface ReviewFileRow {
  readonly file: CanvasChangedFile;
  readonly diff: GitDiffFile | undefined;
}

const HUNK_CHANGED_MESSAGE = 'Hunk changed since this turn — undo the file instead';

type ReviewLoadState = 'idle' | 'loading' | 'ready';

interface ReviewLoadContext {
  readonly sessionId: string;
  readonly userMessageId: string;
  readonly changes: CanvasTurnChanges | null;
}

type ReviewLoadEvent =
  | { readonly type: 'LOAD'; readonly sessionId: string; readonly userMessageId: string }
  | { readonly type: 'CLEAR' }
  | { readonly type: '$OK'; readonly changes: CanvasTurnChanges }
  | { readonly type: '$ERR' };

function createReviewLoadMachine() {
  const loadRule = {
    target: 'loading' as const,
    reenter: true,
    reduce: (
      snap: MachineSnapshot<ReviewLoadState, ReviewLoadContext>,
      ev: Extract<ReviewLoadEvent, { readonly type: 'LOAD' }>,
    ) => ({
      context: {
        ...snap.context,
        sessionId: ev.sessionId,
        userMessageId: ev.userMessageId,
      },
      effects: [
        invokeTask<ReviewLoadContext, ReviewLoadEvent, CanvasTurnChanges>({
          id: 'turn-review-dialog:read',
          cancelPrevious: true,
          run: (ctx) => loadTurnChanges(ctx.sessionId, ctx.userMessageId),
          onOk: (changes) => ({ type: '$OK', changes }),
          onErr: () => ({ type: '$ERR' }),
        }),
      ],
    }),
  };

  const okRule = {
    target: 'ready' as const,
    reduce: (
      snap: MachineSnapshot<ReviewLoadState, ReviewLoadContext>,
      ev: Extract<ReviewLoadEvent, { readonly type: '$OK' }>,
    ) => ({ context: { ...snap.context, changes: ev.changes } }),
  };

  return createDecisionMachine<ReviewLoadState, ReviewLoadContext, ReviewLoadEvent>({
    id: 'turn-review-dialog:load',
    initial: 'idle',
    initialContext: () => ({ sessionId: '', userMessageId: '', changes: null }),
    states: {
      idle: { on: { LOAD: loadRule } },
      loading: { on: { LOAD: loadRule, $OK: okRule, $ERR: { target: 'ready' } } },
      ready: { on: { LOAD: loadRule } },
    },
    onAny: {
      CLEAR: {
        target: 'idle',
        reenter: true,
        reduce: () => ({
          context: { sessionId: '', userMessageId: '', changes: null },
        }),
      },
    },
  });
}

/** Diff line tone: additions green, deletions red, context muted. */
function diffLineClass(line: string): string {
  if (line.startsWith('+')) {
    return 'text-success';
  }
  if (line.startsWith('-')) {
    return 'text-danger';
  }
  return 'text-muted';
}

function statusLabel(status: string): string {
  if (status === 'A') {
    return 'added';
  }
  if (status === 'D') {
    return 'deleted';
  }
  if (status === 'R') {
    return 'renamed';
  }
  return 'modified';
}

/**
 * One finished turn's diff, reviewed file by file: keep a file, undo a file, or reverse-apply
 * a single hunk. The diff is relative to the current working tree, so a hunk that moved since
 * the turn cannot be reverse-applied and asks for a whole-file undo instead.
 */
export function TurnReviewDialog(props: TurnReviewDialogProps): JSX.Element {
  const machine = createReviewLoadMachine();
  const [kept, setKept] = createSignal<ReadonlySet<string>>(new Set());
  const [busyPath, setBusyPath] = createSignal<string | null>(null);
  const [view, setView] = createSignal<'hunks' | 'rich'>('hunks');

  const changes = (): CanvasTurnChanges | null => machine.context().changes;

  const load = (): void => {
    if (props.sessionId === '' || props.userMessageId === '') {
      machine.send({ type: 'CLEAR' });
      return;
    }
    machine.send({
      type: 'LOAD',
      sessionId: props.sessionId,
      userMessageId: props.userMessageId,
    });
  };

  createEffect(
    on(
      () => [props.open, props.sessionId, props.userMessageId] as const,
      ([open, sessionId, userMessageId]) => {
        setKept(new Set<string>());
        machine.send({ type: 'CLEAR' });
        if (!open || sessionId === '' || userMessageId === '') {
          return;
        }
        // Opening the review always reads the turn afresh: the memo can predate the last undo.
        invalidateTurnChanges(sessionId, userMessageId);
        // An undo made elsewhere (the changes card, a rewind) has to reach this dialog too.
        onCleanup(subscribeTurnChanges(sessionId, userMessageId, load));
        load();
      },
    ),
  );

  const rows = (): readonly ReviewFileRow[] => {
    const parsed = parseUnifiedDiff(changes()?.diff ?? '');
    return (changes()?.files ?? []).map((file) => ({
      file,
      diff: findDiffFile(parsed, file.path),
    }));
  };

  const richDocs = createMemo(() => {
    const raw = changes()?.diff ?? '';
    if (raw.trim() === '') {
      return [];
    }
    try {
      const stats = (changes()?.files ?? []).map((file) => ({
        path: file.path,
        old_path: undefined,
        status: file.status,
        additions: file.adds,
        deletions: file.dels,
        staged: false,
        binary: false,
      }));
      return parseDiffDocuments(raw, stats);
    } catch {
      return [];
    }
  });

  const isKept = (path: string): boolean => kept().has(path);

  const toggleKeep = (path: string): void => {
    const next = new Set(kept());
    if (next.has(path)) {
      next.delete(path);
    } else {
      next.add(path);
    }
    setKept(next);
  };

  const undoFile = async (path: string): Promise<void> => {
    setBusyPath(path);
    const res = await api.canvasChatUndoTurn(props.sessionId, props.userMessageId, [path]);
    // An undo can move files of later turns too: drop every turn of this session.
    invalidateTurnChanges(props.sessionId);
    setBusyPath(null);
    if (!res.isOk()) {
      toast.error('Undo failed', { description: `${path} could not be rolled back.` });
    }
  };

  /** The turn's own checkpoint repo, falling back to the pane's repo when the turn has none. */
  const applyRepo = (): string => {
    const root = (changes()?.repo_root ?? '').trim();
    return root !== '' ? root : props.repoPath;
  };

  const rejectHunk = async (file: GitDiffFile, hunk: GitDiffHunk): Promise<void> => {
    setBusyPath(file.path);
    const res = await api.gitApplyPatch(applyRepo(), buildHunkPatch(file, hunk), false, true);
    setBusyPath(null);
    if (!res.isOk()) {
      toast.error(HUNK_CHANGED_MESSAGE);
      return;
    }
    // A rejected hunk is a working-tree change like an undo: the whole session may have moved.
    invalidateTurnChanges(props.sessionId);
  };

  return (
    <Dialog
      open={props.open}
      onOpenChange={(open) => {
        if (!open) {
          props.onClose();
        }
      }}
    >
      <DialogContent size="lg" height="h-[min(42rem,88vh)]">
        <DialogHeader
          icon={<span class="i-mdi-file-compare size-5 shrink-0 text-accent" aria-hidden="true" />}
        >
          <DialogTitle>Changes in this turn</DialogTitle>
        </DialogHeader>
        <DialogBody class="flex flex-col gap-2">
          <Show when={rows().length > 0}>
            <div class={cn('flex items-center gap-1.5')}>
              <Button
                variant={view() === 'hunks' ? 'secondary' : 'ghost'}
                size="sm"
                onClick={() => setView('hunks')}
              >
                Hunk actions
              </Button>
              <Button
                variant={view() === 'rich' ? 'secondary' : 'ghost'}
                size="sm"
                onClick={() => setView('rich')}
              >
                Rich diff
              </Button>
            </div>
          </Show>
          <Show
            when={rows().length > 0}
            fallback={<p class="text-body text-muted">This turn has no recorded changes left.</p>}
          >
            <For each={rows()}>
              {(row) => (
                <section
                  class="flex flex-col rounded-card border border-line bg-panel/40"
                  data-testid="review-file"
                >
                  <div class="flex flex-wrap items-center gap-2 px-2.5 py-1.5 text-meta">
                    <span class="truncate font-mono text-fg" title={row.file.path}>
                      {row.file.path}
                    </span>
                    <span class="text-muted">{statusLabel(row.file.status)}</span>
                    <span class="font-mono tabular-nums text-success">{`+${row.file.adds}`}</span>
                    <span class="font-mono tabular-nums text-danger">{`−${row.file.dels}`}</span>
                    <div class="ml-auto flex items-center gap-1.5">
                      <Button variant="ghost" size="sm" onClick={() => toggleKeep(row.file.path)}>
                        Keep
                      </Button>
                      <Button
                        variant="ghost"
                        size="sm"
                        disabled={busyPath() === row.file.path}
                        onClick={() => {
                          void undoFile(row.file.path);
                        }}
                      >
                        Undo file
                      </Button>
                    </div>
                  </div>
                  <Show when={view() === 'rich'}>
                    <Show when={richDocs().find((doc) => doc.path === row.file.path)}>
                      {(doc) => (
                        <div class={cn('border-t border-line px-2.5 py-2')}>
                          <PierreFileDiff
                            doc={doc()}
                            mode="unified"
                            wrap={false}
                            lineDiffType="word-alt"
                          />
                        </div>
                      )}
                    </Show>
                  </Show>
                  <Show
                    when={!isKept(row.file.path) && row.diff !== undefined ? row.diff : undefined}
                  >
                    {(diff) => (
                      <div class="flex flex-col gap-2 border-t border-line px-2.5 py-2">
                        <For each={diff().hunks}>
                          {(hunk) => (
                            <div class="flex flex-col gap-1" data-testid="review-hunk">
                              <div class="flex items-center gap-2">
                                <span class="truncate font-mono text-code text-muted">
                                  {hunk.header}
                                </span>
                                <Button
                                  variant="ghost"
                                  size="sm"
                                  class="ml-auto"
                                  disabled={busyPath() === diff().path}
                                  onClick={() => {
                                    void rejectHunk(diff(), hunk);
                                  }}
                                >
                                  Reject hunk
                                </Button>
                              </div>
                              <pre class="overflow-x-auto rounded-control bg-base/60 px-2 py-1 font-mono text-code leading-relaxed">
                                <For each={hunk.lines}>
                                  {(line) => <div class={diffLineClass(line)}>{line}</div>}
                                </For>
                              </pre>
                            </div>
                          )}
                        </For>
                      </div>
                    )}
                  </Show>
                </section>
              )}
            </For>
          </Show>
        </DialogBody>
        <DialogFooter>
          <Button variant="ghost" size="sm" onClick={() => props.onClose()}>
            Done
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}
