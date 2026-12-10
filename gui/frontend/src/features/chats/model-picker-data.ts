import { z } from 'zod';
import {
  STORAGE_MODEL_FAVORITES_KEY,
  STORAGE_MODEL_RECENTS_KEY,
  STORAGE_MODEL_THINKING_MAP_KEY,
} from '../../core/constants';
import type { PersistenceConfig } from '../../lib/decision-machine';
import { scoreFuzzy } from '../../lib/fuzzy';
import {
  ACP_THINKING_OPTIONS,
  acpProviderIcon,
  acpProviderIconColor,
  acpProviderLabel,
} from '../../types/canvas';

/** One model offered by a provider, with its reasoning metadata (camelCase of ModelInfo). */
export interface ModelPickerOption {
  readonly value: string;
  readonly label: string;
  /** "effort" | "variant" | "none" | "" (unknown), as sent by the backend. */
  readonly reasoningMode?: string;
  /** effort mode: supported levels, ascending. */
  readonly reasoningLevels?: readonly string[];
  /** variant mode: siblings sharing one family are one picker row. */
  readonly family?: string;
  readonly familyLabel?: string;
  /** variant mode: this model's level, or "default" for the unsuffixed member. */
  readonly reasoning?: string;
}

/** How a picker row exposes reasoning: effort/variant rows have levels, none has no control. */
export type ReasoningMode = 'effort' | 'variant' | 'none' | 'unknown';

export interface ReasoningVariantMember {
  readonly level: string;
  readonly id: string;
}

export interface ParsedModelEntry {
  /** Row key: the family for variant rows, otherwise the model id. Favorites and recents use it. */
  readonly value: string;
  /** Model id this row selects at its default level (for variant rows, the default member). */
  readonly modelId: string;
  readonly label: string;
  readonly shortName: string;
  readonly vendor: string;
  readonly mode: ReasoningMode;
  /** Level options for the row's reasoning control. Empty means no control. */
  readonly levels: readonly string[];
  /** Variant rows only: the member model id for each level. */
  readonly members: readonly ReasoningVariantMember[];
}

export const MAX_MODEL_RECENTS = 5;
export const MODEL_PICKER_MAX_SHORTCUTS = 9;

const StringArraySchema = z.array(z.string());
const ThinkingMapSchema = z.record(z.string(), z.string());

const VENDOR_DISPLAY: Readonly<Record<string, string>> = {
  anthropic: 'Anthropic',
  openai: 'OpenAI',
  google: 'Google',
  xai: 'xAI',
  deepseek: 'DeepSeek',
  cursor: 'Grok Build',
};

const THINKING_SHORT_LABELS: Readonly<Record<string, string>> = {
  auto: 'Auto',
  off: 'None',
  minimal: 'Minimal',
  low: 'Low',
  medium: 'Medium',
  high: 'High',
  xhigh: 'Extra High',
  max: 'Max',
};

/** Display order for variant levels; unrecognised levels follow in their backend order. */
const VARIANT_LEVEL_ORDER: readonly string[] = [
  'default',
  'minimal',
  'low',
  'medium',
  'high',
  'xhigh',
  'max',
];

export const MODEL_FAVORITES_CONFIG: PersistenceConfig<'ready', readonly string[]> = {
  storageKey: STORAGE_MODEL_FAVORITES_KEY,
  version: 1,
  statusSchema: z.literal('ready'),
  contextSchema: StringArraySchema,
};

export const MODEL_RECENTS_CONFIG: PersistenceConfig<'ready', readonly string[]> = {
  storageKey: STORAGE_MODEL_RECENTS_KEY,
  version: 1,
  statusSchema: z.literal('ready'),
  contextSchema: StringArraySchema,
};

export const MODEL_THINKING_MAP_CONFIG: PersistenceConfig<
  'ready',
  Readonly<Record<string, string>>
