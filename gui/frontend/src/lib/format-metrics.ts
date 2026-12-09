/**
 * Pure formatting helpers shared by Canvas graph, Gantt, and settings.
 * Formerly duplicated in the deleted Tracker feature folder; kept here as the
 * single source for token counts, model labels, and elapsed-time strings.
 */

export function shortModelLabel(model: string): string {
  const clean = model.trim();
  if (clean === '') {
    return 'default';
  }
  const slash = clean.lastIndexOf('/');
  return slash >= 0 && slash < clean.length - 1 ? clean.slice(slash + 1) : clean;
}

export function formatTokenCount(total: number): string {
  if (!Number.isFinite(total) || total <= 0) {
    return '0';
  }
  if (total < 1000) {
    return String(Math.round(total));
  }
  const k = total / 1000;
  if (k >= 100) {
    return `${Math.round(k)}k`;
  }
  return `${k.toFixed(1).replace(/\.0$/u, '')}k`;
}

export function formatElapsedFromStart(
  startedAt: string | null | undefined,
  nowMs = Date.now(),
): string {
  if (startedAt === null || startedAt === undefined || startedAt.trim() === '') {
    return '';
  }
  const parsed = Date.parse(startedAt);
  if (Number.isNaN(parsed)) {
    return '';
  }
  const totalSec = Math.max(0, Math.floor((nowMs - parsed) / 1000));
  if (totalSec < 60) {
    return `${totalSec}s`;
  }
  const mins = Math.floor(totalSec / 60);
  const secs = totalSec % 60;
  return `${mins}m ${String(secs).padStart(2, '0')}s`;
}
