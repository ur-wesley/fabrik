export type BuildOrchestratorId = 'orchestrator' | 'queue-build' | 'build';

export type BuildSubagentId =
  | 'explore'
  | 'researcher'
  | 'planner'
  | 'builder'
  | 'tester'
  | 'reviewer'
  | 'style-smells'
  | 'security'
  | 'briefer';

export type BuildSubagentPhase = 'Scout & Plan' | 'Implement & Verify' | 'Review & Audit';

export type BuildOrchestrationPresetId = 'lean' | 'standard' | 'full';

export type SubagentModelMap = Readonly<Partial<Record<BuildSubagentId, string>>>;

export type SubagentModelTierPresetId = 'inherit' | 'scouts-fast' | 'scouts-tester-fast';

export const SUBAGENT_MODEL_FAST = 'fast';
export const SUBAGENT_MODEL_INHERIT = 'inherit';

export interface SubagentModelTierPreset {
  readonly id: SubagentModelTierPresetId;
  readonly label: string;
  readonly desc: string;
}

export const SUBAGENT_MODEL_TIER_PRESETS: readonly SubagentModelTierPreset[] = [
  {
    id: 'inherit',
    label: 'Uniform',
    desc: 'All subagents inherit the main orchestrator model',
  },
  {
    id: 'scouts-fast',
    label: 'Scouts Fast',
    desc: 'Fast model on read-only scouts/planner; main model on builder, tester & reviewers',
  },
  {
    id: 'scouts-tester-fast',
    label: 'Scouts + Test Fast',
    desc: 'Fast model on scouts, planner & tester; main model on builder & reviewers',
  },
] as const;

export interface BuildOrchestratorOption {
  readonly id: BuildOrchestratorId;
  readonly label: string;
  readonly shortLabel: string;
  readonly scope: string;
  readonly desc: string;
  readonly icon: string;
  readonly tone: 'accent' | 'purple' | 'success' | 'neutral';
  readonly supportsSubagents: 'all' | 'scouts';
}

export interface BuildSubagentOption {
  readonly id: BuildSubagentId;
  readonly label: string;
  readonly phase: BuildSubagentPhase;
  readonly capability:
    | 'Read'
    | 'Web'
    | 'Issues'
    | 'Docs'
    | 'Write'
    | 'Verify'
    | 'Spec'
    | 'Craft'
    | 'Audit';
  readonly fastTier: boolean;
  readonly scout: boolean;
  readonly desc: string;
  readonly icon: string;
}

export interface BuildOrchestrationPreset {
  readonly id: BuildOrchestrationPresetId;
  readonly label: string;
  readonly desc: string;
  readonly subagents: readonly BuildSubagentId[];
}

export interface StoredBuildOrchestration {
  readonly agent: BuildOrchestratorId;
  readonly allowedSubagents: readonly BuildSubagentId[];
  readonly subagentModels: SubagentModelMap;
}

export const BUILD_ORCHESTRATORS: readonly BuildOrchestratorOption[] = [
  {
    id: 'orchestrator',
    label: 'Orchestrator',
    shortLabel: 'Orchestrator',
    scope: 'multi-agent',
    desc: 'Triages scope, fans out read-only scouts, runs single-writer builder + independent tester + conditional review',
    icon: 'i-mdi-transit-connection-variant',
    tone: 'accent',
    supportsSubagents: 'all',
  },
  {
    id: 'build',
    label: 'Build + Scout',
    shortLabel: 'Build + Scout',
    scope: 'hybrid',
    desc: 'Implements directly in one session with optional read-only explore/researcher lookups',
    icon: 'i-mdi-cog-outline',
    tone: 'purple',
    supportsSubagents: 'scouts',
  },
  {
    id: 'queue-build',
    label: 'Direct Builder',
    shortLabel: 'Direct',
    scope: 'single-agent',
    desc: 'Fastest single-agent build path (optional read-only scouts when explicitly enabled)',
    icon: 'i-mdi-hammer-wrench',
    tone: 'success',
    supportsSubagents: 'scouts',
  },
] as const;

