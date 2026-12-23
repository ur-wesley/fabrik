import { createSignal } from 'solid-js';

/** True while the Ideas sheet is open and the rest of the shell must stay out of sight. */
const [ideasWritingSignal, setIdeasWritingSignal] = createSignal(false);

/** True while the Ideas map owns the keyboard (printable keys and `g …` sequences stay with it). */
const [ideasMapActiveSignal, setIdeasMapActiveSignal] = createSignal(false);

export function ideasWriting(): boolean {
  return ideasWritingSignal();
}

export function setIdeasWriting(value: boolean): void {
  setIdeasWritingSignal(value);
}

export function ideasMapActive(): boolean {
  return ideasMapActiveSignal();
}

export function setIdeasMapActive(value: boolean): void {
  setIdeasMapActiveSignal(value);
}
