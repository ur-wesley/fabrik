import { describe, expect, test } from 'bun:test';
import type { ProviderCapabilities } from '../../types/canvas';
import {
  DEFAULT_COMPRESSION_SETTINGS,
  IN_MODE_OPTIONS,
  OUT_MODE_OPTIONS,
  accessModeOptionOf,
  askModeSupport,
  askUnavailableReason,
  buildActiveComposerOptions,
  compressionSummary,
  formatComposerOptionsTooltip,
  type ActiveComposerOptionsInput,
} from './composer-options-model';

const FULL_CAPS: ProviderCapabilities = {
  queued_messages: true,
  active_steering: true,
  interrupt_turn: true,
  interactive_ask: true,
  interactive_questions: true,
  native_fork: false,
  compact: true,
  non_code_tool_boundary: true,
  strong_terminal_status: false,
  resume_session: true,
};

const NO_ASK_CAPS: ProviderCapabilities = {
  ...FULL_CAPS,
  interactive_ask: false,
  interactive_questions: false,
};

function input(overrides: Partial<ActiveComposerOptionsInput> = {}): ActiveComposerOptionsInput {
  return {
    accessMode: 'full',
    defaultAccessMode: 'full',
    draft: '',
    showWorktreeToggle: false,
    worktreeNewThread: false,
    compression: DEFAULT_COMPRESSION_SETTINGS,
    ...overrides,
  };
}

describe('askModeSupport', () => {
  test('is unknown without capabilities so older providers keep Ask', () => {
    expect(askModeSupport(undefined)).toBeNull();
    expect(askModeSupport(null)).toBeNull();
  });

  test('follows interactive_ask when capabilities are known', () => {
    expect(askModeSupport(FULL_CAPS)).toBe(true);
    expect(askModeSupport(NO_ASK_CAPS)).toBe(false);
  });
});

describe('askUnavailableReason', () => {
  test('is null whenever Ask is supported or unknown', () => {
    expect(askUnavailableReason(undefined, 'cursor')).toBeNull();
    expect(askUnavailableReason(null)).toBeNull();
    expect(askUnavailableReason(FULL_CAPS, 'cursor')).toBeNull();
  });

  test('names the provider that cannot ask', () => {
    expect(askUnavailableReason(NO_ASK_CAPS, 'cursor')).toBe(
      'Cursor does not support interactive Ask mode. Use Auto or Full access instead.',
    );
  });

  test('falls back to a generic subject when no provider name is given', () => {
    expect(askUnavailableReason(NO_ASK_CAPS)).toBe(
      'This provider does not support interactive Ask mode. Use Auto or Full access instead.',
    );
  });
});

describe('compressionSummary', () => {
  test('is null when both directions are off', () => {
    expect(compressionSummary(DEFAULT_COMPRESSION_SETTINGS)).toBeNull();
  });

  test('reports each enabled direction and both together', () => {
    expect(compressionSummary({ ...DEFAULT_COMPRESSION_SETTINGS, in_enabled: true })).toBe('In');
    expect(compressionSummary({ ...DEFAULT_COMPRESSION_SETTINGS, out_enabled: true })).toBe('Out');
    expect(
      compressionSummary({ ...DEFAULT_COMPRESSION_SETTINGS, in_enabled: true, out_enabled: true }),
    ).toBe('In+Out');
  });
});

describe('accessModeOptionOf', () => {
  test('returns the matching mode presentation', () => {
    expect(accessModeOptionOf('ask').label).toBe('Ask');
    expect(accessModeOptionOf('read-only').tone).toBe('neutral');
    expect(accessModeOptionOf('full').tone).toBe('success');
  });
});

describe('compression presets', () => {
  test('keep the five input and three output presets', () => {
    expect(IN_MODE_OPTIONS.map((option) => option.value)).toEqual([
      'smart_max',
      'balanced',
      'conservative',
      'aggressive',
      'max',
    ]);
    expect(OUT_MODE_OPTIONS.map((option) => option.value)).toEqual(['lite', 'full', 'ultra']);
  });
});

