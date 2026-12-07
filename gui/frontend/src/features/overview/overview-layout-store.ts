import { createSignal } from 'solid-js';
import { z } from 'zod';
import {
  latticeCol,
  latticeLayout,
  latticeRow,
  latticeTabs,
  LatticeWorkspaceStateSchema,
  normalizeWorkspace,
  type LatticeWorkspaceState,
} from '../../components/lattice';
import {
  STORAGE_OVERVIEW_LAYOUT_KEY,
  STORAGE_OVERVIEW_OUTLINE_OPEN_KEY,
} from '../../core/constants';
import {
  clearPersistedStorage,
  loadZodPersistedOrLegacy,
  saveZodPersisted,
  type PersistenceConfig,
} from '../../lib/decision-machine';
import { focusLatticeOverviewSection } from './overview-outline-model';

export type OverviewSectionId =
  | 'files'
  | 'tasks'
  | 'docs'
  | 'about'
  | 'languages'
  | 'issues'
  | 'graph'
  | 'projects'
  | 'activity'
  | 'git';

export type OverviewViewMode = 'classic' | 'lattice';
export type OverviewPresetId = 'default' | 'focus-code' | 'focus-ops';

export interface OverviewClassicSectionEntry {
  readonly id: OverviewSectionId;
  readonly column: 'main' | 'side';
  readonly visible: boolean;
}

export interface OverviewLayoutConfig {
  readonly mode: OverviewViewMode;
  readonly classicSections: readonly OverviewClassicSectionEntry[];
  readonly latticeState: LatticeWorkspaceState;
}

const DEFAULT_CLASSIC_SECTIONS: readonly OverviewClassicSectionEntry[] = [
  { id: 'files', column: 'main', visible: true },
  { id: 'docs', column: 'main', visible: true },
  { id: 'tasks', column: 'main', visible: true },
  { id: 'about', column: 'side', visible: true },
  { id: 'git', column: 'side', visible: true },
  { id: 'languages', column: 'side', visible: true },
  { id: 'issues', column: 'side', visible: true },
  { id: 'graph', column: 'side', visible: true },
  { id: 'projects', column: 'side', visible: true },
  { id: 'activity', column: 'side', visible: true },
];

export function buildOverviewPreset(presetId: OverviewPresetId): OverviewLayoutConfig {
  if (presetId === 'focus-code') {
    return {
      mode: 'lattice',
      classicSections: [
        { id: 'files', column: 'main', visible: true },
        { id: 'docs', column: 'main', visible: true },
        { id: 'tasks', column: 'main', visible: false },
        { id: 'about', column: 'side', visible: true },
        { id: 'languages', column: 'side', visible: true },
        { id: 'issues', column: 'side', visible: false },
        { id: 'graph', column: 'side', visible: false },
        { id: 'projects', column: 'side', visible: false },
        { id: 'activity', column: 'side', visible: false },
      ],
      latticeState: latticeLayout({
        focusedNodeId: 'ov-tabs-files',
        root: latticeRow(
          [
            latticeTabs(['files'], { id: 'ov-tabs-files' }),
            latticeTabs(['docs', 'about', 'languages'], { id: 'ov-tabs-docs' }),
          ],
          [42, 58],
          'ov-split-code',
        ),
      }),
    };
  }
  if (presetId === 'focus-ops') {
    return {
      mode: 'lattice',
      classicSections: [
        { id: 'tasks', column: 'main', visible: true },
        { id: 'files', column: 'main', visible: false },
        { id: 'docs', column: 'main', visible: false },
        { id: 'issues', column: 'side', visible: true },
        { id: 'graph', column: 'side', visible: true },
        { id: 'activity', column: 'side', visible: true },
        { id: 'projects', column: 'side', visible: true },
        { id: 'about', column: 'side', visible: false },
        { id: 'languages', column: 'side', visible: false },
      ],
      latticeState: latticeLayout({
        focusedNodeId: 'ov-tabs-issues',
        root: latticeRow(
          [
            latticeCol(
              [
                latticeTabs(['issues'], { id: 'ov-tabs-issues' }),
                latticeTabs(['tasks', 'graph'], { id: 'ov-tabs-tasks' }),
              ],
              [55, 45],
              'ov-split-ops-left',
            ),
            latticeCol(
              [
                latticeTabs(['activity'], { id: 'ov-tabs-activity' }),
                latticeTabs(['projects'], { id: 'ov-tabs-projects' }),
              ],
              [55, 45],
              'ov-split-ops-right',
            ),
          ],
          [56, 44],
          'ov-split-ops',
        ),
      }),
    };
  }
  return {
    mode: 'classic',
    classicSections: [...DEFAULT_CLASSIC_SECTIONS],
    latticeState: latticeLayout({
      focusedNodeId: 'ov-tabs-main',
      root: latticeRow(
        [
          latticeCol(
            [
              latticeTabs(['files'], { id: 'ov-tabs-main' }),
              latticeTabs(['docs', 'tasks'], { id: 'ov-tabs-docs' }),
            ],
            [54, 46],
            'ov-split-main',
          ),
          latticeCol(
            [
              latticeTabs(['about', 'languages'], { id: 'ov-tabs-about' }),
              latticeTabs(['issues', 'graph', 'projects', 'activity'], { id: 'ov-tabs-ops' }),
            ],
            [48, 52],
            'ov-split-side',
          ),
        ],
        [62, 38],
        'ov-split-root',
      ),
    }),
  };
}

