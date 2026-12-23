import { For, Show, onMount, type JSX } from 'solid-js';
import { isLocalEnv } from '../../lib/api/env-runtime';
import { LOCAL_ONLY_TOOLTIP } from '../../lib/local-only';
import { toast } from 'solid-sonner';
import { TruncateTooltip } from '../../components/ui/action-tooltip';
import { Badge, type BadgeVariant } from '../../components/ui/badge';
import { Button } from '../../components/ui/button';
import { useAppContext } from '../../context/app-context';
import { cn } from '../../lib/utils';
import { useAppUpdatesStore } from '../../stores/app-updates-store';
import { useCliStatusStore } from '../../stores/cli-status-store';
import { McpServersCard } from './mcp-servers-card';
import { RtkSettingsCard } from './rtk-settings-card';
import { T3McpWiringCard } from './t3-mcp-wiring-card';
import { HighlightText, searchRowClass, useSettingsSearch } from './settings-highlight';
import { matchesSearchQuery } from './settings-search';
import { GroupLabel, PaneTitle, SettingCard, SettingRow, sectionById } from './settings-ui';

const MCP_CONFIG_SNIPPET = '{"mcpServers":{"fabrik":{"command":"fabrik","args":["mcp"]}}}';
const OPENCODE_MCP_CONFIG_SNIPPET =
  '{"mcp":{"fabrik":{"type":"local","command":["fabrik","mcp"],"enabled":true}}}';

const INSTALL_SNIPPETS: readonly {
  readonly label: string;
  readonly hint: string;
  readonly cmd: string;
}[] = [
  {
    label: 'npm (CLI + MCP)',
    hint: 'Global prebuilt binary via npm',
    cmd: 'npm i -g @ur-wesley/fabrik',
  },
  {
    label: 'Bun (CLI + MCP)',
    hint: 'Global prebuilt binary via bun',
    cmd: 'bun add -g @ur-wesley/fabrik',
  },
  {
    label: 'Go install',
    hint: 'Compile pure-Go CLI from source',
    cmd: 'go install github.com/ur-wesley/fabrik/cli/cmd/fabrik@latest',
  },
  {
    label: 'MCP stdio config (mcpServers)',
    hint: 'For Grok Build (Cursor) / Claude / Antigravity / Gemini / Pi',
    cmd: MCP_CONFIG_SNIPPET,
  },
  {
    label: 'MCP config (OpenCode)',
    hint: 'For opencode.json',
    cmd: OPENCODE_MCP_CONFIG_SNIPPET,
  },
];

function badgeVariantFor(status: string | undefined): BadgeVariant {
  if (status === 'ok') {
    return 'success';
  }
  if (status === 'outdated' || status === 'mismatch') {
    return 'warning';
  }
  if (status === 'missing' || status === 'broken') {
    return 'danger';
  }
  return 'neutral';
}

function copyText(text: string, label: string): void {
  void navigator.clipboard
    .writeText(text)
    .then(() => {
      toast.success(`Copied ${label}`);
    })
    .catch(() => {
      toast.error('Copy failed');
    });
}

