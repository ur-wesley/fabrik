import { describe, expect, it } from 'bun:test';
import { SLASH_COMMANDS, flowSlashCommand } from './slash-commands';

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

  it('returns null for plain text and other commands', () => {
    expect(flowSlashCommand('skip the plan')).toBeNull();
    expect(flowSlashCommand('/plan dark mode')).toBeNull();
    expect(flowSlashCommand('/skipped')).toBeNull();
    expect(flowSlashCommand('')).toBeNull();
  });
});
