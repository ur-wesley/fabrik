import { describe, expect, it } from 'bun:test';
import type { StreamWorkStep } from './stream-coalescer';
import {
  classifyWorkStep,
  formatWorkedDuration,
  parseMCPToolIdentity,
  summarizeWorkSteps,
  workStepDisplayLabel,
  workStepIconClass,
} from './work-summary';

function toolStep(tool: string, inputSummary: string, id = 't1', label?: string): StreamWorkStep {
  return {
    id,
    stepKind: 'tool',
    label: label ?? tool,
    body: '',
    preview: '',
    inputSummary,
    outputBody: '',
    tool,
    status: 'done',
    children: [],
  };
}

describe('classifyWorkStep', () => {
  it('maps read and grep tools', () => {
    expect(classifyWorkStep(toolStep('read', 'cli/foo.go'))).toBe('read');
    expect(classifyWorkStep(toolStep('grep', 'pattern'))).toBe('code-search');
    expect(classifyWorkStep(toolStep('shell', 'git status'))).toBe('command');
  });

  it('classifies qualified MCP tools separately from file reads and formats clean labels', () => {
    const step = toolStep('mcp__dokploy-mcp__application-readLogs', 'app=web');
    expect(parseMCPToolIdentity(step.tool, step.label)).toEqual({
      server: 'dokploy-mcp',
      tool: 'application-readLogs',
    });
    expect(classifyWorkStep(step)).toBe('mcp');
    expect(workStepIconClass(step)).toContain('i-mdi-puzzle-outline');
    expect(workStepDisplayLabel(step)).toBe('dokploy-mcp · application-readLogs · app=web');
    expect(summarizeWorkSteps([step, toolStep('mcp_list_tools', 'dokploy-mcp')])).toBe(
      'Used MCP 2 times',
    );
    // Bare tool='mcp', label='Execute' keeps legacy 'other' behavior.
    expect(classifyWorkStep(toolStep('mcp', '', 'legacy', 'Execute'))).toBe('other');
  });
});

describe('summarizeWorkSteps', () => {
  it('builds the T3-style mixed sentence', () => {
    const reads: StreamWorkStep[] = Array.from({ length: 36 }, (_, i) =>
      toolStep('read', `file${i}.ts`),
    );
    const searches: StreamWorkStep[] = Array.from({ length: 12 }, () =>
      toolStep('grep', '**/* in src'),
    );
    const others: StreamWorkStep[] = [
      toolStep('mcp', '', 't-exec-1', 'Execute'),
      toolStep('mcp', '', 't-exec-2', 'Execute'),
    ];
    const summary = summarizeWorkSteps([...reads, ...searches, ...others]);
    expect(summary).toBe('Read 36 files, searched code 12 times, and performed 2 other actions');
  });

  it('keeps single-command style as row label', () => {
    expect(workStepDisplayLabel(toolStep('shell', 'rg -n wiki cli/'))).toBe('rg -n wiki cli/');
  });
});

describe('summarizeWorkSteps labels', () => {
  it('uses Execute for a lone other tool step', () => {
    expect(summarizeWorkSteps([toolStep('mcp', '', 't1', 'Execute')])).toBe('Execute');
  });

  it('uses thinking snippet instead of N steps when only reasoning remains', () => {
    const thinking: StreamWorkStep = {
      id: 'th1',
      stepKind: 'thinking',
      label: 'reasoning',
      body: 'Planning the canvas mutations now.',
      preview: 'Planning the canvas mutations now.',
      inputSummary: '',
      outputBody: '',
      status: 'done',
      children: [],
    };
    const summary = summarizeWorkSteps([thinking]);
    expect(summary.startsWith('Thinking ·')).toBe(true);
    expect(summary).not.toContain('steps');
  });
});

describe('formatWorkedDuration', () => {
  it('formats minutes and seconds', () => {
    const start = '2026-03-23T12:00:00.000Z';
    const end = '2026-03-23T12:04:28.000Z';
    expect(formatWorkedDuration(start, end)).toBe('Worked for 4m 28s');
  });

  it('returns Worked when under one second', () => {
    const t = '2026-03-23T12:00:00.000Z';
    expect(formatWorkedDuration(t, t)).toBe('Worked');
  });
});
