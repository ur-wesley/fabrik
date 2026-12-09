/* oxlint-disable eslint/max-lines -- the auth dialog owns PTY boot, streamed login-URL detection and the remote loopback hand-off in one cohesive component. */
import { Events } from '@wailsio/runtime';
import { FitAddon, Terminal } from 'ghostty-web';
import { Show, createEffect, createSignal, onCleanup, splitProps, type JSX } from 'solid-js';
import { toast } from 'solid-sonner';
import { Capability } from '../../../bindings/github.com/ur-wesley/fabrik/gui/internal/remoteserver/models';
import { TruncateTooltip } from '../../components/ui/action-tooltip';
import { Badge } from '../../components/ui/badge';
import { Button } from '../../components/ui/button';
import {
  Dialog,
  DialogBody,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '../../components/ui/dialog';
import { Spinner } from '../../components/ui/spinner';
import { api } from '../../lib/api';
import { isLocalEnv } from '../../lib/api/env-runtime';
import { isDarkTheme } from '../../lib/theme';
import { cn } from '../../lib/utils';
import { usePortsStore } from '../../stores/ports-store';
import { useRemotePermissions } from '../environments/use-remote-permissions';
import {
  TERMINAL_FONT_FAMILY,
  ensureGhosttyReady,
  resolveGhosttyTheme,
} from '../terminal/ghostty-loader';
import { installTerminalLinkProviders } from '../terminal/terminal-keybindings';

// A URL never contains whitespace, quotes, brackets or control characters. A lone ESC left at a
// chunk boundary therefore ends the URL instead of becoming part of it.
// eslint-disable-next-line no-control-regex -- excludes control characters from the login URL
const URL_PATTERN = /https?:\/\/[^\s"'<>)\]\x00-\x1f\x7f]+/gu;
const LOOPBACK_HOSTS: readonly string[] = ['localhost', '127.0.0.1', '[::1]'];
// The remote CLI prints its own loopback callback, raw or percent-encoded inside redirect_uri.
const LOOPBACK_CALLBACK_PATTERNS: readonly RegExp[] = [
  /http:\/\/(?:127\.0\.0\.1|localhost):(\d{1,5})/iu,
  /http%3A%2F%2F(?:127(?:%2E|\.)0(?:%2E|\.)0(?:%2E|\.)1|localhost)%3A(\d{1,5})/iu,
];
const TRAILING_URL_PUNCTUATION = /[.,;:]+$/u;
// CSI (colour) and OSC (hyperlinks, titles) sequences sit inside a printed login URL.
// eslint-disable-next-line no-control-regex -- strips CSI escape sequences from the login URL
const ANSI_CSI_PATTERN = /\x1b\[[0-9;?]*[ -/]*[@-~]/gu;
// eslint-disable-next-line no-control-regex -- strips OSC escape sequences from the login URL
const ANSI_OSC_PATTERN = /\x1b\][^\x07\x1b]*(\x07|\x1b\\)/gu;
// Only the tail of the stream can still hold a URL that has not been printed yet.
const AUTH_STREAM_LIMIT = 24_000;
// The PTY runs at 80 columns; a line filled near that width was wrapped, not ended.
const HARD_WRAP_MIN_COLUMN = 72;

/** Strips colour/hyperlink escapes and carriage returns from a raw PTY chunk. */
function normalizeStreamText(raw: string): string {
  return raw.replace(ANSI_CSI_PATTERN, '').replace(ANSI_OSC_PATTERN, '').replace(/\r/gu, '');
}

/** Rejoins lines the remote CLI hard-wrapped at its own terminal width. */
function unwrapHardWrappedLines(text: string): string {
  const lines = text.split('\n');
  let joined = lines[0] ?? '';
  for (let index = 1; index < lines.length; index += 1) {
    const previous = lines[index - 1] ?? '';
    const line = lines[index] ?? '';
    const wrapped = previous.length >= HARD_WRAP_MIN_COLUMN && !/^\s/u.test(line);
    joined = wrapped ? `${joined}${line}` : `${joined}\n${line}`;
  }
  return joined;
}

/** Keeps the streamed login buffer bounded; a URL older than this is no longer interesting. */
function boundStreamBuffer(text: string): string {
  return text.length > AUTH_STREAM_LIMIT ? text.slice(text.length - AUTH_STREAM_LIMIT) : text;
}

interface DetectedUrl {
  readonly url: string;
  /** False while the URL still touches the end of the stream, so more characters may follow. */
  readonly complete: boolean;
}

/** The host of a URL that may still be arriving, without scheme, port, path or query. */
function urlHost(url: string): string {
  const rest = url.replace(/^https?:\/\//iu, '');
  if (rest.startsWith('[')) {
    const end = rest.indexOf(']');
    return (end === -1 ? rest : rest.slice(0, end + 1)).toLowerCase();
  }
  return (rest.split(/[/:?#]/u)[0] ?? '').toLowerCase();
}

/**
 * Whether a URL points at the loopback of the machine printing it. Prefixes count: a host that is
 * still arriving ("127.0.0", "localho") must not be offered as a login URL either.
 */
function isLoopbackCandidate(url: string): boolean {
  const host = urlHost(url);
  if (host === '' || host.startsWith('127.')) {
    return true;
  }
  return LOOPBACK_HOSTS.some((known) => known.startsWith(host));
}

/** The first login URL in a normalized stream, skipping loopback callback addresses. */
function firstLoginUrl(text: string): DetectedUrl | null {
  for (const match of text.matchAll(URL_PATTERN)) {
    const url = match[0].replace(TRAILING_URL_PUNCTUATION, '');
    if (url === '' || isLoopbackCandidate(url)) {
      continue;
    }
    const end = (match.index ?? 0) + match[0].length;
    return { url, complete: end < text.length };
  }
  return null;
}

/** The port of the first loopback OAuth callback URL in a normalized stream. */
function loopbackCallbackPort(text: string): number | null {
  let found: { readonly at: number; readonly port: number } | null = null;
  for (const pattern of LOOPBACK_CALLBACK_PATTERNS) {
    const match = pattern.exec(text);
    if (match === null) {
      continue;
    }
    const port = Number(match[1]);
    if (!Number.isInteger(port) || port < 1 || port > 65_535) {
      continue;
    }
    if (found === null || match.index < found.at) {
      found = { at: match.index, port };
    }
  }
  return found === null ? null : found.port;
}

function isRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === 'object' && value !== null;
}

function parsePayloadData(payload: unknown): Record<string, unknown> | null {
  if (isRecord(payload)) {
    const nested = payload['data'];
    if (isRecord(nested)) {
      return nested;
    }
    return payload;
  }
  return null;
}

function asString(value: unknown): string {
  return typeof value === 'string' ? value : '';
}

function closeAuthSession(id: string | null): void {
  if (id === null || id === '') {
    return;
  }
  void api.canvasCloseProviderAuthSession(id);
}

export function ProviderAuthDialog(props: {
  readonly open: boolean;
  readonly provider: string;
  readonly title: string;
  readonly mode: 'login' | 'logout';
  readonly onClose: () => void;
  readonly onCompleted: () => void;
}): JSX.Element {
  const [local] = splitProps(props, [
    'open',
    'provider',
    'title',
    'mode',
    'onClose',
    'onCompleted',
  ]);

  const [sessionId, setSessionId] = createSignal<string | null>(null);
  const [starting, setStarting] = createSignal(false);
  const [loadError, setLoadError] = createSignal<string | null>(null);
  const [sessionStatus, setSessionStatus] = createSignal<string>('running');
  const [exitCode, setExitCode] = createSignal<number | null>(null);
  const [loginUrl, setLoginUrl] = createSignal<string | null>(null);
  const [callbackPort, setCallbackPort] = createSignal<number | null>(null);
  const [outputText, setOutputText] = createSignal('');
  const [termReady, setTermReady] = createSignal(false);
  const [forwarding, setForwarding] = createSignal(false);
  const [forwardedPort, setForwardedPort] = createSignal<number | null>(null);
  const perms = useRemotePermissions();
  const ports = usePortsStore();

  let hostEl: HTMLDivElement | undefined;
  let term: Terminal | undefined;
  let fitAddon: FitAddon | undefined;
  let unsubscribers: Array<() => void> = [];
  let completedCalled = false;
  let disposed = false;
  let activeId: string | null = null;
  // The raw PTY tail, so a URL split across chunks (or escapes) is still assembled.
  let streamBuffer = '';
  let shownUrl: string | null = null;
  let shownUrlComplete = false;

  const modeLabel = (): string => (local.mode === 'login' ? 'Login' : 'Logout');

  const cleanupTerminal = (): void => {
    for (const unsub of unsubscribers) {
      try {
        unsub();
      } catch {
        // No-op: test runtime without Wails bus.
      }
    }
    unsubscribers = [];
    try {
      fitAddon?.dispose();
    } catch {
      // No-op.
    }
    try {
      term?.dispose();
    } catch {
      // No-op.
    }
    fitAddon = undefined;
    term = undefined;
    setTermReady(false);
    hostEl?.replaceChildren();
  };

  /**
   * Shows the first login URL in the accumulated stream. A URL that still sits at the end of the
   * buffer may be completed by the next chunk, so it may only grow; a finished one is final and
   * is never re-emitted.
   */
  const emitLoginUrl = (found: DetectedUrl | null): void => {
    if (found === null) {
      return;
    }
    if (shownUrl === null) {
      setLoginUrl(found.url);
      shownUrl = found.url;
      shownUrlComplete = found.complete;
      return;
    }
    if (shownUrlComplete || !found.url.startsWith(shownUrl) || found.url === shownUrl) {
      return;
    }
    setLoginUrl(found.url);
    shownUrl = found.url;
    shownUrlComplete = found.complete;
  };

  const maybeDetectUrl = (chunk: string): void => {
    streamBuffer = boundStreamBuffer(streamBuffer + chunk);
    const text = unwrapHardWrappedLines(normalizeStreamText(streamBuffer));
    emitLoginUrl(firstLoginUrl(text));
    if (!isLocalEnv()) {
      const port = loopbackCallbackPort(text);
      if (port !== null) {
        setCallbackPort(port);
      }
    }
  };

  /** The forwarded local URL of the detected callback port, once a forward is in place. */
  const forwardedCallbackUrl = (): string | null => {
    const port = forwardedPort();
    if (port === null) {
      return null;
    }
    const entry = ports.forwards().find((item) => item.remote_port === port);
    if (entry === undefined) {
      return null;
    }
    return entry.local_url !== '' ? entry.local_url : `http://127.0.0.1:${entry.local_port}`;
  };

  const forwardCallbackPort = async (): Promise<void> => {
    const port = callbackPort();
    if (port === null || forwarding()) {
      return;
    }
    setForwarding(true);
    try {
      // The ports store toasts its own failure, so a failed forward just keeps the button.
      if (await ports.forward(port, port, 'OAuth callback')) {
        setForwardedPort(port);
      }
    } finally {
      setForwarding(false);
    }
  };

  const appendFallbackOutput = (chunk: string): void => {
    setOutputText((prev) => {
      const next = prev + chunk;
      return next.length > 64_000 ? next.slice(next.length - 64_000) : next;
    });
  };

  const handleOutputChunk = (id: string, chunk: string): void => {
    if (activeId !== null && id !== activeId) {
      return;
    }
    maybeDetectUrl(chunk);
    appendFallbackOutput(chunk);
    try {
      term?.write(chunk);
    } catch {
      // No-op: terminal not booted (unit tests).
    }
  };

  const subscribeEvents = (): {
    readonly bindSession: (id: string) => void;
  } => {
    const bufferedOutput = new Map<string, string[]>();
    const bufferedState = new Map<string, { status: string; exitCode: number | null }>();

    const applyOutput = (sid: string, chunk: string): void => {
      if (activeId === null) {
        if (sid !== '') {
          const list = bufferedOutput.get(sid) ?? [];
          list.push(chunk);
          bufferedOutput.set(sid, list);
        }
        return;
      }
      if (sid !== '' && sid !== activeId) {
        return;
      }
      handleOutputChunk(activeId, chunk);
    };

    const applyState = (sid: string, status: string, code: number | null): void => {
      if (activeId === null) {
        if (sid !== '') {
          bufferedState.set(sid, { status, exitCode: code });
        }
        return;
      }
      if (sid !== '' && sid !== activeId) {
        return;
      }
      if (status !== '') {
        setSessionStatus(status);
      }
      if (code !== null) {
        setExitCode(code);
      }
    };

    try {
      const offOutput = Events.On('provider-auth-output', (payload: { data?: unknown }) => {
        const data = parsePayloadData(payload?.data);
        if (data === null) {
          return;
        }
        applyOutput(asString(data['session_id']), asString(data['data']));
      });
      unsubscribers.push(offOutput);
    } catch {
      // No-op: unit tests without Wails bus.
    }
    try {
      const offState = Events.On('provider-auth-state', (payload: { data?: unknown }) => {
        const data = parsePayloadData(payload?.data);
        if (data === null) {
          return;
        }
        const session = data['session'];
        if (!isRecord(session)) {
          return;
        }
        const rawExit = session['exit_code'];
        const code = typeof rawExit === 'number' && Number.isFinite(rawExit) ? rawExit : null;
        applyState(asString(session['id']), asString(session['status']), code);
      });
      unsubscribers.push(offState);
    } catch {
      // No-op: unit tests without Wails bus.
    }

    return {
      bindSession: (id: string) => {
        activeId = id;
        const chunks = bufferedOutput.get(id);
        bufferedOutput.clear();
        if (chunks !== undefined) {
          for (const chunk of chunks) {
            handleOutputChunk(id, chunk);
          }
        }
        const st = bufferedState.get(id);
        bufferedState.clear();
        if (st !== undefined) {
          if (st.status !== '') {
            setSessionStatus(st.status);
          }
          if (st.exitCode !== null) {
            setExitCode(st.exitCode);
          }
        }
      },
    };
  };

  const bootTerminal = async (id: string): Promise<void> => {
    try {
      await ensureGhosttyReady();
    } catch {
      // Happy-dom unit tests have no WASM: keep the PTY session alive and show streamed text.
      return;
    }
    if (disposed || hostEl === undefined) {
      return;
    }
    // Ghostty needs a measurable host; the dialog content is laid out by the time we boot.
    if (hostEl.clientWidth === 0 && hostEl.clientHeight === 0) {
      await new Promise((resolve) => setTimeout(resolve, 30));
      if (disposed || hostEl === undefined) {
        return;
      }
    }
    try {
      hostEl.replaceChildren();
      term = new Terminal({
        fontSize: 13,
        fontFamily: TERMINAL_FONT_FAMILY,
        theme: resolveGhosttyTheme(isDarkTheme()),
      });
      fitAddon = new FitAddon();
      term.loadAddon(fitAddon);
      term.open(hostEl);
      fitAddon.fit();
      installTerminalLinkProviders(term, {
        onOpenExternalUrl: (url) => {
          void api.openExternalURL(url);
        },
      });
      const buffered = outputText();
      if (buffered !== '') {
        term.write(buffered);
        term.scrollToBottom();
      }
      term.onData((data) => {
        void api.canvasWriteProviderAuthSession(id, data);
      });
      term.onResize(({ cols, rows }) => {
        void api.canvasResizeProviderAuthSession(id, cols, rows);
      });
      void api.canvasResizeProviderAuthSession(id, term.cols, term.rows);
      const onWindowResize = (): void => {
        fitAddon?.fit();
      };
      window.addEventListener('resize', onWindowResize);
      unsubscribers.push(() => {
        window.removeEventListener('resize', onWindowResize);
      });
      term.focus();
      setTermReady(true);
    } catch (err) {
      setLoadError(err instanceof Error ? err.message : String(err));
    }
  };

  const boot = async (provider: string, mode: 'login' | 'logout'): Promise<void> => {
    cleanupTerminal();
    completedCalled = false;
    activeId = null;
    setTermReady(false);
    setSessionId(null);
    setSessionStatus('running');
    setExitCode(null);
    setLoginUrl(null);
    setCallbackPort(null);
    setForwardedPort(null);
    setForwarding(false);
    setOutputText('');
    setLoadError(null);
    setStarting(true);
    streamBuffer = '';
    shownUrl = null;
    shownUrlComplete = false;
    const sub = subscribeEvents();
    try {
      const res = await api.canvasStartProviderAuthSession(provider, mode, 80, 24);
      if (disposed) {
        if (res.isOk()) {
          closeAuthSession(res.value.id);
        }
        return;
      }
      if (res.isErr()) {
        setLoadError(res.error.message);
        toast.error(`Failed to start ${mode}: ${res.error.message}`);
        return;
      }
      setSessionId(res.value.id);
      sub.bindSession(res.value.id);
      await bootTerminal(res.value.id);
    } finally {
      if (!disposed) {
        setStarting(false);
      }
    }
  };

  createEffect(() => {
    if (local.open) {
      disposed = false;
      void boot(local.provider, local.mode);
    } else {
      const id = sessionId();
      if (id !== null && sessionStatus() !== 'exited') {
        closeAuthSession(id);
      }
      activeId = null;
      cleanupTerminal();
      setSessionId(null);
    }
  });

  createEffect(() => {
    if (local.open && sessionStatus() === 'exited' && !completedCalled) {
      completedCalled = true;
      local.onCompleted();
    }
  });

  onCleanup(() => {
    disposed = true;
    const id = sessionId();
    if (id !== null && sessionStatus() !== 'exited') {
      closeAuthSession(id);
    }
    activeId = null;
    cleanupTerminal();
  });

  const openLoginUrl = (): void => {
    const url = loginUrl();
    if (url === null) {
      return;
    }
    void api.openExternalURL(url).then((res) => {
      if (res.isErr()) {
        toast.error(res.error.message);
      }
    });
  };

  const exited = (): boolean => sessionStatus() === 'exited';
  const exitOk = (): boolean => exited() && (exitCode() ?? -1) === 0;

  return (
    <Dialog
      open={local.open}
      onOpenChange={(next) => {
        if (!next) {
          local.onClose();
        }
      }}
    >
      <DialogContent size="lg" height="h-[min(40rem,88vh)]">
        <DialogHeader>
          <DialogTitle>
            {local.title} {modeLabel()}
          </DialogTitle>
          <DialogDescription>
            Interactive {local.mode} session via the {local.provider} CLI. Complete the prompts in
            the terminal below.
          </DialogDescription>
        </DialogHeader>
        <DialogBody class="flex flex-col gap-3">
          <Show when={loginUrl() !== null && !exited()}>
            <div
              data-testid="provider-auth-login-url"
              class="surface-banner flex flex-wrap items-center justify-between gap-2 rounded-card border border-line px-3 py-2"
            >
              <span class="min-w-0 flex-1 truncate text-body text-fg">
                <TruncateTooltip title={loginUrl() ?? ''} triggerClass="block truncate">
                  <span data-testid="provider-auth-login-url-text">{loginUrl()}</span>
                </TruncateTooltip>
              </span>
              <Button type="button" variant="secondary" size="sm" onClick={openLoginUrl}>
                <span class="i-mdi-open-in-new size-4" aria-hidden="true" />
                <span>Open login URL</span>
              </Button>
            </div>
          </Show>
          <Show when={callbackPort() !== null && !exited()}>
            <div
              data-testid="provider-auth-loopback"
              class="flex flex-wrap items-center justify-between gap-2 rounded-card border border-line bg-sunken px-3 py-2"
            >
              <span class="min-w-0 flex-1 text-meta text-muted">
                The {local.provider} CLI waits for the OAuth callback on 127.0.0.1:{callbackPort()}{' '}
                of the remote machine. A browser on this machine cannot reach that loopback address.
              </span>
              <Show when={perms.can(Capability.CapPortForward)}>
                <Show
                  when={forwardedCallbackUrl() !== null}
                  fallback={
                    <Button
                      type="button"
                      variant="secondary"
                      size="sm"
                      disabled={forwarding()}
                      onClick={() => void forwardCallbackPort()}
                      data-testid="provider-auth-forward-callback"
                    >
                      <span class="i-mdi-lan-connect size-4" aria-hidden="true" />
                      <span>Forward callback port :{callbackPort()}</span>
                    </Button>
                  }
                >
                  <span
                    class="text-meta text-success"
                    data-testid="provider-auth-callback-forwarded"
                  >
                    Callback forwarded to {forwardedCallbackUrl()}
                  </span>
                </Show>
              </Show>
            </div>
          </Show>
          <Show when={exited()}>
            <div
              class={cn(
                'flex flex-wrap items-center gap-2 rounded-card border border-line px-3 py-2 text-body',
                exitOk() ? 'bg-success/10 text-success' : 'bg-danger/10 text-danger',
              )}
              role="status"
            >
              <Badge variant={exitOk() ? 'success' : 'danger'}>Exit code {exitCode() ?? '?'}</Badge>
              <span>{exitOk() ? 'Authentication updated' : 'Session ended with an error'}</span>
            </div>
          </Show>
          <Show when={starting()}>
            <div class="flex items-center gap-2 text-meta text-muted">
              <Spinner size="md" />
              <span>Starting {local.mode} session…</span>
            </div>
          </Show>
          <Show when={loadError() !== null}>
            <p class="text-meta text-danger" role="alert">
              {loadError()}
            </p>
          </Show>
          <div
            ref={(el) => {
              hostEl = el;
            }}
            data-testid="provider-auth-terminal"
            class="min-h-64 flex-1 overflow-hidden rounded-card border border-line bg-base"
            aria-label={`${local.title} ${modeLabel()} terminal`}
          />
          <Show when={!termReady() && outputText() !== ''}>
            <pre class="max-h-64 overflow-auto rounded-control border border-line bg-panel p-2.5 text-code whitespace-pre-wrap text-fg">
              {outputText()}
            </pre>
          </Show>
        </DialogBody>
        <DialogFooter>
          <Button type="button" variant="secondary" size="sm" onClick={() => local.onClose()}>
            {exited() ? 'Done' : 'Close'}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}
