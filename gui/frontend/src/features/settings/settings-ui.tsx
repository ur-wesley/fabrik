import { Show, splitProps, type JSX } from 'solid-js';
import { TruncateTooltip } from '../../components/ui/action-tooltip';
import { SectionLabel } from '../../components/ui/section-label';
import { cn } from '../../lib/utils';
import { HighlightText, searchRowClass, useSettingsSearch } from './settings-highlight';
import { SettingsScopeBadge } from './settings-scope';
import { matchesSearchQuery } from './settings-search';

export type SettingsScope = 'environment' | 'local';

export type SectionId =
  | 'workspace'
  | 'project'
  | 'environments'
  | 'this-machine'
  | 'cli'
  | 'provider'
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
    scope: 'local',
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
      'Fabrik CLI & RTK binary resolution, version parity, MCP readiness, and managed installation.',
    scope: 'environment',
  },
  {
    id: 'provider',
    label: 'Providers',
    icon: 'i-mdi-robot-outline',
    title: 'Providers & Models',
    blurb: 'Global ACP defaults, CLI configuration, usage limits, and enabled models.',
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

export function PaneTitle(props: {
  readonly section: SectionMeta;
  readonly actions?: JSX.Element;
}): JSX.Element {
  const [local] = splitProps(props, ['section', 'actions']);
  return (
    <header class="mb-6 flex flex-wrap items-start justify-between gap-4 border-b border-line pb-4">
      <div class="flex items-start gap-3">
        <span class={cn(local.section.icon, 'mt-1 size-5 text-fg')} aria-hidden="true" />
        <div class="min-w-0">
          <div class="flex flex-wrap items-center gap-2">
            <h2 class="text-heading text-fg">
              <HighlightText text={local.section.title} />
            </h2>
            <SettingsScopeBadge scope={local.section.scope} />
          </div>
          <p class="mt-1 text-body text-muted">
            <HighlightText text={local.section.blurb} />
          </p>
        </div>
      </div>
      <Show when={local.actions !== undefined}>
        <div class="flex flex-wrap items-center gap-2">{local.actions}</div>
      </Show>
    </header>
  );
}

export function SettingCard(props: {
  readonly class?: string;
  readonly children?: JSX.Element;
}): JSX.Element {
  const [local] = splitProps(props, ['class', 'children']);
  return (
    <div class={cn('surface-card overflow-hidden rounded-card text-card-fg', local.class)}>
      {local.children}
    </div>
  );
}

export function SettingRow(props: {
  readonly label: string;
  readonly hint?: string;
  readonly searchKeywords?: string;
  readonly children: JSX.Element;
}): JSX.Element {
  const [local] = splitProps(props, ['label', 'hint', 'searchKeywords', 'children']);
  const search = useSettingsSearch();
  const hasQuery = (): boolean => search.query().trim() !== '';
  const isMatch = (): boolean =>
    hasQuery() && matchesSearchQuery(search.query(), local.label, local.hint, local.searchKeywords);

  return (
    <div
      data-search-match={isMatch() ? 'true' : undefined}
      class={cn(
        'flex items-center justify-between gap-6 border-b border-line px-4 py-3 last:border-b-0',
        searchRowClass(search.query(), isMatch()),
      )}
    >
      <div class="min-w-0">
        <div class="text-body text-fg">
          <HighlightText text={local.label} />
        </div>
        <Show when={local.hint !== undefined && local.hint !== ''}>
          <TruncateTooltip
            title={local.hint ?? ''}
            triggerClass="mt-0.5 block truncate text-meta text-muted"
          >
            <HighlightText text={local.hint ?? ''} />
          </TruncateTooltip>
        </Show>
      </div>
      <div class="shrink-0 text-right text-body text-fg">{local.children}</div>
    </div>
  );
}

export function Field(props: {
  readonly label: string;
  readonly hint?: string;
  readonly searchKeywords?: string;
  readonly children: JSX.Element;
}): JSX.Element {
  const [local] = splitProps(props, ['label', 'hint', 'searchKeywords', 'children']);
  return (
    <SettingRow label={local.label} hint={local.hint} searchKeywords={local.searchKeywords}>
      {local.children}
    </SettingRow>
  );
}

export function GroupLabel(props: { readonly children: JSX.Element }): JSX.Element {
  const [local] = splitProps(props, ['children']);
  return (
    <SectionLabel as="h3" class="mb-2 px-1">
      {typeof local.children === 'string' ? (
        <HighlightText text={local.children} />
      ) : (
        local.children
      )}
    </SectionLabel>
  );
}
