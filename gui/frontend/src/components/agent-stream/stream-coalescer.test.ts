import { describe, expect, it } from 'bun:test';
import {
  coalesceStreamItems,
  coalesceStreamItemsShared,
  groupAssistantTurns,
  isAssistantTurn,
  isStepGroup,
} from './stream-coalescer';
import { isBarePlaceholderStep } from './stream-coalescer/group-summary';
import {
  isSessionLifecycleLabel,
  isSubagentToolName,
  normalizeSubagentToolName,
} from './stream-coalescer/step-helpers';
import { formatTimeLabel } from './stream-console-helpers';
import { patchToStreamEvent } from '../../lib/chat-patch-events';
import type { CanvasPatchEvent } from '../../types/canvas';
import { parseStepBody } from './stream-live-status';
import { formatWorkedDuration } from './work-summary';

describe('coalesceStreamItemsShared', () => {
  const events = [
    {
      id: 'u1',
      kind: 'text' as const,
      label: 'You',
      body: 'do it',
      role: 'user' as const,
      timestamp: '2026-01-01T00:00:00Z',
    },
    { id: 's1', kind: 'suggested_actions' as const, label: '', body: '' },
    {
      id: 't1',
      kind: 'tool_start' as const,
      tool: 'shell',
      label: 'shell',
      body: '',
      taskId: 'task-1',
      status: 'running',
      role: 'assistant' as const,
      timestamp: '2026-01-01T00:00:01Z',
    },
  ];

  it('drops suggested_actions before coalescing', () => {
    const items = coalesceStreamItemsShared(events, { streaming: true });
    expect(items.some((item) => item.kind === 'suggested_actions')).toBe(false);
  });

  it('returns the same array for the same events reference and streaming mode', () => {
    const first = coalesceStreamItemsShared(events, { streaming: false });
    const second = coalesceStreamItemsShared(events, { streaming: false });
    expect(second).toBe(first);
  });

  it('keeps live and settled results separate per events reference', () => {
    const live = coalesceStreamItemsShared(events, { streaming: true });
    const settled = coalesceStreamItemsShared(events, { streaming: false });
    expect(settled).not.toBe(live);
  });
});

describe('coalesceStreamItems', () => {
  it('merges duplicate tool_start events sharing the same taskId and closes on tool_end', () => {
    const items = coalesceStreamItems(
      [
        {
          id: 'e1',
          kind: 'tool_start',
          tool: 'shell',
          label: 'shell',
          taskId: 'call-1',
          status: 'running',
          body: '',
        },
        {
          id: 'e2',
          kind: 'tool_start',
          tool: 'shell',
          label: 'shell',
          taskId: 'call-1',
          status: 'running',
          body: '{"command":"rg -n wiki cli/"}',
        },
        {
          id: 'e3',
          kind: 'tool_end',
          tool: 'shell',
          label: 'shell',
          taskId: 'call-1',
          status: 'completed',
          body: '',
        },
      ],
      { streaming: true },
    );

    expect(items).toHaveLength(1);
    const group = items[0];
    expect(group !== undefined && isStepGroup(group)).toBe(true);
    if (group !== undefined && isStepGroup(group)) {
      expect(group.steps).toHaveLength(1);
      expect(group.running).toBe(false);
      expect(group.steps[0]?.status).toBe('completed');
      expect(group.steps[0]?.inputSummary).toBe('rg -n wiki cli/');
      expect(group.summaryHeadline).toBe('shell · rg -n wiki cli/');
    }
  });

  it('summarizes multi-step groups with T3-style sentence headline', () => {
    const events = [
      ...Array.from({ length: 3 }, (_, i) => ({
        id: `r${i}s`,
        kind: 'tool_start' as const,
        tool: 'read',
        label: 'read',
        taskId: `read-${i}`,
        status: 'running',
        body: `{"filePath":"file${i}.ts"}`,
      })),
      ...Array.from({ length: 3 }, (_, i) => ({
        id: `r${i}e`,
        kind: 'tool_end' as const,
        tool: 'read',
        label: 'read',
        taskId: `read-${i}`,
        status: 'completed',
        body: '',
      })),
      {
        id: 'g1s',
        kind: 'tool_start' as const,
        tool: 'grep',
        label: 'grep',
        taskId: 'grep-1',
        status: 'running',
        body: '{"pattern":"canvas"}',
      },
      {
        id: 'g1e',
        kind: 'tool_end' as const,
        tool: 'grep',
        label: 'grep',
        taskId: 'grep-1',
        status: 'completed',
        body: '',
      },
    ];
    const items = coalesceStreamItems(events, { streaming: false });
    const group = items[0];
    expect(group !== undefined && isStepGroup(group)).toBe(true);
    if (group !== undefined && isStepGroup(group)) {
      expect(group.summaryHeadline).toBe('Read 3 files and searched code 1 time');
    }
  });

  it('reconciles leftover running steps when streaming is false', () => {
    const items = coalesceStreamItems(
      [
        {
          id: 'e1',
          kind: 'tool_start',
          tool: 'shell',
          label: 'shell',
          taskId: 'call-1',
          status: 'running',
          body: '{"command":"sleep 30"}',
        },
        {
          id: 'e2',
          kind: 'tool_start',
          tool: 'question',
          label: 'question',
          taskId: 'call-2',
          status: 'running',
          body: '{"questions":[{"question":"Which format?"}]}',
        },
      ],
      { streaming: false },
    );

    expect(items).toHaveLength(1);
    const group = items[0];
    expect(group !== undefined && isStepGroup(group)).toBe(true);
    if (group !== undefined && isStepGroup(group)) {
      expect(group.running).toBe(false);
      expect(group.steps[0]?.status).toBe('cancelled');
      expect(group.steps[1]?.status).toBe('cancelled');
    }
  });
});

