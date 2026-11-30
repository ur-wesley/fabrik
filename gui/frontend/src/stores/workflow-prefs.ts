/**
 * Reactive workflow preferences for the build flow (default mode, autopilot limits,
 * countdown). Persisted synchronously in `localStorage` via `src/lib/decision-machine`.
 */

import { createRoot, createSignal } from 'solid-js';
import { z } from 'zod';
import { STORAGE_WORKFLOW_PREFS_KEY } from '../core/constants';
import { onExternalSettingsReload } from '../core/gui-persistence';
import {
  loadZodPersistedOrLegacy,
  saveZodPersisted,
  type PersistenceConfig,
} from '../lib/decision-machine';
import type { FlowMode } from '../features/chats/build-flow/flow-gates';

export type FlowBarDefault = 'auto' | 'always' | 'never';

export interface WorkflowPrefs {
  readonly defaultMode: FlowMode;
  readonly flowBar: FlowBarDefault;
  readonly type2Threshold: number;
  readonly autoBuildMaxTasks: number;
  readonly countdownSec: number;
}

export const DEFAULT_WORKFLOW_PREFS: WorkflowPrefs = {
  defaultMode: 'guided',
  flowBar: 'auto',
  type2Threshold: 70,
  autoBuildMaxTasks: 3,
  countdownSec: 5,
};

const TYPE2_THRESHOLD_RANGE = { min: 50, max: 100 } as const;
const AUTO_BUILD_MAX_TASKS_RANGE = { min: 1, max: 20 } as const;
const COUNTDOWN_SEC_RANGE = { min: 0, max: 30 } as const;

function clampInt(
  value: unknown,
  range: { readonly min: number; readonly max: number },
  fallback: number,
): number {
  if (typeof value !== 'number' || !Number.isFinite(value)) {
    return fallback;
  }
  return Math.min(range.max, Math.max(range.min, Math.round(value)));
}

const FlowModeSchema = z.enum(['manual', 'guided', 'autopilot']);
const FlowBarDefaultSchema = z.enum(['auto', 'always', 'never']);

const WorkflowPrefsSchema = z.object({
  defaultMode: FlowModeSchema,
  // Optional on disk so payloads saved before this field existed still load.
  flowBar: FlowBarDefaultSchema.optional().default(DEFAULT_WORKFLOW_PREFS.flowBar),
  type2Threshold: z.number().finite(),
  autoBuildMaxTasks: z.number().finite(),
  countdownSec: z.number().finite(),
});

/** Clamps every numeric field into range and fills anything unreadable with defaults. */
export function normalizeWorkflowPrefs(raw: unknown): WorkflowPrefs {
  const parsed = z.record(z.string(), z.unknown()).safeParse(raw);
  const rec: Readonly<Record<string, unknown>> = parsed.success ? parsed.data : {};
  const mode = FlowModeSchema.safeParse(rec['defaultMode']);
  const flowBar = FlowBarDefaultSchema.safeParse(rec['flowBar']);
  return {
    defaultMode: mode.success ? mode.data : DEFAULT_WORKFLOW_PREFS.defaultMode,
    flowBar: flowBar.success ? flowBar.data : DEFAULT_WORKFLOW_PREFS.flowBar,
    type2Threshold: clampInt(
      rec['type2Threshold'],
      TYPE2_THRESHOLD_RANGE,
      DEFAULT_WORKFLOW_PREFS.type2Threshold,
    ),
    autoBuildMaxTasks: clampInt(
      rec['autoBuildMaxTasks'],
      AUTO_BUILD_MAX_TASKS_RANGE,
      DEFAULT_WORKFLOW_PREFS.autoBuildMaxTasks,
    ),
    countdownSec: clampInt(
      rec['countdownSec'],
      COUNTDOWN_SEC_RANGE,
      DEFAULT_WORKFLOW_PREFS.countdownSec,
    ),
  };
}

export interface WorkflowPrefsStore {
  readonly prefs: () => WorkflowPrefs;
  readonly update: (patch: Partial<WorkflowPrefs>) => void;
  readonly reset: () => void;
}

const WORKFLOW_PREFS_CONFIG: PersistenceConfig<'ready', WorkflowPrefs> = {
  storageKey: STORAGE_WORKFLOW_PREFS_KEY,
  version: 1,
  statusSchema: z.literal('ready'),
  contextSchema: WorkflowPrefsSchema,
};

function loadInitialWorkflowPrefs(): WorkflowPrefs {
  return normalizeWorkflowPrefs(
    loadZodPersistedOrLegacy({
      config: WORKFLOW_PREFS_CONFIG,
      fallback: () => DEFAULT_WORKFLOW_PREFS,
      parseLegacy: (raw) => normalizeWorkflowPrefs(raw),
    }),
  );
}

function createWorkflowPrefsStoreInner(): WorkflowPrefsStore {
  const [prefs, setPrefsSignal] = createSignal<WorkflowPrefs>(loadInitialWorkflowPrefs());
  onExternalSettingsReload(() => {
    setPrefsSignal(loadInitialWorkflowPrefs());
  });

  return {
    prefs,
    update(patch: Partial<WorkflowPrefs>) {
      setPrefsSignal((prev) => {
        const next = normalizeWorkflowPrefs({ ...prev, ...patch });
        saveZodPersisted(WORKFLOW_PREFS_CONFIG, next);
        return next;
      });
    },
    reset() {
      saveZodPersisted(WORKFLOW_PREFS_CONFIG, DEFAULT_WORKFLOW_PREFS);
      setPrefsSignal(DEFAULT_WORKFLOW_PREFS);
    },
  };
}

let sharedStore: WorkflowPrefsStore | null = null;

export function useWorkflowPrefs(): WorkflowPrefsStore {
  if (sharedStore === null) {
    sharedStore = createRoot(() => createWorkflowPrefsStoreInner());
  }
  return sharedStore;
}
