import { describe, expect, test } from 'bun:test';
import type { AgentStreamEvent } from '../../../components/agent-stream/stream-console-helpers';
import {
  artifactKindBadgeVariant,
  artifactKindIcon,
  artifactKindLabel,
} from '../../../lib/artifact-kinds';
import type { CanvasChatArtifact } from '../../../types/canvas';
import { buildContextArtifacts, selectPlanArtifacts } from './chat-artifacts-model';

function persisted(overrides: Partial<CanvasChatArtifact> = {}): CanvasChatArtifact {
  return {
    id: 'cca-1',
    session_id: 'cas-1',
    message_id: 'm-1',
    kind: 'plan',
    title: 'Demo Plan',
    summary: '',
    path: '.fabrik/specs/demo-plan.md',
    abs_path: '/repo/.fabrik/specs/demo-plan.md',
    scope: 'repo',
    mime_type: 'text/markdown',
    request_feedback: false,
    revision: 1,
    created_at: '2026-12-01T10:00:00Z',
    updated_at: '2026-12-01T10:00:00Z',
    ...overrides,
  };
}

function textEvent(id: string, body: string, timestamp = '2026-12-01T10:01:00Z'): AgentStreamEvent {
  return {
    id,
    kind: 'text',
    label: 'Assistant',
    body,
    role: 'assistant',
    timestamp,
  };
}

function toolArtifactEvent(
  id: string,
  artifact: AgentStreamEvent['artifact'],
  timestamp = '2026-12-01T10:02:00Z',
): AgentStreamEvent {
  return {
    id,
    kind: 'tool_end',
    label: 'write_file',
    body: 'wrote file',
    tool: 'write_file',
    timestamp,
    artifact,
  };
}

