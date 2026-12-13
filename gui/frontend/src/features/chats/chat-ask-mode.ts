/**
 * One-turn **Answer only** intent for the chat composer.
 *
 * The user prefixes a draft with `/ask`. The composer sends that literal text on the
 * normal path (attachments and queue included), so the backend can grant a read-only,
 * inspection turn. The next message starts as typed,
 * and no agent or access mode is changed here.
 */
export const ASK_COMMAND = 'ask';
export const ASK_PREFIX = '/ask';

// Leading `/ask` token only: `/asker`, `@ask` and `/ask` mid-text never match.
const ASK_DRAFT_PATTERN = /^\s*\/ask(?=\s|$)/iu;

/** True when the draft is addressed with the `/ask` prefix. */
export function isAskDraft(draft: string): boolean {
  return ASK_DRAFT_PATTERN.test(draft);
}

/** Text after the `/ask` token, trimmed; `''` for a bare `/ask`. */
export function askBody(draft: string): string {
  if (!isAskDraft(draft)) {
    return '';
  }
  return draft.replace(ASK_DRAFT_PATTERN, '').trim();
}

/**
 * Chip toggle. Adding the prefix keeps everything the user typed; removing it keeps the
 * question as an ordinary draft. Both directions are loss-free apart from edge spaces.
 */
export function toggleAskDraft(draft: string): string {
  if (isAskDraft(draft)) {
    return draft.replace(ASK_DRAFT_PATTERN, '').trimStart();
  }
  const body = draft.trimStart();
  return body === '' ? `${ASK_PREFIX} ` : `${ASK_PREFIX} ${body}`;
}
