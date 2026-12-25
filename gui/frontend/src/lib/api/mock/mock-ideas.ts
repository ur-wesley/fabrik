import type {
  Idea,
  IdeaAIStatusView,
  IdeaLink,
  IdeaNudges,
  IdeaPosition,
  IdeaSettings,
  IdeaSheet,
  IdeaSnapshot,
  IdeaTag,
  SaveIdeaSheetInput,
} from '../../../types/ideas';
import { DEFAULT_SETTINGS, EMPTY_MOCK_NUDGES, isoDaysAgo, mockNudges } from './mock-idea-fixtures';

type Mutable<T> = { -readonly [K in keyof T]: T[K] };
type MutableIdea = Mutable<Idea>;

interface MockIdeaState {
  sheets: Map<string, number>;
  ideas: MutableIdea[];
  deleted: Set<string>;
  links: IdeaLink[];
  rejected: Set<string>;
  settings: IdeaSettings;
  status: Omit<IdeaAIStatusView, 'settings'>;
  seq: number;
  exports: number;
  nudges: Map<string, IdeaNudges>;
}

function userTag(name: string): IdeaTag {
  return { name, source: 'user' };
}

function aiTag(name: string): IdeaTag {
  return { name, source: 'ai' };
}

interface IdeaSeed {
  readonly i: string;
  readonly s: string;
  readonly p: number;
  readonly b: string;
  readonly l?: string;
  readonly q?: string;
  readonly u?: readonly string[];
  readonly a?: readonly string[];
  readonly pr?: boolean;
  readonly v?: number;
}

const SEEDS: readonly IdeaSeed[] = [
  {
    i: 'id-1',
    s: 'is-1',
    p: 0,
    b: 'Beim Joggen kommen mir die besten Ideen. Man müsste einfach reinsprechen können.',
    l: 'Ideen beim Joggen festhalten',
    u: ['eingabe'],
    a: ['bewegung'],
    v: 1,
  },
  {
    i: 'id-2',
    s: 'is-1',
    p: 1,
    b: 'Ein kleines Diktiergerät, das nur aufnimmt und später sortiert.',
    l: 'Diktiergerät für unterwegs',
    u: ['eingabe'],
    a: ['werkzeug'],
    v: 5,
  },
  {
    i: 'id-3',
    s: 'is-1',
    p: 2,
    b: 'Keine Meldungen auf dem Handy, wenn ich schreibe.',
    u: ['fokus'],
    pr: true,
    v: 2,
  },
  {
    i: 'id-4',
    s: 'is-1',
    p: 3,
    b: 'Handy bleibt draußen: ein Ablagefach an der Tür.',
    l: 'Handy-Ablage an der Tür',
    u: ['fokus'],
    a: ['ablenkung'],
    v: 8,
  },
  {
    i: 'id-5',
    s: 'is-2',
    p: 0,
    b: 'Eine App, die aus Sprachmemos Absätze macht.',
    l: 'Sprachmemos zu Absätzen',
    u: ['eingabe'],
    a: ['werkzeug'],
    v: 14,
  },
  {
    i: 'id-6',
    s: 'is-2',
    p: 1,
    b: 'Stille Tags statt manueller Ordner.',
    l: 'Stille Tags',
    u: ['struktur'],
    a: ['ruhe'],
    v: 20,
  },
  {
    i: 'id-7',
    s: 'is-2',
    p: 2,
    b: 'Mehr Werkzeuge lösen das Problem nicht, sie schaffen neue Ablenkung.',
    l: 'Werkzeuge schaffen Ablenkung',
    u: ['ablenkung'],
    v: 30,
  },
  {
    i: 'id-8',
    s: 'is-3',
    p: 0,
    b: 'Gedanken im Rückblick: drei alte Ideen, mehr nicht.',
    l: 'Rückblick auf drei Ideen',
    u: ['rückblick'],
    v: 45,
  },
  {
    i: 'id-9',
    s: 'is-3',
    p: 1,
    b: 'Eine offene Frage pro Gedanke statt eines ganzen Interviews.',
    l: 'Eine offene Frage pro Gedanke',
    q: 'Was wäre die kleinste Version einer solchen Frage?',
    u: ['ruhe'],
    a: ['ruhe'],
    v: 7,
  },
  {
    i: 'id-10',
    s: 'is-3',
    p: 2,
    b: 'Notizen, die niemand aufräumen muss.',
    u: ['struktur'],
    v: 60,
  },
  {
    i: 'id-11',
    s: 'is-4',
    p: 0,
    b: 'Beim Spazieren ohne Kopfhörer höre ich meine eigenen Gedanken.',
    l: 'Spazieren ohne Kopfhörer',
    u: ['bewegung'],
    v: 9,
  },
  {
    i: 'id-12',
    s: 'is-4',
    p: 1,
    b: 'Gedanken, die ich lange nicht besucht habe, werden blasser.',
    u: ['rückblick'],
    v: 75,
  },
  {
    i: 'id-13',
    s: 'is-5',
    p: 0,
    b: 'Beim Kochen fällt mir auf, wie sehr mich Benachrichtigungen unterbrechen.',
    u: ['ablenkung'],
    a: ['ablenkung'],
    v: 4,
  },
  {
    i: 'id-14',
    s: 'is-5',
    p: 1,
    b: 'Ein Blatt, das sich wie Papier anfühlt — ohne Formatierungsknöpfe.',
    l: 'Blatt wie Papier',
    u: ['eingabe'],
    a: ['ruhe'],
    v: 11,
  },
];

