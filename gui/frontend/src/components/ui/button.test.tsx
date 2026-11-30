import { describe, expect, test } from 'bun:test';
import { For, createSignal } from 'solid-js';
import { render } from 'solid-js/web';
import { Button, splitLayoutClasses } from './button';

describe('splitLayoutClasses', () => {
  test('moves width, flex sizing, grid placement and self alignment into layout', () => {
    expect(splitLayoutClasses('w-full flex-1 text-sm')).toEqual({
      layout: 'w-full flex-1',
      rest: 'text-sm',
    });
    expect(splitLayoutClasses('min-w-0 max-w-64 shrink-0 grow self-start')).toEqual({
      layout: 'min-w-0 max-w-64 shrink-0 grow self-start',
      rest: '',
    });
    expect(splitLayoutClasses('col-span-2 row-span-3 justify-self-end flex-auto')).toEqual({
      layout: 'col-span-2 row-span-3 justify-self-end flex-auto',
      rest: '',
    });
  });

  test('leaves variant-prefixed and non-layout classes in rest', () => {
    expect(splitLayoutClasses('md:w-full h-control-md rounded-control')).toEqual({
      layout: '',
      rest: 'md:w-full h-control-md rounded-control',
    });
  });

  test('handles undefined and extra whitespace', () => {
    expect(splitLayoutClasses(undefined)).toEqual({ layout: '', rest: '' });
    expect(splitLayoutClasses('  w-24   gap-2 ')).toEqual({ layout: 'w-24', rest: 'gap-2' });
  });
});

describe('Button component', () => {
  test('disabled button with title keeps w-full on wrapper and inner button', () => {
    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(
      () => (
        <Button disabled title="x" class="w-full">
          Go
        </Button>
      ),
      host,
    );
    try {
      const wrapper = host.firstElementChild;
      expect(wrapper?.tagName).toBe('SPAN');
      expect(wrapper?.classList.contains('w-full')).toBe(true);
      expect(wrapper?.classList.contains('inline-flex')).toBe(true);
      const btn = host.querySelector('button');
      expect(btn?.classList.contains('w-full')).toBe(true);
      expect(btn?.hasAttribute('disabled')).toBe(true);
    } finally {
      dispose();
      host.remove();
    }
  });

  test('layout classes stay off the button when there is no width-sizing class', () => {
    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(
      () => (
        <Button disabled title="x" class="self-end gap-2">
          Go
        </Button>
      ),
      host,
    );
    try {
      expect(host.firstElementChild?.classList.contains('self-end')).toBe(true);
      expect(host.querySelector('button')?.classList.contains('w-full')).toBe(false);
    } finally {
      dispose();
      host.remove();
    }
  });

  test('renders label, defaults type to button, and handles clicks', () => {
    const host = document.createElement('div');
    document.body.appendChild(host);
    let clicks = 0;
    const dispose = render(
      () => (
        <Button variant="primary" onClick={() => (clicks += 1)}>
          Save
        </Button>
      ),
      host,
    );
    try {
      const btn = host.querySelector('button');
      expect(btn).not.toBeNull();
      expect(btn?.getAttribute('type')).toBe('button');
      expect(btn?.textContent).toContain('Save');
      btn?.click();
      expect(clicks).toBe(1);
    } finally {
      dispose();
      host.remove();
    }
  });

  test('wraps disabled button with non-empty title in tooltip wrapper span', () => {
    const host = document.createElement('div');
    document.body.appendChild(host);
    const [disabled, setDisabled] = createSignal(true);
    const dispose = render(
      () => (
        <Button disabled={disabled()} title="Select a repo first">
          Build
        </Button>
      ),
      host,
    );
    try {
      const wrapper = host.firstElementChild;
      expect(wrapper?.tagName).toBe('SPAN');
      expect(wrapper?.getAttribute('title')).toBe('Select a repo first');
      expect(host.querySelector('button')?.hasAttribute('disabled')).toBe(true);

      setDisabled(false);
      expect(host.firstElementChild?.tagName).toBe('BUTTON');
      expect(host.querySelector('button')?.hasAttribute('disabled')).toBe(false);
    } finally {
      dispose();
      host.remove();
    }
  });

  test('renders Notion/Linear variant classes without chrome-prominent or chrome-toolbar', () => {
    const host = document.createElement('div');
    document.body.appendChild(host);
    const variants = ['default', 'primary', 'secondary', 'outline', 'ghost', 'danger'] as const;
    const dispose = render(
      () => (
        <div>
          <For each={variants}>
            {(variant) => (
              <Button variant={variant} size="sm">
                {variant}
              </Button>
            )}
          </For>
        </div>
      ),
      host,
    );
    try {
      const buttons = Array.from(host.querySelectorAll('button'));
      expect(buttons).toHaveLength(6);
      for (const btn of buttons) {
        expect(btn.classList.contains('chrome-prominent')).toBe(false);
        expect(btn.classList.contains('chrome-toolbar')).toBe(false);
        expect(btn.classList.contains('rounded-control')).toBe(true);
      }
      expect(buttons[1]?.classList.contains('bg-btn-primary')).toBe(true);
      expect(buttons[4]?.classList.contains('hover:bg-fg/8')).toBe(true);
      expect(buttons[5]?.classList.contains('text-danger')).toBe(true);
    } finally {
      dispose();
      host.remove();
    }
  });

  test('applies sm, md, lg, and icon sizes cleanly', () => {
    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(
      () => (
        <div>
          <Button size="sm">sm</Button>
          <Button size="md">md</Button>
          <Button size="lg">lg</Button>
          <Button size="icon" aria-label="icon" />
        </div>
      ),
      host,
    );
    try {
      const buttons = Array.from(host.querySelectorAll('button'));
      expect(buttons[0]?.classList.contains('h-control-md')).toBe(true);
      expect(buttons[1]?.classList.contains('h-control-lg')).toBe(true);
      expect(buttons[2]?.classList.contains('h-9')).toBe(true);
      expect(buttons[3]?.classList.contains('size-control-md')).toBe(true);
    } finally {
      dispose();
      host.remove();
    }
  });
});