> = {
  storageKey: STORAGE_MODEL_THINKING_MAP_KEY,
  version: 1,
  statusSchema: z.literal('ready'),
  contextSchema: ThinkingMapSchema,
};

export function parseLegacyStringList(raw: unknown): readonly string[] | null {
  return Array.isArray(raw)
    ? raw.filter((entry): entry is string => typeof entry === 'string')
    : null;
}

export function parseLegacyThinkingMap(raw: unknown): Readonly<Record<string, string>> | null {
  const parsed = ThinkingMapSchema.safeParse(raw);
  return parsed.success ? parsed.data : null;
}

function inferVendorFromText(id: string, label: string): string {
  const hay = `${id} ${label}`.toLowerCase();
  if (/\bgemini\b/.test(hay)) {
    return 'google';
  }
  if (/\b(claude|sonnet|opus|haiku)\b/.test(hay)) {
    return 'anthropic';
  }
  if (/\b(gpt|codex|o\d)/.test(hay)) {
    return 'openai';
  }
  if (/\bgrok\b/.test(hay)) {
    return 'xai';
  }
  if (/\bdeepseek\b/.test(hay)) {
    return 'deepseek';
  }
  if (/\bcomposer\b/.test(hay)) {
    return 'cursor';
  }
  return '';
}

function titleCaseVendorSlug(slug: string): string {
  if (slug === '') {
    return '';
  }
  return slug
    .split(/[-_]/)
    .map((part) => `${part.charAt(0).toUpperCase()}${part.slice(1)}`)
    .join(' ');
}

export function vendorDisplayTitle(vendor: string): string {
  const key = vendor.trim().toLowerCase();
  if (key === '') {
    return '';
  }
  const mapped = VENDOR_DISPLAY[key];
  return mapped ?? titleCaseVendorSlug(key);
}

function vendorFor(raw: string, label: string): string {
  const slash = raw.indexOf('/');
  const fromSlash = slash > 0 ? raw.slice(0, slash).toLowerCase() : '';
  return fromSlash !== '' ? fromSlash : inferVendorFromText(raw, label);
}

function shortNameOf(label: string, raw: string): string {
  const labelSlash = label.lastIndexOf('/');
  const shortName = labelSlash >= 0 ? label.slice(labelSlash + 1) : label;
  return shortName !== '' ? shortName : raw;
}

export function normalizeReasoningMode(raw: string | undefined): ReasoningMode {
  switch (raw) {
    case 'effort':
    case 'variant':
    case 'none':
      return raw;
    default:
      return 'unknown';
  }
}

function levelsForMode(mode: ReasoningMode, reasoningLevels: readonly string[] | undefined) {
  switch (mode) {
    case 'effort':
      return ['auto', ...(reasoningLevels ?? [])];
    case 'unknown':
      return ACP_THINKING_OPTIONS.map((entry) => entry.value);
    default:
      return [];
  }
}

function variantLevelRank(level: string): number {
  const index = VARIANT_LEVEL_ORDER.indexOf(level);
  return index === -1 ? VARIANT_LEVEL_ORDER.length : index;
}

/** Orders variant levels default, minimal, low, ... max; unknown levels keep backend order at the end. */
export function orderVariantLevels(levels: readonly string[]): readonly string[] {
  const unique = [...new Set(levels)];
  return unique
    .map((level, index) => ({ level, index }))
    .toSorted((a, b) => variantLevelRank(a.level) - variantLevelRank(b.level) || a.index - b.index)
    .map((entry) => entry.level);
}

export function providerShortLabel(provider: string): string {
  return acpProviderLabel(provider);
}

export function providerIconClass(provider: string): string {
  return acpProviderIcon(provider);
}

export function providerIconColorClass(provider: string): string {
  return acpProviderIconColor(provider);
}

export function favoriteKey(provider: string, modelId: string): string {
  return `${provider}:${modelId}`;
}

export function thinkingShortLabel(level: string): string {
  const key = level.trim().toLowerCase();
  return THINKING_SHORT_LABELS[key] ?? level;
}

