import { describe, expect, test } from 'bun:test';
import { render } from 'solid-js/web';
import { SectionLabel } from './section-label';

function mount(view: () => unknown): { host: HTMLElement; dispose: () => void } {
  const host = document.createElement('div');
  document.body.appendChild(host);
  const dispose = render(view as () => ReturnType<typeof SectionLabel>, host);
  return {
    host,
    dispose: () => {
      dispose();
      host.remove();
    },
  };
}

describe('SectionLabel primitive', () => {
  test('defaults to an h3 with the label typography and no margin', () => {
    const { host, dispose } = mount(() => <SectionLabel>Recent</SectionLabel>);
    try {
      const el = host.firstElementChild;
      expect(el?.tagName).toBe('H3');
      expect(el?.textContent).toBe('Recent');
      expect(el?.classList.contains('text-label')).toBe(true);
      expect(el?.classList.contains('m-0')).toBe(true);
    } finally {
      dispose();
    }
  });

  test.each([
    ['h2', 'H2'],
    ['h4', 'H4'],
    ['h5', 'H5'],
    ['p', 'P'],
  ] as const)('as="%s" renders a %s element', (as, tag) => {
    const { host, dispose } = mount(() => <SectionLabel as={as}>Label</SectionLabel>);
    try {
      expect(host.firstElementChild?.tagName).toBe(tag);
    } finally {
      dispose();
    }
  });

  test('merges a caller class and forwards id and aria attributes', () => {
    const { host, dispose } = mount(() => (
      <SectionLabel class="text-accent" id="section-recent" aria-level={2} data-testid="label">
        Recent
      </SectionLabel>
    ));
    try {
      const el = host.firstElementChild;
      expect(el?.classList.contains('text-accent')).toBe(true);
      expect(el?.classList.contains('text-label')).toBe(true);
      expect(el?.id).toBe('section-recent');
      expect(el?.getAttribute('aria-level')).toBe('2');
      expect(el?.getAttribute('data-testid')).toBe('label');
    } finally {
      dispose();
    }
  });
});
