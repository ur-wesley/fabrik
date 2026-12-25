import { isChatAvailable } from '../../lib/embed';
import { NAV_ACTION_FOR_SCREEN } from '../../lib/hotkey-format';
import { repoPathKey } from '../../lib/repo';
import { useHotkeyPrefs } from '../../stores/hotkey-prefs';
import type { CanvasProjectFile } from '../../types/canvas';
import type { TerminalShellProfile } from '../../types/terminal';
import type { ActionEntry } from './palette-actions';
import type { PaletteScreenEntry } from './palette-groups';
import { rankPaletteItems } from './palette-ranking';
import type {
  CommandPaletteIssue,
  CommandPaletteNode,
  CommandPaletteProject,
  CommandPaletteThread,
  PaletteMode,
  PaletteSubPage,
} from './palette-types';

export const PALETTE_SCREENS: readonly PaletteScreenEntry[] = [
  { screen: 'overview', label: 'Overview', icon: 'i-mdi-view-dashboard-outline', shortcut: 'g o' },
  { screen: 'graph', label: 'Canvas', icon: 'i-mdi-graph-outline', shortcut: 'g c' },
  { screen: 'flows', label: 'Flows', icon: 'i-mdi-sitemap-outline', shortcut: 'g f' },
  { screen: 'chats', label: 'Chats', icon: 'i-mdi-forum-outline', shortcut: 'g h' },
  { screen: 'tasks', label: 'Tasks', icon: 'i-mdi-checkbox-marked-outline', shortcut: 'g t' },
  { screen: 'team', label: 'Team', icon: 'i-mdi-account-group-outline', shortcut: 'g e' },
  { screen: 'next', label: 'Next', icon: 'i-mdi-star-four-points', shortcut: 'g n' },
  { screen: 'improve', label: 'Improve', icon: 'i-mdi-auto-fix', shortcut: 'g i' },
  { screen: 'ideas', label: 'Ideas', icon: 'i-mdi-lightbulb-outline', shortcut: 'g d' },
  { screen: 'memory', label: 'Memory', icon: 'i-mdi-database-outline', shortcut: 'g m' },
  { screen: 'lookup', label: 'Lookup', icon: 'i-mdi-compass-outline', shortcut: 'g l' },
  { screen: 'settings', label: 'Settings', icon: 'i-mdi-cog-outline', shortcut: 'g s' },
];

export const PALETTE_SUBPAGE_LABELS: Readonly<Record<PaletteSubPage, string | null>> = {
  root: null,
  models: 'Switch model',
  agents: 'Switch primary agent',
  thinking: 'Switch thinking level',
  branches: 'Switch Canvas branch',
  boards: 'Switch Canvas board',
};

export function filterPaletteActions(
  actions: readonly ActionEntry[],
  group: 'context' | 'action',
  opts: {
    readonly capture: string | null;
    readonly mode: PaletteMode;
    readonly search: string;
    readonly recents: readonly string[];
  },
): readonly ActionEntry[] {
  if (opts.capture !== null || (opts.mode !== 'all' && opts.mode !== 'actions')) {
    return [];
  }
  return rankPaletteItems(
    actions.filter((a) => a.group === group),
    opts.search,
    {
      getText: (a) => `${a.label} ${a.keywords.join(' ')}`,
      getId: (a) => `action:${a.id}`,
      recents: opts.recents,
      limit: group === 'action' && opts.mode === 'actions' ? 20 : 8,
    },
  );
}

export function filterPaletteScreens(
  capture: string | null,
  mode: PaletteMode,
  search: string,
  recents: readonly string[],
): readonly PaletteScreenEntry[] {
  if (capture !== null || mode !== 'all') {
    return [];
  }
  const hotkeys = useHotkeyPrefs();
  const available = isChatAvailable()
    ? PALETTE_SCREENS
    : PALETTE_SCREENS.filter((entry) => entry.screen !== 'chats');
  const dynamicScreens = available.map((entry) => ({
    ...entry,
    shortcut: hotkeys.format(NAV_ACTION_FOR_SCREEN[entry.screen], {
      compact: true,
      emptyAsBlank: true,
    }),
  }));
  return rankPaletteItems(dynamicScreens, search, {
    getText: (s) => `${s.label} ${s.screen}`,
    getId: (s) => `screen:${s.screen}`,
    recents,
    limit: 10,
  });
}

export function paletteProjectRecentKey(path: string): string {
  return `project:${repoPathKey(path)}`;
}

/**
 * Projects for quick switching. Open tabs sort before recents; the active
 * project is hidden in the mixed "all" view (picking it is a no-op) but stays
 * listed in the dedicated `~` mode so the list reads as complete.
 */
