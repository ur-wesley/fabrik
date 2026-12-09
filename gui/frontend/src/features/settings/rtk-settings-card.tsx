import { Show, createEffect, createSignal, onMount, type JSX } from 'solid-js';
import { toast } from 'solid-sonner';
import { TruncateTooltip } from '../../components/ui/action-tooltip';
import { Badge, type BadgeVariant } from '../../components/ui/badge';
import { Button } from '../../components/ui/button';
import { SegmentedControl } from '../../components/ui/segmented-control';
import { Switch } from '../../components/ui/switch';
import { useAppContext } from '../../context/app-context';
import { useRtkStatusStore } from '../../stores/rtk-status-store';
import { useSettingsConfigStore } from './settings-config-store';
import { GroupLabel, SettingCard, SettingRow } from './settings-ui';
import { useRemotePermissions } from '../environments/use-remote-permissions';
import { Capability } from '../../../bindings/github.com/ur-wesley/fabrik/gui/internal/remoteserver/models';

type GainScope = 'global' | 'project';

function formatTokenCount(count: number): string {
  if (!Number.isFinite(count) || count <= 0) {
    return '0';
  }
  if (count >= 1_000_000) {
    return `${(count / 1_000_000).toFixed(1)}M`;
  }
  if (count >= 1_000) {
    return `${(count / 1_000).toFixed(1)}k`;
  }
  return String(Math.round(count));
}

function badgeForRtk(
  installed: boolean,
  err: string | undefined,
): {
  readonly variant: BadgeVariant;
  readonly label: string;
} {
  if (!installed) {
    return { variant: 'warning', label: 'missing' };
  }
  if (err !== undefined && err !== '') {
    return { variant: 'warning', label: 'error' };
  }
  return { variant: 'success', label: 'ready' };
}