function seedIdeas(now: number): MutableIdea[] {
  return SEEDS.map((seed) => ({
    id: seed.i,
    sheet_id: seed.s,
    position: seed.p,
    body: seed.b,
    label: seed.l ?? '',
    question: seed.q ?? '',
    promoted_kind: '',
    promoted_ref: '',
    ai_status: 'done',
    ai_provider: '',
    ai_model: '',
    visited_at: isoDaysAgo(now, seed.v ?? 3),
    created_at: isoDaysAgo(now, 12),
    updated_at: isoDaysAgo(now, 12),
    x: null,
    y: null,
    tags: [...(seed.u ?? []).map(userTag), ...(seed.a ?? []).map(aiTag)],
    revision: 1,
    private: seed.pr === true,
    pinned: false,
  }));
}

const LINK_SEEDS: readonly string[] = [
  'id-1|id-2|own|',
  'id-5|id-14|own|',
  'id-1|id-14|suggested|same_problem|Beide handeln davon, Gedanken ohne Ablenkung festzuhalten.',
  'id-4|id-13|suggested|same_problem|Benachrichtigungen und das Handy sind beide eine Unterbrechung beim Denken.',
  'id-6|id-7|suggested|contradicts|Offene Tags brauchen keine Ordnung, Werkzeuge schon — die beiden widersprechen sich.',
  'id-9|id-10|suggested|builds_on|Eine offene Frage lebt von einer ruhigen Notiz, die niemand aufräumen muss.',
  'id-2|id-5|suggested|same_problem|Beide wollen Sprache schnell in Text verwandeln.',
  'id-8|id-12|suggested|builds_on|Der Rückblick macht sichtbar, welche Gedanken lange liegen geblieben sind.',
];

function linkRelation(value: string): IdeaLink['relation'] {
  if (value === 'builds_on' || value === 'same_problem' || value === 'contradicts') return value;
  return '';
}

function seedLinks(): IdeaLink[] {
  return LINK_SEEDS.map((raw) => {
    const [a = '', b = '', state = 'own', relation = '', reason = ''] = raw.split('|');
    return {
      a_id: a,
      b_id: b,
      state: state === 'suggested' ? 'suggested' : 'own',
      relation: linkRelation(relation),
      reason,
    };
  });
}

function createInitialState(): MockIdeaState {
  const now = Date.now();
  const sheets = new Map<string, number>([
    ['is-1', 3],
    ['is-2', 2],
    ['is-3', 2],
    ['is-4', 1],
    ['is-5', 1],
  ]);
  return {
    sheets,
    ideas: seedIdeas(now),
    deleted: new Set<string>(),
    links: seedLinks(),
    rejected: new Set<string>(),
    settings: { ...DEFAULT_SETTINGS },
    status: {
      resolved_provider: 'opencode',
      resolved_model: 'default',
      unavailable_reason: '',
      runs_today: 2,
      last_error: '',
    },
    seq: 100,
    exports: 0,
    nudges: new Map(),
  };
}

let db: MockIdeaState = createInitialState();

/** Resets the mock Ideas store so tests start from the German sample set. */
export function resetMockIdeasForTest(): void {
  db = createInitialState();
}

function nowISO(): string {
  return new Date().toISOString();
}

function nextId(prefix: string): string {
  db.seq += 1;
  return `${prefix}-mock-${db.seq}`;
}

