import { Events } from '@wailsio/runtime';
import type { ResultAsync } from '@ur-wesley/ts-prelude/result';
import type {
  Idea as RawIdea,
  Link as RawLink,
  Nudges as RawNudges,
  SaveSheetInput as RawSaveSheetInput,
  Settings as RawSettings,
  Sheet as RawSheet,
  Snapshot as RawSnapshot,
} from '../../../bindings/github.com/ur-wesley/fabrik/cli/internal/ideas/models';
import type { IdeaAIStatus as RawAIStatus } from '../../../bindings/github.com/ur-wesley/fabrik/cli/canvasapi/models';
import type {
  Idea,
  IdeaAIStatus,
  IdeaAIStatusView,
  IdeaLink,
  IdeaLinkState,
  IdeaNudges,
  IdeaPosition,
  IdeaPromotedKind,
  IdeaRelation,
  IdeaSettings,
  IdeaSheet,
  IdeaSnapshot,
  IdeaTag,
  IdeaTagSource,
  SaveIdeaSheetInput,
  IdeaSaveOutcome,
} from '../../types/ideas';
import { IDEAS_MOCK_HANDLERS } from './mock/mock-ideas';
import { callResult, requireNonNull } from './runtime';
import { IdeasService } from './services.gen';

export const IDEAS_CHANGED_EVENT = 'ideas:changed';

const DEFAULT_DAILY_LIMIT = 100;

function asTagSource(value: string): IdeaTagSource {
  return value === 'ai' ? 'ai' : 'user';
}

function asAIStatus(value: string): IdeaAIStatus {
  if (value === 'done') {
    return 'done';
  }
  if (value === 'failed') {
    return 'failed';
  }
  return 'pending';
}

function asPromotedKind(value: string): IdeaPromotedKind {
  if (value === 'task' || value === 'thought') {
    return value;
  }
  return '';
}

function asRelation(value: string): IdeaRelation {
  if (value === 'builds_on' || value === 'same_problem' || value === 'contradicts') {
    return value;
  }
  return '';
}

function asLinkState(value: string): IdeaLinkState {
  return value === 'suggested' ? 'suggested' : 'own';
}

function finiteOrNull(value: number | null | undefined): number | null {
  return typeof value === 'number' && Number.isFinite(value) ? value : null;
}

function normalizeTag(raw: { readonly name: string; readonly source: string }): IdeaTag {
  return { name: raw.name, source: asTagSource(raw.source) };
}

export function normalizeIdea(raw: RawIdea): Idea {
  return {
    id: raw.id,
    sheet_id: raw.sheet_id,
    position: raw.position,
    body: raw.body,
    label: raw.label,
    question: raw.question,
    promoted_kind: asPromotedKind(raw.promoted_kind),
    promoted_ref: raw.promoted_ref,
    ai_status: asAIStatus(raw.ai_status),
    ai_provider: raw.ai_provider,
    ai_model: raw.ai_model,
    visited_at: raw.visited_at,
    created_at: raw.created_at,
    updated_at: raw.updated_at,
    x: finiteOrNull(raw.x),
    y: finiteOrNull(raw.y),
    tags: (raw.tags ?? []).map(normalizeTag),
    revision: raw.revision,
    private: raw.private,
    pinned: raw.pinned,
  };
}

function normalizeLink(raw: RawLink): IdeaLink {
  return {
    a_id: raw.a_id,
    b_id: raw.b_id,
    state: asLinkState(raw.state),
    relation: asRelation(raw.relation),
    reason: raw.reason,
  };
}

export function normalizeIdeaSnapshot(raw: RawSnapshot): IdeaSnapshot {
  return {
    ideas: (raw.ideas ?? []).map(normalizeIdea),
    links: (raw.links ?? []).map(normalizeLink),
  };
}

export function normalizeIdeaSheet(raw: RawSheet): IdeaSheet {
  return {
    id: raw.id,
    revision: raw.revision,
    ideas: (raw.ideas ?? []).map(normalizeIdea),
  };
}

export function normalizeIdeaSettings(raw: RawSettings): IdeaSettings {
  const limit = Number.isFinite(raw.daily_limit) ? raw.daily_limit : DEFAULT_DAILY_LIMIT;
  return {
    ai_enabled: raw.ai_enabled,
    notice_seen: raw.notice_seen,
    provider: raw.provider,
    model: raw.model,
    daily_limit: Math.min(1000, Math.max(0, Math.round(limit))),
    auto_nudges: raw.auto_nudges,
  };
}

