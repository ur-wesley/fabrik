import { describe, expect, test } from 'bun:test';
import { createSignal } from 'solid-js';
import { render } from 'solid-js/web';
import { ComboboxField } from './combobox';
import { SelectField, type SelectFieldOption } from './select';

const triggerText = (host: HTMLElement): string => host.querySelector('button')?.textContent ?? '';

// Kobalte's select trigger opens on pointerdown, which happy-dom cannot synthesize
// with a pointerType, so open it through the keyboard path instead.
const openSelect = async (host: HTMLElement): Promise<void> => {
  (host.querySelector('button') as HTMLButtonElement).dispatchEvent(
    new KeyboardEvent('keydown', { key: 'ArrowDown', bubbles: true, cancelable: true }),
  );
  await new Promise((r) => setTimeout(r, 30));
};

const clickOption = async (label: string): Promise<void> => {
  const option = [...document.querySelectorAll('[role="option"]')].find((el) =>
    (el.textContent ?? '').includes(label),
  );
  expect(option).toBeDefined();
  (option as HTMLElement).click();
  await new Promise((r) => setTimeout(r, 30));
};

describe('SelectField and ComboboxField stability', () => {
  test('SelectField does not emit spurious onChange when options array updates', async () => {
    const host = document.createElement('div');
    document.body.appendChild(host);
    const [options, setOptions] = createSignal<readonly SelectFieldOption[]>([
      { value: 'auto', label: 'Auto' },
      { value: 'low', label: 'Low' },
    ]);
    const [value] = createSignal('auto');
    let changes = 0;

    const dispose = render(
      () => (
        <SelectField
          value={value()}
          options={options()}
          onChange={() => {
            changes += 1;
          }}
          aria-label="Test select"
        />
      ),
      host,
    );

    try {
      await Promise.resolve();
      setOptions([
        { value: 'auto', label: 'Auto' },
        { value: 'low', label: 'Low' },
        { value: 'high', label: 'High' },
      ]);
      await new Promise((r) => setTimeout(r, 20));
      expect(changes).toBe(0);
    } finally {
      dispose();
      host.remove();
    }
  });

  test('ComboboxField does not emit spurious onChange when options array updates', async () => {
    const host = document.createElement('div');
    document.body.appendChild(host);
    const [options, setOptions] = createSignal<readonly SelectFieldOption[]>([
      { value: 'm1', label: 'Model 1' },
    ]);
    const [value] = createSignal('m1');
    let changes = 0;

    const dispose = render(
      () => (
        <ComboboxField
          value={value()}
          options={options()}
          onChange={() => {
            changes += 1;
          }}
          aria-label="Test combobox"
        />
      ),
      host,
    );

    try {
      await Promise.resolve();
      setOptions([
        { value: 'm1', label: 'Model 1' },
        { value: 'm2', label: 'Model 2' },
      ]);
      await new Promise((r) => setTimeout(r, 20));
      expect(changes).toBe(0);
    } finally {
      dispose();
      host.remove();
    }
  });

  test('SelectField supports size="sm", pill variant, and invalid state', () => {
    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(
      () => (
        <SelectField
          size="sm"
          variant="pill"
          invalid
          value="auto"
          options={[{ value: 'auto', label: 'Auto' }]}
          onChange={() => {}}
          aria-label="Pill select"
        />
      ),
      host,
    );
    try {
      const trigger = host.querySelector('button');
      expect(trigger).not.toBeNull();
      expect(trigger?.classList.contains('h-control-md')).toBe(true);
      expect(trigger?.classList.contains('rounded-pill')).toBe(true);
      expect(trigger?.classList.contains('border-danger')).toBe(true);
      expect(trigger?.getAttribute('aria-invalid')).toBe('true');
    } finally {
      dispose();
      host.remove();
    }
  });

  test('ComboboxField shows clear button when value is non-empty and clears on click', () => {
    const host = document.createElement('div');
    document.body.appendChild(host);
    const [value, setValue] = createSignal('m1');
    let latest = 'm1';
    const dispose = render(
      () => (
        <ComboboxField
          size="sm"
          value={value()}
          options={[
            { value: 'm1', label: 'Model 1' },
            { value: 'm2', label: 'Model 2' },
          ]}
          onChange={(next) => {
            latest = next;
            setValue(next);
          }}
          aria-label="Clearable combobox"
        />
      ),
      host,
    );
    try {
      const clearBtn = host.querySelector('button[aria-label="Clear selection"]');
      expect(clearBtn).not.toBeNull();
      (clearBtn as HTMLButtonElement).click();
      expect(latest).toBe('');
      expect(host.querySelector('button[aria-label="Clear selection"]')).toBeNull();
    } finally {
      dispose();
      host.remove();
    }
  });
});