function fold(value: string): string {
  return value
    .normalize('NFD')
    .replace(/\p{M}+/gu, '')
    .toLowerCase()
    .replace(/ß/g, 'ss');
}

function normalizeTagName(raw: string): string {
  return raw.trim().replace(/^#+/, '').replace(/\s+/g, ' ').toLowerCase();
}

function pairKey(aId: string, bId: string): string {
  return aId < bId ? `${aId}|${bId}` : `${bId}|${aId}`;
}

function promotedKind(kind: string): Idea['promoted_kind'] {
  return kind === 'task' || kind === 'thought' ? kind : '';
}

function liveIdeas(): MutableIdea[] {
  return db.ideas.filter((idea) => !db.deleted.has(idea.id));
}

function liveLinks(): IdeaLink[] {
  const live = new Set(liveIdeas().map((idea) => idea.id));
  return db.links.filter(
    (link) =>
      !db.rejected.has(pairKey(link.a_id, link.b_id)) && live.has(link.a_id) && live.has(link.b_id),
  );
}

function requireIdea(id: string): MutableIdea {
  const idea = db.ideas.find((item) => item.id === id);
  if (idea !== undefined) return idea;
  throw new Error('Idea not found');
}

function sheetIdeas(sheetId: string): MutableIdea[] {
  return liveIdeas()
    .filter((idea) => idea.sheet_id === sheetId)
    .toSorted((a, b) => a.position - b.position);
}

function snapshotSheet(sheetId: string): IdeaSheet {
  const revision = db.sheets.get(sheetId);
  if (revision === undefined) throw new Error('Idea sheet not found');
  return { id: sheetId, revision, ideas: sheetIdeas(sheetId) };
}

function reviveOrCreate(
  sheetId: string,
  body: string,
  isPrivate: boolean,
  position: number,
): MutableIdea {
  const deletedMatch = db.ideas.find(
    (idea) => idea.sheet_id === sheetId && db.deleted.has(idea.id) && idea.body === body,
  );
  if (deletedMatch !== undefined) {
    db.deleted.delete(deletedMatch.id);
    deletedMatch.position = position;
    deletedMatch.private = isPrivate;
    return deletedMatch;
  }
  const created: Idea = {
    id: nextId('id'),
    sheet_id: sheetId,
    position,
    body,
    label: '',
    question: '',
    promoted_kind: '',
    promoted_ref: '',
    ai_status: 'pending',
    ai_provider: '',
    ai_model: '',
    visited_at: nowISO(),
    created_at: nowISO(),
    updated_at: nowISO(),
    x: null,
    y: null,
    tags: [],
    revision: 1,
    private: isPrivate,
    pinned: false,
  };
  db.ideas.push(created);
  return created;
}

function saveSheet(input: SaveIdeaSheetInput): IdeaSheet {
  const paragraphs = input.paragraphs.filter((paragraph) => paragraph.body.trim() !== '');
  if (input.sheet_id === '' && paragraphs.length === 0) throw new Error('Nothing to save');
  if (input.sheet_id !== '' && !db.sheets.has(input.sheet_id))
    throw new Error('Idea sheet not found');
  const currentRevision = db.sheets.get(input.sheet_id) ?? 0;
  if (input.sheet_id !== '' && input.base_revision !== currentRevision) {
    throw new Error('fabrik: idea sheet conflict');
  }
  const sheetId = input.sheet_id === '' ? nextId('is') : input.sheet_id;
  const existing = sheetIdeas(sheetId);
  const used = new Set<string>();
  const nextIdeas = paragraphs.map((paragraph, index) => {
    const exact = existing.find((item) => !used.has(item.id) && item.body === paragraph.body);
    const at = existing[index];
    const positional = at !== undefined && !used.has(at.id) ? at : undefined;
    const matched = exact ?? positional;
    const idea = matched ?? reviveOrCreate(sheetId, paragraph.body, paragraph.private, index);
    if (matched !== undefined) {
      used.add(matched.id);
      if (matched.body !== paragraph.body) {
        matched.body = paragraph.body;
        matched.revision += 1;
        matched.label = '';
        matched.question = '';
        matched.ai_status = 'pending';
      }
    }
    idea.private = paragraph.private;
    idea.position = index;
    return idea;
  });
  for (const idea of existing) if (!used.has(idea.id)) db.deleted.add(idea.id);
  db.sheets.set(sheetId, currentRevision + 1);
  return { id: sheetId, revision: currentRevision + 1, ideas: nextIdeas };
}

export const IDEAS_MOCK_HANDLERS = {
  List: (): IdeaSnapshot => ({ ideas: liveIdeas(), links: liveLinks() }),

  GetSheet: (id: string): IdeaSheet => snapshotSheet(id),

  SaveSheet: (input: SaveIdeaSheetInput): IdeaSheet => saveSheet(input),

  SetPositions(positions: readonly IdeaPosition[]): void {
    const byId = new Map(positions.map((position) => [position.id, position]));
    for (const idea of db.ideas) {
      const position = byId.get(idea.id);
      if (position === undefined) {
        continue;
      }
      idea.x = position.x;
      idea.y = position.y;
      idea.pinned = position.pinned;
    }
  },

  Visit(id: string): void {
    requireIdea(id).visited_at = nowISO();
  },

  SetPrivate(id: string, isPrivate: boolean): void {
    const idea = requireIdea(id);
    idea.private = isPrivate;
    if (!isPrivate) {
      idea.ai_status = 'pending';
      return;
    }
    idea.label = '';
    idea.question = '';
    idea.ai_status = 'done';
    idea.tags = idea.tags.filter((tag) => tag.source === 'user');
    db.links = db.links.filter(
      (link) => !(link.state === 'suggested' && (link.a_id === id || link.b_id === id)),
    );
  },

  AddTag(id: string, tag: string): void {
    const name = normalizeTagName(tag);
    if (name === '') {
      return;
    }
    const idea = requireIdea(id);
    if (idea.tags.some((existing) => fold(existing.name) === fold(name))) {
      return;
    }
    idea.tags = [...idea.tags, { name, source: 'user' }];
  },

  RemoveTag(id: string, tag: string): void {
    const idea = requireIdea(id);
    const wanted = fold(normalizeTagName(tag));
    idea.tags = idea.tags.filter((existing) => fold(existing.name) !== wanted);
  },

  Link(aId: string, bId: string): void {
    if (aId === bId) {
      throw new Error('An idea cannot link to itself');
    }
    requireIdea(aId);
    requireIdea(bId);
    const [a, b] = aId < bId ? [aId, bId] : [bId, aId];
    db.rejected.delete(pairKey(a, b));
    const existing = db.links.find((link) => link.a_id === a && link.b_id === b);
    if (existing !== undefined) {
      db.links = db.links.map((link) => (link === existing ? { ...link, state: 'own' } : link));
      return;
    }
    db.links = [...db.links, { a_id: a, b_id: b, state: 'own', relation: '', reason: '' }];
  },

  Unlink(aId: string, bId: string): void {
    const [a, b] = aId < bId ? [aId, bId] : [bId, aId];
    db.links = db.links.filter((link) => !(link.a_id === a && link.b_id === b));
    db.rejected.add(pairKey(a, b));
  },

  Delete(id: string): void {
    requireIdea(id);
    db.deleted.add(id);
  },

  Restore(id: string): void {
    requireIdea(id);
    db.deleted.delete(id);
  },

  DismissQuestion(id: string): void {
    requireIdea(id).question = '';
  },

  SetPromoted(id: string, kind: string, ref: string): void {
    const idea = requireIdea(id);
    idea.promoted_kind = promotedKind(kind);
    idea.promoted_ref = ref;
  },

  Nudges(id: string): IdeaNudges {
    return db.nudges.get(id) ?? EMPTY_MOCK_NUDGES;
  },

  CreateNudges(id: string): IdeaNudges {
    const { resolved_provider: provider, resolved_model: model } = db.status;
    const nudges = mockNudges(requireIdea(id).private, provider, model);
    db.nudges.set(id, nudges);
    return nudges;
  },

  AIStatus(): IdeaAIStatusView {
    return { ...db.status, settings: { ...db.settings } };
  },

  SaveSettings(settings: IdeaSettings): IdeaSettings {
    const dailyLimit = Math.min(1000, Math.max(0, Math.round(settings.daily_limit)));
    db.settings = { ...settings, daily_limit: dailyLimit };
    const provider = db.settings.provider.trim();
    const model = db.settings.model.trim();
    db.status = {
      ...db.status,
      resolved_provider: provider === '' ? 'opencode' : provider,
      resolved_model: model === '' ? db.status.resolved_model : model,
    };
    return { ...db.settings };
  },

  ExportMarkdown(): number {
    db.exports = db.sheets.size;
    return db.sheets.size;
  },
};
