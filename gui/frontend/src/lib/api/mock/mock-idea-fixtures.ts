import type { IdeaNudges, IdeaSettings } from '../../../types/ideas';

const DAY_MS = 24 * 60 * 60 * 1000;

export function isoDaysAgo(now: number, days: number): string {
  return new Date(now - days * DAY_MS).toISOString();
}

export const DEFAULT_SETTINGS: IdeaSettings = {
  ai_enabled: true,
  notice_seen: false,
  provider: '',
  model: '',
  daily_limit: 100,
  auto_nudges: false,
};

export const EMPTY_MOCK_NUDGES: IdeaNudges = {
  questions: [],
  directions: [],
  provider: '',
  model: '',
  problem: '',
};

export function mockNudges(isPrivate: boolean, provider: string, model: string): IdeaNudges {
  if (isPrivate) {
    return {
      ...EMPTY_MOCK_NUDGES,
      problem: 'This idea is private, so it is not sent to the AI.',
    };
  }
  return {
    questions: [
      'Was müsste passieren, damit du das schon morgen ausprobierst?',
      'Für wen wäre das außer dir noch nützlich?',
    ],
    directions: [
      'Ich fange mit der kleinsten Version an, die ohne Bildschirm auskommt.',
      'Ich drehe es um: Die Idee sucht mich, nicht ich sie.',
    ],
    provider,
    model,
    problem: '',
  };
}
