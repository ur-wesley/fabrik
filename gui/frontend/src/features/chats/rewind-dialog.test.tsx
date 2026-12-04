import { afterEach, describe, expect, it } from 'bun:test';
import { render } from 'solid-js/web';
import { RewindDialog, type RewindDialogProps } from './rewind-dialog';

const activeDisposers: (() => void)[] = [];

afterEach(() => {
  for (const dispose of activeDisposers.splice(0)) {
    dispose();
  }
});

interface ConfirmCall {
  readonly text: string;
  readonly restoreFiles: boolean;
}

function mountDialog(overrides: Partial<RewindDialogProps>): {
  readonly host: HTMLElement;
  readonly confirms: readonly ConfirmCall[];
  readonly closes: () => number;
} {
  const confirms: ConfirmCall[] = [];
  let closeCount = 0;
  const props: RewindDialogProps = {
    open: true,
    mode: 'edit',
    initialText: 'old prompt',
    hasCheckpoint: true,
    checking: false,
    onConfirm: (text, restoreFiles) => {
      confirms.push({ text, restoreFiles });
    },
    onClose: () => {
      closeCount += 1;
    },
    ...overrides,
  };
  const host = document.createElement('div');
  document.body.appendChild(host);
  const dispose = render(() => <RewindDialog {...props} />, host);
  activeDisposers.push(() => {
    dispose();
    host.remove();
  });
  return { host, confirms, closes: () => closeCount };
}

function typeInto(field: HTMLTextAreaElement, text: string): void {
  field.value = text;
  field.dispatchEvent(new Event('input', { bubbles: true }));
}

function confirmButton(): HTMLButtonElement | null {
  return document.body.querySelector<HTMLButtonElement>('[data-testid="rewind-confirm"]');
}

describe('RewindDialog', () => {
  it('hides the restore-files option when the turn has no checkpoint', () => {
    mountDialog({ hasCheckpoint: false });
    expect(document.body.querySelector('[data-testid="rewind-restore-files"]')).toBeNull();
  });

  it('shows the restore-files option, checked, when the turn has a checkpoint', () => {
    mountDialog({ hasCheckpoint: true });
    const box = document.body.querySelector<HTMLInputElement>(
      '[data-testid="rewind-restore-files"] input[type="checkbox"]',
    );
    expect(box).not.toBeNull();
    expect(box?.checked).toBe(true);
  });

  it('passes the edited text and the restore choice on confirm', () => {
    const { confirms } = mountDialog({ mode: 'edit', initialText: 'old prompt' });
    const field = document.body.querySelector<HTMLTextAreaElement>('[data-testid="rewind-text"]');
    expect(field).not.toBeNull();
    if (field === null) {
      return;
    }
    typeInto(field, 'new prompt');
    confirmButton()?.click();
    expect(confirms).toEqual([{ text: 'new prompt', restoreFiles: true }]);
  });

  it('never asks to restore files when the turn has no checkpoint', () => {
    const { confirms } = mountDialog({
      mode: 'rewind',
      initialText: 'earlier prompt',
      hasCheckpoint: false,
    });
    confirmButton()?.click();
    expect(confirms).toEqual([{ text: 'earlier prompt', restoreFiles: false }]);
  });

  it('holds the confirm until the checkpoint probe settles', () => {
    const { confirms } = mountDialog({ checking: true, hasCheckpoint: true });
    const button = confirmButton();
    expect(button?.disabled).toBe(true);
    expect(button?.textContent).toContain('Checking');
    button?.click();
    expect(confirms).toEqual([]);
  });

  it('offers the confirm again once the probe settled', () => {
    const { confirms } = mountDialog({ checking: false, mode: 'rewind', hasCheckpoint: true });
    const button = confirmButton();
    expect(button?.disabled).toBe(false);
    button?.click();
    expect(confirms).toEqual([{ text: 'old prompt', restoreFiles: true }]);
  });

  it('says the restore covers this and later turns', () => {
    mountDialog({ hasCheckpoint: true });
    expect(document.body.textContent).toContain(
      'Also restore the files this and later turns changed',
    );
  });

  it('previews the message read-only outside edit mode', () => {
    const { confirms } = mountDialog({ mode: 'retry', initialText: 'retry this prompt' });
    expect(document.body.querySelector('[data-testid="rewind-text"]')).toBeNull();
    expect(document.body.textContent).toContain('retry this prompt');
    confirmButton()?.click();
    expect(confirms).toEqual([{ text: 'retry this prompt', restoreFiles: true }]);
  });
});
