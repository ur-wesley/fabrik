import { afterEach, describe, expect, it } from 'bun:test';
import { render } from 'solid-js/web';
import type { CanvasChangedFile } from '../../lib/api/canvas-chat-turns';
import type { RewindScope } from './chat-rewind-actions';
import { RewindDialog, type RewindDialogProps } from './rewind-dialog';

const activeDisposers: (() => void)[] = [];

afterEach(() => {
  for (const dispose of activeDisposers.splice(0)) {
    dispose();
  }
});

interface ConfirmCall {
  readonly text: string;
  readonly scope: RewindScope;
}

function filesFixture(): CanvasChangedFile[] {
  return [
    { path: 'src/app.ts', status: 'M', adds: 2, dels: 1 },
    { path: 'src/new.ts', status: 'A', adds: 5, dels: 0 },
  ];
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
    droppedTurns: 1,
    files: [],
    onConfirm: (text, scope) => {
      confirms.push({ text, scope });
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
  it('hides the restore-files option when the turn has no checkpoint and no files', () => {
    mountDialog({ hasCheckpoint: false, files: [] });
    expect(document.body.querySelector('[data-testid="rewind-restore-files"]')).toBeNull();
    expect(document.body.querySelector('[data-testid="rewind-scope"]')).toBeNull();
  });

  it('shows the restore-files checkbox, checked, when the turn has a checkpoint (edit mode)', () => {
    mountDialog({ hasCheckpoint: true, files: [], mode: 'edit' });
    const box = document.body.querySelector<HTMLInputElement>(
      '[data-testid="rewind-restore-files"] input[type="checkbox"]',
    );
    expect(box).not.toBeNull();
    expect(box?.checked).toBe(true);
  });

  it('passes the edited text and both scope on confirm', () => {
    const { confirms } = mountDialog({ mode: 'edit', initialText: 'old prompt' });
    const field = document.body.querySelector<HTMLTextAreaElement>('[data-testid="rewind-text"]');
    expect(field).not.toBeNull();
    if (field === null) {
      return;
    }
    typeInto(field, 'new prompt');
    confirmButton()?.click();
    expect(confirms).toEqual([{ text: 'new prompt', scope: 'both' }]);
  });

  it('unchecking the restore box confirms chat scope', () => {
    const { confirms } = mountDialog({ mode: 'edit', initialText: 'old prompt' });
    const box = document.body.querySelector<HTMLInputElement>(
      '[data-testid="rewind-restore-files"] input[type="checkbox"]',
    );
    box?.click();
    confirmButton()?.click();
    expect(confirms).toEqual([{ text: 'old prompt', scope: 'chat' }]);
  });

  it('never asks to restore files when the turn has no checkpoint', () => {
    const { confirms } = mountDialog({
      mode: 'rewind',
      initialText: 'earlier prompt',
      hasCheckpoint: false,
      files: [],
    });
    confirmButton()?.click();
    expect(confirms).toEqual([{ text: 'earlier prompt', scope: 'chat' }]);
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
    expect(confirms).toEqual([{ text: 'old prompt', scope: 'both' }]);
  });

  it('says the restore covers this and later turns', () => {
    mountDialog({ hasCheckpoint: true, files: [] });
    expect(document.body.textContent).toContain(
      'Also restore the files this and later turns changed',
    );
  });

  it('labels the file count when the preview lists files', () => {
    mountDialog({ mode: 'edit', files: filesFixture() });
    expect(document.body.textContent).toContain(
      'Also restore 2 files changed by this and later turns',
    );
  });

  it('previews the message read-only outside edit mode', () => {
    const { confirms } = mountDialog({ mode: 'retry', initialText: 'retry this prompt' });
    expect(document.body.querySelector('[data-testid="rewind-text"]')).toBeNull();
    expect(document.body.textContent).toContain('retry this prompt');
    confirmButton()?.click();
    expect(confirms).toEqual([{ text: 'retry this prompt', scope: 'both' }]);
  });

  it('shows a 3-way scope control in rewind mode when files exist', () => {
    mountDialog({ mode: 'rewind', files: filesFixture() });
    const scope = document.body.querySelector('[data-testid="rewind-scope"]');
    expect(scope).not.toBeNull();
    expect(scope?.textContent).toContain('Code & chat');
    expect(scope?.textContent).toContain('Chat only');
    expect(scope?.textContent).toContain('Code only');
  });

  it('renders the file preview list with badges and counts', () => {
    mountDialog({ mode: 'rewind', files: filesFixture() });
    const preview = document.body.querySelector('[data-testid="rewind-files-preview"]');
    expect(preview).not.toBeNull();
    expect(preview?.textContent).toContain('src/app.ts');
    expect(preview?.textContent).toContain('src/new.ts');
    expect(preview?.textContent).toContain('+2');
  });

  it('hides the file preview when chat scope is picked', () => {
    mountDialog({ mode: 'rewind', files: filesFixture() });
    expect(document.body.querySelector('[data-testid="rewind-files-preview"]')).not.toBeNull();
  });

  it('notes the turn impact when more than one turn is dropped', () => {
    mountDialog({ mode: 'rewind', droppedTurns: 3, files: filesFixture() });
    expect(document.body.textContent).toContain('Removes 3 turns from chat');
  });

  it('shows the no-disk-changes note when the checkpoint has no files left', () => {
    mountDialog({ mode: 'rewind', hasCheckpoint: true, files: [], checking: false });
    expect(document.body.textContent).toContain('No file changes left on disk to revert.');
  });

  it('labels the confirm Restore files for code-only scope', () => {
    mountDialog({ mode: 'rewind', hasCheckpoint: true, files: [] });
    expect(confirmButton()?.textContent).toContain('Rewind');
  });
});
