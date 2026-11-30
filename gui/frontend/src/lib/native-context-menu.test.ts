import { describe, expect, test } from 'bun:test';
import { installNativeContextMenuSuppression } from './native-context-menu';

function fireContextMenu(target: EventTarget): MouseEvent {
  const event = new MouseEvent('contextmenu', {
    bubbles: true,
    cancelable: true,
    clientX: 12,
    clientY: 34,
  });
  target.dispatchEvent(event);
  return event;
}

describe('installNativeContextMenuSuppression', () => {
  test('preventDefaults native contextmenu events on the bubble phase', () => {
    const uninstall = installNativeContextMenuSuppression();
    const target = document.createElement('div');
    document.body.appendChild(target);
    try {
      const event = fireContextMenu(target);
      expect(event.defaultPrevented).toBe(true);
    } finally {
      target.remove();
      uninstall();
    }
  });

  test('cleanup unregisters the exact document listener that was installed', () => {
    // Behavioral note: @wailsio/runtime installs its own bubble-phase
    // contextmenu suppressor on import, so defaultPrevented stays true even
    // without our listener. Spy on add/removeEventListener to prove our own
    // listener (and only ours) is removed.
    const added: EventListener[] = [];
    const removed: EventListener[] = [];
    const doc = document as unknown as {
      addEventListener: typeof document.addEventListener;
      removeEventListener: typeof document.removeEventListener;
    };
    const originalAdd = doc.addEventListener;
    const originalRemove = doc.removeEventListener;
    doc.addEventListener = (
      type: string,
      listener: EventListenerOrEventListenerObject | null,
      options?: AddEventListenerOptions | boolean,
    ) => {
      if (type === 'contextmenu' && typeof listener === 'function') {
        added.push(listener);
        return originalAdd.call(document, type, listener, options);
      }
      if (listener === null) {
        return;
      }
      return originalAdd.call(document, type, listener, options);
    };
    doc.removeEventListener = (
      type: string,
      listener: EventListenerOrEventListenerObject | null,
      options?: EventListenerOptions | boolean,
    ) => {
      if (type === 'contextmenu' && typeof listener === 'function') {
        removed.push(listener);
        return originalRemove.call(document, type, listener, options);
      }
      if (listener === null) {
        return;
      }
      return originalRemove.call(document, type, listener, options);
    };
    try {
      const uninstall = installNativeContextMenuSuppression();
      expect(added).toHaveLength(1);
      uninstall();
      expect(removed).toEqual(added);
      expect(() => uninstall()).not.toThrow();
    } finally {
      doc.addEventListener = originalAdd;
      doc.removeEventListener = originalRemove;
    }
  });

  test('does not stopPropagation so app listeners still observe the event', () => {
    const uninstall = installNativeContextMenuSuppression();
    let observed = 0;
    const onBubble = (): void => {
      observed += 1;
    };
    document.addEventListener('contextmenu', onBubble);
    const target = document.createElement('div');
    document.body.appendChild(target);
    try {
      const event = fireContextMenu(target);
      expect(event.defaultPrevented).toBe(true);
      expect(observed).toBe(1);
    } finally {
      target.remove();
      document.removeEventListener('contextmenu', onBubble);
      uninstall();
    }
  });

  test('delegated handling and document bubble suppression both run on the same event', () => {
    // Mirrors production: Solid/Kobalte register their delegated
    // `contextmenu` handling on the document while triggers render, and the
    // global suppressor installs later on the same document in the bubble
    // phase. Neither stops propagation, so a handled event reaches both:
    // custom handling observes the event and the extra `preventDefault()` is
    // a harmless no-op that keeps the native menu suppressed. (The
    // context-menu opening suite remains the primary integration proof that
    // preventDefault-only suppression never blocks custom opening.)
    let delegatedObserved: Event | null = null;
    const delegated = (event: Event): void => {
      delegatedObserved = event;
    };
    document.addEventListener('contextmenu', delegated);
    const uninstall = installNativeContextMenuSuppression();
    const trigger = document.createElement('div');
    document.body.appendChild(trigger);
    try {
      const event = fireContextMenu(trigger);
      expect(event.defaultPrevented).toBe(true);
      expect(delegatedObserved === event).toBe(true);
    } finally {
      trigger.remove();
      uninstall();
      document.removeEventListener('contextmenu', delegated);
    }
  });
});
