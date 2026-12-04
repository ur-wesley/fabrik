import { describe, expect, test } from 'bun:test';
import { RULES, exitCodeFor, lintSource, type Violation } from './class-guard';

const FEATURE = 'src/features/example/example.tsx';
const UI_FILE = 'src/components/ui/example.tsx';

function ids(path: string, source: string): string[] {
  return lintSource(path, source).map((v) => v.ruleId);
}

describe('rule table', () => {
  test('new rules carry the severities the ticket asks for', () => {
    const severities = Object.fromEntries(RULES.map((r) => [r.id, r.severity ?? 'error']));
    expect(severities).toMatchObject({
      'no-raw-radius': 'error',
      'no-raw-text-size': 'warn',
      'no-raw-popover': 'error',
      'no-raw-dialog': 'error',
      'no-raw-kobalte': 'warn',
      'no-raw-spinner': 'error',
      'no-raw-kbd': 'error',
      'no-transition-all': 'error',
      'no-legacy-surface': 'error',
      'no-puppertino': 'error',
      'no-input-checkbox': 'error',
      'no-role-widgets': 'warn',
      'raw-button': 'error',
    });
  });

  test('rule ids are unique', () => {
    const all = RULES.map((r) => r.id);
    expect(new Set(all).size).toBe(all.length);
  });
});

describe('no-raw-radius', () => {
  test('flags named radius sizes, directional forms, bare rounded and arbitrary values', () => {
    expect(ids(FEATURE, '<div class="rounded-md p-2" />')).toContain('no-raw-radius');
    expect(ids(FEATURE, '<div class="rounded-2xl" />')).toContain('no-raw-radius');
    expect(ids(FEATURE, '<div class="rounded-t-lg" />')).toContain('no-raw-radius');
    expect(ids(FEATURE, '<div class="rounded-full" />')).toContain('no-raw-radius');
    expect(ids(FEATURE, '<div class="rounded p-2" />')).toContain('no-raw-radius');
    expect(ids(FEATURE, '<div class="rounded-[6px]" />')).toContain('no-raw-radius');
  });

  test('allows role tokens and none', () => {
    const source =
      '<div class="rounded-control rounded-card rounded-floating rounded-dialog rounded-pill rounded-none" />';
    expect(ids(FEATURE, source)).not.toContain('no-raw-radius');
  });

  test('applies inside components/ui too, and honours an inline allow', () => {
    expect(ids(UI_FILE, '<div class="rounded-lg" />')).toContain('no-raw-radius');
    const allowed = "// guard-allow no-raw-radius: prop value, not a class\nconst s = 'rounded';";
    expect(ids(UI_FILE, allowed)).not.toContain('no-raw-radius');
  });
});

describe('no-raw-text-size (warn)', () => {
  test('warns on raw sizes outside components/ui', () => {
    const hits = lintSource(FEATURE, '<span class="text-xs">x</span>');
    expect(hits).toHaveLength(1);
    expect(hits[0]?.severity).toBe('warn');
    expect(ids(FEATURE, '<span class="text-sm/50" />')).toContain('no-raw-text-size');
  });

  test('ignores text utilities and components/ui', () => {
    expect(ids(FEATURE, '<span class="text-meta text-fg" />')).not.toContain('no-raw-text-size');
    expect(ids(UI_FILE, '<span class="text-sm" />')).not.toContain('no-raw-text-size');
  });
});

describe('no-raw-popover and no-raw-dialog', () => {
  test('flag Popover.Content and Dialog.Content outside components/ui', () => {
    expect(ids(FEATURE, '<Popover.Content class="x" />')).toContain('no-raw-popover');
    expect(ids(FEATURE, '<Dialog.Content class="x" />')).toContain('no-raw-dialog');
  });

  test('allow PopoverContent / DialogContent wrappers and ui files', () => {
    expect(ids(FEATURE, '<PopoverContent size="sm" />')).not.toContain('no-raw-popover');
    expect(ids(FEATURE, '<DialogContent size="md" />')).not.toContain('no-raw-dialog');
    expect(ids(UI_FILE, '<Popover.Content class="x" />')).not.toContain('no-raw-popover');
    expect(ids(UI_FILE, '<Dialog.Content class="x" />')).not.toContain('no-raw-dialog');
  });
});

describe('no-raw-kobalte (warn)', () => {
  test('warns on Kobalte imports outside components/ui', () => {
    const hits = lintSource(FEATURE, "import { Tooltip } from '@kobalte/core/tooltip';");
    expect(hits.map((v) => [v.ruleId, v.severity])).toEqual([['no-raw-kobalte', 'warn']]);
    expect(ids(FEATURE, 'import { Dialog } from "@kobalte/core";')).toContain('no-raw-kobalte');
  });

  test('allows components/ui and unrelated imports', () => {
    expect(ids(UI_FILE, "import { Dialog } from '@kobalte/core/dialog';")).not.toContain(
      'no-raw-kobalte',
    );
    expect(ids(FEATURE, "import { Tooltip } from './tooltip';")).not.toContain('no-raw-kobalte');
  });
});

