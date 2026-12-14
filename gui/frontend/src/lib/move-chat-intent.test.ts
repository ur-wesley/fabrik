import { afterEach, describe, expect, it } from 'bun:test';
import {
  consumeMoveChatRequest,
  peekMoveChatRequest,
  requestMoveChatToProject,
  resetMoveChatIntentForTest,
} from './move-chat-intent';

afterEach(() => {
  resetMoveChatIntentForTest();
});

describe('move chat intent', () => {
  it('records a pending request until consumed', () => {
    expect(peekMoveChatRequest()).toBe(false);
    requestMoveChatToProject();
    expect(peekMoveChatRequest()).toBe(true);
    expect(consumeMoveChatRequest()).toBe(true);
    expect(peekMoveChatRequest()).toBe(false);
    expect(consumeMoveChatRequest()).toBe(false);
  });
});
