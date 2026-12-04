/**
 * Edit / rewind / retry / fork handlers a rendered chat message can offer. Threaded from the
 * chat pane to the message rows as one prop so both sides stay a single seam.
 */
import type { StreamMessageMenuItem } from './stream-message-context-menu';

export interface TurnActions {
  /** Rewrite an earlier user message and continue from the edit. */
  readonly onEdit: (messageId: string, text: string) => void;
  /** Roll the thread back to that message and put its text back in the composer. */
  readonly onRewind: (messageId: string, text: string) => void;
  /** Ask the turn that followed this message again. */
  readonly onRetry: (messageId: string) => void;
  /** Branch a new thread off this message. */
  readonly onFork: (messageId: string) => void;
}

/** The context-menu items a user message offers, after its copy item. */
export function userMessageMenuItems(
  actions: TurnActions | undefined,
  messageId: string,
  body: string,
  disabled: boolean,
): readonly StreamMessageMenuItem[] {
  if (actions === undefined || messageId === '') {
    return [];
  }
  return [
    {
      label: 'Edit message',
      iconClass: 'i-mdi-pencil-outline',
      disabled,
      onSelect: () => actions.onEdit(messageId, body),
    },
    {
      label: 'Rewind to here',
      iconClass: 'i-mdi-history',
      disabled,
      onSelect: () => actions.onRewind(messageId, body),
    },
    {
      label: 'Fork from here',
      iconClass: 'i-mdi-source-branch',
      disabled,
      onSelect: () => actions.onFork(messageId),
    },
  ];
}
