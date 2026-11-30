import type {
  CanvasDecision as CanvasDecisionRecord,
  CanvasThought as CanvasThoughtFull,
} from './bindings';

export type CanvasReversibility = 'type1' | 'type2';

export interface CanvasDecideSignals {
  readonly virtual: boolean;
  readonly grounded: boolean;
  readonly touches_god_node: boolean;
  readonly god_ids: readonly string[];
  readonly communities_crossed: number;
  readonly impacted_symbols: number;
  readonly touches_public_route: boolean;
  readonly route_handlers: readonly string[];
  readonly touches_migration: boolean;
  readonly migration_paths: readonly string[];
  readonly heuristic_type1: readonly string[];
  readonly heuristic_type2: readonly string[];
  readonly model_used?: string;
  readonly fallback_used?: boolean;
  readonly fallback_reason?: string;
}

export interface CanvasDecideClassification {
  readonly reversibility: string;
  readonly confidence: number;
  readonly reasons: readonly string[];
  readonly signals: CanvasDecideSignals;
}

export function blastRadiusSignalsHint(signals: CanvasDecideSignals): string {
  const parts: string[] = [];
  if (signals.touches_god_node && signals.god_ids.length > 0) {
    parts.push(`god nodes: ${signals.god_ids.join(', ')}`);
  }
  parts.push(`communities ${signals.communities_crossed} · impacted ${signals.impacted_symbols}`);
  if (signals.touches_public_route && signals.route_handlers.length > 0) {
    parts.push(`routes: ${signals.route_handlers.join(', ')}`);
  }
  if (signals.touches_migration && signals.migration_paths.length > 0) {
    parts.push(`migrations: ${signals.migration_paths.join(', ')}`);
  }
  if (!signals.grounded) {
    parts.push(signals.virtual ? 'virtual project (heuristic)' : 'no graph grounding');
  } else {
    parts.push('graph.db grounded');
  }
  return parts.join(' · ');
}

export interface CanvasWorkingBackwards {
  readonly customer_problem: string;
  readonly press_release: string;
  readonly faq_risks: string;
  readonly reversal_cost: string;
}

export interface CanvasDecideCriterion {
  readonly name: string;
  readonly weight: number;
}

export interface CanvasDecideOptionInput {
  readonly branch_id: string;
  readonly label: string;
  readonly pros?: string;
  readonly cons?: string;
  readonly summary?: string;
  readonly scores: Readonly<Record<string, number>>;
}

export const DEFAULT_DECIDE_CRITERIA: readonly CanvasDecideCriterion[] = [
  { name: 'Simplicity / KISS', weight: 1 },
  { name: 'Blast Radius & Coupling', weight: 1 },
  { name: 'Performance & Latency', weight: 1 },
  { name: 'Reversibility & Migration Cost', weight: 1 },
  { name: 'Testability & Verification', weight: 1 },
] as const;

export const CRITERION_BLAST_RADIUS = 'Blast Radius & Coupling';
export const DEFAULT_DECIDE_SCORE = 3;

export interface CanvasDecideUpsertInput {
  readonly reversibility: string;
  readonly confidence: number;
  readonly workingBackwards: CanvasWorkingBackwards;
  readonly criteria: readonly CanvasDecideCriterion[];
  readonly options: readonly CanvasDecideOptionInput[];
}

export interface CanvasDecideCommitInput {
  readonly selectedBranchId: string;
  readonly disagreeAndCommit: string;
  readonly decidedBy: string;
}

export interface CanvasDecideClassifyOut {
  readonly classification: CanvasDecideClassification;
  readonly decision: CanvasDecisionRecord | null;
  readonly is_virtual: boolean;
}

export function emptyWorkingBackwards(): CanvasWorkingBackwards {
  return { customer_problem: '', press_release: '', faq_risks: '', reversal_cost: '' };
}

function asObjectRecord(value: unknown): object | null {
  return typeof value === 'object' && value !== null && !Array.isArray(value) ? value : null;
}

function stringField(record: object, key: string, fallback = ''): string {
  const val: unknown = Reflect.get(record, key);
  return typeof val === 'string' ? val : fallback;
}

