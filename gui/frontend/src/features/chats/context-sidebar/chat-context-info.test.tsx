import { describe, expect, test } from 'bun:test';
import { render } from 'solid-js/web';
import { ChatContextInfo } from './chat-context-info';

interface MountOptions {
  readonly sessionId?: string | null;
  readonly repoPath?: string | null;
  readonly toolsConfigJSON?: string;
}

function mount(options: MountOptions = {}): { host: HTMLElement; dispose: () => void } {
  const host = document.createElement('div');
  document.body.appendChild(host);
  const dispose = render(
    () => (
      <ChatContextInfo
        session={null}
        messages={[]}
        scopedThoughts={[]}
        allThoughts={[]}
        constraints={[]}
        filesCount={0}
        toolEventsCount={0}
        activeSkillsCount={0}
        activeMCPCount={0}
        estimatedPromptTokens={0}
        messageCount={0}
        artifacts={[]}
        onOpenArtifact={() => {}}
        sessionId={options.sessionId ?? null}
        repoPath={options.repoPath ?? null}
        toolsConfigJSON={options.toolsConfigJSON ?? '{}'}
        canEditScope={false}
        onUpdateScope={() => {}}
        onOpenThought={() => {}}
        seedQuery=""
        buildState={{
          stage: 'shape',
          next: { id: 'none', label: '' },
          rootId: null,
          subtree: [],
          taskCount: 0,
          jobs: [],
          latestRunId: null,
          activeCount: 0,
          failedCount: 0,
        }}
        onOpenGantt={() => {}}
        planArtifacts={[]}
        agentTodos={[]}
        outlineTurns={[]}
      />
    ),
    host,
  );
  return {
    host,
    dispose: () => {
      dispose();
      host.remove();
    },
  };
}

function sectionLabels(container: Element | null): string[] {
  if (container === null) {
    return [];
  }
  return [...container.querySelectorAll(':scope > section')].map(
    (node) => node.getAttribute('aria-label') ?? '',
  );
}

function triggerOf(host: HTMLElement, ariaLabel: string): HTMLButtonElement | null {
  return host.querySelector<HTMLButtonElement>(
    `section[aria-label="${ariaLabel}"] button[aria-expanded]`,
  );
}

describe('ChatContextInfo', () => {
  test('renders three tiers in hierarchy order', () => {
    // A live thread surfaces the explicit Fabrik issues section, which sits with
    // the thread's own state (outline, plan, artifacts), not in the config band.
    const { host, dispose } = mount({ sessionId: 'cas-1', repoPath: '/repo' });
    try {
      const info = host.querySelector('[data-testid="chat-context-info"]');
      expect(info).not.toBeNull();

      const headings = [...host.querySelectorAll('h3')].map((node) =>
        (node.textContent ?? '').trim(),
      );
      // The Tools section owns its own header (see chat-context-tools.tsx), so
      // only the seven headers this module controls are pinned here.
      expect(headings.slice(0, 7)).toEqual([
        'Session & Context',
        'Outline',
        'Fabrik issues',
        'Plan',
        'Artifacts',
        'Scope',
        'Links',
      ]);

      const activeGroup = host.querySelector('[data-testid="chat-context-active-group"]');
      expect(sectionLabels(activeGroup)).toEqual([
        'Chat content outline',
        'Fabrik issues',
        'Plan',
        'Session artifacts',
      ]);

      const configGroup = host.querySelector('[data-testid="chat-context-config-group"]');
      const configLabels = sectionLabels(configGroup);
      expect(configLabels.slice(0, 2)).toEqual(['Thread scope', 'Linked context']);
      // Scope, Links, and the Tools section sit in the configuration band.
      expect(configLabels.length).toBe(3);
    } finally {
      dispose();
    }
  });

  test('never stacks two headings with the same title', () => {
    const { host, dispose } = mount({ sessionId: 'cas-1', repoPath: '/repo' });
    try {
      const headings = [...host.querySelectorAll('[data-testid="chat-context-info"] h3')].map(
        (node) => (node.textContent ?? '').trim(),
      );
      expect(new Set(headings).size).toBe(headings.length);

      const labels = [
        ...host.querySelectorAll(
          '[data-testid="chat-context-info"] h3, [data-testid="chat-context-info"] h4',
        ),
      ].map((node) => (node.textContent ?? '').trim().replace(/ · .*$/, ''));
      expect(labels).not.toContain('Context');
      expect(labels.filter((label) => label === 'Outline').length).toBe(1);
      expect(labels.filter((label) => label === 'Artifacts').length).toBe(1);
      expect(labels.filter((label) => label === 'Scope').length).toBe(1);
      expect(labels.filter((label) => label === 'Fabrik issues').length).toBe(1);
    } finally {
      dispose();
    }
  });

  test('keeps empty collapsible sections closed until clicked', () => {
    const { host, dispose } = mount();
    try {
      const cases: readonly { readonly ariaLabel: string; readonly emptyText: string }[] = [
        { ariaLabel: 'Chat content outline', emptyText: 'No messages yet' },
        { ariaLabel: 'Plan', emptyText: 'No plan yet' },
        { ariaLabel: 'Session artifacts', emptyText: 'No artifacts yet' },
        { ariaLabel: 'Thread scope', emptyText: 'Board-wide thread' },
        { ariaLabel: 'Linked context', emptyText: 'No Fabrik issues linked' },
      ];
      for (const entry of cases) {
        const trigger = triggerOf(host, entry.ariaLabel);
        expect(trigger).not.toBeNull();
        expect(trigger?.getAttribute('aria-expanded')).toBe('false');
        expect(host.textContent).not.toContain(entry.emptyText);

        trigger?.click();
        expect(trigger?.getAttribute('aria-expanded')).toBe('true');
        expect(host.textContent).toContain(entry.emptyText);
      }
    } finally {
      dispose();
    }
  });
});
