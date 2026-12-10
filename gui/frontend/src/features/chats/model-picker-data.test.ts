import { describe, expect, test } from 'bun:test';
import {
  buildPickerRows,
  clampThinkingLevelForModel,
  favoriteKey,
  filterFavoriteModels,
  filterParsedModels,
  findRowForModel,
  isThinkingLevelValidForRow,
  orderModelsForPicker,
  parseModelEntry,
  pickerShortcutBinding,
  reasoningLevelLabel,
  readModelThinkingLevel,
  resolveRowThinkingLevel,
  stepReasoningLevel,
  thinkingShortLabel,
  variantMemberId,
  writeModelThinkingLevel,
  type ModelPickerOption,
  type ParsedModelEntry,
} from './model-picker-data';

const CODEX_FAMILY: readonly ModelPickerOption[] = [
  {
    value: 'gpt-5.3-codex-low',
    label: 'Codex 5.3 Low',
    reasoningMode: 'variant',
    family: 'gpt-5.3-codex',
    familyLabel: 'Codex 5.3',
    reasoning: 'low',
  },
  {
    value: 'gpt-5.3-codex',
    label: 'Codex 5.3',
    reasoningMode: 'variant',
    family: 'gpt-5.3-codex',
    familyLabel: 'Codex 5.3',
    reasoning: 'default',
  },
  {
    value: 'gpt-5.3-codex-xhigh',
    label: 'Codex 5.3 Xhigh',
    reasoningMode: 'variant',
    family: 'gpt-5.3-codex',
    familyLabel: 'Codex 5.3',
    reasoning: 'xhigh',
  },
  {
    value: 'gpt-5.3-codex-high',
    label: 'Codex 5.3 High',
    reasoningMode: 'variant',
    family: 'gpt-5.3-codex',
    familyLabel: 'Codex 5.3',
    reasoning: 'high',
  },
];

const OPUS: ModelPickerOption = {
  value: 'claude-opus-4-6',
  label: 'Claude Opus 4.6',
  reasoningMode: 'effort',
  reasoningLevels: ['low', 'medium', 'high', 'max'],
};

const FAST: ModelPickerOption = {
  value: 'mock-fast',
  label: 'Mock Fast',
  reasoningMode: 'none',
};

function rowFor(rows: readonly ParsedModelEntry[], key: string): ParsedModelEntry {
  const row = rows.find((entry) => entry.value === key);
  if (row === undefined) {
    throw new Error(`no row ${key}`);
  }
  return row;
}

describe('parseModelEntry', () => {
  test('slash id yields vendor slug and short name', () => {
    const entry = parseModelEntry({
      value: 'anthropic/claude-sonnet-4',
      label: 'anthropic/claude-sonnet-4',
    });
    expect(entry.vendor).toBe('anthropic');
    expect(entry.shortName).toBe('claude-sonnet-4');
  });

  test('a lone variant member has no level control', () => {
    const entry = parseModelEntry(CODEX_FAMILY[0] as ModelPickerOption);
    expect(entry.mode).toBe('none');
    expect(entry.levels).toEqual([]);
  });
});

describe('buildPickerRows', () => {
  test('collapses a variant family into one row labelled by familyLabel', () => {
    const rows = buildPickerRows(CODEX_FAMILY, { collapseFamilies: true });
    expect(rows).toHaveLength(1);
    const row = rowFor(rows, 'gpt-5.3-codex');
    expect(row.shortName).toBe('Codex 5.3');
    expect(row.label).toBe('Codex 5.3');
    expect(row.mode).toBe('variant');
    expect(row.modelId).toBe('gpt-5.3-codex');
  });

  test('orders variant levels default, low, high, xhigh', () => {
    const row = rowFor(buildPickerRows(CODEX_FAMILY, { collapseFamilies: true }), 'gpt-5.3-codex');
    expect(row.levels).toEqual(['default', 'low', 'high', 'xhigh']);
    expect(row.members.map((member) => member.id)).toEqual([
      'gpt-5.3-codex-low',
      'gpt-5.3-codex',
      'gpt-5.3-codex-xhigh',
      'gpt-5.3-codex-high',
    ]);
  });

  test('keeps non-family models as one row each, in order', () => {
    const rows = buildPickerRows([OPUS, ...CODEX_FAMILY, FAST], { collapseFamilies: true });
    expect(rows.map((row) => row.value)).toEqual(['claude-opus-4-6', 'gpt-5.3-codex', 'mock-fast']);
  });

  test('without collapsing, family members are separate plain rows', () => {
    const rows = buildPickerRows(CODEX_FAMILY, { collapseFamilies: false });
    expect(rows.map((row) => row.value)).toEqual([
      'gpt-5.3-codex-low',
      'gpt-5.3-codex',
      'gpt-5.3-codex-xhigh',
      'gpt-5.3-codex-high',
    ]);
    expect(rows.every((row) => row.levels.length === 0)).toBe(true);
  });

  test('finds the family row for a member id', () => {
    const rows = buildPickerRows(CODEX_FAMILY, { collapseFamilies: true });
    expect(findRowForModel(rows, 'gpt-5.3-codex-xhigh')?.value).toBe('gpt-5.3-codex');
    expect(findRowForModel(rows, 'missing')).toBeUndefined();
  });
});