describe('parseStepBody', () => {
  it('extracts concise inputSummary from JSON tool inputs', () => {
    expect(parseStepBody('tool', 'shell', '{"command":"git status -s"}').inputSummary).toBe(
      'git status -s',
    );
    expect(
      parseStepBody('tool', 'read', '{"filePath":"cli/internal/graph/store.go"}').inputSummary,
    ).toBe('cli/internal/graph/store.go');
    expect(
      parseStepBody('tool', 'question', '{"questions":[{"question":"A"},{"question":"B"}]}')
        .inputSummary,
    ).toBe('2 questions');
  });

  it('summarizes codemode JSON payloads and unescapes multiline code bodies', () => {
    const searchCode = parseStepBody(
      'tool',
      'Execute',
      '{"code":"const r = await search({query: \\"canvas state board\\", namespace: \\"fabrik\\", limit: 30});\\nreturn r;"}',
    );
    expect(searchCode.inputSummary).toBe('search("canvas state board")');
    expect(searchCode.outputBody).toBe(
      'const r = await search({query: "canvas state board", namespace: "fabrik", limit: 30});\nreturn r;',
    );

    const toolCode = parseStepBody(
      'tool',
      'Execute',
      '{"code":"return await tools.fabrik.canvas_state({board_id: \\"cb-211596fd\\"});"}',
    );
    expect(toolCode.inputSummary).toBe('fabrik.canvas_state(cb-211596fd)');
  });
});

describe('groupAssistantTurns', () => {
  it('merges interleaved step groups and text into one assistant turn per user prompt', () => {
    const items = coalesceStreamItems(
      [
        { id: 'u1', kind: 'text', label: 'You', role: 'user', body: 'Check repo' },
        {
          id: 't1',
          kind: 'tool_start',
          tool: 'shell',
          label: 'shell',
          taskId: 'c1',
          status: 'running',
          body: '{"command":"ls"}',
        },
        {
          id: 't1e',
          kind: 'tool_end',
          tool: 'shell',
          label: 'shell',
          taskId: 'c1',
          status: 'completed',
          body: '',
        },
        { id: 'a1', kind: 'text', label: 'Assistant', role: 'assistant', body: 'First part.' },
        {
          id: 't2',
          kind: 'tool_start',
          tool: 'read',
          label: 'read',
          taskId: 'c2',
          status: 'running',
          body: '{"filePath":"README.md"}',
        },
        {
          id: 't2e',
          kind: 'tool_end',
          tool: 'read',
          label: 'read',
          taskId: 'c2',
          status: 'completed',
          body: '',
        },
        { id: 'a2', kind: 'text', label: 'Assistant', role: 'assistant', body: 'Second part.' },
      ],
      { streaming: false },
    );

    const turns = groupAssistantTurns(items);
    expect(turns).toHaveLength(2);
    expect(turns[0]?.kind).toBe('text');
    const assistant = turns[1];
    expect(assistant !== undefined && isAssistantTurn(assistant)).toBe(true);
    if (assistant !== undefined && isAssistantTurn(assistant)) {
      expect(assistant.parts).toHaveLength(4);
      expect(assistant.copyText).toBe('First part.\n\nSecond part.');
    }
  });

  it('anchors assistant turn duration to the preceding user prompt', () => {
    const t0 = '2026-03-23T12:00:00.000Z';
    const t1 = '2026-03-23T12:04:28.000Z';
    const items = coalesceStreamItems(
      [
        { id: 'u1', kind: 'text', label: 'You', role: 'user', body: 'explore', timestamp: t0 },
        {
          id: 't1',
          kind: 'tool_start',
          tool: 'read',
          label: 'read',
          taskId: 'c1',
          status: 'running',
          body: '{"filePath":"README.md"}',
          timestamp: t1,
        },
        {
          id: 't1e',
          kind: 'tool_end',
          tool: 'read',
          label: 'read',
          taskId: 'c1',
          status: 'completed',
          body: '',
          timestamp: t1,
        },
        {
          id: 'a1',
          kind: 'text',
          label: 'Assistant',
          role: 'assistant',
          body: 'Done.',
          timestamp: t1,
        },
      ],
      { streaming: false },
    );
    const turns = groupAssistantTurns(items);
    const assistant = turns[1];
    expect(assistant !== undefined && isAssistantTurn(assistant)).toBe(true);
    if (assistant !== undefined && isAssistantTurn(assistant)) {
      expect(assistant.startedAt).toBe(t0);
      expect(assistant.endedAt).toBe(t1);
      expect(formatWorkedDuration(assistant.startedAt, assistant.endedAt)).toBe(
        'Worked for 4m 28s',
      );
    }
  });

  it('marks an active trailing step group turn as live while streaming', () => {
    const items = coalesceStreamItems(
      [
        { id: 'u1', kind: 'text', label: 'You', role: 'user', body: 'Check repo' },
        {
          id: 't1',
          kind: 'tool_start',
          tool: 'shell',
          label: 'shell',
          taskId: 'c1',
          status: 'running',
          body: 'git status',
        },
      ],
      { streaming: true },
    );
    const turns = groupAssistantTurns(items, { streaming: true });
    const assistant = turns[1];
    expect(assistant !== undefined && isAssistantTurn(assistant)).toBe(true);
    if (assistant !== undefined && isAssistantTurn(assistant)) {
      expect(assistant.isLive).toBe(true);
    }
  });
});

