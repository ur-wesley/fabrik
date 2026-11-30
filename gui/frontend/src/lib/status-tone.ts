/**
 * Single source for status, priority, kind and diff-status colour tones.
 * Feature code asks for a tone here and renders it through the tone helpers
 * (text / dot / tint classes) or the `Badge` / `StatusBadge` / `StatusDot` primitives.
 * Do not add new status → colour switches elsewhere.
 */

export type Tone = 'success' | 'warning' | 'danger' | 'info' | 'neutral' | 'purple' | 'accent';

/** Badge variants a tone can resolve to (`Badge` accepts this subset). */
export type ToneBadgeVariant = 'success' | 'warning' | 'danger' | 'info' | 'neutral' | 'purple';

const ISSUE_TONES = new Map<string, Tone>([
  ['blocked', 'danger'],
  ['in_progress', 'warning'],
  ['active', 'warning'],
  ['wip', 'warning'],
  ['queued', 'warning'],
  ['build', 'warning'],
  ['ready', 'success'],
  ['in_review', 'purple'],
  ['needs_testing', 'accent'],
  ['closed', 'neutral'],
  ['done', 'neutral'],
  ['verified', 'neutral'],
  ['cancelled', 'neutral'],
  ['backlog', 'neutral'],
]);

/** Issue / task status. Unknown statuses fall back to accent. */
export function issueStatusTone(status: string): Tone {
  return ISSUE_TONES.get(status.toLowerCase()) ?? 'accent';
}

const RUN_TONES = new Map<string, Tone>([
  ['running', 'success'],
  ['done', 'success'],
  ['passed', 'success'],
  ['succeeded', 'success'],
  ['queued', 'warning'],
  ['waiting_human', 'warning'],
  ['failed', 'danger'],
  ['error', 'danger'],
  ['blocked_instant', 'danger'],
  ['cancelled', 'neutral'],
  ['canceled', 'neutral'],
]);

/** Queue job / flow run / flow step / gantt bar status. Pending, planned and unknown are neutral. */
export function runStatusTone(status: string): Tone {
  return RUN_TONES.get(status.toLowerCase()) ?? 'neutral';
}

/** Issue priority P0 (most urgent) to P4. P0 danger, P1 warning, P2 accent, P3+ neutral. */
export function priorityTone(priority: number): Tone {
  switch (priority) {
    case 0:
      return 'danger';
    case 1:
      return 'warning';
    case 2:
      return 'accent';
    default:
      return 'neutral';
  }
}

const KIND_TONES = new Map<string, Tone>([
  ['root', 'accent'],
  ['thread', 'accent'],
  ['idea', 'accent'],
  ['discuss', 'purple'],
  ['decision', 'purple'],
  ['task', 'warning'],
  ['build', 'warning'],
  ['todo-draft', 'warning'],
  ['spec', 'success'],
  ['verify', 'success'],
  ['feature', 'success'],
  ['context', 'neutral'],
  ['constraint', 'neutral'],
  ['note', 'neutral'],
]);

/** Machine-memory thought kind. Unknown kinds fall back to accent. */
export function kindTone(kind: string): Tone {
  return KIND_TONES.get(kind) ?? 'accent';
}

const IMPROVE_CATEGORY_TONES = new Map<string, Tone>([
  ['security', 'danger'],
  ['performance', 'warning'],
  ['tests', 'info'],
  ['tech-debt', 'purple'],
]);

/** Async improve suggestion category tone. */
export function improveCategoryTone(category: string): Tone {
  return IMPROVE_CATEGORY_TONES.get(category.toLowerCase()) ?? 'neutral';
}

const IMPROVE_STATUS_TONES = new Map<string, Tone>([
  ['open', 'accent'],
  ['imported', 'success'],
  ['dismissed', 'neutral'],
]);

/** Async improve suggestion lifecycle status tone. */
export function improveStatusTone(status: string): Tone {
  return IMPROVE_STATUS_TONES.get(status.toLowerCase()) ?? 'neutral';
}

/** Diff file status letter: A added, ? untracked, D deleted, M / R modified or renamed, B and others neutral. */
export function diffStatusTone(status: string): Tone {
  switch (status) {
    case 'A':
    case '?':
      return 'success';
    case 'D':
      return 'danger';
    case 'M':
    case 'R':
      return 'warning';
    default:
      return 'neutral';
  }
}

const TEXT_CLASS: Readonly<Record<Tone, string>> = {
  success: 'text-success',
  warning: 'text-warning',
  danger: 'text-danger',
  info: 'text-info',
  neutral: 'text-muted',
  purple: 'text-purple',
  accent: 'text-accent-text',
};

const DOT_CLASS: Readonly<Record<Tone, string>> = {
  success: 'bg-success',
  warning: 'bg-warning',
  danger: 'bg-danger',
  info: 'bg-info',
  neutral: 'bg-muted',
  purple: 'bg-purple',
  accent: 'bg-accent',
};

/** Matches the tinted `Badge` variants, for inline chips that cannot use `Badge`. */
const TINT_CLASS: Readonly<Record<Tone, string>> = {
  success: 'bg-success-bg text-success',
  warning: 'bg-warning-bg text-warning',
  danger: 'bg-danger-bg text-danger',
  info: 'bg-accent/12 text-accent-text',
  neutral: 'bg-fg/5 text-muted',
  purple: 'bg-purple-bg text-purple',
  accent: 'bg-accent/12 text-accent-text',
};

const BADGE_VARIANT: Readonly<Record<Tone, ToneBadgeVariant>> = {
  success: 'success',
  warning: 'warning',
  danger: 'danger',
  info: 'info',
  neutral: 'neutral',
  purple: 'purple',
  accent: 'info',
};

/** Inline text colour for a tone. */
export function toneTextClass(tone: Tone): string {
  return TEXT_CLASS[tone];
}

/** Solid dot colour for a tone (use with `StatusDot`). */
export function toneDotClass(tone: Tone): string {
  return DOT_CLASS[tone];
}

/** Background plus text colour for a tone, for inline chips (no border). */
export function toneTintClass(tone: Tone): string {
  return TINT_CLASS[tone];
}

/** `Badge` variant for a tone. The accent tone uses the info (accent-tinted) badge. */
export function toneBadgeVariant(tone: Tone): ToneBadgeVariant {
  return BADGE_VARIANT[tone];
}
