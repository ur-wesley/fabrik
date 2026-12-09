import { Show, type JSX } from 'solid-js';
import { toast } from 'solid-sonner';
import { FastTip, TruncateTooltip } from '../../components/ui/action-tooltip';
import { Badge } from '../../components/ui/badge';
import { Button } from '../../components/ui/button';
import { useAppContext } from '../../context/app-context';
import { isLocalEnv } from '../../lib/api/env-runtime';
import { LOCAL_ONLY_TOOLTIP } from '../../lib/local-only';
import { cn } from '../../lib/utils';
import { useCliStatusStore } from '../../stores/cli-status-store';
import { Spinner } from '../../components/ui/spinner';

function handleCopyNpm(): void {
  void navigator.clipboard
    .writeText('npm i -g @ur-wesley/fabrik')
    .then(() => {
      toast.success('Copied install command');
    })
    .catch(() => {
      toast.error('Copy failed');
    });
}

export function CliStatusBanner(): JSX.Element {
  const [, actions] = useAppContext();
  const cliStore = useCliStatusStore();

  const status = () => cliStore.status();
  const isMissingOrBroken = (): boolean => {
    const kind = status()?.status;
    return kind === 'missing' || kind === 'broken';
  };
  const busy = (): boolean => cliStore.checking() || cliStore.updating();
  // Installing and locating the binary act on this machine (file picker, managed install dir), so
  // they stay local exactly like the CLI settings pane and the footer update sections.
  const canManageLocally = (): boolean => isLocalEnv() && !busy();

  const handleInstallOrUpdate = (): void => {
    void cliStore.installOrUpdate().then((next) => {
      const err = cliStore.error();
      if (err !== null && err !== '') {
        toast.error(`CLI install failed: ${err}`);
        return;
      }
      if (next?.status === 'ok') {
        toast.success(`Fabrik CLI v${next.cli_version} ready`);
      }
    });
  };

  const handleSelectBinary = (): void => {
    void cliStore.selectBinary().then((next) => {
      const err = cliStore.error();
      if (err !== null && err !== '') {
        toast.error(err);
        return;
      }
      if (next?.status === 'ok') {
        toast.success(`Using CLI ${next.resolved_path}`);
      }
    });
  };

  const headline = (): string => {
    const st = status();
    if (st === null) {
      return '';
    }
    if (st.status === 'missing') {
      return 'Fabrik CLI not found';
    }
    if (st.status === 'broken') {
      return 'Fabrik CLI needs repair';
    }
    if (st.status === 'outdated') {
      return `Fabrik CLI v${st.cli_version || 'unknown'} is older than GUI v${st.gui_version}`;
    }
    return `Fabrik CLI v${st.cli_version || 'unknown'} differs from GUI v${st.gui_version}`;
  };

  const detail = (): string => {
    const st = status();
    if (st === null) {
      return '';
    }
    if (st.error !== undefined && st.error !== '') {
      return st.error;
    }
    return 'Issues, Code Graph, Memory, and `fabrik mcp` require a compatible `fabrik` CLI.';
  };

  return (
    <Show when={!cliStore.dismissed() && cliStore.needsAttention()}>
      <div
        role="alert"
        data-testid="cli-status-banner"
        class={cn(
          'surface-banner mx-4 mt-3 shrink-0 rounded-floating p-3',
          isMissingOrBroken() ? 'border-danger/40 bg-danger-bg' : 'border-line bg-warning-bg',
        )}
      >
        <div class="flex items-start gap-3">
          <span
            class={cn(
              'mt-0.5 size-5 shrink-0',
              isMissingOrBroken()
                ? 'i-mdi-alert-circle-outline text-danger'
                : 'i-mdi-alert-outline text-warning',
            )}
            aria-hidden="true"
          />
          <div class="min-w-0 flex-1">
            <div class="flex flex-wrap items-center gap-2">
              <p class="text-body-strong text-fg">{headline()}</p>
              <Badge variant={isMissingOrBroken() ? 'danger' : 'warning'}>
                {status()?.status ?? 'unknown'}
              </Badge>
              <Show when={status()?.supports_mcp === false && status()?.status !== 'missing'}>
                <Badge variant="danger">MCP unavailable</Badge>
              </Show>
            </div>
            <TruncateTooltip title={detail()} triggerClass="mt-0.5 block truncate text-meta">
              <span>{detail()}</span>
            </TruncateTooltip>
            <Show when={!isLocalEnv()}>
              <p class="mt-1.5 mb-0 text-meta text-muted" data-testid="cli-banner-remote-hint">
                The CLI runs on the remote host. Install or update{' '}
                <span class="text-code text-fg">fabrik</span> there (for example{' '}
                <span class="text-code text-fg">npm i -g @ur-wesley/fabrik</span>), then re-check.
              </p>
            </Show>
            <div class="mt-3 flex flex-wrap items-center gap-2">
              <Button
                size="sm"
                variant="primary"
                disabled={!canManageLocally()}
                title={isLocalEnv() ? undefined : LOCAL_ONLY_TOOLTIP}
                onClick={handleInstallOrUpdate}
                data-testid="cli-banner-install"
              >
                <Show
                  when={cliStore.updating()}
                  fallback={
                    <>
                      <span class="i-mdi-download-outline size-4" aria-hidden="true" />
                      <span>
                        {isMissingOrBroken()
                          ? `Install CLI (v${cliStore.appVersion()})`
                          : `Update CLI to v${cliStore.appVersion()}`}
                      </span>
                    </>
                  }
                >
                  <Spinner size="md" />
                  <span>Installing…</span>
                </Show>
              </Button>

              <Button
                size="sm"
                variant="secondary"
                disabled={!canManageLocally()}
                title={isLocalEnv() ? undefined : LOCAL_ONLY_TOOLTIP}
                onClick={handleSelectBinary}
                data-testid="cli-banner-locate"
              >
                <span class="i-mdi-folder-search-outline size-4" aria-hidden="true" />
                <span>Locate binary…</span>
              </Button>

              <Button
                size="sm"
                variant="secondary"
                disabled={busy()}
                onClick={() => {
                  void cliStore.check();
                }}
                data-testid="cli-banner-recheck"
              >
                <span class="i-mdi-refresh size-4" aria-hidden="true" />
                <span>Re-check</span>
              </Button>

              <Button size="sm" variant="ghost" onClick={handleCopyNpm}>
                <span class="i-mdi-content-copy size-4" aria-hidden="true" />
                <span>Copy npm install</span>
              </Button>

              <Button
                size="sm"
                variant="ghost"
                onClick={() => {
                  actions.openSettings('cli');
                }}
                data-testid="cli-banner-settings"
              >
                <span>CLI & MCP Settings</span>
              </Button>
            </div>
          </div>

          <FastTip label="Dismiss for this session">
            <Button
              size="icon"
              variant="ghost"
              aria-label="Dismiss CLI warning"
              onClick={() => {
                cliStore.dismiss();
              }}
              data-testid="cli-banner-dismiss"
              class="size-7 shrink-0"
            >
              <span class="i-mdi-close size-4" aria-hidden="true" />
            </Button>
          </FastTip>
        </div>
      </div>
    </Show>
  );
}