describe('coalesceStreamItems streaming thinking state', () => {
  it('marks only a trailing active thinking step as running while earlier thinking groups stay done', () => {
    const items = coalesceStreamItems(
      [
        { id: 'u1', kind: 'text', label: 'You', role: 'user', body: 'Plan work' },
        { id: 'th1', kind: 'thinking', label: 'reasoning', body: 'First thought.' },
        { id: 'a1', kind: 'text', label: 'Assistant', role: 'assistant', body: 'Progress.' },
        { id: 'th2', kind: 'thinking', label: 'reasoning', body: 'Current active thought.' },
      ],
      { streaming: true },
    );

    expect(items).toHaveLength(4);
    const firstGroup = items[1];
    const trailingGroup = items[3];
    expect(firstGroup !== undefined && isStepGroup(firstGroup)).toBe(true);
    expect(trailingGroup !== undefined && isStepGroup(trailingGroup)).toBe(true);
    if (firstGroup !== undefined && isStepGroup(firstGroup)) {
      expect(firstGroup.running).toBe(false);
    }
    if (trailingGroup !== undefined && isStepGroup(trailingGroup)) {
      expect(trailingGroup.running).toBe(true);
      expect(trailingGroup.phase).toBe('thinking');
    }
  });
});

describe('groupAssistantTurns user message ids', () => {
  it('tags the assistant turn with the preceding user messageId', () => {
    const items = coalesceStreamItems([
      {
        id: 'u1',
        kind: 'text',
        label: 'You',
        role: 'user',
        body: 'Restore the queue',
        messageId: 'm1',
      },
      { id: 'a1', kind: 'text', label: 'Assistant', role: 'assistant', body: 'Working on it.' },
    ]);
    const turns = groupAssistantTurns(items);
    expect(turns).toHaveLength(2);
    const assistant = turns[1];
    expect(assistant !== undefined && isAssistantTurn(assistant)).toBe(true);
    if (assistant !== undefined && isAssistantTurn(assistant)) {
      expect(assistant.userMessageId).toBe('m1');
    }
  });

  it('leaves userMessageId undefined for a live user event without messageId', () => {
    const items = coalesceStreamItems([
      { id: 'u1', kind: 'text', label: 'You', role: 'user', body: 'live prompt' },
      { id: 'a1', kind: 'text', label: 'Assistant', role: 'assistant', body: 'Streaming.' },
    ]);
    const turns = groupAssistantTurns(items);
    const assistant = turns[1];
    expect(assistant !== undefined && isAssistantTurn(assistant)).toBe(true);
    if (assistant !== undefined && isAssistantTurn(assistant)) {
      expect(assistant.userMessageId).toBeUndefined();
    }
  });

  it('uses the most recent preceding user messageId for later turns', () => {
    const items = coalesceStreamItems([
      {
        id: 'u1',
        kind: 'text',
        label: 'You',
        role: 'user',
        body: 'first',
        messageId: 'm1',
      },
      { id: 'a1', kind: 'text', label: 'Assistant', role: 'assistant', body: 'one' },
      {
        id: 'u2',
        kind: 'text',
        label: 'You',
        role: 'user',
        body: 'second',
        messageId: 'm2',
      },
      { id: 'a2', kind: 'text', label: 'Assistant', role: 'assistant', body: 'two' },
    ]);
    const turns = groupAssistantTurns(items);
    const assistantTurns = turns.filter(
      (t): t is Extract<(typeof turns)[number], { kind: 'assistant_turn' }> => isAssistantTurn(t),
    );
    expect(assistantTurns).toHaveLength(2);
    expect(assistantTurns[0]?.userMessageId).toBe('m1');
    expect(assistantTurns[1]?.userMessageId).toBe('m2');
  });
});