export function filterPaletteProjects(
  projects: readonly CommandPaletteProject[],
  activeRepo: string | null | undefined,
  opts: {
    readonly capture: string | null;
    readonly mode: PaletteMode;
    readonly search: string;
    readonly recents: readonly string[];
  },
): readonly CommandPaletteProject[] {
  if (opts.capture !== null || (opts.mode !== 'all' && opts.mode !== 'projects')) {
    return [];
  }
  const activeKey = repoPathKey(activeRepo ?? '');
  const seen = new Set<string>();
  const pool: CommandPaletteProject[] = [];
  for (const project of [...projects].toSorted((a, b) => Number(b.open) - Number(a.open))) {
    const key = repoPathKey(project.path);
    if (key === '' || seen.has(key)) {
      continue;
    }
    seen.add(key);
    if (opts.mode === 'all' && key === activeKey) {
      continue;
    }
    pool.push(project);
  }
  return rankPaletteItems(pool, opts.search, {
    getText: (p) => `${p.name} ${p.parent} ${p.path}`,
    getId: (p) => paletteProjectRecentKey(p.path),
    recents: opts.recents,
    limit: opts.mode === 'projects' ? 30 : 5,
  });
}

export function filterPaletteThreads(
  threads: readonly CommandPaletteThread[],
  opts: {
    readonly capture: string | null;
    readonly mode: PaletteMode;
    readonly search: string;
    readonly recents: readonly string[];
  },
): readonly CommandPaletteThread[] {
  if (!isChatAvailable()) {
    return [];
  }
  if (opts.capture !== null || (opts.mode !== 'all' && opts.mode !== 'threads')) {
    return [];
  }
  return rankPaletteItems(threads, opts.search, {
    getText: (t) => `${t.title} ${t.thoughtTitle ?? ''} ${t.provider} ${t.model} ${t.id}`,
    getId: (t) => `thread:${t.id}`,
    recents: opts.recents,
    limit: opts.mode === 'threads' ? 20 : 6,
  });
}

export function filterPaletteNodes(
  nodes: readonly CommandPaletteNode[],
  opts: {
    readonly capture: string | null;
    readonly mode: PaletteMode;
    readonly search: string;
    readonly recents: readonly string[];
  },
): readonly CommandPaletteNode[] {
  if (opts.capture !== null || opts.mode !== 'all') {
    return [];
  }
  return rankPaletteItems(nodes, opts.search, {
    getText: (n) => `${n.title} ${n.kind} ${n.id}`,
    getId: (n) => `node:${n.id}`,
    recents: opts.recents,
    limit: 8,
  });
}

export function filterPaletteIssues(
  issues: readonly CommandPaletteIssue[],
  opts: {
    readonly capture: string | null;
    readonly mode: PaletteMode;
    readonly search: string;
    readonly recents: readonly string[];
  },
): readonly CommandPaletteIssue[] {
  if (opts.capture !== null || (opts.mode !== 'all' && opts.mode !== 'issues')) {
    return [];
  }
  return rankPaletteItems(issues, opts.search, {
    getText: (i) => `${i.title} ${i.status} ${i.id}`,
    getId: (i) => `issue:${i.id}`,
    recents: opts.recents,
    limit: opts.mode === 'issues' ? 20 : 6,
  });
}

export function filterPaletteFiles(
  files: readonly CanvasProjectFile[],
  opts: {
    readonly capture: string | null;
    readonly mode: PaletteMode;
    readonly search: string;
    readonly recents: readonly string[];
  },
): readonly CanvasProjectFile[] {
  if (opts.capture !== null || opts.mode !== 'files') {
    return [];
  }
  return rankPaletteItems(files, opts.search, {
    getText: (f) => `${f.path} ${f.dir}`,
    getId: (f) => `file:${f.path}`,
    recents: opts.recents,
    limit: 24,
  });
}

export function filterPaletteShells(
  shells: readonly TerminalShellProfile[],
  opts: {
    readonly capture: string | null;
    readonly mode: PaletteMode;
    readonly search: string;
    readonly recents: readonly string[];
  },
): readonly TerminalShellProfile[] {
  if (opts.capture !== null || (opts.mode !== 'all' && opts.mode !== 'actions')) {
    return [];
  }
  return rankPaletteItems(shells, opts.search, {
    getText: (s) => `${s.label} ${s.id}`,
    getId: (s) => `shell:${s.id}`,
    recents: opts.recents,
    limit: 6,
  });
}

export function filterPaletteProviders(
  providers: readonly string[],
  opts: {
    readonly capture: string | null;
    readonly mode: PaletteMode;
    readonly search: string;
    readonly recents: readonly string[];
  },
): readonly string[] {
  if (opts.capture !== null || (opts.mode !== 'all' && opts.mode !== 'actions')) {
    return [];
  }
  return rankPaletteItems(providers, opts.search, {
    getText: (p) => `provider ${p}`,
    getId: (p) => `provider:${p}`,
    recents: opts.recents,
    limit: 4,
  });
}
