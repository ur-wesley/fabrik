import { Show, createEffect, createSignal, onCleanup, splitProps } from 'solid-js';
import { isLocalEnv } from '../../lib/api/env-runtime';
import type { JSX } from 'solid-js';
import { toast } from 'solid-sonner';
import { useAppContext } from '../../context/app-context';
import { api } from '../../lib/api';
import { createStoreStatus } from '../../lib/store-status';
import { Button } from '../../components/ui/button';
import { FastTip } from '../../components/ui/action-tooltip';
import { cn } from '../../lib/utils';
import { useCliStatusStore } from '../../stores/cli-status-store';
import { useHotkeyPrefs } from '../../stores/hotkey-prefs';
import { useRuntimeErrorStore } from '../../stores/runtime-error-store';
import { useTerminalStore } from '../../stores/terminal-store';
import { FooterLatticeControls } from './footer-lattice-controls';
import { FooterUsagePill } from './footer-usage-pill';
import { Kbd } from '../../components/ui/kbd';
import { ConnectedDevicesIndicator } from '../environments/connected-devices-indicator';
import { EnvSwitcher } from '../environments/env-switcher';
import { useRemotePermissions } from '../environments/use-remote-permissions';
import { PortsPill } from '../ports/ports-pill';
import { Capability } from '../../../bindings/github.com/ur-wesley/fabrik/gui/internal/remoteserver/models';

/**
 * Footer status bar — egui parity (`gui/src/ui/footer.rs`, `live_dot.rs`)
 * + Loop Factory telemetry (CANVAS.md 3.1).
 *
 * Props are the source of truth when provided; otherwise the bar falls
 * back to `createStoreStatus` polling (issue count + live dot) and idle
 * queue counters. Queue/token detail lands via props from Tracker-backed
 * views (no board coupling here).
 */
export interface FooterBarProps {
  readonly live?: boolean;
  readonly lastOkLabel?: string;
  readonly issueCount?: number;
  readonly repoPath?: string;
  readonly loading?: boolean;
  readonly stale?: boolean;
  readonly activeJobLabel?: string | null;
  readonly activeJobElapsed?: string | null;
  readonly onCancelJob?: () => void;
  readonly parallelCount?: number;
}

function formatElapsed(totalSeconds: number): string {
  const s = Math.max(0, Math.floor(totalSeconds));
  if (s < 60) {
    return s.toString().concat('s');
  }
  const m = Math.floor(s / 60);
  const rest = s % 60;
  return m.toString().concat('m ').concat(String(rest).padStart(2, '0')).concat('s');
}