describe('coalesceStreamItems phase 2', () => {
  it('nests multi-level parentTaskId subagent trees', () => {
    const items = coalesceStreamItems(
      [
        {
          id: 'root',
          kind: 'tool_start',
          tool: 'task',
          label: 'root agent',
          taskId: 'root-1',
          agent: 'root-agent',
          status: 'running',
          body: '',
        },
        {
          id: 'child',
          kind: 'tool_start',
          tool: 'read',
          label: 'read',
          taskId: 'child-1',
          parentTaskId: 'root-1',
          status: 'running',
          body: '',
        },
        {
          id: 'grand',
          kind: 'tool_start',
          tool: 'edit',
          label: 'edit',
          taskId: 'grand-1',
          parentTaskId: 'child-1',
          status: 'running',
          body: '',
        },
        {
          id: 'grand-end',
          kind: 'tool_end',
          tool: 'edit',
          label: 'edit',
          taskId: 'grand-1',
          parentTaskId: 'child-1',
          status: 'done',
          body: '',
        },
      ],
      { streaming: false },
    );
    expect(items).toHaveLength(1);
    const group = items[0];
    expect(group !== undefined && isStepGroup(group)).toBe(true);
    if (group !== undefined && isStepGroup(group)) {
      const root = group.steps.find((s) => s.taskId === 'root-1');
      expect(root).toBeDefined();
      expect(root?.children.some((c) => c.taskId === 'child-1')).toBe(true);
      const child = root?.children.find((c) => c.taskId === 'child-1');
      expect(child?.children.some((c) => c.taskId === 'grand-1')).toBe(true);
    }
  });

  it('merges edit and exec across start to end', () => {
    const items = coalesceStreamItems(
      [
        {
          id: 'e1',
          kind: 'tool_start',
          tool: 'edit',
          label: 'edit',
          taskId: 'call-1',
          status: 'running',
          body: '',
          edit: { path: 'src/app.ts', operation: 'edit', diff: '' },
        },
        {
          id: 'e2',
          kind: 'tool_end',
          tool: 'edit',
          label: 'edit',
          taskId: 'call-1',
          status: 'done',
          body: '',
          edit: {
            path: 'src/app.ts',
            operation: 'edit',
            diff: '@@ -1 +1 @@\n-  run();\n+  setup();',
            adds: 1,
            dels: 1,
          },
        },
        {
          id: 'x1',
          kind: 'tool_start',
          tool: 'shell',
          label: 'shell',
          taskId: 'call-2',
          status: 'running',
          body: '',
          exec: { command: 'bun test', cwd: '/repo' },
        },
        {
          id: 'x2',
          kind: 'tool_end',
          tool: 'shell',
          label: 'shell',
          taskId: 'call-2',
          status: 'done',
          body: '',
          exec: { output: 'ok', exit_code: 0 },
        },
      ],
      { streaming: false },
    );
    const group = items[0];
    expect(group !== undefined && isStepGroup(group)).toBe(true);
    if (group !== undefined && isStepGroup(group)) {
      const editStep = group.steps.find((s) => s.taskId === 'call-1');
      expect(editStep?.edit?.diff).toContain('setup();');
      const execStep = group.steps.find((s) => s.taskId === 'call-2');
      expect(execStep?.exec?.command).toBe('bun test');
      expect(execStep?.exec?.output).toBe('ok');
    }
  });

  it('skips todos and focus but keeps compaction', () => {
    const items = coalesceStreamItems(
      [
        { id: 't1', kind: 'todos', label: 'Tasks', body: '', todos: [] },
        { id: 'f1', kind: 'focus', label: 'phase', body: 'detail' },
        { id: 'c1', kind: 'compaction', label: 'Context compacted', body: '', status: 'done' },
        { id: 'a1', kind: 'text', label: 'Assistant', body: 'hi' },
      ],
      { streaming: false },
    );
    const kinds = items.map((item) => item.kind);
    expect(kinds).not.toContain('todos');
    expect(kinds).not.toContain('focus');
    expect(kinds).toContain('compaction');
  });
});

