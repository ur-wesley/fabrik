import { createSignal, type Accessor } from 'solid-js';
import { extractErrorSummary, formatAppError } from '../lib/app-error';

export type RuntimeErrorSource = 'window' | 'promise' | 'boundary' | 'router';

export interface RuntimeErrorEntry {
  readonly id: string;
  readonly source: RuntimeErrorSource;
  readonly scope: string;
  readonly message: string;
  readonly details: string;
  readonly count: number;
  readonly timestamp: number;
}

export interface RecordRuntimeErrorInput {
  readonly source: RuntimeErrorSource;
  readonly scope: string;
  readonly err: unknown;
  readonly now?: number;
}

export interface RecordRuntimeErrorResult {
  readonly entry: RuntimeErrorEntry;
  readonly deduplicated: boolean;
}

export interface RuntimeErrorStore {
  readonly errors: Accessor<readonly RuntimeErrorEntry[]>;
  readonly unreadCount: Accessor<number>;
  readonly inspectorOpen: Accessor<boolean>;
  readonly setInspectorOpen: (open: boolean) => void;
  readonly recordError: (input: RecordRuntimeErrorInput) => RecordRuntimeErrorResult;
  readonly markAllRead: () => void;
  readonly dismissError: (id: string) => void;
  readonly clearErrors: () => void;
}

export const MAX_RUNTIME_ERRORS = 25;
export const RUNTIME_ERROR_DEDUPE_MS = 4_000;

export function createRuntimeErrorStore(): RuntimeErrorStore {
  const [errors, setErrors] = createSignal<readonly RuntimeErrorEntry[]>([]);
  const [unreadCount, setUnreadCount] = createSignal(0);
  const [inspectorOpen, setInspectorOpenState] = createSignal(false);
  let nextSeq = 1;

  const setInspectorOpen = (open: boolean): void => {
    setInspectorOpenState(open);
    if (open) {
      setUnreadCount(0);
    }
  };

  const recordError = (input: RecordRuntimeErrorInput): RecordRuntimeErrorResult => {
    const now = input.now ?? Date.now();
    const message = extractErrorSummary(input.err);
    const details = formatAppError(input.err);
    const current = errors();
    const existingIdx = current.findIndex(
      (item) =>
        item.source === input.source &&
        item.scope === input.scope &&
        item.message === message &&
        now - item.timestamp <= RUNTIME_ERROR_DEDUPE_MS,
    );

    if (existingIdx >= 0) {
      const existing = current[existingIdx];
      if (existing !== undefined) {
        const updated: RuntimeErrorEntry = {
          ...existing,
          details,
          count: existing.count + 1,
          timestamp: now,
        };
        const nextList = [updated, ...current.filter((_, idx) => idx !== existingIdx)];
        setErrors(nextList);
        return { entry: updated, deduplicated: true };
      }
    }

    const entry: RuntimeErrorEntry = {
      id: `err-${String(nextSeq++)}`,
      source: input.source,
      scope: input.scope,
      message,
      details,
      count: 1,
      timestamp: now,
    };

    setErrors([entry, ...current].slice(0, MAX_RUNTIME_ERRORS));
    if (!inspectorOpen()) {
      setUnreadCount((prev) => prev + 1);
    }
    return { entry, deduplicated: false };
  };

  const markAllRead = (): void => {
    setUnreadCount(0);
  };

  const dismissError = (id: string): void => {
    setErrors((prev) => prev.filter((item) => item.id !== id));
  };

  const clearErrors = (): void => {
    setErrors([]);
    setUnreadCount(0);
  };

  return {
    errors,
    unreadCount,
    inspectorOpen,
    setInspectorOpen,
    recordError,
    markAllRead,
    dismissError,
    clearErrors,
  };
}

const singletonRuntimeErrorStore = createRuntimeErrorStore();

export function useRuntimeErrorStore(): RuntimeErrorStore {
  return singletonRuntimeErrorStore;
}
