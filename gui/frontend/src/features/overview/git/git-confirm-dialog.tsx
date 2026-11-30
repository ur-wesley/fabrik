import { createEffect, createSignal, Show, type JSX } from 'solid-js';
import { Button } from '../../../components/ui/button';
import { Checkbox } from '../../../components/ui/checkbox';
import {
  Dialog,
  DialogBody,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '../../../components/ui/dialog';
import type { GitConfirmRequest } from './use-git-workbench';

export interface GitConfirmDialogProps {
  readonly request: GitConfirmRequest | null;
  readonly onClose: () => void;
}

/** Confirmation for destructive git actions (discard, delete, force push, drop). */
export function GitConfirmDialog(props: GitConfirmDialogProps): JSX.Element {
  const [optionChecked, setOptionChecked] = createSignal(false);

  createEffect(() => {
    if (props.request !== null) {
      setOptionChecked(false);
    }
  });

  const confirm = (): void => {
    const req = props.request;
    props.onClose();
    if (req !== null) {
      void req.run(optionChecked());
    }
  };

  return (
    <Dialog
      open={props.request !== null}
      onOpenChange={(open) => {
        if (!open) {
          props.onClose();
        }
      }}
    >
      <DialogContent size="sm">
        <DialogHeader
          icon={<span class="i-mdi-alert-outline size-5 shrink-0 text-danger" aria-hidden="true" />}
        >
          <DialogTitle>{props.request?.title ?? ''}</DialogTitle>
        </DialogHeader>
        <DialogBody class="flex flex-col gap-3">
          <DialogDescription>{props.request?.description ?? ''}</DialogDescription>
          <Show when={props.request?.option}>
            {(option) => (
              <Checkbox
                checked={optionChecked()}
                onChange={setOptionChecked}
                label={option().label}
                description={option().hint}
              />
            )}
          </Show>
        </DialogBody>
        <DialogFooter>
          <Button variant="ghost" size="sm" onClick={() => props.onClose()}>
            Cancel
          </Button>
          <Button variant="danger" size="sm" onClick={confirm} data-testid="git-confirm">
            {props.request?.confirmLabel ?? 'Confirm'}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}
