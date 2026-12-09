import { afterEach, beforeEach, describe, expect, it, spyOn } from 'bun:test';
import { Events } from '@wailsio/runtime';
import { fromPromise } from '@ur-wesley/ts-prelude/result';
import { render } from 'solid-js/web';
import { EnvironmentService as BindingEnvironmentService } from '../../../bindings/github.com/ur-wesley/fabrik/gui/index.js';
import type { ForwardedPort } from '../../../bindings/github.com/ur-wesley/fabrik/gui/internal/remoteclient/models';
import { Capability } from '../../../bindings/github.com/ur-wesley/fabrik/gui/internal/remoteserver/models';
import { api } from '../../lib/api';
import { PortForwardService } from '../../lib/api/services.gen';
import { resetPortsStoreForTest } from '../../stores/ports-store';
import {
  makeRemoteActive,
  resetEnvRuntimeForTest,
  resolvedCall,
} from '../environments/env-test-support';
import {
  refreshRemotePermissions,
  resetRemotePermissionsForTest,
} from '../environments/use-remote-permissions';
import { ProviderAuthDialog } from './provider-auth-dialog';

const SESSION_ID = 'pauth-test-1';
const OAUTH_URL =
  'https://claude.ai/oauth/authorize?code=true&client_id=abc-123&response_type=code&redirect_uri=http%3A%2F%2Flocalhost%3A54545%2Fcallback&scope=user%3Ainference&state=state-42';
const LOOPBACK_REDIRECT_URL =
  'https://claude.ai/oauth/authorize?client_id=abc-123&redirect_uri=http%3A%2F%2F127.0.0.1%3A1455%2Fcallback&state=state-42';

type EventHandler = (payload: { data?: unknown }) => void;

const flush = async (): Promise<void> => {
  await Promise.resolve();
  await new Promise((resolve) => setTimeout(resolve, 20));
};

function okResult<T>(value: T) {
  return fromPromise(Promise.resolve(value), (err) =>
    err instanceof Error ? err : new Error(String(err)),
  );
}

function forwardEntry(remotePort: number, localPort = remotePort): ForwardedPort {
  return {
    env_id: 'office',
    remote_port: remotePort,
    remote_host: '127.0.0.1',
    local_port: localPort,
    local_url: `http://127.0.0.1:${localPort}`,
    active_conns: 0,
    created_at: '2026-01-01T00:00:00Z',
  };
}

/** Splits `text` into `size`-character chunks, the way PTY output arrives. */
function chunked(text: string, size: number): string[] {
  const chunks: string[] = [];
  for (let index = 0; index < text.length; index += size) {
    chunks.push(text.slice(index, index + size));
  }
  return chunks;
}

/** Hard-wraps `text` at `width` columns with CRLF, the way a remote CLI prints it. */
function hardWrap(text: string, width = 80): string {
  const lines: string[] = [];
  for (let index = 0; index < text.length; index += width) {
    lines.push(text.slice(index, index + width));
  }
  return lines.join('\r\n');
}

function captureEvents(): Map<string, EventHandler> {
  const handlers = new Map<string, EventHandler>();
  spyOn(Events, 'On').mockImplementation((name: string, cb: (...args: never[]) => unknown) => {
    handlers.set(name, cb as EventHandler);
    return () => undefined;
  });
  return handlers;
}

function emitOutput(handlers: Map<string, EventHandler>, chunk: string): void {
  handlers.get('provider-auth-output')?.({ data: { session_id: SESSION_ID, data: chunk } });
}

function emitPrinted(handlers: Map<string, EventHandler>, text: string, size = 9): void {
  for (const chunk of chunked(text, size)) {
    emitOutput(handlers, chunk);
  }
}

function stubAuthSession(): void {
  spyOn(api, 'canvasStartProviderAuthSession').mockImplementation(() =>
    okResult({
      id: SESSION_ID,
      provider: 'claude',
      mode: 'login',
      status: 'running',
      cols: 80,
      rows: 24,
      created_at: '2026-01-01T00:00:00Z',
    }),
  );
  spyOn(api, 'canvasCloseProviderAuthSession').mockImplementation(() => okResult(true));
  spyOn(api, 'openExternalURL').mockImplementation(() => okResult(true));
}

/** A remote guest holding exactly these capabilities (view is implicit). */
async function remoteWith(caps: Capability[], terminal = false): Promise<void> {
  await makeRemoteActive('office');
  const view = JSON.stringify({
    preset: 'custom',
    all_projects: true,
    projects: [],
    caps: [Capability.CapView, ...caps],
    roots: [],
    terminal,
    device_id: 'dev-1',
    device_name: 'Laptop',
  });
  spyOn(BindingEnvironmentService, 'Invoke').mockImplementation(
    (_env: string, method: string) =>
      resolvedCall(method === '$server.Permissions' ? view : 'null') as never,
  );
  await refreshRemotePermissions();
}

function mountDialog(): { host: HTMLDivElement; dispose: () => void } {
  const host = document.createElement('div');
  document.body.appendChild(host);
  const dispose = render(
    () => (
      <ProviderAuthDialog
        open
        provider="claude"
        title="Claude Code"
        mode="login"
        onClose={() => undefined}
        onCompleted={() => undefined}
      />
    ),
    host,
  );
  return { host, dispose };
}

function loginUrlText(): string | null {
  const node = document.body.querySelector('[data-testid="provider-auth-login-url-text"]');
  return node === null ? null : (node.textContent ?? '').trim();
}