export function normalizeIdeaNudges(raw: RawNudges): IdeaNudges {
  return {
    questions: raw.questions ?? [],
    directions: raw.directions ?? [],
    provider: raw.provider,
    model: raw.model,
    problem: raw.problem,
  };
}

export function normalizeIdeaAIStatus(raw: RawAIStatus): IdeaAIStatusView {
  return {
    settings: normalizeIdeaSettings(raw.settings),
    resolved_provider: raw.resolved_provider,
    resolved_model: raw.resolved_model,
    unavailable_reason: raw.unavailable_reason,
    runs_today: raw.runs_today,
    last_error: raw.last_error,
  };
}

function toRawSaveInput(input: SaveIdeaSheetInput): RawSaveSheetInput {
  return {
    sheet_id: input.sheet_id,
    base_revision: input.base_revision,
    paragraphs: input.paragraphs.map((paragraph) => ({
      body: paragraph.body,
      private: paragraph.private,
    })),
  };
}

export function isIdeaSheetConflict(error: unknown): boolean {
  const message = error instanceof Error ? error.message : String(error);
  return message.toLowerCase().includes('idea sheet conflict');
}

async function saveSheet(run: () => Promise<RawSheet | null>): Promise<IdeaSaveOutcome> {
  try {
    const raw = await run();
    return { kind: 'saved', sheet: normalizeIdeaSheet(requireNonNull(raw, 'Ideas.SaveSheet')) };
  } catch (error) {
    if (isIdeaSheetConflict(error)) {
      return { kind: 'conflict' };
    }
    throw error;
  }
}

function saveMockOutcome(input: SaveIdeaSheetInput): IdeaSaveOutcome {
  try {
    return { kind: 'saved', sheet: IDEAS_MOCK_HANDLERS.SaveSheet(input) };
  } catch (error) {
    if (isIdeaSheetConflict(error)) {
      return { kind: 'conflict' };
    }
    throw error;
  }
}

/**
 * Subscribes to background updates of the Ideas map. The event carries only IDs; callers reload
 * the snapshot. Outside Wails there is no event bus, so the returned function is a no-op.
 */
export function subscribeIdeasChanged(onChange: () => void): () => void {
  try {
    return Events.On(IDEAS_CHANGED_EVENT, () => onChange());
  } catch {
    return () => {};
  }
}

