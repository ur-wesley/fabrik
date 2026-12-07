import { describe, expect, test } from 'bun:test';
import { computeListEdit, type ListEdit, type ListEditKey } from './composer-list-editing';

/** Splices an edit into the draft it was computed from. */
function apply(draft: string, edit: ListEdit): string {
  return draft.slice(0, edit.start) + edit.text + draft.slice(edit.end);
}

/**
 * `|` marks a collapsed caret, `{...}` marks a selection. Returns the draft
 * with the markers removed plus the selection bounds.
 */
function mark(marked: string): { draft: string; start: number; end: number } {
  const open = marked.indexOf('{');
  if (open !== -1) {
    const close = marked.indexOf('}') - 1;
    return { draft: marked.replace('{', '').replace('}', ''), start: open, end: close };
  }
  const caret = marked.indexOf('|');
  return { draft: marked.replace('|', ''), start: caret, end: caret };
}

/**
 * Runs the engine on a marked input and returns the resulting draft with the
 * caret re-marked as `|`, or `null` when the engine declines the key.
 */
function run(marked: string, key: ListEditKey): string | null {
  const { draft, start, end } = mark(marked);
  const edit = computeListEdit(draft, start, end, key);
  if (edit === null) {
    return null;
  }
  const result = apply(draft, edit);
  expect(edit.caret).toBeGreaterThanOrEqual(0);
  expect(edit.caret).toBeLessThanOrEqual(result.length);
  return `${result.slice(0, edit.caret)}|${result.slice(edit.caret)}`;
}

describe('computeListEdit newline', () => {
  test('continues a dash bullet', () => {
    expect(run('- foo|', 'newline')).toBe('- foo\n- |');
  });

  test('continues star and plus bullets', () => {
    expect(run('* foo|', 'newline')).toBe('* foo\n* |');
    expect(run('+ foo|', 'newline')).toBe('+ foo\n+ |');
  });

  test('increments a dot-numbered item', () => {
    expect(run('1. foo|', 'newline')).toBe('1. foo\n2. |');
  });

  test('increments a paren-numbered item and keeps the delimiter', () => {
    expect(run('1) foo|', 'newline')).toBe('1) foo\n2) |');
  });

  test('increments across a digit boundary', () => {
    expect(run('9. a|', 'newline')).toBe('9. a\n10. |');
  });

  test('continues a task box as unchecked from a checked item', () => {
    expect(run('- [x] done|', 'newline')).toBe('- [x] done\n- [ ] |');
    expect(run('- [X] done|', 'newline')).toBe('- [X] done\n- [ ] |');
  });

  test('continues a task box from an unchecked item', () => {
    expect(run('1. [ ] todo|', 'newline')).toBe('1. [ ] todo\n2. [ ] |');
  });

  test('continues a blockquote', () => {
    expect(run('> quote|', 'newline')).toBe('> quote\n> |');
  });

  test('keeps the indent of a nested item', () => {
    expect(run('  - nested|', 'newline')).toBe('  - nested\n  - |');
  });

  test('splits the item at the caret and moves the trailing text', () => {
    expect(run('- foo|bar', 'newline')).toBe('- foo\n- |bar');
  });

  test('drops leading spaces of the moved text', () => {
    expect(run('- foo|   bar', 'newline')).toBe('- foo\n- |bar');
  });

  test('replaces a selection with the line break', () => {
    expect(run('- {foo}bar', 'newline')).toBe('- \n- |bar');
  });

  test('empty bullet exits the list and leaves an empty line', () => {
    expect(run('- |', 'newline')).toBe('|');
    expect(run('x\n- |', 'newline')).toBe('x\n|');
  });

  test('empty indented bullet keeps its indent', () => {
    expect(run('  - |', 'newline')).toBe('  |');
  });

  test('empty task item exits the list', () => {
    expect(run('- [ ] |', 'newline')).toBe('|');
  });

  test('empty numbered item exits and renumbers the following items', () => {
    expect(run('1. a\n2. |\n3. b\n4. c', 'newline')).toBe('1. a\n|\n2. b\n3. c');
  });

  test('renumbers the following items after an insert in the middle', () => {
    expect(run('1. a\n2. b|\n3. c\n4. d', 'newline')).toBe('1. a\n2. b\n3. |\n4. c\n5. d');
  });

  test('skips deeper-indented lines while renumbering', () => {
    expect(run('1. a|\n  1. deep\n2. b', 'newline')).toBe('1. a\n2. |\n  1. deep\n3. b');
  });

  test('stops renumbering at a blank line', () => {
    expect(run('1. a|\n\n2. b', 'newline')).toBe('1. a\n2. |\n\n2. b');
  });

  test('returns null on a non-list line', () => {
    expect(run('plain|', 'newline')).toBeNull();
  });

  test('returns null when the caret is inside the marker', () => {
    expect(run('-| foo', 'newline')).toBeNull();
    expect(run('1|. foo', 'newline')).toBeNull();
  });

  test('returns null for a multi-line selection', () => {
    expect(run('- {a\n- b}', 'newline')).toBeNull();
  });

  test('returns null inside a fenced code block', () => {
    expect(run('```\n- a|\n```', 'newline')).toBeNull();
  });

  test('works again after a closed fenced code block', () => {
    expect(run('```\n- a\n```\n- b|', 'newline')).toBe('```\n- a\n```\n- b\n- |');
  });

  test('preserves CRLF line endings', () => {
    expect(run('- foo|\r\n- bar', 'newline')).toBe('- foo\r\n- |\r\n- bar');
    expect(run('1. a|\r\n2. b', 'newline')).toBe('1. a\r\n2. |\r\n3. b');
  });

  test('caret at the start of the draft on a list line returns null', () => {
    expect(run('|- foo', 'newline')).toBeNull();
  });

  test('caret at the end of the draft continues the list', () => {
    expect(run('- foo|', 'newline')).toBe('- foo\n- |');
  });
});

