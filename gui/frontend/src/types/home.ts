export type HomeRisk = 'read' | 'additive' | 'change' | 'destructive';

export type HomeChangeStatus = 'pending' | 'applied' | 'discarded' | 'failed' | 'undone';

export const HOME_EVENT_CHANGED = 'home-changed';

export interface HomeChangeUndo {
  readonly op: string;
  readonly args?: unknown;
}

export interface HomeChange {
  readonly op: string;
  readonly args?: unknown;
  readonly summary: string;
  readonly risk: HomeRisk;
  readonly status: HomeChangeStatus;
  readonly result?: unknown;
  readonly error?: string;
  readonly undo?: HomeChangeUndo | null;
}

export interface HomeChangeSet {
  readonly id: string;
  readonly created_at: string;
  readonly status: string;
  readonly changes: readonly HomeChange[];
}
