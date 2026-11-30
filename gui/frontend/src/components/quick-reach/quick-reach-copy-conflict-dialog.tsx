import { For, Show, splitProps, type JSX } from 'solid-js';
import type { PendingCopyConflict } from '../../stores/quick-reach-store';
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

export interface QuickReachCopyConflictDialogProps {
  readonly conflict: PendingCopyConflict | null;
  readonly onResolve: (decision: 'rename' | 'overwrite' | 'skip' | 'cancel') => void;
}

export function QuickReachCopyConflictDialog(
  props: QuickReachCopyConflictDialogProps,
): JSX.Element {
  const [local] = splitProps(props, ['conflict', 'onResolve']);

  return (
    <Dialog
      open={local.conflict !== null}
      onOpenChange={(open) => {
        if (!open) {
          local.onResolve('cancel');
        }
      }}
    >
      <DialogContent class="max-w-md">
        <DialogHeader>
          <DialogTitle>
            File already exists in {local.conflict?.targetLabel ?? 'folder'}
          </DialogTitle>
          <DialogDescription>
            Choose how to handle existing item
            {(local.conflict?.conflicts.length ?? 0) === 1 ? '' : 's'} in{' '}
            <span class="font-mono text-fg">{local.conflict?.targetDir}</span>.
          </DialogDescription>
        </DialogHeader>

        <DialogBody class="flex flex-col gap-2">
          <Show when={(local.conflict?.conflicts.length ?? 0) > 0}>
            <ul class="flex max-h-36 flex-col gap-1 overflow-y-auto rounded-control border border-line bg-sunken px-2.5 py-2 font-mono text-code text-fg">
              <For each={local.conflict?.conflicts ?? []}>
                {(name) => <li class="truncate">{name}</li>}
              </For>
            </ul>
          </Show>
        </DialogBody>

        <DialogFooter class="flex-wrap justify-end gap-2">
          <Button variant="ghost" size="sm" onClick={() => local.onResolve('cancel')}>
            Cancel
          </Button>
          <Button variant="secondary" size="sm" onClick={() => local.onResolve('skip')}>
            Skip Existing
          </Button>
          <Button variant="danger" size="sm" onClick={() => local.onResolve('overwrite')}>
            Overwrite
          </Button>
          <Button variant="primary" size="sm" onClick={() => local.onResolve('rename')}>
            Keep Both
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}
