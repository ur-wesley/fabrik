import { describe, expect, test } from 'bun:test';
import { createSignal } from 'solid-js';
import { render } from 'solid-js/web';
import { Input } from './input';

function mount(view: () => unknown): { host: HTMLElement; dispose: () => void } {
  const host = document.createElement('div');
  document.body.appendChild(host);
  const dispose = render(view as () => ReturnType<typeof Input>, host);
  return {
    host,
    dispose: () => {
      dispose();
      host.remove();
    },
  };
}

function field(host: HTMLElement): HTMLInputElement {
  const el = host.querySelector('input');
  if (el === null) {
    throw new Error('input not rendered');
  }
  return el;
}

describe('Input primitive', () => {
  test('renders a native text input with the shared field surface and md size by default', () => {
    const { host, dispose } = mount(() => <Input aria-label="Name" />);
    try {
      const input = field(host);
      expect(input.type).toBe('text');
      expect(input.classList.contains('border-field-line')).toBe(true);
      expect(input.classList.contains('h-control-lg')).toBe(true);
      expect(input.classList.contains('w-full')).toBe(true);
      expect(input.classList.contains('rounded-control')).toBe(true);
    } finally {
      dispose();
    }
  });

  test('size="sm" swaps the md height token for the compact one', () => {
    const { host, dispose } = mount(() => <Input aria-label="Compact" size="sm" />);
    try {
      const input = field(host);
      expect(input.classList.contains('h-control-md')).toBe(true);
      expect(input.classList.contains('h-control-lg')).toBe(false);
      expect(input.classList.contains('text-xs')).toBe(true);
    } finally {
      dispose();
    }
  });

  test('merges a caller class with the primitive classes via cn', () => {
    const { host, dispose } = mount(() => <Input aria-label="Merged" class="w-24 text-right" />);
    try {
      const input = field(host);
      expect(input.classList.contains('w-24')).toBe(true);
      expect(input.classList.contains('text-right')).toBe(true);
      // tailwind-merge drops the conflicting default width.
      expect(input.classList.contains('w-full')).toBe(false);
    } finally {
      dispose();
    }
  });

  test('invalid sets aria-invalid and the danger border; valid leaves aria-invalid off', () => {
    const [invalid, setInvalid] = createSignal(true);
    const { host, dispose } = mount(() => <Input aria-label="Email" invalid={invalid()} />);
    try {
      const input = field(host);
      expect(input.getAttribute('aria-invalid')).toBe('true');
      expect(input.classList.contains('border-danger')).toBe(true);

      setInvalid(false);
      expect(input.hasAttribute('aria-invalid')).toBe(false);
      expect(input.classList.contains('border-danger')).toBe(false);
    } finally {
      dispose();
    }
  });

  test('disabled reaches the native field and reflects reactive updates', () => {
    const [disabled, setDisabled] = createSignal(true);
    const { host, dispose } = mount(() => <Input aria-label="Locked" disabled={disabled()} />);
    try {
      const input = field(host);
      expect(input.disabled).toBe(true);
      setDisabled(false);
      expect(input.disabled).toBe(false);
    } finally {
      dispose();
    }
  });

  test('reports typed values through onInput and keeps a controlled value in sync', () => {
    const [value, setValue] = createSignal('');
    const seen: string[] = [];
    const { host, dispose } = mount(() => (
      <Input
        aria-label="Search"
        type="search"
        value={value()}
        onInput={(event) => {
          seen.push(event.currentTarget.value);
          setValue(event.currentTarget.value);
        }}
      />
    ));
    try {
      const input = field(host);
      expect(input.getAttribute('type')).toBe('search');
      input.value = 'abc';
      input.dispatchEvent(new Event('input', { bubbles: true }));
      expect(seen).toEqual(['abc']);
      // oxlint-disable-next-line solid/reactivity
      expect(value()).toBe('abc');

      setValue('');
      expect(input.value).toBe('');
    } finally {
      dispose();
    }
  });

  test('forwards id, placeholder, name, and data-testid to the native input', () => {
    const { host, dispose } = mount(() => (
      <Input
        id="user-name"
        name="username"
        placeholder="Your name"
        aria-describedby="hint"
        data-testid="name-input"
      />
    ));
    try {
      const input = field(host);
      expect(input.id).toBe('user-name');
      expect(input.name).toBe('username');
      expect(input.placeholder).toBe('Your name');
      expect(input.getAttribute('aria-describedby')).toBe('hint');
      expect(input.getAttribute('data-testid')).toBe('name-input');
    } finally {
      dispose();
    }
  });

  test('range inputs skip the text field surface and use the accent styling', () => {
    const { host, dispose } = mount(() => (
      <Input type="range" aria-label="Volume" min={0} max={10} />
    ));
    try {
      const input = field(host);
      expect(input.getAttribute('type')).toBe('range');
      expect(input.classList.contains('accent-accent')).toBe(true);
      expect(input.classList.contains('border-field-line')).toBe(false);
    } finally {
      dispose();
    }
  });

  test('does not render the editable context menu for unsupported types', () => {
    const { host, dispose } = mount(() => <Input type="color" aria-label="Colour" />);
    try {
      expect(field(host).getAttribute('type')).toBe('color');
      expect(host.querySelector('[role="menu"]')).toBeNull();
    } finally {
      dispose();
    }
  });
});
