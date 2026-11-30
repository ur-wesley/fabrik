import { z, type ZodType } from 'zod';
import { err, fromThrowable, ok, type Result } from '@ur-wesley/ts-prelude/result';
import { readString, removeKey, writeString } from '../../core/storage';
import type { MachineSnapshot } from './types';
import { errorMessageOf } from './types';

const parseJsonUnknown = fromThrowable(
  (raw: string): unknown => JSON.parse(raw),
  () => 'invalid JSON',
);

const PersistedEnvelopeSchema = z.object({
  version: z.number().int().min(1),
  status: z.string().min(1),
  context: z.unknown(),
  savedAt: z.number().finite(),
});

export type PersistedMigration = (
  rawContext: unknown,
  rawStatus: string,
) => {
  readonly context: unknown;
  readonly status?: string;
};

export interface PersistenceConfig<TState extends string, TContext> {
  readonly storageKey: string;
  readonly version: number;
  readonly statusSchema: ZodType<TState>;
  readonly contextSchema: ZodType<TContext>;
  readonly migrations?: Readonly<Record<number, PersistedMigration>>;
  readonly maxAgeMs?: number;
  readonly syncCrossTab?: boolean;
}

export type RehydrateOutcome = 'hydrated' | 'migrated' | 'missing' | 'expired' | 'corrupt';

export interface RehydrateResult<TState extends string, TContext> {
  readonly outcome: RehydrateOutcome;
  readonly snapshot: MachineSnapshot<TState, TContext> | null;
  readonly reason?: string;
}

function applyMigrations(
  startVersion: number,
  targetVersion: number,
  initial: { readonly context: unknown; readonly status: string },
  migrations: Readonly<Record<number, PersistedMigration>> | undefined,
): Result<{ readonly context: unknown; readonly status: string }, string> {
  let currentContext = initial.context;
  let currentStatus = initial.status;
  for (let v = startVersion; v < targetVersion; v += 1) {
    const migrate = migrations?.[v];
    if (migrate === undefined) {
      return err(`missing migration for v${v} -> v${v + 1}`);
    }
    const migrated = fromThrowable(() => migrate(currentContext, currentStatus), errorMessageOf)();
    if (migrated.isErr()) {
      return err(migrated.error);
    }
    currentContext = migrated.value.context;
    if (migrated.value.status !== undefined) {
      currentStatus = migrated.value.status;
    }
  }
  return ok({ context: currentContext, status: currentStatus });
}

export function parsePersistedSnapshot<TState extends string, TContext>(
  rawJson: string | null,
  config: PersistenceConfig<TState, TContext>,
  now: number,
): RehydrateResult<TState, TContext> {
  if (rawJson === null || rawJson.trim() === '') {
    return { outcome: 'missing', snapshot: null };
  }
  const parsedJson = parseJsonUnknown(rawJson);
  if (parsedJson.isErr()) {
    return { outcome: 'corrupt', snapshot: null, reason: parsedJson.error };
  }
  const envelope = PersistedEnvelopeSchema.safeParse(parsedJson.value);
  if (!envelope.success) {
    return { outcome: 'corrupt', snapshot: null, reason: 'invalid envelope shape' };
  }
  if (config.maxAgeMs !== undefined && now - envelope.data.savedAt > config.maxAgeMs) {
    return { outcome: 'expired', snapshot: null, reason: 'persisted snapshot expired' };
  }
  if (envelope.data.version > config.version) {
    return {
      outcome: 'corrupt',
      snapshot: null,
      reason: `unsupported future version v${envelope.data.version}`,
    };
  }

  let candidateContext = envelope.data.context;
  let candidateStatus = envelope.data.status;
  let migrated = false;

  if (envelope.data.version < config.version) {
    const migratedRes = applyMigrations(
      envelope.data.version,
      config.version,
      { context: candidateContext, status: candidateStatus },
      config.migrations,
    );
    if (migratedRes.isErr()) {
      return { outcome: 'corrupt', snapshot: null, reason: migratedRes.error };
    }
    candidateContext = migratedRes.value.context;
    candidateStatus = migratedRes.value.status;
    migrated = true;
  }

  const validStatus = config.statusSchema.safeParse(candidateStatus);
  if (!validStatus.success) {
    return { outcome: 'corrupt', snapshot: null, reason: 'invalid status value' };
  }
  const validContext = config.contextSchema.safeParse(candidateContext);
  if (!validContext.success) {
    return { outcome: 'corrupt', snapshot: null, reason: 'invalid context schema' };
  }

  return {
    outcome: migrated ? 'migrated' : 'hydrated',
    snapshot: {
      status: validStatus.data,
      context: validContext.data,
      generation: 1,
      updatedAt: envelope.data.savedAt,
    },
  };
}

