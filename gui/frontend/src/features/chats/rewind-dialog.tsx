import {
  createEffect,
  createMemo,
  createSignal,
  For,
  Show,
  splitProps,
  untrack,
  type JSX,
} from 'solid-js';
import { Button } from '../../components/ui/button';
import { Badge } from '../../components/ui/badge';
import { cn } from '../../lib/utils';
import { Checkbox } from '../../components/ui/checkbox';
import { SegmentedControl } from '../../components/ui/segmented-control';
import {
  Dialog,
  DialogBody,
  DialogContent,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '../../components/ui/dialog';
import { Textarea } from '../../components/ui/textarea';
import { diffStatusTone, toneBadgeVariant } from '../../lib/status-tone';
import type { CanvasChangedFile } from '../../lib/api/canvas-chat-turns';
import type { RewindScope } from './chat-rewind-actions';

/** What confirming the dialog does after the rewind: rewrite, refill the composer, or ask again. */
export type RewindMode = 'edit' | 'rewind' | 'retry';

export interface RewindDialogProps {
  readonly open: boolean;
  readonly mode: RewindMode;
  /** Edit: the editable starting text. Rewind/retry: the read-only preview. */
  readonly initialText: string;
  /** Shows the file restore choice; false when the turn left no checkpoint. */
  readonly hasCheckpoint: boolean;
  /** The checkpoint probe is still in flight: confirm would silently skip the file restore. */
  readonly checking: boolean;
  /** How many user turns the rewind would drop. */
  readonly droppedTurns?: number;
  /** Files a restore would touch, from the rewind dry-run preview. */
  readonly files?: readonly CanvasChangedFile[];
  readonly onConfirm: (text: string, scope: RewindScope) => void;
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

function defaultScope(files: readonly CanvasChangedFile[], hasCheckpoint: boolean): RewindScope {
  return files.length > 0 || hasCheckpoint ? 'both' : 'chat';
}

/**
 * Confirm step for editing, rewinding to, or retrying an earlier user turn. Files restored
 * from the turn's checkpoint are opt-out, and only offered when the turn has one.
 */
export function RewindDialog(props: RewindDialogProps): JSX.Element {
  const [local] = splitProps(props, [
    'open',
    'mode',
    'initialText',
    'hasCheckpoint',
    'checking',
    'droppedTurns',
    'files',
    'onConfirm',
    'onClose',
  ]);
  const files = (): readonly CanvasChangedFile[] => local.files ?? [];
  const droppedTurns = (): number => local.droppedTurns ?? 1;
  const offersRestore = createMemo((): boolean => files().length > 0 || local.hasCheckpoint);

  const [text, setText] = createSignal(local.initialText);
  const [scope, setScope] = createSignal<RewindScope>(
    untrack(() => defaultScope(files(), local.hasCheckpoint)),
  );

  createEffect(() => {
    // Opening for another message must not keep the previous edit or file choice.
    if (local.open) {
      setText(local.initialText);
      setScope(defaultScope(files(), local.hasCheckpoint));
    }
  });

  createEffect(() => {
    // Once the probe settles, default to restoring when there is something to restore.
    if (local.open && !local.checking) {
      setScope(defaultScope(files(), local.hasCheckpoint));
      if (local.mode !== 'edit' && text() === '' && local.initialText !== '') {
        setText(local.initialText);
      }
    }
  });

  const confirmedText = (): string => (local.mode === 'edit' ? text() : local.initialText);
  const showScopeControl = createMemo((): boolean => local.mode === 'rewind' && offersRestore());
  const showRestoreCheck = createMemo((): boolean => local.mode !== 'rewind' && offersRestore());
  const showFilesPreview = (): boolean => scope() !== 'chat' && files().length > 0;
  const turnHint = (): string | null => {
    if (droppedTurns() > 1 && scope() !== 'files') {
      return `Removes ${droppedTurns()} turns from chat`;
    }
    return null;
  };
  const restoreLabel = (): string =>
    files().length > 0
      ? `Also restore ${files().length} ${files().length === 1 ? 'file' : 'files'} changed by this and later turns`
      : 'Also restore the files this and later turns changed';
  const confirmLabel = (): string =>
    local.mode === 'rewind' && scope() === 'files' ? 'Restore files' : MODE_CONFIRM[local.mode];

  return (
    <Dialog
      open={local.open}
      onOpenChange={(open) => {
        if (!open) {
          local.onClose();
        }
      }}
    >
      <DialogContent size="md">
        <DialogHeader
          icon={
            <span
              class={cn(MODE_ICON[local.mode], 'size-5 shrink-0 text-accent')}
              aria-hidden="true"
            />
          }
        >
          <DialogTitle>{MODE_TITLE[local.mode]}</DialogTitle>
        </DialogHeader>
        <DialogBody class="flex flex-col gap-2">
          <p class="text-meta text-muted">{MODE_HINT[local.mode]}</p>
          <Show when={turnHint() !== null}>
            <p class="text-meta text-muted">{turnHint()}</p>
          </Show>
          <Show
            when={local.mode === 'edit'}
            fallback={
              <pre
                data-testid="rewind-preview"
                class="max-h-48 overflow-auto rounded-card border border-line bg-panel/40 p-2 text-code whitespace-pre-wrap text-fg"
              >
                {local.initialText}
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
          <Show when={showScopeControl()}>
            <SegmentedControl
              data-testid="rewind-scope"
              fullWidth
              size="sm"
              aria-label="Rewind scope"
              value={scope()}
              onChange={(next) => {
                if (next === 'chat' || next === 'files' || next === 'both') {
                  setScope(next);
                }
              }}
              options={[
                { value: 'both', label: 'Code & chat' },
                { value: 'chat', label: 'Chat only' },
                {
                  value: 'files',
                  label: 'Code only',
                  disabled: !local.hasCheckpoint && files().length === 0,
                },
              ]}
            />
          </Show>
          <Show when={showRestoreCheck()}>
            <div data-testid="rewind-restore-files" class="pt-0.5">
              <Checkbox
                checked={scope() === 'both'}
                onChange={(checked) => setScope(checked ? 'both' : 'chat')}
                label={restoreLabel()}
              />
            </div>
          </Show>
          <Show when={showFilesPreview()}>
            <div
              data-testid="rewind-files-preview"
              class="max-h-36 overflow-y-auto rounded-card border border-line bg-panel/40 p-1.5"
            >
              <For each={files()}>
                {(file) => (
                  <div class="flex items-center gap-1.5 px-1 py-0.5">
                    <Badge variant={toneBadgeVariant(diffStatusTone(file.status))}>
                      {file.status.slice(0, 1).toUpperCase()}
                    </Badge>
                    <span class="min-w-0 flex-1 truncate font-mono text-code text-fg">
                      {file.path}
                    </span>
                    <span class="shrink-0 tabular-nums text-code text-success">+{file.adds}</span>
                    <span class="shrink-0 tabular-nums text-code text-danger">−{file.dels}</span>
                  </div>
                )}
              </For>
            </div>
          </Show>
          <Show when={!local.checking && files().length === 0 && local.hasCheckpoint}>
            <p class="text-meta text-muted">No file changes left on disk to revert.</p>
          </Show>
        </DialogBody>
        <DialogFooter>
          <Button variant="ghost" size="sm" onClick={() => local.onClose()}>
            Cancel
          </Button>
          <Button
            data-testid="rewind-confirm"
            variant="primary"
            size="sm"
            disabled={local.checking}
            onClick={() => local.onConfirm(confirmedText(), scope())}
          >
            {local.checking ? 'Checking…' : confirmLabel()}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}
