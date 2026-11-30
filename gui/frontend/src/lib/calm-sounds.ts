/**
 * Zero-asset Web Audio API synthesizer for calm, non-startling desktop alerts.
 *
 * Every preset applies a smooth attack ramp, soft low-pass or pure harmonic
 * voicings, and a conservative master gain ceiling so alerts stay pleasant
 * even at 100% volume.
 */

export type CalmSoundId =
  | 'none'
  | 'soft-chime'
  | 'gentle-bell'
  | 'warm-marimba'
  | 'dewdrop'
  | 'singing-bowl'
  | 'whisper-chord';

export interface CalmSoundPreset {
  readonly id: CalmSoundId;
  readonly label: string;
  readonly description: string;
}

export const CALM_SOUND_PRESETS: readonly CalmSoundPreset[] = [
  { id: 'soft-chime', label: 'Soft Chime', description: 'Warm two-note major fifth rise' },
  { id: 'gentle-bell', label: 'Gentle Bell', description: 'Soft harmonic bell for input prompts' },
  { id: 'warm-marimba', label: 'Warm Marimba', description: 'Mellow wooden two-tone pulse' },
  { id: 'dewdrop', label: 'Dewdrop', description: 'Delicate falling water-drop sine' },
  { id: 'singing-bowl', label: 'Singing Bowl', description: 'Deep resonant overtone fade' },
  { id: 'whisper-chord', label: 'Whisper Chord', description: 'Soft ambient triad swell' },
  { id: 'none', label: 'Silent', description: 'No sound for this event' },
] as const;

const PRESET_SET: ReadonlySet<string> = new Set(CALM_SOUND_PRESETS.map((p) => p.id));

const MAX_PEAK_GAIN = 0.28;
const DEFAULT_VOLUME = 0.45;
const DEFAULT_COOLDOWN_MS = 650;

export interface SynthAudioParam {
  setValueAtTime(value: number, startTime: number): unknown;
  linearRampToValueAtTime(value: number, endTime: number): unknown;
  exponentialRampToValueAtTime(value: number, endTime: number): unknown;
}

export interface SynthAudioNode {
  connect(destination: SynthAudioNode): unknown;
}

export interface SynthGainNode extends SynthAudioNode {
  readonly gain: SynthAudioParam;
}

export interface SynthOscillatorNode extends SynthAudioNode {
  type: OscillatorType;
  readonly frequency: SynthAudioParam;
  start(when?: number): void;
  stop(when?: number): void;
}

export interface SynthBiquadFilterNode extends SynthAudioNode {
  type: BiquadFilterType;
  readonly frequency: SynthAudioParam;
}

export interface SynthAudioContext {
  readonly currentTime: number;
  readonly state: AudioContextState;
  readonly destination: SynthAudioNode;
  resume(): Promise<void>;
  createGain(): SynthGainNode;
  createOscillator(): SynthOscillatorNode;
  createBiquadFilter(): SynthBiquadFilterNode;
}

export interface PlayCalmSoundOptions {
  readonly cooldownKey?: string;
  readonly cooldownMs?: number;
  readonly now?: () => number;
  readonly createContext?: () => SynthAudioContext | null;
}

let sharedContext: SynthAudioContext | null = null;
const lastPlayedByKey = new Map<string, number>();

export function isCalmSoundId(value: unknown): value is CalmSoundId {
  return typeof value === 'string' && PRESET_SET.has(value);
}

export function clampVolume(value: number): number {
  if (!Number.isFinite(value)) {
    return DEFAULT_VOLUME;
  }
  return Math.min(1, Math.max(0, value));
}

export function resetSoundCooldowns(): void {
  lastPlayedByKey.clear();
}

function hasWebkitAudioContext(w: unknown): w is { readonly webkitAudioContext?: unknown } {
  return typeof w === 'object' && w !== null && 'webkitAudioContext' in w;
}

function isAudioContextCtor(value: unknown): value is new () => SynthAudioContext {
  return typeof value === 'function';
}

function defaultCreateContext(): SynthAudioContext | null {
  if (typeof window === 'undefined') {
    return null;
  }
  if (sharedContext !== null && sharedContext.state !== 'closed') {
    return sharedContext;
  }
  let ctor: unknown = undefined;
  const winUnknown: unknown = window;
  if (typeof window.AudioContext === 'function') {
    ctor = window.AudioContext;
  } else if (hasWebkitAudioContext(winUnknown)) {
    ctor = winUnknown.webkitAudioContext;
  }
  if (!isAudioContextCtor(ctor)) {
    return null;
  }
  try {
    sharedContext = new ctor();
    return sharedContext;
  } catch {
    return null;
  }
}

