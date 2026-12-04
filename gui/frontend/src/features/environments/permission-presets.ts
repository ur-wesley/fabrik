import {
  Capability,
  type Permissions,
} from '../../../bindings/github.com/ur-wesley/fabrik/gui/internal/remoteserver/models';

export type PresetId = 'full' | 'work' | 'view';
export type PresetOrCustom = PresetId | 'custom';

export interface CapabilityInfo {
  readonly id: Capability;
  readonly label: string;
  readonly hint: string;
}

export interface PresetInfo {
  readonly id: PresetId;
  readonly label: string;
  readonly caps: readonly Capability[];
}

/** Every capability a device can hold, in the order the editor lists them. */
export const CAPABILITIES: readonly CapabilityInfo[] = [
  { id: Capability.CapView, label: 'View', hint: 'See projects and chats on this machine' },
  {
    id: Capability.CapChat,
    label: 'Chat with agents',
    hint: 'Send messages to agents in shared projects',
  },
  { id: Capability.CapRun, label: 'Run work', hint: 'Start agent runs and scheduled work' },
  {
    id: Capability.CapEdit,
    label: 'Edit project data',
    hint: 'Change tasks, notes and canvas content',
  },
  {
    id: Capability.CapGitWrite,
    label: 'Git write',
    hint: 'Commit, push and switch branches in shared repos',
  },
  {
    id: Capability.CapTerminal,
    label: 'Terminal',
    hint: 'Open terminals and run commands on this machine',
  },
  {
    id: Capability.CapAddProjects,
    label: 'Add projects',
    hint: 'Create new projects inside shared folders',
  },
  {
    id: Capability.CapMachineSetup,
    label: 'Machine setup',
    hint: 'Change machine-level settings and tools',
  },
  {
    id: Capability.CapPortForward,
    label: 'Port forwarding',
    hint: 'Forward listening ports from this machine to localhost',
  },
];

const ALL_CAPS: readonly Capability[] = CAPABILITIES.map((cap) => cap.id);

export const PRESETS: readonly PresetInfo[] = [
  { id: 'full', label: 'Full access', caps: ALL_CAPS },
  {
    id: 'work',
    label: 'Work on projects',
    caps: [
      Capability.CapView,
      Capability.CapChat,
      Capability.CapRun,
      Capability.CapEdit,
      Capability.CapGitWrite,
      Capability.CapAddProjects,
    ],
  },
  { id: 'view', label: 'View only', caps: [Capability.CapView] },
];

/** The capabilities a preset grants. */
export function presetCaps(id: PresetId): Capability[] {
  const preset = PRESETS.find((item) => item.id === id);
  return [...(preset?.caps ?? [Capability.CapView])];
}

/** Label shown for a preset, or for a configuration that matches none of them. */
export function presetLabel(id: PresetOrCustom): string {
  if (id === 'custom') {
    return 'Custom';
  }
  return PRESETS.find((item) => item.id === id)?.label ?? 'Custom';
}

function sameCaps(a: ReadonlySet<Capability>, b: readonly Capability[]): boolean {
  return a.size === b.length && b.every((cap) => a.has(cap));
}

/**
 * The preset a device matches. A device limited to some projects is always Custom, and View is
 * always on, so it is counted whether or not it is listed.
 */
export function presetOf(
  caps: readonly Capability[] | null | undefined,
  allProjects: boolean,
): PresetOrCustom {
  if (!allProjects) {
    return 'custom';
  }
  const held = new Set<Capability>([Capability.CapView, ...(caps ?? [])]);
  const match = PRESETS.find((preset) => sameCaps(held, preset.caps));
  return match?.id ?? 'custom';
}

/** The permissions a device gets from a preset on all projects, as the editor and the server both read them. */
export function presetPermissions(id: PresetId): Permissions {
  return { preset: id, all_projects: true, projects: [], caps: presetCaps(id) };
}