const OverviewSectionIdSchema = z.enum([
  'files',
  'tasks',
  'docs',
  'about',
  'languages',
  'issues',
  'graph',
  'projects',
  'activity',
  'git',
]);

const OverviewClassicSectionEntrySchema: z.ZodType<OverviewClassicSectionEntry> = z.object({
  id: OverviewSectionIdSchema,
  column: z.enum(['main', 'side']),
  visible: z.boolean(),
});

const OverviewLayoutConfigSchema: z.ZodType<OverviewLayoutConfig> = z.object({
  mode: z.enum(['classic', 'lattice']),
  classicSections: z.array(OverviewClassicSectionEntrySchema),
  latticeState: LatticeWorkspaceStateSchema,
});

const PERSIST_CONFIG: PersistenceConfig<'ready', OverviewLayoutConfig> = {
  storageKey: STORAGE_OVERVIEW_LAYOUT_KEY,
  version: 2,
  statusSchema: z.literal('ready'),
  contextSchema: OverviewLayoutConfigSchema,
  migrations: {
    1: (rawContext) => {
      const parsedRecord = z.record(z.string(), z.unknown()).safeParse(rawContext);
      if (!parsedRecord.success) {
        return { context: buildOverviewPreset('default') };
      }
      const rawRecord = parsedRecord.data;
      const parsedSections = z
        .array(OverviewClassicSectionEntrySchema)
        .safeParse(rawRecord['classicSections']);
      const sections = parsedSections.success ? [...parsedSections.data] : [];
      const filesIdx = sections.findIndex((s) => s.id === 'files');
      const tasksIdx = sections.findIndex((s) => s.id === 'tasks');
      const docsIdx = sections.findIndex((s) => s.id === 'docs');
      if (filesIdx >= 0 && tasksIdx > filesIdx && docsIdx === tasksIdx + 1) {
        const docsEntry = sections[docsIdx];
        if (docsEntry !== undefined) {
          sections.splice(docsIdx, 1);
          sections.splice(filesIdx + 1, 0, docsEntry);
        }
      }
      return {
        context: {
          mode: rawRecord['mode'],
          latticeState: rawRecord['latticeState'],
          classicSections: sections,
        },
      };
    },
  },
};

const OUTLINE_OPEN_PERSIST_CONFIG: PersistenceConfig<'ready', boolean> = {
  storageKey: STORAGE_OVERVIEW_OUTLINE_OPEN_KEY,
  version: 1,
  statusSchema: z.literal('ready'),
  contextSchema: z.boolean(),
};

function mergeMissingSections(
  sections: readonly OverviewClassicSectionEntry[],
): readonly OverviewClassicSectionEntry[] {
  const seen = new Set(sections.map((s) => s.id));
  const missing = DEFAULT_CLASSIC_SECTIONS.filter((s) => !seen.has(s.id));
  return missing.length === 0 ? sections : [...sections, ...missing];
}

