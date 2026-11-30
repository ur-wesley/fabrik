import { beforeEach, describe, expect, test } from 'bun:test';
import {
  CALM_SOUND_PRESETS,
  clampVolume,
  isCalmSoundId,
  playCalmSound,
  resetSoundCooldowns,
  type SynthAudioContext,
  type SynthAudioNode,
  type SynthAudioParam,
  type SynthBiquadFilterNode,
  type SynthGainNode,
  type SynthOscillatorNode,
} from './calm-sounds';

function createMockParam(): SynthAudioParam & { readonly calls: string[] } {
  const calls: string[] = [];
  return {
    calls,
    setValueAtTime(value: number, startTime: number) {
      calls.push(`set:${value}@${startTime}`);
    },
    linearRampToValueAtTime(value: number, endTime: number) {
      calls.push(`lin:${value}@${endTime}`);
    },
    exponentialRampToValueAtTime(value: number, endTime: number) {
      calls.push(`exp:${value}@${endTime}`);
    },
  };
}

function createMockAudioContext(): {
  readonly ctx: SynthAudioContext;
  readonly oscillators: SynthOscillatorNode[];
  readonly gains: SynthGainNode[];
  resumed: boolean;
} {
  const oscillators: SynthOscillatorNode[] = [];
  const gains: SynthGainNode[] = [];
  const stateObj = {
    resumed: false,
  };
  const destination: SynthAudioNode = {
    connect() {
      return destination;
    },
  };
  const ctx: SynthAudioContext = {
    currentTime: 10,
    state: 'suspended',
    destination,
    async resume() {
      stateObj.resumed = true;
    },
    createGain() {
      const node: SynthGainNode = {
        gain: createMockParam(),
        connect() {
          return node;
        },
      };
      gains.push(node);
      return node;
    },
    createOscillator() {
      const node: SynthOscillatorNode = {
        type: 'sine',
        frequency: createMockParam(),
        connect() {
          return node;
        },
        start() {},
        stop() {},
      };
      oscillators.push(node);
      return node;
    },
    createBiquadFilter() {
      const node: SynthBiquadFilterNode = {
        type: 'lowpass',
        frequency: createMockParam(),
        connect() {
          return node;
        },
      };
      return node;
    },
  };

  return {
    ctx,
    oscillators,
    gains,
    get resumed() {
      return stateObj.resumed;
    },
  };
}

describe('calm-sounds', () => {
  beforeEach(() => {
    resetSoundCooldowns();
  });

  test('validates sound ids and clamps volumes', () => {
    expect(isCalmSoundId('soft-chime')).toBe(true);
    expect(isCalmSoundId('gentle-bell')).toBe(true);
    expect(isCalmSoundId('unknown-beep')).toBe(false);
    expect(clampVolume(-0.5)).toBe(0);
    expect(clampVolume(2.5)).toBe(1);
    expect(clampVolume(Number.NaN)).toBe(0.45);
  });

  test('returns false for silent preset or zero volume', () => {
    const mock = createMockAudioContext();
    expect(playCalmSound('none', 0.5, { createContext: () => mock.ctx })).toBe(false);
    expect(playCalmSound('soft-chime', 0, { createContext: () => mock.ctx })).toBe(false);
    expect(mock.oscillators.length).toBe(0);
  });

  test('schedules every non-silent preset and caps master gain gently', () => {
    for (const preset of CALM_SOUND_PRESETS) {
      if (preset.id === 'none') {
        continue;
      }
      const mock = createMockAudioContext();
      const played = playCalmSound(preset.id, 1, { createContext: () => mock.ctx });
      expect(played).toBe(true);
      expect(mock.resumed).toBe(true);
      expect(mock.oscillators.length).toBeGreaterThan(0);
      const masterGain = mock.gains[0]?.gain as SynthAudioParam & { readonly calls: string[] };
      expect(masterGain.calls[0]).toBe('set:0.28@10');
    }
  });

  test('rate-limits rapid duplicate calls by cooldownKey', () => {
    let now = 1000;
    const mock = createMockAudioContext();
    expect(
      playCalmSound('soft-chime', 0.5, {
        cooldownKey: 'chatReady',
        cooldownMs: 600,
        now: () => now,
        createContext: () => mock.ctx,
      }),
    ).toBe(true);

    now += 200;
    expect(
      playCalmSound('soft-chime', 0.5, {
        cooldownKey: 'chatReady',
        cooldownMs: 600,
        now: () => now,
        createContext: () => mock.ctx,
      }),
    ).toBe(false);

    now += 500;
    expect(
      playCalmSound('soft-chime', 0.5, {
        cooldownKey: 'chatReady',
        cooldownMs: 600,
        now: () => now,
        createContext: () => mock.ctx,
      }),
    ).toBe(true);
  });
});
