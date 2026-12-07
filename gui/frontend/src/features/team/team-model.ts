import { Events } from '@wailsio/runtime';
import { onCleanup } from 'solid-js';
import type { AgentWorkload } from '../../lib/api';
import { TEAM_UPDATED_EVENT } from '../../lib/api/mock/mock-team';

export type TeamTabId = 'agents' | 'squads' | 'skills' | 'quick-actions';

export function normalizeTeamTab(value: string | null | undefined): TeamTabId {
  if (value === 'squads' || value === 'skills' || value === 'quick-actions') {
    return value;
  }
  return 'agents';
}

export interface ProviderOption {
  readonly value: string;
  readonly label: string;
}

export const TEAM_PROVIDERS: readonly ProviderOption[] = [
  { value: 'opencode', label: 'OpenCode' },
  { value: 'cursor', label: 'Cursor' },
  { value: 'antigravity', label: 'Antigravity' },
  { value: 'claude', label: 'Claude Code' },
  { value: 'acp', label: 'ACP (Generic)' },
];

export const TEAM_AGENT_ROLES: readonly ProviderOption[] = [
  { value: 'teammate', label: 'Teammate' },
  { value: 'lead', label: 'Lead' },
  { value: 'system', label: 'System' },
];

export const TEAM_HANDOFF_MODES: readonly ProviderOption[] = [
  { value: 'leader', label: 'Leader assigns' },
  { value: 'direct', label: 'Members hand off directly' },
];

export type BadgeTone = 'success' | 'warning' | 'danger' | 'info' | 'neutral' | 'purple';

export function workloadBadge(workload: AgentWorkload): {
  readonly tone: BadgeTone;
  readonly label: string;
} {
  const active = workload.active_jobs > 0;
  const queued = workload.queued_jobs > 0;
  if (active && queued) {
    return { tone: 'info', label: `working + ${workload.queued_jobs} queued` };
  }
  if (active) {
    return { tone: 'info', label: 'working' };
  }
  if (queued) {
    return { tone: 'warning', label: 'queued' };
  }
  return { tone: 'neutral', label: 'idle' };
}

export function availabilityBadge(online: boolean): {
  readonly tone: BadgeTone;
  readonly label: string;
} {
  return online ? { tone: 'success', label: 'online' } : { tone: 'neutral', label: 'offline' };
}

export function slugifyName(value: string, fallback: string): string {
  const slug = value
    .toLowerCase()
    .trim()
    .replace(/[^a-z0-9]+/g, '-')
    .replace(/^-+|-+$/g, '')
    .slice(0, 48);
  return slug !== '' ? slug : fallback;
}

/** Subscribe to fabrik-team-updated (Wails bus with a window-event fallback). */
export function subscribeTeamUpdated(onUpdate: () => void): void {
  let offWails: (() => void) | undefined;
  try {
    const off = Events.On(TEAM_UPDATED_EVENT, () => onUpdate());
    offWails = typeof off === 'function' ? () => off() : undefined;
  } catch {
    offWails = undefined;
  }
  const onWindow = (): void => onUpdate();
  window.addEventListener(TEAM_UPDATED_EVENT, onWindow);
  onCleanup(() => {
    offWails?.();
    window.removeEventListener(TEAM_UPDATED_EVENT, onWindow);
  });
}

export function isArchived(archivedAt: string | undefined): boolean {
  return (archivedAt ?? '') !== '';
}
