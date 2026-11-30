import { describe, expect, test } from 'bun:test';
import { Popper } from '@kobalte/core/popper';
import { createSignal } from 'solid-js';
import { render } from 'solid-js/web';
import {
  TOOLTIP_CONTENT_CLASS,
  TOOLTIP_COOLDOWN_MS,
  TOOLTIP_OPEN_DELAY_MS,
  Tooltip,
  resolveTooltipFlip,
  tooltipCoordinator,
} from './index';

interface PlacementCheckOptions {
  readonly viewportWidth: number;
  readonly viewportHeight: number;
  readonly anchor: {
    readonly x: number;
    readonly y: number;
    readonly width: number;
    readonly height: number;
  };
  readonly tooltipWidth: number;
  readonly tooltipHeight: number;
}

async function measureTooltipPlacement(
  opts: PlacementCheckOptions,
): Promise<{ readonly placement: string | undefined; readonly transform: string }> {
  const host = document.createElement('div');
  document.body.appendChild(host);
  const [anchorEl, setAnchorEl] = createSignal<HTMLElement | undefined>(undefined);
  const [contentEl, setContentEl] = createSignal<HTMLElement | undefined>(undefined);
  const placements: string[] = [];

  const origWidth = document.documentElement.clientWidth;
  const origHeight = document.documentElement.clientHeight;
  Object.defineProperty(document.documentElement, 'clientWidth', {
    configurable: true,
    value: opts.viewportWidth,
  });
  Object.defineProperty(document.documentElement, 'clientHeight', {
    configurable: true,
    value: opts.viewportHeight,
  });

  const dispose = render(
    () => (
      <Popper
        anchorRef={anchorEl}
        contentRef={contentEl}
        placement="left"
        gutter={6}
        overflowPadding={8}
        overlap
        flip={resolveTooltipFlip('left', undefined)}
        getAnchorRect={() => opts.anchor}
        onCurrentPlacementChange={(next) => placements.push(next)}
      >
        <button ref={setAnchorEl} type="button">
          Model
        </button>
        <Popper.Positioner
          ref={(el) => {
            Object.defineProperty(el, 'offsetWidth', {
              configurable: true,
              value: opts.tooltipWidth,
            });
            Object.defineProperty(el, 'offsetHeight', {
              configurable: true,
              value: opts.tooltipHeight,
            });
            el.getBoundingClientRect = () =>
              new DOMRect(0, 0, opts.tooltipWidth, opts.tooltipHeight);
          }}
        >
          <div ref={setContentEl}>anthropic · claude</div>
        </Popper.Positioner>
      </Popper>
    ),
    host,
  );

  try {
    await new Promise((resolve) => setTimeout(resolve, 25));
    const positioner = host.querySelector<HTMLElement>('[data-popper-positioner]');
    return {
      placement: placements.at(-1),
      transform: positioner?.style.transform ?? '',
    };
  } finally {
    dispose();
    host.remove();
    Object.defineProperty(document.documentElement, 'clientWidth', {
      configurable: true,
      value: origWidth,
    });
    Object.defineProperty(document.documentElement, 'clientHeight', {
      configurable: true,
      value: origHeight,
    });
  }
}

