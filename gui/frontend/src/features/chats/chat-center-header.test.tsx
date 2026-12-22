import { describe, expect, test } from 'bun:test';
import { render } from 'solid-js/web';
import { ChatCenterHeader } from './chat-center-header';

function baseProps(
  overrides: Partial<Parameters<typeof ChatCenterHeader>[0]> = {},
): Parameters<typeof ChatCenterHeader>[0] {
  return {
    sessionId: 'cas-1',
    headerTitle: 'Build thread',
    renaming: false,
    renameDraft: '',
    confirmDelete: false,
    liveActive: false,
    livePhaseLabel: '',
    sending: false,
    turnCount: 0,
    threadTokensEst: 0,
    onStartRename: () => {},
    onRenameDraftChange: () => {},
    onCommitRename: () => {},
    onCancelRename: () => {},
    onClearConfirmDelete: () => {},
    onArmConfirmDelete: () => {},
    onCancel: () => {},
    onCopyTranscript: () => {},
    onRegenerateTitle: () => {},
    ...overrides,
  };
}

function mount(props: Parameters<typeof ChatCenterHeader>[0]): {
  host: HTMLElement;
  dispose: () => void;
} {
  const host = document.createElement('div');
  document.body.appendChild(host);
  const dispose = render(() => <ChatCenterHeader {...props} />, host);
  return {
    host,
    dispose: () => {
      dispose();
      host.remove();
    },
  };
}

describe('ChatCenterHeader Wave 4', () => {
  test('shows the parent breadcrumb pill and selects the parent on click', () => {
    let selected = 0;
    const { host, dispose } = mount(
      baseProps({
        parentSessionId: 'cas-parent',
        parentSessionTitle: 'Plan thread',
        onSelectParent: () => {
          selected += 1;
        },
      }),
    );
    try {
      const pill = host.querySelector<HTMLButtonElement>(
        'button[aria-label="Back to parent thread Plan thread"]',
      );
      expect(pill).not.toBeNull();
      pill?.click();
      expect(selected).toBe(1);
    } finally {
      dispose();
    }
  });

  test('shows the Canvas breadcrumb pill and navigates to the card on click', () => {
    let opened = '';
    const { host, dispose } = mount(
      baseProps({
        scopedThoughtsSummary: [{ id: 'th-1', kind: 'feature', title: 'Auth card' }],
        onOpenThought: (id: string) => {
          opened = id;
        },
      }),
    );
    try {
      const pill = host.querySelector<HTMLButtonElement>(
        'button[aria-label="Back to Canvas Auth card"]',
      );
      expect(pill).not.toBeNull();
      expect(pill?.textContent).toContain('Canvas:');
      pill?.click();
      expect(opened).toBe('th-1');
    } finally {
      dispose();
    }
  });

  test('shows the diff stat pill and opens the Diff tab on click', () => {
    let opened = 0;
    const { host, dispose } = mount(
      baseProps({
        diffStat: {
          session_id: 'cas-1',
          files_changed: 2,
          additions: 84,
          deletions: 12,
          dirty: true,
        },
        onOpenWorkbenchTab: () => {
          opened += 10;
        },
        onOpenDiff: () => {
          opened += 1;
        },
      }),
    );
    try {
      const pill = host.querySelector<HTMLButtonElement>(
        'button[aria-label="Open Diff workbench, 84 additions and 12 deletions"]',
      );
      expect(pill).not.toBeNull();
      expect(host.querySelectorAll('button[aria-label^="Open Diff workbench"]')).toHaveLength(1);
      expect(pill?.textContent).toContain('+84');
      expect(pill?.textContent).toContain('-12');
      pill?.click();
      expect(opened).toBe(1);
    } finally {
      dispose();
    }
  });

  test('has no Tracker builds entry point', () => {
    const { host, dispose } = mount(baseProps());
    try {
      expect(host.querySelector('button[aria-label="Open Builds"]')).toBeNull();
      expect(host.textContent).not.toContain('Start build flow');
    } finally {
      dispose();
    }
  });
});

test('empty diff uses the icon and Stop remains directly accessible', () => {
  const calls: string[] = [];
  const { host, dispose } = mount(
    baseProps({
      sending: true,
      liveActive: true,
      livePhaseLabel: 'Running',
      onCancel: () => calls.push('stop'),
      onOpenWorkbenchTab: (tab) => calls.push(tab),
    }),
  );
  try {
    host.querySelector<HTMLButtonElement>('[aria-label="Open Diff workbench"]')?.click();
    host.querySelector<HTMLButtonElement>('[aria-label="Stop running session"]')?.click();
    expect(calls).toEqual(['diff', 'stop']);
  } finally {
    dispose();
  }
});

test('narrow pane exposes workspace commands in overflow', async () => {
  const original = globalThis.ResizeObserver;
  globalThis.ResizeObserver = class {
    constructor(private callback: ResizeObserverCallback) {}
    observe(element: Element) {
      queueMicrotask(() => {
        if (!element.classList.contains('h-pane-header')) return;
        Object.defineProperty(element, 'clientWidth', { value: 360, configurable: true });
        this.callback([], this as unknown as ResizeObserver);
      });
    }
    disconnect() {}
    unobserve() {}
  } as unknown as typeof ResizeObserver;
  try {
    const { host, dispose } = mount(
      baseProps({ onOpenWorkbenchTab: () => undefined, sending: true }),
    );
    try {
      await new Promise((resolve) => setTimeout(resolve, 25));
      const trigger = host?.querySelector<HTMLElement>('[aria-label="Thread actions"]');
      trigger?.dispatchEvent(
        new KeyboardEvent('keydown', { key: 'ArrowDown', bubbles: true, cancelable: true }),
      );
      await new Promise((resolve) => setTimeout(resolve, 25));
      const menu = document.querySelector('[role="menu"]');
      expect(menu?.textContent).toContain('Ship thread work');
      expect(menu?.textContent).toContain('Open Terminal workbench');
      expect(host.querySelector('[aria-label="Stop running session"]')).not.toBeNull();
    } finally {
      dispose();
    }
  } finally {
    globalThis.ResizeObserver = original;
  }
});
