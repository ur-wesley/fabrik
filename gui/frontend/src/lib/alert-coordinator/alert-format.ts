export function trimPreview(raw: string, maxLen = 140): string {
  const clean = raw.replace(/\s+/gu, ' ').trim();
  if (clean.length <= maxLen) {
    return clean;
  }
  return `${clean.slice(0, maxLen - 1).trimEnd()}…`;
}

export function firstReplyPreview(replies: readonly string[] | null | undefined): string {
  if (!Array.isArray(replies)) {
    return '';
  }
  for (const item of replies) {
    if (typeof item === 'string' && item.trim() !== '') {
      return trimPreview(item);
    }
  }
  return '';
}

export function formatDurationCompact(startedAtIso: string | undefined, nowMs: number): string {
  if (!startedAtIso) {
    return '';
  }
  const startMs = Date.parse(startedAtIso);
  if (!Number.isFinite(startMs)) {
    return '';
  }
  const secs = Math.max(0, Math.floor((nowMs - startMs) / 1000));
  if (secs < 2) {
    return '';
  }
  if (secs < 60) {
    return `${secs}s`;
  }
  const mins = Math.floor(secs / 60);
  const rem = secs % 60;
  return rem > 0 ? `${mins}m ${rem}s` : `${mins}m`;
}
