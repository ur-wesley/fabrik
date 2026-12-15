import { afterEach, beforeEach, describe, expect, it, spyOn } from 'bun:test';
import { errAsync, okAsync } from '@ur-wesley/ts-prelude/result';
import { CancellablePromise } from '@wailsio/runtime';
import { createSignal } from 'solid-js';
import { render } from 'solid-js/web';
import { api } from '../../lib/api';
import { setActiveEnvForTest } from '../../lib/api/env-runtime';
import { EnvironmentService } from '../../lib/api/services.gen';
import { CloneRepoForm, repoNameFromUrl } from './clone-repo-form';

const flush = async (ms = 30): Promise<void> => {
  await new Promise((resolve) => setTimeout(resolve, ms));
};

let invoke: ReturnType<typeof spyOn<typeof EnvironmentService, 'Invoke'>>;
let cloneSpy: ReturnType<typeof spyOn<typeof api, 'cloneRepo'>>;
let host: HTMLDivElement | null = null;
let dispose: (() => void) | null = null;

function mountForm(props: {
  remote?: boolean;
  roots?: readonly string[];
  defaultParentDir?: string;
  onCloned: (path: string) => void;
  onCancel: () => void;
}): void {
  host = document.createElement('div');
  document.body.appendChild(host);
  dispose = render(
    () => (
      <CloneRepoForm
        remote={props.remote ?? true}
        roots={props.roots ?? ['/srv/projects', '/srv/other']}
        defaultParentDir={props.defaultParentDir}
        onCloned={props.onCloned}
        onCancel={props.onCancel}
      />
    ),
    host,
  );
}

function input(label: string): HTMLInputElement {
  const el = document.querySelector<HTMLInputElement>(`input[aria-label="${label}"]`);
  if (el === null) throw new Error(`no input ${label}`);
  return el;
}

function type(el: HTMLInputElement, value: string): void {
  el.value = value;
  el.dispatchEvent(new Event('input', { bubbles: true }));
}

function submit(): void {
  const form = document.querySelector('form');
  if (form === null) throw new Error('no form');
  form.dispatchEvent(new Event('submit', { bubbles: true, cancelable: true }));
}

beforeEach(() => {
  setActiveEnvForTest('remote-1');
  invoke = spyOn(EnvironmentService, 'Invoke');
  cloneSpy = spyOn(api, 'cloneRepo');
});

afterEach(() => {
  dispose?.();
  host?.remove();
  dispose = null;
  host = null;
  invoke.mockRestore();
  cloneSpy.mockRestore();
  setActiveEnvForTest('local');
});

describe('repoNameFromUrl', () => {
  it('takes the last path segment without .git', () => {
    expect(repoNameFromUrl('https://example.com/org/widgets.git')).toBe('widgets');
    expect(repoNameFromUrl('ssh://git@example.com/org/tool/')).toBe('tool');
    expect(repoNameFromUrl('git@github.com:org/tool.git')).toBe('tool');
    expect(repoNameFromUrl('')).toBe('');
  });
});

describe('CloneRepoForm on a remote machine', () => {
  it('defaults the parent folder to the first root and derives the name from the url', () => {
    mountForm({ onCloned: () => undefined, onCancel: () => undefined });

    type(input('Git URL'), 'https://example.com/org/widgets.git');
    expect(input('Folder name').value).toBe('widgets');
  });

  it('calls ServerInfoService.CloneRepo with url, first root and name, then reports the path', async () => {
    invoke.mockImplementation(
      () => Promise.resolve(JSON.stringify('/srv/projects/widgets')) as never,
    );
    const cloned: string[] = [];
    mountForm({ onCloned: (path) => cloned.push(path), onCancel: () => undefined });

    type(input('Git URL'), 'https://example.com/org/widgets.git');
    submit();
    await flush();

    expect(invoke).toHaveBeenCalledWith(
      'remote-1',
      'ServerInfoService.CloneRepo',
      JSON.stringify(['https://example.com/org/widgets.git', '/srv/projects', 'widgets']),
    );
    expect(cloned).toEqual(['/srv/projects/widgets']);
  });

  it('shows the clone error inline and does not report a path', async () => {
    invoke.mockImplementation(
      () => Promise.reject(new Error('clone failed: repository not found')) as never,
    );
    const cloned: string[] = [];
    mountForm({ onCloned: (path) => cloned.push(path), onCancel: () => undefined });

    type(input('Git URL'), 'https://example.com/org/missing.git');
    submit();
    await flush();

    expect(cloned).toEqual([]);
    expect(document.body.textContent).toContain('repository not found');
  });
});

