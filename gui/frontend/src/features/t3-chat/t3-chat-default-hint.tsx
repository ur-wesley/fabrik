import { Show, type JSX } from 'solid-js';
import { IconButton } from '../../components/ui/icon-button';
import { dismissT3ChatDefaultHint, shouldShowT3ChatDefaultHint } from '../../lib/t3-chat/settings';

/**
 * One dismissible app-level hint when the first run fell back to Classic chat because
 * the chat gate reported no T3 web build. Dismissal is remembered in gui_state.
 */
export function T3ChatDefaultHint(): JSX.Element {
  return (
    <Show when={shouldShowT3ChatDefaultHint()}>
      <div
        role="status"
        class="flex shrink-0 items-center gap-2 border-b border-line bg-panel px-4 py-1 text-meta text-fg"
        data-testid="t3-chat-default-hint"
      >
        <span class="i-mdi-information-outline size-3.5 shrink-0 text-muted" aria-hidden="true" />
        <span class="min-w-0 flex-1 truncate">
          T3 chat needs a web build folder, so Fabrik is using Classic Fabrik chat. Set it in
          Settings → Providers → T3 Engine.
        </span>
        <IconButton
          icon="i-mdi-close"
          label="Dismiss T3 chat hint"
          size="sm"
          onClick={() => dismissT3ChatDefaultHint()}
          data-testid="t3-chat-default-hint-dismiss"
        />
      </div>
    </Show>
  );
}
