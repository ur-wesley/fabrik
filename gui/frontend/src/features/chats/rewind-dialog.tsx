import { createEffect, createSignal, Show, type JSX } from 'solid-js';
import { Button } from '../../components/ui/button';
import { cn } from '../../lib/utils';
import { Checkbox } from '../../components/ui/checkbox';
import {
  Dialog,
  DialogBody,
  DialogContent,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '../../components/ui/dialog';
import { Textarea } from '../../components/ui/textarea';

/** What confirming the dialog does after the rewind: rewrite, refill the composer, or ask again. */
export type RewindMode = 'edit' | 'rewind' | 'retry';

export interface RewindDialogProps {
  readonly open: boolean;
  readonly mode: RewindMode;
  /** Edit: the editable starting text. Rewind/retry: the read-only preview. */
  readonly initialText: string;
  /** Shows "Also restore files" (default checked); false when the turn left no checkpoint. */
  readonly hasCheckpoint: boolean;
  /** The checkpoint probe is still in flight: confirm would silently skip the file restore. */
  readonly checking: boolean;
  readonly onConfirm: (text: string, restoreFiles: boolean) => void;
  readonly onClose: () => void;
}

const MODE_TITLE: Readonly<Record<RewindMode, string>> = {
  edit: 'Edit message',
  rewind: 'Rewind to here',
  retry: 'Retry this turn',
};

const MODE_ICON: Readonly<Record<RewindMode, string>> = {
  edit: 'i-mdi-pencil-outline',
  rewind: 'i-mdi-history',
  retry: 'i-mdi-refresh',
};

const MODE_CONFIRM: Readonly<Record<RewindMode, string>> = {
  edit: 'Send edited message',
  rewind: 'Rewind',
  retry: 'Retry',
};

const MODE_HINT: Readonly<Record<RewindMode, string>> = {
  edit: 'Replaces this message and everything after it, then sends your edit.',
  rewind: 'Replaces this message and everything after it; the text goes back to the composer.',
  retry: 'Replaces this message and everything after it, then asks the same thing again.',
};

/**
 * Confirm step for editing, rewinding to, or retrying an earlier user turn. Files restored
 * from the turn's checkpoint are opt-out, and only offered when the turn has one.
 */
export function RewindDialog(props: RewindDialogProps): JSX.Element {
  const [text, setText] = createSignal(props.initialText);
  const [restoreFiles, setRestoreFiles] = createSignal(true);

  createEffect(() => {
    // Opening for another message must not keep the previous edit or file choice.
    if (props.open) {
      setText(props.initialText);
      setRestoreFiles(true);
    }
  });

  const confirmedText = (): string => (props.mode === 'edit' ? text() : props.initialText);

  return (
    <Dialog
      open={props.open}
      onOpenChange={(open) => {
        if (!open) {
          props.onClose();
        }
      }}
    >
      <DialogContent size="md">
        <DialogHeader
          icon={
            <span
              class={cn(MODE_ICON[props.mode], 'size-5 shrink-0 text-accent')}
              aria-hidden="true"
            />
          }
        >
          <DialogTitle>{MODE_TITLE[props.mode]}</DialogTitle>
        </DialogHeader>
        <DialogBody class="flex flex-col gap-2">
          <p class="text-meta text-muted">{MODE_HINT[props.mode]}</p>
          <Show
            when={props.mode === 'edit'}
            fallback={
              <pre
                data-testid="rewind-preview"
                class="max-h-48 overflow-auto rounded-card border border-line bg-panel/40 p-2 text-code whitespace-pre-wrap text-fg"
              >
                {props.initialText}
              </pre>
            }
          >
            <Textarea
              data-testid="rewind-text"
              rows={5}
              value={text()}
              onInput={(event) => setText(event.currentTarget.value)}
            />
          </Show>
          <Show when={props.hasCheckpoint}>
            <div data-testid="rewind-restore-files" class="pt-0.5">
              <Checkbox
                checked={restoreFiles()}
                onChange={(checked) => setRestoreFiles(checked)}
                label="Also restore the files this and later turns changed"
              />
            </div>
          </Show>
        </DialogBody>
        <DialogFooter>
          <Button variant="ghost" size="sm" onClick={() => props.onClose()}>
            Cancel
          </Button>
          <Button
            data-testid="rewind-confirm"
            variant="primary"
            size="sm"
            disabled={props.checking}
            onClick={() => props.onConfirm(confirmedText(), restoreFiles() && props.hasCheckpoint)}
          >
            {props.checking ? 'Checking…' : MODE_CONFIRM[props.mode]}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}
