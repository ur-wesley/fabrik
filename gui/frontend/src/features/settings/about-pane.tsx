import { createSignal, For, Show, onMount, type JSX } from 'solid-js';
import { toast } from 'solid-sonner';
import { FastTip, TruncateTooltip } from '../../components/ui/action-tooltip';
import { AppIcon } from '../../components/ui/app-icon';
import { Badge } from '../../components/ui/badge';
import { Button } from '../../components/ui/button';
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '../../components/ui/dialog';
import { Spinner } from '../../components/ui/spinner';
import { Switch } from '../../components/ui/switch';
import { api } from '../../lib/api';
import { cn } from '../../lib/utils';
import { canInstallAppUpdate, useAppUpdatesStore } from '../../stores/app-updates-store';
import { useCliStatusStore } from '../../stores/cli-status-store';
import { ABOUT_USAGE_GROUPS, FABRIK_APP_META, type AboutUsageEntry } from './about-credits';
import { HighlightText, searchRowClass, useSettingsSearch } from './settings-highlight';
import { matchesSearchQuery } from './settings-search';
import { GroupLabel, PaneTitle, SettingCard, SettingRow, sectionById } from './settings-ui';

function openExternal(url: string): void {
  void api.openExternalURL(url).then((res) => {
    if (res.isErr()) {
      toast.error(res.error.message);
    }
  });
}

function buildDiagnosticsSummary(guiVersion: string, cliVersion: string | undefined): string {
  const lines = [
    `${FABRIK_APP_META.name} GUI: v${guiVersion}`,
    `Fabrik CLI: ${cliVersion ? `v${cliVersion}` : 'not detected'}`,
    `License: ${FABRIK_APP_META.license}`,
    `Repository: ${FABRIK_APP_META.repoUrl}`,
    `Platform: ${typeof navigator !== 'undefined' ? navigator.userAgent : 'unknown'}`,
    '',
    'Key Usages:',
    ...ABOUT_USAGE_GROUPS.flatMap((group) =>
      group.entries.map((entry) => `- ${entry.name} (${entry.authorOrOrg}) — ${entry.license}`),
    ),
  ];
  return lines.join('\n');
}

function AboutUsageRow(props: {
  readonly entry: AboutUsageEntry;
  readonly groupTitle: string;
}): JSX.Element {
  const search = useSettingsSearch();
  const hasQuery = (): boolean => search.query().trim() !== '';
  const isMatch = (): boolean =>
    hasQuery() &&
    matchesSearchQuery(
      search.query(),
      props.groupTitle,
      props.entry.name,
      props.entry.authorOrOrg,
      props.entry.role,
      props.entry.usageDetail,
      props.entry.license,
      ...(props.entry.keywords ?? []),
    );

  return (
    <div
      data-search-match={isMatch() ? 'true' : undefined}
      data-testid={`about-usage-${props.entry.id}`}
      class={cn(
        'flex items-start justify-between gap-4 border-b border-line px-4 py-3 last:border-b-0',
        searchRowClass(search.query(), isMatch()),
      )}
    >
      <div class="min-w-0 flex-1">
        <div class="flex flex-wrap items-center gap-2">
          <span class="text-body-strong text-fg">
            <HighlightText text={props.entry.name} />
          </span>
          <Badge variant="neutral">
            <HighlightText text={props.entry.license} />
          </Badge>
        </div>
        <p class="mt-0.5 text-meta text-fg">
          <HighlightText text={props.entry.role} />
        </p>
        <p class="mt-0.5 text-meta text-muted">
          <HighlightText text={props.entry.usageDetail} />
        </p>
      </div>

      <div class="flex shrink-0 items-center gap-2 pt-0.5">
        <TruncateTooltip
          title={props.entry.authorOrOrg}
          triggerClass="max-w-36 truncate text-code text-muted"
        >
          <HighlightText text={props.entry.authorOrOrg} />
        </TruncateTooltip>
        <FastTip label={`Open ${props.entry.name}`}>
          <Button
            type="button"
            variant="ghost"
            size="icon"
            aria-label={`Open ${props.entry.name}`}
            onClick={() => openExternal(props.entry.url)}
            class="size-control-md shrink-0 text-muted hover:text-fg"
          >
            <span class="i-mdi-open-in-new size-4" aria-hidden="true" />
          </Button>
        </FastTip>
      </div>
    </div>
  );
}