export function FooterBar(props: FooterBarProps): JSX.Element {
  const perms = useRemotePermissions();
  const [local] = splitProps(props, [
    'live',
    'lastOkLabel',
    'issueCount',
    'repoPath',
    'loading',
    'stale',
    'activeJobLabel',
    'activeJobElapsed',
    'onCancelJob',
    'parallelCount',
  ]);
  const [state, actions] = useAppContext();
  const terminalStore = useTerminalStore();
  const cliStatusStore = useCliStatusStore();
  const runtimeErrorStore = useRuntimeErrorStore();
  const status = createStoreStatus(() => state.currentRepo);

  const loading = (): boolean => local.loading ?? status.polling();
  const stale = (): boolean => local.stale ?? status.stale();
  const issueCount = (): number => local.issueCount ?? status.issueCount() ?? 0;
  const repoPath = (): string => local.repoPath ?? state.currentRepo ?? '';
  const live = (): boolean => local.live ?? status.live();
  const updatedLabel = (): string => local.lastOkLabel ?? status.polledAt() ?? '—';

  const hasCached = (): boolean => stale() && issueCount() > 0;
  const dotLive = (): boolean => live() && (!loading() || hasCached());

  const activeLabel = (): string | null => local.activeJobLabel ?? null;
  const hasActiveJob = (): boolean => activeLabel() !== null && activeLabel() !== '';
  const parallelCount = (): number => local.parallelCount ?? 0;

  const [ticked, setTicked] = createSignal(0);
  createEffect(() => {
    if (!hasActiveJob() || local.activeJobElapsed !== undefined) {
      return;
    }
    const timer = setInterval(() => {
      setTicked((prev) => prev + 1);
    }, 1000);
    onCleanup(() => clearInterval(timer));
  });

  const elapsedLabel = (): string | null => {
    if (local.activeJobElapsed !== undefined) {
      return local.activeJobElapsed;
    }
    if (!hasActiveJob()) {
      return null;
    }
    return formatElapsed(ticked());
  };

  const copyRepoPath = (): void => {
    const path = repoPath();
    if (path === '') {
      return;
    }
    void navigator.clipboard
      .writeText(path)
      .then(() => {
        toast.success('Repo path copied');
      })
      .catch(() => {
        toast.error('Copy failed');
      });
  };

  const openInEditor = (): void => {
    if (repoPath() === '') {
      return;
    }
    void actions.openFileInExternalEditor('.');
  };

  const openInExplorer = (): void => {
    const path = repoPath();
    if (path === '') {
      return;
    }
    void api.revealInExplorer(path).then((res) => {
      if (!res.isOk()) {
        toast.error(res.error.message);
      }
    });
  };

  const openTasks = (): void => {
    actions.setScreen('tasks');
  };

  const openTracker = (): void => {
    actions.setScreen('tracker');
  };

  const terminalRunning = (): number => {
    const r = repoPath();
    return r !== '' ? terminalStore.runningCountForRepo(r) : terminalStore.totalRunningTasks();
  };

  return (
    <footer
      data-testid="footer-bar"
      class="surface-toolbar h-6 shrink-0 overflow-hidden border-t border-line-subtle px-3 flex items-center gap-2 text-dense"
    >
      <EnvSwitcher onManage={() => actions.openSettings('environments')} />
      <ConnectedDevicesIndicator onOpenSettings={() => actions.openSettings('this-machine')} />

      <FastTip label={dotLive() ? 'live' : 'offline'}>
        <span
          data-testid="footer-live-dot"
          data-live={dotLive() ? 'true' : 'false'}
          class={cn('size-2 rounded-pill shrink-0', dotLive() ? 'bg-success' : 'bg-muted')}
          aria-hidden="true"
        />
      </FastTip>

      <Show when={hasActiveJob()} fallback={<span class="text-muted whitespace-nowrap">idle</span>}>
        <span class="flex min-w-0 items-center gap-1.5 whitespace-nowrap">
          <span class="i-mdi-hammer-wrench size-3.5 shrink-0 text-muted" aria-hidden="true" />
          <FastTip label="Open Tracker" triggerClass="min-w-0">
            <Button
              variant="ghost"
              size="sm"
              aria-label="Open Tracker"
              onClick={openTracker}
              class="h-auto max-w-48 truncate px-1 py-0.5 hover:text-accent-fg hover:underline"
            >
              {activeLabel()}
            </Button>
          </FastTip>
          <Show when={elapsedLabel() !== null}>
            <span class="tabular-nums tnum text-muted">{elapsedLabel()}</span>
          </Show>
          <Show when={local.onCancelJob !== undefined}>
            <FastTip label="Cancel running build">
              <Button
                variant="ghost"
                size="icon"
                aria-label="Cancel running build"
                onClick={() => {
                  const cancel = local.onCancelJob;
                  if (cancel !== undefined) {
                    cancel();
                  }
                }}
                class="size-5 hover:text-danger"
              >
                <span class="i-mdi-stop size-3.5" aria-hidden="true" />
              </Button>
            </FastTip>
          </Show>
        </span>
      </Show>

      <span class="h-3 w-px bg-line-subtle shrink-0" aria-hidden="true" />

      <FastTip label="Open Tracker">
        <Button
          variant="ghost"
          size="sm"
          aria-label="Open Tracker"
          onClick={openTracker}
          class="h-auto whitespace-nowrap px-1 py-0.5 tabular-nums tnum hover:text-accent-fg"
        >
          {parallelCount()} parallel
        </Button>
      </FastTip>

      <FooterUsagePill />

      <span class="h-3 w-px bg-line-subtle shrink-0" aria-hidden="true" />

      <div class="flex min-w-0 shrink items-center gap-0.5">
        <FastTip label="Copy repo path" triggerClass="min-w-0 shrink">
          <Button
            variant="ghost"
            size="sm"
            aria-label="Copy repo path"
            onClick={copyRepoPath}
            class="h-auto min-w-0 truncate px-1 py-0.5 text-left font-mono hover:text-accent-fg"
          >
            {repoPath() === '' ? 'no repo' : repoPath()}
          </Button>
        </FastTip>

        <Show when={isLocalEnv()}>
          <FastTip label="Open in editor" disabled={repoPath() === ''}>
            <Button
              variant="ghost"
              size="icon"
              aria-label="Open in editor"
              disabled={repoPath() === ''}
              onClick={(e) => {
                e.stopPropagation();
                openInEditor();
              }}
              class="size-5 shrink-0 hover:text-accent-fg"
            >
              <span class="i-mdi-open-in-new size-3.5" aria-hidden="true" />
            </Button>
          </FastTip>

          <FastTip label="Open in explorer" disabled={repoPath() === ''}>
            <Button
              variant="ghost"
              size="icon"
              aria-label="Open in explorer"
              disabled={repoPath() === ''}
              onClick={(e) => {
                e.stopPropagation();
                openInExplorer();
              }}
              class="size-5 shrink-0 hover:text-accent-fg"
            >
              <span class="i-mdi-folder-open size-3.5" aria-hidden="true" />
            </Button>
          </FastTip>
        </Show>
      </div>

      <span class="min-w-0 flex-1" aria-hidden="true" />

      <FastTip label="Open Tasks">
        <Button
          variant="ghost"
          size="sm"
          aria-label="Open Tasks"
          onClick={openTasks}
          class="h-auto shrink-0 whitespace-nowrap px-1 py-0.5 tabular-nums tnum hover:text-accent-fg"
        >
          {issueCount()} issues
        </Button>
      </FastTip>
      <Show when={stale()}>
        <span class="text-warning whitespace-nowrap">stale</span>
      </Show>
      <span class="h-3 w-px bg-line-subtle shrink-0" aria-hidden="true" />
      <FooterLatticeControls />
      <span class="h-3 w-px bg-line-subtle shrink-0" aria-hidden="true" />
      <Show when={perms.can(Capability.CapTerminal)}>
        <FastTip
          label="Toggle Terminal"
          kbd={
            useHotkeyPrefs().format('workspace.toggleTerminal', { emptyAsBlank: true }) || undefined
          }
        >
          <Button
            variant={terminalStore.dock().open ? 'secondary' : 'ghost'}
            size="sm"
            data-testid="footer-terminal-toggle"
            aria-label="Toggle Terminal"
            onClick={() => void terminalStore.toggleDock(state.currentRepo)}
            class="h-5 shrink-0 gap-1.5 px-1.5 py-0 text-dense"
          >
            <Show
              when={terminalRunning() > 0}
              fallback={<span class="i-mdi-console size-3.5 text-muted" aria-hidden="true" />}
            >
              <span class="relative flex size-2 shrink-0">
                <span class="absolute inline-flex size-full animate-ping rounded-pill bg-success opacity-75" />
                <span class="relative inline-flex size-2 rounded-pill bg-success" />
              </span>
            </Show>
            <span>Terminal</span>
            <Show when={terminalRunning() > 0}>
              <span class="font-mono tabular-nums tnum text-success">{terminalRunning()}</span>
            </Show>
          </Button>
        </FastTip>
      </Show>
      <PortsPill />
      <Show when={runtimeErrorStore.errors().length > 0}>
        <FastTip label="Inspect captured runtime errors">
          <Button
            variant="ghost"
            size="sm"
            data-testid="footer-runtime-errors"
            aria-label="Inspect runtime errors"
            onClick={() => runtimeErrorStore.setInspectorOpen(true)}
            class="h-5 shrink-0 gap-1 px-1 py-0 text-dense text-danger hover:text-fg"
          >
            <span class="i-mdi-alert-circle-outline size-3.5" aria-hidden="true" />
            <span class="tabular-nums tnum">
              {runtimeErrorStore.errors().length}{' '}
              {runtimeErrorStore.errors().length === 1 ? 'error' : 'errors'}
            </span>
          </Button>
        </FastTip>
      </Show>
      <Show when={cliStatusStore.needsAttention()}>
        <FastTip label="CLI check needs attention — open CLI & MCP Settings">
          <Button
            variant="ghost"
            size="sm"
            aria-label="Open CLI & MCP Settings"
            onClick={() => actions.openSettings('cli')}
            class="h-5 shrink-0 gap-1 px-1 py-0 text-dense text-warning hover:text-fg"
          >
            <span class="i-mdi-alert-outline size-3.5" aria-hidden="true" />
            <span>CLI</span>
          </Button>
        </FastTip>
      </Show>
      <FastTip
        label="Command palette"
        kbd={
          useHotkeyPrefs().format('workspace.commandPalette', { emptyAsBlank: true }) || undefined
        }
      >
        <Button
          variant="secondary"
          size="sm"
          aria-label="Open CommandPalette"
          onClick={() => actions.toggleCommandPalette()}
          class="h-5 shrink-0 gap-1 px-1.5 py-0 text-dense"
        >
          <Show
            when={
              useHotkeyPrefs().format('workspace.commandPalette', { emptyAsBlank: true }) !== ''
            }
          >
            <Kbd
              variant="inline"
              combo={useHotkeyPrefs().format('workspace.commandPalette', { emptyAsBlank: true })}
            >
              [{useHotkeyPrefs().format('workspace.commandPalette', { emptyAsBlank: true })}]
            </Kbd>
          </Show>
          <span class="hidden xl:inline">Palette</span>
        </Button>
      </FastTip>

      <FastTip label="About Fabrik — version & usages">
        <Button
          variant="ghost"
          size="sm"
          data-testid="footer-about-button"
          aria-label="About Fabrik"
          onClick={() => actions.openSettings('about')}
          class="h-5 shrink-0 px-1 py-0 font-mono text-2xs leading-none text-muted/70 tabular-nums tnum hover:text-fg"
        >
          v{cliStatusStore.appVersion()}
        </Button>
      </FastTip>

      <span class="sr-only" aria-live="polite">
        {loading() ? 'loading' : 'updated '.concat(updatedLabel())}
      </span>
    </footer>
  );
}
