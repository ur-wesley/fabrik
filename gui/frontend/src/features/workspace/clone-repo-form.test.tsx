import { afterEach, beforeEach, describe, expect, it, spyOn } from 'bun:test';
import { CancellablePromise } from '@wailsio/runtime';
import { createSignal } from 'solid-js';
import { render } from 'solid-js/web';
import { setActiveEnvForTest } from '../../lib/api/env-runtime';
import { EnvironmentService } from '../../lib/api/services.gen';
import { CloneRepoForm, repoNameFromUrl } from './clone-repo-form';

const flush = async (ms = 30): Promise<void> => {
  await new Promise((resolve) => setTimeout(resolve, ms));
};

let invoke: ReturnType<typeof spyOn<typeof EnvironmentService, 'Invoke'>>;
let host: HTMLDivElement | null = null;
let dispose: (() => void) | null = null;

function mountForm(props: { onCloned: (path: string) => void; onCancel: () => void }): void {
  host = document.createElement('div');
  document.body.appendChild(host);
  dispose = render(
    () => (
      <CloneRepoForm
        roots={['/srv/projects', '/srv/other']}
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
});

afterEach(() => {
  dispose?.();
  host?.remove();
  dispose = null;
  host = null;
  invoke.mockRestore();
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

describe('CloneRepoForm', () => {
  it('defaults the parent folder to the first root and derives the name from the url', () => {
    mountForm({ onCloned: () => undefined, onCancel: () => undefined });

    const parent = document.querySelector<HTMLSelectElement>('select[aria-label="Parent folder"]');
    expect(parent?.value).toBe('/srv/projects');

    type(input('Git URL'), 'https://example.com/org/widgets.git');
    expect(input('Folder name').value).toBe('widgets');
  });

  it('calls ServerInfoService.CloneRepo with url, parent and name, then reports the path', async () => {
    invoke.mockImplementation(() => Promise.resolve(JSON.stringify('/srv/other/widgets')) as never);
    const cloned: string[] = [];
    mountForm({ onCloned: (path) => cloned.push(path), onCancel: () => undefined });

    const parent = document.querySelector<HTMLSelectElement>('select[aria-label="Parent folder"]');
    if (parent === null) throw new Error('no parent select');
    parent.value = '/srv/other';
    parent.dispatchEvent(new Event('change', { bubbles: true }));
    type(input('Git URL'), 'https://example.com/org/widgets.git');
    submit();
    await flush();

    expect(invoke).toHaveBeenCalledWith(
      'remote-1',
      'ServerInfoService.CloneRepo',
      JSON.stringify(['https://example.com/org/widgets.git', '/srv/other', 'widgets']),
    );
    expect(cloned).toEqual(['/srv/other/widgets']);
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

function mountWithRoots(
  roots: readonly string[],
  props: { onCloned: (path: string) => void; onCancel: () => void },
): void {
  host = document.createElement('div');
  document.body.appendChild(host);
  dispose = render(
    () => <CloneRepoForm roots={roots} onCloned={props.onCloned} onCancel={props.onCancel} />,
    host,
  );
}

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
          roots={roots()}
          onCloned={(path) => cloned.push(path)}
          onCancel={() => undefined}
        />
      ),
      host,
    );

    setRoots(['/srv/projects', '/srv/other']);
    await flush(5);
    const parent = document.querySelector<HTMLSelectElement>('select[aria-label="Parent folder"]');
    expect(parent?.value).toBe('/srv/projects');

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
    mountWithRoots([], { onCloned: () => undefined, onCancel: () => undefined });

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
    mountWithRoots(['/srv/projects'], {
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