export function AboutPane(): JSX.Element {
  const cliStore = useCliStatusStore();
  const updatesStore = useAppUpdatesStore();

  onMount(() => {
    if (cliStore.status() === null) {
      void cliStore.check();
    }
    if (updatesStore.appUpdate() === null) {
      void updatesStore.checkAppUpdate(false);
    }
    void updatesStore.refreshRestorePrevious();
  });

  const [restoreConfirmOpen, setRestoreConfirmOpen] = createSignal(false);
  const canInstall = (): boolean =>
    canInstallAppUpdate(updates().app.status, updatesStore.appUpdateProgress().phase);
  const unsupportedReason = (): string | undefined =>
    updates().app.status?.unsupported_reason || undefined;

  const checkedText = (): string => {
    const checkedAt = updates().app.checkedAt;
    if (checkedAt === null || checkedAt === '') {
      return 'Never';
    }
    const date = new Date(checkedAt);
    return Number.isNaN(date.getTime()) ? 'Unknown' : date.toLocaleString();
  };

  const handleRestore = (): void => {
    setRestoreConfirmOpen(false);
    void updatesStore.restorePrevious().then((message) => {
      if (message !== null) {
        toast.error(message);
      }
    });
  };

  const guiVersion = (): string => cliStore.status()?.gui_version || cliStore.appVersion();
  const cliVersion = (): string | undefined => {
    const v = cliStore.status()?.cli_version;
    return v !== undefined && v !== '' ? v : undefined;
  };
  const updates = (): ReturnType<typeof updatesStore.summary> => updatesStore.summary();

  const latestText = (): string => {
    const app = updates().app;
    if (app.latestVersion !== null) {
      return `v${app.latestVersion}`;
    }
    if (updatesStore.checking()) {
      return 'Checking…';
    }
    return 'Unavailable';
  };

  const latestBadgeLabel = (): string => {
    const app = updates().app;
    if (app.updateAvailable) {
      return 'Update available';
    }
    if (app.status?.status === 'dev') {
      return 'Dev build';
    }
    if (app.latestVersion !== null) {
      return 'Up to date';
    }
    return 'Unavailable';
  };

  const latestBadgeVariant = (): 'warning' | 'success' | 'neutral' => {
    const app = updates().app;
    if (app.updateAvailable) {
      return 'warning';
    }
    if (app.latestVersion !== null && app.status?.status !== 'dev') {
      return 'success';
    }
    return 'neutral';
  };

  const cliUpdateBadgeText = (): string => {
    const cli = updates().cli;
    if (cli.needsLocalAction) {
      return cli.status?.status ?? 'update';
    }
    if (cli.latestVersion !== null) {
      return `Latest v${cli.latestVersion}`;
    }
    return 'update';
  };

  const handleDownload = (): void => {
    const target = updates().app.downloadUrl ?? updates().app.releaseUrl;
    if (target !== null) {
      openExternal(target);
    }
  };

  const handleReleaseNotes = (): void => {
    const target = updates().app.releaseUrl;
    if (target !== null) {
      openExternal(target);
    }
  };

  const copyDiagnostics = (): void => {
    const text = buildDiagnosticsSummary(guiVersion(), cliVersion());
    void navigator.clipboard
      .writeText(text)
      .then(() => {
        toast.success('Copied About & diagnostics summary');
      })
      .catch(() => {
        toast.error('Copy failed');
      });
  };

  return (
    <section data-testid="settings-about">
      <PaneTitle
        section={sectionById('about')}
        actions={
          <>
            <Button
              type="button"
              size="sm"
              variant="secondary"
              disabled={updatesStore.checking()}
              onClick={() => {
                void updatesStore.checkAll(true);
              }}
              data-testid="about-check-updates"
            >
              <Show
                when={updatesStore.checking()}
                fallback={<span class="i-mdi-refresh size-4" aria-hidden="true" />}
              >
                <Spinner size="sm" />
              </Show>
              <span>Check for updates</span>
            </Button>
            <Button
              type="button"
              size="sm"
              variant="secondary"
              onClick={copyDiagnostics}
              data-testid="about-copy-diagnostics"
            >
              <span class="i-mdi-content-copy size-4" aria-hidden="true" />
              <span>Copy diagnostics</span>
            </Button>
            <Button
              type="button"
              size="sm"
              variant="secondary"
              onClick={() => openExternal(FABRIK_APP_META.repoUrl)}
              data-testid="about-open-repo"
            >
              <span class="i-mdi-open-in-new size-4" aria-hidden="true" />
              <span>GitHub</span>
            </Button>
          </>
        }
      />

      <div>
        <GroupLabel>Application</GroupLabel>
        <SettingCard>
          <div class="flex flex-wrap items-center justify-between gap-4 border-b border-line px-4 py-4">
            <div class="flex min-w-0 items-center gap-3">
              <AppIcon class="size-10 shrink-0" title={FABRIK_APP_META.name} />
              <div class="min-w-0">
                <div class="flex flex-wrap items-center gap-2">
                  <span class="text-title text-fg">{FABRIK_APP_META.name}</span>
                  <Badge variant="info" data-testid="about-gui-version-badge">
                    v{guiVersion()}
                  </Badge>
                  <Badge variant="neutral">{FABRIK_APP_META.license}</Badge>
                </div>
                <p class="mt-0.5 text-meta text-muted">{FABRIK_APP_META.tagline}</p>
              </div>
            </div>
          </div>

          <SettingRow
            label="GUI version"
            hint="Desktop application build version"
            searchKeywords={`about gui version v${guiVersion()}`}
          >
            <div class="flex items-center justify-end gap-2">
              <span class="text-code text-fg">v{guiVersion()}</span>
              <Show when={updates().app.updateAvailable && updates().app.latestVersion !== null}>
                <Badge data-testid="about-gui-update-badge" variant="warning">
                  Update v{updates().app.latestVersion}
                </Badge>
              </Show>
            </div>
          </SettingRow>

          <SettingRow
            label="CLI version"
            hint="Resolved fabrik binary version"
            searchKeywords={`about cli version ${cliVersion() ?? 'not detected'}`}
          >
            <div class="flex items-center justify-end gap-2">
              <Show
                when={cliVersion() !== undefined}
                fallback={<Badge variant="neutral">not detected</Badge>}
              >
                <span class="text-code text-fg">v{cliVersion()}</span>
              </Show>
              <Show when={updates().cli.needsLocalAction || updates().cli.upstreamUpdateAvailable}>
                <Badge variant={updates().cli.isCritical ? 'danger' : 'warning'}>
                  {cliUpdateBadgeText()}
                </Badge>
              </Show>
            </div>
          </SettingRow>

          <SettingRow
            label="Latest release"
            hint={
              updates().app.error ??
              (updates().app.updateAvailable && !canInstall() ? unsupportedReason() : undefined) ??
              'Checks GitHub releases for ur-wesley/fabrik'
            }
            searchKeywords="about update release latest version download"
          >
            <div class="flex flex-wrap items-center justify-end gap-2">
              <span class="text-code text-fg">{latestText()}</span>
              <Badge data-testid="about-latest-status-badge" variant={latestBadgeVariant()}>
                {latestBadgeLabel()}
              </Badge>
              <Show when={updates().app.updateAvailable}>
                <Show
                  when={canInstall()}
                  fallback={
                    <Button
                      type="button"
                      size="sm"
                      variant="primary"
                      onClick={handleDownload}
                      data-testid="about-download-update"
                    >
                      <span>Download</span>
                    </Button>
                  }
                >
                  <Button
                    type="button"
                    size="sm"
                    variant="primary"
                    onClick={() => updatesStore.openInstallDialog()}
                    data-testid="about-install-update"
                  >
                    <span>Install</span>
                  </Button>
                </Show>
                <Button
                  type="button"
                  size="sm"
                  variant="ghost"
                  onClick={handleReleaseNotes}
                  data-testid="about-release-notes"
                >
                  <span>Release notes</span>
                </Button>
              </Show>
            </div>
          </SettingRow>

          <SettingRow
            label="Last checked"
            hint="Time of the most recent GitHub release check"
            searchKeywords="about update last checked time"
          >
            <span class="text-code text-muted" data-testid="about-last-checked">
              {checkedText()}
            </span>
          </SettingRow>

          <SettingRow
            label="Check for updates automatically"
            hint="Checks 10 seconds after launch, then every 6 hours"
            searchKeywords="about update automatic auto check toggle"
          >
            <Switch
              checked={updatesStore.autoCheckEnabled()}
              onChange={(next) => updatesStore.setAutoCheckEnabled(next)}
              aria-label="Check for updates automatically"
            />
          </SettingRow>

          <Show when={updatesStore.canRestorePrevious()}>
            <SettingRow
              label="Previous version"
              hint="Restores the Fabrik copy kept from before the last update"
              searchKeywords="about restore previous version rollback"
            >
              <Button
                type="button"
                size="sm"
                variant="secondary"
                onClick={() => setRestoreConfirmOpen(true)}
                data-testid="about-restore-previous"
              >
                <span>Restore previous version</span>
              </Button>
            </SettingRow>
          </Show>

          <SettingRow
            label="Source repository"
            hint={FABRIK_APP_META.repoUrl}
            searchKeywords="github repository source open source mit license"
          >
            <Button
              type="button"
              variant="ghost"
              size="sm"
              onClick={() => openExternal(FABRIK_APP_META.repoUrl)}
              class="gap-1.5 text-code text-accent-text hover:underline"
            >
              <span>{FABRIK_APP_META.repoLabel}</span>
              <span class="i-mdi-open-in-new size-3.5" aria-hidden="true" />
            </Button>
          </SettingRow>
        </SettingCard>
      </div>

      <Dialog open={restoreConfirmOpen()} onOpenChange={setRestoreConfirmOpen}>
        <DialogContent size="sm">
          <DialogHeader>
            <DialogTitle>Restore the previous version?</DialogTitle>
            <DialogDescription>
              Fabrik will restart with the copy kept from before the last update. Running agent work
              will be interrupted.
            </DialogDescription>
          </DialogHeader>
          <DialogFooter class="justify-end gap-2">
            <Button variant="ghost" size="sm" onClick={() => setRestoreConfirmOpen(false)}>
              Cancel
            </Button>
            <Button
              variant="danger"
              size="sm"
              data-testid="about-restore-confirm"
              onClick={handleRestore}
            >
              Restore and restart
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>

      <For each={ABOUT_USAGE_GROUPS}>
        {(group) => (
          <div class="mt-6">
            <GroupLabel>{group.title}</GroupLabel>
            <SettingCard>
              <For each={group.entries}>
                {(entry) => <AboutUsageRow entry={entry} groupTitle={group.title} />}
              </For>
            </SettingCard>
          </div>
        )}
      </For>
    </section>
  );
}
