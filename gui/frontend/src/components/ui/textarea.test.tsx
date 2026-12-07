import { describe, expect, test } from 'bun:test';
import { createSignal } from 'solid-js';
import { render } from 'solid-js/web';
import { Textarea } from './textarea';

function mount(view: () => unknown): { host: HTMLElement; dispose: () => void } {
  const host = document.createElement('div');
  document.body.appendChild(host);
  const dispose = render(view as () => ReturnType<typeof Textarea>, host);
  return {
    host,
    dispose: () => {
      dispose();
      host.remove();
    },
  };
}

function area(host: HTMLElement): HTMLTextAreaElement {
  const el = host.querySelector('textarea');
  if (el === null) {
    throw new Error('textarea not rendered');
  }
  return el;
}

describe('Textarea primitive', () => {
  test('renders the framed field variant by default', () => {
    const { host, dispose } = mount(() => <Textarea aria-label="Notes" />);
    try {
      const el = area(host);
      expect(el.classList.contains('border-field-line')).toBe(true);
      expect(el.classList.contains('min-h-[76px]')).toBe(true);
      expect(el.classList.contains('resize-y')).toBe(true);
      expect(el.classList.contains('bg-transparent')).toBe(false);
    } finally {
      dispose();
    }
  });

  test('variant="bare" drops the border and fixed min-height for an inherited surface', () => {
    const { host, dispose } = mount(() => <Textarea aria-label="Composer" variant="bare" />);
    try {
      const el = area(host);
      expect(el.classList.contains('bg-transparent')).toBe(true);
      expect(el.classList.contains('border-0')).toBe(true);
      expect(el.classList.contains('resize-none')).toBe(true);
      expect(el.classList.contains('border-field-line')).toBe(false);
      expect(el.classList.contains('min-h-[76px]')).toBe(false);
    } finally {
      dispose();
    }
  });

  test('merges a caller class via cn', () => {
    const { host, dispose } = mount(() => (
      <Textarea aria-label="Sized" class="min-h-24 font-mono" />
    ));
    try {
      const el = area(host);
      expect(el.classList.contains('min-h-24')).toBe(true);
      expect(el.classList.contains('font-mono')).toBe(true);
      expect(el.classList.contains('min-h-[76px]')).toBe(false);
    } finally {
      dispose();
    }
  });

  test('invalid sets aria-invalid and the danger border', () => {
    const [invalid, setInvalid] = createSignal(true);
    const { host, dispose } = mount(() => <Textarea aria-label="Bio" invalid={invalid()} />);
    try {
      const el = area(host);
      expect(el.getAttribute('aria-invalid')).toBe('true');
      expect(el.classList.contains('border-danger')).toBe(true);
      setInvalid(false);
      expect(el.hasAttribute('aria-invalid')).toBe(false);
    } finally {
      dispose();
    }
  });

  test('disabled reaches the native textarea and tracks reactive changes', () => {
    const [disabled, setDisabled] = createSignal(true);
    const { host, dispose } = mount(() => <Textarea aria-label="Locked" disabled={disabled()} />);
    try {
      const el = area(host);
      expect(el.disabled).toBe(true);
      setDisabled(false);
      expect(el.disabled).toBe(false);
    } finally {
      dispose();
    }
  });

  test('controlled value updates flow out through onInput and back in', () => {
    const [value, setValue] = createSignal('');
    const { host, dispose } = mount(() => (
      <Textarea
        aria-label="Draft"
        value={value()}
        onInput={(event) => setValue(event.currentTarget.value)}
      />
    ));
    try {
      const el = area(host);
      el.value = 'hello\nworld';
      el.dispatchEvent(new Event('input', { bubbles: true }));
      // oxlint-disable-next-line solid/reactivity
      expect(value()).toBe('hello\nworld');
      setValue('');
      expect(el.value).toBe('');
    } finally {
      dispose();
    }
  });

  test('forwards rows, name, placeholder, aria attributes and data-testid', () => {
    const { host, dispose } = mount(() => (
      <Textarea
        name="message"
        rows={6}
        placeholder="Write something"
        aria-labelledby="msg-label"
        aria-describedby="msg-help"
        data-testid="message-field"
      />
    ));
    try {
      const el = area(host);
      expect(el.name).toBe('message');
      expect(el.getAttribute('rows')).toBe('6');
      expect(el.placeholder).toBe('Write something');
      expect(el.getAttribute('aria-labelledby')).toBe('msg-label');
      expect(el.getAttribute('aria-describedby')).toBe('msg-help');
      expect(el.getAttribute('data-testid')).toBe('message-field');
    } finally {
      dispose();
    }
  });
});
