import { afterEach, beforeEach, describe, expect, it, spyOn } from 'bun:test';
import { render } from 'solid-js/web';
import {
  Capability,
  type PublicDevice,
} from '../../../bindings/github.com/ur-wesley/fabrik/gui/internal/remoteserver/models';
import { ShareService } from '../../lib/api/services.gen';
import { DevicePermissionsDialog, PermissionsEditor } from './device-permissions-dialog';
import { presetCaps } from './permission-presets';
import { resetEnvRuntimeForTest, resolvedCall } from './env-test-support';

const flush = async (): Promise<void> => {
  await Promise.resolve();
  await new Promise((resolve) => setTimeout(resolve, 20));
};

const PROJECTS = [
  { id: 'p1', title: 'Alpha', repo_path: 'C:/shared/alpha' },
  { id: 'p2', title: 'Beta', repo_path: 'C:/shared/beta' },
];

function makeDevice(overrides: Partial<PublicDevice['permissions']> = {}): PublicDevice {
  return {
    id: 'dev-1',
    name: 'Laptop',
    created_at: '2026-01-01T00:00:00Z',
    last_seen_at: '2026-01-02T00:00:00Z',
    last_ip: '',
    permissions: {
      preset: 'work',
      all_projects: true,
      projects: [],
      caps: presetCaps('work'),
      ...overrides,
    },
  };
}

function findButton(root: ParentNode, text: string): HTMLButtonElement | undefined {
  return Array.from(root.querySelectorAll('button')).find((b) => b.textContent?.includes(text));
}

function radio(value: string): HTMLInputElement {
  const input = document.body.querySelector<HTMLInputElement>(
    `input[type="radio"][value="${value}"]`,
  );
  if (input === null) {
    throw new Error(`radio ${value} missing`);
  }
  return input;
}

function switches(): HTMLInputElement[] {
  return Array.from(document.body.querySelectorAll<HTMLInputElement>('[role="switch"]'));
}

