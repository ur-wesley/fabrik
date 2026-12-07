import { describe, expect, test } from 'bun:test';
import { createSignal } from 'solid-js';
import { render } from 'solid-js/web';
import { Command } from './command';
import { CommandEmpty } from './command-empty';
import { CommandGroup } from './command-group';
import { CommandInput } from './command-input';
import { CommandItem } from './command-item';
import { CommandList } from './command-list';

const tick = (): Promise<void> => new Promise((resolve) => setTimeout(resolve, 0));

function mount(view: () => unknown): { host: HTMLElement; dispose: () => void } {
  const host = document.createElement('div');
  document.body.appendChild(host);
  const dispose = render(view as () => ReturnType<typeof Command>, host);
  return {
    host,
    dispose: () => {
      dispose();
      host.remove();
    },
  };
}

function input(host: HTMLElement): HTMLInputElement {
  const el = host.querySelector('input');
  if (el === null) {
    throw new Error('command input not rendered');
  }
  return el;
}

function itemValues(host: HTMLElement): string[] {
  return Array.from(host.querySelectorAll<HTMLElement>('[cmdk-item]')).map(
    (el) => el.getAttribute('data-value') ?? '',
  );
}

function picker(
  onSelect: (value: string) => void,
  extra: { value?: string; onValueChange?: (v: string) => void } = {},
) {
  return (
    <Command label="Model picker" {...extra}>
      <CommandInput placeholder="Search models" aria-label="Search models" />
      <CommandList>
        <CommandEmpty>No models found</CommandEmpty>
        <CommandGroup heading="Providers">
          <CommandItem value="claude-opus" onSelect={() => onSelect('claude-opus')}>
            Claude Opus
          </CommandItem>
          <CommandItem value="claude-sonnet" onSelect={() => onSelect('claude-sonnet')}>
            Claude Sonnet
          </CommandItem>
          <CommandItem value="gpt-5" disabled onSelect={() => onSelect('gpt-5')}>
            GPT-5
          </CommandItem>
        </CommandGroup>
      </CommandList>
    </Command>
  );
}

describe('Command inline primitives', () => {
  test('root exposes a labelled listbox with the flex column layout', () => {
    const { host, dispose } = mount(() => picker(() => {}));
    try {
      const root = host.querySelector('[cmdk-root]') as HTMLElement | null;
      expect(root).not.toBeNull();
      expect(root?.classList.contains('flex')).toBe(true);
      expect(root?.classList.contains('flex-col')).toBe(true);
      expect(root?.classList.contains('text-pop-fg')).toBe(true);
      expect(host.querySelector('[cmdk-list]')).not.toBeNull();
    } finally {
      dispose();
    }
  });

  test('renders the group heading and all items', () => {
    const { host, dispose } = mount(() => picker(() => {}));
    try {
      expect(host.textContent).toContain('Providers');
      expect(itemValues(host)).toEqual(['claude-opus', 'claude-sonnet', 'gpt-5']);
      const heading = host.querySelector('[cmdk-group-heading]');
      expect(heading?.textContent).toBe('Providers');
    } finally {
      dispose();
    }
  });

  test('typing in the input filters items by value and updates onValueChange', async () => {
    const [search, setSearch] = createSignal('');
    const { host, dispose } = mount(() => (
      <Command label="Filtered">
        <CommandInput aria-label="Filter" value={search()} onValueChange={setSearch} />
        <CommandList>
          <CommandEmpty>Nothing here</CommandEmpty>
          <CommandItem value="claude-opus">Claude Opus</CommandItem>
          <CommandItem value="claude-sonnet">Claude Sonnet</CommandItem>
          <CommandItem value="gpt-5">GPT-5</CommandItem>
        </CommandList>
      </Command>
    ));
    try {
      const el = input(host);
      el.value = 'sonnet';
      el.dispatchEvent(new Event('input', { bubbles: true }));
      await tick();
      // oxlint-disable-next-line solid/reactivity
      expect(search()).toBe('sonnet');
      expect(itemValues(host)).toEqual(['claude-sonnet']);
      expect(host.querySelector('[cmdk-empty]')).toBeNull();

      setSearch('zzz');
      await tick();
      expect(host.querySelector('[cmdk-empty]')?.textContent).toBe('Nothing here');
    } finally {
      dispose();
    }
  });

  test('input is labelled and carries the search placeholder', () => {
    const { host, dispose } = mount(() => picker(() => {}));
    try {
      const el = input(host);
      expect(el.getAttribute('aria-label')).toBe('Search models');
      expect(el.placeholder).toBe('Search models');
    } finally {
      dispose();
    }
  });

  test('clicking an enabled item selects it; a disabled item does not', () => {
    const selected: string[] = [];
    const { host, dispose } = mount(() => picker((value) => selected.push(value)));
    try {
      const items = Array.from(host.querySelectorAll<HTMLElement>('[cmdk-item]'));
      const opus = items.find((el) => el.getAttribute('data-value') === 'claude-opus');
      const gpt = items.find((el) => el.getAttribute('data-value') === 'gpt-5');
      expect(gpt?.getAttribute('data-disabled')).toBe('true');

      opus?.click();
      gpt?.click();
      expect(selected).toEqual(['claude-opus']);
    } finally {
      dispose();
    }
  });

  test('keyboard: ArrowDown moves the highlight and Enter selects it', async () => {
    const selected: string[] = [];
    const { host, dispose } = mount(() => picker((value) => selected.push(value)));
    try {
      const el = input(host);
      const highlighted = (): string | null =>
        host.querySelector('[cmdk-item][aria-selected="true"]')?.getAttribute('data-value') ?? null;
      await tick();
      expect(highlighted()).toBe('claude-opus');

      el.dispatchEvent(
        new KeyboardEvent('keydown', { key: 'ArrowDown', bubbles: true, cancelable: true }),
      );
      await tick();
      expect(highlighted()).toBe('claude-sonnet');

      el.dispatchEvent(
        new KeyboardEvent('keydown', { key: 'Enter', bubbles: true, cancelable: true }),
      );
      await tick();
      expect(selected).toEqual(['claude-sonnet']);
    } finally {
      dispose();
    }
  });

  test('empty state is hidden while items match and rendered with its text otherwise', async () => {
    const [search, setSearch] = createSignal('');
    const { host, dispose } = mount(() => (
      <Command label="Empty">
        <CommandInput aria-label="Find" value={search()} onValueChange={setSearch} />
        <CommandList>
          <CommandEmpty class="text-danger">No models found</CommandEmpty>
          <CommandItem value="only">Only</CommandItem>
        </CommandList>
      </Command>
    ));
    try {
      expect(host.querySelector('[cmdk-empty]')).toBeNull();
      setSearch('nomatch');
      await tick();
      const empty = host.querySelector<HTMLElement>('[cmdk-empty]');
      expect(empty?.textContent).toBe('No models found');
      // tailwind-merge: the caller's text colour replaces the default text-muted.
      expect(empty?.classList.contains('text-danger')).toBe(true);
      expect(empty?.classList.contains('text-muted')).toBe(false);
      expect(empty?.classList.contains('text-center')).toBe(true);
    } finally {
      dispose();
    }
  });
});
