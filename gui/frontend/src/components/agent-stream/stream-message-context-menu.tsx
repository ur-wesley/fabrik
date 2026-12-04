import { createSignal, For, Show, splitProps, type JSX } from 'solid-js';
import { toast } from 'solid-sonner';
import { writeClipboardText } from '../../lib/clipboard';
import {
  ContextMenuContent,
  ContextMenuItem,
  ContextMenuRoot,
  ContextMenuSeparator,
  ContextMenuTrigger,
} from '../ui/context-menu';

/** One message action appended to the copy item (edit, rewind, fork, ...). */
export interface StreamMessageMenuItem {
  readonly label: string;
  /** `@iconify/tailwind4` class, e.g. `i-mdi-history`. */
  readonly iconClass: string;
  readonly disabled?: boolean;
  readonly onSelect: () => void;
}

export interface StreamMessageContextMenuProps {
  readonly copyBody: string;
  readonly copyLabel?: string;
  readonly triggerClass?: string;
  /** Turn actions for this message, after the copy item. */
  readonly extraItems?: readonly StreamMessageMenuItem[];
  readonly children: JSX.Element;
}

function readNonEmptySelection(): string {
  return window.getSelection()?.toString().trim() ?? '';
}

function copyText(text: string, successMessage: string): void {
  if (text === '') {
    return;
  }
  void writeClipboardText(text)
    .then(() => toast.success(successMessage))
    .catch(() => toast.error('Copy failed'));
}

/** Right-click context menu for chat messages/responses: copies selection when non-empty, else full message/response. */
export function StreamMessageContextMenu(props: StreamMessageContextMenuProps): JSX.Element {
  const [local] = splitProps(props, [
    'copyBody',
    'copyLabel',
    'triggerClass',
    'extraItems',
    'children',
  ]);
  const [selectionText, setSelectionText] = createSignal('');

  return (
    <ContextMenuRoot>
      <ContextMenuTrigger
        as="div"
        class={local.triggerClass}
        onContextMenu={() => setSelectionText(readNonEmptySelection())}
      >
        {local.children}
      </ContextMenuTrigger>
      <ContextMenuContent>
        <Show
          when={selectionText() !== ''}
          fallback={
            <ContextMenuItem
              iconClass="i-mdi-content-copy"
              disabled={local.copyBody.trim() === ''}
              onSelect={() => copyText(local.copyBody, `${local.copyLabel ?? 'Message'} copied`)}
            >
              {`Copy ${local.copyLabel ?? 'Message'}`}
            </ContextMenuItem>
          }
        >
          <ContextMenuItem
            iconClass="i-mdi-content-copy"
            onSelect={() => copyText(selectionText(), 'Selection copied')}
          >
            Copy Selection
          </ContextMenuItem>
        </Show>
        <Show when={(local.extraItems?.length ?? 0) > 0}>
          <ContextMenuSeparator />
          <For each={local.extraItems ?? []}>
            {(item) => (
              <ContextMenuItem
                iconClass={item.iconClass}
                disabled={item.disabled === true}
                onSelect={item.onSelect}
              >
                {item.label}
              </ContextMenuItem>
            )}
          </For>
        </Show>
      </ContextMenuContent>
    </ContextMenuRoot>
  );
}
