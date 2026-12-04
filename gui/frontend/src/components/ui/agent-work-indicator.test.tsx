import { afterEach, describe, expect, test } from 'bun:test';
import { render } from 'solid-js/web';
import {
  AGENT_WORK_VARIANTS,
  AgentWorkIndicator,
  type AgentWorkVariant,
  pickAgentWorkVariant,
} from './agent-work-indicator';

let dispose: (() => void) | undefined;
let host: HTMLElement | undefined;

function mount(view: () => unknown): HTMLElement {
  host = document.createElement('div');
  document.body.appendChild(host);
  dispose = render(view as () => ReturnType<typeof AgentWorkIndicator>, host);
  return host;
}

afterEach(() => {
  dispose?.();
  host?.remove();
  dispose = undefined;
  host = undefined;
});

const VARIANT_PARTS: Readonly<Record<AgentWorkVariant, readonly [string, number][]>> = {
  conveyor: [
    ['.agent-work-box', 3],
    ['.agent-work-belt', 1],
  ],
  gears: [
    ['.agent-work-gear-lg', 1],
    ['.agent-work-gear-sm', 1],
    ['.agent-work-pin', 1],
  ],
  press: [
    ['.agent-work-ram', 1],
    ['.agent-work-part', 1],
    ['.agent-work-spark', 1],
  ],
};

describe('AgentWorkIndicator', () => {
  test('renders a status region with the default label and sm size', () => {
    const root = mount(() => <AgentWorkIndicator />);
    const el = root.querySelector<HTMLElement>('[role="status"]');
    expect(el).not.toBeNull();
    expect(el?.getAttribute('aria-label')).toBe('Agent working');
    expect(el?.classList.contains('agent-work-indicator')).toBe(true);
    expect(el?.classList.contains('size-4')).toBe(true);
  });

  test('renders the variant-specific parts inside one decorative svg', () => {
    for (const variant of AGENT_WORK_VARIANTS) {
      const root = mount(() => <AgentWorkIndicator variant={variant} />);
      const el = root.querySelector('[role="status"]');
      expect(el?.getAttribute('data-variant')).toBe(variant);
      const svgs = el?.querySelectorAll('svg') ?? [];
      expect(svgs.length).toBe(1);
      expect(svgs[0]?.getAttribute('aria-hidden')).toBe('true');
      for (const [selector, count] of VARIANT_PARTS[variant]) {
        expect(el?.querySelectorAll(selector).length).toBe(count);
      }
      dispose?.();
      host?.remove();
    }
  });

  test('maps xs, md and lg sizes', () => {
    const xs = mount(() => <AgentWorkIndicator size="xs" />);
    expect(xs.querySelector('[role="status"]')?.classList.contains('size-3')).toBe(true);
    dispose?.();
    host?.remove();
    const md = mount(() => <AgentWorkIndicator size="md" />);
    expect(md.querySelector('[role="status"]')?.classList.contains('size-5')).toBe(true);
    dispose?.();
    host?.remove();
    const lg = mount(() => <AgentWorkIndicator size="lg" />);
    expect(lg.querySelector('[role="status"]')?.classList.contains('size-6')).toBe(true);
  });

  test('uses a custom label', () => {
    const root = mount(() => <AgentWorkIndicator label="Thinking" />);
    expect(root.querySelector('[role="status"]')?.getAttribute('aria-label')).toBe('Thinking');
  });

  test('class passthrough is applied', () => {
    const root = mount(() => <AgentWorkIndicator class="text-purple" />);
    expect(root.querySelector('[role="status"]')?.classList.contains('text-purple')).toBe(true);
  });

  test('without a variant, data-variant is one of the known variants', () => {
    const root = mount(() => <AgentWorkIndicator />);
    const variant = root.querySelector('[role="status"]')?.getAttribute('data-variant');
    expect(AGENT_WORK_VARIANTS).toContain(variant as AgentWorkVariant);
  });
});

describe('pickAgentWorkVariant', () => {
  test('maps the random range uniformly onto the variants', () => {
    expect(pickAgentWorkVariant(() => 0)).toBe('conveyor');
    expect(pickAgentWorkVariant(() => 0.5)).toBe('gears');
    expect(pickAgentWorkVariant(() => 0.99)).toBe('press');
  });

  test('clamps random() === 1 to the last variant', () => {
    expect(pickAgentWorkVariant(() => 1)).toBe('press');
  });
});
