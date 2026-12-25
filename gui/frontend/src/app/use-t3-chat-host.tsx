import { Show, createEffect, createSignal, onCleanup, onMount, type JSX } from 'solid-js';
import { Events } from '@wailsio/runtime';
import { cn } from '../lib/utils';
import { chatGateApi } from '../lib/t3-chat/api';
import {
  parseT3ShellChanged,
  shellTouchesThread,
  t3ProjectPaths,
  type T3ShellChanged,
} from '../lib/t3-chat/projects';
import { isT3ChatEligible } from '../lib/t3-chat/settings';
import {
  bumpT3ShellRefresh,
  refreshT3GateStatus,
  registerT3ChatNavigation,
  setT3Projects,
  t3SelectedThreadId,
} from '../lib/t3-chat/store';
import { useOptionalAppContext } from '../context/app-context';

/**
 * App-level T3 chat host wiring:
 * - registers chats-screen navigation for routeChatOpen callers;
 * - merges T3Projects() and `t3-shell-changed` projects into Fabrik's known projects
 *   (recents/picker) without opening tabs;
 * - bumps the context-sidebar refresh when the selected thread changed.
 */
export interface T3ShellChangedHandlers {
  readonly selectedThreadId: string | null;
  readonly onProjects: (paths: readonly string[]) => void;
  readonly onRefresh: () => void;
}

/** Applies one `t3-shell-changed` payload: project merge and selected-thread refresh only. */
export function applyT3ShellChangedEvent(
  raw: unknown,
  handlers: T3ShellChangedHandlers,
): T3ShellChanged | null {
  const parsed = parseT3ShellChanged(raw);
  if (parsed === null) {
    return null;
  }
  if (parsed.projects.length > 0) {
    handlers.onProjects(t3ProjectPaths(parsed.projects));
  }
  if (shellTouchesThread(parsed, handlers.selectedThreadId)) {
    handlers.onRefresh();
  }
  return parsed;
}

export function useT3ChatHost(): void {
  const app = useOptionalAppContext();
  const actions = app?.[1];

  onMount(() => {
    registerT3ChatNavigation(() => {
      actions?.setScreen('chats');
    });
    if (isT3ChatEligible()) {
      void refreshT3GateStatus();
      void chatGateApi.t3Projects().then((projects) => {
        setT3Projects(projects);
        actions?.mergeKnownProjects?.(t3ProjectPaths(projects));
      });
    }
    let offShell: (() => void) | undefined;
    try {
      offShell = Events.On('t3-shell-changed', (payload: { data?: unknown }) => {
        applyT3ShellChangedEvent(payload, {
          selectedThreadId: t3SelectedThreadId(),
          onProjects: (paths) => {
            actions?.mergeKnownProjects?.(paths);
          },
          onRefresh: () => bumpT3ShellRefresh(),
        });
      });
    } catch {
      /* vite dev / tests: no Wails event bus */
    }
    onCleanup(() => {
      registerT3ChatNavigation(null);
      try {
        offShell?.();
      } catch {
        /* already unsubscribed */
      }
    });
  });
}

export interface PersistentT3ChatHostProps {
  readonly active: boolean;
  readonly visible: boolean;
  readonly children: JSX.Element;
}

/**
 * Keeps the T3 chat workspace (and its iframe) mounted after the first visit and only
 * makes it invisible when Fabrik switches screens. Unmounts when the chat surface is turned off.
 */
export function PersistentT3ChatHost(props: PersistentT3ChatHostProps): JSX.Element {
  const [visited, setVisited] = createSignal(false);
  createEffect(() => {
    if (!props.active) {
      setVisited(false);
      return;
    }
    if (props.visible) {
      setVisited(true);
    }
  });
  const shown = (): boolean => props.active && props.visible;
  return (
    <div
      data-testid="t3-chat-host"
      // Never display:none: T3 measures its messages as they arrive, and in a frame without
      // layout they all measure 0 and stay stacked on top of each other afterwards.
      class={cn(
        'flex min-h-0 min-w-0 overflow-hidden',
        shown() ? 'flex-1' : 'pointer-events-none invisible absolute inset-0',
      )}
      aria-hidden={!shown() ? 'true' : undefined}
      inert={!shown() ? true : undefined}
    >
      {/* Mounted on first visit only; hidden without unmounting while switching screens. */}
      <Show when={visited()}>{props.children}</Show>
    </div>
  );
}
