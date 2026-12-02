import type { WikiBuildSnapshot } from '../../../bindings/github.com/ur-wesley/fabrik/cli/canvasapi/models';
import {
  isWikiBuildStage,
  isWikiPageStatus,
  type WikiBuildProgressEvent,
  type WikiPageStatus,
} from '../../lib/api/wiki';
import type { WikiBuildPageState, WikiBuildState } from './wiki-build-store';

const ACTIVITY_CAP = 50;

// An outline page the engine has not started yet has no status on the wire, so it is queued.
function toPageStatus(raw: string | undefined): WikiPageStatus {
  return raw !== undefined && isWikiPageStatus(raw) ? raw : 'queued';
}

export function stateFromSnapshot(snap: WikiBuildSnapshot): WikiBuildState {
  const startedAt = Date.parse(snap.started_at);
  return {
    runId: snap.run_id,
    mode: modeFor(snap.mode, snap.provider),
    stage: isWikiBuildStage(snap.stage) ? snap.stage : 'graph',
    provider: snap.provider,
    model: snap.model,
    startedAt: Number.isNaN(startedAt) ? Date.now() : startedAt,
    finishedAt: 0,
    pages: (snap.pages ?? []).map((p) => ({
      slug: p.slug,
      title: p.title,
      status: toPageStatus(p.status),
      ...(nonEmpty(p.error) ? { error: p.error } : {}),
      ...(nonEmpty(p.parent_slug) ? { parentSlug: p.parent_slug } : {}),
    })),
    activity: [],
    currentSlug: snap.current_slug,
    currentTitle: snap.current_title,
    totalPages: snap.total_pages,
    completedPages: snap.completed_pages,
    error: '',
    warnings: [],
    counts: null,
  };
}

// The mode a run reports, or when it reports none, the provider rule: a run with a provider is an AI build.
function modeFor(mode: string | undefined, provider: string | undefined): 'ai' | 'deterministic' {
  if (mode === 'ai' || mode === 'deterministic') {
    return mode;
  }
  return nonEmpty(provider) ? 'ai' : 'deterministic';
}

// The first event of a run started elsewhere carries its repo, run id and stage; the rest of the state fills in
// from the events that follow.
export function stateFromEvent(ev: WikiBuildProgressEvent): WikiBuildState {
  return {
    runId: ev.run_id,
    mode: modeFor(ev.mode, ev.provider),
    stage: ev.stage,
    provider: ev.provider ?? '',
    model: ev.model ?? '',
    startedAt: Date.now(),
    finishedAt: 0,
    pages: [],
    activity: [],
    currentSlug: '',
    currentTitle: '',
    totalPages: 0,
    completedPages: 0,
    error: '',
    warnings: [],
    counts: null,
  };
}

// Restores the engine's running builds. A repo with a live local build is left alone: its own events, or the
// run id its start call returns, are authoritative. A run that already finished here is never restored.

export function nonEmpty(value: string | undefined): value is string {
  return value !== undefined && value !== '';
}

export function appendActivity(
  list: readonly string[],
  line: string | undefined,
): readonly string[] {
  if (!nonEmpty(line) || list[list.length - 1] === line) {
    return list;
  }
  return [...list, line].slice(-ACTIVITY_CAP);
}

export function applyPageEvent(
  pages: readonly WikiBuildPageState[],
  ev: WikiBuildProgressEvent,
): readonly WikiBuildPageState[] {
  if (ev.stage === 'outline') {
    return (ev.pages ?? []).map((p) => ({
      slug: p.slug,
      title: p.title,
      status: 'queued',
      ...(nonEmpty(p.parent_slug) ? { parentSlug: p.parent_slug } : {}),
    }));
  }
  if (!nonEmpty(ev.current_slug) || ev.page_status === undefined) {
    return pages;
  }
  const slug = ev.current_slug;
  const status = ev.page_status;
  // A failed AI page carries its reason in the warning; the error field is the fallback.
  const reason = [ev.warning, ev.error].find(nonEmpty);
  const error = status === 'failed' ? reason : undefined;
  if (!pages.some((p) => p.slug === slug)) {
    return [...pages, { slug, title: ev.current_title ?? slug, status, error }];
  }
  return pages.map((p) => (p.slug === slug ? { ...p, status, error } : p));
}

// Go omits zero counters, so any one present marks a done event that carries the summary.
export function hasCounts(ev: WikiBuildProgressEvent): boolean {
  return [
    ev.pages_written,
    ev.pages_cached,
    ev.pages_failed,
    ev.pages_updated,
    ev.pages_reanchored,
    ev.pages_kept,
  ].some((n) => n !== undefined);
}
