import { describe, expect, it } from 'bun:test';
import { Capability } from '../../../bindings/github.com/ur-wesley/fabrik/gui/internal/remoteserver/models';
import { CAPABILITIES, PRESETS, presetCaps, presetLabel, presetOf } from './permission-presets';

const WORK_CAPS = [
  Capability.CapView,
  Capability.CapChat,
  Capability.CapRun,
  Capability.CapEdit,
  Capability.CapGitWrite,
  Capability.CapAddProjects,
];

describe('permission presets', () => {
  it('lists the nine capabilities with their labels and hints', () => {
    expect(CAPABILITIES.map((cap) => cap.label)).toEqual([
      'View',
      'Chat with agents',
      'Run work',
      'Edit project data',
      'Git write',
      'Terminal',
      'Add projects',
      'Machine setup',
      'Port forwarding',
    ]);
    for (const cap of CAPABILITIES) {
      expect(cap.hint.length).toBeGreaterThan(0);
    }
  });

  it('names the presets Full access, Work on projects and View only', () => {
    expect(PRESETS.map((preset) => [preset.id, preset.label])).toEqual([
      ['full', 'Full access'],
      ['work', 'Work on projects'],
      ['view', 'View only'],
    ]);
    expect(presetCaps('work')).toEqual(WORK_CAPS);
    expect(presetCaps('view')).toEqual([Capability.CapView]);
    expect(presetCaps('full')).toHaveLength(CAPABILITIES.length);
  });

  it('includes port forwarding in the full preset but not in work or view', () => {
    expect(presetCaps('full')).toContain(Capability.CapPortForward);
    expect(presetCaps('work')).not.toContain(Capability.CapPortForward);
    expect(presetCaps('view')).not.toContain(Capability.CapPortForward);
  });

  it('recognises each preset from its capabilities when all projects are shared', () => {
    expect(presetOf(presetCaps('full'), true)).toBe('full');
    expect(presetOf(presetCaps('work'), true)).toBe('work');
    expect(presetOf(presetCaps('view'), true)).toBe('view');
  });

  it('ignores capability order and treats View as always on', () => {
    expect(presetOf([...WORK_CAPS].toReversed(), true)).toBe('work');
    expect(presetOf([], true)).toBe('view');
  });

  it('reports custom when capabilities match no preset', () => {
    expect(presetOf([Capability.CapView, Capability.CapTerminal], true)).toBe('custom');
    expect(presetOf([Capability.CapView, Capability.CapPortForward], true)).toBe('custom');
    expect(presetOf(WORK_CAPS.slice(1), true)).toBe('work');
  });

  it('reports custom when the device is limited to some projects', () => {
    expect(presetOf(presetCaps('work'), false)).toBe('custom');
  });

  it('labels custom as Custom', () => {
    expect(presetLabel('custom')).toBe('Custom');
    expect(presetLabel('work')).toBe('Work on projects');
  });
});
