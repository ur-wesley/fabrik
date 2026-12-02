/**
 * Decides which live chat patches belong to the turn a window is showing.
 *
 * A turn is identified by its id (its start time, RFC3339Nano, from the backend). Within a turn, patches carry an
 * index that rises from 0, so a patch is shown only when its index is past the last one shown. A patch of a turn
 * that already ended, or of a turn older than the newest one known, is dropped. A turn that is newer starts a
 * new turn, even when the previous turn's done has not arrived yet.
 */
export interface TurnGuard {
  /** True when the patch should be shown, and records it. */
  accept(turnId: string, index: number): boolean;
  /** A done or error for turnId: that turn is finished. Other turns are unaffected. */
  end(turnId: string): void;
  /** Re-reads the backend's view of the session, after a history load or a resync. */
  adoptSnapshot(snapshot: { turnId: string; active: boolean; lastIndex: number }): void;
  /** Forgets every turn, when the window switches to another session. */
  reset(): void;
}

// Finished turns are only needed for late events, so the set is bounded.
const FINISHED_CAP = 64;

/**
 * Orders turn ids by start time. The backend emits RFC3339Nano with trailing zeros trimmed, so the fraction is
 * padded to nine digits before comparing. An id that does not parse is compared as it is.
 */
function turnKey(id: string): string {
  const m = /^(.+?)(?:\.(\d+))?Z$/.exec(id);
  if (m === null) {
    return id;
  }
  const ms = Date.parse(`${m[1] ?? ''}Z`);
  if (Number.isNaN(ms)) {
    return id;
  }
  return `${String(ms).padStart(15, '0')}.${(m[2] ?? '').padEnd(9, '0')}`;
}

export function createTurnGuard(): TurnGuard {
  let currentId = '';
  let lastIndex = -1;
  // Key of the newest turn this window knows of; patches of older turns are dropped.
  let latestKey = '';
  const finished = new Set<string>();

  const markFinished = (id: string): void => {
    finished.delete(id);
    finished.add(id);
    while (finished.size > FINISHED_CAP) {
      const oldest = finished.values().next().value;
      if (oldest === undefined) {
        break;
      }
      finished.delete(oldest);
    }
  };

  const noteLatest = (id: string): void => {
    const key = turnKey(id);
    if (key > latestKey) {
      latestKey = key;
    }
  };

  const clearCurrent = (): void => {
    currentId = '';
    lastIndex = -1;
  };

  return {
    accept(turnId, index) {
      if (turnId === '') {
        // Without an id there is no turn to compare, so order by index within the current turn.
        if (index <= lastIndex) {
          return false;
        }
        lastIndex = index;
        return true;
      }
      if (finished.has(turnId)) {
        return false;
      }
      if (turnId === currentId) {
        if (index <= lastIndex) {
          return false;
        }
        lastIndex = index;
        return true;
      }
      const key = turnKey(turnId);
      if (latestKey !== '' && key <= latestKey) {
        return false;
      }
      currentId = turnId;
      lastIndex = index;
      latestKey = key;
      return true;
    },

    end(turnId) {
      // An id-less done or error names no turn, so it cannot end the live one.
      if (turnId === '') {
        return;
      }
      markFinished(turnId);
      if (turnId === currentId) {
        clearCurrent();
      }
    },

    adoptSnapshot({ turnId, active, lastIndex: snapshotLast }) {
      if (turnId !== '') {
        noteLatest(turnId);
      }
      if (active && turnId !== '') {
        currentId = turnId;
        lastIndex = snapshotLast;
        return;
      }
      if (turnId !== '') {
        markFinished(turnId);
      }
      clearCurrent();
    },

    reset() {
      clearCurrent();
      latestKey = '';
      finished.clear();
    },
  };
}