// NOTE: content is not opened in these tests. Kobalte's focus-restore timer fires after
// unmount and trips happy-dom's Event realm check, which leaks into other test files.
describe('Tooltip', () => {
  test('uses one cold open delay and a warm cool-down window between tooltips', () => {
    expect(TOOLTIP_OPEN_DELAY_MS).toBe(400);
    expect(TOOLTIP_COOLDOWN_MS).toBe(500);
  });

  test('Tooltip instances share Linear-style warm-up and cool-down through tooltipCoordinator', async () => {
    tooltipCoordinator.reset();
    const host = document.createElement('div');
    document.body.appendChild(host);
    const transitions: string[] = [];

    const dispose = render(
      () => (
        <div>
          <Tooltip
            content="First"
            delay={30}
            onOpenChange={(next) => transitions.push(`a:${String(next)}`)}
          >
            <button type="button">First</button>
          </Tooltip>
          <Tooltip
            content="Second"
            delay={30}
            onOpenChange={(next) => transitions.push(`b:${String(next)}`)}
          >
            <button type="button">Second</button>
          </Tooltip>
        </div>
      ),
      host,
    );

    try {
      const triggers = host.querySelectorAll<HTMLElement>('span');
      const first = triggers[0];
      const second = triggers[1];
      expect(first).toBeDefined();
      expect(second).toBeDefined();

      // Hover first: waits delay before opening.
      first?.dispatchEvent(new Event('pointerenter', { bubbles: true }));
      expect(transitions).toEqual([]);
      await new Promise((resolve) => setTimeout(resolve, 45));
      expect(transitions).toEqual(['a:true']);

      // Sweep directly to second: closes first and opens second immediately (0ms).
      second?.dispatchEvent(new Event('pointerenter', { bubbles: true }));
      expect(transitions).toEqual(['a:true', 'a:false', 'b:true']);

      // Close second cleanly before unmount so no focus-restore timers remain.
      second?.click();
      await new Promise((resolve) => setTimeout(resolve, 10));
    } finally {
      dispose();
      host.remove();
      tooltipCoordinator.reset();
    }
  });

  test('content uses the floating surface, floating radius and meta text', () => {
    for (const token of [
      'surface-floating',
      'rounded-floating',
      'text-meta',
      'text-fg',
      'max-w-xs',
    ]) {
      expect(TOOLTIP_CONTENT_CLASS).toContain(token);
    }
  });

  test('wraps children in a span trigger without a native title', () => {
    const host = document.createElement('div');
    document.body.appendChild(host);

    const dispose = render(
      () => (
        <Tooltip content="Open file">
          <button type="button">Open</button>
        </Tooltip>
      ),
      host,
    );

    try {
      const trigger = host.firstElementChild;
      expect(trigger?.tagName).toBe('SPAN');
      expect(trigger?.querySelector('button')).not.toBeNull();
      expect(host.querySelector('[title]')).toBeNull();
    } finally {
      dispose();
      host.remove();
    }
  });

  test('button triggers take the button element and its attributes', () => {
    const host = document.createElement('div');
    document.body.appendChild(host);

    const dispose = render(
      () => (
        <Tooltip content="Save" triggerAs="button" triggerProps={{ 'aria-label': 'Save draft' }}>
          <span>S</span>
        </Tooltip>
      ),
      host,
    );

    try {
      const trigger = host.querySelector('button');
      expect(trigger).not.toBeNull();
      expect(trigger?.getAttribute('aria-label')).toBe('Save draft');
      expect(trigger?.getAttribute('title')).toBeNull();
    } finally {
      dispose();
      host.remove();
    }
  });

  test('resolveTooltipFlip keeps horizontal and vertical tooltips viewport-aware by default', () => {
    expect(resolveTooltipFlip('left', undefined)).toBe('right top bottom');
    expect(resolveTooltipFlip('left-start', undefined)).toBe('right top bottom');
    expect(resolveTooltipFlip('right', undefined)).toBe('left top bottom');
    expect(resolveTooltipFlip('top', undefined)).toBe('bottom left right');
    expect(resolveTooltipFlip('bottom', undefined)).toBe('top left right');
    expect(resolveTooltipFlip(undefined, undefined)).toBe('top left right');
    expect(resolveTooltipFlip('left', false)).toBe(false);
    expect(resolveTooltipFlip('left', 'bottom top')).toBe('bottom top');
  });

  test('left placement with resolveTooltipFlip and overlap stays inside the viewport', async () => {
    // Trigger on far left of window: left overflows, flips to right.
    const leftEdge = await measureTooltipPlacement({
      viewportWidth: 400,
      viewportHeight: 300,
      anchor: { x: 10, y: 120, width: 140, height: 28 },
      tooltipWidth: 180,
      tooltipHeight: 28,
    });
    expect(leftEdge.placement).toBe('right');

    // Narrow pane where neither left nor right fits: falls back to top/bottom inside viewport.
    const narrowBothSides = await measureTooltipPlacement({
      viewportWidth: 360,
      viewportHeight: 300,
      anchor: { x: 80, y: 120, width: 200, height: 28 },
      tooltipWidth: 220,
      tooltipHeight: 28,
    });
    expect(narrowBothSides.placement === 'top' || narrowBothSides.placement === 'bottom').toBe(
      true,
    );

    // Extreme tiny viewport: overlap shifts coordinates to stay within 8px padding.
    const cramped = await measureTooltipPlacement({
      viewportWidth: 260,
      viewportHeight: 90,
      anchor: { x: 10, y: 20, width: 240, height: 40 },
      tooltipWidth: 220,
      tooltipHeight: 28,
    });
    const match = /translate3d\((-?\d+)px,\s*(-?\d+)px/.exec(cramped.transform);
    expect(match).not.toBeNull();
    const x = Number(match?.[1]);
    const y = Number(match?.[2]);
    expect(x).toBeGreaterThanOrEqual(8);
    expect(x + 220).toBeLessThanOrEqual(252);
    expect(y).toBeGreaterThanOrEqual(8);
    expect(y + 28).toBeLessThanOrEqual(82);
  });
});
