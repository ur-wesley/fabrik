import { describe, expect, test } from 'bun:test';
import type { AgentStreamEvent } from './agent-stream-console';
import { buildChatOutline, extractMarkdownHeadings, filterChatOutline } from './chat-outline';

describe('extractMarkdownHeadings', () => {
  test('extracts h1-h4 headings and strips inline formatting and trailing hashes', () => {
    const md = [
      '# **Project** Plan ##',
      'Some paragraph text',
      '## Use `foo_bar_baz` in [ChatContextSidebar](src/sidebar.tsx)',
      '### *Sub* section',
      '#### Deep detail',
      '##### Ignored level 5',
    ].join('\n');

    expect(extractMarkdownHeadings(md, 'part-1')).toEqual([
      { anchorId: 'part-1:h:0', level: 1, text: 'Project Plan' },
      { anchorId: 'part-1:h:1', level: 2, text: 'Use foo_bar_baz in ChatContextSidebar' },
      { anchorId: 'part-1:h:2', level: 3, text: 'Sub section' },
      { anchorId: 'part-1:h:3', level: 4, text: 'Deep detail' },
    ]);
  });

  test('ignores headings inside fenced code blocks and blockquotes', () => {
    const md = [
      '# Real Heading',
      '```bash',
      '# shell comment',
      '## not a heading',
      '```',
      '~~~markdown',
      '## tilde fenced heading',
      '~~~',
      '> # Quoted heading',
      '## Second Real Heading',
    ].join('\n');

    expect(extractMarkdownHeadings(md, 'part-2')).toEqual([
      { anchorId: 'part-2:h:0', level: 1, text: 'Real Heading' },
      { anchorId: 'part-2:h:1', level: 2, text: 'Second Real Heading' },
    ]);
  });
});

describe('buildChatOutline', () => {
  test('groups turns with nested assistant headings and excludes suggested actions blocks', () => {
    const events: readonly AgentStreamEvent[] = [
      {
        id: 'u1',
        kind: 'text',
        label: 'You',
        body: 'Design the outline sidebar',
        role: 'user',
        timestamp: '2026-11-24T10:00:00Z',
      },
      {
        id: 'tool-1',
        kind: 'tool_end',
        tool: 'read_file',
        label: 'read_file',
        body: 'ok',
        status: 'done',
        role: 'assistant',
        timestamp: '2026-11-24T10:00:02Z',
      },
      {
        id: 'a1',
        kind: 'text',
        label: 'Assistant',
        body: [
          '# Architecture',
          'Overview text',
          '## Data Flow',
          '```fabrik-actions',
          '[{"label":"Go","prompt":"go"}]',
          '```',
        ].join('\n'),
        role: 'assistant',
        timestamp: '2026-11-24T10:00:05Z',
      },
      {
        id: 'u2',
        kind: 'text',
        label: 'You',
        body: 'Looks good, what about tests?',
        role: 'user',
        timestamp: '2026-11-24T10:01:00Z',
      },
      {
        id: 'live-1',
        kind: 'text',
        label: 'Assistant live',
        body: '## Verification Plan\nRun bun test',
        role: 'assistant',
        timestamp: '2026-11-24T10:01:02Z',
      },
    ];

    const outline = buildChatOutline(events, true);
    expect(outline).toHaveLength(2);
    expect(outline[0]).toMatchObject({
      index: 1,
      anchorId: 'u1',
      prompt: 'Design the outline sidebar',
      isLive: false,
      headings: [
        { anchorId: 'a1:h:0', level: 1, text: 'Architecture' },
        { anchorId: 'a1:h:1', level: 2, text: 'Data Flow' },
      ],
    });
    expect(outline[1]).toMatchObject({
      index: 2,
      anchorId: 'u2',
      prompt: 'Looks good, what about tests?',
      isLive: true,
      headings: [{ anchorId: 'live-1:h:0', level: 2, text: 'Verification Plan' }],
    });
  });

  test('creates a Thread start turn when assistant output precedes any user prompt', () => {
    const events: readonly AgentStreamEvent[] = [
      {
        id: 'a0',
        kind: 'text',
        label: 'Assistant',
        body: '## Initial Summary\nReady',
        role: 'assistant',
        timestamp: '2026-11-24T10:00:00Z',
      },
    ];

    const outline = buildChatOutline(events, false);
    expect(outline).toHaveLength(1);
    expect(outline[0]).toMatchObject({
      index: 1,
      anchorId: 'a0',
      prompt: 'Thread start',
      headings: [{ anchorId: 'a0:h:0', level: 2, text: 'Initial Summary' }],
    });
  });
});

describe('filterChatOutline', () => {
  test('filters by turn prompt or nested heading text', () => {
    const turns = [
      {
        index: 1,
        anchorId: 'u1',
        prompt: 'Setup routing',
        timeLabel: '10:00',
        isLive: false,
        headings: [
          { anchorId: 'a1:h:0', level: 2 as const, text: 'Router Sync' },
          { anchorId: 'a1:h:1', level: 3 as const, text: 'Edge Cases' },
        ],
      },
      {
        index: 2,
        anchorId: 'u2',
        prompt: 'Verify performance',
        timeLabel: '10:02',
        isLive: false,
        headings: [{ anchorId: 'a2:h:0', level: 2 as const, text: 'Benchmarks' }],
      },
    ];

    expect(filterChatOutline(turns, 'sync')).toEqual([
      {
        index: 1,
        anchorId: 'u1',
        prompt: 'Setup routing',
        timeLabel: '10:00',
        isLive: false,
        headings: [{ anchorId: 'a1:h:0', level: 2, text: 'Router Sync' }],
      },
    ]);

    const secondTurn = turns[1];
    expect(secondTurn).toBeDefined();
    if (secondTurn !== undefined) {
      expect(filterChatOutline(turns, 'performance')).toEqual([secondTurn]);
    }
    expect(filterChatOutline(turns, '')).toEqual(turns);
  });
});