describe('chat-artifacts-model', () => {
  test('normalizes unknown persisted kinds to file', () => {
    const items = buildContextArtifacts({
      persisted: [persisted({ id: 'x-1', kind: 'mystery', path: 'notes/custom.xyz' })],
      events: [],
    });
    expect(items.length).toBe(1);
    expect(items[0]?.kind).toBe('file');
    expect(items[0]?.source).toBe('persisted');
  });

  test('merges live artifacts before turn completion with backend heuristics', () => {
    const items = buildContextArtifacts({
      persisted: [],
      events: [
        toolArtifactEvent('ev-1', {
          path: '.fabrik/specs/live-plan.md',
          kind: '',
          title: '',
          summary: 'drafting',
        }),
        toolArtifactEvent('ev-2', {
          path: 'docs/guide.md',
          kind: '',
        }),
        toolArtifactEvent('ev-3', {
          path: 'src/app.ts',
          kind: '',
        }),
      ],
    });
    const kinds = items.map((i) => i.kind);
    expect(kinds).toContain('plan');
    expect(kinds).toContain('doc');
    expect(kinds).not.toContain('file');
    const plan = items.find((i) => i.kind === 'plan');
    expect(plan?.source).toBe('live');
    expect(plan?.title).toBe('Live Plan');
  });

  test('deduplicates live paths already represented in persisted', () => {
    const items = buildContextArtifacts({
      persisted: [persisted({ path: '.fabrik/specs/demo-plan.md' })],
      events: [
        toolArtifactEvent('ev-dup', {
          path: '.fabrik/specs/demo-plan.md',
          kind: 'plan',
          title: 'Demo Plan',
        }),
        toolArtifactEvent('ev-base', {
          path: '/repo/.fabrik/specs/demo-plan.md',
          kind: 'plan',
        }),
      ],
    });
    expect(items.length).toBe(1);
    expect(items[0]?.source).toBe('persisted');
  });

  test('indexes inline mermaid and widget blocks with titles and turn anchors', () => {
    const items = buildContextArtifacts({
      persisted: [],
      events: [
        textEvent(
          't-1',
          'Here is a diagram:\n```mermaid\nsequenceDiagram\nA->>B: hi\n```',
          '2026-12-01T10:03:00Z',
        ),
        textEvent(
          't-2',
          'Widget below:\n```fabrik-widget\n<html><head><title>Board Stats</title></head><body><h1>Ignored</h1></body></html>\n```',
          '2026-12-01T10:04:00Z',
        ),
      ],
    });
    const diagram = items.find((i) => i.kind === 'diagram');
    const widget = items.find((i) => i.kind === 'widget');
    expect(diagram?.source).toBe('inline');
    expect(diagram?.title).toBe('Sequence diagram');
    expect(widget?.source).toBe('inline');
    expect(widget?.title).toBe('Board Stats');
    if (diagram?.source === 'inline' && widget?.source === 'inline') {
      expect(diagram.anchorId).toBe('t-1');
      expect(widget.anchorId).toBe('t-1');
    } else {
      throw new Error('expected inline items');
    }
  });

  test('derives widget fallback titles from h1 and defaults', () => {
    const h1 = buildContextArtifacts({
      persisted: [],
      events: [
        textEvent('w-1', '```fabrik-widget\n<html><body><h1>Hello Board</h1></body></html>\n```'),
      ],
    });
    expect(h1[0]?.title).toBe('Hello Board');

    const fallback = buildContextArtifacts({
      persisted: [],
      events: [textEvent('w-2', '```fabrik-widget\n<div>plain</div>\n```')],
    });
    expect(fallback[0]?.title).toBe('Interactive widget');
  });

  test('derives mermaid titles across diagram types', () => {
    const items = buildContextArtifacts({
      persisted: [],
      events: [
        textEvent('m-1', '```mermaid\nflowchart TD\nA-->B\n```'),
        textEvent('m-2', '```mermaid\nerDiagram\nA ||--|| B : has\n```'),
      ],
    });
    const titles = items.map((i) => i.title);
    expect(titles).toContain('Flowchart');
    expect(titles).toContain('ER diagram');
  });

  test('sorts by kind priority then newest updatedAt first', () => {
    const items = buildContextArtifacts({
      persisted: [
        persisted({
          id: 'f-1',
          kind: 'file',
          title: 'Old file',
          path: 'notes/a.txt',
          updated_at: '2026-12-01T12:00:00Z',
        }),
        persisted({
          id: 'p-old',
          kind: 'plan',
          title: 'Old plan',
          path: '.fabrik/specs/old.md',
          updated_at: '2026-12-01T09:00:00Z',
        }),
        persisted({
          id: 'p-new',
          kind: 'plan',
          title: 'New plan',
          path: '.fabrik/specs/new.md',
          updated_at: '2026-12-01T11:00:00Z',
        }),
        persisted({
          id: 'd-1',
          kind: 'doc',
          title: 'Guide',
          path: 'docs/guide.md',
          updated_at: '2026-12-01T11:30:00Z',
        }),
      ],
      events: [],
    });
    expect(items.map((i) => i.title)).toEqual(['New plan', 'Old plan', 'Guide', 'Old file']);
  });

  test('selectPlanArtifacts filters to plans only', () => {
    const items = buildContextArtifacts({
      persisted: [
        persisted({ id: 'p-1', kind: 'plan', path: '.fabrik/specs/a.md' }),
        persisted({
          id: 'd-1',
          kind: 'doc',
          title: 'Guide',
          path: 'docs/guide.md',
        }),
      ],
      events: [textEvent('t-9', '```mermaid\ngraph TD\nA-->B\n```')],
    });
    const plans = selectPlanArtifacts(items);
    expect(plans.length).toBe(1);
    expect(plans[0]?.kind).toBe('plan');
  });

  test('kind helpers map icons labels and badge variants', () => {
    expect(artifactKindIcon('plan')).toBe('i-mdi-file-document-edit-outline');
    expect(artifactKindIcon('diagram')).toBe('i-mdi-graph-outline');
    expect(artifactKindIcon('widget')).toBe('i-mdi-widgets-outline');
    expect(artifactKindLabel('walkthrough')).toBe('Walkthrough');
    expect(artifactKindLabel('diagram')).toBe('Diagram');
    expect(artifactKindBadgeVariant('plan')).toBe('info');
    expect(artifactKindBadgeVariant('walkthrough')).toBe('success');
    expect(artifactKindBadgeVariant('diagram')).toBe('purple');
  });
});
