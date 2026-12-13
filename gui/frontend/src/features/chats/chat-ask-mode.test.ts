import { describe, expect, it } from 'bun:test';
import { askBody, isAskDraft, toggleAskDraft } from './chat-ask-mode';
import { slashSubmitDecision } from './slash-commands';

describe('answer-only draft detection', () => {
  it('matches a leading /ask token only', () => {
    expect(isAskDraft('/ask would this work?')).toBe(true);
    expect(isAskDraft('  /ask would this work?')).toBe(true);
    expect(isAskDraft('/ASK would this work?')).toBe(true);
    expect(isAskDraft('/ask')).toBe(true);
    expect(isAskDraft('/asker would this work?')).toBe(false);
    expect(isAskDraft('explain /ask first')).toBe(false);
    expect(isAskDraft('@ask would this work?')).toBe(false);
    expect(isAskDraft('would this work?')).toBe(false);
  });

  it('reads the question after the token and nothing for a bare /ask', () => {
    expect(askBody('/ask would this work?')).toBe('would this work?');
    expect(askBody('/ask\n  would this work?')).toBe('would this work?');
    expect(askBody('/ask')).toBe('');
    expect(askBody('would this work?')).toBe('');
  });
});

describe('answer-only chip toggle', () => {
  it('prefixes and un-prefixes without losing the typed question', () => {
    expect(toggleAskDraft('would this work?')).toBe('/ask would this work?');
    expect(toggleAskDraft('/ask would this work?')).toBe('would this work?');
  });

  it('handles an empty draft and extra spacing', () => {
    expect(toggleAskDraft('')).toBe('/ask ');
    expect(toggleAskDraft('/ask ')).toBe('');
    expect(toggleAskDraft('  /ask   would this work?')).toBe('would this work?');
    expect(toggleAskDraft('  would this work?')).toBe('/ask would this work?');
  });
});

describe('/ask submit routing', () => {
  it('sends the literal /ask text on the normal path without switching agents', () => {
    expect(slashSubmitDecision('/ask would this work?')).toEqual({ kind: 'send' });
    expect(slashSubmitDecision('/ask')).toEqual({ kind: 'send' });
  });

  it('never turns a lookalike token into answer mode', () => {
    expect(slashSubmitDecision('/asker hello')).toEqual({ kind: 'send' });
    expect(isAskDraft('/asker hello')).toBe(false);
  });
});
