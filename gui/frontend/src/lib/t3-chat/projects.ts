import { eventDataRecord } from '../event-payload';
import { isPlainRecord } from '../record-utils';
import { repoPathKey } from '../repo';
import { chatGateApi } from './api';
import { isT3ChatEligible } from './settings';

export interface T3ShellChangedProject {
  readonly id: string;
  readonly title: string;
  readonly path: string;
}

export interface T3ShellChanged {
  readonly projects: readonly T3ShellChangedProject[];
  readonly threadIds: readonly string[];
}

export const T3_SHELL_CHANGED_EVENT = 't3-shell-changed' as const;

function parseProject(raw: unknown): T3ShellChangedProject | null {
  if (!isPlainRecord(raw)) {
    return null;
  }
  const record = raw;
  const path = typeof record['path'] === 'string' ? record['path'].trim() : '';
  if (path === '') {
    return null;
  }
  return {
    id: typeof record['id'] === 'string' ? record['id'].trim() : '',
    title: typeof record['title'] === 'string' ? record['title'].trim() : '',
    path,
  };
}

/** Parses the `t3-shell-changed` payload (direct, `{ data }`, or JSON string). */
export function parseT3ShellChanged(raw: unknown): T3ShellChanged | null {
  const record = eventDataRecord(raw);
  const projectsRaw = record['projects'];
  const threadIdsRaw = record['threadIds'];
  if (!Array.isArray(projectsRaw) || !Array.isArray(threadIdsRaw)) {
    return null;
  }
  const projects: T3ShellChangedProject[] = [];
  for (const entry of projectsRaw) {
    const project = parseProject(entry);
    if (project !== null) {
      projects.push(project);
    }
  }
  const threadIds = threadIdsRaw
    .filter((entry): entry is string => typeof entry === 'string')
    .map((entry) => entry.trim())
    .filter((entry) => entry !== '');
  return { projects, threadIds };
}

/** True when a shell event names the thread currently selected in Fabrik. */
export function shellTouchesThread(
  event: T3ShellChanged | null,
  selectedThreadId: string | null,
): boolean {
  const selected = (selectedThreadId ?? '').trim();
  return selected !== '' && event !== null && event.threadIds.includes(selected);
}

export function t3ProjectPaths(projects: readonly { readonly path: string }[]): readonly string[] {
  const seen = new Set<string>();
  const out: string[] = [];
  for (const project of projects) {
    const path = project.path.trim();
    const key = repoPathKey(path);
    if (key === '' || seen.has(key)) {
      continue;
    }
    seen.add(key);
    out.push(path);
  }
  return out;
}

/**
 * Appends incoming project paths to a known list, deduplicated by `repoPathKey`.
 * Existing entries always win, so a merged T3 project never replaces a tab or recent.
 */
export function mergeProjectPaths(
  existing: readonly string[],
  incoming: readonly string[],
): readonly string[] {
  const seen = new Set<string>();
  const out: string[] = [];
  for (const raw of existing) {
    const key = repoPathKey(raw);
    if (key === '' || seen.has(key)) {
      continue;
    }
    seen.add(key);
    out.push(raw);
  }
  for (const raw of incoming) {
    const trimmed = raw.trim();
    const key = repoPathKey(trimmed);
    if (key === '' || seen.has(key)) {
      continue;
    }
    seen.add(key);
    out.push(trimmed);
  }
  return out;
}

export type EnsureT3ProjectReason =
  | 'user-open'
  | 'chat-open'
  | 'startup-restore'
  | 'host-selection'
  | 'remote';

/**
 * EnsureT3Project runs only when the user opens a project in Fabrik, or the chat for
 * the current one, on the local desktop app. Startup restore, T3-driven selections and remote environments never
 * create T3 projects.
 */
export function shouldEnsureT3Project(input: {
  readonly localDesktop: boolean;
  readonly reason: EnsureT3ProjectReason;
  readonly path: string;
}): boolean {
  if ((input.reason !== 'user-open' && input.reason !== 'chat-open') || !input.localDesktop) {
    return false;
  }
  return input.path.trim() !== '';
}

export interface EnsureT3ProjectDeps {
  readonly localDesktop?: boolean;
  readonly ensure?: (path: string) => Promise<unknown>;
}

/** Fire-and-forget EnsureT3Project; a failure never blocks or throws on project open. */
export async function ensureT3ProjectForUserOpen(
  path: string,
  reason: EnsureT3ProjectReason,
  deps: EnsureT3ProjectDeps = {},
): Promise<boolean> {
  const localDesktop = deps.localDesktop ?? isT3ChatEligible();
  if (!shouldEnsureT3Project({ localDesktop, reason, path })) {
    return false;
  }
  try {
    const ensure = deps.ensure ?? ((target: string) => chatGateApi.ensureT3Project(target));
    await ensure(path.trim());
    return true;
  } catch {
    return false;
  }
}
