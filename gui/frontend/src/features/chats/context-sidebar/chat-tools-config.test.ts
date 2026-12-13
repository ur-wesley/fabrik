import { test, expect } from 'bun:test';
import {
  linkedIssueIds,
  withLinkedIssues,
  applyToolsConfigOverride,
  applySubagentModelOverride,
  resetToolOverrides,
} from './chat-tools-config';
import { extractMentionedFiles } from '../chat-mentions';
test('retains ticket links across skill and model changes and preserves overrides on unlink', () => {
  const raw = withLinkedIssues('{"mcp":{"external":false}}', ['f-123', 'f-123', 'f-456']);
  const withSkill = applyToolsConfigOverride({
    raw,
    kind: 'skills',
    key: 'test',
    nextEnabled: true,
    defaultEnabled: false,
  });
  const config = applySubagentModelOverride({
    raw: withSkill,
    agent: 'builder',
    nextModel: 'test',
  });
  expect(linkedIssueIds(config)).toEqual(['f-123', 'f-456']);
  expect(withLinkedIssues(config, [])).toContain('"external":false');
  expect(linkedIssueIds('invalid')).toEqual([]);
});
test('preserves explicit tracking preferences while editing tool overrides', () => {
  const preferences = {
    tracking: { mode: 'auto' },
    auto_track: false,
    linked_issues: ['f-12345678'],
  };
  const changed = applyToolsConfigOverride({
    raw: JSON.stringify(preferences),
    kind: 'mcp',
    key: 'example',
    nextEnabled: false,
    defaultEnabled: true,
  });
  expect(JSON.parse(changed)).toMatchObject(preferences);
  const model = applySubagentModelOverride({ raw: changed, agent: 'builder', nextModel: 'test' });
  expect(JSON.parse(model)).toMatchObject(preferences);
  expect(JSON.parse(resetToolOverrides(model))).toEqual(preferences);
});
test('typed mentions stay separate from file links', () => {
  expect(
    extractMentionedFiles('@issue:f-42 @symbol:Foo.Do @memory:o-42 @diff @src/app.ts'),
  ).toEqual(['src/app.ts']);
});