describe('buildActiveComposerOptions', () => {
  test('emits nothing while every setting is at its default', () => {
    expect(buildActiveComposerOptions(input())).toEqual([]);
  });

  test('emits one permissions chip when the mode differs from the default', () => {
    const chips = buildActiveComposerOptions(
      input({ accessMode: 'read-only', defaultAccessMode: 'full' }),
    );
    expect(chips).toHaveLength(1);
    expect(chips[0]).toMatchObject({
      kind: 'permissions',
      label: 'Read-only',
      icon: 'i-mdi-lock-outline',
      testId: 'composer-active-permissions',
      opensPopover: true,
      removeLabel: 'Reset permissions to default',
    });
    expect(chips[0]?.chipClass).toContain('border-line');
  });

  test('emits an Answer-only chip while the draft starts with /ask', () => {
    const chips = buildActiveComposerOptions(input({ draft: '/ask what changed?' }));
    expect(chips.map((chip) => chip.kind)).toEqual(['ask']);
    expect(chips[0]).toMatchObject({
      label: 'Answer only',
      icon: 'i-mdi-message-text',
      testId: 'composer-active-ask',
      opensPopover: false,
      removeLabel: 'Turn off Answer only',
    });
  });

  test('emits a worktree chip only for a visible, enabled worktree switch', () => {
    expect(
      buildActiveComposerOptions(input({ showWorktreeToggle: false, worktreeNewThread: true })),
    ).toEqual([]);
    const chips = buildActiveComposerOptions(
      input({ showWorktreeToggle: true, worktreeNewThread: true }),
    );
    expect(chips.map((chip) => chip.kind)).toEqual(['worktree']);
    expect(chips[0]).toMatchObject({
      label: 'New Worktree',
      icon: 'i-mdi-source-branch-plus',
      testId: 'composer-active-worktree',
      opensPopover: false,
      removeLabel: 'Disable new worktree',
    });
  });

  test('emits a trim chip naming the enabled directions', () => {
    const chips = buildActiveComposerOptions(
      input({
        compression: { ...DEFAULT_COMPRESSION_SETTINGS, in_enabled: true, out_enabled: true },
      }),
    );
    expect(chips.map((chip) => chip.kind)).toEqual(['compression']);
    expect(chips[0]).toMatchObject({
      label: 'Trim: In+Out',
      icon: 'i-mdi-content-cut',
      testId: 'composer-active-compression',
      opensPopover: true,
      removeLabel: 'Turn off token compression',
    });
  });

  test('keeps the chips in permissions, ask, worktree, compression order', () => {
    const chips = buildActiveComposerOptions(
      input({
        accessMode: 'auto',
        draft: '/ask who owns this file?',
        showWorktreeToggle: true,
        worktreeNewThread: true,
        compression: { ...DEFAULT_COMPRESSION_SETTINGS, out_enabled: true },
      }),
    );
    expect(chips.map((chip) => chip.kind)).toEqual([
      'permissions',
      'ask',
      'worktree',
      'compression',
    ]);
  });
});

describe('formatComposerOptionsTooltip', () => {
  test('shows the permissions alone while every setting is at its default', () => {
    expect(
      formatComposerOptionsTooltip(input({ accessMode: 'auto', defaultAccessMode: 'auto' })),
    ).toBe('Composer options · Permissions: Auto');
  });

  test('lists every non-default option', () => {
    expect(
      formatComposerOptionsTooltip(
        input({
          accessMode: 'read-only',
          draft: '/ask summarize',
          showWorktreeToggle: true,
          worktreeNewThread: true,
          compression: { ...DEFAULT_COMPRESSION_SETTINGS, in_enabled: true },
        }),
      ),
    ).toBe('Composer options · Read-only · Answer only · New Worktree · Trim: In');
  });

  test('omits the permissions part when the mode is the default', () => {
    expect(
      formatComposerOptionsTooltip(
        input({ compression: { ...DEFAULT_COMPRESSION_SETTINGS, out_enabled: true } }),
      ),
    ).toBe('Composer options · Trim: Out');
  });
});
