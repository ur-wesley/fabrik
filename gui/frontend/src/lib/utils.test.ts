import { describe, expect, test } from 'bun:test';
import { cn } from './utils';

describe('cn custom @theme token merging', () => {
  test('deduplicates control height utilities against each other and standard h-*', () => {
    expect(cn('h-control-lg', 'h-control-md')).toBe('h-control-md');
    expect(cn('h-control-md', 'h-6')).toBe('h-6');
    expect(cn('h-6', 'h-control-sm')).toBe('h-control-sm');
  });

  test('deduplicates control size and min-height utilities', () => {
    expect(cn('size-control-md', 'size-control-sm')).toBe('size-control-sm');
    expect(cn('size-control-sm', 'size-6')).toBe('size-6');
    expect(cn('min-h-pane-header', 'min-h-8')).toBe('min-h-8');
  });

  test('keeps text color when merging custom text-* utilities', () => {
    expect(cn('text-meta', 'text-fg')).toBe('text-meta text-fg');
  });
});

describe('cn motion and transition token merging', () => {
  test('a later transition utility replaces a preset transition token', () => {
    expect(cn('transition-fast', 'transition-[width]')).toBe('transition-[width]');
    expect(cn('transition-base', 'transition-fast')).toBe('transition-fast');
  });

  test('keeps unrelated classes next to transition presets', () => {
    expect(cn('transition-fast', 'text-fg')).toBe('transition-fast text-fg');
  });

  test('motion-* recipes replace each other and standard animate-* utilities', () => {
    expect(cn('motion-pop', 'motion-fade')).toBe('motion-fade');
    expect(cn('animate-pulse', 'motion-collapse')).toBe('motion-collapse');
    expect(cn('motion-panel', 'animate-spin')).toBe('animate-spin');
  });

  test('motion-* recipes coexist with unrelated classes', () => {
    expect(cn('overflow-hidden motion-collapse', 'outline-hidden')).toBe(
      'overflow-hidden motion-collapse outline-hidden',
    );
  });
});
