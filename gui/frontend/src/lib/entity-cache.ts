import { api } from './api';
import type { FilePreview } from '../../bindings/github.com/ur-wesley/fabrik/gui/models';
import type { AppEntityRef } from './entity-links';
import { entityRefKey, fileRefFocusLine } from './entity-links';
import type { CanvasThought } from '../types/canvas';
import type { IssueDetail } from '../types/issue';
import type { Observation } from '../types/memory';

export type EntityPreview =
  | { readonly kind: 'issue'; readonly title: string; readonly detail: IssueDetail }
  | { readonly kind: 'observation'; readonly title: string; readonly detail: Observation }
  | { readonly kind: 'thought'; readonly title: string; readonly detail: CanvasThought }
  | { readonly kind: 'file'; readonly title: string; readonly detail: FilePreview }
  | { readonly kind: 'generic'; readonly title: string; readonly snippet: string };

interface CacheEntry {
  readonly at: number;
  readonly preview: EntityPreview;
}

const TTL_MS = 60_000;
const FILE_EXIST_TTL_MS = 30_000;
const MAX_ENTITY_CACHE_ENTRIES = 250;
const MAX_FILE_EXISTENCE_ENTRIES = 250;
const cache = new Map<string, CacheEntry>();
const inflight = new Map<string, Promise<EntityPreview | null>>();
const fileExistenceCache = new Map<
  string,
  { readonly at: number; readonly existing: Set<string> }
>();
const fileExistenceInflight = new Map<string, Promise<FileRefsExistenceResult>>();

function lruGet<V>(map: Map<string, V>, key: string): V | undefined {
  const val = map.get(key);
  if (val !== undefined) {
    map.delete(key);
    map.set(key, val);
  }
  return val;
}

function lruSet<V>(map: Map<string, V>, key: string, val: V, max: number): void {
  map.delete(key);
  map.set(key, val);
  while (map.size > max) {
    const oldest = map.keys().next();
    if (oldest.done === true) {
      break;
    }
    map.delete(oldest.value);
  }
}

function stale(entry: CacheEntry): boolean {
  return Date.now() - entry.at > TTL_MS;
}

export function entityCacheSize(): number {
  return cache.size;
}

export function invalidateEntityCache(): void {
  cache.clear();
  inflight.clear();
  fileExistenceCache.clear();
  fileExistenceInflight.clear();
}

export interface FileRefsExistenceResult {
  readonly existing: Set<string>;
  readonly verified: boolean;
}

export async function filterExistingFileRefs(
  repoPath: string,
  refs: readonly string[],
): Promise<FileRefsExistenceResult> {
  const repo = repoPath.trim();
  if (repo === '' || refs.length === 0) {
    return { existing: new Set(), verified: false };
  }
  const unique = [...new Set(refs.filter((ref) => ref.trim() !== ''))].toSorted();
  const batchKey = `${repo}\0${unique.join('\n')}`;
  const hit = lruGet(fileExistenceCache, batchKey);
  if (hit !== undefined && Date.now() - hit.at <= FILE_EXIST_TTL_MS) {
    return { existing: hit.existing, verified: true };
  }
  const pending = fileExistenceInflight.get(batchKey);
  if (pending !== undefined) {
    return pending;
  }
  const job = (async (): Promise<FileRefsExistenceResult> => {
    const res = await api.existingRepoFiles(repo, unique);
    if (!res.isOk()) {
      return { existing: new Set(unique), verified: false };
    }
    const existing = new Set(res.value);
    lruSet(fileExistenceCache, batchKey, { at: Date.now(), existing }, MAX_FILE_EXISTENCE_ENTRIES);
    return { existing, verified: true };
  })();
  fileExistenceInflight.set(batchKey, job);
  try {
    return await job;
  } finally {
    fileExistenceInflight.delete(batchKey);
  }
}

export function previewCacheKey(ref: AppEntityRef, repoPath: string | null): string {
  const repo = (repoPath ?? '').trim();
  return `${repo}\0${entityRefKey(ref)}`;
}