describe('row level options per mode', () => {
  test('effort rows offer auto then the reasoning levels', () => {
    const row = rowFor(buildPickerRows([OPUS], { collapseFamilies: true }), 'claude-opus-4-6');
    expect(row.mode).toBe('effort');
    expect(row.levels).toEqual(['auto', 'low', 'medium', 'high', 'max']);
  });

  test('none rows have no options', () => {
    const row = rowFor(buildPickerRows([FAST], { collapseFamilies: true }), 'mock-fast');
    expect(row.mode).toBe('none');
    expect(row.levels).toEqual([]);
  });

  test('unknown rows use the generic thinking list', () => {
    const row = rowFor(
      buildPickerRows([{ value: 'x', label: 'X' }], { collapseFamilies: true }),
      'x',
    );
    expect(row.mode).toBe('unknown');
    expect(row.levels[0]).toBe('auto');
    expect(row.levels).toContain('high');
  });
});

describe('resolveRowThinkingLevel', () => {
  const rows = buildPickerRows([OPUS, ...CODEX_FAMILY], { collapseFamilies: true });
  const opusRow = rowFor(rows, 'claude-opus-4-6');
  const codexRow = rowFor(rows, 'gpt-5.3-codex');

  test('effort row uses the persisted level when it is valid', () => {
    const map = writeModelThinkingLevel({}, 'claude', 'claude-opus-4-6', 'high');
    expect(
      resolveRowThinkingLevel({
        row: opusRow,
        map,
        provider: 'claude',
        currentModelId: 'other',
        threadThinkingLevel: 'auto',
      }),
    ).toBe('high');
  });

  test('effort row clamps a stored level missing from its options to auto', () => {
    const map = writeModelThinkingLevel({}, 'claude', 'claude-opus-4-6', 'minimal');
    expect(
      resolveRowThinkingLevel({
        row: opusRow,
        map,
        provider: 'claude',
        currentModelId: 'other',
        threadThinkingLevel: 'auto',
      }),
    ).toBe('auto');
  });

  test('effort row for the current model falls back to the thread level', () => {
    expect(
      resolveRowThinkingLevel({
        row: opusRow,
        map: {},
        provider: 'claude',
        currentModelId: 'claude-opus-4-6',
        threadThinkingLevel: 'max',
      }),
    ).toBe('max');
  });

  test('variant row shows the current member level when the current model is in the family', () => {
    expect(
      resolveRowThinkingLevel({
        row: codexRow,
        map: writeModelThinkingLevel({}, 'cursor', 'gpt-5.3-codex', 'low'),
        provider: 'cursor',
        currentModelId: 'gpt-5.3-codex-xhigh',
        threadThinkingLevel: 'auto',
      }),
    ).toBe('xhigh');
  });

  test('variant row uses the persisted family choice when the current model is outside the family', () => {
    const map = writeModelThinkingLevel({}, 'cursor', 'gpt-5.3-codex', 'high');
    expect(
      resolveRowThinkingLevel({
        row: codexRow,
        map,
        provider: 'cursor',
        currentModelId: 'other',
        threadThinkingLevel: 'auto',
      }),
    ).toBe('high');
  });

  test('variant row falls back to default, then the middle option', () => {
    expect(
      resolveRowThinkingLevel({
        row: codexRow,
        map: {},
        provider: 'cursor',
        currentModelId: 'other',
        threadThinkingLevel: 'auto',
      }),
    ).toBe('default');
    const noDefault = rowFor(
      buildPickerRows(
        CODEX_FAMILY.filter((opt) => opt.reasoning !== 'default'),
        { collapseFamilies: true },
      ),
      'gpt-5.3-codex',
    );
    expect(noDefault.levels).toEqual(['low', 'high', 'xhigh']);
    expect(
      resolveRowThinkingLevel({
        row: noDefault,
        map: {},
        provider: 'cursor',
        currentModelId: 'other',
        threadThinkingLevel: 'auto',
      }),
    ).toBe('high');
  });

  test('a row without levels resolves to auto', () => {
    const fast = rowFor(buildPickerRows([FAST], { collapseFamilies: true }), 'mock-fast');
    expect(
      resolveRowThinkingLevel({
        row: fast,
        map: writeModelThinkingLevel({}, 'claude', 'mock-fast', 'high'),
        provider: 'claude',
        currentModelId: 'mock-fast',
        threadThinkingLevel: 'high',
      }),
    ).toBe('auto');
  });
});

