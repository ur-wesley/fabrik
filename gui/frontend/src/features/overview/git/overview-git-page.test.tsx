import { fromPromise } from '@ur-wesley/ts-prelude/result';
import { afterEach, describe, expect, it, spyOn } from 'bun:test';
import { createRoot } from 'solid-js';
import { render } from 'solid-js/web';
import { STORAGE_GIT_COMMIT_MODEL_PREFS_KEY } from '../../../core/constants';
import { api } from '../../../lib/api';
import { createACPModelSelection } from '../../../lib/use-acp-model-selection';
import { GIT_MOCK_HANDLERS } from '../../../lib/api/mock/mock-git';
import { OverviewGitPage } from './overview-git-page';

const REPO = 'C:\\Arbeit\\fabrik';
const AI_MESSAGE = GIT_MOCK_HANDLERS.GitGenerateCommitMessage();

async function waitFor<T>(probe: () => T | null | undefined, timeoutMs = 3000): Promise<T> {
  const started = Date.now();
  for (;;) {
    const value = probe();
    if (value !== null && value !== undefined) {
      return value;
    }
    if (Date.now() - started > timeoutMs) {
      throw new Error('Timed out waiting for UI');
    }
    await new Promise((resolve) => setTimeout(resolve, 10));
  }
}

const sleep = (ms: number): Promise<void> => new Promise((resolve) => setTimeout(resolve, ms));

function mount(
  repo: string,
  draftDebounceMs = 5_000,
): { host: HTMLDivElement; dispose: () => void } {
  const host = document.createElement('div');
  document.body.appendChild(host);
  const dispose = render(
    () => (
      <OverviewGitPage repo={repo} onOpenFile={() => undefined} draftDebounceMs={draftDebounceMs} />
    ),
    host,
  );
  return {
    host,
    dispose: () => {
      dispose();
      host.remove();
    },
  };
}

function buttonByText(root: ParentNode, text: string): HTMLButtonElement | undefined {
  return Array.from(root.querySelectorAll('button')).find((b) => b.textContent?.trim() === text);
}

function row(host: ParentNode, path: string): Element | null {
  return host.querySelector(`[data-testid="git-change-row"][data-path="${path}"]`);
}

function messageBox(host: ParentNode): HTMLTextAreaElement | null {
  return host.querySelector<HTMLTextAreaElement>('textarea[aria-label="Commit message"]');
}

const spies: { mockRestore: () => void }[] = [];
afterEach(() => {
  for (const s of spies.splice(0)) {
    s.mockRestore();
  }
  try {
    localStorage.removeItem('fabrik.git.autoCommitMessage');
    localStorage.removeItem(STORAGE_GIT_COMMIT_MODEL_PREFS_KEY);
  } catch {
    // no storage in this environment
  }
});

