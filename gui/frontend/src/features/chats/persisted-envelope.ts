import { readJSON, writeJSON } from '../../core/storage';
import { isPlainRecord, recordNumber, recordString } from '../../lib/record-utils';

/**
 * The `{ version, status, context, savedAt }` envelope the decision machine persists.
 * Read and written as plain JS on purpose: these codecs run on every mount of a
 * screen, where a Zod `safeParse` per key is measurable hot-path cost.
 */
const ENVELOPE_VERSION = 1;
const ENVELOPE_STATUS = 'ready';

export type PersistedEnvelopeRead =
  | { readonly found: false; readonly raw: unknown }
  | { readonly found: true; readonly context: unknown };

/**
 * Reads one envelope. `found: false` means the stored payload is not an envelope, so the
 * caller can still read its legacy shape; a present but unusable envelope yields a `null`
 * context, exactly as the Zod loader did.
 */
export function readPersistedEnvelope(storageKey: string): PersistedEnvelopeRead {
  const raw = readJSON(storageKey, null);
  if (!isPlainRecord(raw) || !('version' in raw) || !('context' in raw)) {
    return { found: false, raw };
  }
  if (recordNumber(raw, 'version', 0) !== ENVELOPE_VERSION) {
    return { found: true, context: null };
  }
  if (recordString(raw, 'status') !== ENVELOPE_STATUS) {
    return { found: true, context: null };
  }
  return { found: true, context: raw['context'] };
}

/** Writes the same envelope `saveZodPersisted` wrote, field for field. */
export function writePersistedEnvelope(storageKey: string, context: unknown): void {
  writeJSON(storageKey, {
    version: ENVELOPE_VERSION,
    status: ENVELOPE_STATUS,
    context,
    savedAt: Date.now(),
  });
}
