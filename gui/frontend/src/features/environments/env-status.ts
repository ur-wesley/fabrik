import type { Tone } from '../../lib/status-tone';

export const LOCAL_ENV_ID = 'local';

const TRANSIENT_STATUSES: ReadonlySet<string> = new Set(['connecting', 'reconnecting', 'offline']);
const TERMINAL_STATUSES: ReadonlySet<string> = new Set([
  'version-mismatch',
  'pin-mismatch',
  'revoked',
]);

const STATUS_LABELS: Readonly<Record<string, string>> = {
  connecting: 'Connecting',
  connected: 'Connected',
  reconnecting: 'Reconnecting',
  offline: 'Offline',
  'version-mismatch': 'Version mismatch',
  'pin-mismatch': 'Certificate changed',
  revoked: 'Revoked',
};

/** Statuses that resolve on their own; the work continues on the server meanwhile. */
export function isTransientEnvStatus(status: string): boolean {
  return TRANSIENT_STATUSES.has(status);
}

/** Statuses that need the user to act before the environment can be used again. */
export function isTerminalEnvStatus(status: string): boolean {
  return TERMINAL_STATUSES.has(status);
}

/** Tones an environment status can take; also valid Badge variants. */
export type EnvStatusTone = Extract<Tone, 'success' | 'warning' | 'danger' | 'neutral'>;

export function envStatusTone(status: string): EnvStatusTone {
  if (status === 'connected') {
    return 'success';
  }
  if (status === 'connecting' || status === 'reconnecting') {
    return 'warning';
  }
  if (status === 'offline' || isTerminalEnvStatus(status)) {
    return 'danger';
  }
  return 'neutral';
}

export function envStatusLabel(status: string): string {
  return STATUS_LABELS[status] ?? status;
}

export interface BlockingCopy {
  readonly title: string;
  readonly body: string;
}

/** Explanation shown in the blocking panel for a terminal environment status. */
export function blockingCopyFor(
  status: string,
  serverVersion: string,
  appVersion: string,
): BlockingCopy {
  if (status === 'version-mismatch') {
    if (serverVersion.trim() === '') {
      return {
        title: 'Server version mismatch',
        body: `Server version is incompatible with this app (v${appVersion}). Update the server (fabrik-server) or this app.`,
      };
    }
    return {
      title: 'Server version mismatch',
      body: `Server is v${serverVersion}, this app is v${appVersion}. Update the server (fabrik-server) or this app.`,
    };
  }
  if (status === 'pin-mismatch') {
    return {
      title: 'Server certificate changed',
      body: "The server's certificate changed. If you rotated it, forget and re-pair. Otherwise someone may be intercepting the connection.",
    };
  }
  if (status === 'revoked') {
    return {
      title: 'Device revoked',
      body: 'This device was revoked on the server. Re-pair to continue.',
    };
  }
  return { title: 'Environment unavailable', body: envStatusLabel(status) };
}