export function rehydrateFromStorage<TState extends string, TContext>(
  config: PersistenceConfig<TState, TContext>,
  now: number,
): RehydrateResult<TState, TContext> {
  const raw = readString(config.storageKey, null);
  return parsePersistedSnapshot(raw, config, now);
}

export function persistToStorage<TState extends string, TContext>(
  config: PersistenceConfig<TState, TContext>,
  snapshot: MachineSnapshot<TState, TContext>,
  now: number,
): void {
  const payload = {
    version: config.version,
    status: snapshot.status,
    context: snapshot.context,
    savedAt: now,
  };
  writeString(config.storageKey, JSON.stringify(payload));
}

export function clearPersistedStorage(storageKey: string): void {
  removeKey(storageKey);
}

export function encodeSearchState<TState extends string, TContext>(
  snapshot: Pick<MachineSnapshot<TState, TContext>, 'status' | 'context'>,
  version: number,
): string {
  const json = JSON.stringify({
    v: version,
    s: snapshot.status,
    c: snapshot.context,
  });
  return encodeURIComponent(json);
}

export function decodeSearchState<TState extends string, TContext>(
  encoded: string | null | undefined,
  config: Pick<
    PersistenceConfig<TState, TContext>,
    'version' | 'statusSchema' | 'contextSchema' | 'migrations'
  >,
): { readonly status: TState; readonly context: TContext } | null {
  if (encoded === undefined || encoded === null || encoded.trim() === '') {
    return null;
  }
  let rawJson: string;
  try {
    rawJson = decodeURIComponent(encoded);
  } catch {
    return null;
  }
  const rawObj = parseJsonUnknown(rawJson);
  if (rawObj.isErr()) {
    return null;
  }
  const envelope = z
    .object({
      v: z.number().int().min(1),
      s: z.string().min(1),
      c: z.unknown(),
    })
    .safeParse(rawObj.value);
  if (!envelope.success || envelope.data.v > config.version) {
    return null;
  }
  let candidateStatus = envelope.data.s;
  let candidateContext = envelope.data.c;
  if (envelope.data.v < config.version) {
    const migrated = applyMigrations(
      envelope.data.v,
      config.version,
      { context: candidateContext, status: candidateStatus },
      config.migrations,
    );
    if (migrated.isErr()) {
      return null;
    }
    candidateStatus = migrated.value.status;
    candidateContext = migrated.value.context;
  }
  const statusParsed = config.statusSchema.safeParse(candidateStatus);
  const contextParsed = config.contextSchema.safeParse(candidateContext);
  if (!statusParsed.success || !contextParsed.success) {
    return null;
  }
  return { status: statusParsed.data, context: contextParsed.data };
}

export function loadZodPersistedOrLegacy<T>(options: {
  readonly config: PersistenceConfig<'ready', T>;
  readonly fallback: () => T;
  readonly parseLegacy: (rawJson: unknown) => T | null;
  readonly now?: number;
}): T {
  const now = options.now ?? Date.now();
  const rehydrated = rehydrateFromStorage(options.config, now);
  if (rehydrated.snapshot !== null) {
    return rehydrated.snapshot.context;
  }

  const rawText = readString(options.config.storageKey, null);
  if (rawText === null || rawText.trim() === '') {
    return options.fallback();
  }
  const parsedRaw = parseJsonUnknown(rawText);
  if (parsedRaw.isErr()) {
    return options.fallback();
  }
  const rawJson = parsedRaw.value;
  if (
    typeof rawJson === 'object' &&
    rawJson !== null &&
    'version' in rawJson &&
    'context' in rawJson
  ) {
    return options.fallback();
  }
  const migrated = options.parseLegacy(rawJson);
  return migrated ?? options.fallback();
}

export function saveZodPersisted<T>(
  config: PersistenceConfig<'ready', T>,
  value: T,
  now = Date.now(),
): void {
  persistToStorage(
    config,
    {
      status: 'ready',
      context: value,
      generation: 1,
      updatedAt: now,
    },
    now,
  );
}
