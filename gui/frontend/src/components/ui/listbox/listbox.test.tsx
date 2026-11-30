import { describe, expect, test } from 'bun:test';
import { render } from 'solid-js/web';
import { Listbox } from './listbox';

interface Fruit {
  readonly id: string;
  readonly label: string;
}

const FRUITS: readonly Fruit[] = [
  { id: 'apple', label: 'Apple' },
  { id: 'banana', label: 'Banana' },
  { id: 'cherry', label: 'Cherry' },
];

function mount(
  value: string | null,
  onChange: (value: string) => void,
): {
  host: HTMLDivElement;
  dispose: () => void;
} {
  const host = document.createElement('div');
  document.body.appendChild(host);
  const dispose = render(
    () => (
      <Listbox<Fruit>
        options={FRUITS}
        optionValue={(f) => f.id}
        optionTextValue={(f) => f.label}
        value={value}
        onChange={onChange}
        renderItem={(f) => <span>{f.label}</span>}
        aria-label="Fruits"
      />
    ),
    host,
  );
  return {
    host,
    dispose: () => {
      dispose();
      host.remove();
    },
  };
}

describe('Listbox', () => {
  test('renders a listbox with options and marks the selected option', () => {
    const { host, dispose } = mount('banana', () => {});
    try {
      const root = host.querySelector('[role="listbox"]');
      expect(root).not.toBeNull();
      expect(root?.getAttribute('aria-label')).toBe('Fruits');
      const options = host.querySelectorAll('[role="option"]');
      expect(options.length).toBe(3);
      const selected = [...options].filter((o) => o.getAttribute('aria-selected') === 'true');
      expect(selected.length).toBe(1);
      expect(selected[0]?.textContent).toBe('Banana');
    } finally {
      dispose();
    }
  });

  test('grouped options render section headers and skip empty groups', () => {
    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(
      () => (
        <Listbox<Fruit, 'red' | 'yellow' | 'green'>
          groups={[
            { key: 'red', label: 'Red', options: [{ id: 'cherry', label: 'Cherry' }] },
            { key: 'yellow', label: 'Yellow', options: [] },
            { key: 'green', label: 'Green', options: [{ id: 'apple', label: 'Apple' }] },
          ]}
          optionValue={(f) => f.id}
          optionTextValue={(f) => f.label}
          value={null}
          onChange={() => {}}
          renderItem={(f) => <span>{f.label}</span>}
          renderGroupHeader={(_key, label) => <span data-testid="header">{label}</span>}
          aria-label="Grouped"
        />
      ),
      host,
    );
    try {
      const headers = [...host.querySelectorAll('[data-testid="header"]')].map(
        (h) => h.textContent,
      );
      expect(headers).toEqual(['Red', 'Green']);
      expect(host.querySelectorAll('[role="option"]').length).toBe(2);
    } finally {
      dispose();
      host.remove();
    }
  });

  test('ArrowDown then Enter selects the next option and calls onChange', async () => {
    const picked: string[] = [];
    const { host, dispose } = mount('apple', (value) => {
      picked.push(value);
    });
    try {
      const root = host.querySelector<HTMLElement>('[role="listbox"]');
      root?.focus();
      root?.dispatchEvent(new KeyboardEvent('keydown', { key: 'ArrowDown', bubbles: true }));
      await new Promise((r) => setTimeout(r, 0));
      const active = document.activeElement;
      expect(active?.getAttribute('role')).toBe('option');
      active?.dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter', bubbles: true }));
      expect(picked).toEqual(['banana']);
    } finally {
      dispose();
    }
  });
});
