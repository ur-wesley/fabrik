import { describe, expect, it } from 'bun:test';
import { preserveViewportAnchor } from './scroll-anchor';

function waitFrames(): Promise<void> {
  return new Promise((resolve) => setTimeout(resolve, 50));
}

function fakeRect(el: HTMLElement, tops: { value: number }): void {
  el.getBoundingClientRect = () =>
    ({
      top: tops.value,
      bottom: tops.value + 40,
      left: 0,
      right: 0,
      width: 0,
      height: 40,
      x: 0,
      y: tops.value,
      toJSON: () => ({}),
    }) as DOMRect;
}

function scroller(): HTMLElement {
  const el = document.createElement('div');
  el.style.overflowY = 'auto';
  document.body.appendChild(el);
  el.scrollTop = 800;
  return el;
}

describe('preserveViewportAnchor', () => {
  it('keeps the anchor at the same screen position by adjusting the nearest scroll container', async () => {
    const sc = scroller();
    const anchor = document.createElement('section');
    sc.appendChild(anchor);
    const tops = { value: 120 };
    fakeRect(anchor, tops);

    preserveViewportAnchor(anchor, () => {
      tops.value = 40;
    });
    await waitFrames();

    expect(sc.scrollTop).toBe(720);
    sc.remove();
  });

  it('measures the element returned by resolveAfter for the new top', async () => {
    const sc = scroller();
    const anchor = document.createElement('section');
    sc.appendChild(anchor);
    const oldTops = { value: 120 };
    fakeRect(anchor, oldTops);
    const next = document.createElement('section');
    const nextTops = { value: 40 };
    fakeRect(next, nextTops);

    preserveViewportAnchor(
      anchor,
      () => {
        anchor.remove();
        sc.appendChild(next);
      },
      () => next,
    );
    await waitFrames();

    expect(sc.scrollTop).toBe(720);
    sc.remove();
  });

  it('skips the correction when the measured element is detached', async () => {
    const live = scroller();
    const anchor = document.createElement('section');
    live.appendChild(anchor);
    const anchorTops = { value: 120 };
    fakeRect(anchor, anchorTops);

    // A detached element inside its own scroll container: the guard must
    // stop the correction from reaching that container.
    const detachedScroller = document.createElement('div');
    detachedScroller.style.overflowY = 'auto';
    detachedScroller.scrollTop = 800;
    const detached = document.createElement('section');
    detachedScroller.appendChild(detached);
    fakeRect(detached, { value: 40 });

    preserveViewportAnchor(
      anchor,
      () => {
        anchorTops.value = 40;
      },
      () => detached,
    );
    await waitFrames();

    expect(live.scrollTop).toBe(800);
    expect(detachedScroller.scrollTop).toBe(800);
    live.remove();
  });

  it('runs the mutation and leaves every scroll position alone when there is no scroll ancestor', async () => {
    const parent = document.createElement('div');
    parent.scrollTop = 300;
    const anchor = document.createElement('section');
    parent.appendChild(anchor);
    document.body.appendChild(parent);
    const tops = { value: 120 };
    fakeRect(anchor, tops);
    let ran = false;

    preserveViewportAnchor(anchor, () => {
      ran = true;
      tops.value = 40;
    });
    await waitFrames();

    expect(ran).toBe(true);
    expect(parent.scrollTop).toBe(300);
    expect(document.scrollingElement?.scrollTop ?? 0).toBe(0);
    parent.remove();
  });

  it('runs the mutation when the anchor is undefined', () => {
    let ran = false;
    preserveViewportAnchor(undefined, () => {
      ran = true;
    });
    expect(ran).toBe(true);
  });
});

function fakeHeight(el: HTMLElement, height: () => number): void {
  Object.defineProperty(el, 'offsetHeight', {
    configurable: true,
    get: () => Math.max(height(), Number.parseFloat(el.style.minHeight) || 0),
  });
}

describe('preserveViewportAnchor holdHeight', () => {
  it('sets min-height to the height captured before the mutation', async () => {
    const sc = scroller();
    const anchor = document.createElement('section');
    sc.appendChild(anchor);
    fakeRect(anchor, { value: 120 });
    fakeHeight(anchor, () => 300);

    preserveViewportAnchor(anchor, () => {}, undefined, { holdHeight: true });
    await waitFrames();

    expect(anchor.style.minHeight).toBe('300px');
    sc.remove();
  });

  it('clears the previous min-height before recapturing on the next toggle', async () => {
    const sc = scroller();
    const anchor = document.createElement('section');
    sc.appendChild(anchor);
    fakeRect(anchor, { value: 120 });
    let natural = 300;
    fakeHeight(anchor, () => natural);

    preserveViewportAnchor(anchor, () => {}, undefined, { holdHeight: true });
    expect(anchor.style.minHeight).toBe('300px');

    // The new pane is shorter; the held min-height keeps the card at 300px until the next toggle.
    natural = 200;
    preserveViewportAnchor(anchor, () => {}, undefined, { holdHeight: true });
    await waitFrames();

    expect(anchor.style.minHeight).toBe('200px');
    sc.remove();
  });

  it('leaves min-height alone when holdHeight is not requested', async () => {
    const sc = scroller();
    const anchor = document.createElement('section');
    sc.appendChild(anchor);
    fakeRect(anchor, { value: 120 });
    fakeHeight(anchor, () => 300);

    preserveViewportAnchor(anchor, () => {});
    await waitFrames();

    expect(anchor.style.minHeight).toBe('');
    sc.remove();
  });
});