function loadInitialOverviewConfig(): OverviewLayoutConfig {
  const raw = loadZodPersistedOrLegacy<OverviewLayoutConfig>({
    config: PERSIST_CONFIG,
    fallback: () => buildOverviewPreset('default'),
    parseLegacy: () => null,
  });
  return {
    ...raw,
    classicSections: mergeMissingSections(raw.classicSections),
    latticeState: normalizeWorkspace(raw.latticeState),
  };
}

const [overviewConfig, setOverviewConfig] = createSignal<OverviewLayoutConfig>(
  loadInitialOverviewConfig(),
);

const [outlineOpenSignal, setOutlineOpenSignal] = createSignal<boolean>(
  loadZodPersistedOrLegacy<boolean>({
    config: OUTLINE_OPEN_PERSIST_CONFIG,
    fallback: () => true,
    parseLegacy: () => null,
  }),
);

function setOutlineOpen(open: boolean): void {
  setOutlineOpenSignal(open);
  saveZodPersisted(OUTLINE_OPEN_PERSIST_CONFIG, open);
}

function toggleOutlineOpen(): void {
  setOutlineOpen(!outlineOpenSignal());
}

function focusLatticeSection(id: OverviewSectionId): void {
  setOverviewLatticeState(focusLatticeOverviewSection(overviewConfig().latticeState, id));
}

function commitOverviewConfig(next: OverviewLayoutConfig): void {
  setOverviewConfig(next);
  saveZodPersisted(PERSIST_CONFIG, next);
}

function setOverviewMode(mode: OverviewViewMode): void {
  commitOverviewConfig({ ...overviewConfig(), mode });
}

function setOverviewLatticeState(nextState: LatticeWorkspaceState): void {
  const clean = normalizeWorkspace(nextState);
  if (clean === overviewConfig().latticeState) {
    return;
  }
  commitOverviewConfig({ ...overviewConfig(), latticeState: clean });
}

function toggleSectionVisibility(id: OverviewSectionId): void {
  const cur = overviewConfig();
  commitOverviewConfig({
    ...cur,
    classicSections: cur.classicSections.map((item) =>
      item.id === id ? { ...item, visible: !item.visible } : item,
    ),
  });
}

function setSectionColumn(id: OverviewSectionId, column: 'main' | 'side'): void {
  const cur = overviewConfig();
  commitOverviewConfig({
    ...cur,
    classicSections: cur.classicSections.map((item) =>
      item.id === id ? { ...item, column } : item,
    ),
  });
}

function moveSectionOrder(id: OverviewSectionId, delta: -1 | 1): void {
  const cur = overviewConfig();
  const list = [...cur.classicSections];
  const idx = list.findIndex((item) => item.id === id);
  const nextIdx = idx + delta;
  if (idx < 0 || nextIdx < 0 || nextIdx >= list.length) {
    return;
  }
  const current = list[idx];
  const neighbor = list[nextIdx];
  if (current === undefined || neighbor === undefined) {
    return;
  }
  list[idx] = neighbor;
  list[nextIdx] = current;
  commitOverviewConfig({ ...cur, classicSections: list });
}

function applyOverviewPreset(presetId: OverviewPresetId): void {
  commitOverviewConfig(buildOverviewPreset(presetId));
}

function resetOverviewConfig(): void {
  clearPersistedStorage(STORAGE_OVERVIEW_LAYOUT_KEY);
  setOverviewConfig(buildOverviewPreset('default'));
}

export function resetOverviewLayoutStoreForTest(): void {
  resetOverviewConfig();
  clearPersistedStorage(STORAGE_OVERVIEW_OUTLINE_OPEN_KEY);
  setOutlineOpenSignal(true);
}

const storeApi = {
  config: overviewConfig,
  mode: () => overviewConfig().mode,
  classicSections: () => overviewConfig().classicSections,
  latticeState: () => overviewConfig().latticeState,
  outlineOpen: outlineOpenSignal,
  setOutlineOpen,
  toggleOutlineOpen,
  focusLatticeSection,
  setMode: setOverviewMode,
  setLatticeState: setOverviewLatticeState,
  toggleSectionVisibility,
  setSectionColumn,
  moveSectionOrder,
  applyPreset: applyOverviewPreset,
  resetConfig: resetOverviewConfig,
};

export function useOverviewLayoutStore() {
  return storeApi;
}
