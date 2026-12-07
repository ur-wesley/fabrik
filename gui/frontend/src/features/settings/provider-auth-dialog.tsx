import { Events } from '@wailsio/runtime';
import { FitAddon, Terminal } from 'ghostty-web';
import { Show, createEffect, createSignal, onCleanup, splitProps, type JSX } from 'solid-js';
import { toast } from 'solid-sonner';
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
import { isDarkTheme } from '../../lib/theme';
import { cn } from '../../lib/utils';
import {
  TERMINAL_FONT_FAMILY,
  ensureGhosttyReady,
  resolveGhosttyTheme,
} from '../terminal/ghostty-loader';
import { installTerminalLinkProviders } from '../terminal/terminal-keybindings';

const URL_PATTERN = /https:\/\/[^\s)"'<>]+/u;
// eslint-disable-next-line no-control-regex -- strips VT/OSC escape sequences before extracting login URLs
const ANSI_ESCAPE_PATTERN = /\x1b\][^\x07\x1b]*(?:\x07|\x1b\\)|\x1b\[[0-9;?]*[ -/]*[@-~]/gu;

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
  const [outputText, setOutputText] = createSignal('');
  const [termReady, setTermReady] = createSignal(false);

  let hostEl: HTMLDivElement | undefined;
  let term: Terminal | undefined;
  let fitAddon: FitAddon | undefined;
  let unsubscribers: Array<() => void> = [];
  let completedCalled = false;
  let disposed = false;
  let activeId: string | null = null;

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

  const maybeDetectUrl = (chunk: string): void => {
    const clean = chunk.replace(ANSI_ESCAPE_PATTERN, '');
    const match = URL_PATTERN.exec(clean);
    if (match !== null) {
      setLoginUrl(match[0]);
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
    setOutputText('');
    setLoadError(null);
    setStarting(true);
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
            <div class="surface-banner flex flex-wrap items-center justify-between gap-2 rounded-card border border-line px-3 py-2">
              <span class="min-w-0 flex-1 truncate text-body text-fg">
                <TruncateTooltip title={loginUrl() ?? ''} triggerClass="block truncate">
                  {loginUrl()}
                </TruncateTooltip>
              </span>
              <Button type="button" variant="secondary" size="sm" onClick={openLoginUrl}>
                <span class="i-mdi-open-in-new size-4" aria-hidden="true" />
                <span>Open login URL</span>
              </Button>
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
