import { createEffect, createSignal, on, onCleanup, type Accessor } from 'solid-js';

export function useTerminalStrip(
  activeTabId: Accessor<string | null | undefined>,
  count: Accessor<number>,
) {
  const [narrow, setNarrow] = createSignal(false);
  let strip: HTMLDivElement | undefined;
  const revealActive = (): void => {
    if (!strip?.isConnected) return;
    strip
      .querySelector<HTMLElement>('[aria-selected="true"]')
      ?.scrollIntoView?.({ block: 'nearest', inline: 'nearest' });
  };
  createEffect(on([activeTabId, count], () => queueMicrotask(revealActive)));
  const observeStrip = (element: HTMLDivElement): void => {
    strip = element;
    if (typeof ResizeObserver !== 'function') return;
    const observer = new ResizeObserver(() => {
      const width = element.parentElement?.clientWidth ?? 0;
      setNarrow(width > 0 && width < 560);
      revealActive();
    });
    observer.observe(element);
    onCleanup(() => observer.disconnect());
  };
  return { narrow, observeStrip };
}
