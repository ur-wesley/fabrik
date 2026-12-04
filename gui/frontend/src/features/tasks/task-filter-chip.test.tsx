import { describe, expect, test } from 'bun:test';
import { render } from 'solid-js/web';
import { TaskFilterChip, type TaskFilterChipOption } from './task-filter-chip';

const OPTIONS: readonly TaskFilterChipOption[] = [
  { value: 'backlog', label: 'Backlog' },
  { value: 'ready', label: 'Ready' },
  { value: 'done', label: 'Done' },
];

async function waitForMenuCheckboxes(timeoutMs = 3000): Promise<Element[]> {
  const started = Date.now();
  for (;;) {
    const items = Array.from(document.body.querySelectorAll('[role="menuitemcheckbox"]'));
    if (items.length > 0) {
      return items;
    }
    if (Date.now() - started > timeoutMs) {
      throw new Error('Timed out waiting for filter chip menu items');
    }
    await new Promise((resolve) => setTimeout(resolve, 10));
  }
}

function cleanupMenuPortals(): void {
  for (const portal of Array.from(document.body.querySelectorAll('[role="menu"]'))) {
    portal.remove();
  }
}

describe('TaskFilterChip', () => {
  test('inactive chip shows only the label', () => {
    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(
      () => (
        <TaskFilterChip
          label="Status"
          iconClass="i-mdi-tray-full"
          options={OPTIONS}
          selected={new Set<string>()}
          onToggle={() => {}}
          onClear={() => {}}
        />
      ),
      host,
    );

    try {
      const trigger = host.querySelector('[data-filter-chip="Status"]');
      expect(trigger).not.toBeNull();
      expect(trigger?.textContent).toBe('Status');
      expect(host.querySelector('[aria-label="Clear Status"]')).toBeNull();
    } finally {
      dispose();
      host.remove();
    }
  });

  test('active chip shows summary and clears', () => {
    const host = document.createElement('div');
    document.body.appendChild(host);
    let cleared = 0;
    const dispose = render(
      () => (
        <TaskFilterChip
          label="Status"
          iconClass="i-mdi-tray-full"
          options={OPTIONS}
          selected={new Set<string>(['backlog', 'ready'])}
          onToggle={() => {}}
          onClear={() => {
            cleared += 1;
          }}
        />
      ),
      host,
    );

    try {
      const trigger = host.querySelector('[data-filter-chip="Status"]');
      expect(trigger?.textContent).toContain('Status: Backlog, Ready');
      const clearButton = host.querySelector('[aria-label="Clear Status"]') as HTMLElement | null;
      expect(clearButton).not.toBeNull();
      clearButton?.click();
      expect(cleared).toBe(1);
    } finally {
      dispose();
      host.remove();
    }
  });

  test('toggling an option calls onToggle', async () => {
    const host = document.createElement('div');
    document.body.appendChild(host);
    const toggled: string[] = [];
    const dispose = render(
      () => (
        <TaskFilterChip
          label="Status"
          iconClass="i-mdi-tray-full"
          options={OPTIONS}
          selected={new Set<string>()}
          onToggle={(value) => toggled.push(value)}
          onClear={() => {}}
        />
      ),
      host,
    );

    try {
      const trigger = host.querySelector('[data-filter-chip="Status"]') as HTMLElement;
      trigger.dispatchEvent(
        new PointerEvent('pointerdown', { bubbles: true, cancelable: true, button: 0 }),
      );
      trigger.click();

      const items = await waitForMenuCheckboxes();
      const ready = items.find((item) => item.textContent?.includes('Ready')) as Element;
      expect(ready).toBeDefined();
      ready.dispatchEvent(new PointerEvent('pointerup', { bubbles: true, button: 0 }));
      await new Promise((resolve) => setTimeout(resolve, 20));
      expect(toggled).toEqual(['ready']);
    } finally {
      dispose();
      host.remove();
      cleanupMenuPortals();
    }
  });
});

describe('TaskFilterChip stale selections', () => {
  test('selected value missing from options still shows in summary and clears', () => {
    const host = document.createElement('div');
    document.body.appendChild(host);
    let cleared = 0;
    const dispose = render(
      () => (
        <TaskFilterChip
          label="Label"
          iconClass="i-mdi-tag-outline"
          options={[]}
          selected={new Set<string>(['gone'])}
          onToggle={() => {}}
          onClear={() => {
            cleared += 1;
          }}
        />
      ),
      host,
    );

    try {
      const trigger = host.querySelector('[data-filter-chip="Label"]');
      expect(trigger?.textContent).toContain('Label: gone');
      const clearButton = host.querySelector('[aria-label="Clear Label"]') as HTMLElement | null;
      expect(clearButton).not.toBeNull();
      clearButton?.click();
      expect(cleared).toBe(1);
    } finally {
      dispose();
      host.remove();
    }
  });
});
