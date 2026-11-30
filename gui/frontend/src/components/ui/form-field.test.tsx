import { describe, expect, test } from 'bun:test';
import { createSignal } from 'solid-js';
import { render } from 'solid-js/web';
import { FormField } from './form-field';

describe('FormField accessibility', () => {
  test('render prop control gets an id matching label[for]', () => {
    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(
      () => <FormField label="Title">{(f) => <input id={f.id} />}</FormField>,
      host,
    );
    try {
      const input = host.querySelector('input');
      const label = host.querySelector('label');
      expect(input?.id).toBeTruthy();
      expect(label?.getAttribute('for')).toBe(input?.id);
    } finally {
      dispose();
      host.remove();
    }
  });

  test('describedBy points to helper, then to error, and error has role alert', () => {
    const host = document.createElement('div');
    document.body.appendChild(host);
    const [error, setError] = createSignal<string | null>(null);
    const dispose = render(
      () => (
        <FormField label="Title" helper="Use a short name" error={error()}>
          {(f) => <input id={f.id} aria-describedby={f.describedBy} />}
        </FormField>
      ),
      host,
    );
    try {
      const input = host.querySelector('input');
      const helper = host.querySelector('p:not([role])');
      expect(helper?.textContent).toBe('Use a short name');
      expect(input?.getAttribute('aria-describedby')).toBe(helper?.id ?? '');
      expect(helper?.id).toBeTruthy();

      setError('Required');
      const alert = host.querySelector('[role="alert"]');
      expect(alert?.textContent).toBe('Required');
      expect(alert?.id).toBeTruthy();
      expect(input?.getAttribute('aria-describedby')).toBe(alert?.id ?? '');
      expect(host.querySelector('input')).toBe(input);
    } finally {
      dispose();
      host.remove();
    }
  });

  test('describedBy is undefined and invalid is false without helper or error', () => {
    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(
      () => (
        <FormField label="Title">
          {(f) => (
            <input
              id={f.id}
              aria-describedby={f.describedBy}
              data-invalid={f.invalid ? 'true' : 'false'}
            />
          )}
        </FormField>
      ),
      host,
    );
    try {
      const input = host.querySelector('input');
      expect(input?.hasAttribute('aria-describedby')).toBe(false);
      expect(input?.getAttribute('data-invalid')).toBe('false');
    } finally {
      dispose();
      host.remove();
    }
  });
});