export const ideasApi = {
  ideasList(): ResultAsync<IdeaSnapshot, Error> {
    return callResult<IdeaSnapshot>(
      async () => normalizeIdeaSnapshot(requireNonNull(await IdeasService.List(), 'Ideas.List')),
      'Ideas.List',
      () => IDEAS_MOCK_HANDLERS.List(),
    );
  },

  ideasGetSheet(id: string): ResultAsync<IdeaSheet, Error> {
    return callResult<IdeaSheet>(
      async () =>
        normalizeIdeaSheet(requireNonNull(await IdeasService.GetSheet(id), 'Ideas.GetSheet')),
      'Ideas.GetSheet',
      () => IDEAS_MOCK_HANDLERS.GetSheet(id),
    );
  },

  /** A stale revision is returned as `{ kind: 'conflict' }`, not as an error. */
  ideasSaveSheet(input: SaveIdeaSheetInput): ResultAsync<IdeaSaveOutcome, Error> {
    return callResult<IdeaSaveOutcome>(
      () => saveSheet(() => IdeasService.SaveSheet(toRawSaveInput(input))),
      'Ideas.SaveSheet',
      () => saveMockOutcome(input),
    );
  },

  ideasSetPositions(positions: readonly IdeaPosition[]): ResultAsync<void, Error> {
    const raw = positions.map((position) => ({
      id: position.id,
      x: position.x,
      y: position.y,
      pinned: position.pinned,
    }));
    return callResult<void>(
      () => IdeasService.SetPositions(raw),
      'Ideas.SetPositions',
      () => IDEAS_MOCK_HANDLERS.SetPositions(positions),
    );
  },

  ideasVisit(id: string): ResultAsync<void, Error> {
    return callResult<void>(
      () => IdeasService.Visit(id),
      'Ideas.Visit',
      () => IDEAS_MOCK_HANDLERS.Visit(id),
    );
  },

  ideasSetPrivate(id: string, isPrivate: boolean): ResultAsync<void, Error> {
    return callResult<void>(
      () => IdeasService.SetPrivate(id, isPrivate),
      'Ideas.SetPrivate',
      () => IDEAS_MOCK_HANDLERS.SetPrivate(id, isPrivate),
    );
  },

  ideasAddTag(id: string, tag: string): ResultAsync<void, Error> {
    return callResult<void>(
      () => IdeasService.AddTag(id, tag),
      'Ideas.AddTag',
      () => IDEAS_MOCK_HANDLERS.AddTag(id, tag),
    );
  },

  ideasRemoveTag(id: string, tag: string): ResultAsync<void, Error> {
    return callResult<void>(
      () => IdeasService.RemoveTag(id, tag),
      'Ideas.RemoveTag',
      () => IDEAS_MOCK_HANDLERS.RemoveTag(id, tag),
    );
  },

  ideasLink(aId: string, bId: string): ResultAsync<void, Error> {
    return callResult<void>(
      () => IdeasService.Link(aId, bId),
      'Ideas.Link',
      () => IDEAS_MOCK_HANDLERS.Link(aId, bId),
    );
  },

  ideasUnlink(aId: string, bId: string): ResultAsync<void, Error> {
    return callResult<void>(
      () => IdeasService.Unlink(aId, bId),
      'Ideas.Unlink',
      () => IDEAS_MOCK_HANDLERS.Unlink(aId, bId),
    );
  },

  ideasDelete(id: string): ResultAsync<void, Error> {
    return callResult<void>(
      () => IdeasService.Delete(id),
      'Ideas.Delete',
      () => IDEAS_MOCK_HANDLERS.Delete(id),
    );
  },

  ideasRestore(id: string): ResultAsync<void, Error> {
    return callResult<void>(
      () => IdeasService.Restore(id),
      'Ideas.Restore',
      () => IDEAS_MOCK_HANDLERS.Restore(id),
    );
  },

  ideasDismissQuestion(id: string): ResultAsync<void, Error> {
    return callResult<void>(
      () => IdeasService.DismissQuestion(id),
      'Ideas.DismissQuestion',
      () => IDEAS_MOCK_HANDLERS.DismissQuestion(id),
    );
  },

  /** Stored questions and directions; never calls the AI. */
  ideasNudges(id: string): ResultAsync<IdeaNudges, Error> {
    return callResult<IdeaNudges>(
      async () =>
        normalizeIdeaNudges(requireNonNull(await IdeasService.Nudges(id), 'Ideas.Nudges')),
      'Ideas.Nudges',
      () => IDEAS_MOCK_HANDLERS.Nudges(id),
    );
  },

  /** Asks the AI for new questions and directions. */
  ideasCreateNudges(id: string): ResultAsync<IdeaNudges, Error> {
    return callResult<IdeaNudges>(
      async () =>
        normalizeIdeaNudges(
          requireNonNull(await IdeasService.CreateNudges(id), 'Ideas.CreateNudges'),
        ),
      'Ideas.CreateNudges',
      () => IDEAS_MOCK_HANDLERS.CreateNudges(id),
    );
  },

  ideasSetPromoted(id: string, kind: 'task' | 'thought', ref: string): ResultAsync<void, Error> {
    return callResult<void>(
      () => IdeasService.SetPromoted(id, kind, ref),
      'Ideas.SetPromoted',
      () => IDEAS_MOCK_HANDLERS.SetPromoted(id, kind, ref),
    );
  },

  ideasAIStatus(): ResultAsync<IdeaAIStatusView, Error> {
    return callResult<IdeaAIStatusView>(
      async () =>
        normalizeIdeaAIStatus(requireNonNull(await IdeasService.AIStatus(), 'Ideas.AIStatus')),
      'Ideas.AIStatus',
      () => IDEAS_MOCK_HANDLERS.AIStatus(),
    );
  },

  ideasSaveSettings(settings: IdeaSettings): ResultAsync<IdeaSettings, Error> {
    return callResult<IdeaSettings>(
      async () =>
        normalizeIdeaSettings(
          requireNonNull(await IdeasService.SaveSettings(settings), 'Ideas.SaveSettings'),
        ),
      'Ideas.SaveSettings',
      () => IDEAS_MOCK_HANDLERS.SaveSettings(settings),
    );
  },

  ideasExportMarkdown(): ResultAsync<number, Error> {
    return callResult<number>(
      async () => (await IdeasService.ExportMarkdown()) ?? 0,
      'Ideas.ExportMarkdown',
      () => IDEAS_MOCK_HANDLERS.ExportMarkdown(),
    );
  },
};