describe('computeListEdit indent', () => {
  test('indents a bullet by two spaces', () => {
    expect(run('- a|', 'indent')).toBe('  - a|');
  });

  test('indents with the caret anywhere on the line', () => {
    expect(run('|- a', 'indent')).toBe('  |- a');
    expect(run('- |a', 'indent')).toBe('  - |a');
  });

  test('indents a task item', () => {
    expect(run('- [ ] a|', 'indent')).toBe('  - [ ] a|');
  });

  test('restarts a numbered item at 1 and renumbers the old-level siblings', () => {
    expect(run('1. a\n2. b|', 'indent')).toBe('1. a\n  1. b|');
    expect(run('1. a\n2. b|\n3. c', 'indent')).toBe('1. a\n  1. b|\n2. c');
  });

  test('returns null on a non-list line', () => {
    expect(run('plain|', 'indent')).toBeNull();
  });

  test('returns null inside a fenced code block', () => {
    expect(run('```\n- a|\n```', 'indent')).toBeNull();
  });

  test('returns null on a blockquote', () => {
    expect(run('> a|', 'indent')).toBeNull();
  });
});

describe('computeListEdit outdent', () => {
  test('outdents a bullet by up to two spaces', () => {
    expect(run('  - a|', 'outdent')).toBe('- a|');
    expect(run('   - a|', 'outdent')).toBe(' - a|');
  });

  test('outdents a numbered item to the previous sibling number plus one', () => {
    expect(run('1. a\n  1. b|\n2. c', 'outdent')).toBe('1. a\n2. b|\n3. c');
  });

  test('outdents a numbered item with no previous sibling to 1', () => {
    expect(run('  1. b|', 'outdent')).toBe('1. b|');
  });

  test('returns null for a non-indented list line', () => {
    expect(run('- a|', 'outdent')).toBeNull();
  });

  test('returns null for a non-list line', () => {
    expect(run('  plain|', 'outdent')).toBeNull();
  });

  test('returns null inside a fenced code block', () => {
    expect(run('```\n  - a|\n```', 'outdent')).toBeNull();
  });
});

describe('computeListEdit edit shape', () => {
  test('returns a single range that covers only the changed text', () => {
    const draft = 'intro\n- foo';
    const edit = computeListEdit(draft, draft.length, draft.length, 'newline');
    expect(edit).toEqual({
      start: draft.length,
      end: draft.length,
      text: '\n- ',
      caret: draft.length + 3,
    });
  });

  test('applies the edit back to the draft the caller holds', () => {
    const draft = '1. a\n2. b\n3. c';
    const edit = computeListEdit(draft, 4, 4, 'newline');
    expect(edit).not.toBeNull();
    if (edit !== null) {
      expect(apply(draft, edit)).toBe('1. a\n2. \n3. b\n4. c');
    }
  });
});
