import { afterEach, describe, expect, test } from 'bun:test';
import { render } from 'solid-js/web';
import { AgentWorkIndicator } from './agent-work-indicator';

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

describe('AgentWorkIndicator', () => {
  test('renders a status region with the default label and sm size', () => {
    const root = mount(() => <AgentWorkIndicator />);
    const el = root.querySelector<HTMLElement>('[role="status"]');
    expect(el).not.toBeNull();
    expect(el?.getAttribute('aria-label')).toBe('Agent working');
    expect(el?.classList.contains('agent-work-indicator')).toBe(true);
    expect(el?.classList.contains('size-4')).toBe(true);
  });

  test('renders core, ring and two orbiting satellites as decorative', () => {
    const root = mount(() => <AgentWorkIndicator />);
    const el = root.querySelector('[role="status"]');
    expect(el?.querySelectorAll('.agent-work-core').length).toBe(1);
    expect(el?.querySelectorAll('.agent-work-ring').length).toBe(1);
    expect(el?.querySelectorAll('.agent-work-sat').length).toBe(2);
    const parts = el?.querySelectorAll('.agent-work-core, .agent-work-ring, .agent-work-orbit');
    expect(parts?.length).toBe(3);
    for (const part of parts ?? []) {
      expect(part.getAttribute('aria-hidden')).toBe('true');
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
});