describe('OverviewGitPage', () => {
  it('renders the sync bar, one selectable change list, stash and history', async () => {
    const { host, dispose } = mount(REPO);

    await waitFor(() => host.querySelector('[aria-label="Git sync bar"]'));
    expect(host.querySelector('[aria-label="Git workbench"]')).not.toBeNull();
    expect(host.querySelector('[aria-label="Changes"]')).not.toBeNull();
    expect(host.querySelector('[aria-label="History"]')).not.toBeNull();
    expect(host.querySelector('[aria-label="Stash"]')).not.toBeNull();

    expect(host.querySelector('[data-testid="git-branch-trigger"]')?.textContent).toContain('main');
    const bar = host.querySelector('[aria-label="Git sync bar"]')?.textContent ?? '';
    expect(bar).toContain('origin/main');
    expect(bar).toContain('↑1');
    expect(bar).toContain('↓2');

    const rows = Array.from(host.querySelectorAll('[data-testid="git-change-row"]')).map((r) => [
      r.getAttribute('data-path'),
      r.getAttribute('data-selection'),
    ]);
    expect(rows).toEqual([
      ['notes/todo.md', 'none'],
      ['src/example.ts', 'none'],
      ['src/staged.ts', 'all'],
    ]);
    expect(host.textContent).toContain('1 of 3 selected');
    expect(host.querySelector('[data-testid="git-commit"]')?.textContent).toContain(
      'Commit 1 file',
    );

    await waitFor(() => host.querySelector('[data-testid="git-commit-row"]'));
    expect(host.querySelectorAll('[data-testid="git-stash-row"]')).toHaveLength(1);
    dispose();
  });

  it('selecting a file stages it and deselecting unstages it', async () => {
    const stage = spyOn(api, 'gitStageFile');
    const unstage = spyOn(api, 'gitUnstageFile');
    spies.push(stage, unstage);
    const { host, dispose } = mount(REPO);

    const unselected = await waitFor(() => row(host, 'src/example.ts'));
    unselected.querySelector<HTMLInputElement>('input[type="checkbox"]')?.click();
    await waitFor(() => (stage.mock.calls.length > 0 ? true : null));
    expect(stage.mock.calls[0]).toEqual([REPO, 'src/example.ts']);

    // Wait until the stage action and its refresh finish (rows are disabled meanwhile).
    const selectedBox = await waitFor(() => {
      const input = row(host, 'src/staged.ts')?.querySelector<HTMLInputElement>(
        'input[type="checkbox"]',
      );
      return input !== null && input !== undefined && !input.disabled ? input : null;
    });
    selectedBox.click();
    await waitFor(() => (unstage.mock.calls.length > 0 ? true : null));
    expect(unstage.mock.calls[0]).toEqual([REPO, 'src/staged.ts']);
    dispose();
  });

  it('auto-drafts an AI commit message for the selected changes', async () => {
    const generate = spyOn(api, 'gitGenerateCommitMessage');
    spies.push(generate);
    const { host, dispose } = mount(REPO, 20);

    await waitFor(() => (messageBox(host)?.value === AI_MESSAGE ? true : null));
    expect(generate).toHaveBeenCalledTimes(1);
    expect(generate.mock.calls[0]?.[0]).toBe(REPO);
    expect(host.querySelector('[data-testid="git-ai-model"]')).not.toBeNull();
    expect(host.querySelector('[data-testid="git-ai-badge"]')).not.toBeNull();
    expect(buttonByText(host, 'Regenerate')).toBeDefined();
    dispose();
  });

  it('drafts with the model picked last time', async () => {
    // A previous session picks a model in the commit box picker.
    await createRoot(async (dispose) => {
      const acp = createACPModelSelection({ storageKey: STORAGE_GIT_COMMIT_MODEL_PREFS_KEY });
      await waitFor(() => (acp.modelOptions().length > 0 ? true : null));
      acp.setModel('mock-reasoner');
      dispose();
    });

    const generate = spyOn(api, 'gitGenerateCommitMessage');
    spies.push(generate);
    const { host, dispose } = mount(REPO, 50);
    await waitFor(() => (messageBox(host)?.value === AI_MESSAGE ? true : null));
    expect(generate.mock.calls.at(-1)).toEqual([REPO, 'opencode', 'mock-reasoner']);
    dispose();
  });

  it('never overwrites a message the user typed', async () => {
    const generate = spyOn(api, 'gitGenerateCommitMessage');
    spies.push(generate);
    const { host, dispose } = mount(REPO, 150);

    const box = await waitFor(() => messageBox(host));
    box.value = 'my own words';
    box.dispatchEvent(new InputEvent('input', { bubbles: true }));
    await sleep(400);

    expect(generate).not.toHaveBeenCalled();
    expect(messageBox(host)?.value).toBe('my own words');

    // An explicit click still asks the AI and replaces the text.
    host.querySelector<HTMLButtonElement>('[data-testid="git-ai-generate"]')?.click();
    await waitFor(() => (messageBox(host)?.value === AI_MESSAGE ? true : null));
    expect(generate).toHaveBeenCalledTimes(1);
    dispose();
  });

  it('shows the AI error inline when drafting fails', async () => {
    spies.push(
      spyOn(api, 'gitGenerateCommitMessage').mockImplementation(() => ({
        result: fromPromise(Promise.reject(new Error('provider offline')), (e) => e as Error),
        cancel: () => undefined,
      })),
    );
    const { host, dispose } = mount(REPO, 20);
    const alert = await waitFor(() => host.querySelector('[role="alert"]'));
    expect(alert.textContent).toContain('provider offline');
    expect(messageBox(host)?.value).toBe('');
    dispose();
  });

  it('shows an empty state without a repository', async () => {
    const { host, dispose } = mount('');
    await waitFor(() => ((host.textContent ?? '').includes('No repository open') ? true : null));
    expect(host.querySelector('[aria-label="Git sync bar"]')).toBeNull();
    dispose();
  });

  it('shows an empty state for a folder that is not a git repository', async () => {
    spies.push(
      spyOn(api, 'isGitRepo').mockImplementation(() =>
        fromPromise(Promise.resolve(false), (e) => e as Error),
      ),
    );
    const { host, dispose } = mount(REPO);
    await waitFor(() => ((host.textContent ?? '').includes('Not a git repository') ? true : null));
    dispose();
  });

  it('asks for confirmation before discarding a file', async () => {
    const discard = spyOn(api, 'gitDiscardEntry');
    spies.push(discard);
    const { host, dispose } = mount(REPO);

    const r = await waitFor(() => row(host, 'src/example.ts'));
    r.querySelector<HTMLButtonElement>('button[aria-label="Discard changes"]')?.click();

    const confirmBtn = await waitFor(() =>
      document.body.querySelector<HTMLButtonElement>('[data-testid="git-confirm"]'),
    );
    expect(discard).not.toHaveBeenCalled();
    expect(document.body.textContent).toContain('src/example.ts');

    confirmBtn.click();
    await waitFor(() => (discard.mock.calls.length > 0 ? true : null));
    expect(discard.mock.calls[0]).toEqual([REPO, 'src/example.ts', '']);
    dispose();
  });

  it('discards a staged-only row through the entry API', async () => {
    const discard = spyOn(api, 'gitDiscardEntry');
    spies.push(discard);
    const { host, dispose } = mount(REPO);

    const r = await waitFor(() => row(host, 'src/staged.ts'));
    const btn = r.querySelector<HTMLButtonElement>('button[aria-label="Discard changes"]');
    expect(btn).not.toBeNull();
    btn?.click();

    const confirmBtn = await waitFor(() =>
      document.body.querySelector<HTMLButtonElement>('[data-testid="git-confirm"]'),
    );
    expect(document.body.textContent).toContain('src/staged.ts');
    expect(document.body.textContent).toContain('staged');

    confirmBtn.click();
    await waitFor(() => (discard.mock.calls.length > 0 ? true : null));
    expect(discard.mock.calls[0]).toEqual([REPO, 'src/staged.ts', '']);
    dispose();
  });

  it('discards all tracked changes without deleting untracked files', async () => {
    const discardAll = spyOn(api, 'gitDiscardAll');
    spies.push(discardAll);
    const { host, dispose } = mount(REPO);

    const discardBtn = await waitFor(() =>
      host.querySelector<HTMLButtonElement>('[data-testid="git-discard-all"]'),
    );
    discardBtn.click();

    const confirmBtn = await waitFor(() =>
      document.body.querySelector<HTMLButtonElement>('[data-testid="git-confirm"]'),
    );
    await waitFor(() =>
      document.body.textContent?.includes('Also delete untracked files') ? true : null,
    );
    expect(document.body.textContent).toContain('Discard all changes?');

    confirmBtn.click();
    await waitFor(() => (discardAll.mock.calls.length > 0 ? true : null));
    expect(discardAll.mock.calls[0]).toEqual([REPO, false]);
    dispose();
  });

  it('discards all changes including untracked files when checked', async () => {
    const discardAll = spyOn(api, 'gitDiscardAll');
    spies.push(discardAll);
    const { host, dispose } = mount(REPO);

    const discardBtn = await waitFor(() =>
      host.querySelector<HTMLButtonElement>('[data-testid="git-discard-all"]'),
    );
    discardBtn.click();

    await waitFor(() =>
      document.body.textContent?.includes('Also delete untracked files') ? true : null,
    );
    const dialog = document.body.querySelector('[role="dialog"], [role="alertdialog"]');
    const option = dialog?.querySelector<HTMLInputElement>('input[type="checkbox"]');
    expect(option).not.toBeNull();
    option?.click();

    document.body.querySelector<HTMLButtonElement>('[data-testid="git-confirm"]')?.click();
    await waitFor(() => (discardAll.mock.calls.length > 0 ? true : null));
    expect(discardAll.mock.calls[0]).toEqual([REPO, true]);
    dispose();
  });

  it('includes a single hunk through ApplyPatch on the index and keeps the row open', async () => {
    const apply = spyOn(api, 'gitApplyPatch');
    spies.push(apply);
    const { host, dispose } = mount(REPO);

    const r = await waitFor(() => row(host, 'src/example.ts'));
    r.querySelector<HTMLButtonElement>('button[aria-expanded]')?.click();
    const hunk = await waitFor(() =>
      Array.from(host.querySelectorAll('[data-testid="git-hunk"]')).find(
        (h) => buttonByText(h, 'Include hunk') !== undefined,
      ),
    );
    buttonByText(hunk, 'Include hunk')?.click();

    await waitFor(() => (apply.mock.calls.length > 0 ? true : null));
    const [repo, patch, cached, reverse] = apply.mock.calls[0] ?? [];
    expect(repo).toBe(REPO);
    expect(patch).toContain('+++ b/src/example.ts');
    expect(patch).toContain('@@ -1,4 +1,5 @@');
    expect(cached).toBe(true);
    expect(reverse).toBe(false);

    // The refresh after the action rebuilds rows; the file stays expanded.
    await sleep(100);
    expect(
      row(host, 'src/example.ts')
        ?.querySelector('button[aria-expanded]')
        ?.getAttribute('aria-expanded'),
    ).toBe('true');
    dispose();
  });
});
