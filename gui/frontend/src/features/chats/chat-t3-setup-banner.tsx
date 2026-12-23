import { Events } from '@wailsio/runtime';
import {
  Show,
  createEffect,
  createMemo,
  createSignal,
  onCleanup,
  splitProps,
  type JSX,
} from 'solid-js';
import { toast } from 'solid-sonner';
import { Capability } from '../../../bindings/github.com/ur-wesley/fabrik/gui/internal/remoteserver/models';
import { Badge } from '../../components/ui/badge';
import { Button } from '../../components/ui/button';
import { IconButton } from '../../components/ui/icon-button';
import { Spinner } from '../../components/ui/spinner';
import { useOptionalAppContext } from '../../context/app-context';
import { api } from '../../lib/api';
import { createAsyncDecisionPreset } from '../../lib/decision-machine';
import { cn } from '../../lib/utils';
import type {
  CanvasT3InstallResult,
  CanvasT3MCPWiringStatus,
  T3EngineStatusInfo,
  T3MCPReport,
} from '../../types/canvas';
import { useRemotePermissions } from '../environments/use-remote-permissions';
import {
  REMOTE_INSTALL_COMMAND,
  T3_ENGINE_STATUS_EVENT,
  installSuccessMessage,
  isLoadingStatus,
  isMcpReportWired,
  mergeWiringIntoReport,
  parseStatusEventPayload,
  readMcpHintDismissed,
  setupBadgeLabel,
  writeMcpHintDismissed,
} from './chat-t3-setup-banner-helpers';

export interface ChatT3SetupBannerProps {
  readonly repoPath?: string | null;
  readonly onOpenSettings?: () => void;
  readonly class?: string;
}

function handleCopyCommand(): void {
  const clipboard = typeof navigator !== 'undefined' ? navigator.clipboard : undefined;
  if (clipboard === undefined || typeof clipboard.writeText !== 'function') {
    toast.error('Clipboard is unavailable');
    return;
  }
  void clipboard
    .writeText(REMOTE_INSTALL_COMMAND)
    .then(() => {
      toast.success('Copied install command');
    })
    .catch(() => {
      toast.error('Copy failed');
    });
}

/**
 * Displays calm T3 Code setup / recovery guidance or a dismissible per-repo
 * Fabrik MCP wiring hint inside ChatsView when attention is needed.
 */
