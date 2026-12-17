import { describe, expect, spyOn, test } from 'bun:test';
import { fromPromise } from '@ur-wesley/ts-prelude/result';
import { render } from 'solid-js/web';
import { api, type TeamAgent } from '../../lib/api';
import { AgentPickerPopover, cycleCanvasAgent } from './agent-picker-popover';

function ok<T>(value: T) {
  return fromPromise(Promise.resolve(value), (err) =>
    err instanceof Error ? err : new Error(String(err)),
  );
}

function makeAgent(slug: string, name: string, builtinTemplate = slug): TeamAgent {
  return {
    id: `cag-test-${slug}`,
    slug,
    name,
    avatar: '',
    description: `${name} teammate`,
    instructions: '',
    conversation_starters: [],
    role: 'teammate',
    builtin_template: builtinTemplate,
    provider: 'opencode',
    model: '',
    thinking_level: 'auto',
    access_mode: 'full',
    max_concurrent_runs: 1,
    archived_at: '',
    created_at: '2026-12-16T00:00:00Z',
    updated_at: '2026-12-16T00:00:00Z',
  };
}

async function waitFor<T>(find: () => T | null, timeoutMs = 3000): Promise<T> {
  const started = Date.now();
  for (;;) {
    const found = find();
    if (found !== null) {
      return found;
    }
    if (Date.now() - started > timeoutMs) {
      throw new Error('Timed out waiting for the agent picker');
    }
    await new Promise((resolve) => setTimeout(resolve, 10));
  }
}

describe('AgentPickerPopover', () => {
  test('opens a cmdk list and reports the picked agent', async () => {
    const host = document.createElement('div');
    document.body.appendChild(host);
    const picked: string[] = [];
    const dispose = render(
      () => (
        <AgentPickerPopover
          agent="discuss"
          onAgentChange={(value) => {
            picked.push(value);
          }}
        />
      ),
      host,
    );
    try {
      const trigger = await waitFor(() =>
        host.querySelector<HTMLButtonElement>('button[aria-label="Select primary agent"]'),
      );
      trigger.click();
      const list = await waitFor(() => document.body.querySelector('[cmdk-root]'));
      expect(list.querySelector('[role="listbox"]')).not.toBeNull();
      expect(host.querySelector('.i-mdi-chat-processing-outline')).not.toBeNull();
      expect(list.querySelector('.i-mdi-file-document-edit-outline')).not.toBeNull();
      const items = list.querySelectorAll<HTMLElement>('[cmdk-item]');
      expect(items.length).toBeGreaterThan(1);
      const discuss = await waitFor(() =>
        document.body.querySelector<HTMLElement>('[cmdk-item][data-value="architect"]'),
      );
      discuss.click();
      expect(picked).toEqual(['architect']);
      // Let Kobalte finish its close/presence cycle before tearing the tree down.
      await new Promise((resolve) => setTimeout(resolve, 100));
    } finally {
      dispose();
      host.remove();
    }
  });

  test('renders colored glyphs for teammate rows with robot fallback', async () => {
    const agents: readonly TeamAgent[] = [
      makeAgent('builder', 'Builder'),
      makeAgent('explore', 'Explore'),
      makeAgent('lead', 'Lead'),
      makeAgent('orchestrator', 'Orchestrator'),
      makeAgent('plan', 'Plan'),
      makeAgent('researcher', 'Researcher'),
      makeAgent('mystery', 'Mystery Agent', ''),
    ];
    const listAgentsSpy = spyOn(api, 'listAgents').mockImplementation(() => ok(agents));
    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(
      () => <AgentPickerPopover agent="general" onAgentChange={() => {}} />,
      host,
    );
    try {
      const trigger = await waitFor(() =>
        host.querySelector<HTMLButtonElement>('button[aria-label="Select primary agent"]'),
      );
      trigger.click();
      await waitFor(() => document.body.querySelector('[cmdk-root]'));

      const expected: Readonly<Record<string, string>> = {
        builder: 'builder',
        explore: 'explore',
        lead: 'general',
        orchestrator: 'dispatch',
        plan: 'architect',
        researcher: 'researcher',
      };
      for (const [slug, glyph] of Object.entries(expected)) {
        const row = await waitFor(() =>
          document.body.querySelector<HTMLElement>(`[cmdk-item][data-value="agent:${slug}"]`),
        );
        expect(row.querySelector(`[data-agent-glyph="${glyph}"]`)).not.toBeNull();
        expect(row.querySelector('.i-mdi-robot-outline')).toBeNull();
      }
      const mystery = await waitFor(() =>
        document.body.querySelector<HTMLElement>('[cmdk-item][data-value="agent:mystery"]'),
      );
      expect(mystery.querySelector('[data-agent-glyph]')).toBeNull();
      expect(mystery.querySelector('.i-mdi-robot-outline')).not.toBeNull();
      await new Promise((resolve) => setTimeout(resolve, 100));
    } finally {
      listAgentsSpy.mockRestore();
      dispose();
      host.remove();
    }
  });

  test('shows the selected teammate glyph in the trigger', async () => {
    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(
      () => (
        <AgentPickerPopover agent="discuss" teammateRef="agent:plan" onAgentChange={() => {}} />
      ),
      host,
    );
    try {
      await waitFor(() => host.querySelector('button[aria-label="Select primary agent"]'));
      expect(host.querySelector('[data-agent-glyph="architect"]')).not.toBeNull();
      expect(host.querySelector('.i-mdi-chat-processing-outline')).toBeNull();
    } finally {
      dispose();
      host.remove();
    }
  });

  test('cycles Chat -> Discuss -> Plan -> Build', () => {
    expect(cycleCanvasAgent('discuss')).toBe('architect');
    expect(cycleCanvasAgent('architect')).toBe('build');
    expect(cycleCanvasAgent('build')).toBe('general');
    expect(cycleCanvasAgent('general')).toBe('discuss');
  });
});