describe('DevicePermissionsDialog', () => {
  beforeEach(() => {
    spyOn(ShareService, 'ListShareProjects').mockImplementation(() => resolvedCall(PROJECTS));
  });

  afterEach(async () => {
    await resetEnvRuntimeForTest();
  });

  it('renders the preset radio and nine capability toggles, with View on and locked', async () => {
    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(
      () => <DevicePermissionsDialog device={makeDevice()} onClose={() => {}} onSaved={() => {}} />,
      host,
    );
    try {
      await flush();
      for (const value of ['full', 'work', 'view']) {
        expect(radio(value)).toBeDefined();
      }
      expect(switches()).toHaveLength(9);
      const view = switches()[0];
      expect(view?.checked).toBe(true);
      expect(view?.disabled).toBe(true);
    } finally {
      dispose();
      host.remove();
    }
  });

  it('unticks every capability except View when View only is chosen', async () => {
    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(
      () => <DevicePermissionsDialog device={makeDevice()} onClose={() => {}} onSaved={() => {}} />,
      host,
    );
    try {
      await flush();
      radio('view').click();
      await flush();
      expect(switches().map((s) => s.checked)).toEqual([
        true,
        false,
        false,
        false,
        false,
        false,
        false,
        false,
        false,
      ]);
    } finally {
      dispose();
      host.remove();
    }
  });

  it('sets all_projects to false when specific projects are picked, and saves them', async () => {
    const setPerms = spyOn(ShareService, 'SetDevicePermissions').mockImplementation((id, p) =>
      resolvedCall({ ...makeDevice(), id, permissions: p }),
    );
    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(
      () => <DevicePermissionsDialog device={makeDevice()} onClose={() => {}} onSaved={() => {}} />,
      host,
    );
    try {
      await flush();
      radio('only').click();
      await flush();
      document.body
        .querySelector<HTMLInputElement>('input[type="checkbox"][value="C:/shared/alpha"]')
        ?.click();
      await flush();
      findButton(document.body, 'Save')?.click();
      await flush();
      expect(setPerms).toHaveBeenCalledWith(
        'dev-1',
        expect.objectContaining({ all_projects: false, projects: ['C:/shared/alpha'] }),
      );
    } finally {
      dispose();
      host.remove();
    }
  });

  it('stores repo paths, never project ids, and keeps Save off until a project is picked', async () => {
    const setPerms = spyOn(ShareService, 'SetDevicePermissions').mockImplementation((id, p) =>
      resolvedCall({ ...makeDevice(), id, permissions: p }),
    );
    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(
      () => <DevicePermissionsDialog device={makeDevice()} onClose={() => {}} onSaved={() => {}} />,
      host,
    );
    try {
      await flush();
      radio('only').click();
      await flush();
      expect(findButton(document.body, 'Save')?.disabled).toBe(true);
      expect(document.body.textContent).toContain('Pick at least one project');
      expect(document.body.querySelector('input[type="checkbox"][value="p1"]')).toBeNull();
      document.body
        .querySelector<HTMLInputElement>('input[type="checkbox"][value="C:/shared/beta"]')
        ?.click();
      await flush();
      expect(findButton(document.body, 'Save')?.disabled).toBe(false);
      findButton(document.body, 'Save')?.click();
      await flush();
      expect(setPerms).toHaveBeenCalledWith(
        'dev-1',
        expect.objectContaining({ all_projects: false, projects: ['C:/shared/beta'] }),
      );
    } finally {
      dispose();
      host.remove();
    }
  });

  it('ticks a stored Windows repo path whatever its case or separators', async () => {
    const host = document.createElement('div');
    document.body.appendChild(host);
    const device = makeDevice({ all_projects: false, projects: ['c:\\shared\\ALPHA\\'] });
    const dispose = render(
      () => <DevicePermissionsDialog device={device} onClose={() => {}} onSaved={() => {}} />,
      host,
    );
    try {
      await flush();
      const alpha = document.body.querySelector<HTMLInputElement>(
        'input[type="checkbox"][value="C:/shared/alpha"]',
      );
      const beta = document.body.querySelector<HTMLInputElement>(
        'input[type="checkbox"][value="C:/shared/beta"]',
      );
      expect(alpha?.checked).toBe(true);
      expect(beta?.checked).toBe(false);
    } finally {
      dispose();
      host.remove();
    }
  });

  it('saves the edited permissions and reports the updated device', async () => {
    const setPerms = spyOn(ShareService, 'SetDevicePermissions').mockImplementation((id, p) =>
      resolvedCall({ ...makeDevice(), id, permissions: p }),
    );
    let saved: PublicDevice | null = null;
    let closed = false;
    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(
      () => (
        <DevicePermissionsDialog
          device={makeDevice()}
          onClose={() => {
            closed = true;
          }}
          onSaved={(device) => {
            saved = device;
          }}
        />
      ),
      host,
    );
    try {
      await flush();
      radio('view').click();
      await flush();
      findButton(document.body, 'Save')?.click();
      await flush();
      expect(setPerms).toHaveBeenCalledWith(
        'dev-1',
        expect.objectContaining({
          preset: 'view',
          all_projects: true,
          caps: [Capability.CapView],
        }),
      );
      expect((saved as PublicDevice | null)?.id).toBe('dev-1');
      expect(closed).toBe(true);
    } finally {
      dispose();
      host.remove();
    }
  });

  it('shows a note when no projects are inside the shared folders', async () => {
    spyOn(ShareService, 'ListShareProjects').mockImplementation(() => resolvedCall([]));
    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(
      () => <DevicePermissionsDialog device={makeDevice()} onClose={() => {}} onSaved={() => {}} />,
      host,
    );
    try {
      await flush();
      expect(document.body.textContent).toContain('No projects inside the shared folders yet.');
    } finally {
      dispose();
      host.remove();
    }
  });
});

describe('PermissionsEditor', () => {
  it('reports the recomputed preset through onChange', async () => {
    let latest: unknown = null;
    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(
      () => (
        <PermissionsEditor
          value={{ preset: 'full', all_projects: true, projects: [], caps: presetCaps('full') }}
          projects={PROJECTS}
          onChange={(next) => {
            latest = next;
          }}
        />
      ),
      host,
    );
    try {
      await flush();
      switches()[7]?.click();
      await flush();
      expect(latest).toMatchObject({ preset: 'custom' });
    } finally {
      dispose();
      host.remove();
    }
  });
});
