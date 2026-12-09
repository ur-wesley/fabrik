import { describe, expect, it } from 'bun:test';
import {
  CANVAS_ACCESS_MODES,
  CANVAS_CHAT_AGENTS,
  LOOP_CARD_TYPES,
  isCanvasAccessMode,
  isCanvasChatAgentId,
  isCardType,
  isLoopCardType,
  normalizeCanvasAccessMode,
  normalizeCanvasChatAgent,
  normalizeCardType,
} from './canvas';

describe('canvas chat agents and access modes', () => {
  it('defaults initial chat agent to build and maps legacy ids to the 3 modes', () => {
    expect(CANVAS_CHAT_AGENTS.map((entry) => entry.id)).toEqual(['discuss', 'architect', 'build']);
    expect(CANVAS_CHAT_AGENTS[0]?.id).toBe('discuss');
    expect(CANVAS_CHAT_AGENTS[0]?.label).toBe('Discuss');
    expect(CANVAS_CHAT_AGENTS[0]?.scope).toBe('ping-pong');
    expect(CANVAS_CHAT_AGENTS[0]?.desc).toBe(
      'Idea ping-pong, trade-offs & clarifying questions (read-only on code)',
    );
    expect(CANVAS_CHAT_AGENTS[1]?.id).toBe('architect');
    expect(CANVAS_CHAT_AGENTS[1]?.label).toBe('Plan');
    expect(CANVAS_CHAT_AGENTS[2]?.id).toBe('build');
    expect(CANVAS_CHAT_AGENTS[2]?.label).toBe('Build');
    expect(normalizeCanvasChatAgent(undefined)).toBe('build');
    expect(normalizeCanvasChatAgent('')).toBe('build');
    expect(normalizeCanvasChatAgent('unknown')).toBe('build');
    expect(normalizeCanvasChatAgent('agent')).toBe('build');
    expect(normalizeCanvasChatAgent('general')).toBe('build');
    expect(normalizeCanvasChatAgent('dispatch')).toBe('build');
    expect(normalizeCanvasChatAgent('plan')).toBe('architect');
    expect(normalizeCanvasChatAgent('build')).toBe('build');
    expect(normalizeCanvasChatAgent(' Build ')).toBe('build');
    expect(normalizeCanvasChatAgent('queue')).toBe('build');
    expect(normalizeCanvasChatAgent('explore')).toBe('discuss');
    expect(normalizeCanvasChatAgent('canvas')).toBe('discuss');
    expect(isCanvasChatAgentId('discuss')).toBe(true);
    expect(isCanvasChatAgentId('general')).toBe(true);
    expect(isCanvasChatAgentId('canvas')).toBe(true);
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
