import { Show, type JSX } from 'solid-js';
import { toast } from 'solid-sonner';
import { FastTip } from '../../components/ui/action-tooltip';
import { Button } from '../../components/ui/button';
import { api } from '../../lib/api';
import {
  type AppUpdateSummary,
  canInstallAppUpdate,
  shouldShowAppUpdateBanner,
  useAppUpdatesStore,
} from '../../stores/app-updates-store';
import type { AppUpdateStatus } from '../../types/workspace';

function openExternal(url: string): void {
  void api.openExternalURL(url).then((res) => {
    if (res.isErr()) {
      toast.error(res.error.message);
    }
  });
}

/** Slim, dismissible notice at the top of the shell. Hidden once the user dismisses this version. */
export function AppUpdateBanner(): JSX.Element {
  const updates = useAppUpdatesStore();
  const app = (): AppUpdateSummary => updates.summary().app;
  const status = (): AppUpdateStatus | null => app().status;
  const canInstall = (): boolean =>
    canInstallAppUpdate(status(), updates.appUpdateProgress().phase);
  const visible = (): boolean => shouldShowAppUpdateBanner(status(), updates.dismissedVersion());
  const unsupportedReason = (): string | undefined => status()?.unsupported_reason || undefined;

  const handleDownload = (): void => {
    const target = app().downloadUrl ?? app().releaseUrl;
    if (target !== null) {
      openExternal(target);
    }
  };

  const handleDismiss = (): void => {
    const version = app().latestVersion;
    if (version !== null) {
      updates.dismissBanner(version);
    }
  };

  return (
    <Show when={visible()}>
      <div
        role="status"
        data-testid="app-update-banner"
        class="surface-banner mx-4 mt-3 flex shrink-0 flex-wrap items-center gap-x-3 gap-y-2 rounded-floating border-line bg-accent-bg px-3 py-2 text-body text-fg"
      >
        <span
          class="i-mdi-arrow-up-circle-outline size-4 shrink-0 text-accent-text"
          aria-hidden="true"
        />
        <span class="min-w-0 flex-1">
          <span class="text-body-strong">Fabrik {app().latestVersion} is available</span>
          <Show when={!canInstall() && unsupportedReason() !== undefined}>
            <span class="ml-2 text-meta text-muted">{unsupportedReason()}</span>
          </Show>
        </span>

        <Show when={app().releaseUrl !== null}>
          <Button
            variant="ghost"
            size="sm"
            data-testid="app-update-release-notes"
            onClick={() => {
              const url = app().releaseUrl;
              if (url !== null) {
                openExternal(url);
              }
            }}
          >
            Release notes
          </Button>
        </Show>

        <Show
          when={canInstall()}
          fallback={
            <Button
              variant="secondary"
              size="sm"
              data-testid="app-update-download"
              onClick={handleDownload}
            >
              Download
            </Button>
          }
        >
          <Button
            variant="primary"
            size="sm"
            data-testid="app-update-install"
            onClick={() => updates.openInstallDialog()}
          >
            Install
          </Button>
        </Show>

        <FastTip label="Dismiss this update notice">
          <Button
            variant="ghost"
            size="icon"
            aria-label="Dismiss update notice"
            data-testid="app-update-dismiss"
            class="size-7 shrink-0"
            onClick={handleDismiss}
          >
            <span class="i-mdi-close size-4" aria-hidden="true" />
          </Button>
        </FastTip>
      </div>
    </Show>
  );
}
