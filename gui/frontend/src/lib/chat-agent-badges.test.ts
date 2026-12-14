import { describe, expect, it } from 'bun:test';
import type { AgentGlyphName } from '../components/ui/agent-glyph';
import { extractUsedAgentsFromMessage } from './chat-agent-badges';

describe('extractUsedAgentsFromMessage slash commands', () => {
  it('resolves /plan to the Architect agent badge', () => {
    const badges = extractUsedAgentsFromMessage('/plan dark mode');
    expect(badges.length).toBe(1);
    const badge = badges[0];
    expect(badge?.id).toBe('architect');
    expect(badge?.label).toBe('Plan');
    expect(badge?.kind).toBe('agent');
    expect(badge?.glyph).toBe('architect');
    expect(badge?.via).toBe('/plan');
    expect(badge?.tone).toBe('accent');
    expect(typeof badge?.desc).toBe('string');
  });

  it('resolves multiple slash commands in order', () => {
    const badges = extractUsedAgentsFromMessage('Use /plan, then /build.');
    expect(badges.map((b) => b.id)).toEqual(['architect', 'build']);
    expect(badges.map((b) => b.via)).toEqual(['/plan', '/build']);
    expect(badges[0]?.kind).toBe('agent');
    expect(badges[1]?.glyph).toBe('build');
  });

  it('deduplicates repeated slash commands', () => {
    const badges = extractUsedAgentsFromMessage('/plan /plan');
    expect(badges.map((b) => b.id)).toEqual(['architect']);
  });

  it('ignores slash commands without an agent', () => {
    expect(extractUsedAgentsFromMessage('/copy')).toEqual([]);
    expect(extractUsedAgentsFromMessage('/unknown')).toEqual([]);
    expect(extractUsedAgentsFromMessage('/etc/hosts')).toEqual([]);
    expect(extractUsedAgentsFromMessage('/plan.md')).toEqual([]);
  });

  it('resolves no badge for the retired /visualize command', () => {
    expect(extractUsedAgentsFromMessage('/idea hi')[0]?.id).toBe('discuss');
    expect(extractUsedAgentsFromMessage('/discuss trade-offs')[0]?.id).toBe('discuss');
    expect(extractUsedAgentsFromMessage('/visualize x')).toEqual([]);
    expect(extractUsedAgentsFromMessage('@visualize x')).toEqual([]);
  });
});

describe('extractUsedAgentsFromMessage mentions', () => {
  it('maps all five Canvas subagents to crisp glyphs with robot fallback', () => {
    const cases: Readonly<Record<string, AgentGlyphName>> = {
      'canvas-planner': 'planner',
      'canvas-context': 'explore',
      'canvas-writer': 'canvas',
      'canvas-tasks': 'dispatch',
      'canvas-queue': 'dispatch',
    };
    for (const [handle, glyph] of Object.entries(cases)) {
      const badges = extractUsedAgentsFromMessage(`please @${handle} help`);
      expect(badges.length).toBe(1);
      expect(badges[0]?.id).toBe(handle);
      expect(badges[0]?.kind).toBe('subagent');
      expect(badges[0]?.glyph).toBe(glyph);
      expect(badges[0]?.fallbackIcon).toBe('i-mdi-robot-outline');
      expect(badges[0]?.via).toBe(`@${handle}`);
    }
  });

  it('keeps Canvas subagent role descriptions', () => {
    const badges = extractUsedAgentsFromMessage('@canvas-planner help');
    expect(badges[0]?.desc).toBe('Blueprint & Task Card planner');
    expect(extractUsedAgentsFromMessage('@canvas-tasks x')[0]?.desc).toBe(
      'Fabrik issue promoter & decision bridge',
    );
  });

  it('recognizes generic subagent handles via agentGlyphName', () => {
    const badges = extractUsedAgentsFromMessage('@explore the repo and @reviewer check it');
    expect(badges.map((b) => b.id)).toEqual(['explore', 'reviewer']);
    expect(badges[0]?.glyph).toBe('explore');
    expect(badges[1]?.glyph).toBe('reviewer');
    expect(badges[0]?.kind).toBe('subagent');
    expect(badges[0]?.fallbackIcon).toBe('i-mdi-robot-outline');
  });

  it('recognizes main agents and canvas aliases mentioned with @', () => {
    const architect = extractUsedAgentsFromMessage('cc @architect')[0];
    expect(architect?.id).toBe('architect');
    expect(architect?.kind).toBe('agent');
    expect(architect?.glyph).toBe('architect');
    expect(architect?.via).toBe('@architect');

    const alias = extractUsedAgentsFromMessage('cc @canvas-discuss')[0];
    expect(alias?.glyph).toBe('discuss');
    expect(alias?.via).toBe('@canvas-discuss');
  });

  it('ignores unknown handles and path-like tokens', () => {
    expect(extractUsedAgentsFromMessage('hi @nope')).toEqual([]);
    expect(extractUsedAgentsFromMessage('mail foo@bar')).toEqual([]);
    expect(extractUsedAgentsFromMessage('@plan.md')).toEqual([]);
  });

  it('deduplicates mentions case-insensitively', () => {
    const badges = extractUsedAgentsFromMessage('@Explore and @explore');
    expect(badges.map((b) => b.id)).toEqual(['explore']);
  });
});

describe('extractUsedAgentsFromMessage eventAgent', () => {
  it('adds the event agent when the text has none', () => {
    const badges = extractUsedAgentsFromMessage('hello', 'architect');
    expect(badges.map((b) => b.id)).toEqual(['architect']);
    expect(badges[0]?.via).toBe('event');
  });

  it('does not duplicate an agent already resolved by slash', () => {
    const badges = extractUsedAgentsFromMessage('/plan', 'architect');
    expect(badges.map((b) => b.id)).toEqual(['architect']);
    expect(badges[0]?.via).toBe('/plan');
  });

  it('mixes slash, mentions, and event in first-seen order', () => {
    const badges = extractUsedAgentsFromMessage('/plan with @canvas-planner', 'dispatch');
    expect(badges.map((b) => b.id)).toEqual(['architect', 'canvas-planner', 'dispatch']);
  });

  it('ignores empty and unknown event agents', () => {
    expect(extractUsedAgentsFromMessage('hi', '')).toEqual([]);
    expect(extractUsedAgentsFromMessage('hi', 'nope')).toEqual([]);
    expect(extractUsedAgentsFromMessage('', '')).toEqual([]);
  });
});