describe('session lifecycle markers', () => {
  it('recognizes start-marker labels for every provider and rejects real step labels', () => {
    for (const label of [
      'Starting agent',
      'Claude Code session',
      'Cursor session',
      'Antigravity session',
      'OpenCode session',
      '  antigravity SESSION  ',
    ]) {
      expect(isSessionLifecycleLabel(label)).toBe(true);
    }
    for (const label of ['shell', 'read', 'session', 'Restore session state', '', undefined]) {
      expect(isSessionLifecycleLabel(label)).toBe(false);
    }
  });

  it('keeps a turn of only Starting agent and Antigravity session markers as bare placeholders', () => {
    const items = coalesceStreamItems(
      [
        {
          id: 'start-agent',
          kind: 'activity',
          label: 'Starting agent',
          status: 'running',
          body: '',
        },
        {
          id: 'session-start',
          kind: 'activity',
          label: 'Antigravity session',
          status: 'start',
          body: '',
        },
      ],
      { streaming: true },
    );

    expect(items).toHaveLength(1);
    const group = items[0];
    expect(group !== undefined && isStepGroup(group)).toBe(true);
    if (group !== undefined && isStepGroup(group)) {
      expect(group.steps.length).toBeGreaterThan(0);
      expect(group.steps.every((step) => isBarePlaceholderStep(step))).toBe(true);
      expect(group.steps.some((step) => step.label === 'Antigravity session')).toBe(false);
    }
  });

  it('drops the Antigravity session marker from the step list once a tool step follows', () => {
    const items = coalesceStreamItems(
      [
        {
          id: 'session-start',
          kind: 'activity',
          label: 'Antigravity session',
          status: 'start',
          body: '',
        },
        {
          id: 'read-start',
          kind: 'tool_start',
          tool: 'Read',
          label: 'Read',
          taskId: 'read-1',
          status: 'running',
          body: '{"filePath":"README.md"}',
        },
        {
          id: 'read-end',
          kind: 'tool_end',
          tool: 'Read',
          label: 'Read',
          taskId: 'read-1',
          status: 'completed',
          body: '',
        },
      ],
      { streaming: false },
    );

    expect(items).toHaveLength(1);
    const group = items[0];
    expect(group !== undefined && isStepGroup(group)).toBe(true);
    if (group !== undefined && isStepGroup(group)) {
      expect(group.steps.map((step) => step.label)).toEqual(['Read']);
      expect(group.steps.some((step) => step.label === 'Antigravity session')).toBe(false);
      expect(group.summaryHeadline).toBe('Read · README.md');
    }
  });

  it('keeps a failed session-lifecycle activity visible while cancelled and finished ones stay hidden', () => {
    const base = { stepKind: 'activity' as const, label: 'Close session', body: '' };
    expect(isBarePlaceholderStep({ ...base, status: 'failed' })).toBe(false);
    expect(isBarePlaceholderStep({ ...base, status: 'cancelled' })).toBe(true);
    expect(isBarePlaceholderStep({ ...base, status: 'finish' })).toBe(true);

    const items = coalesceStreamItems(
      [
        {
          id: 'read-start',
          kind: 'tool_start',
          tool: 'Read',
          label: 'Read',
          taskId: 'read-1',
          status: 'running',
          body: '{"filePath":"README.md"}',
        },
        {
          id: 'read-end',
          kind: 'tool_end',
          tool: 'Read',
          label: 'Read',
          taskId: 'read-1',
          status: 'completed',
          body: '',
        },
        {
          id: 'close-failed',
          kind: 'activity',
          label: 'Close session',
          status: 'failed',
          body: '',
        },
      ],
      { streaming: false },
    );

    const group = items[0];
    expect(group !== undefined && isStepGroup(group)).toBe(true);
    if (group !== undefined && isStepGroup(group)) {
      expect(group.steps.map((step) => step.label)).toEqual(['Read', 'Close session']);
      expect(group.steps.find((step) => step.label === 'Close session')?.status).toBe('failed');
    }
  });

  it('treats a Claude Code session marker the same way as Antigravity', () => {
    const items = coalesceStreamItems(
      [
        {
          id: 'session-start',
          kind: 'activity',
          label: 'Claude Code session',
          status: 'start',
          body: '',
        },
        {
          id: 'read-start',
          kind: 'tool_start',
          tool: 'Read',
          label: 'Read',
          taskId: 'read-1',
          status: 'running',
          body: '{"filePath":"README.md"}',
        },
        {
          id: 'read-end',
          kind: 'tool_end',
          tool: 'Read',
          label: 'Read',
          taskId: 'read-1',
          status: 'completed',
          body: '',
        },
      ],
      { streaming: false },
    );

    expect(items).toHaveLength(1);
    const group = items[0];
    expect(group !== undefined && isStepGroup(group)).toBe(true);
    if (group !== undefined && isStepGroup(group)) {
      expect(group.steps.map((step) => step.label)).toEqual(['Read']);
      expect(group.steps.some((step) => step.label === 'Claude Code session')).toBe(false);
    }
  });
});

