import { describe, expect, it } from 'bun:test';
import {
  CANVAS_ACCESS_MODES,
  CANVAS_CHAT_AGENTS,
  LOOP_CARD_TYPES,
  isCanvasAccessMode,
  isCardType,
  isLoopCardType,
  normalizeCanvasAccessMode,
  normalizeCanvasChatAgent,
  normalizeCardType,
} from './canvas';

describe('canvas chat agents and access modes', () => {
  it('defaults initial chat agent to non-code general router and maps legacy ids', () => {
    expect(CANVAS_CHAT_AGENTS.map((entry) => entry.id)).toEqual([
      'general',
      'canvas',
      'discuss',
      'architect',
      'dispatch',
      'build',
    ]);
    expect(CANVAS_CHAT_AGENTS[0]?.id).toBe('general');
    expect(CANVAS_CHAT_AGENTS[0]?.label).toBe('General');
    expect(CANVAS_CHAT_AGENTS[5]?.id).toBe('build');
    expect(CANVAS_CHAT_AGENTS[5]?.label).toBe('Build');
    expect(normalizeCanvasChatAgent(undefined)).toBe('general');
    expect(normalizeCanvasChatAgent('')).toBe('general');
    expect(normalizeCanvasChatAgent('unknown')).toBe('general');
    expect(normalizeCanvasChatAgent('agent')).toBe('general');
    expect(normalizeCanvasChatAgent('general')).toBe('general');
    expect(normalizeCanvasChatAgent('plan')).toBe('architect');
    expect(normalizeCanvasChatAgent('build')).toBe('build');
    expect(normalizeCanvasChatAgent(' Build ')).toBe('build');
    expect(normalizeCanvasChatAgent('queue')).toBe('dispatch');
    expect(normalizeCanvasChatAgent('explore')).toBe('discuss');
    expect(normalizeCanvasChatAgent('canvas')).toBe('canvas');
  });

  it('defaults directory access mode to full and validates allowed modes', () => {
    expect(CANVAS_ACCESS_MODES.map((entry) => entry.id)).toEqual([
      'read-only',
      'ask',
      'auto',
      'full',
    ]);
    expect(CANVAS_ACCESS_MODES.map((entry) => entry.label)).toEqual([
      'Read-only',
      'Ask',
      'Auto',
      'Full access',
    ]);
    expect(isCanvasAccessMode('full')).toBe(true);
    expect(isCanvasAccessMode('auto')).toBe(true);
    expect(isCanvasAccessMode('ask')).toBe(true);
    expect(isCanvasAccessMode('read-only')).toBe(true);
    expect(isCanvasAccessMode('other')).toBe(false);
    expect(normalizeCanvasAccessMode(undefined)).toBe('full');
    expect(normalizeCanvasAccessMode('')).toBe('full');
    expect(normalizeCanvasAccessMode('auto')).toBe('auto');
    expect(normalizeCanvasAccessMode(' Auto ')).toBe('auto');
    expect(normalizeCanvasAccessMode('ask')).toBe('ask');
    expect(normalizeCanvasAccessMode('read-only')).toBe('read-only');
  });

  it('treats constraint as a first-class LoopCardType', () => {
    expect(LOOP_CARD_TYPES).toContain('constraint');
    expect(isLoopCardType('constraint')).toBe(true);
    expect(isCardType('constraint')).toBe(true);
    expect(normalizeCardType('CONSTRAINT')).toBe('constraint');
    expect(normalizeCardType('unknown-kind')).toBe('note');
  });
});
