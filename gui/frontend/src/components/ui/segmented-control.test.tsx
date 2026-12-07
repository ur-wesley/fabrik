import { describe, expect, test } from 'bun:test';
import { createSignal } from 'solid-js';
import { render } from 'solid-js/web';
import { SegmentedControl, type SegmentedControlOption } from './segmented-control';

const OPTIONS: readonly SegmentedControlOption[] = [
  { value: 'list', label: 'List' },
  { value: 'board', label: 'Board' },
  { value: 'graph', label: 'Graph', disabled: true },
];

function mount(view: () => unknown): { host: HTMLElement; dispose: () => void } {
  const host = document.createElement('div');
  document.body.appendChild(host);
  const dispose = render(view as () => ReturnType<typeof SegmentedControl>, host);
  return {
    host,
    dispose: () => {
      dispose();
      host.remove();
    },
  };
}

function itemFor(host: HTMLElement, label: string): HTMLElement | undefined {
  return Array.from(host.querySelectorAll<HTMLElement>('div.rounded-control')).find(
    (el) => el.textContent === label,
  );
}

describe('SegmentedControl', () => {
  test('renders one radio per option and marks the controlled value as checked', () => {
    const { host, dispose } = mount(() => (
      <SegmentedControl
        options={OPTIONS}
        value="board"
        onChange={() => undefined}
        aria-label="View"
      />
    ));
    try {
      const radios = host.querySelectorAll('input[type="radio"]');
      expect(radios.length).toBe(3);
      expect(host.textContent).toContain('List');
      expect(host.textContent).toContain('Board');
      const checked = host.querySelector('[data-checked]');
      expect(checked?.textContent).toBe('Board');
      expect(host.querySelector('[role="radiogroup"], [role="group"]')).not.toBeNull();
    } finally {
      dispose();
    }
  });

  test('calls onChange when an unselected option is clicked', () => {
    const [value, setValue] = createSignal('list');
    let latest: string | undefined;
    const { host, dispose } = mount(() => (
      <SegmentedControl
        options={OPTIONS}
        value={value()}
        onChange={(next) => {
          latest = next;
          setValue(next);
        }}
      />
    ));
    try {
      const board = itemFor(host, 'Board');
      expect(board).toBeDefined();
      board?.click();
      expect(latest).toBe('board');
      expect(host.querySelector('[data-checked]')?.textContent).toBe('Board');
    } finally {
      dispose();
    }
  });

  test('does not select a disabled option', () => {
    let latest: string | undefined;
    const { host, dispose } = mount(() => (
      <SegmentedControl
        options={OPTIONS}
        value="list"
        onChange={(next) => {
          latest = next;
        }}
      />
    ));
    try {
      itemFor(host, 'Graph')?.click();
      expect(latest).toBeUndefined();
    } finally {
      dispose();
    }
  });

  test('applies the md and sm control heights', () => {
    const { host, dispose } = mount(() => (
      <div>
        <SegmentedControl options={OPTIONS} value="list" onChange={() => undefined} size="sm" />
      </div>
    ));
    try {
      expect(host.querySelector('.h-control-sm')).not.toBeNull();
      expect(host.querySelector('.h-control-md')).toBeNull();
    } finally {
      dispose();
    }
  });

  test('fullWidth stretches the root and every item, and the sliding thumb uses the segment token', () => {
    const { host, dispose } = mount(() => (
      <SegmentedControl
        options={OPTIONS}
        value="board"
        onChange={() => undefined}
        fullWidth
        aria-label="View"
      />
    ));
    try {
      const root = host.querySelector<HTMLElement>('[role="radiogroup"], [role="group"]');
      expect(root?.classList.contains('w-full')).toBe(true);
      for (const label of ['List', 'Board', 'Graph']) {
        const item = itemFor(host, label)?.parentElement;
        expect(item?.classList.contains('flex-1')).toBe(true);
      }
      const checked = host.querySelector('[data-checked]');
      expect(checked?.textContent).toBe('Board');
      const thumb = root?.querySelector<HTMLElement>(':scope > [role="presentation"]');
      expect(thumb?.className).toContain('bg-segment-active');
      expect(itemFor(host, 'Board')?.className).not.toContain('bg-segment-active');
    } finally {
      dispose();
    }
  });

  test('omits the sliding thumb when no option matches the value', () => {
    const { host, dispose } = mount(() => (
      <SegmentedControl
        options={OPTIONS}
        value="missing"
        onChange={() => undefined}
        aria-label="View"
      />
    ));
    try {
      const root = host.querySelector<HTMLElement>('[role="radiogroup"], [role="group"]');
      expect(root?.querySelector(':scope > [role="presentation"]')).toBeNull();
    } finally {
      dispose();
    }
  });
});
