import type { BadgeVariant } from '../../components/ui/badge';
import { shortName } from '../../lib/repo';
import type { ObservationKind } from '../../types/memory';

const kindBadges: Record<ObservationKind, { variant: BadgeVariant; label: string }> = {
  decision: { variant: 'purple', label: 'Decision' },
  bugfix: { variant: 'danger', label: 'Bugfix' },
  pattern: { variant: 'info', label: 'Pattern' },
  discovery: { variant: 'success', label: 'Discovery' },
  handoff: { variant: 'warning', label: 'Handoff' },
};

export function kindBadge(kind: string): { variant: BadgeVariant; label: string } {
  return (
    (kindBadges as Partial<Record<string, { variant: BadgeVariant; label: string }>>)[kind] ?? {
      variant: 'neutral',
      label: kind,
    }
  );
}

export function shortProject(project: string | undefined): string {
  if (!project || !project.trim()) return 'no project';
  return shortName(project);
}

export function preview(body: string): string {
  const lead = body
    .split('\n')
    .map((l) => l.trim())
    .filter((l) => l.length > 0)
    .slice(0, 2)
    .join(' — ');
  if (lead.length <= 140) return lead;
  return `${lead.slice(0, 140)}…`;
}