const liveEvent = (overrides: Record<string, unknown>, id: string) =>
  patchToStreamEvent(overrides as unknown as CanvasPatchEvent, id);

/** A patch event that must map to a stream part; the fixtures below all do. */
const present = <T>(value: T | null): T => {
  if (value === null) {
    throw new Error('event mapped to null');
  }
  return value;
};

describe('thinking chunks with a shared taskId', () => {
  it('merge into one thinking step with the concatenated body', () => {
    const items = coalesceStreamItems(
      [
        { id: 'th-1', kind: 'thinking', label: 'Thinking', taskId: 'step-1', body: 'Planning ' },
        { id: 'th-2', kind: 'thinking', label: 'Thinking', taskId: 'step-1', body: 'the change' },
        { id: 'th-3', kind: 'thinking', label: 'Thinking', taskId: 'step-1', body: '.' },
      ],
      { streaming: true },
    );

    expect(items).toHaveLength(1);
    const group = items[0];
    expect(group !== undefined && isStepGroup(group)).toBe(true);
    if (group !== undefined && isStepGroup(group)) {
      expect(group.steps).toHaveLength(1);
      expect(group.steps[0]?.stepKind).toBe('thinking');
      expect(group.steps[0]?.body).toBe('Planning the change.');
      expect(group.thinkingCount).toBe(1);
    }
  });
});

describe('live turn header time', () => {
  it('resolves a header time from live tool events carrying ts', () => {
    const start = Date.parse('2026-12-01T10:15:30.000Z');
    const events = [
      liveEvent(
        { kind: 'tool_start', tool: 'read', title: 'Read file', status: 'running', ts: start },
        'l-1',
      ),
      liveEvent(
        { kind: 'tool_end', tool: 'read', title: 'Read file', status: 'done', ts: start + 1_000 },
        'l-2',
      ),
    ].filter((ev): ev is NonNullable<typeof ev> => ev !== null);
    const turns = groupAssistantTurns(coalesceStreamItems(events, { streaming: true }), {
      streaming: true,
    });
    const turn = turns.find((item) => isAssistantTurn(item));
    expect(turn).toBeDefined();
    expect(formatTimeLabel(turn?.kind === 'assistant_turn' ? turn.timestamp : undefined)).not.toBe(
      '--:--',
    );
  });

  it('resolves a header time from a live assistant text event carrying ts', () => {
    const events = [
      liveEvent(
        {
          kind: 'activity',
          title: 'Build',
          status: 'finish',
          ts: Date.parse('2026-12-01T10:20:00.000Z'),
        },
        'l-3',
      ),
      {
        id: 'l-4',
        kind: 'text' as const,
        label: 'Assistant',
        role: 'assistant' as const,
        body: 'Done.',
        timestamp: '2026-12-01T10:20:05.000Z',
      },
    ].filter((ev): ev is NonNullable<typeof ev> => ev !== null);
    const turns = groupAssistantTurns(coalesceStreamItems(events, { streaming: false }), {
      streaming: false,
    });
    const turn = turns.find((item) => isAssistantTurn(item));
    expect(turn?.kind === 'assistant_turn' ? formatTimeLabel(turn.timestamp) : '--:--').not.toBe(
      '--:--',
    );
  });
});

describe('subagent tool names', () => {
  it('normalizes MCP and provider prefixes the way the Go decoder does', () => {
    expect(normalizeSubagentToolName('mcp__fabrik__subagent_run')).toBe('subagent_run');
    expect(normalizeSubagentToolName('tools.fabrik.subagent_run')).toBe('subagent_run');
    expect(normalizeSubagentToolName('fabrik_subagent_run')).toBe('subagent_run');
    expect(normalizeSubagentToolName(' Subagent_Run ')).toBe('subagent_run');
    expect(normalizeSubagentToolName(undefined)).toBe('');
  });

  it('recognizes prefixed subagent_run launchers', () => {
    expect(isSubagentToolName('mcp__fabrik__subagent_run')).toBe(true);
    expect(isSubagentToolName('fabrik_subagent_run')).toBe(true);
    expect(isSubagentToolName('tools.fabrik.subagent_run')).toBe(true);
    expect(isSubagentToolName('task')).toBe(true);
    expect(isSubagentToolName('read')).toBe(false);
    expect(isSubagentToolName(undefined)).toBe(false);
  });
});

