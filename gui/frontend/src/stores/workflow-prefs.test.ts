import { describe, expect, test } from 'bun:test';
import { STORAGE_WORKFLOW_PREFS_KEY } from '../core/constants';
import { DEFAULT_WORKFLOW_PREFS, normalizeWorkflowPrefs, useWorkflowPrefs } from './workflow-prefs';

describe('workflow-prefs clamp', () => {
  test('returns defaults for missing or corrupt payloads', () => {
    expect(normalizeWorkflowPrefs(null)).toEqual(DEFAULT_WORKFLOW_PREFS);
    expect(normalizeWorkflowPrefs('bad')).toEqual(DEFAULT_WORKFLOW_PREFS);
    expect(normalizeWorkflowPrefs({ defaultMode: 'nope' })).toEqual(DEFAULT_WORKFLOW_PREFS);
  });

  test('clamps type2Threshold to 50..100', () => {
    expect(normalizeWorkflowPrefs({ type2Threshold: 10 }).type2Threshold).toBe(50);
    expect(normalizeWorkflowPrefs({ type2Threshold: 200 }).type2Threshold).toBe(100);
    expect(normalizeWorkflowPrefs({ type2Threshold: 80 }).type2Threshold).toBe(80);
  });

  test('clamps autoBuildMaxTasks to 1..20', () => {
    expect(normalizeWorkflowPrefs({ autoBuildMaxTasks: 0 }).autoBuildMaxTasks).toBe(1);
    expect(normalizeWorkflowPrefs({ autoBuildMaxTasks: 99 }).autoBuildMaxTasks).toBe(20);
    expect(normalizeWorkflowPrefs({ autoBuildMaxTasks: 5 }).autoBuildMaxTasks).toBe(5);
  });

  test('clamps countdownSec to 0..30', () => {
    expect(normalizeWorkflowPrefs({ countdownSec: -1 }).countdownSec).toBe(0);
    expect(normalizeWorkflowPrefs({ countdownSec: 60 }).countdownSec).toBe(30);
    expect(normalizeWorkflowPrefs({ countdownSec: 12 }).countdownSec).toBe(12);
  });

  test('flowBar defaults to auto, keeps valid values, and rejects invalid ones', () => {
    expect(DEFAULT_WORKFLOW_PREFS.flowBar).toBe('auto');
    expect(normalizeWorkflowPrefs({}).flowBar).toBe('auto');
    expect(normalizeWorkflowPrefs({ flowBar: 'sometimes' }).flowBar).toBe('auto');
    expect(normalizeWorkflowPrefs({ flowBar: 42 }).flowBar).toBe('auto');
    expect(normalizeWorkflowPrefs({ flowBar: 'always' }).flowBar).toBe('always');
    expect(normalizeWorkflowPrefs({ flowBar: 'never' }).flowBar).toBe('never');
  });

  test('non-numeric numbers fall back to defaults and valid modes are kept', () => {
    const out = normalizeWorkflowPrefs({
      type2Threshold: 'high',
      autoBuildMaxTasks: Number.NaN,
      countdownSec: null,
      defaultMode: 'autopilot',
    });
    expect(out.type2Threshold).toBe(DEFAULT_WORKFLOW_PREFS.type2Threshold);
    expect(out.autoBuildMaxTasks).toBe(DEFAULT_WORKFLOW_PREFS.autoBuildMaxTasks);
    expect(out.countdownSec).toBe(DEFAULT_WORKFLOW_PREFS.countdownSec);
    expect(out.defaultMode).toBe('autopilot');
  });
});

describe('useWorkflowPrefs store', () => {
  test('update clamps and reset restores defaults', () => {
    const store = useWorkflowPrefs();
    store.update({ autoBuildMaxTasks: 50, defaultMode: 'manual' });
    expect(store.prefs().autoBuildMaxTasks).toBe(20);
    expect(store.prefs().defaultMode).toBe('manual');
    store.reset();
    expect(store.prefs()).toEqual(DEFAULT_WORKFLOW_PREFS);
  });

  test('update persists flowBar to localStorage', () => {
    const store = useWorkflowPrefs();
    store.update({ flowBar: 'never' });
    expect(store.prefs().flowBar).toBe('never');
    const raw = localStorage.getItem(STORAGE_WORKFLOW_PREFS_KEY);
    expect(raw).not.toBeNull();
    expect(raw).toContain('"flowBar":"never"');
    store.reset();
    expect(store.prefs().flowBar).toBe('auto');
  });
});
