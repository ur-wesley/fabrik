import { For, Show, createEffect, createSignal, splitProps, type JSX } from 'solid-js';
import { toast } from 'solid-sonner';
import { Capability } from '../../../bindings/github.com/ur-wesley/fabrik/gui/internal/remoteserver/models';
import { Badge } from '../../components/ui/badge';
import { Button } from '../../components/ui/button';
import { Spinner } from '../../components/ui/spinner';
import { api } from '../../lib/api';
import { createAsyncDecisionPreset } from '../../lib/decision-machine';
import type { MCPConfigStatus, T3MCPReport } from '../../types/canvas';
import { useRemotePermissions } from '../environments/use-remote-permissions';
import { HighlightText, useSettingsSearch } from './settings-highlight';
import { matchesSearchQuery } from './settings-search';
import { GroupLabel, SettingCard } from './settings-ui';
import { T3McpConfigList } from './t3-mcp-config-list';
import { T3McpLiveServers } from './t3-mcp-live-servers';

export interface T3McpWiringCardProps {
  readonly repoPath?: string | null;
  readonly active?: boolean;
}

function isLoadingStatus(status: string): boolean {
  return status === 'loading' || status === 'revalidating';
}

export function T3McpWiringCard(props: T3McpWiringCardProps): JSX.Element {
  const perms = useRemotePermissions();
  const [local] = splitProps(props, ['repoPath', 'active']);
  const search = useSettingsSearch();

  const [report, setReport] = createSignal<T3MCPReport | null>(null);
  const [selectedTargets, setSelectedTargets] = createSignal<Readonly<Record<string, boolean>>>({});

  const repo = (): string => (local.repoPath ?? '').trim();
  const visible = (): boolean => local.active !== false;

  const inspectMachine = createAsyncDecisionPreset<string, T3MCPReport>({
    id: 'settings-t3-mcp:inspect',
    run: async (repoPath) => {
      const res = await api.canvasInspectT3MCPWiring(repoPath);
      if (res.isErr()) {
        throw new Error(res.error.message);
      }
      return res.value;
    },
    onTransition: (entry, snap) => {
      if (entry.eventType === '$OK' && snap.context.data !== null) {
        setReport(snap.context.data);
      }
    },
  });

  const wireMachine = createAsyncDecisionPreset<
    { readonly repoPath: string; readonly targets: readonly string[] },
    T3MCPReport
  >({
    id: 'settings-t3-mcp:wire',
    run: async (input) => {
      const res = await api.canvasEnsureT3MCPWiringTargets(input.repoPath, input.targets);
      if (res.isErr()) {
        throw new Error(res.error.message);
      }
      return res.value;
    },
    onTransition: (entry, snap) => {
      if (entry.eventType === '$OK' && snap.context.data !== null) {
        setReport(snap.context.data);
        setSelectedTargets({});
      }
    },
  });

  createEffect(() => {
    const currentRepo = repo();
    if (!visible()) {
      return;
    }
    inspectMachine.send({ type: 'LOAD', input: currentRepo });
  });

  const inspecting = (): boolean => isLoadingStatus(inspectMachine.status());
  const wiring = (): boolean => isLoadingStatus(wireMachine.status());
  const busy = (): boolean => inspecting() || wiring();
  const canSetup = (): boolean => perms.can(Capability.CapMachineSetup);

  const errorMessage = (): string | null =>
    wireMachine.context().error ?? inspectMachine.context().error;

  const configs = (): readonly MCPConfigStatus[] => report()?.configs ?? [];
  const warnings = (): readonly string[] => report()?.warnings ?? [];
  const agentServers = () => report()?.agent_servers ?? [];
  const gatewayServers = () => report()?.gateway_servers ?? [];
  const startupFailures = () => report()?.startup_failures ?? [];

  const checkedKinds = (): string[] =>
    configs()
      .filter((cfg) => selectedTargets()[cfg.kind] === true)
      .map((cfg) => cfg.kind);

  const hasCheckedProjectWithoutRepo = (): boolean =>
    repo() === '' &&
    configs().some((cfg) => selectedTargets()[cfg.kind] === true && cfg.scope === 'project');

  const wireRepoDisabledTitle = (): string | undefined => {
    if (!canSetup()) {
      return perms.deniedTitle(Capability.CapMachineSetup);
    }
    if (repo() === '') {
      return 'Select a repository to wire project MCP configs';
    }
    if (busy()) {
      return 'MCP wiring check is in progress';
    }
    return undefined;
  };

  const wireSelectedDisabledTitle = (): string | undefined => {
    if (!canSetup()) {
      return perms.deniedTitle(Capability.CapMachineSetup);
    }
    if (hasCheckedProjectWithoutRepo()) {
      return 'Select a repository for project-scoped targets';
    }
    if (busy()) {
      return 'MCP wiring check is in progress';
    }
    return undefined;
  };

  const handleRecheck = (): void => {
    if (busy()) {
      return;
    }
    inspectMachine.send({ type: 'LOAD', input: repo() });
  };

  const runWireTargets = async (targets: readonly string[], label: string): Promise<void> => {
    if (busy()) {
      return;
    }
    wireMachine.send({ type: 'LOAD', input: { repoPath: repo(), targets } });
    await wireMachine.tryWaitFor((snap) => !isLoadingStatus(snap.status));
    const snap = wireMachine.snapshot();
    if (snap.context.error !== null) {
      toast.error(snap.context.error);
      return;
    }
    toast.success(label);
  };

  const sectionMatch = (): boolean =>
    search.query().trim() !== '' &&
    matchesSearchQuery(
      search.query(),
      'T3 Code & Fabrik MCP Wiring',
      't3 mcp wiring',
      'wire repo mcp',
      'mcp gateway',
      '.mcp.json',
      'opencode.json',
      '.cursor/mcp.json',
    );

  return (
    <div
      class="mt-6"
      data-testid="t3-mcp-wiring-card"
      data-search-match={sectionMatch() ? 'true' : undefined}
    >
      <div class="mb-2 flex flex-wrap items-center justify-between gap-2">
        <div class="flex flex-wrap items-center gap-2">
          <GroupLabel>
            <HighlightText text="T3 Code & Fabrik MCP Wiring" />
          </GroupLabel>
          <Show when={report() !== null}>
            <Badge
              variant={report()?.binary_found === true ? 'success' : 'danger'}
              data-testid="t3-mcp-binary-badge"
            >
              {report()?.binary_found === true ? 'Found' : 'Missing'}
            </Badge>
            <Badge
              variant={report()?.project_wired === true ? 'success' : 'neutral'}
              data-testid="t3-mcp-project-badge"
            >
              {report()?.project_wired === true ? 'Project wired' : 'Not wired'}
            </Badge>
            <Show when={report()?.engine_reachable === true}>
              <Badge
                variant={report()?.fabrik_detected_by_t3 === true ? 'success' : 'warning'}
                dot
                data-testid="t3-mcp-live-badge"
              >
                {report()?.fabrik_detected_by_t3 === true ? 'Live in T3' : 'Not seen by T3'}
              </Badge>
            </Show>
          </Show>
        </div>

        <div class="flex flex-wrap items-center gap-2">
          <Button
            type="button"
            size="sm"
            variant="secondary"
            disabled={busy()}
            onClick={handleRecheck}
            data-testid="t3-mcp-recheck-btn"
          >
            <Show when={!inspecting()} fallback={<Spinner size="xs" />}>
              <span class="i-mdi-refresh size-3.5" aria-hidden="true" />
            </Show>
            <span>Recheck</span>
          </Button>
          <Button
            type="button"
            size="sm"
            variant="primary"
            disabled={repo() === '' || !canSetup() || busy()}
            title={wireRepoDisabledTitle()}
            onClick={() => void runWireTargets([], 'Wired repository MCP configs')}
            data-testid="t3-mcp-wire-repo-btn"
          >
            <Show when={!wiring()} fallback={<Spinner size="xs" />}>
              <span class="i-mdi-puzzle-plus-outline size-3.5" aria-hidden="true" />
            </Show>
            <span>Wire Repo MCP</span>
          </Button>
        </div>
      </div>

      <Show when={warnings().length > 0}>
        <div
          role="alert"
          data-testid="t3-mcp-warnings"
          class="mb-2 flex flex-col gap-0.5 rounded-card border border-warning/30 bg-warning/10 px-3 py-2 text-meta text-fg"
        >
          <span class="font-medium text-warning">MCP wiring warnings</span>
          <For each={warnings()}>{(warn) => <span class="text-code text-muted">{warn}</span>}</For>
        </div>
      </Show>

      <Show when={errorMessage() !== null}>
        <p role="alert" data-testid="t3-mcp-error" class="mb-2 text-meta text-danger">
          {errorMessage() ?? ''}
        </p>
      </Show>

      <SettingCard>
        <Show
          when={!inspecting() || report() !== null}
          fallback={
            <div class="flex items-center gap-2 px-4 py-3 text-meta text-muted">
              <Spinner size="xs" />
              <span>Inspecting T3 MCP wiring…</span>
            </div>
          }
        >
          <T3McpConfigList
            configs={configs()}
            repoPath={repo()}
            selectedTargets={selectedTargets()}
            checkedCount={checkedKinds().length}
            canSetup={canSetup()}
            busy={busy()}
            wiring={wiring()}
            hasCheckedProjectWithoutRepo={hasCheckedProjectWithoutRepo()}
            wireSelectedDisabledTitle={wireSelectedDisabledTitle()}
            onToggleTarget={(kind, checked) =>
              setSelectedTargets((prev) => ({ ...prev, [kind]: checked }))
            }
            onWireSelected={() =>
              void runWireTargets(
                checkedKinds(),
                `Wired ${checkedKinds().length} MCP target${checkedKinds().length === 1 ? '' : 's'}`,
              )
            }
          />
          <T3McpLiveServers
            engineReachable={report()?.engine_reachable === true}
            gatewayEnabled={report()?.gateway_enabled === true}
            agentServers={agentServers()}
            gatewayServers={gatewayServers()}
            startupFailures={startupFailures()}
          />
        </Show>
      </SettingCard>
    </div>
  );
}