describe('subagent_run coalescing', () => {
  it('keeps two sequential subagent_run calls for one agent as sibling subagent steps', () => {
    const items = coalesceStreamItems(
      [
        {
          id: 'run-1-start',
          kind: 'tool_start',
          tool: 'mcp__fabrik__subagent_run',
          label: 'subagent_run',
          taskId: 'sub:builder:1',
          agent: 'builder',
          status: 'running',
          body: '{"agent":"builder"}',
        },
        {
          id: 'run-1-end',
          kind: 'tool_end',
          tool: 'mcp__fabrik__subagent_run',
          label: 'subagent_run',
          taskId: 'sub:builder:1',
          agent: 'builder',
          status: 'done',
          body: 'first pass done',
        },
        {
          id: 'run-2-start',
          kind: 'tool_start',
          tool: 'mcp__fabrik__subagent_run',
          label: 'subagent_run',
          taskId: 'sub:builder:2',
          agent: 'builder',
          status: 'running',
          body: '{"agent":"builder"}',
        },
        {
          id: 'run-2-end',
          kind: 'tool_end',
          tool: 'mcp__fabrik__subagent_run',
          label: 'subagent_run',
          taskId: 'sub:builder:2',
          agent: 'builder',
          status: 'done',
          body: 'second pass done',
        },
      ],
      { streaming: false },
    );

    const group = items[0];
    expect(group !== undefined && isStepGroup(group)).toBe(true);
    if (group !== undefined && isStepGroup(group)) {
      expect(group.steps.map((step) => step.taskId)).toEqual(['sub:builder:1', 'sub:builder:2']);
      expect(group.steps.every((step) => step.stepKind === 'subagent')).toBe(true);
      expect(group.steps[0]?.children).toHaveLength(0);
      expect(group.steps[1]?.children).toHaveLength(0);
    }
  });

  it('nests live child events under the running subagent, not an earlier finished one', () => {
    const items = coalesceStreamItems(
      [
        // builder #1 keeps running and will receive the live child events.
        {
          id: 'b1-start',
          kind: 'tool_start',
          tool: 'mcp__fabrik__subagent_run',
          label: 'subagent_run',
          taskId: 'sub:b:1',
          agent: 'builder',
          status: 'running',
          body: '',
        },
        // builder #2 starts later and finishes first.
        {
          id: 'b2-start',
          kind: 'tool_start',
          tool: 'mcp__fabrik__subagent_run',
          label: 'subagent_run',
          taskId: 'sub:b:2',
          agent: 'builder',
          status: 'running',
          body: '',
        },
        {
          id: 'b2-end',
          kind: 'tool_end',
          tool: 'mcp__fabrik__subagent_run',
          label: 'subagent_run',
          taskId: 'sub:b:2',
          agent: 'builder',
          status: 'done',
          body: 'done',
        },
        // Live child of builder #1: distinct taskId, no parentTaskId.
        {
          id: 'child-start',
          kind: 'tool_start',
          tool: 'read',
          label: 'read',
          taskId: 'sub:abc:1',
          agent: 'builder',
          status: 'running',
          body: '',
        },
        {
          id: 'child-end',
          kind: 'tool_end',
          tool: 'read',
          label: 'read',
          taskId: 'sub:abc:1',
          agent: 'builder',
          status: 'done',
          body: '',
        },
      ],
      { streaming: true },
    );

    const group = items[0];
    expect(group !== undefined && isStepGroup(group)).toBe(true);
    if (group !== undefined && isStepGroup(group)) {
      const running = group.steps.find((step) => step.taskId === 'sub:b:1');
      const finished = group.steps.find((step) => step.taskId === 'sub:b:2');
      expect(running?.status).toBe('running');
      expect(finished?.status).toBe('done');
      expect(running?.children.map((child) => child.taskId)).toEqual(['sub:abc:1']);
      expect(running?.children[0]?.status).toBe('done');
      expect(finished?.children).toHaveLength(0);
    }
  });
});

