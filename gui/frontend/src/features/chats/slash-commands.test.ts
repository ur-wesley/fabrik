import { describe, expect, it } from 'bun:test';
import {
  SLASH_AGENT,
  SLASH_COMMANDS,
  SLASH_CONTROL_IDS,
  agentForSlashId,
  controlSlashForId,
  slashSubmitDecision,
  flowSlashCommand,
  VERIFY_INLINE_PROMPT,
} from './slash-commands';

describe('control-plane slash commands', () => {
  it('registers /do, /delegate, /worktree, /ship, /pause, /resume and /retry', () => {
    const ids = SLASH_COMMANDS.map((cmd) => cmd.id);
    for (const id of ['do', 'delegate', 'worktree', 'ship', 'pause', 'resume', 'retry']) {
      expect(ids).toContain(id);
    }
    expect(SLASH_COMMANDS.map((cmd) => cmd.id)).not.toContain('tracker');
    expect(SLASH_CONTROL_IDS.has('ship')).toBe(true);
    expect(controlSlashForId('WORKTREE')).toBe('worktree');
    expect(controlSlashForId('build')).toBeNull();
  });

  it('routes control commands to the control plane with their args', () => {
    expect(slashSubmitDecision('/worktree')).toEqual({
      kind: 'control',
      id: 'worktree',
      action: 'worktree',
      args: '',
    });
    expect(slashSubmitDecision('/worktree status')).toEqual({
      kind: 'control',
      id: 'worktree',
      action: 'worktree',
      args: 'status',
    });
    expect(slashSubmitDecision('/ship commit refresh tokens')).toEqual({
      kind: 'control',
      id: 'ship',
      action: 'ship',
      args: 'commit refresh tokens',
    });
    expect(slashSubmitDecision('/pause')).toEqual({
      kind: 'control',
      id: 'pause',
      action: 'pause',
      args: '',
    });
    expect(slashSubmitDecision('/resume')).toEqual({
      kind: 'control',
      id: 'resume',
      action: 'resume',
      args: '',
    });
    expect(slashSubmitDecision('/retry run-42')).toEqual({
      kind: 'control',
      id: 'retry',
      action: 'retry',
      args: 'run-42',
    });
    expect(slashSubmitDecision('/delegate build implement login')).toEqual({
      kind: 'control',
      id: 'delegate',
      action: 'delegate',
      args: 'build implement login',
    });
  });

  it('keeps a bare /ship on the legacy archive flow', () => {
    expect(slashSubmitDecision('/ship')).toEqual({
      kind: 'flow',
      id: 'ship',
      agent: agentForSlashId('ship'),
    });
  });

  it('routes /do through the Build agent as a tracked prompt', () => {
    expect(SLASH_AGENT.do).toBe('build');
    expect(slashSubmitDecision('/do fix the typo')).toEqual({
      kind: 'agent',
      id: 'do',
      agent: 'build',
      message: '/do fix the typo',
    });
    expect(slashSubmitDecision('/do')).toEqual({
      kind: 'agent',
      id: 'do',
      agent: 'build',
      message: null,
    });
  });

  it('routes /discuss, /plan, /build to their modes and /verify inline', () => {
    expect(slashSubmitDecision('/discuss caching')).toEqual({
      kind: 'agent',
      id: 'discuss',
      agent: 'discuss',
      message: '/discuss caching',
    });
    expect(slashSubmitDecision('/discuss')).toEqual({
      kind: 'agent',
      id: 'discuss',
      agent: 'discuss',
      message: null,
    });
    expect(slashSubmitDecision('/plan dark mode')).toEqual({
      kind: 'agent',
      id: 'plan',
      agent: 'architect',
      message: '/plan dark mode',
    });
    expect(slashSubmitDecision('/build implement x')).toEqual({
      kind: 'agent',
      id: 'build',
      agent: 'build',
      message: '/build implement x',
    });
    expect(slashSubmitDecision('/verify')).toEqual({
      kind: 'agent',
      id: 'verify',
      agent: 'build',
      message: VERIFY_INLINE_PROMPT,
    });
    expect(slashSubmitDecision('/verify slow test')).toEqual({
      kind: 'agent',
      id: 'verify',
      agent: 'build',
      message: '/verify slow test',
    });
  });

  it('registers /rewind in the utilities section', () => {
    const ids = SLASH_COMMANDS.map((cmd) => cmd.id);
    expect(ids).toContain('rewind');
    const rewind = SLASH_COMMANDS.find((cmd) => cmd.id === 'rewind');
    expect(rewind?.hint).toBe('/rewind');
  });

  it('routes /rewind to the local rewind handler', () => {
    expect(slashSubmitDecision('/rewind')).toEqual({ kind: 'local', id: 'rewind' });
    expect(slashSubmitDecision('  /REWIND  ')).toEqual({ kind: 'local', id: 'rewind' });
  });

  it('routes /compact with or without focus instructions to the local compact handler', () => {
    expect(slashSubmitDecision('/compact')).toEqual({ kind: 'local', id: 'compact' });
    expect(slashSubmitDecision('/compact focus auth')).toEqual({ kind: 'local', id: 'compact' });
  });
});

describe('flow slash commands', () => {
  it('parses /skip with and without a stage', () => {
    expect(flowSlashCommand('/skip')).toEqual({ kind: 'skip', gate: null, invalid: null });
  });

  it('parses /why', () => {
    expect(flowSlashCommand('/why')).toEqual({ kind: 'why' });
  });

  it('returns null for plain text and other commands', () => {
    expect(flowSlashCommand('skip the plan')).toBeNull();
    expect(flowSlashCommand('/plan dark mode')).toBeNull();
    expect(flowSlashCommand('/skipped')).toBeNull();
    expect(flowSlashCommand('')).toBeNull();
  });
});

it('sends the retired /visualize as plain text and runs board and approval commands locally', () => {
  expect(SLASH_COMMANDS.map((cmd) => cmd.id)).not.toContain('visualize');
  for (const text of ['/visualize', '/visualize this', '@visualize this'])
    expect(slashSubmitDecision(text)).toEqual({ kind: 'send' });
  for (const id of ['accept', 'canvas', 'link-files'])
    expect(slashSubmitDecision('/' + id)).toEqual({ kind: 'local', id });
});
