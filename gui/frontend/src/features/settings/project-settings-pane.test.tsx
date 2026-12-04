import { afterEach, beforeEach, describe, expect, it, spyOn } from 'bun:test';
import { render } from 'solid-js/web';
import { fromPromise } from '@ur-wesley/ts-prelude/result';
import { AppProvider } from '../../context/app-context';
import { api } from '../../lib/api';
import { defaultProjectConfig } from '../../lib/api/mock/mock-project-sync';
import { SettingsSearchProvider } from './settings-highlight';
import { ProjectSettingsPane } from './project-settings-pane';

function okResult<T>(value: T) {
  return fromPromise(Promise.resolve(value), (err) =>
    err instanceof Error ? err : new Error(String(err)),
  );
}

async function waitForCondition(check: () => boolean, timeoutMs = 4000): Promise<void> {
  const start = Date.now();
  while (Date.now() - start < timeoutMs) {
    if (check()) {
      return;
    }
    await new Promise((r) => setTimeout(r, 20));
  }
}

function renderPane(repo: string) {
  const host = document.createElement('div');
  document.body.appendChild(host);
  const dispose = render(
    () => (
      <AppProvider>
        <SettingsSearchProvider>
          <ProjectSettingsPane repo={repo} />
        </SettingsSearchProvider>
      </AppProvider>
    ),
    host,
  );
  return { host, dispose };
}

describe('ProjectSettingsPane', () => {
  let spies: Array<{ mockRestore: () => void }> = [];

  beforeEach(() => {
    spies = [];
  });

  afterEach(() => {
    for (const spy of spies) {
      spy.mockRestore();
    }
    spies = [];
  });

  it('shows an empty state when no repository is active', async () => {
    const { host, dispose } = renderPane('');
    try {
      expect(host.querySelector('[data-testid="settings-project"]')).not.toBeNull();
      expect(host.textContent).toContain('No project open');
      expect(host.querySelector('[data-testid="project-sync-now"]')).toBeNull();
    } finally {
      dispose();
      host.remove();
    }
  });

  it('loads config and sync status, toggles sync, and runs a project sync', async () => {
    const config = defaultProjectConfig();
    config.sync.issues = true;
    config.sync.memory = false;
    config.sync.canvas = true;
    config.project.agent = 'build';
    config.project.apps = ['one', 'two'];

    const save = spyOn(api, 'projectConfigSave').mockImplementation((_repo, next) =>
      okResult(next),
    );
    const syncNow = spyOn(api, 'syncNow').mockImplementation(() =>
      okResult({
        remote: 'origin',
        branch: 'main',
        mode: 'current_branch',
        pulled: true,
        pushed: true,
        committed: true,
        import: {
          imported: [],
          skipped: [],
          issues: 0,
          issues_present: 0,
          observations: 0,
          observations_present: 0,
          canvas: 0,
          workflows: 0,
          no_op: true,
        },
        export: { wrote: [], issues: 0, observations: 0, canvas: 0, workflows: 0 },
      }),
    );
    spies.push(
      spyOn(api, 'projectConfigGet').mockImplementation(() => okResult(config)),
      spyOn(api, 'syncStatus').mockImplementation(() =>
        okResult({
          repo_root: '/repo/alpha',
          remote: 'origin',
          branch: 'main',
          mode: 'current_branch',
          has_remote: true,
          dirty: false,
          enabled: ['issues', 'canvas'],
        }),
      ),
      save,
      syncNow,
    );

    const { host, dispose } = renderPane('/repo/alpha');
    try {
      await waitForCondition(
        () =>
          host.querySelector('[data-testid="project-sync-status"]')?.textContent?.trim() ===
          'ready',
      );

      expect(host.querySelector('[data-testid="settings-project"]')).not.toBeNull();
      expect(host.querySelector('[data-testid="project-repo-name"]')?.textContent).toBe('alpha');
      expect(host.querySelector('[data-testid="project-config-path"]')?.textContent).toContain(
        '.fabrik/config.toml',
      );
      expect(host.querySelector('[data-testid="project-quickreach-note"]')?.textContent).toContain(
        'Quick Reach is local-only',
      );

      const canvasSwitch = host.querySelector<HTMLInputElement>('input[aria-label="Sync canvas"]');
      expect(canvasSwitch?.checked).toBe(true);

      const memorySwitch = host.querySelector<HTMLInputElement>('input[aria-label="Sync memory"]');
      memorySwitch?.click();
      await waitForCondition(() => save.mock.calls.length > 0);
      const savedConfig = save.mock.calls[0]?.[1];
      expect(savedConfig?.sync.memory).toBe(true);

      const syncButton = host.querySelector<HTMLButtonElement>('[data-testid="project-sync-now"]');
      await waitForCondition(() => syncButton !== null && !syncButton.disabled);
      expect(syncButton).not.toBeNull();
      syncButton?.click();
      await waitForCondition(() => syncNow.mock.calls.length > 0);
      expect(syncNow.mock.calls[0]?.[0]).toBe('/repo/alpha');
    } finally {
      dispose();
      host.remove();
    }
  }, 15_000);
});