describe('no-raw-spinner', () => {
  test('flags animate-spin outside the Spinner', () => {
    expect(ids(FEATURE, '<i class="animate-spin" />')).toContain('no-raw-spinner');
  });

  test('allows ui/spinner.tsx and animate-pulse', () => {
    expect(ids('src/components/ui/spinner.tsx', '<i class="animate-spin" />')).not.toContain(
      'no-raw-spinner',
    );
    expect(ids(FEATURE, '<i class="animate-pulse" />')).not.toContain('no-raw-spinner');
  });
});

describe('no-raw-kbd', () => {
  test('flags <kbd> and hard-coded Ctrl+ / Cmd+ labels', () => {
    expect(ids(FEATURE, '<kbd>K</kbd>')).toContain('no-raw-kbd');
    expect(ids(FEATURE, '<Tip shortcut="Ctrl+K" />')).toContain('no-raw-kbd');
    expect(ids(FEATURE, "const label = 'Cmd+S';")).toContain('no-raw-kbd');
    expect(ids(FEATURE, 'const label = `Ctrl+${key}`;')).toContain('no-raw-kbd');
  });

  test('allows Kbd, the kbd folder, lib/hotkey files and platform-neutral combos', () => {
    expect(ids(FEATURE, '<Kbd combo="Mod+K" />')).not.toContain('no-raw-kbd');
    expect(ids('src/components/ui/kbd/kbd.tsx', '<kbd>{x}</kbd>')).not.toContain('no-raw-kbd');
    expect(ids('src/lib/hotkey-format.ts', "const s = 'Ctrl+K';")).not.toContain('no-raw-kbd');
  });

  test('honours an inline allow for the terminal interrupt hint', () => {
    const source =
      '<ActionTipButton\n  // guard-allow no-raw-kbd: literal Ctrl+C\n  kbd="Ctrl+C"\n/>';
    expect(ids(FEATURE, source)).not.toContain('no-raw-kbd');
  });
});

describe('no-transition-all', () => {
  test('flags transition-all and allows named transitions', () => {
    expect(ids(FEATURE, '<div class="transition-all" />')).toContain('no-transition-all');
    expect(ids(FEATURE, '<div class="transition-[width] transition-fast" />')).not.toContain(
      'no-transition-all',
    );
  });
});

describe('no-legacy-surface', () => {
  test('flags legacy surface classes outside index.css and glass-sheet', () => {
    expect(ids(FEATURE, '<div class="chrome-toolbar" />')).toContain('no-legacy-surface');
    expect(ids(FEATURE, '<div class="glass-dialog" />')).toContain('no-legacy-surface');
    expect(ids(FEATURE, '<div class="glass-popover" />')).toContain('no-legacy-surface');
    expect(ids(FEATURE, '<div class="chrome-card" />')).toContain('no-legacy-surface');
  });

  test('allows surface-* utilities and the allow paths', () => {
    expect(ids(FEATURE, '<div class="surface-toolbar chrome-header" />')).not.toContain(
      'no-legacy-surface',
    );
    expect(
      ids('src/components/ui/glass-sheet/glass-sheet-header.tsx', '<div class="chrome-card" />'),
    ).not.toContain('no-legacy-surface');
    expect(ids('src/index.css', '.glass-dialog { }')).not.toContain('no-legacy-surface');
  });
});

describe('no-raw-glass-surface', () => {
  test('flags raw surface-floating and surface-dialog outside GlassSurface', () => {
    expect(ids(FEATURE, '<div class="surface-floating rounded-floating" />')).toContain(
      'no-raw-glass-surface',
    );
    expect(ids(FEATURE, '<div class="surface-dialog rounded-dialog" />')).toContain(
      'no-raw-glass-surface',
    );
  });

  test('allows GlassSurface, index.css, and gallery-surfaces', () => {
    expect(
      ids('src/components/ui/glass-surface.tsx', "floating: 'surface-floating'"),
    ).not.toContain('no-raw-glass-surface');
    expect(
      ids('src/features/gallery/gallery-surfaces.tsx', "{ cls: 'surface-floating' }"),
    ).not.toContain('no-raw-glass-surface');
    expect(ids('src/index.css', '@utility surface-floating { }')).not.toContain(
      'no-raw-glass-surface',
    );
  });
});

