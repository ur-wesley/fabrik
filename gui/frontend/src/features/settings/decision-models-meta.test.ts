import { describe, expect, test } from 'bun:test';
import type { CanvasConfigPublic } from '../../types/canvas';
import { DECISION_MODEL_OPTIONS, GEMINI_MODEL_META, modelDraftOf } from './decision-models-meta';
import { createDefaultCanvasConfig } from './settings-config-schema';

type DecisionModelEntry = NonNullable<
  NonNullable<CanvasConfigPublic['decision']['models']>[string]
>;

function configWithModels(
  models: Readonly<Record<string, DecisionModelEntry>>,
): CanvasConfigPublic {
  const base = createDefaultCanvasConfig();
  return {
    ...base,
    decision: {
      ...base.decision,
      models: { ...models },
    },
  };
}

function modelEntry(overrides: Partial<DecisionModelEntry> = {}): DecisionModelEntry {
  return {
    enabled: true,
    model_id: 'gemini-decision-2',
    endpoint: 'https://generativelanguage.googleapis.com/v1beta/decisions',
    api_key_env: 'GEMINI_API_KEY',
    api_key_preview: '',
    api_key_set: false,
    noul_type1_threshold: 0.65,
    confidence_floor: 0.7,
    timeout_ms: 20000,
    ...overrides,
  };
}

describe('decision model metadata', () => {
  test('GEMINI_MODEL_META exposes Gemini Decision 2 defaults', () => {
    expect(GEMINI_MODEL_META.key).toBe('gemini-decision-2');
    expect(GEMINI_MODEL_META.title).toBe('Gemini Decision 2');
    expect(GEMINI_MODEL_META.defaultModelId).toBe('gemini-decision-2');
    expect(GEMINI_MODEL_META.defaultEndpoint).toBe(
      'https://generativelanguage.googleapis.com/v1beta/decisions',
    );
    expect(GEMINI_MODEL_META.defaultEnv).toBe('GEMINI_API_KEY');
  });

  test('DECISION_MODEL_OPTIONS lists gemini-decision-2 and drops gemini-decision-1', () => {
    const values = DECISION_MODEL_OPTIONS.map((option) => option.value);
    expect(values).toContain('gemini-decision-2');
    expect(values).not.toContain('gemini-decision-1');
    const gemini = DECISION_MODEL_OPTIONS.find((option) => option.value === 'gemini-decision-2');
    expect(gemini?.label).toBe('gemini-decision-2 — Gemini Decision 2');
  });
});

describe('modelDraftOf', () => {
  test('resolves defaults when config has no Gemini entry', () => {
    const draft = modelDraftOf(configWithModels({}), GEMINI_MODEL_META);
    expect(draft.enabled).toBe(true);
    expect(draft.model_id).toBe('gemini-decision-2');
    expect(draft.endpoint).toBe('https://generativelanguage.googleapis.com/v1beta/decisions');
    expect(draft.api_key_env).toBe('GEMINI_API_KEY');
    expect(draft.api_key_set).toBe(false);
    expect(draft.api_key_preview).toBe('');
    expect(draft.noul_type1_threshold).toBe(0.65);
    expect(draft.confidence_floor).toBe(0.7);
    expect(draft.timeout_ms).toBe(15000);
  });

  test('reads the gemini-decision-2 entry when present', () => {
    const draft = modelDraftOf(
      configWithModels({
        'gemini-decision-2': modelEntry({
          enabled: false,
          model_id: 'gemini-decision-2-pro',
          endpoint: 'https://example.test/decisions',
          api_key_env: 'CUSTOM_GEMINI_KEY',
          api_key_preview: '••••abcd',
          api_key_set: true,
          noul_type1_threshold: 0.8,
          confidence_floor: 0.6,
          timeout_ms: 30000,
        }),
      }),
      GEMINI_MODEL_META,
    );
    expect(draft.enabled).toBe(false);
    expect(draft.model_id).toBe('gemini-decision-2-pro');
    expect(draft.endpoint).toBe('https://example.test/decisions');
    expect(draft.api_key_env).toBe('CUSTOM_GEMINI_KEY');
    expect(draft.api_key_set).toBe(true);
    expect(draft.api_key_preview).toBe('••••abcd');
    expect(draft.noul_type1_threshold).toBe(0.8);
    expect(draft.confidence_floor).toBe(0.6);
    expect(draft.timeout_ms).toBe(30000);
  });

  test('migrates a legacy gemini-decision-1 payload and upgrades its default model_id', () => {
    const draft = modelDraftOf(
      configWithModels({
        'gemini-decision-1': modelEntry({
          model_id: 'gemini-decision-1',
          endpoint: 'https://legacy.example.test/decisions',
          api_key_env: 'LEGACY_GEMINI_KEY',
          api_key_set: true,
          api_key_preview: '••••1234',
          noul_type1_threshold: 0.75,
          confidence_floor: 0.55,
          timeout_ms: 22000,
          enabled: false,
        }),
      }),
      GEMINI_MODEL_META,
    );
    expect(draft.model_id).toBe('gemini-decision-2');
    expect(draft.endpoint).toBe('https://legacy.example.test/decisions');
    expect(draft.api_key_env).toBe('LEGACY_GEMINI_KEY');
    expect(draft.api_key_set).toBe(true);
    expect(draft.api_key_preview).toBe('••••1234');
    expect(draft.noul_type1_threshold).toBe(0.75);
    expect(draft.confidence_floor).toBe(0.55);
    expect(draft.timeout_ms).toBe(22000);
    expect(draft.enabled).toBe(false);
  });

  test('preserves a custom model_id and api_key_set from a legacy gemini-decision-1 payload', () => {
    const draft = modelDraftOf(
      configWithModels({
        'gemini-decision-1': modelEntry({
          model_id: 'gemini-custom-preview',
          api_key_set: true,
        }),
      }),
      GEMINI_MODEL_META,
    );
    expect(draft.model_id).toBe('gemini-custom-preview');
    expect(draft.api_key_set).toBe(true);
  });

  test('prefers a gemini-decision-2 entry over a legacy gemini-decision-1 entry', () => {
    const draft = modelDraftOf(
      configWithModels({
        'gemini-decision-1': modelEntry({ model_id: 'gemini-decision-1' }),
        'gemini-decision-2': modelEntry({ model_id: 'gemini-decision-2', api_key_set: true }),
      }),
      GEMINI_MODEL_META,
    );
    expect(draft.model_id).toBe('gemini-decision-2');
    expect(draft.api_key_set).toBe(true);
  });
});
