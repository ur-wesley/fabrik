import { afterEach, describe, expect, test } from 'bun:test';
import { render } from 'solid-js/web';
import { Spinner } from './spinner';

let dispose: (() => void) | undefined;
let host: HTMLElement | undefined;

function mount(view: () => unknown): HTMLElement {
  host = document.createElement('div');
  document.body.appendChild(host);
  dispose = render(view as () => ReturnType<typeof Spinner>, host);
  return host;
}

afterEach(() => {
  dispose?.();
  host?.remove();
  dispose = undefined;
  host = undefined;
});

describe('Spinner', () => {
  test('renders a status region with the default Loading label and sm size', () => {
    const root = mount(() => <Spinner />);
    const el = root.querySelector<HTMLElement>('[role="status"]');
    expect(el).not.toBeNull();
    expect(el?.getAttribute('aria-label')).toBe('Loading');
    expect(el?.classList.contains('i-mdi-loading')).toBe(true);
    expect(el?.classList.contains('animate-spin')).toBe(true);
    expect(el?.classList.contains('motion-reduce:animate-none')).toBe(true);
    expect(el?.classList.contains('size-3.5')).toBe(true);
    expect(el?.classList.contains('text-muted')).toBe(true);
  });

  test('maps xs and md sizes', () => {
    const xs = mount(() => <Spinner size="xs" />);
    expect(xs.querySelector('[role="status"]')?.classList.contains('size-3')).toBe(true);
    host?.remove();
    dispose?.();
    const md = mount(() => <Spinner size="md" />);
    expect(md.querySelector('[role="status"]')?.classList.contains('size-4')).toBe(true);
  });

  test('uses a custom label', () => {
    const root = mount(() => <Spinner label="Saving" />);
    expect(root.querySelector('[role="status"]')?.getAttribute('aria-label')).toBe('Saving');
  });

  test('class passthrough overrides the default colour', () => {
    const root = mount(() => <Spinner class="text-accent" />);
    const el = root.querySelector<HTMLElement>('[role="status"]');
    expect(el?.classList.contains('text-accent')).toBe(true);
    expect(el?.classList.contains('text-muted')).toBe(false);
  });
});
