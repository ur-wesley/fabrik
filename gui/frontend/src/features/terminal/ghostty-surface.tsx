/* oxlint-disable eslint/max-lines -- One pane owns its Ghostty boot, resize, focus and replay effects; splitting them would scatter a single lifecycle. */
import { FitAddon, Terminal } from 'ghostty-web';
import { Events } from '@wailsio/runtime';
import {
  Show,
  createEffect,
  createSignal,
  onCleanup,
  onMount,
  splitProps,
  untrack,
  type JSX,
} from 'solid-js';
import { toast } from 'solid-sonner';
import { Badge } from '../../components/ui/badge';
import { Button } from '../../components/ui/button';
import { FastTip } from '../../components/ui/action-tooltip';
import { api } from '../../lib/api';
import { ENV_RESYNC_EVENT } from '../../lib/env-events';
import { isDarkTheme } from '../../lib/theme';
import { cn, trackSignals } from '../../lib/utils';
import { useTerminalStore } from '../../stores/terminal-store';
import { attachSessionOutput } from '../../stores/terminal-store/adoption';
import { TERMINAL_FONT_FAMILY, ensureGhosttyReady, resolveGhosttyTheme } from './ghostty-loader';
import {
  copyTerminalSelection,
  handleTerminalClipboardKey,
  installTerminalLinkProviders,
  pasteIntoTerminal,
} from './terminal-keybindings';
import { TerminalPaneContextMenu } from './terminal-pane-context-menu';
import { TerminalPaneHeader } from './terminal-pane-header';
import { TerminalSearchBar } from './terminal-search-bar';
import { Spinner } from '../../components/ui/spinner';

export interface GhosttySurfaceProps {
  readonly sessionId: string;
  readonly repoPath: string;
  readonly active: boolean;
  readonly focused: boolean;
  readonly isSplit?: boolean;
  readonly canSplit?: boolean;
  readonly onFocusPane: () => void;
  readonly onRestart: () => void;
  readonly onClosePane?: () => void;
  readonly onSplitRight?: () => void;
  readonly onSplitDown?: () => void;
  readonly onToggleSplitDirection?: () => void;
  readonly onSendInterrupt?: () => void;
  readonly onOpenFile?: (fileRef: string) => void;
  readonly class?: string;
}

