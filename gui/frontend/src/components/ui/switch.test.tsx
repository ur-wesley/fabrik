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
});
