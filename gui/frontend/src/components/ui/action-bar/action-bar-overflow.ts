export interface ActionBarOverflowInput {
  readonly containerWidth: number;
  readonly itemWidths: readonly number[];
  readonly pinnedIndices?: ReadonlySet<number>;
  readonly gap: number;
  readonly overflowTriggerWidth: number;
}

export interface ActionBarOverflowResult {
  readonly visibleIndices: readonly number[];
  readonly overflowIndices: readonly number[];
}

function allVisible(count: number): ActionBarOverflowResult {
  const visibleIndices: number[] = [];
  for (let i = 0; i < count; i += 1) {
    visibleIndices.push(i);
  }
  return { visibleIndices, overflowIndices: [] };
}

function totalWidth(widths: readonly number[], gap: number): number {
  let sum = 0;
  for (let i = 0; i < widths.length; i += 1) {
    if (i > 0) {
      sum += gap;
    }
    sum += Math.max(0, widths[i] ?? 0);
  }
  return sum;
}

/**
 * Splits items into visible and overflow indices so items stay on one row.
 * Pinned indices (e.g. primary CTAs) stay visible whenever possible; remaining
 * slots are filled left-to-right within the remaining budget.
 */
export function computeActionBarOverflow(input: ActionBarOverflowInput): ActionBarOverflowResult {
  const { containerWidth, itemWidths, gap, overflowTriggerWidth } = input;
  const pinned = input.pinnedIndices ?? new Set<number>();
  const count = itemWidths.length;

  if (count === 0 || containerWidth <= 0 || itemWidths.every((w) => w <= 0)) {
    return allVisible(count);
  }

  if (totalWidth(itemWidths, gap) <= containerWidth) {
    return allVisible(count);
  }

  const visibleSet = new Set<number>();
  let usedWidth = 0;

  for (let i = 0; i < count; i += 1) {
    if (!pinned.has(i)) {
      continue;
    }
    const w = Math.max(0, itemWidths[i] ?? 0);
    usedWidth = visibleSet.size > 0 ? usedWidth + gap + w : w;
    visibleSet.add(i);
  }

  const triggerSlot = Math.max(0, overflowTriggerWidth);

  for (let i = 0; i < count; i += 1) {
    if (visibleSet.has(i)) {
      continue;
    }
    const w = Math.max(0, itemWidths[i] ?? 0);
    const nextUsed = visibleSet.size > 0 ? usedWidth + gap + w : w;
    if (nextUsed + gap + triggerSlot <= containerWidth) {
      visibleSet.add(i);
      usedWidth = nextUsed;
    }
  }

  const visibleIndices: number[] = [];
  const overflowIndices: number[] = [];
  for (let i = 0; i < count; i += 1) {
    if (visibleSet.has(i)) {
      visibleIndices.push(i);
    } else {
      overflowIndices.push(i);
    }
  }
  return { visibleIndices, overflowIndices };
}
