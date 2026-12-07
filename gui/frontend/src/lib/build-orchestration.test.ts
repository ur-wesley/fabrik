import { describe, expect, test } from 'bun:test';
import { STORAGE_BUILD_ORCHESTRATION_PREFS_KEY } from '../core/constants';
import {
  DEFAULT_BUILD_ORCHESTRATION,
  applySubagentModelTierPreset,
  effectiveSubagentsForAgent,
  formatQualifiedSubagentModel,
  formatSubagentModelLabel,
  matchOrchestrationPreset,
  normalizeBuildOrchestrator,
  normalizeBuildSubagents,
  normalizeSubagentModels,
  orchestrationWarnings,
  parseSubagentModelSpec,
  qualifiedProviderModelOptions,
  readPreferredBuildOrchestration,
  shortOrchestratorLabel,
  subagentModelSummaryLabel,
  writePreferredBuildOrchestration,
} from './build-orchestration';

describe('build-orchestration helpers', () => {
  test('normalizes orchestrators and subagents safely', () => {
    expect(normalizeBuildOrchestrator('ORCHESTRATOR')).toBe('orchestrator');
    expect(normalizeBuildOrchestrator('queue-build')).toBe('queue-build');
    expect(normalizeBuildOrchestrator('build')).toBe('build');
    expect(normalizeBuildOrchestrator('unknown')).toBe('orchestrator');

    expect(normalizeBuildSubagents(['Explore', 'builder', 'explore', 'bogus', 'tester'])).toEqual([
      'explore',
      'builder',
      'tester',
    ]);
    expect(normalizeBuildSubagents([])).toEqual([]);
    expect(normalizeBuildSubagents(null)).toEqual([
      ...DEFAULT_BUILD_ORCHESTRATION.allowedSubagents,
    ]);
  });

  test('matches curated presets and computes effective subagents', () => {
    expect(matchOrchestrationPreset(['builder', 'tester'])).toBe('lean');
    expect(matchOrchestrationPreset(['explore', 'builder', 'tester', 'reviewer'])).toBe('standard');
    expect(
      matchOrchestrationPreset([
        'explore',
        'researcher',
        'builder',
        'tester',
        'reviewer',
        'style-smells',
        'security',
      ]),
    ).toBe('full');
    expect(matchOrchestrationPreset(['explore', 'builder'])).toBeNull();

    expect(effectiveSubagentsForAgent('build', ['explore', 'builder', 'tester'])).toEqual([
      'explore',
    ]);
    expect(effectiveSubagentsForAgent('queue-build', ['explore', 'researcher', 'builder'])).toEqual(
      ['explore', 'researcher'],
    );
    expect(effectiveSubagentsForAgent('orchestrator', ['explore', 'builder'])).toEqual([
      'explore',
      'builder',
    ]);
  });

  test('warns when orchestrator has no builder enabled', () => {
    expect(orchestrationWarnings('orchestrator', ['explore', 'tester'])).toHaveLength(1);
    expect(orchestrationWarnings('orchestrator', ['explore', 'builder', 'tester'])).toEqual([]);
    expect(orchestrationWarnings('queue-build', [])).toEqual([]);
    expect(shortOrchestratorLabel('queue-build')).toBe('Direct');
  });

  test('persists and reads preferred build orchestration', () => {
    localStorage.removeItem(STORAGE_BUILD_ORCHESTRATION_PREFS_KEY);
    expect(readPreferredBuildOrchestration()).toEqual(DEFAULT_BUILD_ORCHESTRATION);

    writePreferredBuildOrchestration('build', ['explore', 'researcher'], {
      Explore: 'Fast',
      builder: 'anthropic/claude-sonnet-4-5',
      unknown: 'ignored',
      tester: '   ',
    });
    expect(readPreferredBuildOrchestration()).toEqual({
      agent: 'build',
      allowedSubagents: ['explore', 'researcher'],
      subagentModels: {
        explore: 'fast',
        builder: 'anthropic/claude-sonnet-4-5',
      },
    });
    localStorage.removeItem(STORAGE_BUILD_ORCHESTRATION_PREFS_KEY);
  });

  test('normalizes per-subagent models and tier presets', () => {
    expect(
      normalizeSubagentModels({
        Explore: 'INHERIT',
        Builder: ' openai/gpt-5-codex ',
        Tester: 'Fast',
        bogus: 'm1',
        Reviewer: ' ',
      }),
    ).toEqual({
      explore: 'inherit',
      builder: 'openai/gpt-5-codex',
      tester: 'fast',
    });

    expect(applySubagentModelTierPreset('inherit', false)).toEqual({});
    expect(applySubagentModelTierPreset('inherit', true)).toEqual({
      explore: 'inherit',
      researcher: 'inherit',
      planner: 'inherit',
    });
    expect(applySubagentModelTierPreset('scouts-fast')).toEqual({
      explore: 'fast',
      researcher: 'fast',
      planner: 'fast',
      briefer: 'fast',
    });
    expect(applySubagentModelTierPreset('scouts-tester-fast').tester).toBe('fast');

    const exploreMeta = {
      id: 'explore' as const,
      label: 'Explore',
      phase: 'Scout & Plan' as const,
      capability: 'Read' as const,
      fastTier: true,
      scout: true,
      desc: '',
    };
    expect(subagentModelSummaryLabel(exploreMeta, undefined, 'gemini-flash')).toBe(
      'fast (gemini-flash)',
    );
    expect(subagentModelSummaryLabel(exploreMeta, 'inherit', 'gemini-flash')).toBe('inherit');
    expect(subagentModelSummaryLabel(exploreMeta, 'custom-m', 'gemini-flash')).toBe('custom-m');
    expect(
      subagentModelSummaryLabel(exploreMeta, 'opencode:deepseek-v4.1-flash', 'gemini-flash'),
    ).toBe('OpenCode · deepseek-v4.1-flash');
  });

  test('parses and formats provider:model subagent specs', () => {
    expect(parseSubagentModelSpec('opencode:deepseek-v4.1-flash')).toEqual({
      provider: 'opencode',
      model: 'deepseek-v4.1-flash',
    });
    expect(parseSubagentModelSpec('Claude:Claude-Opus-4-1')).toEqual({
      provider: 'claude',
      model: 'Claude-Opus-4-1',
    });
    expect(parseSubagentModelSpec('cursor:composer-1')).toEqual({
      provider: 'cursor',
      model: 'composer-1',
    });
    expect(parseSubagentModelSpec('anthropic/claude-sonnet-4-5')).toEqual({
      provider: '',
      model: 'anthropic/claude-sonnet-4-5',
    });
    expect(parseSubagentModelSpec('deepseek-v4.1-flash')).toEqual({
      provider: '',
      model: 'deepseek-v4.1-flash',
    });
    expect(formatQualifiedSubagentModel('opencode', 'deepseek-v4.1-flash')).toBe(
      'opencode:deepseek-v4.1-flash',
    );
    expect(formatQualifiedSubagentModel('', 'deepseek-v4.1-flash')).toBe('deepseek-v4.1-flash');
    expect(formatSubagentModelLabel('opencode:deepseek-v4.1-flash')).toBe(
      'OpenCode · deepseek-v4.1-flash',
    );
    expect(formatSubagentModelLabel('bare-model')).toBe('bare-model');
  });

  test('normalizes provider prefixes to lowercase while preserving model casing', () => {
    expect(
      normalizeSubagentModels({
        Builder: 'OpenCode:DeepSeek-V4.1-Flash',
        Tester: 'Cursor:Composer-1',
        Reviewer: 'anthropic/Claude-Sonnet',
      }),
    ).toEqual({
      builder: 'opencode:DeepSeek-V4.1-Flash',
      tester: 'cursor:Composer-1',
      reviewer: 'anthropic/Claude-Sonnet',
    });
  });

  test('builds qualified multi-provider subagent options with provider labels', () => {
    const options = qualifiedProviderModelOptions(
      [
        { value: 'claude', label: 'Claude Code' },
        { value: 'opencode', label: 'OpenCode' },
      ],
      (provider) =>
        provider === 'claude'
          ? [{ value: 'claude-opus-4-1', label: 'Opus 4.1' }]
          : [{ value: 'deepseek-v4.1-flash', label: 'DeepSeek V4.1 Flash' }],
    );
    expect(options).toEqual([
      { value: 'claude:claude-opus-4-1', label: 'Claude Code · Opus 4.1' },
      { value: 'opencode:deepseek-v4.1-flash', label: 'OpenCode · DeepSeek V4.1 Flash' },
    ]);
  });
});