describe('html_render events', () => {
  const REF = { id: 'hr_0123456789ab', title: 'Issue status mix', height: 280 };

  const renderStart = liveEvent(
    {
      kind: 'tool_start',
      tool: 'fabrik_chat_render_html',
      title: 'Issue status mix',
      status: 'running',
      ts: Date.parse('2026-12-14T10:00:00.000Z'),
    },
    'r-start',
  );
  const renderEnd = liveEvent(
    {
      kind: 'tool_end',
      tool: 'fabrik_chat_render_html',
      title: 'Issue status mix',
      status: 'completed',
      detail: '',
      ts: Date.parse('2026-12-14T10:00:02.000Z'),
    },
    'r-end',
  );
  const renderEvent = liveEvent({ kind: 'html_render', html_render: REF }, 'r-part');
  const reply = liveEvent({ reply: 'Here it is.' }, 'r-text');

  it('becomes its own part instead of a step, in arrival order', () => {
    const items = coalesceStreamItems(
      [present(renderStart), present(renderEnd), present(renderEvent), present(reply)],
      { streaming: false },
    );

    expect(items.map((item) => item.kind)).toEqual(['step_group', 'html_render', 'text']);
    const part = items[1];
    expect(part !== undefined && part.kind === 'html_render' ? part.htmlRender : null).toEqual(REF);
  });

  it('never lands inside a work fold and never renders as a step', () => {
    const items = coalesceStreamItems(
      [present(renderStart), present(renderEvent), present(renderEnd)],
      { streaming: false },
    );

    const groups = items.filter((item) => isStepGroup(item));
    expect(groups).toHaveLength(1);
    const group = groups[0];
    if (group !== undefined && isStepGroup(group)) {
      expect(group.steps).toHaveLength(1);
      expect(group.steps[0]?.stepKind).toBe('tool');
    }
    expect(items.filter((item) => item.kind === 'html_render')).toHaveLength(1);
    expect(
      items
        .filter((item) => isStepGroup(item))
        .flatMap((item) => (isStepGroup(item) ? item.steps : []))
        .some((step) => step.stepKind === 'activity'),
    ).toBe(false);
  });

  it('annotates the render tool step with the reference of the event', () => {
    const items = coalesceStreamItems(
      [present(renderStart), present(renderEnd), present(renderEvent)],
      { streaming: false },
    );

    const group = items[0];
    if (group === undefined || !isStepGroup(group)) {
      throw new Error('expected a step group');
    }
    expect(group.steps[0]?.htmlRender).toEqual(REF);
  });

  it('attaches parallel render references to distinct steps one to one', () => {
    const secondRef = { id: 'hr_987654321abc', title: 'Second page', height: 400 };
    const firstStart = liveEvent(
      {
        kind: 'tool_start',
        tool: 'fabrik_chat_render_html',
        title: 'First page',
        status: 'running',
        task_id: 'render-1',
      },
      'p1-start',
    );
    const secondStart = liveEvent(
      {
        kind: 'tool_start',
        tool: 'fabrik_chat_render_html',
        title: 'Second page',
        status: 'running',
        task_id: 'render-2',
      },
      'p2-start',
    );
    const firstEnd = liveEvent(
      {
        kind: 'tool_end',
        tool: 'fabrik_chat_render_html',
        title: 'First page',
        status: 'completed',
        task_id: 'render-1',
      },
      'p1-end',
    );
    const secondEnd = liveEvent(
      {
        kind: 'tool_end',
        tool: 'fabrik_chat_render_html',
        title: 'Second page',
        status: 'completed',
        task_id: 'render-2',
      },
      'p2-end',
    );
    const firstRender = liveEvent({ kind: 'html_render', html_render: REF }, 'p1-render');
    const secondRender = liveEvent({ kind: 'html_render', html_render: secondRef }, 'p2-render');

    const items = coalesceStreamItems(
      [
        present(firstStart),
        present(secondStart),
        present(firstEnd),
        present(secondEnd),
        present(firstRender),
        present(secondRender),
      ],
      { streaming: false },
    );

    const group = items[0];
    if (group === undefined || !isStepGroup(group)) {
      throw new Error('expected a step group');
    }
    expect(group.steps).toHaveLength(2);
    expect(group.steps[0]?.htmlRender).toBeDefined();
    expect(group.steps[1]?.htmlRender).toBeDefined();
    expect(group.steps[0]?.htmlRender?.id).not.toBe(group.steps[1]?.htmlRender?.id);
    expect(new Set(group.steps.map((step) => step.htmlRender?.id))).toEqual(
      new Set([REF.id, secondRef.id]),
    );
  });

  it('keeps the part in the turn that produced it', () => {
    const turns = groupAssistantTurns(
      coalesceStreamItems(
        [present(renderStart), present(renderEnd), present(renderEvent), present(reply)],
        { streaming: false },
      ),
      { streaming: false },
    );

    expect(turns).toHaveLength(1);
    const turn = turns[0];
    if (turn === undefined || !isAssistantTurn(turn)) {
      throw new Error('expected an assistant turn');
    }
    expect(turn.parts.some((part) => !isStepGroup(part) && part.kind === 'html_render')).toBe(true);
  });
});
