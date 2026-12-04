import { createSignal } from 'solid-js';
import type {
  CatalogAgent,
  CatalogNativeTool,
  CatalogPreset,
  CatalogSkill,
  FlowDefinition,
  WorkflowEventPayload,
  WorkflowRecord,
  WorkflowRunRecord,
} from '../types/flow';

export const [catalogAgents, setCatalogAgents] = createSignal<readonly CatalogAgent[]>([]);
export const [catalogSkills, setCatalogSkills] = createSignal<readonly CatalogSkill[]>([]);
export const [catalogNativeTools, setCatalogNativeTools] = createSignal<
  readonly CatalogNativeTool[]
>([]);
export const [catalogPresets, setCatalogPresets] = createSignal<readonly CatalogPreset[]>([]);
export const [workflows, setWorkflows] = createSignal<readonly WorkflowRecord[]>([]);
export const [activeSlug, setActiveSlug] = createSignal<string | null>(null);
export const [activeWorkflow, setActiveWorkflow] = createSignal<WorkflowRecord | null>(null);
export const [definition, setDefinition] = createSignal<FlowDefinition | null>(null);
export const [dirty, setDirty] = createSignal(false);
export const [saving, setSaving] = createSignal(false);
export const [loadError, setLoadError] = createSignal<string | null>(null);
export const [activeRunId, setActiveRunId] = createSignal<string | null>(null);
export const [runStatus, setRunStatus] = createSignal<string | null>(null);
export const [stepStates, setStepStates] = createSignal<Record<string, WorkflowEventPayload>>({});
export const [stepLogs, setStepLogs] = createSignal<Record<string, string>>({});
export const [recentRuns, setRecentRuns] = createSignal<readonly WorkflowRunRecord[]>([]);
export const [selectedRunId, setSelectedRunId] = createSignal<string | null>(null);
