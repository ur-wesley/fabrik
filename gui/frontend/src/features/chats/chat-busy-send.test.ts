import { describe, expect, it } from 'bun:test';
import { isTurnInFlightMessage } from './chat-busy-send';

describe('isTurnInFlightMessage', () => {
  it('matches the new typed [turn_in_flight] prefix', () => {
    expect(isTurnInFlightMessage('[turn_in_flight] fabrik: session already has an active turn')).toBe(
      true,
    );
    expect(
      isTurnInFlightMessage(
        '[turn_in_flight] fabrik: session already has an active turn: session "cas-1"',
      ),
    ).toBe(true);
  });

  it('still matches the legacy message without the prefix', () => {
    expect(isTurnInFlightMessage('fabrik: session already has an active turn')).toBe(true);
    expect(
      isTurnInFlightMessage('fabrik: session already has an active turn: session "cas-1"'),
    ).toBe(true);
  });

  it('rejects unrelated errors', () => {
    expect(isTurnInFlightMessage('backend exploded')).toBe(false);
    expect(isTurnInFlightMessage('')).toBe(false);
  });
});
