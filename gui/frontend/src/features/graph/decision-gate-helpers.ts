import {
  DEFAULT_DECIDE_SCORE,
  clampDecideScore,
  parseStoredOptions,
  type CanvasBranch,
  type CanvasDecideCriterion,
  type CanvasDecideOptionInput,
} from '../../types/canvas';

export function weightedOptionTotal(
  criteria: readonly CanvasDecideCriterion[],
  scores: Readonly<Record<string, number>>,
): number {
  let weightSum = 0;
  let weighted = 0;
  for (const c of criteria) {
    if (c.weight <= 0) {
      continue;
    }
    weightSum += c.weight;
    const raw = scores[c.name] ?? DEFAULT_DECIDE_SCORE;
    weighted += c.weight * clampDecideScore(raw);
  }
  if (weightSum <= 0) {
    return 0;
  }
  return weighted / weightSum;
}

export function buildDecisionOptions(
  branches: readonly CanvasBranch[],
  storedRaw: string | null | undefined,
  criteria: readonly CanvasDecideCriterion[],
): readonly CanvasDecideOptionInput[] {
  const stored = parseStoredOptions(storedRaw);
  const byBranch = new Map(stored.map((o) => [o.branch_id, o]));
  const activeBranches = branches.filter((b) => b.status !== 'archived');
  const out: CanvasDecideOptionInput[] = [];
  for (const br of activeBranches) {
    const prev = byBranch.get(br.id);
    const scores: Record<string, number> = {};
    for (const c of criteria) {
      scores[c.name] = clampDecideScore(prev?.scores[c.name] ?? DEFAULT_DECIDE_SCORE);
    }
    out.push({
      branch_id: br.id,
      label: prev?.label ?? br.name,
      pros: prev?.pros ?? '',
      cons: prev?.cons ?? '',
      summary: prev?.summary ?? '',
      scores,
    });
  }
  return out;
}