export function RtkSettingsCard(): JSX.Element {
  const perms = useRemotePermissions();
  const [state] = useAppContext();
  const rtkStore = useRtkStatusStore();
  const configStore = useSettingsConfigStore();
  const [scope, setScope] = createSignal<GainScope>('global');

  const currentRepo = (): string => (state.currentRepo ?? '').trim();
  const targetRepo = (): string => (scope() === 'project' ? currentRepo() : '');

  onMount(() => {
    configStore.ensureLoaded();
    if (rtkStore.status() === null) {
      void rtkStore.check();
    }
  });

  // The first run covers mount. Later repo or scope changes are skipped while another screen is
  // shown; the screen flip re-runs this effect, which then reads the newest repo.
  let primed = false;
  createEffect(() => {
    const nextScope = scope();
    const repo = nextScope === 'project' ? currentRepo() : '';
    if (nextScope === 'project' && repo === '') {
      setScope('global');
      return;
    }
    if (primed && state.screen !== 'settings') {
      return;
    }
    primed = true;
    void rtkStore.refreshGain(repo);
  });

  const st = () => rtkStore.status();
  const gain = () => rtkStore.gain();
  const rtkCfg = () => configStore.config().rtk;
  const busy = (): boolean => rtkStore.checking() || rtkStore.updating();
  // RTK is machine-level tooling: its switches need machine_setup on a remote.
  const canMachineSetup = (): boolean => perms.can(Capability.CapMachineSetup);
  const machineSetupTitle = (): string | undefined => perms.deniedTitle(Capability.CapMachineSetup);

  const updateRtk = (patch: Partial<ReturnType<typeof rtkCfg>>): void => {
    const cur = rtkCfg();
    void configStore
      .persistRtk({
        enabled: patch.enabled ?? cur.enabled,
        auto_rewrite_workflows: patch.auto_rewrite_workflows ?? cur.auto_rewrite_workflows,
        ultra_compact: patch.ultra_compact ?? cur.ultra_compact,
        binary_path: patch.binary_path ?? cur.binary_path,
      })
      .then(() => {
        void rtkStore.check();
      });
  };

  const handleInstall = (): void => {
    void rtkStore.installOrUpdate().then((next) => {
      const err = rtkStore.error();
      if (err !== null && err !== '') {
        toast.error(`RTK install failed: ${err}`);
        return;
      }
      if (next?.installed) {
        toast.success(`RTK ${next.version ? `v${next.version}` : ''} ready`.trim());
      }
    });
  };

  const statusBadge = () => badgeForRtk(st()?.installed ?? false, st()?.error);

  return (
    <div class="mt-6" data-testid="settings-rtk">
      <div class="mb-2 flex items-center justify-between gap-2">
        <GroupLabel>RTK (Token Compression)</GroupLabel>
        <div class="flex items-center gap-2">
          <Button
            size="sm"
            variant="secondary"
            disabled={busy()}
            onClick={() => {
              void rtkStore.check();
              void rtkStore.refreshGain(targetRepo());
            }}
            data-testid="rtk-recheck"
          >
            <span class="i-mdi-refresh size-3.5" aria-hidden="true" />
            <span>{rtkStore.checking() ? 'Checking…' : 'Re-check'}</span>
          </Button>
          <Button
            size="sm"
            variant="primary"
            disabled={busy() || !perms.can(Capability.CapMachineSetup)}
            title={perms.deniedTitle(Capability.CapMachineSetup)}
            onClick={handleInstall}
            data-testid="rtk-install"
          >
            <span class="i-mdi-download-outline size-3.5" aria-hidden="true" />
            <span>{rtkStore.updating() ? 'Installing…' : 'Install / Update RTK'}</span>
          </Button>
        </div>
      </div>

      <SettingCard>
        <SettingRow
          label="RTK binary status"
          hint={
            st()?.error ||
            (st()?.version
              ? `v${st()?.version} (${st()?.source || 'resolved'})`
              : 'Bundled sidecar or managed ~/.fabrik/bin binary')
          }
          searchKeywords="rtk token compression binary status install update"
        >
          <Badge variant={statusBadge().variant} data-testid="rtk-status-badge">
            {statusBadge().label}
          </Badge>
        </SettingRow>

        <SettingRow
          label="Resolved RTK path"
          hint={st()?.source ? `Source: ${st()?.source}` : 'Waiting for probe'}
          searchKeywords={`rtk path ${st()?.resolved_path ?? ''}`}
        >
          <TruncateTooltip
            title={st()?.resolved_path || 'not found'}
            triggerClass="block max-w-xs truncate text-code text-fg"
          >
            {st()?.resolved_path || 'not found'}
          </TruncateTooltip>
        </SettingRow>

        <SettingRow
          label="Enable RTK for terminals & ACP agents"
          hint="Prepend bundled or managed rtk to PATH and export RTK_BIN for spawned shells and agents"
          searchKeywords="rtk path terminal acp agents"
        >
          <span class="inline-flex shrink-0" title={machineSetupTitle()}>
            <Switch
              aria-label="Enable RTK for terminals & ACP agents"
              checked={rtkCfg().enabled}
              disabled={configStore.saving() || !canMachineSetup()}
              onChange={(checked) => updateRtk({ enabled: checked })}
            />
          </span>
        </SettingRow>

        <SettingRow
          label="Auto-rewrite workflow shell & gate commands"
          hint="Run supported gate and shell steps through `rtk rewrite` to cut LLM context tokens"
          searchKeywords="rtk rewrite workflow gate shell"
        >
          <span class="inline-flex shrink-0" title={machineSetupTitle()}>
            <Switch
              aria-label="Auto-rewrite workflow shell & gate commands"
              checked={rtkCfg().auto_rewrite_workflows}
              disabled={configStore.saving() || !canMachineSetup() || !rtkCfg().enabled}
              onChange={(checked) => updateRtk({ auto_rewrite_workflows: checked })}
            />
          </span>
        </SettingRow>

        <SettingRow
          label="Ultra-compact output mode"
          hint="Pass --ultra-compact to rtk rewrite for denser ASCII output"
          searchKeywords="rtk ultra compact"
        >
          <span class="inline-flex shrink-0" title={machineSetupTitle()}>
            <Switch
              aria-label="Ultra-compact output mode"
              checked={rtkCfg().ultra_compact}
              disabled={
                configStore.saving() ||
                !canMachineSetup() ||
                !rtkCfg().enabled ||
                !rtkCfg().auto_rewrite_workflows
              }
              onChange={(checked) => updateRtk({ ultra_compact: checked })}
            />
          </span>
        </SettingRow>

        <SettingRow
          label="Token savings (`rtk gain`)"
          hint={
            gain()?.available
              ? `${gain()?.total_commands ?? 0} commands · ${formatTokenCount(gain()?.total_saved ?? 0)} tokens saved`
              : gain()?.error || 'No RTK savings recorded yet'
          }
          searchKeywords="rtk gain savings tokens telemetry"
        >
          <div class="flex items-center gap-2">
            <Show when={currentRepo() !== ''}>
              <SegmentedControl
                aria-label="RTK gain scope"
                value={scope()}
                onChange={(val) => {
                  if (val === 'global' || val === 'project') {
                    setScope(val);
                  }
                }}
                options={[
                  { value: 'global', label: 'Global' },
                  { value: 'project', label: 'Project' },
                ]}
              />
            </Show>
            <Badge variant={gain()?.available ? 'success' : 'neutral'} data-testid="rtk-gain-badge">
              {gain()?.available
                ? `${(gain()?.avg_savings_pct ?? 0).toFixed(1)}% saved`
                : 'no data'}
            </Badge>
          </div>
        </SettingRow>
      </SettingCard>
    </div>
  );
}