function loopbackNote(): HTMLElement | null {
  return document.body.querySelector<HTMLElement>('[data-testid="provider-auth-loopback"]');
}

function forwardButton(): HTMLButtonElement | null {
  return document.body.querySelector<HTMLButtonElement>(
    '[data-testid="provider-auth-forward-callback"]',
  );
}

beforeEach(() => {
  resetPortsStoreForTest();
  resetRemotePermissionsForTest();
});

afterEach(async () => {
  resetPortsStoreForTest();
  resetRemotePermissionsForTest();
  await resetEnvRuntimeForTest();
  for (const portal of Array.from(document.body.querySelectorAll('[role="dialog"]'))) {
    portal.remove();
  }
});

describe('ProviderAuthDialog login URL detection', () => {
  it('assembles a URL that arrives in chunks and is hard-wrapped at 80 columns', async () => {
    const handlers = captureEvents();
    stubAuthSession();
    const { dispose } = mountDialog();
    try {
      await flush();
      emitPrinted(
        handlers,
        `Opening browser to sign in…\r\n\r\n${hardWrap(OAUTH_URL)}\r\n\r\nPaste the code here: `,
      );
      await flush();
      expect(loginUrlText()).toBe(OAUTH_URL);
    } finally {
      dispose();
    }
  });

  it('ignores ANSI colour and hyperlink escapes, even when a sequence is split across chunks', async () => {
    const handlers = captureEvents();
    stubAuthSession();
    const { dispose } = mountDialog();
    try {
      await flush();
      const styled = `\x1b[1m\x1b[36mOpening\x1b[0m \x1b]8;;${OAUTH_URL}\x07${hardWrap(OAUTH_URL)}\x1b]8;;\x07\r\n`;
      emitOutput(handlers, styled.slice(0, 40));
      // The next chunk starts inside the colour reset: the buffer must keep the raw stream.
      emitPrinted(handlers, styled.slice(40));
      await flush();
      expect(loginUrlText()).toBe(OAUTH_URL);
    } finally {
      dispose();
    }
  });

  it('keeps the finished URL when later output continues on new lines', async () => {
    const handlers = captureEvents();
    stubAuthSession();
    const { dispose } = mountDialog();
    try {
      await flush();
      emitPrinted(handlers, `${hardWrap(OAUTH_URL)}\r\n`);
      await flush();
      emitPrinted(handlers, 'Paste the code here: \r\n');
      await flush();
      expect(loginUrlText()).toBe(OAUTH_URL);
    } finally {
      dispose();
    }
  });

  it('does not treat a loopback callback as the login URL on This machine', async () => {
    const handlers = captureEvents();
    stubAuthSession();
    const { dispose } = mountDialog();
    try {
      await flush();
      emitPrinted(handlers, 'Listening on http://127.0.0.1:1455/callback\r\n');
      await flush();
      expect(loginUrlText()).toBeNull();
      expect(loopbackNote()).toBeNull();
    } finally {
      dispose();
    }
  });
});

describe('ProviderAuthDialog remote loopback callback', () => {
  it('explains the unreachable loopback and forwards it with CapPortForward', async () => {
    const handlers = captureEvents();
    await remoteWith([Capability.CapMachineSetup, Capability.CapPortForward]);
    stubAuthSession();
    const forwardCall = spyOn(PortForwardService, 'Forward').mockImplementation(() =>
      resolvedCall(forwardEntry(1455)),
    );
    const { dispose } = mountDialog();
    try {
      await flush();
      emitPrinted(handlers, 'Open in browser: http://127.0.0.1:1455/callback?code=abc\r\n');
      await flush();
      const note = loopbackNote();
      expect(note).not.toBeNull();
      expect(note?.textContent).toContain('127.0.0.1:1455');
      expect(note?.textContent).toContain('cannot reach');
      const button = forwardButton();
      expect(button?.textContent).toContain('Forward callback port :1455');
      button?.click();
      await flush();
      expect(forwardCall).toHaveBeenCalledWith('office', 1455, 1455, 'OAuth callback');
      const forwarded = document.body.querySelector(
        '[data-testid="provider-auth-callback-forwarded"]',
      );
      expect(forwarded?.textContent).toContain('http://127.0.0.1:1455');
      expect(forwardButton()).toBeNull();
    } finally {
      dispose();
    }
  });

  it('reads the port out of an encoded redirect_uri beside the login URL', async () => {
    const handlers = captureEvents();
    await remoteWith([Capability.CapMachineSetup, Capability.CapPortForward]);
    stubAuthSession();
    const { dispose } = mountDialog();
    try {
      await flush();
      emitPrinted(handlers, `${hardWrap(LOOPBACK_REDIRECT_URL)}\r\n\r\n`);
      await flush();
      expect(loginUrlText()).toBe(LOOPBACK_REDIRECT_URL);
      expect(loopbackNote()?.textContent).toContain('127.0.0.1:1455');
      expect(forwardButton()).not.toBeNull();
    } finally {
      dispose();
    }
  });

  it('keeps the note but hides the forward button without CapPortForward', async () => {
    const handlers = captureEvents();
    await remoteWith([Capability.CapMachineSetup]);
    stubAuthSession();
    const { dispose } = mountDialog();
    try {
      await flush();
      emitPrinted(handlers, 'Listening on http://localhost:1455/callback\r\n');
      await flush();
      expect(loopbackNote()?.textContent).toContain('127.0.0.1:1455');
      expect(forwardButton()).toBeNull();
    } finally {
      dispose();
    }
  });
});
