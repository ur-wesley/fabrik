import { describe, expect, it } from 'bun:test';
import {
  HINT_MENTIONS,
  activeMentionQuery,
  extractMentionedFiles,
  filterMentionOptions,
  replaceActiveMention,
} from './chat-mentions';

describe('server mention hints', () => {
  it('registers diff, issue, memory and symbol hints', () => {
    expect(HINT_MENTIONS.map((hint) => hint.handle)).toEqual([
      '@diff',
      '@issue:',
      '@memory:',
      '@symbol:',
    ]);
  });

  it('surfaces every hint on a bare @ so users discover server-side expansion', () => {
    const hints = filterMentionOptions('', [], []).filter((item) => item.kind === 'hint');
    expect(hints.map((item) => (item.kind === 'hint' ? item.handle : ''))).toEqual([
      '@diff',
      '@issue:',
      '@memory:',
      '@symbol:',
    ]);
  });

  it('filters hints by id, handle and title', () => {
    const memory = filterMentionOptions('mem', [], []).filter((item) => item.kind === 'hint');
    expect(memory.map((item) => (item.kind === 'hint' ? item.handle : ''))).toEqual(['@memory:']);

    const diff = filterMentionOptions('diff', [], []).filter((item) => item.kind === 'hint');
    expect(diff.map((item) => (item.kind === 'hint' ? item.handle : ''))).toContain('@diff');
  });

  it('matches @issue:123 style queries with arguments', () => {
    expect(activeMentionQuery('review @issue:abc', undefined)).toBe('issue:abc');
    const matches = filterMentionOptions('issue:abc', [], []).filter(
      (item) => item.kind === 'hint',
    );
    expect(matches.map((item) => (item.kind === 'hint' ? item.handle : ''))).toContain('@issue:');
  });

  it('surfaces the issue hint when typing @ticket', () => {
    const ticket = filterMentionOptions('ticket', [], []).filter((item) => item.kind === 'hint');
    expect(ticket.map((item) => (item.kind === 'hint' ? item.handle : ''))).toEqual(['@issue:']);
    const ticketRef = filterMentionOptions('ticket:abc', [], []).filter(
      (item) => item.kind === 'hint',
    );
    expect(ticketRef.map((item) => (item.kind === 'hint' ? item.handle : ''))).toContain('@issue:');
  });

  it('replaces a partial @ query with the picked server hint', () => {
    expect(replaceActiveMention('@di', '@diff').nextDraft).toBe('@diff ');
    expect(replaceActiveMention('review @memo', '@memory:').nextDraft).toBe('review @memory: ');
  });

  it('never mistakes server hints for file mentions', () => {
    expect(extractMentionedFiles('see @diff and @issue:abc and @memory:project')).toEqual([]);
    expect(extractMentionedFiles('see @ticket:abc and @diff')).toEqual([]);
  });
});
