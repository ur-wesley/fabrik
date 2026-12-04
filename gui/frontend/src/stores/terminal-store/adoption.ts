import type { TerminalSessionInfo, TerminalTab } from '../../types/terminal';
import { createLeafNode } from '../../lib/terminal-split-tree';
import { normalizeTerminalRepoKey } from '../terminal-prefs';

export type TabsByRepo = Readonly<Record<string, readonly TerminalTab[]>>;

/** Session IDs that already appear as a pane of any tab, own or adopted. */
export function paneSessionIds(tabsByRepo: TabsByRepo): Set<string> {
  const ids = new Set<string>();
  for (const tabs of Object.values(tabsByRepo)) {
    for (const tab of tabs) {
      for (const paneId of tab.panes) {
        ids.add(paneId);
      }
    }
  }
  return ids;
}

function adoptedTabTitle(session: TerminalSessionInfo): string {
  if ((session.active_command ?? '') !== '') {
    return session.active_command ?? '';
  }
  if (session.title !== '') {
    return session.title;
  }
  return session.shell_label;
}

/** A tab that shows a session another GUI created on the same engine. */
export function buildAdoptedTab(session: TerminalSessionInfo, tabId: string): TerminalTab {
  return {
    id: tabId,
    repoPath: normalizeTerminalRepoKey(session.repo_path),
    title: adoptedTabTitle(session),
    customTitle: false,
    shellId: session.shell_id,
    panes: [session.id],
    splitDirection: 'horizontal',
    focusedSessionId: session.id,
    layout: createLeafNode(session.id),
    unread: false,
    adopted: true,
  };
}

export interface AdoptionInput {
  readonly sessions: readonly TerminalSessionInfo[];
  readonly tabsByRepo: TabsByRepo;
  /** Normalized repo keys whose terminal dock is shown (or has tabs). */
  readonly shownRepoKeys: ReadonlySet<string>;
  /** Sessions the user detached in this GUI; they stay out of the dock until they end. */
  readonly dismissed: ReadonlySet<string>;
  readonly nextTabId: () => string;
}

/**
 * Plans the adopted tabs for running sessions that no tab shows yet. Returns only the new tabs,
 * grouped by normalized repo key; an empty result means nothing to adopt.
 */
export function planAdoption(input: AdoptionInput): Record<string, TerminalTab[]> {
  const claimed = paneSessionIds(input.tabsByRepo);
  const grouped: Record<string, TerminalTab[]> = {};
  for (const session of input.sessions) {
    if (
      session.status !== 'running' ||
      claimed.has(session.id) ||
      input.dismissed.has(session.id)
    ) {
      continue;
    }
    const key = normalizeTerminalRepoKey(session.repo_path);
    if (!input.shownRepoKeys.has(key)) {
      continue;
    }
    claimed.add(session.id);
    const list = grouped[key] ?? [];
    list.push(buildAdoptedTab(session, input.nextTabId()));
    grouped[key] = list;
  }
  return grouped;
}

/** Appends planned tabs to the existing tab lists without touching other tabs. */
export function mergeAdoptedTabs(
  tabsByRepo: TabsByRepo,
  planned: Readonly<Record<string, readonly TerminalTab[]>>,
): Record<string, readonly TerminalTab[]> {
  const next: Record<string, readonly TerminalTab[]> = { ...tabsByRepo };
  for (const [key, tabs] of Object.entries(planned)) {
    next[key] = [...(next[key] ?? []), ...tabs];
  }
  return next;
}

export interface BufferSnapshotData {
  readonly data: string;
  /** Sequence number of the last chunk contained in data; 0 when nothing was recorded. */
  readonly seq: number;
}

export interface SessionOutputAttachOpts {
  readonly subscribe: (listener: (chunk: string, seq: number) => void) => () => void;
  readonly fetchSnapshot: () => Promise<BufferSnapshotData>;
  readonly onReplay: (buffer: string) => void;
  readonly onLive: (chunk: string) => void;
  readonly isCancelled: () => boolean;
}

/**
 * Attaches a view to a session. Live output is subscribed first and held while the snapshot loads.
 * The snapshot holds exactly the chunks with a sequence number up to its Seq, so the view replays
 * Data, then writes the held and later chunks whose Seq is above it, in order. Each chunk is
 * written once: none is lost, none is duplicated. Returns the unsubscribe.
 */
export async function attachSessionOutput(opts: SessionOutputAttachOpts): Promise<() => void> {
  const held: { readonly data: string; readonly seq: number }[] = [];
  let snapshotSeq: number | null = null;
  const unsubscribe = opts.subscribe((data, seq) => {
    if (snapshotSeq === null) {
      held.push({ data, seq });
      return;
    }
    if (seq > snapshotSeq) {
      opts.onLive(data);
    }
  });
  let snapshot: BufferSnapshotData = { data: '', seq: 0 };
  try {
    snapshot = await opts.fetchSnapshot();
  } catch {
    // Without a snapshot nothing is known to be in the buffer, so every held chunk is written.
    snapshot = { data: '', seq: 0 };
  }
  if (opts.isCancelled()) {
    unsubscribe();
    return () => {};
  }
  snapshotSeq = snapshot.seq;
  if (snapshot.data !== '') {
    opts.onReplay(snapshot.data);
  }
  for (const chunk of held) {
    if (chunk.seq > snapshotSeq) {
      opts.onLive(chunk.data);
    }
  }
  held.length = 0;
  return unsubscribe;
}