describe('variantMemberId', () => {
  test('returns the member id for a level', () => {
    const row = rowFor(buildPickerRows(CODEX_FAMILY, { collapseFamilies: true }), 'gpt-5.3-codex');
    expect(variantMemberId(row, 'xhigh')).toBe('gpt-5.3-codex-xhigh');
    expect(variantMemberId(row, 'max')).toBeUndefined();
  });
});

describe('stepReasoningLevel', () => {
  const levels = ['auto', 'low', 'medium', 'high'];

  test('steps one level in each direction', () => {
    expect(stepReasoningLevel(levels, 'low', 1)).toBe('medium');
    expect(stepReasoningLevel(levels, 'low', -1)).toBe('auto');
  });

  test('clamps at both ends without wrapping', () => {
    expect(stepReasoningLevel(levels, 'high', 1)).toBe('high');
    expect(stepReasoningLevel(levels, 'auto', -1)).toBe('auto');
  });

  test('a level missing from the options steps in from the nearest end', () => {
    expect(stepReasoningLevel(levels, 'max', -1)).toBe('high');
    expect(stepReasoningLevel(levels, 'max', 1)).toBe('auto');
    expect(stepReasoningLevel(levels, 'nope', 1)).toBe('auto');
  });

  test('empty options leave the level unchanged', () => {
    expect(stepReasoningLevel([], 'high', 1)).toBe('high');
  });
});

describe('clampThinkingLevelForModel', () => {
  const options = [OPUS, FAST, ...CODEX_FAMILY];

  test('keeps a level the new model can show', () => {
    expect(clampThinkingLevelForModel(options, 'claude-opus-4-6', 'high')).toBe('high');
  });

  test('resets a level the new model cannot show to auto', () => {
    expect(clampThinkingLevelForModel(options, 'mock-fast', 'high')).toBe('auto');
    expect(clampThinkingLevelForModel(options, 'claude-opus-4-6', 'minimal')).toBe('auto');
  });

  test('a variant model always clamps to auto unless it is a level', () => {
    expect(clampThinkingLevelForModel(options, 'gpt-5.3-codex-xhigh', 'auto')).toBe('auto');
    expect(isThinkingLevelValidForRow(undefined, 'high')).toBe(false);
    expect(isThinkingLevelValidForRow(undefined, 'auto')).toBe(true);
  });
});

describe('reasoningLevelLabel', () => {
  test('auto and default both read Default; others use the short labels', () => {
    expect(reasoningLevelLabel('auto')).toBe('Default');
    expect(reasoningLevelLabel('default')).toBe('Default');
    expect(reasoningLevelLabel('xhigh')).toBe('Extra High');
  });
});

describe('favorites and recents keyed by row', () => {
  test('a family row is favorited by its family key', () => {
    const rows = buildPickerRows([OPUS, ...CODEX_FAMILY], { collapseFamilies: true });
    const out = filterFavoriteModels(rows, 'cursor', [favoriteKey('cursor', 'gpt-5.3-codex')]);
    expect(out.map((row) => row.value)).toEqual(['gpt-5.3-codex']);
  });

  test('recents order rows by their keys', () => {
    const rows = buildPickerRows([OPUS, ...CODEX_FAMILY], { collapseFamilies: true });
    const ordered = orderModelsForPicker({
      items: rows,
      provider: 'cursor',
      recents: [favoriteKey('cursor', 'gpt-5.3-codex')],
    });
    expect(ordered.map((row) => row.value)).toEqual(['gpt-5.3-codex', 'claude-opus-4-6']);
  });
});

describe('filterFavoriteModels', () => {
  test('keeps only favorites for the active harness', () => {
    const items = [
      parseModelEntry({ value: 'a', label: 'A' }),
      parseModelEntry({ value: 'b', label: 'B' }),
    ];
    const out = filterFavoriteModels(items, 'claude', [favoriteKey('claude', 'b')]);
    expect(out.map((e) => e.value)).toEqual(['b']);
  });
});

