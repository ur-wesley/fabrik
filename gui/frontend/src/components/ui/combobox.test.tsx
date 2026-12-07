import { describe, expect, test } from 'bun:test';
import { createSignal } from 'solid-js';
import { render } from 'solid-js/web';
import { ComboboxField, type ComboboxFieldOption } from './combobox';

const tick = (ms = 0): Promise<void> => new Promise((resolve) => setTimeout(resolve, ms));

const OPTIONS: readonly ComboboxFieldOption[] = [
  { value: 'opus', label: 'Claude Opus' },
  { value: 'sonnet', label: 'Claude Sonnet' },
  { value: 'haiku', label: 'Claude Haiku' },
];

function mount(view: () => unknown): { host: HTMLElement; dispose: () => void } {
  const host = document.createElement('div');
  document.body.appendChild(host);
  const dispose = render(view as () => ReturnType<typeof ComboboxField>, host);
  return {
    host,
    dispose: () => {
      dispose();
      host.remove();
    },
  };
}

function textbox(host: HTMLElement): HTMLInputElement {
  const el = host.querySelector<HTMLInputElement>('input');
  if (el === null) {
    throw new Error('combobox input not rendered');
  }
  return el;
}

function optionTexts(): string[] {
  return Array.from(document.body.querySelectorAll('[role="option"]')).map(
    (el) => el.textContent?.trim() ?? '',
  );
}

async function openListbox(host: HTMLElement): Promise<void> {
  const input = textbox(host);
  input.focus();
  input.dispatchEvent(
    new KeyboardEvent('keydown', { key: 'ArrowDown', bubbles: true, cancelable: true }),
  );
  await tick(10);
}

describe('ComboboxField', () => {
  test('shows the selected option label in the input and a placeholder when empty', () => {
    const { host, dispose } = mount(() => (
      <ComboboxField value="sonnet" options={OPTIONS} onChange={() => {}} aria-label="Model" />
    ));
    try {
      expect(textbox(host).value).toBe('Claude Sonnet');
    } finally {
      dispose();
    }

    const empty = mount(() => (
      <ComboboxField
        value=""
        options={OPTIONS}
        onChange={() => {}}
        aria-label="Model"
        placeholder="Pick a model"
      />
    ));
    try {
      expect(textbox(empty.host).placeholder).toBe('Pick a model');
      expect(textbox(empty.host).value).toBe('');
    } finally {
      empty.dispose();
    }
  });

  test('typing filters the listbox by label or value', async () => {
    const { host, dispose } = mount(() => (
      <ComboboxField value="" options={OPTIONS} onChange={() => {}} aria-label="Model" />
    ));
    try {
      const input = textbox(host);
      input.focus();
      input.value = 'hai';
      input.dispatchEvent(new Event('input', { bubbles: true }));
      await tick(10);
      expect(optionTexts()).toEqual(['Claude Haiku']);
    } finally {
      dispose();
    }
  });

  test('clicking an option calls onChange with its value', async () => {
    const [value, setValue] = createSignal('');
    const changes: string[] = [];
    const { host, dispose } = mount(() => (
      <ComboboxField
        value={value()}
        options={OPTIONS}
        onChange={(next) => {
          changes.push(next);
          setValue(next);
        }}
        aria-label="Model"
      />
    ));
    try {
      await openListbox(host);
      const option = Array.from(
        document.body.querySelectorAll<HTMLElement>('[role="option"]'),
      ).find((el) => el.textContent?.includes('Claude Opus'));
      expect(option).toBeDefined();
      option?.click();
      await tick(10);
      expect(changes).toEqual(['opus']);
    } finally {
      dispose();
    }
  });

  test('keyboard: ArrowDown on the input opens the listbox with every option', async () => {
    const { host, dispose } = mount(() => (
      <ComboboxField value="" options={OPTIONS} onChange={() => {}} aria-label="Model" />
    ));
    try {
      expect(optionTexts()).toEqual([]);
      await openListbox(host);
      expect(optionTexts()).toEqual(['Claude Opus', 'Claude Sonnet', 'Claude Haiku']);
    } finally {
      dispose();
    }
  });

  test('clear button empties the value and reports "" through onChange', () => {
    const [value, setValue] = createSignal('haiku');
    const changes: string[] = [];
    const { host, dispose } = mount(() => (
      <ComboboxField
        value={value()}
        options={OPTIONS}
        onChange={(next) => {
          changes.push(next);
          setValue(next);
        }}
        aria-label="Model"
      />
    ));
    try {
      const clear = host.querySelector<HTMLButtonElement>('button[aria-label="Clear selection"]');
      expect(clear).not.toBeNull();
      clear?.click();
      expect(changes).toEqual(['']);
      expect(host.querySelector('button[aria-label="Clear selection"]')).toBeNull();
    } finally {
      dispose();
    }
  });

  test('no clear button when disabled, when the value is empty, or in ghost variant', () => {
    const cases = [
      <ComboboxField value="" options={OPTIONS} onChange={() => {}} aria-label="A" />,
      <ComboboxField value="opus" disabled options={OPTIONS} onChange={() => {}} aria-label="B" />,
      <ComboboxField
        value="opus"
        variant="ghost"
        options={OPTIONS}
        onChange={() => {}}
        aria-label="C"
      />,
    ];
    for (const node of cases) {
      const { host, dispose } = mount(() => node);
      try {
        expect(host.querySelector('button[aria-label="Clear selection"]')).toBeNull();
      } finally {
        dispose();
      }
    }
  });

  test('disabled reaches the native input', () => {
    const { host, dispose } = mount(() => (
      <ComboboxField value="opus" disabled options={OPTIONS} onChange={() => {}} aria-label="Off" />
    ));
    try {
      expect(textbox(host).disabled).toBe(true);
    } finally {
      dispose();
    }
  });

  test('invalid sets aria-invalid on the input and the danger border on the control', () => {
    const { host, dispose } = mount(() => (
      <ComboboxField value="" invalid options={OPTIONS} onChange={() => {}} aria-label="Bad" />
    ));
    try {
      expect(textbox(host).getAttribute('aria-invalid')).toBe('true');
      const control = textbox(host).parentElement;
      expect(control?.classList.contains('border-danger')).toBe(true);
    } finally {
      dispose();
    }
  });

  test('labels the combobox input and exposes the trigger test hook', () => {
    const { host, dispose } = mount(() => (
      <ComboboxField
        value="opus"
        options={OPTIONS}
        onChange={() => {}}
        aria-label="Model picker"
        aria-labelledby="model-label"
        data-testid="model-combobox"
      />
    ));
    try {
      const trigger = host.querySelector<HTMLElement>('[data-testid="model-combobox"]');
      expect(trigger?.tagName).toBe('BUTTON');
      const input = host.querySelector<HTMLInputElement>('input[role="combobox"]');
      expect(input?.getAttribute('aria-label')).toBe('Model picker');
      // Kobalte may append its own part id to aria-labelledby, so assert containment.
      expect(input?.getAttribute('aria-labelledby')).toContain('model-label');
    } finally {
      dispose();
    }
  });
});
