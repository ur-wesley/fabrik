import type { CanvasChatAgentId, ThinkingLevel } from '../types/canvas';

export type PaletteCommand =
  | { readonly type: 'chats-new-thread' }
  | { readonly type: 'chats-new-home-thread' }
  | { readonly type: 'chats-toggle-threads' }
  | { readonly type: 'chats-toggle-context' }
  | { readonly type: 'chats-move-to-project' }
  | { readonly type: 'chats-switch-model'; readonly model: string }
  | { readonly type: 'chats-switch-agent'; readonly agent: CanvasChatAgentId }
  | { readonly type: 'chats-switch-thinking'; readonly thinking: ThinkingLevel }
  | { readonly type: 'graph-fit' }
  | { readonly type: 'graph-toggle-minimap' }
  | { readonly type: 'graph-open-board-chat' }
  | { readonly type: 'graph-new-node'; readonly kind: 'root' | 'idea' | 'feature' | 'constraint' }
  | { readonly type: 'graph-select-branch'; readonly branchId: string }
  | { readonly type: 'graph-select-board'; readonly boardId: string }
  | { readonly type: 'notifications-toggle' }
  | { readonly type: 'notifications-mark-all-read' };

const PALETTE_COMMAND_EVENT = 'fabrik:palette-command';

function isPaletteCommand(value: unknown): value is PaletteCommand {
  return (
    value !== null && typeof value === 'object' && 'type' in value && typeof value.type === 'string'
  );
}

export function dispatchPaletteCommand(command: PaletteCommand): void {
  window.dispatchEvent(new CustomEvent<PaletteCommand>(PALETTE_COMMAND_EVENT, { detail: command }));
}

export function onPaletteCommand(handler: (command: PaletteCommand) => void): () => void {
  const listener = (event: Event): void => {
    if (event instanceof CustomEvent && isPaletteCommand(event.detail)) {
      handler(event.detail);
    }
  };
  window.addEventListener(PALETTE_COMMAND_EVENT, listener);
  return () => {
    window.removeEventListener(PALETTE_COMMAND_EVENT, listener);
  };
}
