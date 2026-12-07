import { describe, expect, test } from 'bun:test';
import { render } from 'solid-js/web';
import { CONTEXT_TABS, formatContextBadgeCount, type ContextTab } from './chat-context-tabs';
import { ChatContextTabRail } from './chat-context-tab-rail';

const LABELS: Readonly<Record<ContextTab, string>> = {
  canvas: 'Canvas',
  builds: 'Builds',
  diff: 'Diff',
  files: 'Files',
  terminal: 'Terminal',
  context: 'Context',
  plan: 'Plan',
  outline: 'Outline',
};

const SELECTED_CLASS = 'data-[selected]:border-accent';

/** Effects queued by the Tabs primitive settle on the microtask queue, so flush before asserting. */
async function flush(): Promise<void> {
  await new Promise<void>((resolve) => {
    setTimeout(resolve, 0);
  });
}

function renderRail(
  overrides: {
    readonly selectedTab?: ContextTab;
    readonly peerActive?: boolean;
    readonly badges?: Readonly<Partial<Record<ContextTab, number>>>;
  } = {},
) {
  const host = document.createElement('div');
  document.body.appendChild(host);
  const selected: ContextTab[] = [];
  const dispose = render(
    () => (
      <ChatContextTabRail
        selectedTab={overrides.selectedTab ?? 'context'}
        peerActive={overrides.peerActive}
        badges={overrides.badges ?? {}}
        onSelectTab={(tab) => selected.push(tab)}
      />
    ),
    host,
  );
  return { host, dispose, selected };
}

function tabElement(host: HTMLElement, tab: ContextTab): HTMLElement {
  const element = host.querySelector<HTMLElement>(`[data-testid="chat-context-tab-${tab}"]`);
  if (element === null) {
    throw new Error(`missing tab ${tab}`);
  }
  return element;
}

describe('ChatContextTabRail', () => {
  test('exposes a vertical tablist with one labelled trigger per context tab', () => {
    const { host, dispose } = renderRail({ selectedTab: 'canvas' });
    try {
      const list = host.querySelector('[role="tablist"]');
      expect(list).not.toBeNull();
      expect(list?.getAttribute('aria-orientation')).toBe('vertical');
      expect(list?.getAttribute('aria-label')).toBe('Chat context sections');
      expect(list?.getAttribute('data-testid')).toBe('chat-context-tab-rail');

      const tabs = Array.from(host.querySelectorAll<HTMLElement>('[role="tab"]'));
      expect(tabs).toHaveLength(CONTEXT_TABS.length);
      for (const entry of CONTEXT_TABS) {
        expect(tabElement(host, entry.id).textContent).toBe(LABELS[entry.id]);
      }
    } finally {
      dispose();
      host.remove();
    }
  });

  test('clicking a tab reports the matching context tab id', () => {
    const { host, dispose, selected } = renderRail({ selectedTab: 'canvas' });
    try {
      tabElement(host, 'files').click();
      tabElement(host, 'outline').click();
      expect(selected).toEqual(['files', 'outline']);
    } finally {
      dispose();
      host.remove();
    }
  });

  test('renders capped badge counts and the live palette only for builds and terminal', () => {
    const { host, dispose } = renderRail({
      selectedTab: 'context',
      badges: { builds: 2, terminal: 120, files: 3 },
    });
    try {
      const builds = host.querySelector<HTMLElement>('[data-testid="chat-context-badge-builds"]');
      const terminal = host.querySelector<HTMLElement>(
        '[data-testid="chat-context-badge-terminal"]',
      );
      const files = host.querySelector<HTMLElement>('[data-testid="chat-context-badge-files"]');

      expect(builds?.textContent).toBe(formatContextBadgeCount(2));
      expect(terminal?.textContent).toBe('99+');
      expect(files?.textContent).toBe(formatContextBadgeCount(3));

      expect(builds?.className).toContain('bg-success-bg');
      expect(builds?.className).toContain('text-success');
      expect(terminal?.className).toContain('bg-success-bg');
      expect(terminal?.className).toContain('text-success');
      expect(files?.className).toContain('bg-surface');
      expect(files?.className).not.toContain('bg-success-bg');

      for (const entry of CONTEXT_TABS) {
        if (entry.id === 'builds' || entry.id === 'terminal' || entry.id === 'files') {
          continue;
        }
        expect(host.querySelector(`[data-testid="chat-context-badge-${entry.id}"]`)).toBeNull();
      }

      expect(tabElement(host, 'context').getAttribute('data-selected')).not.toBeNull();
      expect(tabElement(host, 'terminal').getAttribute('aria-selected')).toBe('false');
    } finally {
      dispose();
      host.remove();
    }
  });

  test('an active delegate peer selects nothing and never fires a fallback selection', async () => {
    const { host, dispose, selected } = renderRail({ selectedTab: 'context', peerActive: true });
    try {
      await flush();
      expect(selected).toEqual([]);

      // Kobalte still reports `context` as selected, but no tab paints the highlight class.
      for (const entry of CONTEXT_TABS) {
        expect(tabElement(host, entry.id).className).not.toContain(SELECTED_CLASS);
        expect(tabElement(host, entry.id).getAttribute('aria-selected')).toBe(
          entry.id === 'context' ? 'true' : 'false',
        );
      }

      // Clicking the tab that is already selected exits the peer view exactly once, through onClick.
      tabElement(host, 'context').click();
      await flush();
      expect(selected).toEqual(['context']);

      // Any other tab switches through the normal onChange path.
      tabElement(host, 'diff').click();
      await flush();
      expect(selected).toEqual(['context', 'diff']);
    } finally {
      dispose();
      host.remove();
    }
  });

  test('highlights the selected tab while no peer is active', () => {
    const { host, dispose, selected } = renderRail({ selectedTab: 'plan' });
    try {
      for (const entry of CONTEXT_TABS) {
        expect(tabElement(host, entry.id).className).toContain(SELECTED_CLASS);
      }
      expect(tabElement(host, 'plan').getAttribute('aria-selected')).toBe('true');
      expect(tabElement(host, 'plan').getAttribute('data-selected')).not.toBeNull();
      expect(tabElement(host, 'context').getAttribute('data-selected')).toBeNull();
      expect(selected).toEqual([]);
    } finally {
      dispose();
      host.remove();
    }
  });

  test('separates the workbench group from the thread group', () => {
    const { host, dispose } = renderRail({ selectedTab: 'canvas' });
    try {
      const separators = host.querySelectorAll('[role="separator"]');
      expect(separators).toHaveLength(1);

      const separator = separators[0] as HTMLElement;
      expect(separator.getAttribute('aria-orientation')).toBe('horizontal');
      expect(separator.className).toContain('bg-line');

      expect(separator.previousElementSibling?.querySelector('[role="tab"]')?.textContent).toBe(
        'Terminal',
      );
      expect(separator.nextElementSibling?.querySelector('[role="tab"]')?.textContent).toBe(
        'Context',
      );
    } finally {
      dispose();
      host.remove();
    }
  });
});