describe('SelectField empty-string option value', () => {
  const EMPTY_LABEL = 'Global (inherit)';
  const OPTIONS: readonly SelectFieldOption[] = [
    { value: '', label: EMPTY_LABEL },
    { value: 'agent', label: 'Agent' },
  ];

  test('renders the label of an option whose value is an empty string', async () => {
    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(
      () => (
        <SelectField value="" options={OPTIONS} onChange={() => {}} aria-label="Subagent select" />
      ),
      host,
    );

    try {
      await new Promise((r) => setTimeout(r, 20));
      expect(triggerText(host)).toContain(EMPTY_LABEL);
      expect(triggerText(host)).not.toContain('Select…');
    } finally {
      dispose();
      host.remove();
    }
  });

  test('selecting a non-empty option and back to the empty one round-trips to ""', async () => {
    const host = document.createElement('div');
    document.body.appendChild(host);
    const [value, setValue] = createSignal('');
    const changes: string[] = [];
    const dispose = render(
      () => (
        <SelectField
          value={value()}
          options={OPTIONS}
          onChange={(next) => {
            changes.push(next);
            setValue(next);
          }}
          aria-label="Subagent select"
        />
      ),
      host,
    );

    try {
      await new Promise((r) => setTimeout(r, 20));
      expect(triggerText(host)).toContain(EMPTY_LABEL);

      await openSelect(host);
      await clickOption('Agent');
      expect(changes).toEqual(['agent']);
      expect(triggerText(host)).toContain('Agent');

      await openSelect(host);
      await clickOption(EMPTY_LABEL);
      expect(changes).toEqual(['agent', '']);
      expect(triggerText(host)).toContain(EMPTY_LABEL);
      expect(triggerText(host)).not.toContain('Select…');
    } finally {
      dispose();
      host.remove();
    }
  });

  test('renders the placeholder when the value matches no option', async () => {
    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(
      () => (
        <SelectField
          value="missing"
          options={OPTIONS}
          onChange={() => {}}
          placeholder="Pick a model"
          aria-label="Subagent select"
        />
      ),
      host,
    );

    try {
      await new Promise((r) => setTimeout(r, 20));
      expect(triggerText(host)).toContain('Pick a model');
      expect(triggerText(host)).not.toContain(EMPTY_LABEL);
    } finally {
      dispose();
      host.remove();
    }
  });

  test('falls back to the default placeholder text when none is given', async () => {
    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(
      () => (
        <SelectField
          value="missing"
          options={OPTIONS}
          onChange={() => {}}
          aria-label="Subagent select"
        />
      ),
      host,
    );

    try {
      await new Promise((r) => setTimeout(r, 20));
      expect(triggerText(host)).toContain('Select…');
    } finally {
      dispose();
      host.remove();
    }
  });
});

describe('SelectField and ComboboxField trigger props', () => {
  test('SelectField trigger forwards aria-labelledby and data-testid', () => {
    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(
      () => (
        <SelectField
          value="auto"
          options={[{ value: 'auto', label: 'Auto' }]}
          onChange={() => {}}
          aria-labelledby="effort-label"
          data-testid="effort-select"
        />
      ),
      host,
    );
    try {
      const trigger = host.querySelector('[data-testid="effort-select"]');
      // Kobalte appends its own value id to aria-labelledby, so assert containment.
      expect(trigger?.getAttribute('aria-labelledby')).toContain('effort-label');
    } finally {
      dispose();
      host.remove();
    }
  });

  test('ComboboxField forwards aria-labelledby to the input and data-testid to the trigger', () => {
    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(
      () => (
        <ComboboxField
          value="auto"
          options={[{ value: 'auto', label: 'Auto' }]}
          onChange={() => {}}
          aria-labelledby="model-label"
          data-testid="model-combobox"
        />
      ),
      host,
    );
    try {
      expect(host.querySelector('[data-testid="model-combobox"]')?.tagName).toBe('BUTTON');
      const input = host.querySelector('input[role="combobox"]');
      // Kobalte appends its own part id to aria-labelledby, so assert containment.
      expect(input?.getAttribute('aria-labelledby')).toContain('model-label');
    } finally {
      dispose();
      host.remove();
    }
  });
});
