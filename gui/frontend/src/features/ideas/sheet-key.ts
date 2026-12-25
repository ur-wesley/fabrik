const EDITABLE_SELECTOR =
  'input, textarea, select, [contenteditable=""], [contenteditable="true"], [contenteditable="plaintext-only"]';

const OVERLAY_SELECTOR =
  '[role=menu], [role=dialog], [role=listbox], [role=combobox], [role=tooltip], [aria-modal="true"]';

const ACTIVATION_SELECTOR = 'button, [role=button], summary, [role=menuitem]';

export interface SheetKeyEvent {
  readonly key: string;
  readonly ctrlKey: boolean;
  readonly metaKey: boolean;
  readonly altKey: boolean;
  readonly isComposing: boolean;
  readonly repeat: boolean;
}

function closestMatch(element: Element | null, selector: string): boolean {
  return element !== null && element.closest(selector) !== null;
}

/**
 * The character a new sheet should start with, or null when the key belongs to the focused
 * control. Menus, dialogs, popovers and editable fields keep their keys; Space and Enter on a
 * button activate the button.
 */
export function sheetKeyFor(event: SheetKeyEvent, focus: Element | null): string | null {
  if (event.isComposing || event.repeat || event.ctrlKey || event.metaKey || event.altKey) {
    return null;
  }
  if (event.key.length !== 1) {
    return null;
  }
  if (closestMatch(focus, EDITABLE_SELECTOR) || closestMatch(focus, OVERLAY_SELECTOR)) {
    return null;
  }
  if (event.key === ' ' && closestMatch(focus, ACTIVATION_SELECTOR)) {
    return null;
  }
  return event.key;
}

/** Mod+Enter goes back to the last sheet, unless a field, menu or dialog owns the key. */
export function isContinueKey(
  event: Pick<KeyboardEvent, 'key' | 'ctrlKey' | 'metaKey' | 'altKey' | 'shiftKey' | 'repeat'>,
  focus: Element | null,
): boolean {
  return (
    event.key === 'Enter' &&
    (event.ctrlKey || event.metaKey) &&
    !event.altKey &&
    !event.shiftKey &&
    !event.repeat &&
    !closestMatch(focus, EDITABLE_SELECTOR) &&
    !closestMatch(focus, OVERLAY_SELECTOR)
  );
}
