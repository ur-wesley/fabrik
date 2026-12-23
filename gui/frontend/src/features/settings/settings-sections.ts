/**
 * Pure settings section metadata. Lives outside `settings-ui.tsx` so routers, route
 * search parsing and navigation never pull Solid components into their module graph.
 */

export type SettingsScope = 'environment' | 'local' | 'remote';

export type SectionId =
  | 'workspace'
  | 'project'
  | 'environments'
  | 'this-machine'
  | 'cli'
  | 'provider'
  | 'usage'
  | 'orchestration'
  | 'decision'
  | 'notifications'
  | 'shortcuts'
  | 'about';

export interface SectionMeta {
  readonly id: SectionId;
  readonly label: string;
  readonly icon: string;
  readonly title: string;
  readonly blurb: string;
  readonly scope: SettingsScope;
}

const WORKSPACE: SectionMeta = {
  id: 'workspace',
  label: 'Workspace',
  icon: 'i-mdi-folder-outline',
  title: 'Workspace',
  blurb:
    'Appearance theme, default external editor, open repository tabs, and recent repositories.',
  scope: 'local',
};

export const SECTIONS: readonly SectionMeta[] = [
  WORKSPACE,
  {
    id: 'project',
    label: 'Project',
    icon: 'i-mdi-folder-cog-outline',
    title: 'Project Settings',
    blurb:
      'Git data sharing, sync controls, wiki, project defaults, and session behavior for the active repository.',
    // The pane edits .fabrik/config.toml and runs git sync in the active machine's repo, so on a
    // remote it is that machine's project, not this device's.
    scope: 'remote',
  },
  {
    id: 'environments',
    label: 'Environments',
    icon: 'i-mdi-lan',
    title: 'Environments',
    blurb: 'Remote Fabrik servers this app can work with, and how to pair with them.',
    scope: 'local',
  },
  {
    id: 'this-machine',
    label: 'This machine',
    icon: 'i-mdi-share-variant-outline',
    title: 'This machine',
    blurb:
      'Share this engine with other devices, choose its folders and terminal access, and manage paired devices.',
    scope: 'local',
  },
  {
    id: 'cli',
    label: 'CLI & MCP',
    icon: 'i-mdi-console-line',
    title: 'CLI & MCP Runtime',
    blurb:
      'Fabrik CLI & RTK binary resolution, T3 Code MCP wiring, MCP discovery, and managed installation.',
    scope: 'environment',
  },
  {
    id: 'provider',
    label: 'Providers',
    icon: 'i-mdi-robot-outline',
    title: 'Providers & Models',
    blurb:
      'T3 Engine runtime, global defaults, provider configuration, usage limits, and enabled models.',
    scope: 'environment',
  },
  {
    id: 'usage',
    label: 'Usage',
    icon: 'i-mdi-chart-bar',
    title: 'Usage Insights',
    blurb:
      'Tokens, estimated API-rate cost, cache hits, and quota history across chats and queued jobs.',
    scope: 'environment',
  },
  {
    id: 'orchestration',
    label: 'Build & Agents',
    icon: 'i-mdi-transit-connection-variant',
    title: 'Build & Agents',
    blurb: 'Default build orchestrator, allowed subagents, model routing, and wave retries.',
    scope: 'environment',
  },
  {
    id: 'decision',
    label: 'Decision Models',
    icon: 'i-mdi-scale-balance',
    title: 'Decision Models & Rubric',
    blurb: 'Default decision classifier, local fallback, matrix scoring, and hosted model keys.',
    scope: 'environment',
  },
  {
    id: 'notifications',
    label: 'Sounds & Alerts',
    icon: 'i-mdi-bell-outline',
    title: 'Sounds & Alerts',
    blurb: 'Calm synthesized sounds and native desktop notifications.',
    scope: 'local',
  },
  {
    id: 'shortcuts',
    label: 'Shortcuts',
    icon: 'i-mdi-keyboard-outline',
    title: 'Shortcuts',
    blurb: 'Customize keyboard shortcuts and view built-in chords across the workbench.',
    scope: 'local',
  },
  {
    id: 'about',
    label: 'About',
    icon: 'i-mdi-information-outline',
    title: 'About Fabrik',
    blurb: 'Version details, open-source usages, and embedded engines.',
    scope: 'local',
  },
];

export function isSettingsSection(value: string): value is SectionId {
  return (
    value === 'workspace' ||
    value === 'project' ||
    value === 'environments' ||
    value === 'this-machine' ||
    value === 'cli' ||
    value === 'provider' ||
    value === 'usage' ||
    value === 'orchestration' ||
    value === 'decision' ||
    value === 'notifications' ||
    value === 'shortcuts' ||
    value === 'about'
  );
}

export function normalizeSettingsSection(
  raw: string | undefined,
  fallback: SectionId = 'workspace',
): SectionId {
  if (raw === undefined) {
    return fallback;
  }
  const clean = raw.trim().toLowerCase();
  if (clean === 'providers') {
    return 'provider';
  }
  return isSettingsSection(clean) ? clean : fallback;
}

export function sectionById(id: SectionId): SectionMeta {
  for (const section of SECTIONS) {
    if (section.id === id) {
      return section;
    }
  }
  return WORKSPACE;
}