export function CliPane(): JSX.Element {
  const [appState] = useAppContext();
  const cliStore = useCliStatusStore();
  const updatesStore = useAppUpdatesStore();
  const search = useSettingsSearch();

  onMount(() => {
    if (cliStore.status() === null) {
      void cliStore.check();
    }
  });

  const st = () => cliStore.status();
  const busy = (): boolean => cliStore.checking() || cliStore.updating();

  const handleInstall = (): void => {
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

  const handleSelect = (): void => {
    void cliStore.selectBinary().then((next) => {
      const err = cliStore.error();
      if (err !== null && err !== '') {
        toast.error(err);
        return;
      }
      if (next !== null && next.resolved_path !== '') {
        toast.success(`CLI path set to ${next.resolved_path}`);
      }
    });
  };

  const handleClear = (): void => {
    void cliStore.clearCustomPath().then(() => {
      toast.success('Cleared custom CLI path');
    });
  };

  return (
    <section data-testid="settings-cli">
      <PaneTitle
        section={sectionById('cli')}
        actions={
          <>
            <Button
              size="sm"
              variant="secondary"
              disabled={busy()}
              onClick={() => {
                void cliStore.check();
              }}
              data-testid="cli-pane-recheck"
            >
              <span class="i-mdi-refresh size-4" aria-hidden="true" />
              <span>{cliStore.checking() ? 'Checking…' : 'Re-check'}</span>
            </Button>
            <Button
              size="sm"
              variant="primary"
              disabled={busy() || !isLocalEnv()}
              title={isLocalEnv() ? undefined : LOCAL_ONLY_TOOLTIP}
              onClick={handleInstall}
              data-testid="cli-pane-install"
            >
              <span class="i-mdi-download-outline size-4" aria-hidden="true" />
              <span>{cliStore.updating() ? 'Installing…' : 'Install / Update CLI'}</span>
            </Button>
          </>
        }
      />

      <div>
        <GroupLabel>Status</GroupLabel>
        <SettingCard>
          <SettingRow label="CLI status" hint={st()?.error || 'Probed against GUI version'}>
            <Badge variant={badgeVariantFor(st()?.status)} data-testid="cli-status-badge">
              {st()?.status ?? 'checking'}
            </Badge>
          </SettingRow>
          <SettingRow label="GUI version" hint="Embedded desktop release version">
            <span class="text-code text-fg">v{st()?.gui_version || cliStore.appVersion()}</span>
          </SettingRow>
          <SettingRow label="CLI version" hint="Output from `fabrik version`">
            <div class="flex items-center justify-end gap-2">
              <span class="text-code text-fg">
                {st()?.cli_version ? `v${st()?.cli_version}` : 'not detected'}
              </span>
              <Show
                when={
                  updatesStore.summary().cli.upstreamUpdateAvailable &&
                  updatesStore.summary().cli.latestVersion !== null
                }
              >
                <Badge variant="warning" data-testid="cli-upstream-badge">
                  Latest v{updatesStore.summary().cli.latestVersion}
                </Badge>
              </Show>
            </div>
          </SettingRow>
          <SettingRow label="MCP server (`fabrik mcp`)" hint="Stdio MCP router for coding agents">
            <Badge variant={st()?.supports_mcp ? 'success' : 'danger'}>
              {st()?.supports_mcp ? 'ready' : 'unavailable'}
            </Badge>
          </SettingRow>
          <SettingRow label="Code graph snapshot" hint="Required for GUI graph exploration">
            <Badge variant={st()?.supports_snapshot ? 'success' : 'warning'}>
              {st()?.supports_snapshot ? 'supported' : 'missing'}
            </Badge>
          </SettingRow>
        </SettingCard>
      </div>

      <div class="mt-6">
        <GroupLabel>Binary Resolution</GroupLabel>
        <SettingCard>
          <SettingRow
            label="Resolved binary"
            hint={st()?.source ? `Source: ${st()?.source}` : 'Waiting for probe'}
            searchKeywords={st()?.resolved_path || 'not found'}
          >
            <TruncateTooltip
              title={st()?.resolved_path || 'none'}
              triggerClass="block max-w-xs truncate text-code text-fg"
            >
              <HighlightText text={st()?.resolved_path || 'not found'} />
            </TruncateTooltip>
          </SettingRow>
          <SettingRow
            label="Managed install target"
            hint="Used by one-click GUI installer/updater"
            searchKeywords={st()?.managed_install_path || 'io.w4y.fabrik/bin/fabrik'}
          >
            <TruncateTooltip
              title={st()?.managed_install_path || 'AppData/io.w4y.fabrik/bin/fabrik'}
              triggerClass="block max-w-xs truncate text-code text-muted"
            >
              <HighlightText
                text={st()?.managed_install_path || 'AppData/io.w4y.fabrik/bin/fabrik'}
              />
            </TruncateTooltip>
          </SettingRow>
          <SettingRow
            label="Custom binary override"
            hint="Persisted in AppData/io.w4y.fabrik/gui-cli.json"
            searchKeywords={`locate binary ${st()?.custom_path ?? ''}`}
          >
            <div class="flex items-center gap-2">
              <Button
                size="sm"
                variant="secondary"
                disabled={busy() || !isLocalEnv()}
                title={isLocalEnv() ? undefined : LOCAL_ONLY_TOOLTIP}
                onClick={handleSelect}
              >
                Locate binary…
              </Button>
              <Show when={(st()?.custom_path ?? '') !== ''}>
                <Button
                  size="sm"
                  variant="ghost"
                  disabled={busy() || !isLocalEnv()}
                  title={isLocalEnv() ? undefined : LOCAL_ONLY_TOOLTIP}
                  onClick={handleClear}
                >
                  Reset
                </Button>
              </Show>
            </div>
          </SettingRow>
        </SettingCard>
      </div>

      <RtkSettingsCard />

      <T3McpWiringCard repoPath={appState.currentRepo} active={appState.screen === 'settings'} />

      <McpServersCard repoPath={appState.currentRepo} active={appState.screen === 'settings'} />

      <div class="mt-6">
        <GroupLabel>Standalone CLI + MCP Install</GroupLabel>
        <SettingCard>
          <For each={INSTALL_SNIPPETS}>
            {(item) => (
              <SettingRow label={item.label} hint={item.hint} searchKeywords={item.cmd}>
                <div class="flex items-center gap-2">
                  <code class="max-w-xs truncate rounded-control bg-panel px-2 py-1 text-code text-fg">
                    <HighlightText text={item.cmd} />
                  </code>
                  <Button
                    size="icon"
                    variant="ghost"
                    aria-label={`Copy ${item.label}`}
                    onClick={() => copyText(item.cmd, item.label)}
                    class="size-7 shrink-0"
                  >
                    <span class="i-mdi-content-copy size-3.5" aria-hidden="true" />
                  </Button>
                </div>
              </SettingRow>
            )}
          </For>
        </SettingCard>
      </div>

      <Show when={(st()?.attempted_paths?.length ?? 0) > 0}>
        <div class="mt-6">
          <GroupLabel>Attempted Probe Paths</GroupLabel>
          <SettingCard>
            <ul class="divide-y divide-line">
              <For each={st()?.attempted_paths ?? []}>
                {(candidate) => {
                  const isMatch = (): boolean =>
                    search.query().trim() !== '' &&
                    matchesSearchQuery(search.query(), 'Attempted Probe Paths', candidate);
                  return (
                    <li
                      data-search-match={isMatch() ? 'true' : undefined}
                      class={cn(
                        'px-4 py-2 text-code text-muted break-all',
                        searchRowClass(search.query(), isMatch()),
                      )}
                    >
                      <HighlightText text={candidate} />
                    </li>
                  );
                }}
              </For>
            </ul>
          </SettingCard>
        </div>
      </Show>
    </section>
  );
}
