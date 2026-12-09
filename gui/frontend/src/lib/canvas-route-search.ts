import { z } from 'zod';
import type { SectionId as SettingsSectionId } from '../features/settings/settings-sections';
import { normalizeSettingsSection } from '../features/settings/settings-sections';
import type { CanvasNavPatch } from '../types/canvas';
import type { OverviewSubroute, Screen } from '../types/workspace';
import { isScreen, normalizeOverviewSubroute } from '../types/workspace';

const emptyStr = z
  .union([z.string(), z.number(), z.boolean()])
  .transform((v) => String(v).trim())
  .pipe(z.string());

const optionalStr = z.preprocess(
  (v) => (v === '' || v === null || v === undefined ? undefined : v),
  emptyStr.optional(),
);

/**
 * The Zod schemas stay exported for backwards compatibility (route `validateSearch`,
 * tests, callers that build on `z.infer`). Hot route transitions go through the plain-JS
 * `parseRootSearch` / `parseScreenSearch` below instead, which reproduce the schemas'
 * output exactly without allocating a `safeParse` per navigation.
 */
export const dropSearchSchema = z.enum(['open', 'closed']);

export const rootSearchSchema = z
  .object({
    repo: optionalStr,
    boardId: optionalStr,
    drop: z.preprocess(
      (v) => (v === '' || v === null || v === undefined ? undefined : v),
      dropSearchSchema.optional(),
    ),
  })
  .strip();

export const screenSearchSchema = z
  .object({
    nodeId: optionalStr,
    branchId: optionalStr,
    chatTab: optionalStr,
    itemId: optionalStr,
    outcomeId: optionalStr,
    issueId: optionalStr,
    view: optionalStr,
    status: optionalStr,
    q: optionalStr,
    sessionId: optionalStr,
    filter: optionalStr,
    jobId: optionalStr,
    category: optionalStr,
    obsId: optionalStr,
    kind: optionalStr,
    symbolId: optionalStr,
    pane: optionalStr,
    graph: optionalStr,
    wikiPage: optionalStr,
  })
  .strip();

export type FabrikRootSearch = z.infer<typeof rootSearchSchema>;
export type FabrikScreenSearch = z.infer<typeof screenSearchSchema>;
export type FabrikRouterSearch = FabrikRootSearch & FabrikScreenSearch;

const ROOT_STRING_FIELDS = ['repo', 'boardId'] as const;

const SCREEN_STRING_FIELDS = [
  'nodeId',
  'branchId',
  'chatTab',
  'itemId',
  'outcomeId',
  'issueId',
  'view',
  'status',
  'q',
  'sessionId',
  'filter',
  'jobId',
  'category',
  'obsId',
  'kind',
  'symbolId',
  'pane',
  'graph',
  'wikiPage',
] as const;

type DropValue = 'open' | 'closed';

/**
 * Mirrors `optionalStr`: `null` means "the schema would reject this value" (which fails the
 * whole object parse), `undefined` means "omit the key".
 */
function coerceOptionalString(value: unknown): string | undefined | null {
  if (value === undefined || value === null || value === '') {
    return undefined;
  }
  if (typeof value === 'string') {
    return value.trim();
  }
  if (typeof value === 'number') {
    return Number.isFinite(value) ? String(value) : null;
  }
  if (typeof value === 'boolean') {
    return String(value);
  }
  return null;
}

/** Mirrors the `drop` preprocess + enum: `null` fails the parse, `undefined` omits the key. */
function coerceDrop(value: unknown): DropValue | undefined | null {
  if (value === undefined || value === null || value === '') {
    return undefined;
  }
  if (value === 'open' || value === 'closed') {
    return value;
  }
  return null;
}

function isSearchRecord(input: unknown): input is Readonly<Record<string, unknown>> {
  return typeof input === 'object' && input !== null && !Array.isArray(input);
}

function asSearchRecord(input: unknown): Readonly<Record<string, unknown>> | null {
  return isSearchRecord(input) ? input : null;
}

function collectOptionalStrings<K extends string>(
  source: Readonly<Record<string, unknown>>,
  fields: readonly K[],
): Partial<Record<K, string | undefined>> | null {
  const out: Partial<Record<K, string | undefined>> = {};
  for (const field of fields) {
    if (!(field in source)) {
      continue;
    }
    const coerced = coerceOptionalString(source[field]);
    if (coerced === null) {
      return null;
    }
    out[field] = coerced;
  }
  return out;
}

export function parseRootSearch(input: unknown): FabrikRootSearch {
  const source = asSearchRecord(input ?? {});
  if (source === null) {
    return {};
  }
  const strings = collectOptionalStrings(source, ROOT_STRING_FIELDS);
  if (strings === null) {
    return {};
  }
  const result: FabrikRootSearch = { ...strings };
  if ('drop' in source) {
    const drop = coerceDrop(source['drop']);
    if (drop === null) {
      return {};
    }
    result.drop = drop;
  }
  return result;
}

