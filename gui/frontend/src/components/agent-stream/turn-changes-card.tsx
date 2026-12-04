import { createEffect, createSignal, For, on, onCleanup, Show, type JSX } from 'solid-js';
import { toast } from 'solid-sonner';
import { Button } from '../ui/button';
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

/**
 * What one finished turn changed in the working tree, with Review and Undo turn.
 * Renders nothing when the turn has no checkpoint or nothing of it is left on disk.
 */
export function TurnChangesCard(props: TurnChangesCardProps): JSX.Element {
  const [changes, setChanges] = createSignal<CanvasTurnChanges | null>(null);
  const [confirmOpen, setConfirmOpen] = createSignal(false);
  const [busy, setBusy] = createSignal(false);

  const files = (): readonly CanvasChangedFile[] => changes()?.files ?? [];
  const visible = (): boolean => changes()?.available === true && files().length > 0;

  // Latest load wins: a read that an undo superseded must not overwrite fresher data.
  let loadSeq = 0;
  const load = (): void => {
    const sessionId = props.sessionId;
    const userMessageId = props.userMessageId;
    if (sessionId === '' || userMessageId === '') {
      setChanges(null);
      return;
    }
    const seq = (loadSeq += 1);
    void loadTurnChanges(sessionId, userMessageId).then((res) => {
      if (
        seq !== loadSeq ||
        props.sessionId !== sessionId ||
        props.userMessageId !== userMessageId
      ) {
        return;
      }
      setChanges(res.isOk() ? res.value : null);
    });
  };

  createEffect(
    on(
      () => [props.sessionId, props.userMessageId] as const,
      ([sessionId, userMessageId]) => {
        setConfirmOpen(false);
        setChanges(null);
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
            <Button variant="ghost" size="sm" onClick={() => props.onReview(props.userMessageId)}>
              Review changes
            </Button>
            <Button variant="ghost" size="sm" onClick={() => setConfirmOpen(true)}>
              Undo turn
            </Button>
          </div>
        </div>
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
