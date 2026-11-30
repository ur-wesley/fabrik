import { describe, expect, it } from 'bun:test';
import {
  buildPastedAttachment,
  formatAttachmentBytes,
  isLargePaste,
  parseAttachmentsJSON,
} from './chat-attachments';

describe('isLargePaste', () => {
  it('returns false for short single-line and multi-line text', () => {
    expect(isLargePaste('hello world')).toBe(false);
    expect(isLargePaste('line\n'.repeat(20))).toBe(false);
  });

  it('returns true when exceeding char threshold', () => {
    expect(isLargePaste('a'.repeat(4001))).toBe(true);
  });

  it('returns true when exceeding line threshold', () => {
    expect(isLargePaste('x\n'.repeat(81))).toBe(true);
  });
});

describe('buildPastedAttachment', () => {
  it('creates a pasted-text attachment with byte size', () => {
    const att = buildPastedAttachment('hello', 1);
    expect(att.name).toBe('pasted-text.txt');
    expect(att.kind).toBe('pasted');
    expect(att.size).toBe(5);
    expect(att.text_content).toBe('hello');
    expect(buildPastedAttachment('x', 2).name).toBe('pasted-text-2.txt');
  });
});

describe('formatAttachmentBytes', () => {
  it('formats bytes, KB, and MB cleanly', () => {
    expect(formatAttachmentBytes(512)).toBe('512 B');
    expect(formatAttachmentBytes(2048)).toBe('2.0 KB');
    expect(formatAttachmentBytes(1024 * 1024 * 2)).toBe('2.0 MB');
  });
});

describe('parseAttachmentsJSON', () => {
  it('parses valid attachment arrays and ignores invalid inputs', () => {
    expect(parseAttachmentsJSON(null)).toEqual([]);
    expect(parseAttachmentsJSON('bad-json')).toEqual([]);
    const parsed = parseAttachmentsJSON(
      JSON.stringify([{ name: 'shot.png', mime_type: 'image/png', size: 120, kind: 'image' }]),
    );
    expect(parsed).toHaveLength(1);
    expect(parsed[0]?.name).toBe('shot.png');
    expect(parsed[0]?.kind).toBe('image');
  });
});
