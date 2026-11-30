import { describe, expect, test } from 'bun:test';
import { createSignal } from 'solid-js';
import { render } from 'solid-js/web';
import {
  Dialog,
  DialogBody,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from './index';

function Harness(props: { readonly onOpenChange?: (open: boolean) => void }) {
  const [open, setOpen] = createSignal(true);
  return (
    <Dialog
      open={open()}
      onOpenChange={(next) => {
        props.onOpenChange?.(next);
        setOpen(next);
      }}
    >
      <DialogContent size="sm">
        <DialogHeader closeLabel="Close test dialog">
          <DialogTitle>Test dialog</DialogTitle>
          <DialogDescription>Helpful context</DialogDescription>
        </DialogHeader>
        <DialogBody>
          <p>Body text</p>
        </DialogBody>
        <DialogFooter>
          <button type="button">Done</button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}

const tick = (): Promise<void> => new Promise((resolve) => setTimeout(resolve, 0));

// Kobalte reports role="dialog" or "alertdialog" depending on the run, so accept both.
// Scan attributes directly rather than selector-matching the portal.
function findDialog(): Element | null {
  return (
    Array.from(document.body.querySelectorAll('*')).find((el) =>
      ['dialog', 'alertdialog'].includes(el.getAttribute('role') ?? ''),
    ) ?? null
  );
}

function findByLabel(label: string): HTMLButtonElement | null {
  return (
    Array.from(document.body.querySelectorAll('button')).find(
      (el) => el.getAttribute('aria-label') === label,
    ) ?? null
  );
}

describe('Dialog primitive', () => {
  test('renders content, title, description, body and footer in a portal', () => {
    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(() => <Harness />, host);
    try {
      const dialog = findDialog();
      expect(dialog).not.toBeNull();
      expect(dialog?.querySelector('h2')?.textContent).toBe('Test dialog');
      expect(dialog?.textContent).toContain('Helpful context');
      expect(dialog?.textContent).toContain('Body text');
      expect(dialog?.textContent).toContain('Done');
      expect(dialog?.className).toContain('surface-dialog');
      expect(dialog?.className).toContain('rounded-dialog');
    } finally {
      dispose();
      host.remove();
    }
  });

  test('close button dismisses the dialog', async () => {
    const host = document.createElement('div');
    document.body.appendChild(host);
    const calls: boolean[] = [];
    const dispose = render(() => <Harness onOpenChange={(open) => calls.push(open)} />, host);
    try {
      const close = findByLabel('Close test dialog');
      expect(close).not.toBeNull();
      close?.click();
      await tick();
      expect(calls).toEqual([false]);
      // Kobalte keeps the panel mounted for its exit transition, marked data-closed.
      const dialog = findDialog();
      expect(dialog === null || dialog.hasAttribute('data-closed')).toBe(true);
    } finally {
      dispose();
      host.remove();
    }
  });

  test('Escape key closes the dialog', async () => {
    const host = document.createElement('div');
    document.body.appendChild(host);
    const calls: boolean[] = [];
    const dispose = render(() => <Harness onOpenChange={(open) => calls.push(open)} />, host);
    try {
      const dialog = findDialog();
      expect(dialog).not.toBeNull();
      dialog?.dispatchEvent(new window.KeyboardEvent('keydown', { key: 'Escape', bubbles: true }));
      await tick();
      expect(calls).toEqual([false]);
    } finally {
      dispose();
      host.remove();
    }
  });
});
