import { describe, expect, test } from 'bun:test';
import {
  defaultViewModeForRef,
  hasRichTextPreviewMode,
  isPreviewableBinaryKind,
  resolveFilePreviewKind,
} from './file-preview-kind';

describe('file-preview-kind', () => {
  test('classifies binary and structured formats by extension and MIME', () => {
    expect(resolveFilePreviewKind('docs/spec.pdf')).toBe('pdf');
    expect(resolveFilePreviewKind('assets/shot.PNG')).toBe('image');
    expect(resolveFilePreviewKind('icons/logo.svg')).toBe('svg');
    expect(resolveFilePreviewKind('data/report.csv')).toBe('csv');
    expect(resolveFilePreviewKind('data/report.tsv')).toBe('tsv');
    expect(resolveFilePreviewKind('pkg/config.json')).toBe('json');
    expect(resolveFilePreviewKind('.fabrik/export/issues.jsonl')).toBe('jsonl');
    expect(resolveFilePreviewKind('src/app.ts:42')).toBe('code');
    expect(resolveFilePreviewKind('unknown.bin', { binary: true })).toBe('binary');
    expect(resolveFilePreviewKind('blob', { mimeType: 'application/pdf', binary: true })).toBe(
      'pdf',
    );
  });

  test('identifies rich modes and default view mode with line focus', () => {
    expect(hasRichTextPreviewMode('csv')).toBe(true);
    expect(hasRichTextPreviewMode('json')).toBe(true);
    expect(hasRichTextPreviewMode('svg')).toBe(true);
    expect(hasRichTextPreviewMode('pdf')).toBe(false);
    expect(isPreviewableBinaryKind('pdf')).toBe(true);
    expect(isPreviewableBinaryKind('image')).toBe(true);
    expect(isPreviewableBinaryKind('binary')).toBe(false);
    expect(defaultViewModeForRef('csv', 0)).toBe('preview');
    expect(defaultViewModeForRef('json', 14)).toBe('code');
  });
});