export async function loadEntityPreview(
  ref: AppEntityRef,
  repoPath: string | null,
): Promise<EntityPreview | null> {
  const key = previewCacheKey(ref, repoPath);
  const hit = lruGet(cache, key);
  if (hit !== undefined && !stale(hit)) {
    return hit.preview;
  }
  const pending = inflight.get(key);
  if (pending !== undefined) {
    return pending;
  }
  const job = (async (): Promise<EntityPreview | null> => {
    const repo = repoPath ?? '';
    if (ref.kind === 'issue' && repo !== '') {
      const res = await api.showIssue(repo, ref.id);
      if (!res.isOk()) {
        return { kind: 'generic', title: ref.id, snippet: res.error.message };
      }
      return { kind: 'issue', title: res.value.title, detail: res.value };
    }
    if (ref.kind === 'observation' && repo !== '') {
      const res = await api.memDetail(repo, ref.id);
      if (!res.isOk()) {
        return { kind: 'generic', title: ref.id, snippet: res.error.message };
      }
      return { kind: 'observation', title: res.value.title, detail: res.value };
    }
    if (ref.kind === 'thought') {
      const res = await api.canvasGetThought(ref.id);
      if (!res.isOk()) {
        return { kind: 'generic', title: ref.id, snippet: res.error.message };
      }
      const title = res.value.title.trim() !== '' ? res.value.title : ref.id;
      return { kind: 'thought', title, detail: res.value };
    }
    if (ref.kind === 'board') {
      const res = await api.canvasGetBoard(ref.id);
      if (!res.isOk()) {
        return { kind: 'generic', title: ref.id, snippet: res.error.message };
      }
      const title = (res.value.title ?? '').trim() || ref.id;
      return { kind: 'generic', title, snippet: res.value.id };
    }
    if (ref.kind === 'project') {
      const res = await api.canvasGetProject(ref.id);
      if (!res.isOk()) {
        return { kind: 'generic', title: ref.id, snippet: res.error.message };
      }
      const title = (res.value.title ?? '').trim() || ref.id;
      return { kind: 'generic', title, snippet: res.value.id };
    }
    if (ref.kind === 'queue') {
      const res = await api.canvasGetQueueJob(ref.id);
      if (!res.isOk()) {
        return { kind: 'generic', title: ref.id, snippet: res.error.message };
      }
      const label = res.value.issue_id ?? res.value.thought_id ?? ref.id;
      return {
        kind: 'generic',
        title: `${res.value.kind} · ${label}`,
        snippet: res.value.status,
      };
    }
    if (ref.kind === 'outcome') {
      const res = await api.canvasGetOutcome(ref.id);
      if (!res.isOk()) {
        return { kind: 'generic', title: ref.id, snippet: res.error.message };
      }
      return { kind: 'generic', title: ref.id, snippet: res.value.summary };
    }
    if (ref.kind === 'chat') {
      const res = await api.canvasGetACPSession(ref.id);
      if (!res.isOk()) {
        return { kind: 'generic', title: ref.id, snippet: res.error.message };
      }
      const title = (res.value.title ?? '').trim() || 'Chat session';
      return { kind: 'generic', title, snippet: res.value.model };
    }
    if (ref.kind === 'file' && repo !== '') {
      const res = await api.previewRepoFile(repo, ref.id, fileRefFocusLine(ref));
      if (!res.isOk()) {
        return { kind: 'generic', title: ref.id, snippet: res.error.message };
      }
      const detail = res.value;
      const title = detail.path !== '' ? detail.path : ref.id;
      return { kind: 'file', title, detail };
    }
    if (ref.kind === 'symbol' && repo !== '') {
      const res = await api.graphContext360(repo, ref.id, {
        budget: 2000,
        nodes: 24,
        snip: false,
      });
      if (!res.isOk()) {
        return { kind: 'generic', title: ref.id, snippet: res.error.message };
      }
      return {
        kind: 'generic',
        title: ref.id,
        snippet:
          res.value.symbol.name !== '' ? res.value.symbol.name : res.value.symbol.id || 'Symbol',
      };
    }
    return { kind: 'generic', title: ref.id, snippet: 'Open in app' };
  })();
  inflight.set(key, job);
  const result = await job;
  inflight.delete(key);
  if (result !== null) {
    lruSet(cache, key, { at: Date.now(), preview: result }, MAX_ENTITY_CACHE_ENTRIES);
  }
  return result;
}