export function parseWorkingBackwards(raw: string | null | undefined): CanvasWorkingBackwards {
  const base = emptyWorkingBackwards();
  const s = (raw ?? '').trim();
  if (s === '' || s === 'null' || s === '{}') {
    return base;
  }
  try {
    const m = asObjectRecord(JSON.parse(s));
    if (m === null) {
      return base;
    }
    return {
      customer_problem: stringField(m, 'customer_problem'),
      press_release: stringField(m, 'press_release'),
      faq_risks: stringField(m, 'faq_risks'),
      reversal_cost: stringField(m, 'reversal_cost'),
    };
  } catch {
    return base;
  }
}

export function parseStoredCriteria(
  raw: string | null | undefined,
): readonly CanvasDecideCriterion[] {
  const trimmed = (raw ?? '').trim();
  if (trimmed === '') {
    return [];
  }
  try {
    const parsed: unknown = JSON.parse(trimmed);
    if (!Array.isArray(parsed)) {
      return [];
    }
    const out: CanvasDecideCriterion[] = [];
    for (const entry of parsed) {
      const m = asObjectRecord(entry);
      if (m === null) {
        continue;
      }
      const name = stringField(m, 'name').trim();
      const rawWeight: unknown = Reflect.get(m, 'weight');
      const weight = typeof rawWeight === 'number' ? rawWeight : NaN;
      if (name !== '' && Number.isFinite(weight)) {
        out.push({ name, weight });
      }
    }
    return out;
  } catch {
    return [];
  }
}

export interface CanvasStoredOption {
  readonly branch_id: string;
  readonly label: string;
  readonly pros?: string;
  readonly cons?: string;
  readonly summary?: string;
  readonly scores: Readonly<Record<string, number>>;
  readonly total: number;
}

export function clampDecideScore(value: number): number {
  if (!Number.isFinite(value)) {
    return DEFAULT_DECIDE_SCORE;
  }
  if (value < 1) {
    return 1;
  }
  if (value > 5) {
    return 5;
  }
  return value;
}

export function editableCriteriaFromDefaults(): readonly { name: string; weight: number }[] {
  return DEFAULT_DECIDE_CRITERIA.map((c) => ({ name: c.name, weight: c.weight }));
}

export function defaultScoreMap(
  criterionNames: readonly string[],
): Readonly<Record<string, number>> {
  const out: Record<string, number> = {};
  for (const n of criterionNames) {
    out[n] = DEFAULT_DECIDE_SCORE;
  }
  return out;
}

function parseScoresRecord(raw: unknown): Readonly<Record<string, number>> {
  const rec = asObjectRecord(raw);
  if (rec === null) {
    return {};
  }
  const scores: Record<string, number> = {};
  for (const [k, val] of Object.entries(rec)) {
    if (typeof val === 'number' && Number.isFinite(val)) {
      scores[k] = clampDecideScore(val);
    }
  }
  return scores;
}

export function parseStoredOptions(raw: string | null | undefined): readonly CanvasStoredOption[] {
  const trimmed = (raw ?? '').trim();
  if (trimmed === '') {
    return [];
  }
  try {
    const parsed: unknown = JSON.parse(trimmed);
    if (!Array.isArray(parsed)) {
      return [];
    }
    const out: CanvasStoredOption[] = [];
    for (const entry of parsed) {
      const m = asObjectRecord(entry);
      if (m === null) {
        continue;
      }
      const branchId = stringField(m, 'branch_id');
      if (branchId.trim() === '') {
        continue;
      }
      const rawTotal: unknown = Reflect.get(m, 'total');
      const total = typeof rawTotal === 'number' && Number.isFinite(rawTotal) ? rawTotal : 0;
      out.push({
        branch_id: branchId,
        label: stringField(m, 'label', branchId),
        pros: stringField(m, 'pros'),
        cons: stringField(m, 'cons'),
        summary: stringField(m, 'summary'),
        scores: parseScoresRecord(Reflect.get(m, 'scores')),
        total,
      });
    }
    return out;
  } catch {
    return [];
  }
}

const DECIDE_TYPE1_KEYWORDS: readonly string[] = [
  'schema',
  'migrat',
  'auth',
  'public api',
  'api-break',
  'api break',
  'breaking change',
  'breaking',
  'security',
  '.sql',
];

const DECIDE_TYPE2_KEYWORDS: readonly string[] = [
  'layout',
  'refactor',
  'css',
  'button',
  'color',
  'colour',
  'copy',
  'typo',
  'frontend',
  'style',
  'theme',
  'ui',
];