export function GhosttySurface(props: GhosttySurfaceProps): JSX.Element {
  const [local] = splitProps(props, [
    'sessionId',
    'repoPath',
    'active',
    'focused',
    'isSplit',
    'canSplit',
    'onFocusPane',
    'onRestart',
    'onClosePane',
    'onSplitRight',
    'onSplitDown',
    'onToggleSplitDirection',
    'onSendInterrupt',
    'onOpenFile',
    'class',
  ]);
  const store = useTerminalStore();

  const [ready, setReady] = createSignal(false);
  const [loadError, setLoadError] = createSignal<string | null>(null);
  const [searchOpen, setSearchOpen] = createSignal(false);
  const [scrolledUp, setScrolledUp] = createSignal(false);
  const isDark = isDarkTheme;
  const [termInstance, setTermInstance] = createSignal<Terminal | undefined>(undefined);
  const [sizeBadge, setSizeBadge] = createSignal<string | null>(null);

  const ghosttyTheme = () => resolveGhosttyTheme(isDark());

  let hostEl: HTMLDivElement | undefined;
  let fitAddon: FitAddon | undefined;
  let fitRaf = 0;
  let fitTrailTimer = 0;
  let sizeBadgeTimer = 0;

  const session = () => store.sessionById(local.sessionId);

  const shellIcon = (): string => {
    const sess = session();
    if (sess === null) {
      return 'i-mdi-console';
    }
    return store.shells().find((sh) => sh.id === sess.shell_id)?.icon ?? 'i-mdi-console';
  };

  const handleCopySelection = (): void => {
    const term = termInstance();
    if (term !== undefined) {
      copyTerminalSelection(term);
    }
  };

  const handlePasteClipboard = (): void => {
    const term = termInstance();
    if (term !== undefined) {
      pasteIntoTerminal(term, (msg) => {
        toast.error(msg);
      });
    }
  };

  const showDimensions = (cols: number, rows: number): void => {
    setSizeBadge(`${cols} × ${rows}`);
    if (sizeBadgeTimer !== 0) {
      window.clearTimeout(sizeBadgeTimer);
    }
    sizeBadgeTimer = window.setTimeout(() => {
      sizeBadgeTimer = 0;
      setSizeBadge(null);
    }, 900);
  };

  const runFitNow = (): void => {
    if (!local.active || fitAddon === undefined) {
      return;
    }
    fitAddon.fit();
  };

  const scheduleFit = (): void => {
    if (!local.active || fitAddon === undefined) {
      return;
    }
    if (fitRaf !== 0) {
      window.cancelAnimationFrame(fitRaf);
    }
    fitRaf = window.requestAnimationFrame(() => {
      fitRaf = 0;
      runFitNow();
    });
    // Trailing-edge fit catches events that fired inside FitAddon's 50ms _isResizing guard.
    if (fitTrailTimer !== 0) {
      window.clearTimeout(fitTrailTimer);
    }
    fitTrailTimer = window.setTimeout(() => {
      fitTrailTimer = 0;
      runFitNow();
    }, 65);
  };

  const onWindowResize = (): void => scheduleFit();

  onMount(() => {
    const sessionId = local.sessionId;
    let disposed = false;
    let resizeObserver: ResizeObserver | undefined;
    let unsubOutput: (() => void) | undefined;
    let term: Terminal | undefined;
    window.addEventListener('resize', onWindowResize);

    const boot = async (): Promise<void> => {
      try {
        await ensureGhosttyReady();
        if (disposed || hostEl === undefined) {
          return;
        }
        const currentPrefs = store.prefs();
        hostEl.replaceChildren();
        term = new Terminal({
          fontSize: currentPrefs.fontSize,
          fontFamily: TERMINAL_FONT_FAMILY,
          cursorStyle: currentPrefs.cursorStyle,
          cursorBlink: currentPrefs.cursorBlink,
          scrollback: currentPrefs.scrollback,
          theme: ghosttyTheme(),
        });
        fitAddon = new FitAddon();
        term.loadAddon(fitAddon);
        term.open(hostEl);
        fitAddon.fit();

        installTerminalLinkProviders(term, {
          onOpenExternalUrl: (url) => {
            void api.openExternalURL(url);
          },
          onOpenFile: local.onOpenFile,
        });

        term.attachCustomKeyEventHandler((event) => {
          if (event.type !== 'keydown' || term === undefined) {
            return false;
          }
          return handleTerminalClipboardKey(event, term, store, {
            onOpenSearch: () => {
              setSearchOpen((prev) => !prev);
            },
            onClipboardError: (msg) => {
              toast.error(msg);
            },
          });
        });

        term.onData((data) => {
          void api.terminalWrite(sessionId, data);
        });

        term.onResize(({ cols, rows }) => {
          if (term?.renderer !== undefined && window.devicePixelRatio !== 1) {
            term.renderer.resize(cols, rows);
          }
          void api.terminalResize(sessionId, cols, rows);
          showDimensions(cols, rows);
        });

        // Always sync measured initial cols/rows with backend PTY even if Ghostty stayed at 80x24.
        void api.terminalResize(sessionId, term.cols, term.rows);

        term.onScroll(() => {
          if (term !== undefined) {
            setScrolledUp(term.getViewportY() > 0);
          }
        });

        term.onSelectionChange(() => {
          if (term === undefined || !store.prefs().copyOnSelect) {
            return;
          }
          const sel = term.getSelection();
          if (sel !== '') {
            void navigator.clipboard.writeText(sel);
          }
        });

        // Live output is subscribed before the buffer loads, so nothing is lost, and chunks the
        // buffer already holds are not written twice.
        const attached = await attachSessionOutput({
          subscribe: (listener) => store.subscribeOutput(local.sessionId, listener),
          fetchSnapshot: async () => {
            const snapRes = await api.terminalBufferSnapshot(local.sessionId);
            return snapRes.isOk() ? snapRes.value : { data: '', seq: 0 };
          },
          onReplay: (buffer) => {
            if (term !== undefined) {
              term.write(buffer);
              term.scrollToBottom();
            }
          },
          onLive: (chunk) => {
            if (term === undefined) {
              return;
            }
            const wasAtBottom = term.getViewportY() === 0;
            term.write(chunk);
            if (wasAtBottom) {
              term.scrollToBottom();
            }
          },
          isCancelled: () => disposed,
        });
        if (disposed) {
          attached();
          return;
        }
        unsubOutput = attached;

        resizeObserver = new ResizeObserver(() => scheduleFit());
        resizeObserver.observe(hostEl);

        if (typeof document !== 'undefined' && document.fonts !== undefined) {
          void document.fonts.ready.then(() => {
            if (disposed || term === undefined) {
              return;
            }
            term.renderer?.remeasureFont();
            scheduleFit();
          });
        }

        setTermInstance(term);
        setReady(true);
        scheduleFit();
        if (local.active && local.focused) {
          term.focus();
        }
      } catch (err) {
        if (!disposed) {
          setLoadError(err instanceof Error ? err.message : String(err));
        }
      }
    };

    // A resync means output may have been missed, so the pane replays the engine buffer from a clean
    // terminal. A disposed or re-keyed pane drops the late answer.
    const replayBuffer = async (): Promise<void> => {
      const fresh = await api.terminalBufferSnapshot(sessionId);
      if (disposed || term === undefined || untrack(() => local.sessionId) !== sessionId) return;
      if (fresh.isErr()) return;
      term.reset();
      term.write(fresh.value.data);
      term.scrollToBottom();
      setScrolledUp(false);
    };
    let stopResync: (() => void) | undefined;
    try {
      stopResync = Events.On(ENV_RESYNC_EVENT, () => void replayBuffer());
    } catch {
      /* vite dev without the Wails event bus */
    }

    void boot();

    onCleanup(() => {
      disposed = true;
      stopResync?.();
      window.removeEventListener('resize', onWindowResize);
      if (fitRaf !== 0) {
        window.cancelAnimationFrame(fitRaf);
      }
      if (fitTrailTimer !== 0) {
        window.clearTimeout(fitTrailTimer);
      }
      if (sizeBadgeTimer !== 0) {
        window.clearTimeout(sizeBadgeTimer);
      }
      resizeObserver?.disconnect();
      unsubOutput?.();
      fitAddon?.dispose();
      term?.dispose();
      hostEl?.replaceChildren();
      setTermInstance(undefined);
    });
  });

  createEffect(() => {
    const term = termInstance();
    const prefs = store.prefs();
    if (term === undefined) {
      return;
    }
    if (term.options.fontSize !== prefs.fontSize) {
      term.options.fontSize = prefs.fontSize;
      scheduleFit();
    }
    if (term.options.cursorStyle !== prefs.cursorStyle) {
      term.options.cursorStyle = prefs.cursorStyle;
    }
    if (term.options.cursorBlink !== prefs.cursorBlink) {
      term.options.cursorBlink = prefs.cursorBlink;
    }
  });

  let appliedDark: boolean | undefined;
  createEffect(() => {
    const term = termInstance();
    const dark = isDark();
    if (term?.renderer === undefined) {
      appliedDark = dark;
      return;
    }
    if (appliedDark === dark) {
      return;
    }
    appliedDark = dark;
    term.renderer.setTheme(resolveGhosttyTheme(dark));
    term.renderer.clear();
    if (term.wasmTerm !== undefined) {
      term.renderer.render(term.wasmTerm, true, term.viewportY, term);
    }
  });

  let focusRafId = 0;
  onCleanup(() => {
    if (focusRafId !== 0 && typeof window !== 'undefined') {
      window.cancelAnimationFrame(focusRafId);
      focusRafId = 0;
    }
  });

  createEffect(() => {
    const active = local.active;
    const focused = local.focused;
    const sig = store.focusSignal();
    const term = termInstance();
    trackSignals(sig);
    if (active && term !== undefined) {
      scheduleFit();
      if (focused && typeof window !== 'undefined') {
        if (focusRafId !== 0) {
          window.cancelAnimationFrame(focusRafId);
        }
        focusRafId = window.requestAnimationFrame(() => {
          focusRafId = 0;
          term.focus();
        });
      }
    }
  });

  return (
    <div
      data-testid={`ghostty-pane-${local.sessionId}`}
      style={{ 'background-color': ghosttyTheme().background }}
      onMouseDown={() => {
        if (!local.focused) {
          local.onFocusPane();
        }
      }}
      class={cn(
        'relative flex min-h-0 min-w-0 flex-1 flex-col overflow-hidden',
        local.focused ? 'ring-1 ring-inset ring-accent/40' : '',
        local.class,
      )}
    >
      <Show when={local.isSplit === true && local.onClosePane !== undefined}>
        <TerminalPaneHeader
          sessionId={local.sessionId}
          session={session()}
          shellIcon={shellIcon()}
          focused={local.focused}
          onFocusPane={local.onFocusPane}
          onSendInterrupt={local.onSendInterrupt}
          onRestart={local.onRestart}
          onClosePane={() => local.onClosePane?.()}
        />
      </Show>

      <TerminalPaneContextMenu
        isSplit={local.isSplit === true}
        canSplit={local.canSplit !== false}
        runningTask={session()?.running_task === true}
        hasSelection={() => termInstance()?.hasSelection() === true}
        onFocusPane={local.onFocusPane}
        onCopy={handleCopySelection}
        onPaste={handlePasteClipboard}
        onFind={() => setSearchOpen(true)}
        onClear={() => termInstance()?.clear()}
        onSplitRight={local.onSplitRight}
        onSplitDown={local.onSplitDown}
        onToggleSplitDirection={local.onToggleSplitDirection}
        onSendInterrupt={local.onSendInterrupt}
        onRestart={local.onRestart}
        onClosePane={local.onClosePane}
      >
        <div
          ref={(el) => {
            hostEl = el;
          }}
          onMouseDown={() => {
            const activeEl = document.activeElement;
            if (hostEl !== undefined && (activeEl === null || !hostEl.contains(activeEl))) {
              termInstance()?.focus();
            }
          }}
          class="relative min-h-0 min-w-0 flex-1 overflow-hidden px-2 py-1.5 caret-transparent select-none outline-none focus:outline-none focus-visible:outline-none"
          aria-label={`Terminal ${local.repoPath}`}
        />

        <Show when={!ready() && loadError() === null}>
          <div class="pointer-events-none absolute inset-0 flex items-center justify-center gap-2 text-meta">
            <Spinner size="md" />
            <span>Starting Ghostty WASM terminal…</span>
          </div>
        </Show>

        <Show when={loadError() !== null}>
          <div class="absolute inset-0 flex flex-col items-center justify-center gap-2 bg-base/90 p-4 text-center text-body text-danger">
            <span class="i-mdi-alert-circle-outline size-5" aria-hidden="true" />
            <span>Terminal failed to initialize: {loadError()}</span>
            <FastTip label="Restart terminal session" triggerClass="inline-flex shrink-0">
              <Button size="sm" variant="secondary" onClick={local.onRestart}>
                Retry
              </Button>
            </FastTip>
          </div>
        </Show>

        <Show when={searchOpen()}>
          <TerminalSearchBar
            terminal={termInstance()}
            onClose={() => {
              setSearchOpen(false);
              termInstance()?.focus();
            }}
          />
        </Show>

        <Show when={sizeBadge() !== null}>
          <div class="surface-toolbar pointer-events-none absolute bottom-2 left-3 z-10 rounded-control border border-line px-2 py-0.5 text-code tabular-nums tnum text-muted">
            {sizeBadge()}
          </div>
        </Show>

        <Show when={scrolledUp()}>
          <FastTip
            label="Scroll to bottom"
            triggerClass="absolute bottom-3 right-3 z-10 inline-flex shrink-0"
          >
            <Button
              size="sm"
              variant="secondary"
              onClick={() => {
                termInstance()?.scrollToBottom();
                setScrolledUp(false);
              }}
              class="h-6 gap-1 rounded-pill px-2.5"
            >
              <span class="i-mdi-arrow-down size-3.5" aria-hidden="true" />
              <span>Bottom</span>
            </Button>
          </FastTip>
        </Show>
      </TerminalPaneContextMenu>

      <Show when={session()?.status === 'exited'}>
        <div class="flex shrink-0 items-center justify-between gap-2 border-t border-line bg-panel px-3 py-1 text-body">
          <div class="flex items-center gap-2">
            <Badge variant={(session()?.exit_code ?? 0) === 0 ? 'success' : 'danger'}>
              exit {session()?.exit_code ?? 0}
            </Badge>
            <span class="text-muted">Process exited</span>
          </div>
          <div class="flex items-center gap-1.5">
            <FastTip label="Restart terminal session" triggerClass="inline-flex shrink-0">
              <Button
                size="sm"
                variant="secondary"
                onClick={local.onRestart}
                class="h-6 px-2 text-body"
              >
                <span class="i-mdi-refresh size-3.5" aria-hidden="true" />
                <span>Restart</span>
              </Button>
            </FastTip>
            <Show when={local.onClosePane !== undefined}>
              <FastTip
                label={local.isSplit ? 'Close split pane' : 'Close terminal tab'}
                triggerClass="inline-flex shrink-0"
              >
                <Button
                  size="sm"
                  variant="ghost"
                  onClick={() => local.onClosePane?.()}
                  class="h-6 px-2 text-body text-muted hover:text-danger"
                >
                  <span class="i-mdi-close size-3.5" aria-hidden="true" />
                  <span>{local.isSplit ? 'Close pane' : 'Close'}</span>
                </Button>
              </FastTip>
            </Show>
          </div>
        </div>
      </Show>
    </div>
  );
}
