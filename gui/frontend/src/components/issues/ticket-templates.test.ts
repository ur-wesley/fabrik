import { describe, expect, test } from 'bun:test';
import type { Issue } from '../../types/issue';
import {
  OPTIONAL_TICKET_SECTIONS,
  collectRepoLabels,
  composeAcceptanceMarkdown,
  composeTicketBody,
  createDraftForTemplate,
  makeListItem,
  parseAcceptanceMarkdown,
  parseMarkdownToSections,
  switchTemplatePreservingDraft,
} from './ticket-templates';

describe('composeTicketBody & parseMarkdownToSections', () => {
  test('omits empty sections and formats prose + numbered steps cleanly', () => {
    const draft = createDraftForTemplate('bug');
    const filled = draft.sections.map((sec) => {
      if (sec.spec.key === 'summary') {
        return { ...sec, value: 'Modal fails to reset after submit' };
      }
      if (sec.spec.key === 'steps') {
        return {
          ...sec,
          steps: [makeListItem('Open New Ticket'), makeListItem('Click Create ticket')],
        };
      }
      return sec;
    });

    const composed = composeTicketBody(filled);
    expect(composed).toBe(
      [
        '## Summary',
        '',
        'Modal fails to reset after submit',
        '',
        '## Steps to Reproduce',
        '',
        '1. Open New Ticket\n2. Click Create ticket',
      ].join('\n'),
    );

    const parsed = parseMarkdownToSections(composed, 'bug');
    expect(parsed.find((s) => s.spec.key === 'summary')?.value).toBe(
      'Modal fails to reset after submit',
    );
    expect(parsed.find((s) => s.spec.key === 'steps')?.steps.map((step) => step.text)).toEqual([
      'Open New Ticket',
      'Click Create ticket',
    ]);
    expect(parsed.find((s) => s.spec.key === 'expected')?.value).toBe('');
  });

  test('preserves optional and custom headings on round-trip', () => {
    const envSpec = OPTIONAL_TICKET_SECTIONS.find((s) => s.key === 'environment');
    expect(envSpec).toBeDefined();

    const markdown = [
      '## Context',
      '',
      'Refactor ticket modal.',
      '',
      '## Environment',
      '',
      'Windows 11 / Wails v3',
      '',
      '## Rollout Notes',
      '',
      'Verify dark mode contrast',
    ].join('\n');

    const parsed = parseMarkdownToSections(markdown, 'task');
    expect(parsed.find((s) => s.spec.key === 'context')?.value).toBe('Refactor ticket modal.');
    expect(parsed.find((s) => s.spec.key === 'environment')?.value).toBe('Windows 11 / Wails v3');
    expect(parsed.find((s) => s.spec.heading === 'Rollout Notes')?.value).toBe(
      'Verify dark mode contrast',
    );
    expect(composeTicketBody(parsed)).toBe(markdown);
  });
});

describe('composeAcceptanceMarkdown & parseAcceptanceMarkdown', () => {
  test('emits checklist lines and parses various markdown list formats', () => {
    const items = [
      makeListItem('Unit tests pass'),
      makeListItem('   '),
      makeListItem('Lint clean'),
    ];
    expect(composeAcceptanceMarkdown(items)).toBe('- [ ] Unit tests pass\n- [ ] Lint clean');

    const parsed = parseAcceptanceMarkdown('- [x] First check\n* Second check\n1. Third check');
    expect(parsed.map((i) => i.text)).toEqual(['First check', 'Second check', 'Third check']);
  });
});

describe('switchTemplatePreservingDraft', () => {
  test('replaces untouched bug defaults when switching to Feature Spec', () => {
    const bugDraft = createDraftForTemplate('bug');
    expect(composeAcceptanceMarkdown(bugDraft.acceptance)).toBe(
      '- [ ] Reproducer test fails before fix and passes after',
    );

    const featureDraft = switchTemplatePreservingDraft(bugDraft, 'feature');
    expect(featureDraft.templateId).toBe('feature');
    expect(featureDraft.sections.map((s) => s.spec.key)).toEqual(['problem', 'solution', 'scope']);
    expect(composeTicketBody(featureDraft.sections)).toBe('');
    expect(composeAcceptanceMarkdown(featureDraft.acceptance)).toBe('');
  });

  test('preserves user-typed section content and edited acceptance criteria across switches', () => {
    const bugDraft = createDraftForTemplate('bug');
    const editedBug = {
      ...bugDraft,
      sections: bugDraft.sections.map((sec) =>
        sec.spec.key === 'expected' ? { ...sec, value: 'Modal closes cleanly' } : sec,
      ),
      acceptance: [makeListItem('Custom verification passes')],
    };

    const featureDraft = switchTemplatePreservingDraft(editedBug, 'feature');
    expect(featureDraft.sections.find((s) => s.spec.key === 'expected')?.value).toBe(
      'Modal closes cleanly',
    );
    expect(featureDraft.sections.find((s) => s.spec.key === 'expected')?.spec.removable).toBe(true);
    expect(featureDraft.acceptance.map((a) => a.text)).toEqual(['Custom verification passes']);
  });
});

describe('collectRepoLabels', () => {
  test('deduplicates, normalizes, and sorts labels across issues', () => {
    const issues: readonly Issue[] = [
      {
        id: 'f-1',
        title: 'One',
        status: 'open',
        priority: 2,
        kind: 'task',
        labels: ['UI', 'auth'],
      },
      {
        id: 'f-2',
        title: 'Two',
        status: 'backlog',
        priority: 1,
        kind: 'bug',
        labels: ['auth', ' Backend ', ''],
      },
    ];
    expect(collectRepoLabels(issues)).toEqual(['auth', 'backend', 'ui']);
  });
});