describe('no-puppertino', () => {
  test('flags --p- custom properties and puppertino names', () => {
    expect(ids(FEATURE, "<div style={{ '--p-accent': 'red' }} />")).toContain('no-puppertino');
    expect(ids(FEATURE, "import { Puppertino } from 'puppertino';")).toContain('no-puppertino');
  });

  test('allows semantic theme variables', () => {
    expect(ids(FEATURE, "<div class=\"bg-base\" style={{ '--theme-x': 'red' }} />")).not.toContain(
      'no-puppertino',
    );
  });
});

describe('no-input-checkbox', () => {
  test('flags native checkbox inputs outside components/ui', () => {
    expect(ids(FEATURE, '<input type="checkbox" />')).toContain('no-input-checkbox');
    expect(ids(FEATURE, "<input type='checkbox' />")).toContain('no-input-checkbox');
  });

  test('allows Checkbox and components/ui', () => {
    expect(ids(FEATURE, '<Checkbox checked={x} />')).not.toContain('no-input-checkbox');
    expect(ids(UI_FILE, '<input type="checkbox" />')).not.toContain('no-input-checkbox');
  });
});

describe('no-role-widgets (warn)', () => {
  test('warns on tab, tablist, listbox and switch roles outside components/ui', () => {
    for (const role of ['tab', 'tablist', 'listbox', 'switch']) {
      const hits = lintSource(FEATURE, `<div role="${role}" />`);
      expect(hits.map((v) => [v.ruleId, v.severity])).toEqual([['no-role-widgets', 'warn']]);
    }
  });

  test('allows other roles and components/ui', () => {
    expect(ids(FEATURE, '<div role="button" />')).not.toContain('no-role-widgets');
    expect(ids(UI_FILE, '<div role="tab" />')).not.toContain('no-role-widgets');
  });
});

describe('raw-button', () => {
  test('flags a raw button outside components/ui', () => {
    expect(ids(FEATURE, '<button type="button">x</button>')).toContain('raw-button');
  });

  test('allows a button with a guard-allow comment on the same line or the line above', () => {
    const above = '{/* guard-allow raw-button: inline link */}\n<button type="button" />';
    expect(ids(FEATURE, above)).not.toContain('raw-button');
    const same = '<button type="button" /> // guard-allow raw-button: port handle';
    expect(ids(FEATURE, same)).not.toContain('raw-button');
  });

  test('does not allow a button two lines below the comment', () => {
    const tooFar = '// guard-allow raw-button: reason\n\n<button type="button" />';
    expect(ids(FEATURE, tooFar)).toContain('raw-button');
  });

  test('allows buttons inside components/ui and <Button>', () => {
    expect(ids(UI_FILE, '<button type="button" />')).not.toContain('raw-button');
    expect(ids(FEATURE, '<Button variant="ghost" />')).not.toContain('raw-button');
  });
});

describe('inline allow mechanism', () => {
  test('only silences the named rule', () => {
    const source = '// guard-allow raw-button: reason\n<button class="transition-all" />';
    const found = ids(FEATURE, source);
    expect(found).not.toContain('raw-button');
    expect(found).toContain('no-transition-all');
  });

  test('requires a reason after the colon', () => {
    const source = '// guard-allow raw-button:\n<button type="button" />';
    expect(ids(FEATURE, source)).toContain('raw-button');
  });
});

describe('test files and paths', () => {
  test('markup rules skip *.test.ts(x) files', () => {
    expect(ids('src/features/example/example.test.tsx', '<kbd>K</kbd>')).not.toContain(
      'no-raw-kbd',
    );
    expect(ids('src/features/example/example.test.tsx', '<button />')).not.toContain('raw-button');
    expect(ids('src/features/example/example.tsx', '<kbd>K</kbd>')).toContain('no-raw-kbd');
  });

  test('line numbers survive block comments', () => {
    const source = '/* one\ntwo\nthree */\n<kbd>K</kbd>';
    const [hit] = lintSource(FEATURE, source);
    expect(hit?.line).toBe(4);
  });
});

describe('exit codes', () => {
  const warn: Violation = {
    ruleId: 'no-role-widgets',
    severity: 'warn',
    file: FEATURE,
    line: 1,
    match: 'role="tab"',
    message: '',
  };
  const error: Violation = { ...warn, ruleId: 'raw-button', severity: 'error', match: '<button' };

  test('warnings exit 0 unless strict', () => {
    expect(exitCodeFor([warn], false)).toBe(0);
    expect(exitCodeFor([warn], true)).toBe(1);
  });

  test('errors always exit 1', () => {
    expect(exitCodeFor([error], false)).toBe(1);
    expect(exitCodeFor([], true)).toBe(0);
  });
});
