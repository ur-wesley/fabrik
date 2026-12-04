import { afterEach, beforeEach, describe, expect, it, spyOn } from 'bun:test';
import { render } from 'solid-js/web';
import { Capability } from '../../../bindings/github.com/ur-wesley/fabrik/gui/internal/remoteserver/models';
import { EnvironmentService, ShareService } from '../../lib/api/services.gen';
import { ShareSettingsPane } from './share-settings';
import { resetEnvironmentsStoreForTest } from './use-environments';
import {
  localEnvView,
  makeRemoteActive,
  resetEnvRuntimeForTest,
  resolvedCall,
  shareStateView,
} from './env-test-support';

const flush = async (): Promise<void> => {
  await Promise.resolve();
  await new Promise((resolve) => setTimeout(resolve, 20));
};

function stubShareReads(state: ReturnType<typeof shareStateView>): void {
  spyOn(ShareService, 'GetShareState').mockImplementation(() => resolvedCall(state));
  spyOn(ShareService, 'SuggestedAddrs').mockImplementation(() =>
    resolvedCall(['192.168.1.20:7443', '10.0.0.5:7443']),
  );
  spyOn(ShareService, 'ListDevices').mockImplementation(() => resolvedCall([]));
}

describe('ShareSettingsPane', () => {
  beforeEach(() => {
    resetEnvironmentsStoreForTest();
    spyOn(EnvironmentService, 'List').mockImplementation(() => resolvedCall([localEnvView()]));
  });

  afterEach(async () => {
    resetEnvironmentsStoreForTest();
    await resetEnvRuntimeForTest();
  });

  it('turns sharing on through SetSharing with the selected address', async () => {
    stubShareReads(shareStateView());
    const setSharing = spyOn(ShareService, 'SetSharing').mockImplementation(() =>
      resolvedCall(shareStateView({ enabled: true, running: true, addr: '192.168.1.20:7443' })),
    );
    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(() => <ShareSettingsPane />, host);
    try {
      await flush();
      // The first switch in the pane is "Share this machine".
      const toggle = host.querySelector<HTMLInputElement>('[role="switch"]');
      if (toggle === null) {
        throw new Error('sharing switch missing');
      }
      toggle.click();
      await flush();
      expect(setSharing).toHaveBeenCalledWith(true, '192.168.1.20:7443');
    } finally {
      dispose();
      host.remove();
    }
  });

  it('keeps Pair a device disabled until sharing is running', async () => {
    stubShareReads(shareStateView({ enabled: false, running: false }));
    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(() => <ShareSettingsPane />, host);
    try {
      await flush();
      const pair = Array.from(host.querySelectorAll('button')).find((b) =>
        b.textContent?.includes('Pair a device'),
      );
      expect(pair?.disabled).toBe(true);
    } finally {
      dispose();
      host.remove();
    }
  });

  it('shows the sharing error in a callout', async () => {
    stubShareReads(shareStateView({ error: 'port 7443 is already in use' }));
    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(() => <ShareSettingsPane />, host);
    try {
      await flush();
      expect(host.querySelector('[role="alert"]')?.textContent).toContain(
        'port 7443 is already in use',
      );
    } finally {
      dispose();
      host.remove();
    }
  });

  it('explains that sharing applies here when a remote environment is active', async () => {
    stubShareReads(shareStateView());
    spyOn(EnvironmentService, 'List').mockImplementation(() =>
      resolvedCall([
        localEnvView(),
        { ...localEnvView(), id: 'office', name: 'Office', local: false },
      ]),
    );
    await makeRemoteActive('office');
    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(() => <ShareSettingsPane />, host);
    try {
      await flush();
      expect(host.textContent).toContain(
        'Sharing settings apply to this machine. Switch to This machine to change them',
      );
    } finally {
      dispose();
      host.remove();
    }
  });

  it('shows the preset badge and an Edit permissions button for each device', async () => {
    stubShareReads(shareStateView());
    spyOn(ShareService, 'ListDevices').mockImplementation(() =>
      resolvedCall([
        {
          id: 'dev-1',
          name: 'Laptop',
          created_at: '2026-01-01T00:00:00Z',
          last_seen_at: '2026-01-02T00:00:00Z',
          last_ip: '',
          permissions: {
            preset: 'work',
            all_projects: true,
            projects: [],
            caps: [
              Capability.CapView,
              Capability.CapChat,
              Capability.CapRun,
              Capability.CapEdit,
              Capability.CapGitWrite,
              Capability.CapAddProjects,
            ],
          },
        },
      ]),
    );
    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(() => <ShareSettingsPane />, host);
    try {
      await flush();
      expect(host.textContent).toContain('Work on projects');
      const edit = Array.from(host.querySelectorAll('button')).find((b) =>
        b.textContent?.includes('Edit permissions'),
      );
      expect(edit).toBeDefined();
    } finally {
      dispose();
      host.remove();
    }
  });

  it('turns port forwarding off through SetSharePortForward', async () => {
    stubShareReads(shareStateView({ enabled: true, running: true, port_forward: true }));
    const setPortForward = spyOn(ShareService, 'SetSharePortForward').mockImplementation(() =>
      resolvedCall(shareStateView({ enabled: true, running: true, port_forward: false })),
    );
    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(() => <ShareSettingsPane />, host);
    try {
      await flush();
      const toggle = host.querySelector<HTMLElement>('[aria-label="Allow port forwarding"]');
      if (toggle === null) {
        throw new Error('port forwarding switch missing');
      }
      toggle.click();
      await flush();
      expect(setPortForward).toHaveBeenCalledWith(false);
    } finally {
      dispose();
      host.remove();
    }
  });

  it('turns discovery off through SetShareDiscovery', async () => {
    stubShareReads(
      shareStateView({ enabled: true, running: true, discovery: true, discovery_active: true }),
    );
    const setDiscovery = spyOn(ShareService, 'SetShareDiscovery').mockImplementation(() =>
      resolvedCall(
        shareStateView({ enabled: true, running: true, discovery: false, discovery_active: false }),
      ),
    );
    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(() => <ShareSettingsPane />, host);
    try {
      await flush();
      const toggle = host.querySelector<HTMLElement>(
        '[aria-label="Let other machines find this one"]',
      );
      if (toggle === null) {
        throw new Error('discovery switch missing');
      }
      toggle.click();
      await flush();
      expect(setDiscovery).toHaveBeenCalledWith(false);
    } finally {
      dispose();
      host.remove();
    }
  });

  it('says discovery is unavailable when its port is in use', async () => {
    stubShareReads(
      shareStateView({ enabled: true, running: true, discovery: true, discovery_active: false }),
    );
    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(() => <ShareSettingsPane />, host);
    try {
      await flush();
      expect(host.textContent).toContain('Discovery unavailable (port 7421 in use)');
    } finally {
      dispose();
      host.remove();
    }
  });

  it('does not report discovery unavailable while sharing is off', async () => {
    stubShareReads(shareStateView({ enabled: false, running: false, discovery: true }));
    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(() => <ShareSettingsPane />, host);
    try {
      await flush();
      expect(host.textContent).not.toContain('Discovery unavailable');
    } finally {
      dispose();
      host.remove();
    }
  });
});
