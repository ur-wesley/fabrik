import { describe, expect, it } from 'bun:test';
import {
  SLASH_AGENT,
  SLASH_COMMANDS,
  SLASH_CONTROL_IDS,
  agentForSlashId,
  controlSlashForId,
  slashSubmitDecision,
  flowSlashCommand,
} from './slash-commands';

describe('control-plane slash commands', () => {
  it('registers /do, /delegate, /worktree, /ship, /pause, /resume and /retry', () => {
    const ids = SLASH_COMMANDS.map((cmd) => cmd.id);
    for (const id of ['do', 'delegate', 'worktree', 'ship', 'pause', 'resume', 'retry']) {
      expect(ids).toContain(id);
    }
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
});

describe('flow slash commands', () => {
  it('registers skip, mode and why before spec', () => {
    const ids = SLASH_COMMANDS.map((cmd) => cmd.id);
    const specIdx = ids.indexOf('spec');
    for (const id of ['skip', 'mode', 'why']) {
      expect(ids).toContain(id);
      expect(ids.indexOf(id)).toBeLessThan(specIdx);
    }
  });

  it('parses /skip with and without a stage', () => {
    expect(flowSlashCommand('/skip')).toEqual({ kind: 'skip', gate: null, invalid: null });
    expect(flowSlashCommand('/skip plan')).toEqual({ kind: 'skip', gate: 'plan', invalid: null });
    expect(flowSlashCommand('  /SKIP Verify  ')).toEqual({
      kind: 'skip',
      gate: 'verify',
      invalid: null,
    });
    expect(flowSlashCommand('/skip plan now')).toEqual({
      kind: 'skip',
      gate: 'plan',
      invalid: null,
    });
  });

  it('maps an unknown stage to gate null', () => {
    expect(flowSlashCommand('/skip nope')).toEqual({ kind: 'skip', gate: null, invalid: 'nope' });
    expect(flowSlashCommand('/skip shpe')).toEqual({
      kind: 'skip',
      gate: null,
      invalid: 'shpe',
    });
  });

  it('parses /mode and maps unknown modes to null', () => {
    expect(flowSlashCommand('/mode autopilot')).toEqual({
      kind: 'mode',
      mode: 'autopilot',
      invalid: null,
    });
    expect(flowSlashCommand('/mode Manual')).toEqual({
      kind: 'mode',
      mode: 'manual',
      invalid: null,
    });
    expect(flowSlashCommand('/mode')).toEqual({ kind: 'mode', mode: null, invalid: null });
    expect(flowSlashCommand('/mode turbo')).toEqual({ kind: 'mode', mode: null, invalid: 'turbo' });
  });

  it('parses /why', () => {
    expect(flowSlashCommand('/why')).toEqual({ kind: 'why' });
  });

  it('lists flow after why in SLASH_COMMANDS', () => {
    const ids = SLASH_COMMANDS.map((cmd) => cmd.id);
    expect(ids).toContain('flow');
    expect(ids.indexOf('flow')).toBe(ids.indexOf('why') + 1);
  });

  it('parses /flow on|show as shown and /flow off|hide as hidden', () => {
    expect(flowSlashCommand('/flow on')).toEqual({ kind: 'flow', bar: 'shown', invalid: null });
    expect(flowSlashCommand('/flow show')).toEqual({ kind: 'flow', bar: 'shown', invalid: null });
    expect(flowSlashCommand('/flow off')).toEqual({ kind: 'flow', bar: 'hidden', invalid: null });
    expect(flowSlashCommand('/flow hide')).toEqual({ kind: 'flow', bar: 'hidden', invalid: null });
  });

  it('parses /flow auto', () => {
    expect(flowSlashCommand('/flow auto')).toEqual({ kind: 'flow', bar: 'auto', invalid: null });
  });

  it('treats a bare /flow as a toggle', () => {
    expect(flowSlashCommand('/flow')).toEqual({ kind: 'flow', bar: null, invalid: null });
    expect(flowSlashCommand('  /FLOW  ')).toEqual({ kind: 'flow', bar: null, invalid: null });
  });

  it('is case-insensitive for /flow arguments', () => {
    expect(flowSlashCommand('/Flow ON')).toEqual({ kind: 'flow', bar: 'shown', invalid: null });
    expect(flowSlashCommand('/flow  Hide ')).toEqual({
      kind: 'flow',
      bar: 'hidden',
      invalid: null,
    });
  });

  it('maps an unknown /flow argument to bar null with the argument in invalid', () => {
    expect(flowSlashCommand('/flow maybe')).toEqual({
      kind: 'flow',
      bar: null,
      invalid: 'maybe',
    });
  });

  it('returns null for plain text and other commands', () => {
    expect(flowSlashCommand('skip the plan')).toBeNull();
    expect(flowSlashCommand('/plan dark mode')).toBeNull();
    expect(flowSlashCommand('/skipped')).toBeNull();
    expect(flowSlashCommand('')).toBeNull();
  });
});
