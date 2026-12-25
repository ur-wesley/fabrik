import { beforeEach, describe, expect, test } from 'bun:test';
import { IDEAS_MOCK_HANDLERS, resetMockIdeasForTest } from './mock/mock-ideas';
import {
  ideasApi,
  isIdeaSheetConflict,
  normalizeIdeaAIStatus,
  normalizeIdeaSheet,
  normalizeIdeaSnapshot,
  normalizeIdeaSettings,
} from './ideas';
import type {
  Idea as RawIdea,
  Sheet as RawSheet,
  Snapshot as RawSnapshot,
} from '../../../bindings/github.com/ur-wesley/fabrik/cli/internal/ideas/models';
import type { IdeaAIStatus as RawAIStatus } from '../../../bindings/github.com/ur-wesley/fabrik/cli/canvasapi/models';

describe('ideas mock sample and api boundary', () => {
  beforeEach(() => {
    resetMockIdeasForTest();
  });

  test('sample has about 14 German ideas on 5 sheets with tags, links, a contradiction, a private idea and a question', () => {
    const snapshot = IDEAS_MOCK_HANDLERS.List();
    expect(snapshot.ideas.length).toBe(14);
    const sheets = new Set(snapshot.ideas.map((idea) => idea.sheet_id));
    expect(sheets.size).toBe(5);
    expect(snapshot.ideas.filter((idea) => idea.private).length).toBe(1);
    expect(snapshot.ideas.filter((idea) => idea.question !== '').length).toBe(1);
    const tags = new Set(snapshot.ideas.flatMap((idea) => idea.tags.map((tag) => tag.name)));
    expect(tags.size).toBeGreaterThanOrEqual(6);
    expect(snapshot.links.some((link) => link.state === 'own')).toBe(true);
    const suggested = snapshot.links.filter((link) => link.state === 'suggested');
    expect(suggested.length).toBeGreaterThanOrEqual(4);
    expect(suggested.every((link) => link.reason.trim() !== '')).toBe(true);
    expect(suggested.some((link) => link.relation === 'contradicts')).toBe(true);
    expect(snapshot.ideas.some((idea) => idea.body.includes('ü') || idea.body.includes('ö'))).toBe(
      true,
    );
  });

  test('SaveSheet rejects a stale base revision with the conflict message', () => {
    const sheet = IDEAS_MOCK_HANDLERS.GetSheet('is-1');
    expect(() =>
      IDEAS_MOCK_HANDLERS.SaveSheet({
        sheet_id: 'is-1',
        base_revision: sheet.revision - 1,
        paragraphs: [{ body: 'Neu', private: false }],
      }),
    ).toThrow('fabrik: idea sheet conflict');
    expect(isIdeaSheetConflict(new Error('fabrik: idea sheet conflict for is-1'))).toBe(true);
    expect(isIdeaSheetConflict(new Error('other failure'))).toBe(false);
  });

  test('SaveSheet creates a new sheet, keeps identities for unchanged paragraphs and soft deletes the rest', () => {
    const first = IDEAS_MOCK_HANDLERS.SaveSheet({
      sheet_id: '',
      base_revision: 0,
      paragraphs: [
        { body: 'Erster neuer Gedanke', private: false },
        { body: 'Zweiter neuer Gedanke', private: false },
      ],
    });
    expect(first.id.startsWith('is-')).toBe(true);
    expect(first.ideas.length).toBe(2);
    const firstId = first.ideas[0]?.id ?? '';
    const second = IDEAS_MOCK_HANDLERS.SaveSheet({
      sheet_id: first.id,
      base_revision: first.revision,
      paragraphs: [{ body: 'Zweiter neuer Gedanke', private: false }],
    });
    expect(second.ideas.map((idea) => idea.body)).toEqual(['Zweiter neuer Gedanke']);
    expect(IDEAS_MOCK_HANDLERS.List().ideas.some((idea) => idea.id === firstId)).toBe(false);
    IDEAS_MOCK_HANDLERS.Restore(firstId);
    expect(IDEAS_MOCK_HANDLERS.List().ideas.some((idea) => idea.id === firstId)).toBe(true);
  });

  test('SaveSheet refuses an empty new sheet', () => {
    expect(() =>
      IDEAS_MOCK_HANDLERS.SaveSheet({
        sheet_id: '',
        base_revision: 0,
        paragraphs: [{ body: '   ', private: false }],
      }),
    ).toThrow('Nothing to save');
  });

  test('SetPrivate clears AI data and suggestions; Delete and DismissQuestion work', () => {
    const privateNow = IDEAS_MOCK_HANDLERS.SetPrivate('id-1', true);
    expect(privateNow).toBeUndefined();
    const idea = IDEAS_MOCK_HANDLERS.List().ideas.find((item) => item.id === 'id-1');
    expect(idea?.private).toBe(true);
    expect(idea?.label).toBe('');
    expect(idea?.tags.every((tag) => tag.source === 'user')).toBe(true);
    expect(
      IDEAS_MOCK_HANDLERS.List().links.some(
        (link) => link.a_id === 'id-1' && link.b_id === 'id-14',
      ),
    ).toBe(false);

    IDEAS_MOCK_HANDLERS.DismissQuestion('id-9');
    expect(IDEAS_MOCK_HANDLERS.List().ideas.find((item) => item.id === 'id-9')?.question).toBe('');

    IDEAS_MOCK_HANDLERS.Delete('id-2');
    expect(IDEAS_MOCK_HANDLERS.List().ideas.some((item) => item.id === 'id-2')).toBe(false);
    IDEAS_MOCK_HANDLERS.Restore('id-2');
    expect(IDEAS_MOCK_HANDLERS.List().ideas.some((item) => item.id === 'id-2')).toBe(true);
  });

  test('Link promotes a suggestion and keeps its reason; Unlink removes the line', () => {
    IDEAS_MOCK_HANDLERS.Link('id-14', 'id-1');
    const promoted = IDEAS_MOCK_HANDLERS.List().links.find(
      (link) => link.a_id === 'id-1' && link.b_id === 'id-14',
    );
    expect(promoted?.state).toBe('own');
    expect(promoted?.reason).toContain('Ablenkung');
    IDEAS_MOCK_HANDLERS.Unlink('id-1', 'id-14');
    expect(
      IDEAS_MOCK_HANDLERS.List().links.some(
        (link) => link.a_id === 'id-1' && link.b_id === 'id-14',
      ),
    ).toBe(false);
    expect(() => IDEAS_MOCK_HANDLERS.Link('id-1', 'id-1')).toThrow('itself');
  });

  test('normalizers parse raw generated shapes including nulls and clamp the daily limit', () => {
    const rawIdea = {
      id: 'x',
      sheet_id: 'is-9',
      body: 'Text',
      label: '',
      question: '',
      promoted_kind: 'task',
      promoted_ref: 'f-1',
      ai_status: 'done',
      ai_provider: '',
      ai_model: '',
      visited_at: '',
      created_at: '',
      updated_at: '',
      x: null,
      y: 12,
      tags: null,
      position: 0,
      revision: 3,
      private: false,
      pinned: true,
    } as unknown as RawIdea;
    const snapshot = normalizeIdeaSnapshot({
      ideas: [rawIdea],
      links: [{ a_id: 'x', b_id: 'y', state: 'suggested', relation: 'contradicts', reason: 'r' }],
    } as unknown as RawSnapshot);
    expect(snapshot.ideas[0]).toMatchObject({
      id: 'x',
      x: null,
      y: 12,
      tags: [],
      promoted_kind: 'task',
      ai_status: 'done',
    });
    expect(snapshot.links[0]).toEqual({
      a_id: 'x',
      b_id: 'y',
      state: 'suggested',
      relation: 'contradicts',
      reason: 'r',
    });

    const sheet = normalizeIdeaSheet({
      id: 'is-9',
      revision: 2,
      ideas: null,
    } as unknown as RawSheet);
    expect(sheet).toEqual({ id: 'is-9', revision: 2, ideas: [] });

    expect(
      normalizeIdeaSettings({
        ai_enabled: true,
        notice_seen: false,
        provider: 'p',
        model: 'm',
        daily_limit: 5000,
        auto_nudges: false,
      }),
    ).toEqual({
      ai_enabled: true,
      notice_seen: false,
      provider: 'p',
      model: 'm',
      daily_limit: 1000,
      auto_nudges: false,
    });
    expect(
      normalizeIdeaAIStatus({
        resolved_provider: 'p',
        resolved_model: 'm',
        unavailable_reason: '',
        last_error: '',
        runs_today: 2,
        settings: {
          ai_enabled: true,
          notice_seen: true,
          provider: '',
          model: '',
          daily_limit: 100,
          auto_nudges: false,
        },
      } as unknown as RawAIStatus),
    ).toMatchObject({ resolved_provider: 'p', runs_today: 2 });
  });

  test('ideasApi falls back to the stateful mock outside Wails and maps conflicts to an outcome', async () => {
    const listed = await ideasApi.ideasList();
    expect(listed.isOk()).toBe(true);
    if (!listed.isOk()) return;
    expect(listed.value.ideas.length).toBe(14);

    const first = await ideasApi.ideasSaveSheet({
      sheet_id: 'is-1',
      base_revision: 999,
      paragraphs: [{ body: 'Eigener Text', private: false }],
    });
    expect(first.isOk()).toBe(true);
    if (!first.isOk()) return;
    expect(first.value.kind).toBe('conflict');
  });
});
