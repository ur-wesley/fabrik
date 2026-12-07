import { describe, expect, test } from 'bun:test';
import { createSignal } from 'solid-js';
import { render } from 'solid-js/web';
import { Switch } from './switch';

function mount(view: () => unknown): { host: HTMLElement; dispose: () => void } {
  const host = document.createElement('div');
  document.body.appendChild(host);
  const dispose = render(view as () => ReturnType<typeof Switch>, host);
  return {
    host,
    dispose: () => {
      dispose();
      host.remove();
    },
  };
}

describe('Switch primitive', () => {
  test('toggles controlled state on click and renders the label as text', () => {
    const [checked, setChecked] = createSignal(false);
    let latest: boolean | undefined;
    const { host, dispose } = mount(() => (
      <Switch
        checked={checked()}
        onChange={(next) => {
          latest = next;
          setChecked(next);
        }}
        label="Calm sounds"
        description="Gentle chimes"
      />
    ));
    try {
      const input = host.querySelector('input[type="checkbox"]') as HTMLInputElement | null;
      expect(input).not.toBeNull();
      expect(input?.checked).toBe(false);
      expect(host.textContent).toContain('Calm sounds');
      expect(host.textContent).toContain('Gentle chimes');

      input?.click();
      expect(latest).toBe(true);
      // oxlint-disable-next-line solid/reactivity
      expect(checked()).toBe(true);
      expect(input?.checked).toBe(true);
    } finally {
      dispose();
    }
  });

  test('toggles when the label text is clicked', () => {
    const [checked, setChecked] = createSignal(false);
    const { host, dispose } = mount(() => (
      <Switch checked={checked()} onChange={setChecked} label="Desktop notifications" />
    ));
    try {
      const label = Array.from(host.querySelectorAll('label')).find((el) =>
        el.textContent?.includes('Desktop notifications'),
      ) as HTMLLabelElement | undefined;
      expect(label).toBeDefined();
      label?.click();
      // oxlint-disable-next-line solid/reactivity
      expect(checked()).toBe(true);
    } finally {
      dispose();
    }
  });

  test('toggles with the keyboard Space key on the focused input', () => {
    const [checked, setChecked] = createSignal(false);
    const { host, dispose } = mount(() => (
      <Switch checked={checked()} onChange={setChecked} aria-label="Only when unfocused" />
    ));
    try {
      const input = host.querySelector('input[type="checkbox"]') as HTMLInputElement;
      expect(input.getAttribute('aria-label')).toBe('Only when unfocused');
      input.focus();
      expect(document.activeElement).toBe(input);
      // Native checkboxes toggle on Space: keydown is inert, keyup fires click.
      input.dispatchEvent(new KeyboardEvent('keydown', { key: ' ', bubbles: true }));
      input.dispatchEvent(new KeyboardEvent('keyup', { key: ' ', bubbles: true }));
      // oxlint-disable-next-line solid/reactivity
      expect(checked()).toBe(true);
    } finally {
      dispose();
    }
  });

  test('disabled switch does not toggle and is marked disabled', () => {
    const [checked, setChecked] = createSignal(false);
    let calls = 0;
    const { host, dispose } = mount(() => (
      <Switch
        disabled
        checked={checked()}
        onChange={(next) => {
          calls += 1;
          setChecked(next);
        }}
        label="Locked"
      />
    ));
    try {
      const input = host.querySelector('input[type="checkbox"]') as HTMLInputElement;
      expect(input.disabled).toBe(true);
      input.click();
      expect(calls).toBe(0);
      // oxlint-disable-next-line solid/reactivity
      expect(checked()).toBe(false);
      expect(host.firstElementChild?.className).toContain('cursor-not-allowed');
    } finally {
      dispose();
    }
  });

  test('centers the thumb symmetrically and animates via data-checked state', () => {
    const [checked, setChecked] = createSignal(false);
    const { host, dispose } = mount(() => (
      <Switch checked={checked()} onChange={setChecked} aria-label="Animated switch" size="md" />
    ));
    try {
      const control = host.querySelector('[id$="-control"]') as HTMLElement | null;
      const thumb = host.querySelector('[id$="-thumb"]') as HTMLElement | null;
      const input = host.querySelector('input[type="checkbox"]') as HTMLInputElement | null;
      expect(control).not.toBeNull();
      expect(thumb).not.toBeNull();

      expect(control?.className).toContain('items-center');
      expect(control?.className).toContain('p-px');
      expect(control?.className).toContain('transition-base');
      expect(control?.hasAttribute('data-checked')).toBe(false);

      expect(thumb?.className).not.toContain('absolute');
      expect(thumb?.className).not.toContain('top-0.5');
      expect(thumb?.className).not.toContain('left-0.5');
      expect(thumb?.className).toContain('translate-x-0');
      expect(thumb?.className).toContain('data-[checked]:translate-x-4');
      expect(thumb?.className).toContain('transition-base');
      expect(thumb?.hasAttribute('data-checked')).toBe(false);

      input?.click();
      expect(control?.hasAttribute('data-checked')).toBe(true);
      expect(thumb?.hasAttribute('data-checked')).toBe(true);
    } finally {
      dispose();
    }
  });

  test('forwards name, required, and invalid state to the form control', () => {
    const [checked, setChecked] = createSignal(false);
    const { host, dispose } = mount(() => (
      <Switch
        checked={checked()}
        onChange={setChecked}
        name="notifications"
        required
        invalid
        aria-label="Required"
      />
    ));
    try {
      const input = host.querySelector('input[type="checkbox"]') as HTMLInputElement;
      expect(input.name).toBe('notifications');
      expect(input.required).toBe(true);
      expect(input.getAttribute('aria-invalid')).toBe('true');
      const control = host.querySelector('[id$="-control"]') as HTMLElement;
      expect(control.className).toContain('border-danger');
    } finally {
      dispose();
    }
  });

  test('forwards aria relationships and data-testid to the input', () => {
    const { host, dispose } = mount(() => (
      <Switch
        checked={false}
        aria-labelledby="heading-id"
        aria-describedby="help-id"
        data-testid="sound-switch"
      />
    ));
    try {
      const input = host.querySelector('input[type="checkbox"]') as HTMLInputElement;
      expect(input.getAttribute('aria-labelledby')).toBe('heading-id');
      expect(input.getAttribute('aria-describedby')).toBe('help-id');
      expect(input.getAttribute('data-testid')).toBe('sound-switch');
    } finally {
      dispose();
    }
  });

  test('supports the lg size with matching track, thumb, and travel tokens', () => {
    const { host, dispose } = mount(() => <Switch checked={false} aria-label="Large" size="lg" />);
    try {
      const control = host.querySelector('[id$="-control"]') as HTMLElement;
      const thumb = host.querySelector('[id$="-thumb"]') as HTMLElement;
      expect(control.className).toContain('h-6');
      expect(control.className).toContain('w-11');
      expect(thumb.className).toContain('size-5');
      expect(thumb.className).toContain('data-[checked]:translate-x-5');
    } finally {
      dispose();
    }
  });
});
