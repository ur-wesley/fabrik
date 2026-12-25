import type { BadgeVariant } from '../../components/ui/badge';
import type { T3SetupChecklistAction } from './t3-setup-checklist';

export type T3EngineRuntimeState = 'running' | 'starting' | 'stopped' | 'not_installed' | 'error';
export type T3EngineBusyAction = 'restart' | 'install' | 'config' | 'mcp';

export interface T3EngineStatusView {
  readonly state: T3EngineRuntimeState;
  readonly binaryPath: string;
  readonly version: string;
  readonly pinnedVersion: string;
  readonly protocolVersion: string;
  readonly baseDir: string;
  readonly port: number;
  readonly attached: boolean;
  readonly configBaseDir: string;
  readonly configBinaryPath: string;
  readonly lastError: string;
  readonly mcpWired: boolean;
}

export interface T3EngineCardProps {
  readonly status: T3EngineStatusView | null;
  readonly loading?: boolean;
  readonly busyAction?: T3EngineBusyAction | null;
  readonly canManage?: boolean;
  readonly repoPath?: string;
  readonly providerReadyCount?: number;
  readonly hasReadyProvider?: boolean;
  readonly onRestart: () => void;
  readonly onInstallOrUpdate: () => void;
  readonly onRefresh: () => void;
  readonly onUpdateConfig?: (baseDir: string, binaryPath: string) => void;
  readonly onWireMCP?: () => void;
  readonly onOpenMcpSettings?: () => void;
}

export interface StatePresentation {
  readonly label: string;
  readonly variant: BadgeVariant;
}

export const T3_ENGINE_SEARCH_TERMS: readonly string[] = [
  't3 engine',
  'engine status',
  't3 code',
  't3code',
  't3 home',
  't3 binary',
  'attached',
  'managed',
  'reconnect',
  'binary path',
  'version',
  'pinned version',
  'protocol version',
  'base directory',
  'port',
  'mcp wiring',
  'wire fabrik mcp',
  'restart',
  'install',
  'update',
  'refresh',
  'chat surface',
  't3 chat',
  'classic chat',
  'web build folder',
];

export function formatT3Version(value: string): string {
  const clean = value.trim().replace(/^v/iu, '');
  return clean === '' ? '' : `v${clean}`;
}

export function t3TextOr(value: string | undefined, fallback: string): string {
  const clean = (value ?? '').trim();
  return clean === '' ? fallback : clean;
}

export function t3StatePresentation(
  state: T3EngineRuntimeState | null,
  checking: boolean,
): StatePresentation {
  if (state === null) {
    return checking
      ? { label: 'Checking…', variant: 'neutral' }
      : { label: 'Unavailable', variant: 'neutral' };
  }
  switch (state) {
    case 'running':
      return { label: 'Running', variant: 'success' };
    case 'starting':
      return { label: 'Starting…', variant: 'info' };
    case 'stopped':
      return { label: 'Stopped', variant: 'neutral' };
    case 'not_installed':
      return { label: 'Not installed', variant: 'warning' };
    case 'error':
      return { label: 'Error', variant: 'danger' };
    default:
      return { label: 'Unavailable', variant: 'neutral' };
  }
}

export function t3ActionBlockReason(
  manageable: boolean,
  busyAction: T3EngineBusyAction | null,
  loading: boolean,
  hasStatus: boolean,
): string {
  if (!manageable) {
    return 'Managed on the host machine';
  }
  if (busyAction !== null) {
    return 'An engine action is already running';
  }
  if (loading) {
    return 'Waiting for engine status';
  }
  if (!hasStatus) {
    return 'Engine status unavailable';
  }
  return '';
}

export function t3RestartLabel(busyAction: T3EngineBusyAction | null, attached: boolean): string {
  if (busyAction === 'restart') {
    return attached ? 'Reconnecting…' : 'Restarting…';
  }
  return attached ? 'Reconnect' : 'Restart';
}

export function t3InstallLabel(
  busyAction: T3EngineBusyAction | null,
  state: T3EngineRuntimeState | null,
  versionText: string,
  pinnedText: string,
): string {
  if (busyAction === 'install') {
    return state === 'not_installed' ? 'Installing…' : 'Updating…';
  }
  if (state === 'not_installed') {
    return 'Install';
  }
  if (pinnedText !== '' && versionText !== '' && pinnedText !== versionText) {
    return `Update to ${pinnedText}`;
  }
  return 'Install / update';
}

export function t3ChecklistRuntimeAction(opts: {
  readonly status: T3EngineStatusView | null;
  readonly manageable: boolean;
  readonly busyAction: T3EngineBusyAction | null;
  readonly canInstall: boolean;
  readonly canRestart: boolean;
  readonly restartLabel: string;
  readonly onInstallOrUpdate: () => void;
  readonly onRestart: () => void;
}): T3SetupChecklistAction | undefined {
  if (opts.status === null || !opts.manageable) {
    return undefined;
  }
  if (opts.status.state === 'not_installed') {
    return {
      label: opts.busyAction === 'install' ? 'Installing…' : 'Install T3',
      disabled: !opts.canInstall,
      busy: opts.busyAction === 'install',
      testId: 't3-checklist-runtime-action',
      onClick: opts.onInstallOrUpdate,
    };
  }
  if (opts.status.state === 'stopped' || opts.status.state === 'error') {
    return {
      label: opts.restartLabel,
      disabled: !opts.canRestart,
      busy: opts.busyAction === 'restart',
      testId: 't3-checklist-runtime-action',
      onClick: opts.onRestart,
    };
  }
  return undefined;
}

export function t3ChecklistMcpAction(opts: {
  readonly status: T3EngineStatusView | null;
  readonly repoPath: string;
  readonly busyAction: T3EngineBusyAction | null;
  readonly canWireMCP: boolean;
  readonly onWireMCP: (() => void) | undefined;
}): T3SetupChecklistAction | undefined {
  if (
    opts.status === null ||
    opts.status.mcpWired ||
    opts.repoPath === '' ||
    opts.onWireMCP === undefined
  ) {
    return undefined;
  }
  const wire = opts.onWireMCP;
  return {
    label: opts.busyAction === 'mcp' ? 'Wiring…' : 'Wire MCP',
    disabled: !opts.canWireMCP,
    busy: opts.busyAction === 'mcp',
    testId: 't3-checklist-mcp-action',
    onClick: wire,
  };
}