function scheduleTone(
  ctx: SynthAudioContext,
  destination: SynthAudioNode,
  opts: {
    readonly type: OscillatorType;
    readonly freqStart: number;
    readonly freqEnd?: number;
    readonly startOffset: number;
    readonly attack: number;
    readonly duration: number;
    readonly peak: number;
    readonly lowpassHz?: number;
  },
): void {
  const start = ctx.currentTime + opts.startOffset;
  const end = start + opts.duration;
  const osc = ctx.createOscillator();
  const env = ctx.createGain();

  osc.type = opts.type;
  osc.frequency.setValueAtTime(opts.freqStart, start);
  if (opts.freqEnd !== undefined && opts.freqEnd !== opts.freqStart) {
    osc.frequency.exponentialRampToValueAtTime(opts.freqEnd, end);
  }

  env.gain.setValueAtTime(0.0001, start);
  env.gain.linearRampToValueAtTime(Math.max(0.0002, opts.peak), start + opts.attack);
  env.gain.exponentialRampToValueAtTime(0.0001, end);

  if (opts.lowpassHz !== undefined) {
    const filter = ctx.createBiquadFilter();
    filter.type = 'lowpass';
    filter.frequency.setValueAtTime(opts.lowpassHz, start);
    osc.connect(filter);
    filter.connect(env);
  } else {
    osc.connect(env);
  }

  env.connect(destination);
  osc.start(start);
  osc.stop(end + 0.02);
}

function renderPreset(ctx: SynthAudioContext, id: CalmSoundId, master: SynthGainNode): void {
  switch (id) {
    case 'soft-chime':
      scheduleTone(ctx, master, {
        type: 'sine',
        freqStart: 523.25,
        startOffset: 0,
        attack: 0.016,
        duration: 0.34,
        peak: 0.65,
      });
      scheduleTone(ctx, master, {
        type: 'triangle',
        freqStart: 783.99,
        startOffset: 0.11,
        attack: 0.018,
        duration: 0.44,
        peak: 0.45,
        lowpassHz: 1800,
      });
      return;

    case 'gentle-bell':
      scheduleTone(ctx, master, {
        type: 'sine',
        freqStart: 698.46,
        startOffset: 0,
        attack: 0.014,
        duration: 0.48,
        peak: 0.65,
      });
      scheduleTone(ctx, master, {
        type: 'sine',
        freqStart: 1046.5,
        startOffset: 0.01,
        attack: 0.018,
        duration: 0.36,
        peak: 0.25,
      });
      scheduleTone(ctx, master, {
        type: 'sine',
        freqStart: 880,
        startOffset: 0.16,
        attack: 0.016,
        duration: 0.45,
        peak: 0.5,
      });
      return;

    case 'warm-marimba':
      scheduleTone(ctx, master, {
        type: 'triangle',
        freqStart: 293.66,
        startOffset: 0,
        attack: 0.01,
        duration: 0.28,
        peak: 0.75,
        lowpassHz: 1100,
      });
      scheduleTone(ctx, master, {
        type: 'triangle',
        freqStart: 440,
        startOffset: 0.1,
        attack: 0.01,
        duration: 0.34,
        peak: 0.65,
        lowpassHz: 1300,
      });
      return;

    case 'dewdrop':
      scheduleTone(ctx, master, {
        type: 'sine',
        freqStart: 987.77,
        freqEnd: 659.25,
        startOffset: 0,
        attack: 0.012,
        duration: 0.3,
        peak: 0.6,
        lowpassHz: 1600,
      });
      return;

    case 'singing-bowl':
      scheduleTone(ctx, master, {
        type: 'sine',
        freqStart: 261.63,
        startOffset: 0,
        attack: 0.035,
        duration: 0.85,
        peak: 0.7,
      });
      scheduleTone(ctx, master, {
        type: 'sine',
        freqStart: 721.05,
        startOffset: 0.02,
        attack: 0.045,
        duration: 0.62,
        peak: 0.18,
      });
      return;

    case 'whisper-chord':
      for (const [idx, freq] of [261.63, 329.63, 493.88].entries()) {
        scheduleTone(ctx, master, {
          type: 'sine',
          freqStart: freq,
          startOffset: idx * 0.04,
          attack: 0.045,
          duration: 0.68,
          peak: 0.35,
          lowpassHz: 1500,
        });
      }
      return;

    case 'none':
      return;
  }
}

/**
 * Plays a calm synthesized sound preset. Returns `true` when audio was
 * scheduled, `false` when silenced by preset/volume, cooldown, or missing audio.
 */
export function playCalmSound(
  id: CalmSoundId,
  volume = DEFAULT_VOLUME,
  options: PlayCalmSoundOptions = {},
): boolean {
  if (id === 'none') {
    return false;
  }
  const scaled = clampVolume(volume);
  if (scaled <= 0.001) {
    return false;
  }

  const cooldownKey = options.cooldownKey;
  if (cooldownKey !== undefined && cooldownKey !== '') {
    const nowFn = options.now ?? (() => Date.now());
    const now = nowFn();
    const cooldown = options.cooldownMs ?? DEFAULT_COOLDOWN_MS;
    const prev = lastPlayedByKey.get(cooldownKey);
    if (prev !== undefined && now - prev < cooldown) {
      return false;
    }
    lastPlayedByKey.set(cooldownKey, now);
  }

  const createCtx = options.createContext ?? defaultCreateContext;
  const ctx = createCtx();
  if (ctx === null) {
    return false;
  }

  if (ctx.state === 'suspended') {
    void ctx.resume().catch(() => {
      /* autoplay policy may defer until gesture */
    });
  }

  const master = ctx.createGain();
  master.gain.setValueAtTime(scaled * MAX_PEAK_GAIN, ctx.currentTime);
  master.connect(ctx.destination);

  renderPreset(ctx, id, master);
  return true;
}
