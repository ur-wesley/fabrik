import type { Clock, RetryPolicy, Scheduler } from './types';

export const systemClock: Clock = {
  now: () => Date.now(),
};

export const systemScheduler: Scheduler = {
  setTimeout: (fn, ms) => globalThis.setTimeout(fn, ms),
  clearTimeout: (id) => {
    globalThis.clearTimeout(id);
  },
};

export function computeRetryDelayMs(
  policy: RetryPolicy,
  attempt: number,
  randomValue = Math.random(),
): number {
  const safeAttempt = Math.max(1, attempt);
  const factor = policy.backoffFactor ?? 2;
  const rawDelay = policy.baseDelayMs * factor ** (safeAttempt - 1);
  const capped = policy.maxDelayMs !== undefined ? Math.min(rawDelay, policy.maxDelayMs) : rawDelay;
  const jitterRatio = Math.min(1, Math.max(0, policy.jitterRatio ?? 0));
  if (jitterRatio === 0) {
    return Math.max(0, Math.round(capped));
  }
  const boundedRandom = Math.min(1, Math.max(0, randomValue));
  const spread = capped * jitterRatio;
  const jittered = capped - spread + boundedRandom * spread * 2;
  return Math.max(0, Math.round(jittered));
}

export function shouldRetryAttempt(
  policy: RetryPolicy | undefined,
  error: unknown,
  attempt: number,
): boolean {
  if (policy === undefined) {
    return false;
  }
  if (attempt >= policy.maxAttempts) {
    return false;
  }
  if (policy.retryIf === undefined) {
    return true;
  }
  return policy.retryIf(error, attempt);
}

export class CooldownGate {
  private readonly lastTriggerByKey = new Map<string, number>();

  canTrigger(key: string, cooldownMs: number, now: number): boolean {
    if (cooldownMs <= 0) {
      return true;
    }
    const last = this.lastTriggerByKey.get(key);
    if (last === undefined) {
      return true;
    }
    return now - last >= cooldownMs;
  }

  tryTrigger(key: string, cooldownMs: number, now: number): boolean {
    if (!this.canTrigger(key, cooldownMs, now)) {
      return false;
    }
    this.lastTriggerByKey.set(key, now);
    return true;
  }

  remainingMs(key: string, cooldownMs: number, now: number): number {
    const last = this.lastTriggerByKey.get(key);
    if (last === undefined || cooldownMs <= 0) {
      return 0;
    }
    return Math.max(0, cooldownMs - (now - last));
  }

  clear(key?: string): void {
    if (key === undefined) {
      this.lastTriggerByKey.clear();
      return;
    }
    this.lastTriggerByKey.delete(key);
  }
}

export interface OptimisticCheckpoint<TData> {
  readonly baseline: TData;
  readonly optimistic: TData;
  readonly createdAt: number;
}

export function createOptimisticCheckpoint<TData>(
  baseline: TData,
  optimistic: TData,
  now: number,
): OptimisticCheckpoint<TData> {
  return { baseline, optimistic, createdAt: now };
}

export function rollbackOptimisticData<TData>(
  checkpoint: OptimisticCheckpoint<TData> | null,
  fallback: TData,
  merge?: (baseline: TData, current: TData) => TData,
  current?: TData,
): TData {
  if (checkpoint === null) {
    return fallback;
  }
  if (merge !== undefined && current !== undefined) {
    return merge(checkpoint.baseline, current);
  }
  return checkpoint.baseline;
}

export function isStaleGeneration(currentGeneration: number, expectedGeneration: number): boolean {
  return currentGeneration !== expectedGeneration;
}
