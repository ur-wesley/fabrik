import { afterEach, describe, expect, test } from 'bun:test';
import { render } from 'solid-js/web';
import type { TerminalTab } from '../../types/terminal';
import { TerminalTabBar } from './terminal-tab-bar';

let host: HTMLElement | undefined;
let dispose: (() => void) | undefined;

afterEach(() => {
  dispose?.();
  host?.remove();
  for (const portal of Array.from(document.body.querySelectorAll('[role="menu"]'))) {
    portal.remove();
  }
  dispose = undefined;
  host = undefined;
});

async function flushUi(): Promise<void> {
  await Promise.resolve();
  await new Promise((resolve) => setTimeout(resolve, 25));
}

function makeTab(id: string, title: string): TerminalTab {
  return {
    id,
    repoPath: 'C:\\Arbeit\\repo-tab-bar',
    title,
    customTitle: false,
    panes: [`session-${id}`],
    splitDirection: 'horizontal',
    focusedSessionId: `session-${id}`,
    unread: false,
  };
}

function mountTabBar(opts: {
  readonly tabs: readonly TerminalTab[];
  readonly activeTabId: string | null;
  readonly onSelectTab: (tabId: string) => void;
  readonly onRenameTab?: (id: string, title: string) => void;
  readonly onCloseTab: (tabId: string) => void;
}): void {
  host = document.createElement('div');
  document.body.appendChild(host);
  const tabs = opts.tabs;
  const activeTabId = opts.activeTabId;
  const onSelectTab = opts.onSelectTab;
  const onCloseTab = opts.onCloseTab;
  dispose = render(
    () => (
      <TerminalTabBar
        repoPath="C:\Arbeit\repo-tab-bar"
        tabs={tabs}
        activeTabId={activeTabId}
        onSelectTab={onSelectTab}
        onNewTab={() => undefined}
        onCloseTab={onCloseTab}
        onRenameTab={opts.onRenameTab ?? (() => undefined)}
        onSplitRight={() => undefined}
        onSplitDown={() => undefined}
        onSendInterrupt={() => undefined}
        onRestartFocused={() => undefined}
      />
    ),
    host,
  );
}

describe('TerminalTabBar close button', () => {
  test('renders an always-visible close button on every tab', async () => {
    const tabs = [makeTab('tab-alpha', 'Alpha'), makeTab('tab-beta', 'Beta')];
    mountTabBar({
      tabs,
      activeTabId: 'tab-alpha',
      onSelectTab: () => undefined,
      onCloseTab: () => undefined,
    });
    await flushUi();

    expect(host).toBeDefined();
    if (host === undefined) {
      return;
    }
    for (const tab of tabs) {
      const closeBtn = host.querySelector<HTMLButtonElement>(
        `button[aria-label="Close ${tab.title}"]`,
      );
      expect(closeBtn).not.toBeNull();
      expect(closeBtn?.className.includes('opacity-0')).toBe(false);
      expect(closeBtn?.className.includes('group-hover:opacity-100')).toBe(false);
      expect(closeBtn?.className.includes('group-focus-within:opacity-100')).toBe(false);
    }
  });

  test('close click calls onCloseTab and does not select the tab', async () => {
    const tabs = [makeTab('tab-alpha', 'Alpha'), makeTab('tab-beta', 'Beta')];
    const selected: string[] = [];
    const closed: string[] = [];
    mountTabBar({
      tabs,
      activeTabId: 'tab-alpha',
      onSelectTab: (tabId) => selected.push(tabId),
      onCloseTab: (tabId) => closed.push(tabId),
    });
    await flushUi();

    expect(host).toBeDefined();
    if (host === undefined) {
      return;
    }
    const closeBeta = host.querySelector<HTMLButtonElement>('button[aria-label="Close Beta"]');
    expect(closeBeta).not.toBeNull();
    closeBeta?.click();
    await flushUi();

    expect(closed).toEqual(['tab-beta']);
    expect(selected).toEqual([]);
  });
});

const pressKey = (el: HTMLElement | null | undefined, key: string) =>
  el?.dispatchEvent(new KeyboardEvent('keydown', { key, bubbles: true, cancelable: true }));

test('F2 edits an inactive tab without selection, Escape cancels and Enter commits once', async () => {
  const calls: string[] = [];
  mountTabBar({
    tabs: [makeTab('a', 'Alpha'), makeTab('b', 'Beta')],
    activeTabId: 'a',
    onSelectTab: (id) => calls.push(id),
    onCloseTab: () => undefined,
    onRenameTab: (id, title) => calls.push(id + title),
  });
  const tab = host?.querySelector<HTMLElement>('[role="tab"][aria-selected="false"]');
  for (const action of ['Escape', 'Enter']) {
    tab?.focus();
    pressKey(tab, 'F2');
    await flushUi();
    const input = host?.querySelector<HTMLInputElement>('input[aria-label="Rename terminal"]');
    if (!input) throw new Error('Missing rename field');
    input.value = 'New title';
    input.dispatchEvent(new Event('input', { bubbles: true }));
    pressKey(input, ' ');
    pressKey(input, action);
    input.blur();
    expect(host?.querySelector('input[aria-label="Rename terminal"]')).toBeNull();
  }
  expect(calls).toEqual(['bNew title']);
  tab?.click();
  expect(calls).toEqual(['bNew title', 'b']);
});

test('a double click on the active shell still opens its title editor', async () => {
  mountTabBar({
    tabs: [makeTab('a', 'Alpha')],
    activeTabId: 'a',
    onSelectTab: () => undefined,
    onCloseTab: () => undefined,
  });
  const tab = host?.querySelector<HTMLElement>('[role="tab"][aria-selected="true"]');
  for (const detail of [1, 2]) {
    tab?.dispatchEvent(new MouseEvent('click', { bubbles: true, detail }));
  }
  await flushUi();
  expect(host?.querySelector('input[aria-label="Rename terminal"]')).toBeTruthy();
});

test('narrow pane exposes workspace commands in overflow', async () => {
  const original = globalThis.ResizeObserver;
  globalThis.ResizeObserver = class {
    constructor(private callback: ResizeObserverCallback) {}
    observe(element: Element) {
      queueMicrotask(() => {
        if (element.getAttribute('role') !== 'tablist') return;
        Object.defineProperty(element.parentElement, 'clientWidth', {
          value: 360,
          configurable: true,
        });
        this.callback([], this as unknown as ResizeObserver);
      });
    }
    disconnect() {}
    unobserve() {}
  } as unknown as typeof ResizeObserver;
  try {
    mountTabBar({
      tabs: [makeTab('a', 'Alpha')],
      activeTabId: 'a',
      onSelectTab: () => undefined,
      onCloseTab: () => undefined,
    });
    await new Promise((resolve) => setTimeout(resolve, 25));
    const trigger = host?.querySelector<HTMLElement>('[aria-label="Terminal actions"]');
    trigger?.dispatchEvent(
      new KeyboardEvent('keydown', { key: 'ArrowDown', bubbles: true, cancelable: true }),
    );
    await new Promise((resolve) => setTimeout(resolve, 25));
    const menu = document.querySelector('[role="menu"]');
    expect(menu?.textContent).toContain('Split right');
    expect(menu?.textContent).toContain('Restart active shell');
  } finally {
    globalThis.ResizeObserver = original;
  }
});
