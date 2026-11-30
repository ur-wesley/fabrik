export type EditableTextElement = HTMLInputElement | HTMLTextAreaElement;

export interface EditableActionState {
  readonly canCut: boolean;
  readonly canCopy: boolean;
  readonly canPaste: boolean;
  readonly canSelectAll: boolean;
}

const SELECTION_TEXT_INPUT_TYPES: ReadonlySet<string> = new Set([
  'text',
  'search',
  'url',
  'tel',
  'password',
]);

/**
 * Whether an `<input>` `type` exposes a usable text-selection API (HTML
 * spec). `undefined` — the default, which behaves as `text` — qualifies;
 * pickers and other non-text types reject selection access or lack the API
 * entirely. This is the single allowlist shared by the `Input` menu gate
 * and {@link canUseSelectionApi} below.
 */
export function isSelectionTextInputType(type: string | undefined): boolean {
  return type === undefined || SELECTION_TEXT_INPUT_TYPES.has(type);
}

/**
 * Whether the element exposes a usable text-selection API (`setRangeText`,
 * `selectionStart`/`selectionEnd`). Only plaintext selection input types
 * (per the HTML spec: text/search/url/tel/password) and `textarea` qualify;
 * pickers and other non-text inputs throw on selection access or lack the
 * API entirely. The runtime probe guards engines beyond the allowlist.
 */
export function canUseSelectionApi(element: EditableTextElement): boolean {
  if (element instanceof HTMLTextAreaElement) {
    return typeof element.setRangeText === 'function';
  }
  if (!isSelectionTextInputType(element.type)) {
    return false;
  }
  try {
    // Probe selection access: non-text input types throw InvalidStateError.
    return element.selectionStart !== undefined && typeof element.setRangeText === 'function';
  } catch {
    return false;
  }
}

function hasSelection(element: EditableTextElement): boolean {
  try {
    const { selectionStart, selectionEnd } = element;
    return selectionStart !== null && selectionEnd !== null && selectionStart !== selectionEnd;
  } catch {
    return false;
  }
}

/**
 * Cut/Copy/Paste/Select All availability for an editable field. Read-only
 * and disabled fields keep copy/select-all (and nothing else) available;
 * cut/copy additionally need a non-collapsed selection.
 */
export function editableActionState(element: EditableTextElement): EditableActionState {
  if (element.disabled) {
    return { canCut: false, canCopy: false, canPaste: false, canSelectAll: false };
  }
  const selectable = hasSelection(element);
  if (element.readOnly) {
    return { canCut: false, canCopy: selectable, canPaste: false, canSelectAll: true };
  }
  return { canCut: selectable, canCopy: selectable, canPaste: true, canSelectAll: true };
}

/**
 * Replaces the current selection (or inserts at the caret), keeps focus on
 * the field, restores the caret after the inserted text, and emits a
 * bubbling `input` event so controlled Solid state stays in sync. Prefers
 * `setRangeText` (preserves undo history); falls back to a manual splice
 * where the API is unavailable.
 */
export function applyTextInsertion(element: EditableTextElement, text: string): void {
  const start = safeSelectionStart(element);
  const end = safeSelectionEnd(element);
  try {
    if (start === null || end === null) {
      element.setRangeText(text);
    } else {
      element.setRangeText(text, start, end, 'end');
    }
  } catch {
    const fallbackStart = start ?? element.value.length;
    const fallbackEnd = end ?? element.value.length;
    const next = `${element.value.slice(0, fallbackStart)}${text}${element.value.slice(fallbackEnd)}`;
    element.value = next;
    try {
      element.setSelectionRange(fallbackStart + text.length, fallbackStart + text.length);
    } catch {
      /* non-text input types reject selection access */
    }
  }
  element.focus();
  element.dispatchEvent(new InputEvent('input', { bubbles: true, data: text }));
}

function safeSelectionStart(element: EditableTextElement): number | null {
  try {
    return element.selectionStart;
  } catch {
    return null;
  }
}

function safeSelectionEnd(element: EditableTextElement): number | null {
  try {
    return element.selectionEnd;
  } catch {
    return null;
  }
}
