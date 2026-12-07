import { describe, expect, it } from 'bun:test';
import {
  SLASH_COMMANDS,
  SLASH_COMMAND_BY_ID,
  SLASH_COMMAND_IDS,
  matchLeadingSlashCommand,
  matchSlashCommandsInText,
  parseSlashCommandCodeToken,
} from './slash-commands';

describe('SLASH_COMMAND_IDS / SLASH_COMMAND_BY_ID', () => {
  it('contains every command id lowercased', () => {
    expect(SLASH_COMMAND_IDS.size).toBe(SLASH_COMMANDS.length);
    for (const cmd of SLASH_COMMANDS) {
      expect(SLASH_COMMAND_IDS.has(cmd.id.toLowerCase())).toBe(true);
      expect(SLASH_COMMAND_BY_ID.get(cmd.id.toLowerCase())).toEqual(cmd);
    }
  });

  it('looks up plan case-insensitively via the map', () => {
    expect(SLASH_COMMAND_BY_ID.get('plan')?.hint).toBe('/plan [topic]');
  });
});

describe('matchSlashCommandsInText', () => {
  it('matches a bare command', () => {
    expect(matchSlashCommandsInText('/plan')).toEqual([{ start: 0, end: 5, id: 'plan' }]);
  });

  it('matches mid-sentence commands with correct offsets', () => {
    const text = 'Run /plan dark mode';
    expect(matchSlashCommandsInText(text)).toEqual([{ start: 4, end: 9, id: 'plan' }]);
  });

  it('matches comma and trailing-period delimiters', () => {
    const text = 'Use /plan, then /build.';
    const matches = matchSlashCommandsInText(text);
    expect(matches.map((m) => m.id)).toEqual(['plan', 'build']);
    expect(matches[0]).toEqual({ start: 4, end: 9, id: 'plan' });
    const secondStart = text.indexOf('/build');
    expect(matches[1]).toEqual({ start: secondStart, end: secondStart + 6, id: 'build' });
  });

  it('matches parenthesized and colon-suffixed commands', () => {
    expect(matchSlashCommandsInText('(/discuss)')).toEqual([{ start: 1, end: 9, id: 'discuss' }]);
    expect(matchSlashCommandsInText('/plan:')).toEqual([{ start: 0, end: 5, id: 'plan' }]);
  });

  it('is case-insensitive and normalizes the id', () => {
    expect(matchSlashCommandsInText('/PLAN')).toEqual([{ start: 0, end: 5, id: 'plan' }]);
    expect(matchSlashCommandsInText('Run /Build x')).toEqual([{ start: 4, end: 10, id: 'build' }]);
  });

  it('ignores unknown slash tokens', () => {
    expect(matchSlashCommandsInText('/unknown')).toEqual([]);
    expect(matchSlashCommandsInText('Run /nope x')).toEqual([]);
  });

  it('does not match paths, extensions, versions, or urls', () => {
    expect(matchSlashCommandsInText('/etc/hosts')).toEqual([]);
    expect(matchSlashCommandsInText('/plan.md')).toEqual([]);
    expect(matchSlashCommandsInText('/plan-v2')).toEqual([]);
    expect(matchSlashCommandsInText('/plan/foo')).toEqual([]);
    expect(matchSlashCommandsInText('foo/plan')).toEqual([]);
    expect(matchSlashCommandsInText('https://example.com/plan')).toEqual([]);
  });

  it('matches newline-separated commands', () => {
    const matches = matchSlashCommandsInText('/plan\n/build');
    expect(matches.map((m) => m.id)).toEqual(['plan', 'build']);
  });
});

describe('matchLeadingSlashCommand', () => {
  it('matches a bare leading command', () => {
    expect(matchLeadingSlashCommand('/plan')).toEqual({ start: 0, end: 5, id: 'plan' });
  });

  it('matches a leading command with arguments', () => {
    expect(matchLeadingSlashCommand('/plan dark mode')).toEqual({ start: 0, end: 5, id: 'plan' });
  });

  it('skips leading whitespace in offsets but normalizes the id', () => {
    expect(matchLeadingSlashCommand('  /Plan ')).toEqual({ start: 2, end: 7, id: 'plan' });
  });

  it('returns null for paths, unknown ids, and non-leading commands', () => {
    expect(matchLeadingSlashCommand('/plan.md')).toBeNull();
    expect(matchLeadingSlashCommand('/plan-v2')).toBeNull();
    expect(matchLeadingSlashCommand('/unknown')).toBeNull();
    expect(matchLeadingSlashCommand('hello /plan')).toBeNull();
    expect(matchLeadingSlashCommand('')).toBeNull();
    expect(matchLeadingSlashCommand('   ')).toBeNull();
  });
});

describe('parseSlashCommandCodeToken', () => {
  it('parses exact code tokens case-insensitively', () => {
    expect(parseSlashCommandCodeToken('/plan')).toBe('plan');
    expect(parseSlashCommandCodeToken('  /Plan  ')).toBe('plan');
    expect(parseSlashCommandCodeToken('/BUILD')).toBe('build');
  });

  it('returns null for text, args, paths, and unknown ids', () => {
    expect(parseSlashCommandCodeToken('plan')).toBeNull();
    expect(parseSlashCommandCodeToken('/plan dark')).toBeNull();
    expect(parseSlashCommandCodeToken('/plan.md')).toBeNull();
    expect(parseSlashCommandCodeToken('/unknown')).toBeNull();
    expect(parseSlashCommandCodeToken('')).toBeNull();
    expect(parseSlashCommandCodeToken('/')).toBeNull();
  });
});