/** Label for a row level: auto and default both read "Default". */
export function reasoningLevelLabel(level: string): string {
  const key = level.trim().toLowerCase();
  if (key === 'auto' || key === 'default') {
    return 'Default';
  }
  return thinkingShortLabel(level);
}

/** True when the level means "no explicit reasoning", so the trigger shows no suffix. */
export function isDefaultReasoningLevel(level: string): boolean {
  const key = level.trim().toLowerCase();
  return key === 'auto' || key === 'default';
}

export function readModelThinkingLevel(
  map: Readonly<Record<string, string>>,
  provider: string,
  modelId: string,
): string | undefined {
  const stored = map[favoriteKey(provider, modelId)];
  return stored !== undefined && stored.trim() !== '' ? stored : undefined;
}

export function writeModelThinkingLevel(
  map: Readonly<Record<string, string>>,
  provider: string,
  modelId: string,
  level: string,
): Readonly<Record<string, string>> {
  const key = favoriteKey(provider, modelId);
  return { ...map, [key]: level };
}

export function pickerShortcutBinding(index: number): string | null {
  if (index < 0 || index >= MODEL_PICKER_MAX_SHORTCUTS) {
    return null;
  }
  return `Mod+${index + 1}`;
}

/**
 * Moves `current` one step through `options` (delta is -1 or +1), clamped at both ends (no wrap).
 * A current level missing from `options` steps in from the nearest end.
 */
export function stepReasoningLevel(
  options: readonly string[],
  current: string,
  delta: number,
): string {
  if (options.length === 0) {
    return current;
  }
  const index = options.indexOf(current);
  let base = index;
  if (index === -1) {
    base = delta > 0 ? -1 : options.length;
  }
  const next = Math.min(options.length - 1, Math.max(0, base + delta));
  return options[next] ?? current;
}

/** Builds one picker row from a model without family collapsing. */
export function parseModelEntry(opt: ModelPickerOption): ParsedModelEntry {
  const raw = opt.value.trim();
  const label = opt.label.trim() !== '' ? opt.label.trim() : raw;
  const parsedMode = normalizeReasoningMode(opt.reasoningMode);
  // A variant member listed on its own has no family row to hold its level control.
  const mode: ReasoningMode = parsedMode === 'variant' ? 'none' : parsedMode;
  return {
    value: opt.value,
    modelId: opt.value,
    label,
    shortName: shortNameOf(label, raw),
    vendor: vendorFor(raw, label),
    mode,
    levels: levelsForMode(mode, opt.reasoningLevels),
    members: [],
  };
}

function familyEntry(family: string, members: readonly ModelPickerOption[]): ParsedModelEntry {
  const first = members[0] ?? { value: family, label: family };
  const refs = members.map((member) => ({
    level: (member.reasoning ?? '').trim() || 'default',
    id: member.value,
  }));
  const label = (first.familyLabel ?? '').trim() || first.label.trim() || family;
  const defaultRef = refs.find((ref) => ref.level === 'default') ?? refs[0];
  return {
    value: family,
    modelId: defaultRef?.id ?? family,
    label,
    shortName: shortNameOf(label, family),
    vendor: vendorFor(first.value.trim(), label),
    mode: 'variant',
    levels: orderVariantLevels(refs.map((ref) => ref.level)),
    members: refs,
  };
}

/** True when two members of one family share a level, so one of them could not be selected. */
function hasDuplicateLevels(members: readonly ModelPickerOption[]): boolean {
  const seen = new Set<string>();
  for (const member of members) {
    const level = (member.reasoning ?? '').trim() || 'default';
    if (seen.has(level)) {
      return true;
    }
    seen.add(level);
  }
  return false;
}

/** Row key identity: cmdk lowercases and trims values, so duplicates must collapse here. */
function modelKey(value: string): string {
  return value.trim().toLowerCase();
}

