import { describe, expect, it } from 'bun:test';
import type { CanvasPatchEvent } from '../../types/canvas';
import {
  chatActivityFor,
  emptyChatActivityState,
  reduceChatDone,
  reduceChatError,
  reduceChatPatch,
  reduceMarkWorking,
} from './chat-activity';

const SID = 'cas-1';

describe('chat activity reducer', () => {
  it('marks working and clears error on start', () => {
    let s = reduceChatError(emptyChatActivityState(), SID, 'boom');
    s = reduceMarkWorking(s, SID, true);
    expect(chatActivityFor(s, SID)).toBe('working');
    expect(s.sessions[SID]?.error).toBeNull();
  });

  it('input wins over working', () => {
    let s = reduceMarkWorking(emptyChatActivityState(), SID, true);
    const ev: CanvasPatchEvent = {
      kind: 'question',
      status: 'pending',
      task_id: 'q1',
      question: { id: 'q1', title: 'Pick', fields: [] },
    };
    s = reduceChatPatch(s, SID, ev);
    expect(chatActivityFor(s, SID)).toBe('input');
  });

  it('clears prompt on replied', () => {
    const pending: CanvasPatchEvent = {
      kind: 'permission',
      status: 'pending',
      task_id: 'p1',
      permission: { id: 'p1', action: 'run' },
    };
    let s = reduceChatPatch(emptyChatActivityState(), SID, pending);
    expect(chatActivityFor(s, SID)).toBe('input');
    const replied: CanvasPatchEvent = {
      kind: 'permission',
      status: 'replied',
      task_id: 'p1',
    };
    s = reduceChatPatch(s, SID, replied);
    expect(chatActivityFor(s, SID)).toBe('idle');
  });

  it('done clears working and drops idle session', () => {
    let s = reduceMarkWorking(emptyChatActivityState(), SID, true);
    s = reduceChatDone(s, SID);
    expect(chatActivityFor(s, SID)).toBe('idle');
    expect(s.sessions[SID]).toBeUndefined();
  });

  it('done keeps input pending when prompts remain', () => {
    const pending: CanvasPatchEvent = {
      kind: 'question',
      status: 'pending',
      task_id: 'q1',
      question: { id: 'q1', title: 'x', fields: [] },
    };
    let s = reduceChatPatch(reduceMarkWorking(emptyChatActivityState(), SID, true), SID, pending);
    s = reduceChatDone(s, SID);
    expect(chatActivityFor(s, SID)).toBe('input');
    expect(s.sessions[SID]?.working).toBe(false);
  });

  it('error clears working and prompts', () => {
    const pending: CanvasPatchEvent = {
      kind: 'question',
      status: 'pending',
      task_id: 'q1',
      question: { id: 'q1', title: 'x', fields: [] },
    };
    let s = reduceChatPatch(reduceMarkWorking(emptyChatActivityState(), SID, true), SID, pending);
    s = reduceChatError(s, SID, 'stream died');
    expect(chatActivityFor(s, SID)).toBe('failed');
    expect(s.sessions[SID]?.working).toBe(false);
    expect(s.sessions[SID]?.pendingPromptIds).toEqual([]);
  });
});