export function parseScreenSearch(input: unknown): FabrikScreenSearch {
  const source = asSearchRecord(input ?? {});
  if (source === null) {
    return {};
  }
  const strings = collectOptionalStrings(source, SCREEN_STRING_FIELDS);
  if (strings === null) {
    return {};
  }
  return { ...strings };
}

export function parseCanvasSearch(input: unknown): FabrikRouterSearch {
  return { ...parseRootSearch(input), ...parseScreenSearch(input) };
}

export function dropDrawerFromSearch(drop: FabrikRootSearch['drop'] | undefined): boolean | null {
  if (drop === 'open') {
    return true;
  }
  if (drop === 'closed') {
    return false;
  }
  return null;
}

export function dropSearchFromOpen(open: boolean): FabrikRootSearch['drop'] {
  return open ? 'open' : 'closed';
}

export function canvasPatchFromSearch(search: FabrikRouterSearch): CanvasNavPatch {
  return {
    ...(search.boardId !== undefined && search.boardId !== '' ? { boardId: search.boardId } : {}),
    ...(search.sessionId !== undefined && search.sessionId !== ''
      ? { sessionId: search.sessionId }
      : {}),
    ...(search.nodeId !== undefined && search.nodeId !== '' ? { thoughtId: search.nodeId } : {}),
    ...(search.branchId !== undefined && search.branchId !== ''
      ? { branchId: search.branchId }
      : {}),
    ...(search.view === 'gantt' ? { sub: 'gantt' as const } : {}),
  };
}

export function screenFromPathParam(raw: string | undefined, fallback: Screen): Screen {
  // Legacy deep links and bookmarks may still point at the retired Tracker screen.
  if (raw === 'tracker') {
    return 'chats';
  }
  if (raw !== undefined && isScreen(raw)) {
    return raw;
  }
  return fallback;
}

export function screenFromLocation(
  pathname: string,
  paramScreen: string | undefined,
  fallback: Screen,
): Screen {
  const firstSegment = pathname.split('/').filter(Boolean)[0];
  if (firstSegment === 'tracker') {
    return 'chats';
  }
  if (firstSegment === 'settings') {
    return 'settings';
  }
  if (firstSegment === 'overview') {
    return 'overview';
  }
  return screenFromPathParam(paramScreen ?? firstSegment, fallback);
}

export function overviewSubrouteFromPath(
  pathname: string,
  paramSection?: string,
  fallback: OverviewSubroute = 'code',
): OverviewSubroute {
  if (paramSection !== undefined) {
    return normalizeOverviewSubroute(paramSection, fallback);
  }
  const segments = pathname.split('/').filter(Boolean);
  if (segments[0] === 'overview') {
    return normalizeOverviewSubroute(segments[1], 'code');
  }
  return fallback;
}

export function settingsSectionFromPath(
  pathname: string,
  paramSection: string | undefined,
  fallback: SettingsSectionId = 'workspace',
): SettingsSectionId {
  if (paramSection !== undefined) {
    return normalizeSettingsSection(paramSection, fallback);
  }
  const segments = pathname.split('/').filter(Boolean);
  if (segments[0] === 'settings' && segments[1] !== undefined) {
    return normalizeSettingsSection(segments[1], fallback);
  }
  return fallback;
}

export function buildRouterSearch(input: {
  readonly repo: string | null;
  readonly dropDrawerOpen: boolean;
  readonly canvas: CanvasNavPatch;
  readonly screen: Screen;
  readonly prev?: FabrikRouterSearch;
}): FabrikRouterSearch {
  const prev = input.prev ?? {};
  const next: FabrikRouterSearch = {
    ...prev,
    drop: dropSearchFromOpen(input.dropDrawerOpen),
  };
  if (input.repo !== null && input.repo !== '') {
    next.repo = input.repo;
  } else {
    delete next.repo;
  }
  const canvas = input.canvas;
  if (canvas.boardId !== undefined) {
    if (canvas.boardId === null || canvas.boardId === '') {
      delete next.boardId;
    } else {
      next.boardId = canvas.boardId;
    }
  }
  if (canvas.sessionId !== undefined) {
    if (canvas.sessionId === null || canvas.sessionId === '') {
      delete next.sessionId;
    } else {
      next.sessionId = canvas.sessionId;
    }
  }
  if (canvas.thoughtId !== undefined) {
    if (canvas.thoughtId === null || canvas.thoughtId === '') {
      delete next.nodeId;
    } else {
      next.nodeId = canvas.thoughtId;
    }
  }
  if (canvas.branchId !== undefined) {
    if (canvas.branchId === null || canvas.branchId === '') {
      delete next.branchId;
    } else {
      next.branchId = canvas.branchId;
    }
  }
  if (canvas.sub !== undefined) {
    if (canvas.sub === 'gantt') {
      next.view = 'gantt';
    } else {
      delete next.view;
    }
  }
  return next;
}