export function ChatT3SetupBanner(props: ChatT3SetupBannerProps): JSX.Element {
  const [local] = splitProps(props, ['repoPath', 'onOpenSettings', 'class']);
  const appCtx = useOptionalAppContext();
  const perms = useRemotePermissions();

  const repo = createMemo<string>(() => (local.repoPath ?? '').trim());
  const [engineStatus, setEngineStatus] = createSignal<T3EngineStatusInfo | null>(null);
  const [mcpReport, setMcpReport] = createSignal<T3MCPReport | null>(null);
  const [mcpDismissed, setMcpDismissed] = createSignal<boolean>(false);

  const statusMachine = createAsyncDecisionPreset<string, T3EngineStatusInfo>({
    id: 'chat-t3-setup:status',
    run: async (path) => {
      const res = await api.canvasT3EngineStatus(path);
      if (res.isErr()) {
        throw new Error(res.error.message);
      }
      return res.value;
    },
    onTransition: (entry, snap) => {
      if (entry.eventType === '$OK' && snap.context.data !== null) {
        setEngineStatus(snap.context.data);
      }
    },
  });

  const mcpMachine = createAsyncDecisionPreset<string, T3MCPReport>({
    id: 'chat-t3-setup:mcp-inspect',
    run: async (path) => {
      const res = await api.canvasInspectT3MCPWiring(path);
      if (res.isErr()) {
        throw new Error(res.error.message);
      }
      return res.value;
    },
    onTransition: (entry, snap) => {
      if (entry.eventType === '$OK' && snap.context.data !== null) {
        setMcpReport(snap.context.data);
      }
    },
  });

  const installMachine = createAsyncDecisionPreset<void, CanvasT3InstallResult>({
    id: 'chat-t3-setup:install',
    run: async () => {
      const res = await api.canvasInstallOrUpdateT3Engine();
      if (res.isErr()) {
        throw new Error(res.error.message);
      }
      return res.value;
    },
  });

  const restartMachine = createAsyncDecisionPreset<void, T3EngineStatusInfo>({
    id: 'chat-t3-setup:restart',
    run: async () => {
      const res = await api.canvasRestartT3Engine();
      if (res.isErr()) {
        throw new Error(res.error.message);
      }
      return res.value;
    },
    onTransition: (entry, snap) => {
      if (entry.eventType === '$OK' && snap.context.data !== null) {
        setEngineStatus(snap.context.data);
      }
    },
  });

  const wireMachine = createAsyncDecisionPreset<string, CanvasT3MCPWiringStatus>({
    id: 'chat-t3-setup:wire-mcp',
    run: async (path) => {
      const res = await api.canvasEnsureT3MCPWiring(path);
      if (res.isErr()) {
        throw new Error(res.error.message);
      }
      return res.value;
    },
  });

  const refreshStatus = (): void => {
    statusMachine.send({ type: 'LOAD', input: repo() });
  };

  createEffect(() => {
    const currentRepo = repo();
    setMcpReport(null);
    setMcpDismissed(readMcpHintDismissed(currentRepo));
    statusMachine.send({ type: 'LOAD', input: currentRepo });
  });

  const engineRunning = createMemo<boolean>(() => engineStatus()?.state === 'running');

  createEffect(() => {
    const currentRepo = repo();
    if (!engineRunning() || currentRepo === '') {
      setMcpReport(null);
      return;
    }
    mcpMachine.send({ type: 'LOAD', input: currentRepo });
  });

  let offStatusEvent: (() => void) | undefined;
  try {
    offStatusEvent = Events.On(T3_ENGINE_STATUS_EVENT, (payload: { data?: unknown }) => {
      const next = parseStatusEventPayload(payload);
      if (next !== null) {
        setEngineStatus(next);
      }
    });
  } catch {
    /* unit test / non-Wails environment */
  }
  onCleanup(() => {
    try {
      offStatusEvent?.();
    } catch {
      /* ignore teardown error */
    }
  });

  const canSetup = (): boolean => perms.can(Capability.CapMachineSetup);
  const checkingStatus = (): boolean => isLoadingStatus(statusMachine.status());
  const installing = (): boolean => isLoadingStatus(installMachine.status());
  const restarting = (): boolean => isLoadingStatus(restartMachine.status());
  const wiring = (): boolean => isLoadingStatus(wireMachine.status());
  const engineState = (): string | null => engineStatus()?.state ?? null;

  const showSetupBanner = (): boolean => {
    const st = engineState();
    return st === 'not_installed' || st === 'error' || st === 'stopped';
  };

  const showMcpHint = (): boolean => {
    if (!engineRunning() || repo() === '' || mcpDismissed()) {
      return false;
    }
    const report = mcpReport();
    if (report === null) {
      return false;
    }
    return !isMcpReportWired(report);
  };

  const handleInstall = async (): Promise<void> => {
    if (installing()) {
      return;
    }
    installMachine.send({ type: 'LOAD', input: undefined });
    await installMachine.tryWaitFor((snap) => !isLoadingStatus(snap.status));
    const snap = installMachine.snapshot();
    if (snap.context.error !== null) {
      toast.error(`T3 Code install failed: ${snap.context.error}`);
      return;
    }
    if (snap.context.data !== null) {
      toast.success(installSuccessMessage(snap.context.data));
    }
    refreshStatus();
  };

  const handleRestart = async (): Promise<void> => {
    if (restarting()) {
      return;
    }
    restartMachine.send({ type: 'LOAD', input: undefined });
    await restartMachine.tryWaitFor((snap) => !isLoadingStatus(snap.status));
    const snap = restartMachine.snapshot();
    if (snap.context.error !== null) {
      toast.error(`T3 Code restart failed: ${snap.context.error}`);
      return;
    }
    if (snap.context.data !== null) {
      toast.success(
        snap.context.data.attached ? 'Reconnected to T3 Code' : 'T3 Code engine restarted',
      );
    }
  };

  const handleWireMcp = async (): Promise<void> => {
    const currentRepo = repo();
    if (currentRepo === '' || wiring()) {
      return;
    }
    wireMachine.send({ type: 'LOAD', input: currentRepo });
    await wireMachine.tryWaitFor((snap) => !isLoadingStatus(snap.status));
    const snap = wireMachine.snapshot();
    if (snap.context.error !== null) {
      toast.error(`Failed to wire Fabrik MCP: ${snap.context.error}`);
      return;
    }
    const wiringResult = snap.context.data;
    if (wiringResult === null) {
      return;
    }
    setMcpReport((prev) => mergeWiringIntoReport(prev, currentRepo, wiringResult));
    setEngineStatus((prev) => (prev === null ? prev : { ...prev, mcp_wired: wiringResult.wired }));
    if (wiringResult.wired || wiringResult.project_wired) {
      toast.success('Fabrik MCP wired for T3 Code');
    } else {
      toast.warning('Fabrik MCP wiring did not complete; check CLI & MCP settings');
    }
  };

  const handleDismissMcp = (): void => {
    const currentRepo = repo();
    writeMcpHintDismissed(currentRepo);
    setMcpDismissed(true);
  };

  const handleOpenSettings = (): void => {
    if (local.onOpenSettings !== undefined) {
      local.onOpenSettings();
      return;
    }
    appCtx?.[1].openSettings('provider');
  };

  const canOpenSettings = (): boolean => local.onOpenSettings !== undefined || appCtx !== null;

  const setupTitle = (): string => {
    const st = engineState();
    if (st === 'not_installed') {
      return 'T3 Code is not installed';
    }
    if (st === 'stopped') {
      return 'T3 Code engine is stopped';
    }
    return 'T3 Code engine needs attention';
  };

  const setupDetail = (): string => {
    const st = engineState();
    const lastError = (engineStatus()?.last_error ?? '').trim();
    if (st === 'error' && lastError !== '') {
      return lastError;
    }
    if (!canSetup()) {
      return 'T3 Code must be set up on the remote host before running sessions here.';
    }
    if (st === 'not_installed') {
      return 'Install the T3 Code runtime to start local and agentic chat sessions.';
    }
    if (st === 'stopped') {
      return 'Restart or reconnect the T3 Code runtime to continue.';
    }
    return 'The T3 Code runtime reported an error.';
  };

  return (
    <Show when={showSetupBanner() || showMcpHint()}>
      <Show
        when={showSetupBanner()}
        fallback={
          <div
            role="status"
            data-testid="chat-t3-mcp-banner"
            class={cn(
              'surface-banner mx-1.5 mt-1.5 flex shrink-0 flex-wrap items-center justify-between gap-2 rounded-card border border-line px-3 py-1.5',
              local.class,
            )}
          >
            <div class="flex min-w-0 items-center gap-2">
              <span class="i-mdi-puzzle-outline size-4 shrink-0 text-warning" aria-hidden="true" />
              <span class="truncate text-meta text-fg">
                Fabrik MCP is not wired for this repository.
              </span>
            </div>
            <div class="flex shrink-0 items-center gap-1.5">
              <Button
                type="button"
                size="sm"
                variant="secondary"
                disabled={wiring() || !canSetup()}
                onClick={() => void handleWireMcp()}
                data-testid="chat-t3-wire-mcp-btn"
              >
                <Show
                  when={wiring()}
                  fallback={<span class="i-mdi-puzzle-plus-outline size-3.5" aria-hidden="true" />}
                >
                  <Spinner size="xs" />
                </Show>
                <span>{wiring() ? 'Wiring…' : 'Wire Fabrik MCP'}</span>
              </Button>
              <IconButton
                icon="i-mdi-close"
                size="sm"
                variant="ghost"
                label="Dismiss MCP setup hint"
                onClick={handleDismissMcp}
                data-testid="chat-t3-mcp-dismiss-btn"
              />
            </div>
          </div>
        }
      >
        <div
          role={engineState() === 'error' ? 'alert' : 'status'}
          data-testid="chat-t3-setup-banner"
          class={cn(
            'surface-banner mx-1.5 mt-1.5 flex shrink-0 flex-wrap items-center justify-between gap-3 rounded-card border px-3.5 py-2.5',
            engineState() === 'error' ? 'border-danger/40 bg-danger-bg' : 'border-line',
            local.class,
          )}
        >
          <div class="flex min-w-0 flex-1 items-start gap-2.5">
            <span
              class={cn(
                'mt-0.5 size-4 shrink-0',
                engineState() === 'error'
                  ? 'i-mdi-alert-circle-outline text-danger'
                  : 'i-mdi-engine-outline text-warning',
              )}
              aria-hidden="true"
            />
            <div class="min-w-0 flex-1">
              <div class="flex flex-wrap items-center gap-2">
                <span class="text-body-strong text-fg">{setupTitle()}</span>
                <Badge variant={engineState() === 'error' ? 'danger' : 'warning'} dot>
                  {setupBadgeLabel(engineState())}
                </Badge>
              </div>
              <p class="mt-0.5 text-meta text-muted">{setupDetail()}</p>
            </div>
          </div>

          <Show
            when={canSetup()}
            fallback={
              <div class="flex flex-wrap items-center gap-2" data-testid="chat-t3-remote-guidance">
                <code
                  data-testid="chat-t3-remote-command"
                  class="rounded-control border border-line bg-field px-2 py-1 text-code text-fg select-all"
                >
                  {REMOTE_INSTALL_COMMAND}
                </code>
                <Button
                  type="button"
                  size="sm"
                  variant="secondary"
                  onClick={handleCopyCommand}
                  data-testid="chat-t3-copy-cmd-btn"
                >
                  <span class="i-mdi-content-copy size-3.5" aria-hidden="true" />
                  <span>Copy</span>
                </Button>
                <Button
                  type="button"
                  size="sm"
                  variant="secondary"
                  disabled={checkingStatus()}
                  onClick={refreshStatus}
                  data-testid="chat-t3-retry-btn"
                >
                  <Show
                    when={checkingStatus()}
                    fallback={<span class="i-mdi-refresh size-3.5" aria-hidden="true" />}
                  >
                    <Spinner size="xs" />
                  </Show>
                  <span>Retry</span>
                </Button>
              </div>
            }
          >
            <div class="flex flex-wrap items-center gap-2">
              <Show
                when={engineState() === 'not_installed'}
                fallback={
                  <Button
                    type="button"
                    size="sm"
                    variant="primary"
                    disabled={restarting()}
                    onClick={() => void handleRestart()}
                    data-testid="chat-t3-restart-btn"
                  >
                    <Show
                      when={restarting()}
                      fallback={<span class="i-mdi-restart size-3.5" aria-hidden="true" />}
                    >
                      <Spinner size="xs" />
                    </Show>
                    <span>{restarting() ? 'Restarting…' : 'Restart / Reconnect'}</span>
                  </Button>
                }
              >
                <Button
                  type="button"
                  size="sm"
                  variant="primary"
                  disabled={installing()}
                  onClick={() => void handleInstall()}
                  data-testid="chat-t3-install-btn"
                >
                  <Show
                    when={installing()}
                    fallback={<span class="i-mdi-download-outline size-3.5" aria-hidden="true" />}
                  >
                    <Spinner size="xs" />
                  </Show>
                  <span>{installing() ? 'Installing…' : 'Install T3 Code'}</span>
                </Button>
              </Show>
              <Show when={canOpenSettings()}>
                <Button
                  type="button"
                  size="sm"
                  variant="secondary"
                  onClick={handleOpenSettings}
                  data-testid="chat-t3-settings-btn"
                >
                  <span class="i-mdi-cog-outline size-3.5" aria-hidden="true" />
                  <span>Engine Settings</span>
                </Button>
              </Show>
            </div>
          </Show>
        </div>
      </Show>
    </Show>
  );
}
