import { createMemo, type JSX } from 'solid-js';
import { toast } from 'solid-sonner';
import { readClipboardText, writeClipboardText } from '../../lib/clipboard';
import { trackSignals } from '../../lib/utils';
import {
  applyTextInsertion,
  editableActionState,
  type EditableActionState,
  type EditableTextElement,
} from '../../lib/editable-text-edit';
import { ContextMenuItem } from './context-menu';

export interface EditableTextMenuItemsProps {
  /** Resolves the field the menu edits. Read live on every action. */
  readonly target: () => EditableTextElement | null;
  /**
   * Bumped by the host whenever the menu opens so disabled states recompute
   * from the live field (selection/read-only/disabled can change any time).
   */
  readonly rev: number;
  /** Overrides the default `toast.error` clipboard-failure surface (tests). */
  readonly onClipboardError?: (message: string) => void;
}

const NO_ACTIONS: EditableActionState = {
  canCut: false,
  canCopy: false,
  canPaste: false,
  canSelectAll: false,
};

function describeFailure(action: 'cut' | 'copy' | 'paste', err: unknown): string {
  const detail = err instanceof Error && err.message !== '' ? `: ${err.message}` : '';
  return `Clipboard ${action} failed${detail}`;
}

/**
 * Cut/Copy/Paste/Select All items for an `Input`/`Textarea` host. The host
 * renders these inside its own `ContextMenuRoot` (whose trigger *is* the
 * field), so there are no wrapper layout changes and no id lookups.
 */
export function EditableTextMenuItems(props: EditableTextMenuItemsProps): JSX.Element {
  const state = createMemo((): EditableActionState => {
    trackSignals(props.rev);
    const target = props.target();
    if (target === null) {
      return NO_ACTIONS;
    }
    return editableActionState(target);
  });

  const reportError = (action: 'cut' | 'copy' | 'paste', err: unknown): void => {
    const message = describeFailure(action, err);
    if (props.onClipboardError !== undefined) {
      props.onClipboardError(message);
    } else {
      toast.error(message);
    }
  };

  const selectedText = (): string => {
    const target = props.target();
    if (target === null) {
      return '';
    }
    try {
      const { selectionStart, selectionEnd } = target;
      if (selectionStart === null || selectionEnd === null) {
        return '';
      }
      return target.value.slice(selectionStart, selectionEnd);
    } catch {
      return '';
    }
  };

  const handleCut = (): void => {
    const target = props.target();
    if (target === null || target.readOnly || target.disabled) {
      return;
    }
    const text = selectedText();
    if (text === '') {
      return;
    }
    // Snapshot the selection before the clipboard write: the write is async
    // and the selection may move while it is in flight (menu focus, user
    // input). Restoring the snapshot before deleting guarantees the cut
    // removes exactly the text that was copied.
    let start: number | null = null;
    let end: number | null = null;
    try {
      start = target.selectionStart;
      end = target.selectionEnd;
    } catch {
      start = null;
      end = null;
    }
    writeClipboardText(text).then(
      () => {
        try {
          if (start !== null && end !== null) {
            target.setSelectionRange(start, end);
          }
        } catch {
          /* non-text inputs reject selection access; delete the live range */
        }
        applyTextInsertion(target, '');
      },
      (err: unknown) => {
        reportError('cut', err);
      },
    );
  };

  const handleCopy = (): void => {
    const target = props.target();
    if (target === null || target.disabled) {
      return;
    }
    const text = selectedText();
    if (text === '') {
      return;
    }
    writeClipboardText(text).catch((err: unknown) => {
      reportError('copy', err);
    });
  };

  const handlePaste = (): void => {
    const target = props.target();
    if (target === null || target.readOnly || target.disabled) {
      return;
    }
    readClipboardText().then(
      (text) => {
        applyTextInsertion(target, text);
      },
      (err: unknown) => {
        reportError('paste', err);
      },
    );
  };

  const handleSelectAll = (): void => {
    const target = props.target();
    if (target === null || target.disabled) {
      return;
    }
    target.focus();
    try {
      target.setSelectionRange(0, target.value.length);
    } catch {
      target.select();
    }
  };

  return (
    <>
      <ContextMenuItem
        iconClass="i-mdi-content-cut"
        shortcut="Mod+X"
        disabled={!state().canCut}
        onSelect={handleCut}
      >
        Cut
      </ContextMenuItem>
      <ContextMenuItem
        iconClass="i-mdi-content-copy"
        shortcut="Mod+C"
        disabled={!state().canCopy}
        onSelect={handleCopy}
      >
        Copy
      </ContextMenuItem>
      <ContextMenuItem
        iconClass="i-mdi-content-paste"
        shortcut="Mod+V"
        disabled={!state().canPaste}
        onSelect={handlePaste}
      >
        Paste
      </ContextMenuItem>
      <ContextMenuItem disabled={!state().canSelectAll} onSelect={handleSelectAll}>
        Select all
      </ContextMenuItem>
    </>
  );
}
