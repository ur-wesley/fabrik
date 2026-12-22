import type { CanvasACPProvider } from '../../types/canvas';
import {
  findHighlightRanges,
  tokenizeQuery,
  type HighlightRange,
} from '../../lib/search-highlight';
import type { HostedDecisionModelKey } from './decision-models-meta';
import type { SettingsSearchEntry } from './settings-search-catalog';
import type { SectionId } from './settings-ui';

export { findHighlightRanges, tokenizeQuery, type HighlightRange };
export {
  buildSettingsSearchCatalog,
  type BuildSettingsCatalogInput,
  type SettingsSearchEntry,
} from './settings-search-catalog';

const SECTION_IDS: readonly SectionId[] = [
  'workspace',
  'project',
  'environments',
  'this-machine',
  'cli',
  'provider',
  'usage',
  'orchestration',
  'decision',
  'notifications',
  'shortcuts',
  'about',
];

export function matchesSearchQuery(
  query: string,
  ...fields: readonly (string | undefined)[]
): boolean {
  const tokens = tokenizeQuery(query);
  if (tokens.length === 0) {
    return true;
  }
  const haystack = fields
    .filter((f): f is string => typeof f === 'string' && f !== '')
    .join('\n')
    .toLowerCase();
  if (haystack === '') {
    return false;
  }
  return tokens.every((token) => haystack.includes(token));
}

export function entryMatches(entry: SettingsSearchEntry, query: string): boolean {
  return matchesSearchQuery(query, entry.group, entry.label, entry.hint, ...(entry.keywords ?? []));
}

export function countMatchesBySection(
  entries: readonly SettingsSearchEntry[],
  query: string,
): Record<SectionId, number> {
  const counts: Record<SectionId, number> = {
    workspace: 0,
    project: 0,
    environments: 0,
    'this-machine': 0,
    cli: 0,
    provider: 0,
    usage: 0,
    orchestration: 0,
    decision: 0,
    notifications: 0,
    shortcuts: 0,
    about: 0,
  };
  if (query.trim() === '') {
    return counts;
  }
  for (const entry of entries) {
    if (entryMatches(entry, query)) {
      counts[entry.section] += 1;
    }
  }
  return counts;
}

export function totalSearchMatches(counts: Readonly<Record<SectionId, number>>): number {
  let total = 0;
  for (const id of SECTION_IDS) {
    total += counts[id];
  }
  return total;
}

export function matchingProviderTabs(
  entries: readonly SettingsSearchEntry[],
  query: string,
): ReadonlySet<CanvasACPProvider> {
  const set = new Set<CanvasACPProvider>();
  if (query.trim() === '') {
    return set;
  }
  for (const entry of entries) {
    if (
      entry.section === 'provider' &&
      entry.providerTab !== undefined &&
      entryMatches(entry, query)
    ) {
      set.add(entry.providerTab);
    }
  }
  return set;
}

export function matchingDecisionTabs(
  entries: readonly SettingsSearchEntry[],
  query: string,
): ReadonlySet<HostedDecisionModelKey> {
  const set = new Set<HostedDecisionModelKey>();
  if (query.trim() === '') {
    return set;
  }
  for (const entry of entries) {
    if (
      entry.section === 'decision' &&
      entry.decisionTab !== undefined &&
      entryMatches(entry, query)
    ) {
      set.add(entry.decisionTab);
    }
  }
  return set;
}
