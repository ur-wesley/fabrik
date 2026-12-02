import { afterEach, beforeEach, describe, expect, it, spyOn } from 'bun:test';
import { render } from 'solid-js/web';
import { Capability } from '../../../bindings/github.com/ur-wesley/fabrik/gui/internal/remoteserver/models';
import { ShareService } from '../../lib/api/services.gen';
import {
  PairRequestModal,
  receivePairRequest,
  receivePairRequestClosed,
  resetPairRequestsForTest,
  type PairRequestPayload,
} from './pair-request-modal';
import { rejectedCall, resetEnvRuntimeForTest, resolvedCall } from './env-test-support';

const flush = async (): Promise<void> => {
  await Promise.resolve();
  await new Promise((resolve) => setTimeout(resolve, 20));
};

const PROJECTS = [{ id: 'p1', title: 'Alpha', repo_path: 'C:/shared/alpha' }];

function request(overrides: Partial<PairRequestPayload> = {}): PairRequestPayload {
  return {
    id: 'req-1',
    device_name: 'Laptop',
    device_id: 'dev-1',
    ip: '192.168.1.5',
    code: '482913',
    expires_at: '2026-12-02T10:02:00Z',
    replaces_device: '',
    ...overrides,
  };
}

function findButton(text: string): HTMLButtonElement | undefined {
  return Array.from(document.body.querySelectorAll('button')).find(
    (b) => b.textContent?.trim() === text,
  );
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

function dialogText(): string {
  return document.body.textContent ?? '';
}

describe('PairRequestModal', () => {
  let host: HTMLDivElement;
  let dispose: () => void;
  let decide: ReturnType<typeof spyOn<typeof ShareService, 'DecidePairRequest'>>;

  beforeEach(() => {
    spyOn(ShareService, 'ListShareProjects').mockImplementation(() => resolvedCall(PROJECTS));
    decide = spyOn(ShareService, 'DecidePairRequest').mockImplementation(() =>
      resolvedCall(undefined),
    );
    host = document.createElement('div');
    document.body.appendChild(host);
    dispose = render(() => <PairRequestModal />, host);
  });

  afterEach(async () => {
    dispose();
    host.remove();
    resetPairRequestsForTest();
    await resetEnvRuntimeForTest();
  });

  it('shows the device, the address, the code and the Work preset by default', async () => {
    receivePairRequest(request());
    await flush();
    expect(dialogText()).toContain('Laptop wants to connect');
    expect(dialogText()).toContain('192.168.1.5 · check that the other screen shows 482 913');
    expect(radio('work').checked).toBe(true);
    expect(findButton('Allow')).toBeDefined();
    expect(findButton('Deny')).toBeDefined();
  });

  it('warns when the request replaces a paired device', async () => {
    receivePairRequest(request({ replaces_device: 'Old laptop' }));
    await flush();
    expect(dialogText()).toContain('This replaces the paired device Old laptop.');
  });

  it('Allow decides with the Work defaults: all projects and the exact Work capabilities', async () => {
    receivePairRequest(request());
    await flush();
    findButton('Allow')?.click();
    await flush();
    expect(decide).toHaveBeenCalledTimes(1);
    const [id, allow, perms] = decide.mock.calls[0] as unknown as [
      string,
      boolean,
      { preset: string; all_projects: boolean; caps: string[] },
    ];
    expect(id).toBe('req-1');
    expect(allow).toBe(true);
    expect(perms.preset).toBe('work');
    expect(perms.all_projects).toBe(true);
    expect(perms.caps).toEqual([
      Capability.CapView,
      Capability.CapChat,
      Capability.CapRun,
      Capability.CapEdit,
      Capability.CapGitWrite,
      Capability.CapAddProjects,
    ]);
  });

  it('Allow with Only these projects sends the picked repo paths, not project ids', async () => {
    receivePairRequest(request());
    await flush();
    radio('only').click();
    await flush();
    expect(findButton('Allow')?.disabled).toBe(true);
    expect(dialogText()).toContain('Pick at least one project');
    document.body
      .querySelector<HTMLInputElement>('input[type="checkbox"][value="C:/shared/alpha"]')
      ?.click();
    await flush();
    expect(findButton('Allow')?.disabled).toBe(false);
    findButton('Allow')?.click();
    await flush();
    const perms = decide.mock.calls[0]?.[2] as unknown as {
      all_projects: boolean;
      projects: string[];
    };
    expect(perms.all_projects).toBe(false);
    expect(perms.projects).toEqual(['C:/shared/alpha']);
  });

  it('a failed decision keeps the request queued with the error inline, and Allow can be retried', async () => {
    decide.mockImplementation(() => rejectedCall(new Error('disk full')));
    receivePairRequest(request());
    await flush();
    findButton('Allow')?.click();
    await flush();
    expect(dialogText()).toContain('wants to connect');
    expect(dialogText()).toContain('Could not answer: disk full');
    expect(findButton('Allow')?.disabled).toBe(false);
  });

  it('a decision the server says is no longer pending drops the request', async () => {
    decide.mockImplementation(() => rejectedCall(new Error('pair request is no longer pending')));
    receivePairRequest(request());
    await flush();
    findButton('Deny')?.click();
    await flush();
    expect(dialogText()).not.toContain('wants to connect');
  });

  it('Deny decides with allow false', async () => {
    receivePairRequest(request());
    await flush();
    findButton('Deny')?.click();
    await flush();
    expect(decide.mock.calls[0]?.[0]).toBe('req-1');
    expect(decide.mock.calls[0]?.[1]).toBe(false);
  });

  it('closes when the closed event arrives for its id', async () => {
    receivePairRequest(request());
    await flush();
    expect(dialogText()).toContain('wants to connect');
    receivePairRequestClosed('req-1');
    await flush();
    expect(dialogText()).not.toContain('wants to connect');
  });

  it('queues simultaneous requests and shows the oldest first', async () => {
    receivePairRequest(request({ id: 'req-a', device_name: 'First' }));
    receivePairRequest(request({ id: 'req-b', device_name: 'Second' }));
    await flush();
    expect(dialogText()).toContain('First wants to connect');
    expect(dialogText()).not.toContain('Second');
    findButton('Deny')?.click();
    await flush();
    expect(dialogText()).toContain('Second wants to connect');
  });
});
