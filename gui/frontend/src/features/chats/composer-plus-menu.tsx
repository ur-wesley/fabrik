import { createSignal, type JSX } from 'solid-js';
import { FastTip } from '../../components/ui/action-tooltip';
import { Button } from '../../components/ui/button';
import {
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuRoot,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from '../../components/ui/dropdown-menu';

export interface ComposerPlusMenuProps {
  readonly disabled?: boolean;
  readonly discussDisabled?: boolean;
  readonly onAttach: () => void;
  readonly onCommands: () => void;
  readonly onMention: () => void;
  readonly onSpinDiscuss: () => void;
  readonly onCloseFocusInput?: () => void;
}

export function ComposerPlusMenu(props: ComposerPlusMenuProps): JSX.Element {
  const [open, setOpen] = createSignal(false);
  // Set when an item is picked so a plain dismissal is the only path that restores input focus.
  let itemPicked = false;

  const handleOpenChange = (next: boolean): void => {
    if (next) {
      itemPicked = false;
    } else if (!itemPicked) {
      props.onCloseFocusInput?.();
    }
    setOpen(next);
  };

  const pick = (action: () => void): void => {
    itemPicked = true;
    action();
  };

  return (
    <DropdownMenuRoot
      open={open()}
      onOpenChange={handleOpenChange}
      placement="top-start"
      gutter={8}
    >
      <FastTip
        label="Attach, commands, mentions"
        disabled={open()}
        triggerClass="inline-flex shrink-0"
      >
        <DropdownMenuTrigger
          as={Button}
          variant="ghost"
          size="icon"
          aria-label="Add context and actions"
          disabled={props.disabled === true}
          class="size-control-md rounded-control text-muted hover:bg-panel hover:text-fg"
        >
          <span class="i-mdi-plus size-4" aria-hidden="true" />
        </DropdownMenuTrigger>
      </FastTip>
      <DropdownMenuContent>
        <DropdownMenuItem
          iconClass="i-mdi-paperclip"
          disabled={props.disabled === true}
          onSelect={() => {
            pick(props.onAttach);
          }}
        >
          Attach files or images
        </DropdownMenuItem>
        <DropdownMenuItem
          iconClass="i-mdi-slash-forward"
          shortcut="/"
          onSelect={() => {
            pick(props.onCommands);
          }}
        >
          Commands
        </DropdownMenuItem>
        <DropdownMenuItem
          iconClass="i-mdi-at"
          shortcut="@"
          onSelect={() => {
            pick(props.onMention);
          }}
        >
          Mention subagent, MCP or file
        </DropdownMenuItem>
        <DropdownMenuSeparator />
        <DropdownMenuItem
          iconClass="i-mdi-call-split"
          shortcut="/discuss"
          disabled={props.discussDisabled === true}
          onSelect={() => {
            pick(props.onSpinDiscuss);
          }}
        >
          Spin up Discuss tangent
        </DropdownMenuItem>
      </DropdownMenuContent>
    </DropdownMenuRoot>
  );
}
