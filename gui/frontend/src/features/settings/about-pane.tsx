import { For, Show, onMount, type JSX } from 'solid-js';
import { toast } from 'solid-sonner';
import { FastTip, TruncateTooltip } from '../../components/ui/action-tooltip';
import { AppIcon } from '../../components/ui/app-icon';
import { Badge } from '../../components/ui/badge';
import { Button } from '../../components/ui/button';
import { api } from '../../lib/api';
import { cn } from '../../lib/utils';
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

  onMount(() => {
    if (cliStore.status() === null) {
      void cliStore.check();
    }
  });

  const guiVersion = (): string => cliStore.status()?.gui_version || cliStore.appVersion();
  const cliVersion = (): string | undefined => {
    const v = cliStore.status()?.cli_version;
    return v !== undefined && v !== '' ? v : undefined;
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
            <span class="text-code text-fg">v{guiVersion()}</span>
          </SettingRow>

          <SettingRow
            label="CLI version"
            hint="Resolved fabrik binary version"
            searchKeywords={`about cli version ${cliVersion() ?? 'not detected'}`}
          >
            <Show
              when={cliVersion() !== undefined}
              fallback={<Badge variant="neutral">not detected</Badge>}
            >
              <span class="text-code text-fg">v{cliVersion()}</span>
            </Show>
          </SettingRow>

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
