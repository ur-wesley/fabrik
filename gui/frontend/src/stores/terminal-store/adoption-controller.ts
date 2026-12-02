import type { Accessor, Setter } from 'solid-js';
import { api } from '../../lib/api';
import type { TerminalSessionInfo } from '../../types/terminal';
import { normalizeTerminalRepoKey } from '../terminal-prefs';
import type { TerminalSessionMarkSets } from './actions';
import { mergeAdoptedTabs, planAdoption, type TabsByRepo } from './adoption';

export interface AdoptionControllerDeps {
  readonly initialMarks: {
    readonly owned: readonly string[];
    readonly dismissed: readonly string[];
  };
  readonly tabsByRepo: Accessor<TabsByRepo>;
  readonly setTabsByRepo: Setter<TabsByRepo>;
  readonly setActiveTabIdByRepo: Setter<Readonly<Record<string, string>>>;
  readonly upsertSession: (session: TerminalSessionInfo) => void;
  readonly ensureInitialized: () => Promise<void>;
  readonly nextTabId: () => string;
  /** How long one own-create hold may keep state events back if its create never settles. */
  readonly holdTimeoutMs?: number;
}

export interface AdoptionController {
  readonly marks: TerminalSessionMarkSets;
  /** Runs a create call made by this GUI; state events meanwhile are held, not adopted. */
  readonly runOwnCreate: <T>(create: () => Promise<T>) => Promise<T>;
  /** Handles a terminal-state event: upserts the session and adopts it when it is unknown. */
  readonly onSessionState: (session: TerminalSessionInfo) => void;
  readonly adoptRepoSessions: (repoPath: string) => Promise<void>;
  /** Re-reads the sessions of every shown repo, after a resync. */
  readonly reconcileAdoptedSessions: () => Promise<void>;
}

/** Adoption of sessions other GUIs started on the same engine, and the own/detached session marks. */
export function createAdoptionController(deps: AdoptionControllerDeps): AdoptionController {
  const marks: TerminalSessionMarkSets = {
    owned: new Set(deps.initialMarks.owned),
    dismissed: new Set(deps.initialMarks.dismissed),
  };
  // Repos whose dock was opened, by normalized key, so their sessions are adopted.
  const shownRepos = new Map<string, string>();
  // One hold per own create call in flight. While any hold is open, state events are kept back; a
  // hold that never settles releases itself after holdTimeoutMs.
  const holds = new Set<object>();
  const holdTimeoutMs = deps.holdTimeoutMs ?? 10_000;
  let heldSessions: TerminalSessionInfo[] = [];

  const shownRepoKeys = (): Set<string> => {
    const keys = new Set(shownRepos.keys());
    for (const [key, tabs] of Object.entries(deps.tabsByRepo())) {
      if (tabs.length > 0) {
        keys.add(key);
      }
    }
    return keys;
  };

  const adoptSessions = (sessions: readonly TerminalSessionInfo[]): void => {
    const planned = planAdoption({
      sessions,
      tabsByRepo: deps.tabsByRepo(),
      shownRepoKeys: shownRepoKeys(),
      dismissed: marks.dismissed,
      nextTabId: deps.nextTabId,
    });
    if (Object.keys(planned).length === 0) {
      return;
    }
    deps.setTabsByRepo((prev) => mergeAdoptedTabs(prev, planned));
    deps.setActiveTabIdByRepo((prev) => {
      const next = { ...prev };
      for (const [key, tabs] of Object.entries(planned)) {
        const first = tabs[0];
        if (first !== undefined && (next[key] ?? '') === '') {
          next[key] = first.id;
        }
      }
      return next;
    });
  };

  const onSessionState = (session: TerminalSessionInfo): void => {
    deps.upsertSession(session);
    if (session.status !== 'running') {
      marks.dismissed.delete(session.id);
      marks.owned.delete(session.id);
      return;
    }
    if (holds.size > 0) {
      heldSessions.push(session);
      return;
    }
    adoptSessions([session]);
  };

  const releaseHold = (hold: object): void => {
    if (!holds.delete(hold) || holds.size > 0 || heldSessions.length === 0) {
      return;
    }
    const held = heldSessions;
    heldSessions = [];
    adoptSessions(held);
  };

  const runOwnCreate = async <T>(create: () => Promise<T>): Promise<T> => {
    const hold = {};
    holds.add(hold);
    const timer = setTimeout(() => releaseHold(hold), holdTimeoutMs);
    try {
      return await create();
    } finally {
      clearTimeout(timer);
      releaseHold(hold);
    }
  };

  const adoptRepoSessions = async (repoPath: string): Promise<void> => {
    await deps.ensureInitialized();
    const key = normalizeTerminalRepoKey(repoPath);
    if (key === '') {
      return;
    }
    shownRepos.set(key, repoPath);
    const res = await api.terminalList(repoPath);
    if (res.isErr()) {
      return;
    }
    for (const sess of res.value) {
      deps.upsertSession(sess);
    }
    adoptSessions(res.value);
  };

  const reconcileAdoptedSessions = async (): Promise<void> => {
    const paths = new Map<string, string>(shownRepos);
    for (const [key, tabs] of Object.entries(deps.tabsByRepo())) {
      if (tabs.length > 0 && !paths.has(key)) {
        paths.set(key, key);
      }
    }
    for (const repoPath of paths.values()) {
      await adoptRepoSessions(repoPath);
    }
  };

  return {
    marks,
    runOwnCreate,
    onSessionState,
    adoptRepoSessions,
    reconcileAdoptedSessions,
  };
}
