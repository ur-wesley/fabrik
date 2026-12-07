import { describe, expect, test } from 'bun:test';
import { createSignal, type JSX } from 'solid-js';
import { render } from 'solid-js/web';
import { IconButton } from './icon-button';

function mount(view: () => JSX.Element): { host: HTMLDivElement; dispose: () => void } {
  const host = document.createElement('div');
  document.body.appendChild(host);
  const dispose = render(view, host);
  return { host, dispose };
}

describe('IconButton', () => {
  test('label is the aria-label and no native title is set', () => {
    const { host, dispose } = mount(() => <IconButton icon="i-mdi-close" label="Close tab" />);
    try {
      const btn = host.querySelector('button');
      expect(btn).not.toBeNull();
      expect(btn?.getAttribute('aria-label')).toBe('Close tab');
      expect(btn?.getAttribute('title')).toBeNull();
      expect(host.firstElementChild?.tagName).toBe('BUTTON');
    } finally {
      dispose();
      host.remove();
    }
  });

  test('icon glyph is aria-hidden and sized by the size prop', () => {
    const { host, dispose } = mount(() => (
      <>
        <IconButton icon="i-mdi-close" label="Small" size="sm" tooltip={false} />
        <IconButton icon="i-mdi-close" label="Medium" tooltip={false} />
      </>
    ));
    try {
      const [small, medium] = Array.from(host.querySelectorAll('button'));
      expect(small?.classList.contains('size-control-sm')).toBe(true);
      expect(small?.querySelector('span')?.classList.contains('size-3.5')).toBe(true);
      expect(small?.querySelector('span')?.getAttribute('aria-hidden')).toBe('true');
      expect(medium?.classList.contains('size-control-md')).toBe(true);
      expect(medium?.querySelector('span')?.classList.contains('size-4')).toBe(true);
    } finally {
      dispose();
      host.remove();
    }
  });

  test('children render in place of an icon', () => {
    const { host, dispose } = mount(() => (
      <IconButton label="Custom" tooltip={false}>
        <span data-testid="glyph">X</span>
      </IconButton>
    ));
    try {
      expect(host.querySelector('[data-testid="glyph"]')).not.toBeNull();
      expect(host.querySelector('span[aria-hidden="true"]')).toBeNull();
    } finally {
      dispose();
      host.remove();
    }
  });

  test('aria-pressed is only set when active is provided', () => {
    const [active, setActive] = createSignal<boolean | undefined>(undefined);
    const { host, dispose } = mount(() => (
      <IconButton icon="i-mdi-pin" label="Pin" tooltip={false} active={active()} />
    ));
    try {
      const btn = host.querySelector('button');
      expect(btn?.hasAttribute('aria-pressed')).toBe(false);
      setActive(true);
      expect(btn?.getAttribute('aria-pressed')).toBe('true');
      setActive(false);
      expect(btn?.getAttribute('aria-pressed')).toBe('false');
    } finally {
      dispose();
      host.remove();
    }
  });

  test('toolbar variant shows the accent wash only when active', () => {
    const [active, setActive] = createSignal(false);
    const { host, dispose } = mount(() => (
      <IconButton
        icon="i-mdi-view-split-vertical"
        label="Split"
        variant="toolbar"
        tooltip={false}
        active={active()}
      />
    ));
    try {
      const btn = host.querySelector('button');
      expect(btn?.classList.contains('bg-accent/14')).toBe(false);
      setActive(true);
      expect(btn?.classList.contains('bg-accent/14')).toBe(true);
      expect(btn?.classList.contains('text-accent-text')).toBe(true);
    } finally {
      dispose();
      host.remove();
    }
  });

  test('danger variant uses the danger text colour', () => {
    const { host, dispose } = mount(() => (
      <IconButton icon="i-mdi-delete" label="Delete" variant="danger" tooltip={false} />
    ));
    try {
      const btn = host.querySelector('button');
      expect(btn?.classList.contains('text-danger')).toBe(true);
      expect(btn?.classList.contains('hover:bg-danger/12')).toBe(true);
    } finally {
      dispose();
      host.remove();
    }
  });

  test('base classes carry the control radius, transition token and disabled treatment', () => {
    const { host, dispose } = mount(() => (
      <IconButton icon="i-mdi-close" label="Close" tooltip={false} />
    ));
    try {
      const btn = host.querySelector('button');
      for (const token of [
        'rounded-control',
        'inline-flex',
        'items-center',
        'justify-center',
        'transition-fast',
        'cursor-pointer',
        'disabled:cursor-not-allowed',
        'disabled:opacity-50',
        'focus-visible:ring-2',
        'focus-visible:ring-accent/45',
      ]) {
        expect(btn?.classList.contains(token)).toBe(true);
      }
    } finally {
      dispose();
      host.remove();
    }
  });

  test('caller size class replaces the default size token', () => {
    const { host, dispose } = mount(() => (
      <IconButton icon="i-mdi-close" label="Clear" tooltip={false} class="size-4 rounded-pill" />
    ));
    try {
      const btn = host.querySelector('button');
      expect(btn?.classList.contains('size-4')).toBe(true);
      expect(btn?.classList.contains('size-control-md')).toBe(false);
    } finally {
      dispose();
      host.remove();
    }
  });

  test('disabled with a tooltip: wrapper span is the trigger and the button stays disabled', () => {
    const [disabled, setDisabled] = createSignal(false);
    const { host, dispose } = mount(() => (
      <IconButton icon="i-mdi-close" label="Close" shortcut="Esc" disabled={disabled()} />
    ));
    try {
      expect(host.firstElementChild?.tagName).toBe('BUTTON');
      setDisabled(true);
      expect(host.firstElementChild?.tagName).toBe('SPAN');
      expect(host.querySelector('[title]')).toBeNull();
      const btn = host.querySelector('button');
      expect(btn?.hasAttribute('disabled')).toBe(true);
      expect(btn?.getAttribute('aria-label')).toBe('Close');
    } finally {
      dispose();
      host.remove();
    }
  });

  test('tooltip=false renders a bare button with no wrapper, even when disabled', () => {
    const { host, dispose } = mount(() => (
      <IconButton icon="i-mdi-close" label="Close" tooltip={false} disabled />
    ));
    try {
      expect(host.firstElementChild?.tagName).toBe('BUTTON');
      expect(host.querySelector('button')?.hasAttribute('disabled')).toBe(true);
    } finally {
      dispose();
      host.remove();
    }
  });

  test('passes button attributes through and forwards the ref', () => {
    let el: HTMLButtonElement | undefined;
    const { host, dispose } = mount(() => (
      <IconButton
        icon="i-mdi-close"
        label="Close"
        tooltip={false}
        type="submit"
        data-testid="close-btn"
        ref={(node) => {
          el = node;
        }}
      />
    ));
    try {
      const btn = host.querySelector('button');
      expect(btn?.getAttribute('data-testid')).toBe('close-btn');
      expect(btn?.getAttribute('type')).toBe('submit');
      expect(el).toBe(btn ?? undefined);
    } finally {
      dispose();
      host.remove();
    }
  });
});