describe('orderModelsForPicker', () => {
  test('recents precede the remaining models', () => {
    const items = [
      parseModelEntry({ value: 'm1', label: 'm1' }),
      parseModelEntry({ value: 'm2', label: 'm2' }),
      parseModelEntry({ value: 'm3', label: 'm3' }),
    ];
    const ordered = orderModelsForPicker({
      items,
      provider: 'opencode',
      recents: [favoriteKey('opencode', 'm3'), favoriteKey('opencode', 'm1')],
    });
    expect(ordered.map((e) => e.value)).toEqual(['m3', 'm1', 'm2']);
  });
});

describe('pickerShortcutBinding', () => {
  test('returns Mod+N for the first nine rows', () => {
    expect(pickerShortcutBinding(0)).toBe('Mod+1');
    expect(pickerShortcutBinding(8)).toBe('Mod+9');
    expect(pickerShortcutBinding(9)).toBeNull();
  });
});

describe('thinking map', () => {
  test('read and write per-model thinking levels', () => {
    const key = favoriteKey('claude', 'sonnet');
    const next = writeModelThinkingLevel({}, 'claude', 'sonnet', 'high');
    expect(next[key]).toBe('high');
    expect(readModelThinkingLevel(next, 'claude', 'sonnet')).toBe('high');
    expect(readModelThinkingLevel(next, 'claude', 'opus')).toBeUndefined();
  });

  test('thinkingShortLabel maps off to None', () => {
    expect(thinkingShortLabel('off')).toBe('None');
    expect(thinkingShortLabel('high')).toBe('High');
  });
});

describe('buildPickerRows owner-safe grouping', () => {
  test('keeps every distinct model id selectable and drops exact duplicates', () => {
    const rows = buildPickerRows(
      [
        { value: 'model-a', label: 'A' },
        { value: 'MODEL-A', label: 'A duplicate' },
        { value: ' model-a ', label: 'A spaced duplicate' },
        { value: '   ', label: 'blank' },
        { value: 'model-b', label: 'B' },
      ],
      { collapseFamilies: true },
    );
    expect(rows.map((row) => row.value)).toEqual(['model-a', 'model-b']);
  });

  test('expands a family whose members share a level so no model becomes unreachable', () => {
    const family: readonly ModelPickerOption[] = [
      {
        value: 'gpt-5-fast-high',
        label: 'GPT-5 Fast High',
        reasoningMode: 'variant',
        family: 'gpt-5',
        familyLabel: 'GPT-5',
        reasoning: 'high',
      },
      {
        value: 'gpt-5-high',
        label: 'GPT-5 High',
        reasoningMode: 'variant',
        family: 'gpt-5',
        familyLabel: 'GPT-5',
        reasoning: 'high',
      },
      {
        value: 'gpt-5-low',
        label: 'GPT-5 Low',
        reasoningMode: 'variant',
        family: 'gpt-5',
        familyLabel: 'GPT-5',
        reasoning: 'low',
      },
    ];
    const rows = buildPickerRows(family, { collapseFamilies: true });
    expect(rows.map((row) => row.value)).toEqual(['gpt-5-fast-high', 'gpt-5-high', 'gpt-5-low']);
    // Each row selects its own model id, so both "high" variants stay reachable.
    expect(rows.every((row) => row.modelId === row.value)).toBe(true);
    expect(findRowForModel(rows, 'gpt-5-high')?.modelId).toBe('gpt-5-high');
  });

  test('still collapses a family with one member per level', () => {
    const rows = buildPickerRows(CODEX_FAMILY, { collapseFamilies: true });
    expect(rows).toHaveLength(1);
    expect(rows[0]?.members).toHaveLength(CODEX_FAMILY.length);
  });
});

describe('filterParsedModels', () => {
  const rows = buildPickerRows([OPUS, ...CODEX_FAMILY, FAST], { collapseFamilies: true });

  test('matches a collapsed variant member id', () => {
    const found = filterParsedModels(rows, 'gpt-5.3-codex-high');
    expect(found.map((row) => row.value)).toEqual(['gpt-5.3-codex']);
  });

  test('matches a member level and its human level label', () => {
    expect(filterParsedModels(rows, 'xhigh').map((row) => row.value)).toEqual(['gpt-5.3-codex']);
    expect(filterParsedModels(rows, 'extra high').map((row) => row.value)).toEqual([
      'gpt-5.3-codex',
    ]);
  });

  test('keeps non-member matches and returns everything for a blank query', () => {
    expect(filterParsedModels(rows, 'opus').map((row) => row.value)).toEqual(['claude-opus-4-6']);
    expect(filterParsedModels(rows, '   ')).toHaveLength(rows.length);
    expect(filterParsedModels(rows, 'zzzzzz')).toHaveLength(0);
  });
});
