import type { DepNode, IssueDetail } from '../../types/issue';

export type DepKind = 'blocks' | 'relates';

/** egui can_post_comment parity: idle with a non-blank draft. */
export function canPostComment(draft: string, posting: boolean): boolean {
  return !posting && draft.trim().length > 0;
}

/** egui ops active parity: claimed (active / in_progress) or assigned. */
export function isActiveIssue(status: string, assignee?: string): boolean {
  const s = status.toLowerCase();
  return s === 'active' || s === 'in_progress' || (assignee !== undefined && assignee !== '');
}

export function isClosedIssue(status: string): boolean {
  const s = status.toLowerCase();
  return s === 'done' || s === 'closed' || s === 'cancelled';
}

export function canSubmitDep(target: string, busy: boolean): boolean {
  return !busy && target.trim().length > 0;
}

/** When acceptance field is empty, peel an inline `Acceptance:` block off the description. */
export function splitDescriptionAcceptance(
  description: string,
  acceptanceField: string | null,
): { readonly lead: string; readonly acceptance: string | null } {
  const fromField = acceptanceField?.trim() ?? '';
  if (fromField !== '') {
    return { lead: description, acceptance: fromField };
  }
  const match = description.match(/\n\s*Acceptance:\s*/i);
  if (match !== null && match.index !== undefined) {
    const lead = description.slice(0, match.index).trim();
    const tail = description.slice(match.index + match[0].length).trim();
    return { lead, acceptance: tail === '' ? null : tail };
  }
  return { lead: description, acceptance: null };
}

export function formatDateTime(value?: string): string | null {
  if (value === undefined || value === '') return null;
  const time = new Date(value);
  if (Number.isNaN(time.getTime())) return value;
  return time.toLocaleString();
}

/**
 * Blockers merged from both backend shapes (`blocking` from
 * `fabrik issue show --json`, `dependencies` from the Wails alias),
 * deduped by id so neither source double-renders.
 */
export function blockerNodes(detail: IssueDetail): readonly DepNode[] {
  const seen = new Set<string>();
  const out: DepNode[] = [];
  const groups: readonly (readonly DepNode[])[] = [detail.blocking, detail.dependencies];
  for (const group of groups) {
    for (const node of group) {
      if (!seen.has(node.id)) {
        seen.add(node.id);
        out.push(node);
      }
    }
  }
  return out;
}
