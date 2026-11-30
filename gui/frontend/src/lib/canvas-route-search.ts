import { z } from 'zod';
import type { SectionId as SettingsSectionId } from '../features/settings/settings-ui';
import { normalizeSettingsSection } from '../features/settings/settings-ui';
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

export function parseRootSearch(input: unknown): FabrikRootSearch {
  const r = rootSearchSchema.safeParse(input ?? {});
  return r.success ? r.data : {};
}

export function parseScreenSearch(input: unknown): FabrikScreenSearch {
  const r = screenSearchSchema.safeParse(input ?? {});
  return r.success ? r.data : {};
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