describe('CloneRepoForm roots and cancel', () => {
  it('uses the first root for the parent folder when roots arrive after mount', async () => {
    const [roots, setRoots] = createSignal<readonly string[]>([]);
    invoke.mockImplementation(
      () => Promise.resolve(JSON.stringify('/srv/projects/widgets')) as never,
    );
    const cloned: string[] = [];
    host = document.createElement('div');
    document.body.appendChild(host);
    dispose = render(
      () => (
        <CloneRepoForm
          remote
          roots={roots()}
          onCloned={(path) => cloned.push(path)}
          onCancel={() => undefined}
        />
      ),
      host,
    );

    setRoots(['/srv/projects', '/srv/other']);
    await flush(5);

    type(input('Git URL'), 'https://example.com/org/widgets.git');
    submit();
    await flush();

    expect(invoke).toHaveBeenCalledWith(
      'remote-1',
      'ServerInfoService.CloneRepo',
      JSON.stringify(['https://example.com/org/widgets.git', '/srv/projects', 'widgets']),
    );
  });

  it('disables the form with an explanation while no roots are available', () => {
    mountForm({ roots: [], onCloned: () => undefined, onCancel: () => undefined });

    expect(document.body.textContent).toContain('Server folders are not available yet');
    const clone = Array.from(document.querySelectorAll('button')).find(
      (b) => b.textContent?.trim() === 'Clone',
    );
    expect(clone?.disabled).toBe(true);
    expect(document.querySelector('fieldset')?.disabled).toBe(true);
  });

  it('does not report a clone that finished after Cancel', async () => {
    const pending = CancellablePromise.withResolvers<string>();
    invoke.mockImplementation(() => pending.promise as never);
    const cloned: string[] = [];
    let cancelled = 0;
    mountForm({
      roots: ['/srv/projects'],
      onCloned: (path) => cloned.push(path),
      onCancel: () => {
        cancelled += 1;
      },
    });

    type(input('Git URL'), 'https://example.com/org/widgets.git');
    submit();
    await flush(5);
    expect(document.body.textContent).toContain(
      'The clone keeps running on the server until it finishes.',
    );

    const cancel = Array.from(document.querySelectorAll('button')).find(
      (b) => b.textContent?.trim() === 'Cancel',
    );
    cancel?.click();
    pending.resolve(JSON.stringify('/srv/projects/widgets'));
    await flush();

    expect(cancelled).toBe(1);
    expect(cloned).toEqual([]);
  });
});

describe('CloneRepoForm on this machine', () => {
  it('prefills the parent folder with the browsed directory', () => {
    mountForm({
      remote: false,
      roots: [],
      defaultParentDir: 'C:\\Arbeit',
      onCloned: () => undefined,
      onCancel: () => undefined,
    });

    expect(input('Parent folder').value).toBe('C:\\Arbeit');
    expect(document.body.textContent).not.toContain('Server folders are not available yet');
  });

  it('clones through the workspace API into the typed parent folder', async () => {
    cloneSpy.mockImplementation(() => okAsync('C:\\Work\\widgets'));
    const cloned: string[] = [];
    mountForm({
      remote: false,
      roots: [],
      defaultParentDir: 'C:\\Arbeit',
      onCloned: (path) => cloned.push(path),
      onCancel: () => undefined,
    });

    type(input('Parent folder'), 'C:\\Work');
    type(input('Git URL'), 'https://example.com/org/widgets.git');
    submit();
    await flush();

    expect(cloneSpy).toHaveBeenCalledWith(
      'https://example.com/org/widgets.git',
      'C:\\Work',
      'widgets',
    );
    expect(cloned).toEqual(['C:\\Work\\widgets']);
  });

  it('shows a local clone error inline', async () => {
    cloneSpy.mockImplementation(() => errAsync(new Error('clone failed: repository not found')));
    const cloned: string[] = [];
    mountForm({
      remote: false,
      roots: [],
      defaultParentDir: 'C:\\Arbeit',
      onCloned: (path) => cloned.push(path),
      onCancel: () => undefined,
    });

    type(input('Git URL'), 'https://example.com/org/missing.git');
    submit();
    await flush();

    expect(cloned).toEqual([]);
    expect(document.body.textContent).toContain('repository not found');
  });

  it('binds Mod+O to open the parent folder picker and removes the listener on unmount', async () => {
    const selectSpy = spyOn(api, 'selectDirectory').mockImplementation(() => okAsync('C:\\Chosen'));
    try {
      mountForm({
        remote: false,
        roots: [],
        defaultParentDir: 'C:\\Arbeit',
        onCloned: () => undefined,
        onCancel: () => undefined,
      });
      await flush(5);

      const shifted = new KeyboardEvent('keydown', {
        key: 'o',
        ctrlKey: true,
        shiftKey: true,
        bubbles: true,
        cancelable: true,
      });
      window.dispatchEvent(shifted);
      await flush(5);
      expect(selectSpy).not.toHaveBeenCalled();

      const event = new KeyboardEvent('keydown', {
        key: 'o',
        ctrlKey: true,
        bubbles: true,
        cancelable: true,
      });
      window.dispatchEvent(event);
      await flush();

      expect(selectSpy).toHaveBeenCalledWith('C:\\Arbeit');
      expect(event.defaultPrevented).toBe(true);
      expect(input('Parent folder').value).toBe('C:\\Chosen');

      selectSpy.mockClear();
      dispose?.();
      dispose = null;
      host?.remove();
      host = null;
      window.dispatchEvent(
        new KeyboardEvent('keydown', { key: 'o', ctrlKey: true, bubbles: true, cancelable: true }),
      );
      await flush(5);
      expect(selectSpy).not.toHaveBeenCalled();
    } finally {
      selectSpy.mockRestore();
    }
  });
});
