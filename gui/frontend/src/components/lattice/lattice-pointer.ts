import { stringArraysEqual } from '../../lib/record-utils';

export { stringArraysEqual };

export function attachWindowPointerSession(
  onMove: (event: PointerEvent) => void,
  onEnd: () => void,
): () => void {
  const finish = (): void => {
    onEnd();
  };
  window.addEventListener('pointermove', onMove);
  window.addEventListener('pointerup', finish);
  window.addEventListener('pointercancel', finish);
  window.addEventListener('blur', finish);
  return () => {
    window.removeEventListener('pointermove', onMove);
    window.removeEventListener('pointerup', finish);
    window.removeEventListener('pointercancel', finish);
    window.removeEventListener('blur', finish);
  };
}