export const BUILD_SUBAGENTS: readonly BuildSubagentOption[] = [
  {
    id: 'explore',
    label: 'Explore',
    phase: 'Scout & Plan',
    capability: 'Read',
    fastTier: true,
    scout: true,
    desc: 'Read-only codebase & graph scout (file:line refs, call paths, blast radius)',
    icon: 'i-mdi-magnify',
  },
  {
    id: 'researcher',
    label: 'Researcher',
    phase: 'Scout & Plan',
    capability: 'Web',
    fastTier: true,
    scout: true,
    desc: 'External docs, APIs & memory verification with source ranking',
    icon: 'i-mdi-book-search-outline',
  },
  {
    id: 'planner',
    label: 'Planner',
    phase: 'Scout & Plan',
    capability: 'Issues',
    fastTier: true,
    scout: false,
    desc: 'Lands approved specs into atomic Fabrik issues and dependency edges',
    icon: 'i-mdi-clipboard-text-outline',
  },
  {
    id: 'briefer',
    label: 'Briefer',
    phase: 'Scout & Plan',
    capability: 'Docs',
    fastTier: false,
    scout: false,
    desc: 'Creates IDEA/STACK/BRAND foundation docs for new or empty repos',
    icon: 'i-mdi-file-document-outline',
  },
  {
    id: 'builder',
    label: 'Builder',
    phase: 'Implement & Verify',
    capability: 'Write',
    fastTier: false,
    scout: false,
    desc: 'Single-writer TDD implementer with minimal diffs and anti-cheat gates',
    icon: 'i-mdi-hammer-wrench',
  },
  {
    id: 'tester',
    label: 'Tester',
    phase: 'Implement & Verify',
    capability: 'Verify',
    fastTier: false,
    scout: false,
    desc: 'Read-only verifier running test/lint/build gates and mapping acceptance',
    icon: 'i-mdi-test-tube',
  },
  {
    id: 'reviewer',
    label: 'Reviewer',
    phase: 'Review & Audit',
    capability: 'Spec',
    fastTier: false,
    scout: false,
    desc: 'Spec-conformance diff audit (confidence >= 80%)',
    icon: 'i-mdi-eye-outline',
  },
  {
    id: 'style-smells',
    label: 'Style & Smells',
    phase: 'Review & Audit',
    capability: 'Craft',
    fastTier: false,
    scout: false,
    desc: 'YAGNI/KISS/DRY/SOLID craft lens for large diffs',
    icon: 'i-mdi-broom',
  },
  {
    id: 'security',
    label: 'Security',
    phase: 'Review & Audit',
    capability: 'Audit',
    fastTier: false,
    scout: false,
    desc: 'Threat model & vulnerability audit for auth, secrets, SQL, RPC, deps',
    icon: 'i-mdi-shield-check-outline',
  },
] as const;

export const BUILD_SUBAGENT_PHASES: readonly BuildSubagentPhase[] = [
  'Scout & Plan',
  'Implement & Verify',
  'Review & Audit',
] as const;

export const BUILD_ORCHESTRATION_PRESETS: readonly BuildOrchestrationPreset[] = [
  {
    id: 'lean',
    label: 'Lean',
    desc: 'Builder + independent Tester',
    subagents: ['builder', 'tester'],
  },
  {
    id: 'standard',
    label: 'Standard',
    desc: 'Explore + Builder + Tester + Reviewer',
    subagents: ['explore', 'builder', 'tester', 'reviewer'],
  },
  {
    id: 'full',
    label: 'Full Audit',
    desc: 'Scouts, Builder, Tester & all 3 review lenses',
    subagents: [
      'explore',
      'researcher',
      'builder',
      'tester',
      'reviewer',
      'style-smells',
      'security',
    ],
  },
] as const;

export const DEFAULT_BUILD_ORCHESTRATION: StoredBuildOrchestration = {
  agent: 'orchestrator',
  allowedSubagents: ['explore', 'builder', 'tester', 'reviewer'],
  subagentModels: {},
};
