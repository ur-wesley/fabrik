import type {
  CanvasT3InstallResult,
  CanvasT3MCPWiringStatus,
  T3EngineStatusInfo,
  T3MCPReport,
} from '../../types/canvas';

export const T3_ENGINE_STATUS_EVENT = 't3-engine-status';
export const REMOTE_INSTALL_COMMAND = 'fabrik-server t3 install';
const MCP_HINT_DISMISS_PREFIX = 'fabrik.chat.t3McpHintDismissed.v1:';

function mcpDismissKey(repoPath: string): string {
  return `${MCP_HINT_DISMISS_PREFIX}${repoPath}`;
}

export function readMcpHintDismissed(repoPath: string): boolean {
  if (repoPath === '' || typeof window === 'undefined') {
    return false;
  }
  try {
    return window.sessionStorage.getItem(mcpDismissKey(repoPath)) === '1';
  } catch {
    return false;
  }
}

export function writeMcpHintDismissed(repoPath: string): void {
  if (repoPath === '' || typeof window === 'undefined') {
    return;
  }
  try {
    window.sessionStorage.setItem(mcpDismissKey(repoPath), '1');
  } catch {
    /* ignore storage quota / privacy mode failures */
  }
}

export function isLoadingStatus(status: string): boolean {
  return status === 'loading' || status === 'revalidating';
}

export function isMcpReportWired(report: T3MCPReport): boolean {
  if (report.wired || report.project_wired || report.ready || report.fabrik_detected_by_t3) {
    return true;
  }
  const configs = report.configs ?? [];
  return configs.some((cfg) => cfg.scope === 'project' && cfg.wired);
}

function strProp(rec: object, key: string): string {
  const val: unknown = Reflect.get(rec, key);
  return typeof val === 'string' ? val : '';
}

function numProp(rec: object, key: string): number {
  const val: unknown = Reflect.get(rec, key);
  return typeof val === 'number' && Number.isFinite(val) ? val : 0;
}

function boolProp(rec: object, key: string): boolean {
  return Reflect.get(rec, key) === true;
}

export function parseStatusEventPayload(payload: unknown): T3EngineStatusInfo | null {
  if (typeof payload !== 'object' || payload === null) {
    return null;
  }
  const raw: unknown = 'data' in payload ? Reflect.get(payload, 'data') : payload;
  const decoded =
    typeof raw === 'string'
      ? ((): unknown => {
          try {
            return JSON.parse(raw);
          } catch {
            return null;
          }
        })()
      : raw;
  if (typeof decoded !== 'object' || decoded === null || Array.isArray(decoded)) {
    return null;
  }
  const state = strProp(decoded, 'state');
  if (state === '') {
    return null;
  }
  return {
    state,
    binary_path: strProp(decoded, 'binary_path'),
    version: strProp(decoded, 'version'),
    pinned_version: strProp(decoded, 'pinned_version'),
    protocol_version: numProp(decoded, 'protocol_version'),
    base_dir: strProp(decoded, 'base_dir'),
    port: numProp(decoded, 'port'),
    origin: strProp(decoded, 'origin'),
    attached: boolProp(decoded, 'attached'),
    config_base_dir: strProp(decoded, 'config_base_dir'),
    config_binary_path: strProp(decoded, 'config_binary_path'),
    last_error: strProp(decoded, 'last_error'),
    crash_count: numProp(decoded, 'crash_count'),
    mcp_wired: boolProp(decoded, 'mcp_wired'),
  };
}

export function setupBadgeLabel(state: string | null): string {
  if (state === 'not_installed') {
    return 'Not installed';
  }
  if (state === 'stopped') {
    return 'Stopped';
  }
  return 'Error';
}

export function installSuccessMessage(result: CanvasT3InstallResult): string {
  const version = (result.version ?? '').trim().replace(/^v/iu, '');
  const suffix = version === '' ? '' : ` (v${version})`;
  if (result.updated) {
    return `T3 Code updated${suffix}`;
  }
  if (result.installed) {
    return `T3 Code installed${suffix}`;
  }
  return `T3 Code is up to date${suffix}`;
}

export function mergeWiringIntoReport(
  prev: T3MCPReport | null,
  repoPath: string,
  wiring: CanvasT3MCPWiringStatus,
): T3MCPReport {
  return {
    repo_path: wiring.repo_path || repoPath,
    binary_found: wiring.binary_found,
    binary_path: wiring.binary_path ?? prev?.binary_path,
    binary_command: wiring.binary_command ?? prev?.binary_command,
    binary_source: wiring.binary_source ?? prev?.binary_source,
    project_wired: wiring.project_wired,
    user_wired: wiring.user_wired,
    wired: wiring.wired,
    ready: wiring.ready,
    configs: wiring.configs ?? prev?.configs ?? [],
    warnings: wiring.warnings ?? prev?.warnings ?? [],
    engine_reachable: prev?.engine_reachable ?? true,
    fabrik_detected_by_t3: prev?.fabrik_detected_by_t3 ?? wiring.wired,
    agent_servers: prev?.agent_servers ?? [],
    gateway_enabled: prev?.gateway_enabled ?? false,
    gateway_servers: prev?.gateway_servers ?? [],
    startup_failures: prev?.startup_failures ?? [],
  };
}
