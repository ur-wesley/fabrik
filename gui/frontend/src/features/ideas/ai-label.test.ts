import { describe, expect, test } from 'bun:test';
import type { IdeaAIStatusView, IdeaSettings } from '../../types/ideas';
import { aiSourceLabel, aiStatusLabel } from './ai-label';

function status(settings: Partial<IdeaSettings>, unavailable = ''): IdeaAIStatusView {
  return {
    settings: {
      ai_enabled: true,
      notice_seen: true,
      provider: '',
      model: '',
      daily_limit: 100,
      auto_nudges: false,
      ...settings,
    },
    resolved_provider: 'opencode',
    resolved_model: 'vendor/deepseek-v4',
    unavailable_reason: unavailable,
    runs_today: 0,
    last_error: '',
  };
}

describe('AI labels', () => {
  test('name provider and model without the vendor prefix', () => {
    expect(aiSourceLabel('opencode', 'vendor/deepseek-v4')).toBe('OpenCode · deepseek-v4');
    expect(aiSourceLabel('opencode', '')).toBe('OpenCode');
  });

  test('never name a model that is not in use', () => {
    expect(aiStatusLabel(status({}))).toBe('OpenCode · deepseek-v4');
    expect(aiStatusLabel(status({ ai_enabled: false }))).toBe('AI off');
    expect(aiStatusLabel(status({ notice_seen: false }))).toBe('AI waits for your OK');
    expect(aiStatusLabel(status({}, 'The daily limit is reached.'))).toBe('AI paused');
  });
});