const DECIDE_REF_KEYS: readonly string[] = [
  'path',
  'file',
  'filepath',
  'pattern',
  'symbol_id',
  'symbol',
  'node_id',
  'handler',
  'id',
];

function decideTextHas(lower: string, kw: string): boolean {
  const k = kw.toLowerCase();
  if (k.length > 3 || k.includes(' ') || k.includes('.') || k.includes('-')) {
    return lower.includes(k);
  }
  return lower.split(/[^a-z0-9_]+/u).includes(k);
}

function extractRefString(entry: unknown): string | null {
  if (typeof entry === 'string') {
    const t = entry.trim();
    return t === '' ? null : t;
  }
  const m = asObjectRecord(entry);
  if (m === null) {
    return null;
  }
  for (const key of DECIDE_REF_KEYS) {
    const val: unknown = Reflect.get(m, key);
    if (typeof val === 'string' && val.trim() !== '') {
      return val.trim();
    }
  }
  return null;
}

function parseDecideRefs(raw: string): readonly string[] {
  const s = raw.trim();
  if (s === '' || s === 'null') {
    return [];
  }
  try {
    const parsed: unknown = JSON.parse(s);
    if (!Array.isArray(parsed)) {
      return [];
    }
    const out: string[] = [];
    for (const entry of parsed) {
      const ref = extractRefString(entry);
      if (ref !== null) {
        out.push(ref);
      }
    }
    return out;
  } catch {
    return [];
  }
}

function decideMigrationRefs(refs: readonly string[]): readonly string[] {
  return refs.filter((p) => {
    const lp = p.toLowerCase().replace(/\\/gu, '/');
    return (
      lp.includes('migrat') ||
      lp.endsWith('.sql') ||
      lp.includes('schema') ||
      lp.includes('sqlmigrate') ||
      lp.endsWith('store.go')
    );
  });
}

function buildHeuristicReasons(
  type1: boolean,
  migrationPaths: readonly string[],
  t1hits: readonly string[],
): readonly string[] {
  if (!type1) {
    return ['heuristic: no irreversible signals'];
  }
  const out: string[] = [];
  if (migrationPaths.length > 0) {
    out.push(`schema/migration file touched: ${migrationPaths.join(', ')}`);
  }
  if (t1hits.length > 0) {
    out.push(`heuristic type-1 keywords: ${t1hits.join(', ')}`);
  }
  if (out.length === 0) {
    out.push('heuristic one-way-door wording');
  }
  return out;
}

export function classifyDecisionThought(
  thought: Pick<CanvasThoughtFull, 'title' | 'body' | 'file_refs_json'>,
  isVirtual: boolean,
): CanvasDecideClassification {
  const refs = parseDecideRefs(thought.file_refs_json);
  const lower = `${thought.title}\n${thought.body}`.toLowerCase().trim();
  const t1hits = DECIDE_TYPE1_KEYWORDS.filter((k) => decideTextHas(lower, k));
  const t2hits = DECIDE_TYPE2_KEYWORDS.filter((k) => decideTextHas(lower, k));
  const migrationPaths = decideMigrationRefs(refs);
  const heuristicType1 = t1hits.length > 0 || migrationPaths.length > 0;
  const signals: CanvasDecideSignals = {
    virtual: isVirtual,
    grounded: false,
    touches_god_node: false,
    god_ids: [],
    communities_crossed: 0,
    impacted_symbols: 0,
    touches_public_route: false,
    route_handlers: [],
    touches_migration: migrationPaths.length > 0,
    migration_paths: migrationPaths,
    heuristic_type1: t1hits,
    heuristic_type2: t2hits,
  };
  const heuristicReasons = buildHeuristicReasons(heuristicType1, migrationPaths, t1hits);
  if (isVirtual) {
    const reasons: string[] = ['virtual project; heuristic only', ...heuristicReasons];
    if (!heuristicType1 && t2hits.length > 0) {
      reasons.push(`heuristic type-2 wording: ${t2hits.join(', ')}`);
    }
    return {
      reversibility: heuristicType1 ? 'type1' : 'type2',
      confidence: heuristicType1 ? 75 : 65,
      reasons,
      signals,
    };
  }
  return {
    reversibility: heuristicType1 ? 'type1' : 'type2',
    confidence: heuristicType1 ? 70 : 60,
    reasons: ['graph grounding unavailable in GUI; heuristic only', ...heuristicReasons],
    signals,
  };
}
