import { createEffect, createSignal, For, on, onCleanup, Show, type JSX } from 'solid-js';
import { toast } from 'solid-sonner';
import {
  createDecisionMachine,
  invokeTask,
  type MachineSnapshot,
} from '../../lib/decision-machine';
import { cn } from '../../lib/utils';
import { Button } from '../ui/button';
import { CollapsibleContent, CollapsibleRoot, CollapsibleTrigger } from '../ui/collapsible';
import {
  Dialog,
  DialogBody,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '../ui/dialog';
import { api } from '../../lib/api';
import type { CanvasChangedFile, CanvasTurnChanges } from '../../lib/api/canvas-chat-turns';
import { invalidateTurnChanges, loadTurnChanges, subscribeTurnChanges } from './turn-changes-cache';

export interface TurnChangesCardProps {
  readonly sessionId: string;
  readonly userMessageId: string;
  readonly onReview: (userMessageId: string) => void;
  readonly onVerify?: (userMessageId: string) => void;
}

/** `+3 −1` for the whole turn. */
function diffTotals(files: readonly CanvasChangedFile[]): { adds: number; dels: number } {
  let adds = 0;
  let dels = 0;
  for (const file of files) {
    adds += file.adds;
    dels += file.dels;
  }
  return { adds, dels };
}

function filesChangedLabel(count: number): string {
  return `${count} file${count === 1 ? '' : 's'} changed`;
}

type CardLoadState = 'idle' | 'loading' | 'ready';

interface CardLoadContext {
  readonly sessionId: string;
  readonly userMessageId: string;
  readonly changes: CanvasTurnChanges | null;
}

type CardLoadEvent =
  | { readonly type: 'LOAD'; readonly sessionId: string; readonly userMessageId: string }
  | { readonly type: 'CLEAR' }
  | { readonly type: '$OK'; readonly changes: CanvasTurnChanges }
  | { readonly type: '$ERR' };

function createCardLoadMachine() {
  const loadRule = {
    target: 'loading' as const,
    reenter: true,
    reduce: (
      snap: MachineSnapshot<CardLoadState, CardLoadContext>,
      ev: Extract<CardLoadEvent, { readonly type: 'LOAD' }>,
    ) => ({
      context: {
        ...snap.context,
        sessionId: ev.sessionId,
        userMessageId: ev.userMessageId,
      },
      effects: [
        invokeTask<CardLoadContext, CardLoadEvent, CanvasTurnChanges>({
          id: 'turn-changes-card:read',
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
      snap: MachineSnapshot<CardLoadState, CardLoadContext>,
      ev: Extract<CardLoadEvent, { readonly type: '$OK' }>,
    ) => ({ context: { ...snap.context, changes: ev.changes } }),
  };

  return createDecisionMachine<CardLoadState, CardLoadContext, CardLoadEvent>({
    id: 'turn-changes-card:load',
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

/**
 * What one finished turn changed in the working tree, with Review and Undo turn.
 * Renders nothing when the turn has no checkpoint or nothing of it is left on disk.
 */
export function TurnChangesCard(props: TurnChangesCardProps): JSX.Element {
  const machine = createCardLoadMachine();
  const [confirmOpen, setConfirmOpen] = createSignal(false);
  const [busy, setBusy] = createSignal(false);

  const changes = (): CanvasTurnChanges | null => machine.context().changes;
  const files = (): readonly CanvasChangedFile[] => changes()?.files ?? [];
  const visible = (): boolean => changes()?.available === true && files().length > 0;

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
      () => [props.sessionId, props.userMessageId] as const,
      ([sessionId, userMessageId]) => {
        setConfirmOpen(false);
        machine.send({ type: 'CLEAR' });
        if (sessionId === '' || userMessageId === '') {
          return;
        }
        // An undo made in the review dialog has to reach this card too.
        onCleanup(subscribeTurnChanges(sessionId, userMessageId, load));
        load();
      },
    ),
  );

  const undoWholeTurn = async (): Promise<void> => {
    setBusy(true);
    const res = await api.canvasChatUndoTurn(props.sessionId, props.userMessageId, []);
    // An undo can move files of later turns too: drop every turn of this session.
    invalidateTurnChanges(props.sessionId);
    setBusy(false);
    setConfirmOpen(false);
    if (!res.isOk()) {
      toast.error('Undo failed', { description: 'The turn could not be rolled back.' });
    }
  };

  return (
    <Show when={visible()}>
      <div
        class="mt-2 flex flex-col gap-1.5 rounded-card border border-line bg-panel/40 px-3 py-2"
        data-testid="turn-changes-card"
      >
        <div class="flex flex-wrap items-center gap-2 text-meta">
          <span
            class="i-mdi-file-document-multiple-outline size-4 shrink-0 text-muted"
            aria-hidden="true"
          />
          <span class="font-medium text-fg">{filesChangedLabel(files().length)}</span>
          <span class="font-mono tabular-nums text-success">{`+${diffTotals(files()).adds}`}</span>
          <span class="font-mono tabular-nums text-danger">{`−${diffTotals(files()).dels}`}</span>
          <div class="ml-auto flex items-center gap-1.5">
            <Show when={props.onVerify !== undefined}>
              <Button
                variant="ghost"
                size="sm"
                aria-label="Verify turn"
                onClick={() => props.onVerify?.(props.userMessageId)}
              >
                <span class="i-mdi-check-decagram-outline size-3.5" aria-hidden="true" />
                <span>Verify</span>
              </Button>
            </Show>
            <Button variant="ghost" size="sm" onClick={() => props.onReview(props.userMessageId)}>
              Review changes
            </Button>
            <Button variant="ghost" size="sm" onClick={() => setConfirmOpen(true)}>
              Undo turn
            </Button>
          </div>
        </div>
        <Show
          when={files().length <= 5}
          fallback={
            <CollapsibleRoot>
              <CollapsibleTrigger
                class={cn(
                  'group flex w-full cursor-pointer items-center gap-1.5 rounded-control text-left text-code text-muted outline-none focus-visible:ring-2 focus-visible:ring-accent',
                )}
              >
                <span class={cn('font-medium')}>Show files</span>
                <span
                  class={cn(
                    'i-mdi-chevron-down size-3.5 shrink-0 transition-transform group-data-[expanded]:rotate-180',
                  )}
                  aria-hidden="true"
                />
              </CollapsibleTrigger>
              <CollapsibleContent class={cn('stream-collapsible-content pt-1')}>
                <ul class={cn('flex flex-col gap-1')}>
                  <For each={files()}>
                    {(file) => (
                      <li class={cn('flex items-center gap-2 text-code')}>
                        <Button
                          variant="ghost"
                          size="sm"
                          class={cn('h-auto min-w-0 flex-1 justify-start px-1 py-0.5 font-mono')}
                          onClick={() => props.onReview(props.userMessageId)}
                        >
                          <span class={cn('truncate')} title={file.path}>
                            {file.path}
                          </span>
                        </Button>
                        <span class={cn('shrink-0 tabular-nums text-success')}>+{file.adds}</span>
                        <span class={cn('shrink-0 tabular-nums text-danger')}>−{file.dels}</span>
                      </li>
                    )}
                  </For>
                </ul>
              </CollapsibleContent>
            </CollapsibleRoot>
          }
        >
          <ul class={cn('flex flex-col gap-1')}>
            <For each={files()}>
              {(file) => (
                <li class={cn('flex items-center gap-2 text-code')}>
                  <Button
                    variant="ghost"
                    size="sm"
                    class={cn('h-auto min-w-0 flex-1 justify-start px-1 py-0.5 font-mono')}
                    onClick={() => props.onReview(props.userMessageId)}
                  >
                    <span class={cn('truncate')} title={file.path}>
                      {file.path}
                    </span>
                  </Button>
                  <span class={cn('shrink-0 tabular-nums text-success')}>+{file.adds}</span>
                  <span class={cn('shrink-0 tabular-nums text-danger')}>−{file.dels}</span>
                </li>
              )}
            </For>
          </ul>
        </Show>
      </div>
      <Dialog open={confirmOpen()} onOpenChange={setConfirmOpen}>
        <DialogContent size="sm">
          <DialogHeader
            icon={<span class="i-mdi-undo size-5 shrink-0 text-danger" aria-hidden="true" />}
          >
            <DialogTitle>Undo this turn?</DialogTitle>
          </DialogHeader>
          <DialogBody class="flex flex-col gap-2">
            <DialogDescription>
              These files go back to how they were before the turn:
            </DialogDescription>
            <ul class="flex flex-col gap-1 font-mono text-code text-muted">
              <For each={files()}>
                {(file) => (
                  <li class="truncate" title={file.path}>
                    {file.path}
                  </li>
                )}
              </For>
            </ul>
            <p class="text-body text-muted">Edits you made during this turn are reverted too.</p>
          </DialogBody>
          <DialogFooter>
            <Button variant="ghost" size="sm" onClick={() => setConfirmOpen(false)}>
              Cancel
            </Button>
            <Button
              variant="danger"
              size="sm"
              disabled={busy()}
              onClick={() => {
                void undoWholeTurn();
              }}
              data-testid="turn-undo-confirm"
            >
              Undo turn
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </Show>
  );
}
