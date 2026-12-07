import { describe, expect, test } from 'bun:test';
import { quotaProviderIdsFor } from './quota-provider-map';

describe('quotaProviderIdsFor', () => {
  test('maps dedicated ACP backends directly', () => {
    expect(quotaProviderIdsFor('claude', 'sonnet')).toEqual(['anthropic']);
    expect(quotaProviderIdsFor('cursor', 'anything')).toEqual(['cursor']);
    expect(quotaProviderIdsFor('antigravity', '')).toEqual(['antigravity']);
  });

  test('ignores case and surrounding whitespace in the provider id', () => {
    expect(quotaProviderIdsFor('  Claude ', '')).toEqual(['anthropic']);
    expect(quotaProviderIdsFor('CURSOR', '')).toEqual(['cursor']);
  });

  test('derives the quota provider from the model prefix for opencode-style backends', () => {
    expect(quotaProviderIdsFor('opencode', 'anthropic/claude-sonnet-4')).toEqual(['anthropic']);
    expect(quotaProviderIdsFor('acp', 'openai/gpt-5')).toEqual(['openai']);
    expect(quotaProviderIdsFor('opencode', 'github-copilot/gpt-4.1')).toEqual(['copilot']);
    expect(quotaProviderIdsFor('opencode', 'opencode/big-pickle')).toEqual(['opencode-zen']);
    expect(quotaProviderIdsFor('opencode', 'opencode-go/glm')).toEqual(['opencode-go']);
  });

  test('maps aliased model prefixes to their canonical quota provider', () => {
    expect(quotaProviderIdsFor('opencode', 'minimax-cn-coding-plan/m2')).toEqual([
      'minimax-china-coding-plan',
    ]);
    expect(quotaProviderIdsFor('opencode', 'zai-coding-plan/glm-4.6')).toEqual(['zai']);
    expect(quotaProviderIdsFor('opencode', 'zhipuai-coding-plan/glm-4.6')).toEqual(['zhipu']);
  });

  test('lowercases and trims the model prefix', () => {
    expect(quotaProviderIdsFor('opencode', '  Anthropic / claude')).toEqual(['anthropic']);
  });

  test('returns an empty list for unknown combinations', () => {
    expect(quotaProviderIdsFor('opencode', 'unknown-vendor/model')).toEqual([]);
    expect(quotaProviderIdsFor('opencode', 'no-slash-model')).toEqual([]);
    expect(quotaProviderIdsFor('opencode', '/leading-slash')).toEqual([]);
    expect(quotaProviderIdsFor('opencode', '')).toEqual([]);
  });

  test('does not resolve prototype keys as quota providers', () => {
    expect(quotaProviderIdsFor('opencode', 'constructor/x')).toEqual([]);
    expect(quotaProviderIdsFor('opencode', '__proto__/x')).toEqual([]);
  });
});