/**
 * Builds the picker rows. With `collapseFamilies`, variant models sharing a family become one row
 * (labelled by familyLabel); otherwise every model is its own row. Row order follows first
 * appearance. Repeated model ids collapse to their first appearance, blank ids are dropped, and a
 * family whose members share a level stays expanded: every distinct model must stay selectable.
 */
export function buildPickerRows(
  options: readonly ModelPickerOption[],
  opts: { readonly collapseFamilies: boolean },
): readonly ParsedModelEntry[] {
  type Group =
    | { readonly family: string; readonly members: ModelPickerOption[] }
    | { readonly single: ModelPickerOption };
  const groups: Group[] = [];
  const byFamily = new Map<string, ModelPickerOption[]>();
  const seenValues = new Set<string>();
  for (const opt of options) {
    const key = modelKey(opt.value);
    if (key === '' || seenValues.has(key)) {
      continue;
    }
    seenValues.add(key);
    const family = (opt.family ?? '').trim();
    const isVariant = normalizeReasoningMode(opt.reasoningMode) === 'variant';
    if (opts.collapseFamilies && isVariant && family !== '') {
      const existing = byFamily.get(family);
      if (existing !== undefined) {
        existing.push(opt);
      } else {
        const members = [opt];
        byFamily.set(family, members);
        groups.push({ family, members });
      }
      continue;
    }
    groups.push({ single: opt });
  }
  const rows: ParsedModelEntry[] = [];
  for (const group of groups) {
    if ('single' in group) {
      rows.push(parseModelEntry(group.single));
      continue;
    }
    if (hasDuplicateLevels(group.members)) {
      for (const member of group.members) {
        rows.push(parseModelEntry(member));
      }
      continue;
    }
    rows.push(familyEntry(group.family, group.members));
  }
  return rows;
}

/** The row showing `modelId`: its own row, or the family row whose member it is. */
export function findRowForModel(
  rows: readonly ParsedModelEntry[],
  modelId: string,
): ParsedModelEntry | undefined {
  return (
    rows.find((row) => row.value === modelId) ??
    rows.find((row) => row.members.some((member) => member.id === modelId))
  );
}

/** Variant rows: the member model id for `level`, if the family has that level. */
export function variantMemberId(row: ParsedModelEntry, level: string): string | undefined {
  return row.members.find((member) => member.level === level)?.id;
}

/**
 * The thread level a row should show. Variant rows follow the current model's member, then a
 * persisted family choice, then "default", then the middle option. Effort and unknown rows use
 * the persisted per-model level, then the thread level for the current model, then "auto"; the
 * result is clamped to the row's levels. Rows without levels resolve to "auto".
 */
export function resolveRowThinkingLevel(opts: {
  readonly row: ParsedModelEntry;
  readonly map: Readonly<Record<string, string>>;
  readonly provider: string;
  readonly currentModelId: string;
  readonly threadThinkingLevel: string;
}): string {
  const { row } = opts;
  if (row.levels.length === 0) {
    return 'auto';
  }
  const stored = readModelThinkingLevel(opts.map, opts.provider, row.value);
  if (row.mode === 'variant') {
    const member = row.members.find((entry) => entry.id === opts.currentModelId);
    if (member !== undefined) {
      return member.level;
    }
    if (stored !== undefined && row.levels.includes(stored)) {
      return stored;
    }
    if (row.levels.includes('default')) {
      return 'default';
    }
    return row.levels[Math.floor(row.levels.length / 2)] ?? 'auto';
  }
  let level = 'auto';
  if (stored !== undefined) {
    level = stored;
  } else if (row.value === opts.currentModelId) {
    level = opts.threadThinkingLevel;
  }
  return row.levels.includes(level) ? level : 'auto';
}

/**
 * Whether thread level `level` is valid for the row that shows `row`. "auto" is always valid;
 * other levels must be among the row's levels.
 */
export function isThinkingLevelValidForRow(
  row: ParsedModelEntry | undefined,
  level: string,
): boolean {
  if (level === 'auto') {
    return true;
  }
  return row !== undefined && row.levels.includes(level);
}

