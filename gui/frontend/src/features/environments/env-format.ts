const FINGERPRINT_SHORTEN_AT = 20;

/** Keeps the algorithm prefix and the tail of a fingerprint so it fits a settings row. */
export function shortFingerprint(fingerprint: string): string {
  if (fingerprint.length <= FINGERPRINT_SHORTEN_AT) {
    return fingerprint;
  }
  return `${fingerprint.slice(0, 11)}…${fingerprint.slice(-6)}`;
}

function pad2(value: number): string {
  return value.toString().padStart(2, '0');
}

/** Formats a remaining duration as mm:ss, clamped at zero. */
export function formatCountdown(remainingMs: number): string {
  const totalSeconds = Math.max(0, Math.floor(remainingMs / 1000));
  return `${pad2(Math.floor(totalSeconds / 60))}:${pad2(totalSeconds % 60)}`;
}

/** Relative "last seen" text such as "5 min ago". Unparseable timestamps yield an empty string. */
export function formatRelativeTime(iso: string, now: number = Date.now()): string {
  const then = Date.parse(iso);
  if (Number.isNaN(then)) {
    return '';
  }
  const seconds = Math.max(0, Math.floor((now - then) / 1000));
  if (seconds < 60) {
    return 'just now';
  }
  const minutes = Math.floor(seconds / 60);
  if (minutes < 60) {
    return `${minutes} min ago`;
  }
  const hours = Math.floor(minutes / 60);
  if (hours < 24) {
    return `${hours} h ago`;
  }
  return `${Math.floor(hours / 24)} d ago`;
}

/** Local date and time for an RFC 3339 timestamp, or the raw text if it does not parse. */
export function formatClock(iso: string): string {
  const parsed = new Date(iso);
  if (Number.isNaN(parsed.getTime())) {
    return iso;
  }
  return parsed.toLocaleString();
}
