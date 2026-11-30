import { describe, expect, test } from 'bun:test';
import type { AgentStreamEvent } from './agent-stream-console';
import {
  collectTurnSuggestedActions,
  extractSuggestedActionsFromMarkdown,
} from './suggested-actions';

describe('extractSuggestedActionsFromMarkdown', () => {
  test('extracts fenced actions JSON block and strips it from markdown', () => {
    const input = [
      'Here is the summary of the board.',
      '',
      '```actions',
      '[',
      '  { "label": "Split thought", "prompt": "Split thought A into 3 sub-thoughts" },',
      '  { "label": "Run /discuss", "prompt": "/discuss architecture", "kind": "slash" }',
      ']',
      '```',
    ].join('\n');

    const result = extractSuggestedActionsFromMarkdown(input);
    expect(result.actions).toEqual([
      {
        id: 'md-0',
        label: 'Split thought',
        prompt: 'Split thought A into 3 sub-thoughts',
        kind: 'send',
      },
      {
        id: 'md-1',
        label: 'Run /discuss',
        prompt: '/discuss architecture',
        kind: 'slash',
      },
    ]);
    expect(result.cleanedMarkdown).toBe('Here is the summary of the board.');
  });

  test('extracts fenced suggestions list lines', () => {
    const input = [
      'Done.',
      '',
      '```suggestions',
      '- Draft spec | Draft a spec for this board',
      '- /spec auth flow',
      '```',
    ].join('\n');

    const result = extractSuggestedActionsFromMarkdown(input);
    expect(result.actions).toEqual([
      {
        id: 'md-0',
        label: 'Draft spec',
        prompt: 'Draft a spec for this board',
        kind: 'send',
      },
      {
        id: 'md-1',
        label: '/spec auth flow',
        prompt: '/spec auth flow',
        kind: 'slash',
      },
    ]);
    expect(result.cleanedMarkdown).toBe('Done.');
  });

  test('extracts Next: and Next actions: bullet and numbered lists while keeping prose', () => {
    const input = [
      '**Done:** Audited the board.',
      '',
      '**Next:**',
      '1. **Cluster thoughts**: Group related ideas into 3 lanes',
      '2. `/discuss` risks before building',
      '3. Promote top branch to a Fabrik issue',
    ].join('\n');

    const result = extractSuggestedActionsFromMarkdown(input);
    expect(result.actions.length).toBe(3);
    expect(result.actions[0]?.label).toBe('Cluster thoughts: Group related ideas into 3 lanes');
    expect(result.actions[0]?.prompt).toBe('Cluster thoughts: Group related ideas into 3 lanes');
    expect(result.actions[1]?.label).toBe('/discuss risks before building');
    expect(result.actions[2]?.label).toBe('Promote top branch to a Fabrik issue');
    expect(result.cleanedMarkdown).toBe(input);
  });

  test('extracts ### Suggested actions heading', () => {
    const input = [
      'Everything looks consistent.',
      '',
      '### Suggested actions',
      '- Link node A to node B',
      '- Summarize open questions',
    ].join('\n');

    const result = extractSuggestedActionsFromMarkdown(input);
    expect(result.actions.map((a) => a.prompt)).toEqual([
      'Link node A to node B',
      'Summarize open questions',
    ]);
  });

  test('deduplicates identical prompts and caps at 5 items', () => {
    const input = ['Next:', '- One', '- One', '- Two', '- Three', '- Four', '- Five', '- Six'].join(
      '\n',
    );

    const result = extractSuggestedActionsFromMarkdown(input);
    expect(result.actions.map((a) => a.prompt)).toEqual(['One', 'Two', 'Three', 'Four', 'Five']);
  });

  test('extracts fenced text/json action array and ignores conversational Next: prose', () => {
    const input = [
      'Done: mapped board.',
      'Next: you reply.',
      '',
      '```text',
      '[{"label": "Hybrid wiki", "prompt": "Design hybrid auto-wiki"}]',
      '```',
    ].join('\n');

    const result = extractSuggestedActionsFromMarkdown(input);
    expect(result.actions).toEqual([
      {
        id: 'md-0',
        label: 'Hybrid wiki',
        prompt: 'Design hybrid auto-wiki',
        kind: 'send',
      },
    ]);
    expect(result.cleanedMarkdown).toBe('Done: mapped board.\nNext: you reply.');

    const proseOnly = extractSuggestedActionsFromMarkdown('Done: mapped.\nNext: you reply.');
    expect(proseOnly.actions).toEqual([]);
  });
});

describe('extractSuggestedActionsFromMarkdown typed actions', () => {
  test('carries action and target from a fenced actions block into kind action', () => {
    const input = [
      'Plan is ready.',
      '',
      '```actions',
      '[{"label":"Build it","action":"build_subtree","target":"ct-1"}]',
      '```',
    ].join('\n');

    const result = extractSuggestedActionsFromMarkdown(input);
    expect(result.actions).toEqual([
      {
        id: 'md-0',
        label: 'Build it',
        prompt: 'Build it',
        kind: 'action',
        action: 'build_subtree',
        target: 'ct-1',
      },
    ]);
    expect(result.cleanedMarkdown).toBe('Plan is ready.');
  });

  test('keeps an explicit action kind and ignores blank action/target strings', () => {
    const input = [
      '```actions',
      '[{"label":"Verify","prompt":"Verify it","kind":"action","action":"verify","target":"  "}]',
      '```',
    ].join('\n');

    const result = extractSuggestedActionsFromMarkdown(input);
    expect(result.actions).toEqual([
      {
        id: 'md-0',
        label: 'Verify',
        prompt: 'Verify it',
        kind: 'action',
        action: 'verify',
      },
    ]);
  });

  test('a non-build-flow action name does not force kind action', () => {
    const input = [
      '```actions',
      '[{"label":"Odd","prompt":"Odd thing","action":"rm_rf"}]',
      '```',
    ].join('\n');

    const result = extractSuggestedActionsFromMarkdown(input);
    expect(result.actions[0]?.kind).toBe('send');
    expect(result.actions[0]?.action).toBe('rm_rf');
  });
});

describe('collectTurnSuggestedActions', () => {
  test('merges structured suggested_actions events in the latest turn with markdown actions', () => {
    const events: readonly AgentStreamEvent[] = [
      { id: 'u1', kind: 'text', label: 'You', role: 'user', body: 'hi' },
      {
        id: 'a1',
        kind: 'text',
        label: 'Assistant',
        role: 'assistant',
        body: 'First reply\n\nNext:\n- Old action',
      },
      { id: 'u2', kind: 'text', label: 'You', role: 'user', body: 'continue' },
      {
        id: 's1',
        kind: 'suggested_actions',
        body: '',
        role: 'assistant',
        suggestedActions: [{ label: 'Structured action', prompt: 'Do structured thing' }],
      },
      {
        id: 'a2',
        kind: 'text',
        label: 'Assistant',
        role: 'assistant',
        body: 'Latest reply\n\nNext:\n- Markdown action',
      },
    ];

    const actions = collectTurnSuggestedActions(events, 4);
    expect(actions.map((a) => a.prompt)).toEqual(['Do structured thing', 'Markdown action']);
  });
});