/** Resets `level` to "auto" when `modelId`'s row cannot show it; otherwise returns `level`. */
export function clampThinkingLevelForModel(
  options: readonly ModelPickerOption[],
  modelId: string,
  level: string,
): string {
  const row = findRowForModel(buildPickerRows(options, { collapseFamilies: true }), modelId);
  return isThinkingLevelValidForRow(row, level) ? level : 'auto';
}

/**
 * Best fuzzy score across a variant row's collapsed members: their model ids, their level tokens
 * and the human level labels. Without this a search for a hidden member id (`gpt-5.3-codex-xhigh`)
 * or a level (`xhigh`) would return nothing even though the family row contains it.
 */
function scoreVariantMembers(
  query: string,
  members: readonly ReasoningVariantMember[],
): number | null {
  let best: number | null = null;
  for (const member of members) {
    for (const haystack of [member.id, member.level, reasoningLevelLabel(member.level)]) {
      const score = scoreFuzzy(query, haystack);
      if (score !== null && (best === null || score > best)) {
        best = score;
      }
    }
  }
  return best;
}

export function filterParsedModels(
  list: readonly ParsedModelEntry[],
  rawQuery: string,
): readonly ParsedModelEntry[] {
  const q = rawQuery.trim();
  if (q === '') {
    return list;
  }
  const scored: Array<{ readonly score: number; readonly item: ParsedModelEntry }> = [];
  for (const item of list) {
    const vendorTitle = vendorDisplayTitle(item.vendor);
    const s1 = scoreFuzzy(q, item.shortName);
    const s2 = scoreFuzzy(q, item.label);
    const s3 = scoreFuzzy(q, item.value);
    const s4 = scoreFuzzy(q, item.vendor);
    const s5 = vendorTitle !== '' ? scoreFuzzy(q, vendorTitle) : null;
    const s6 = item.members.length > 0 ? scoreVariantMembers(q, item.members) : null;
    if (s1 === null && s2 === null && s3 === null && s4 === null && s5 === null && s6 === null) {
      continue;
    }
    const best = Math.max(
      s1 !== null ? s1 * 2 : Number.NEGATIVE_INFINITY,
      s2 ?? Number.NEGATIVE_INFINITY,
      s3 ?? Number.NEGATIVE_INFINITY,
      s4 !== null ? s4 - 40 : Number.NEGATIVE_INFINITY,
      s5 !== null ? s5 - 20 : Number.NEGATIVE_INFINITY,
      s6 !== null ? s6 - 30 : Number.NEGATIVE_INFINITY,
    );
    scored.push({ score: best, item });
  }
  return scored.toSorted((a, b) => b.score - a.score).map((entry) => entry.item);
}

export function filterFavoriteModels(
  items: readonly ParsedModelEntry[],
  provider: string,
  favorites: readonly string[],
): readonly ParsedModelEntry[] {
  const favSet = new Set(favorites);
  return items.filter((item) => favSet.has(favoriteKey(provider, item.value)));
}

export function orderModelsForPicker(opts: {
  readonly items: readonly ParsedModelEntry[];
  readonly provider: string;
  readonly recents: readonly string[];
}): readonly ParsedModelEntry[] {
  const prefix = `${opts.provider}:`;
  const byValue = new Map(opts.items.map((item) => [item.value, item]));
  const seen = new Set<string>();
  const out: ParsedModelEntry[] = [];
  for (const key of opts.recents) {
    if (!key.startsWith(prefix)) {
      continue;
    }
    const id = key.slice(prefix.length);
    const found = byValue.get(id);
    if (found === undefined || seen.has(id)) {
      continue;
    }
    seen.add(id);
    out.push(found);
  }
  for (const item of opts.items) {
    if (seen.has(item.value)) {
      continue;
    }
    seen.add(item.value);
    out.push(item);
  }
  return out;
}
