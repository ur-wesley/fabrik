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

  test('keeps the mark mounted and scales it in and out with the checked state', () => {
    const host = document.createElement('div');
    document.body.appendChild(host);
    const [checked, setChecked] = createSignal(false);
    const dispose = render(() => <Checkbox checked={checked()} aria-label="Mark" />, host);
    try {
      const mark = host.querySelector('span[aria-hidden="true"]');
      expect(mark?.classList.contains('i-mdi-check')).toBe(true);
      expect(mark?.classList.contains('opacity-0')).toBe(true);
      setChecked(true);
      expect(host.querySelector('span[aria-hidden="true"]')).toBe(mark);
      expect(mark?.classList.contains('opacity-100')).toBe(true);
      expect(mark?.classList.contains('scale-100')).toBe(true);
    } finally {
      dispose();
      host.remove();
    }
  });

  test('forwards accessibility and test attributes to the native input', () => {
    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(
      () => (
        <Checkbox
          aria-labelledby="heading-id"
          aria-describedby="help-id"
          data-testid="feature-toggle"
        />
      ),
      host,
    );
    try {
      const input = host.querySelector('input[type="checkbox"]') as HTMLInputElement | null;
      expect(input?.getAttribute('aria-labelledby')).toBe('heading-id');
      expect(input?.getAttribute('aria-describedby')).toBe('help-id');
      expect(input?.getAttribute('data-testid')).toBe('feature-toggle');
    } finally {
      dispose();
      host.remove();
    }
  });

  test('invokes a callback ref with the native input', () => {
    const host = document.createElement('div');
    document.body.appendChild(host);
    const refs: HTMLInputElement[] = [];
    const dispose = render(
      () => (
        <Checkbox
          aria-label="Ref target"
          ref={(el) => {
            refs.push(el);
          }}
        />
      ),
      host,
    );
    try {
      const input = host.querySelector<HTMLInputElement>('input[type="checkbox"]');
      expect(input).not.toBeNull();
      expect(refs).toHaveLength(1);
      expect(refs[0]).toBe(input as HTMLInputElement);
    } finally {
      dispose();
      host.remove();
    }
  });

  test('renders label and description with the shared Switch text tokens', () => {
    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(() => <Checkbox label="Sync" description="Keeps tabs aligned" />, host);
    try {
      const label = Array.from(host.querySelectorAll('span')).find(
        (el) => el.textContent === 'Sync',
      );
      const description = Array.from(host.querySelectorAll('span')).find(
        (el) => el.textContent === 'Keeps tabs aligned',
      );
      expect(label?.classList.contains('text-body')).toBe(true);
      expect(label?.classList.contains('text-xs')).toBe(false);
      expect(description?.classList.contains('text-meta')).toBe(true);
      expect(description?.classList.contains('text-xs')).toBe(false);
    } finally {
      dispose();
      host.remove();
    }
  });
});
