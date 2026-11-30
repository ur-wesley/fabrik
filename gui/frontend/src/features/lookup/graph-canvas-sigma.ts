import type SigmaRenderer from 'sigma';
import type { LayoutRequest, LayoutResponse } from './graph-layout.worker';

function postLayoutJob(target: Worker, payload: LayoutRequest): void {
  target.postMessage(payload, { transfer: [] });
}

export function startLayoutRefineWorker(options: {
  readonly request: LayoutRequest;
  readonly onPositions: (positions: LayoutResponse['positions']) => void;
  readonly onError: () => void;
}): Worker {
  const worker = new Worker(new URL('./graph-layout.worker.ts', import.meta.url), {
    type: 'module',
  });
  worker.addEventListener('message', (ev: MessageEvent<LayoutResponse>) => {
    options.onPositions(ev.data.positions);
  });
  worker.addEventListener('error', () => {
    options.onError();
  });
  postLayoutJob(worker, options.request);
  return worker;
}

export function observeSigmaContainerResize(
  el: HTMLElement,
  getSigma: () => SigmaRenderer | null,
): ResizeObserver | undefined {
  if (typeof ResizeObserver !== 'function') {
    return undefined;
  }
  let lastW = Math.round(el.clientWidth);
  let lastH = Math.round(el.clientHeight);
  const ro = new ResizeObserver((entries) => {
    const entry = entries[0];
    const sigma = getSigma();
    if (entry === undefined || sigma === null) {
      return;
    }
    const w = Math.round(entry.contentRect.width);
    const h = Math.round(entry.contentRect.height);
    if (w > 0 && h > 0 && (w !== lastW || h !== lastH || lastW <= 1 || lastH <= 1)) {
      const recoveredFromHidden = lastW <= 1 || lastH <= 1;
      lastW = w;
      lastH = h;
      sigma.resize();
      if (recoveredFromHidden) {
        sigma.refresh();
        void sigma.getCamera().reset({ duration: 0 });
      } else {
        sigma.refresh({ skipIndexation: true });
      }
    } else if (w === 0 || h === 0) {
      lastW = w;
      lastH = h;
    }
  });
  ro.observe(el);
  return ro;
}
