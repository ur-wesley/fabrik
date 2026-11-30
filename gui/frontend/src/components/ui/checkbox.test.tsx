import { describe, expect, test } from 'bun:test';
import { createSignal } from 'solid-js';
import { render } from 'solid-js/web';
import { Checkbox } from './checkbox';

describe('Checkbox primitive', () => {
  test('toggles controlled state and exposes Cupertino styling', () => {
    const host = document.createElement('div');
    document.body.appendChild(host);
    const [checked, setChecked] = createSignal(false);
    let latest = false;
    const dispose = render(
      () => (
        <Checkbox
          size="sm"
          checked={checked()}
          onChange={(next) => {
            latest = next;
            setChecked(next);
          }}
          label="Filter to current project"
        />
      ),
      host,
    );
    try {
      const input = host.querySelector('input[type="checkbox"]') as HTMLInputElement | null;
      expect(input).not.toBeNull();
      expect(input?.checked).toBe(false);
      expect(input?.getAttribute('aria-checked')).toBeNull();
      expect(host.textContent).toContain('Filter to current project');

      input?.click();
      expect(latest).toBe(true);
      expect(input?.checked).toBe(true);
    } finally {
      dispose();
      host.remove();
    }
  });

  test('supports indeterminate, uncontrolled, and disabled states', () => {
    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(
      () => (
        <div>
          <Checkbox defaultChecked label="Uncontrolled" />
          <Checkbox indeterminate aria-label="Mixed" />
          <Checkbox disabled checked={false} label="Locked" />
        </div>
      ),
      host,
    );
    try {
      const inputs = Array.from(
        host.querySelectorAll('input[type="checkbox"]'),
      ) as HTMLInputElement[];
      expect(inputs).toHaveLength(3);
      expect(inputs[0]?.checked).toBe(true);
      inputs[0]?.click();
      expect(inputs[0]?.checked).toBe(false);

      expect(inputs[1]?.indeterminate).toBe(true);
      expect(inputs[1]?.getAttribute('aria-checked')).toBeNull();
      expect(inputs[2]?.disabled).toBe(true);
    } finally {
      dispose();
      host.remove();
    }
  });

  test('exposes indeterminate as the DOM property, not aria-checked', () => {
    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(() => <Checkbox indeterminate aria-label="Mixed" />, host);
    try {
      const input = host.querySelector('input[type="checkbox"]') as HTMLInputElement | null;
      expect(input).not.toBeNull();
      expect(input?.indeterminate).toBe(true);
      expect(input?.hasAttribute('aria-checked')).toBe(false);
    } finally {
      dispose();
      host.remove();
    }
  });

  test('disabled checkbox keeps its title tooltip and is not pointer-events-none', () => {
    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(
      () => <Checkbox disabled title="Needs an anchor first" label="Locked" />,
      host,
    );
    try {
      const label = host.querySelector('label') as HTMLLabelElement | null;
      expect(label).not.toBeNull();
      expect(label?.getAttribute('title')).toBe('Needs an anchor first');
      expect(label?.classList.contains('pointer-events-none')).toBe(false);
      expect(label?.classList.contains('cursor-not-allowed')).toBe(true);
    } finally {
      dispose();
      host.remove();
    }
  });
});
