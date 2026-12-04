import { describe, expect, test } from 'bun:test';
import type { Issue } from '../types/issue';
import {
  buildFlowIssueOptions,
  buildWorkflowSavePayload,
  extractManualInputs,
  flowUsesIssueContext,
  parseFlowDefinitionJson,
  validateFlowDefinition,
} from './flow-store-helpers';

describe('parseFlowDefinitionJson', () => {
  test('preserves workflow category, workflow description, and per-node descriptions', () => {
    const raw = JSON.stringify({
      id: 'flow-local-ci-gate',
      slug: 'local-ci-gate',
      title: 'Local Machine CI',
      description: 'Auto-detects repo toolchains and runs local gates.',
      category: 'Machine CI',
      nodes: [
        {
          id: 'n_trigger',
          kind: 'trigger.manual',
          title: 'Repo CI Trigger',
          description: 'Starts a local CI run against the active repo.',
          position: { x: 80, y: 192 },
        },
        {
          id: 'n_gate',
          kind: 'control.quality_gate',
          title: 'Auto-Detect Stack Gates',
          description: 'Runs detected Go, Bun, Rust, or Python checks.',
          position: { x: 384, y: 192 },
          config: { auto_detect: true, profile: 'full' },
        },
      ],
      edges: [
        {
          id: 'e1',
          from: 'n_trigger',
          from_port: 'out',
          to: 'n_gate',
          to_port: 'in',
        },
      ],
    });

    const parsed = parseFlowDefinitionJson(raw);
    expect(parsed.slug).toBe('local-ci-gate');
    expect(parsed.category).toBe('Machine CI');
    expect(parsed.description).toBe('Auto-detects repo toolchains and runs local gates.');
    expect(parsed.nodes).toHaveLength(2);
    expect(parsed.nodes[0]?.description).toBe('Starts a local CI run against the active repo.');
    expect(parsed.nodes[1]?.config).toEqual({ auto_detect: true, profile: 'full' });
    expect(flowUsesIssueContext(parsed)).toBe(false);
  });

  test('flowUsesIssueContext detects issue-driven flows and buildFlowIssueOptions prioritizes ready issues', () => {
    const issueDef = parseFlowDefinitionJson(
      JSON.stringify({
        id: 'flow-ai',
        slug: 'ai-tdd-auto-heal',
        title: 'AI Auto-Heal',
        description: '',
        nodes: [
          {
            id: 't',
            kind: 'trigger.issue_ready',
            title: 'Ready Issue',
            position: { x: 0, y: 0 },
          },
        ],
        edges: [],
      }),
    );
    expect(flowUsesIssueContext(issueDef)).toBe(true);
    expect(flowUsesIssueContext(null)).toBe(false);

    const issues: readonly Issue[] = [
      { id: 'fab-done', title: 'Finished', status: 'done', priority: 1, kind: 'task' },
      { id: 'fab-open', title: 'Blocked task', status: 'blocked', priority: 0, kind: 'bug' },
      { id: 'fab-ready', title: 'Ready task', status: 'open', priority: 2, kind: 'feature' },
    ];
    const opts = buildFlowIssueOptions(issues, ['fab-ready']);
    expect(opts.map((o) => o.value)).toEqual(['', 'fab-ready', 'fab-open']);
    expect(opts[0]?.label).toContain('Auto');
    expect(opts[1]?.label).toContain('[ready] fab-ready');
  });

  test('round-trips enabled, env, concurrency, if, and extracts manual inputs', () => {
    const raw = JSON.stringify({
      id: 'flow-actions',
      slug: 'actions',
      title: 'Actions',
      description: 'Test',
      enabled: true,
      timeout_sec: 600,
      env: { CI: 'true' },
      concurrency: { group: 'ci-main', mode: 'cancel' },
      nodes: [
        {
          id: 't1',
          kind: 'trigger.manual',
          title: 'Dispatch',
          position: { x: 0, y: 0 },
          config: {
            inputs: [
              {
                name: 'profile',
                label: 'Profile',
                type: 'choice',
                options: ['fast', 'full'],
                default: 'fast',
              },
            ],
          },
        },
        {
          id: 'n1',
          kind: 'connector.app_cli',
          title: 'Run',
          position: { x: 200, y: 0 },
          if: 'always()',
          working_directory: 'cli',
          timeout_sec: 120,
          continue_on_error: true,
          env: { FOO: 'bar' },
          config: { command: 'go test ./...' },
        },
      ],
      edges: [{ id: 'e1', from: 't1', from_port: 'out', to: 'n1', to_port: 'in' }],
    });
    const parsed = parseFlowDefinitionJson(raw);
    expect(parsed.enabled).toBe(true);
    expect(parsed.timeout_sec).toBe(600);
    expect(parsed.env).toEqual({ CI: 'true' });
    expect(parsed.concurrency).toEqual({ group: 'ci-main', mode: 'cancel' });
    expect(parsed.nodes[1]?.if).toBe('always()');
    expect(parsed.nodes[1]?.continue_on_error).toBe(true);

    const inputs = extractManualInputs(parsed);
    expect(inputs).toHaveLength(1);
    expect(inputs[0]?.name).toBe('profile');

    const payload = buildWorkflowSavePayload(parsed, parsed.slug, parsed.title);
    expect(payload.enabled).toBe(true);
    expect(payload.concurrency).toEqual({ group: 'ci-main', mode: 'cancel' });

    const rep = validateFlowDefinition(parsed);
    expect(rep.valid).toBe(true);
  });
});
