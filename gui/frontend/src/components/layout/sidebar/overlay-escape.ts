type CloseHandler = () => void;

const openOverlayStack: CloseHandler[] = [];

/**
 * Registers an Escape-key handler on a LIFO stack so only the topmost open
 * overlay closes on Escape (ignoring events when a modal dialog/menu/listbox is active).
 */
export function registerEscapeHandler(close: CloseHandler): () => void {
  openOverlayStack.push(close);
  const handleWindowKeyDown = (event: KeyboardEvent): void => {
    if (event.key !== 'Escape' || event.defaultPrevented) {
      return;
    }
    if (openOverlayStack[openOverlayStack.length - 1] !== close) {
      return;
    }
    // guard-allow no-role-widgets: selector string probes active listbox overlay, not a widget role
    if (document.querySelector('[role="dialog"], [role="listbox"], [role="menu"]') !== null) {
      return;
    }
    event.preventDefault();
    event.stopPropagation();
    close();
  };
  window.addEventListener('keydown', handleWindowKeyDown);
  return () => {
    window.removeEventListener('keydown', handleWindowKeyDown);
    const idx = openOverlayStack.lastIndexOf(close);
    if (idx >= 0) {
      openOverlayStack.splice(idx, 1);
    }
  };
}
