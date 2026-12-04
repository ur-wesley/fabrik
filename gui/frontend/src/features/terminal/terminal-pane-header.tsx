import { Show, splitProps, type JSX } from 'solid-js';
import { IconButton } from '../../components/ui/icon-button';
import { StatusDot } from '../../components/ui/status-dot';
import { cn } from '../../lib/utils';
import type { TerminalSessionInfo } from '../../types/terminal';

export interface TerminalPaneHeaderProps {
  readonly sessionId: string;
  readonly session: TerminalSessionInfo | null;
  readonly shellIcon: string;
  readonly focused: boolean;
  readonly onFocusPane: () => void;
  readonly onSendInterrupt?: () => void;
  readonly onRestart: () => void;
  readonly onClosePane: () => void;
}

export function TerminalPaneHeader(props: TerminalPaneHeaderProps): JSX.Element {
  const [local] = splitProps(props, [
    'sessionId',
    'session',
    'shellIcon',
    'focused',
    'onFocusPane',
    'onSendInterrupt',
    'onRestart',
    'onClosePane',
  ]);

  const title = (): string => {
    const sess = local.session;
    const cmd = (sess?.active_command ?? '').trim();
    if (cmd !== '') {
      return cmd;
    }
    return sess?.title || sess?.shell_label || 'Terminal';
  };

  return (
    <div
      data-testid={`terminal-pane-header-${local.sessionId}`}
      onMouseDown={() => local.onFocusPane()}
      class={cn(
        'flex h-6 shrink-0 items-center justify-between gap-1.5 border-b border-line-subtle px-2',
        local.focused ? 'bg-accent/10' : 'bg-panel/60',
      )}
    >
      <div class="flex min-w-0 flex-1 items-center gap-1.5">
        <Show
          when={local.session?.running_task === true}
          fallback={
            <Show
              when={local.session?.status === 'exited'}
              fallback={
                <span
                  class={cn(
                    'size-3 shrink-0',
                    local.shellIcon,
                    local.focused ? 'text-accent-text' : 'text-muted',
                  )}
                  aria-hidden="true"
                />
              }
            >
              <StatusDot
                tone={
                  local.session?.exit_code !== undefined && local.session.exit_code !== 0
                    ? 'danger'
                    : 'neutral'
                }
              />
            </Show>
          }
        >
          <span class="relative flex size-2.5 shrink-0 items-center justify-center">
            <span class="absolute inline-flex size-full animate-ping rounded-pill bg-success opacity-75 motion-reduce:animate-none" />
            <span class="relative inline-flex size-2 rounded-pill bg-success" />
          </span>
        </Show>

        <span
          class={cn('truncate text-meta', local.focused ? 'font-medium text-fg' : 'text-muted')}
        >
          {title()}
        </span>
      </div>

      <div class="flex shrink-0 items-center gap-0.5">
        <Show when={local.session?.running_task === true && local.onSendInterrupt !== undefined}>
          <IconButton
            size="sm"
            label="Interrupt running task"
            aria-label="Interrupt running task"
            icon="i-mdi-stop-circle-outline"
            onMouseDown={(e) => e.stopPropagation()}
            onClick={(e) => {
              e.stopPropagation();
              local.onSendInterrupt?.();
            }}
            class="size-5 text-warning hover:bg-panel hover:text-danger"
          />
        </Show>

        <IconButton
          size="sm"
          label="Restart pane"
          aria-label="Restart pane"
          icon="i-mdi-refresh"
          onMouseDown={(e) => e.stopPropagation()}
          onClick={(e) => {
            e.stopPropagation();
            local.onRestart();
          }}
          class="size-5"
        />

        <IconButton
          size="sm"
          label="Close pane"
          aria-label="Close split pane"
          shortcut="Mod+Shift+W"
          icon="i-mdi-close"
          data-testid={`terminal-pane-close-${local.sessionId}`}
          onMouseDown={(e) => e.stopPropagation()}
          onClick={(e) => {
            e.stopPropagation();
            local.onClosePane();
          }}
          class="size-5 text-muted hover:bg-danger/12 hover:text-danger"
        />
      </div>
    </div>
  );
}
