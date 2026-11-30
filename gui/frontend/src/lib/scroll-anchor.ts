/**
 * Keeps an element at the same on-screen position across a DOM mutation.
 *
 * Records the anchor's top edge, runs `mutate`, then (after two animation
 * frames, so layout has settled) measures the element `resolveAfter` returns
 * (or the anchor itself) and shifts the nearest scrollable ancestor of that
 * measured element by its displacement. Use `resolveAfter` when `mutate`
 * replaces the anchor with a new element. When the measured element is no
 * longer connected, or there is no scroll ancestor, no correction is made.
 * With `holdHeight`, the anchor's height is captured before `mutate` and kept as
 * its min-height afterwards, so a shorter replacement pane does not shrink the
 * card under the user. The previous min-height is cleared before each capture.
 * The mutation always runs.
 */
export interface PreserveViewportAnchorOptions {
  readonly holdHeight?: boolean;
}

export function preserveViewportAnchor(
  anchor: HTMLElement | undefined,
  mutate: () => void,
  resolveAfter?: () => HTMLElement | null | undefined,
  options: PreserveViewportAnchorOptions = {},
): void {
  if (anchor === undefined) {
    mutate();
    return;
  }
  const holdHeight = options.holdHeight === true;
  if (holdHeight) {
    anchor.style.minHeight = '';
  }
  const heldHeight = holdHeight ? anchor.offsetHeight : 0;
  const oldTop = anchor.getBoundingClientRect().top;
  mutate();
  if (holdHeight) {
    anchor.style.minHeight = `${heldHeight}px`;
  }
  requestAnimationFrame(() => {
    requestAnimationFrame(() => {
      const measured = resolveAfter?.() ?? anchor;
      if (!measured.isConnected) {
        return;
      }
      const scroller = findScrollAncestor(measured);
      if (scroller === null) {
        return;
      }
      const delta = measured.getBoundingClientRect().top - oldTop;
      if (delta !== 0) {
        scroller.scrollTop += delta;
      }
    });
  });
}

function findScrollAncestor(el: HTMLElement): HTMLElement | null {
  let cur = el.parentElement;
  while (cur !== null) {
    const overflowY = getComputedStyle(cur).overflowY;
    if (overflowY === 'auto' || overflowY === 'scroll') {
      return cur;
    }
    cur = cur.parentElement;
  }
  return null;
}
