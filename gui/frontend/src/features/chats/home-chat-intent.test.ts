import { beforeEach, describe, expect, it } from 'bun:test';
import { onPaletteCommand, type PaletteCommand } from '../../lib/palette-events';
import {
  consumeNewHomeChatRequest,
  requestNewHomeChat,
  resetHomeChatIntentForTest,
  runHomeChatCreation,
  startNewHomeChat,
} from './home-chat-intent';

describe('home chat intent', () => {
  beforeEach(() => {
    resetHomeChatIntentForTest();
  });

  it('requests a Home chat once and dispatches the palette command', () => {
    const received: PaletteCommand[] = [];
    const off = onPaletteCommand((cmd) => received.push(cmd));
    try {
      requestNewHomeChat();
      expect(received).toEqual([{ type: 'chats-new-home-thread' }]);
      expect(consumeNewHomeChatRequest()).toBe(true);
      expect(consumeNewHomeChatRequest()).toBe(false);
    } finally {
      off();
    }
  });

  it('runs a Home chat creation only once while one is in flight', async () => {
    let runs = 0;
    const gate = Promise.withResolvers<void>();
    const first = runHomeChatCreation(async () => {
      runs += 1;
      await gate.promise;
    });
    await runHomeChatCreation(async () => {
      runs += 1;
    });
    gate.resolve();
    await first;
    expect(runs).toBe(1);
    await runHomeChatCreation(async () => {
      runs += 1;
    });
    expect(runs).toBe(2);
  });

  it('clears the in-flight flag when the creation fails', async () => {
    let failure: unknown = null;
    try {
      await runHomeChatCreation(async () => {
        throw new Error('boom');
      });
    } catch (error) {
      failure = error;
    }
    expect(failure).toBeInstanceOf(Error);
    let ran = false;
    await runHomeChatCreation(async () => {
      ran = true;
    });
    expect(ran).toBe(true);
  });

  it('startNewHomeChat clears a pending request before running the creation', async () => {
    requestNewHomeChat();
    let ran = false;
    await startNewHomeChat(async () => {
      ran = true;
    });
    expect(ran).toBe(true);
    expect(consumeNewHomeChatRequest()).toBe(false);
  });
});
