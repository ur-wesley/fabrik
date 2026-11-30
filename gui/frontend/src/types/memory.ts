export type ObservationKind = 'decision' | 'bugfix' | 'pattern' | 'discovery' | 'handoff';

export interface Observation {
  readonly id: string;
  readonly session_id?: string;
  readonly title: string;
  readonly body: string;
  readonly kind: string;
  readonly topic_key?: string;
  readonly symbol_id?: string;
  readonly project?: string;
  readonly created_at?: string;
  readonly updated_at?: string;
}

export interface MemSession {
  readonly id: string;
  readonly actor?: string;
  readonly goal?: string;
  readonly discoveries?: string;
  readonly accomplished?: string;
  readonly next_steps?: string;
  readonly files?: string;
  readonly started_at?: string;
  readonly ended_at?: string;
}

export interface MemContextStats {
  readonly observation_count: number;
  readonly session_count: number;
  readonly projects: readonly string[];
}

export interface MemContext {
  readonly project?: string;
  readonly session?: MemSession;
  readonly observations: readonly Observation[];
  readonly stats?: MemContextStats;
  readonly recent: readonly Observation[];
  readonly decisions: readonly Observation[];
  readonly patterns: readonly Observation[];
  readonly total_count: number;
}

export interface MemKindCount {
  readonly kind: string;
  readonly count: number;
}

export interface MemListPage {
  readonly observations: readonly Observation[];
  readonly total: number;
  readonly session_count: number;
  readonly kinds: readonly MemKindCount[];
}

export interface MemTimeline {
  readonly id: string;
  readonly before: readonly Observation[];
  readonly after: readonly Observation[];
  readonly observation?: Observation;
}

export interface MemStats {
  readonly observation_count: number;
  readonly session_count: number;
  readonly projects: readonly string[];
}

export interface MemCheck {
  readonly memory: string;
  readonly memory_path: string;
  readonly schema_memory: number;
  readonly observations: number;
  readonly sessions: number;
  readonly projects: readonly string[];
}

export interface MemDiagnostics {
  readonly check?: MemCheck;
  readonly stats?: MemStats;
}

export interface CreateMemoryInput {
  readonly title: string;
  readonly body: string;
  readonly kind: ObservationKind;
  readonly topic_key?: string;
  readonly symbol_id?: string;
}

export interface UpdateMemoryInput {
  readonly title?: string;
  readonly body?: string;
  readonly kind?: ObservationKind;
  readonly topic_key?: string;
  readonly symbol_id?: string;
}
