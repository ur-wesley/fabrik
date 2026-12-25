import { Match, Show, Switch, type JSX } from 'solid-js';
import { Button } from '../../components/ui/button';
import { Spinner } from '../../components/ui/spinner';
import { cn } from '../../lib/utils';
import type { T3ChatScreenView } from '../../lib/t3-chat/screen-state';
import type { T3ChatFrame } from './use-t3-chat-frame';

type FrameView = Extract<T3ChatScreenView, { readonly kind: 'frame' }>;
type NoticeKind = Exclude<T3ChatScreenView['kind'], 'frame' | 'loading'>;

export interface T3ChatFramePaneProps {
  readonly frame: T3ChatFrame;
  readonly onOpenSettings: () => void;
}

/** The chat iframe, or what the user has to do before it can load. */
export function T3ChatFramePane(props: T3ChatFramePaneProps): JSX.Element {
  const frameView = (): FrameView | null => {
    const view = props.frame.view();
    return view.kind === 'frame' ? view : null;
  };
  const noticeMessage = (kind: NoticeKind): string | null => {
    const view = props.frame.view();
    return view.kind === kind ? view.message : null;
  };
  return (
    <div
      class="relative flex h-full min-h-0 w-full flex-1 flex-col overflow-hidden"
      data-testid="t3-chat-frame-pane"
    >
      <Switch>
        <Match when={frameView()}>
          {(view) => (
            <>
              <VersionNotice text={view().notice} />
              <ChatFrame frame={props.frame} view={view()} />
            </>
          )}
        </Match>
        <Match when={props.frame.view().kind === 'loading'}>
          <BusyMessage testId="t3-chat-loading" text="Checking T3 chat…" />
        </Match>
        <Match when={noticeMessage('no-web-build')}>
          {(message) => (
            <StateNotice
              testId="t3-chat-no-web-build"
              icon="i-mdi-folder-search-outline text-muted"
              message={message()}
              action="Open T3 engine settings"
              actionTestId="t3-chat-open-settings"
              onAction={() => props.onOpenSettings()}
            >
              <p class="m-0 text-meta text-muted">
                Point “Web build folder” at the T3 fork’s built web app folder (
                <span class="font-mono">apps/web/dist</span>).
              </p>
            </StateNotice>
          )}
        </Match>
        <Match when={noticeMessage('t3-not-installed')}>
          {(message) => (
            <StateNotice
              testId="t3-chat-not-installed"
              icon="i-mdi-download-outline text-muted"
              message={message()}
              action="Open install settings"
              actionTestId="t3-chat-open-install"
              primary
              onAction={() => props.onOpenSettings()}
            />
          )}
        </Match>
        <Match when={noticeMessage('t3-stopped')}>
          {(message) => (
            <StateNotice
              testId="t3-chat-stopped"
              icon="i-mdi-play-circle-outline text-muted"
              message={message()}
              action="Start"
              actionTestId="t3-chat-start"
              primary
              onAction={() => props.frame.start()}
            />
          )}
        </Match>
        <Match when={noticeMessage('error')}>
          {(message) => (
            <StateNotice
              testId="t3-chat-error"
              icon="i-mdi-alert-circle-outline text-danger"
              message={message()}
              alert
              action="Retry"
              actionTestId="t3-chat-retry"
              onAction={() => props.frame.retry()}
            />
          )}
        </Match>
      </Switch>
    </div>
  );
}

function ChatFrame(props: { readonly frame: T3ChatFrame; readonly view: FrameView }): JSX.Element {
  return (
    <div class="relative flex min-h-0 flex-1 flex-col">
      <Show
        when={props.frame.frameUrl()}
        fallback={<BusyMessage testId="t3-chat-frame-loading" text="Starting T3 chat…" />}
      >
        {(url) => (
          <>
            <iframe
              ref={(el) => props.frame.setFrameEl(el)}
              src={url()}
              title="T3 Chat"
              allow="clipboard-read; clipboard-write; microphone"
              referrerpolicy="no-referrer"
              class="h-full w-full flex-1 border-0 bg-base"
              data-testid="t3-chat-frame"
            />
            <Show when={props.view.waitingForReady}>
              <div
                class="pointer-events-none absolute inset-x-0 top-0 flex justify-center p-2"
                role="status"
                data-testid="t3-chat-frame-waiting"
              >
                <span class="surface-toolbar flex items-center gap-2 rounded-pill px-3 py-1 text-meta text-muted shadow-sm">
                  <Spinner size="xs" />
                  <span>Loading T3 chat…</span>
                </span>
              </div>
            </Show>
          </>
        )}
      </Show>
      <Show when={props.view.showRetry}>
        <div
          class="absolute inset-0 flex items-center justify-center bg-base/80 p-4"
          role="alert"
          data-testid="t3-chat-frame-retry"
        >
          <div class="flex max-w-sm flex-col items-center gap-3 text-center">
            <span class="i-mdi-alert-circle-outline size-6 text-danger" aria-hidden="true" />
            <p class="m-0 text-body text-fg">
              T3 chat did not finish loading. It may still connect; Retry reloads it.
            </p>
            <Button
              type="button"
              variant="primary"
              size="sm"
              onClick={() => props.frame.retry()}
              data-testid="t3-chat-frame-retry-button"
            >
              Retry
            </Button>
          </div>
        </div>
      </Show>
    </div>
  );
}

function VersionNotice(props: { readonly text: string | null }): JSX.Element {
  return (
    <Show when={props.text}>
      {(text) => (
        <div
          role="status"
          class="flex shrink-0 items-center gap-2 border-b border-line bg-panel px-3 py-1.5 text-meta text-fg"
          data-testid="t3-chat-version-notice"
        >
          <span class="i-mdi-alert-outline size-3.5 shrink-0 text-warning" aria-hidden="true" />
          <span class="min-w-0 flex-1">{text()}</span>
        </div>
      )}
    </Show>
  );
}

function BusyMessage(props: { readonly testId: string; readonly text: string }): JSX.Element {
  return (
    <div
      class="flex flex-1 items-center justify-center gap-2 text-body text-muted"
      role="status"
      data-testid={props.testId}
    >
      <Spinner size="md" />
      <span>{props.text}</span>
    </div>
  );
}

interface StateNoticeProps {
  readonly testId: string;
  readonly icon: string;
  readonly message: string;
  readonly alert?: boolean;
  readonly action: string;
  readonly actionTestId: string;
  readonly primary?: boolean;
  readonly onAction: () => void;
  readonly children?: JSX.Element;
}

function StateNotice(props: StateNoticeProps): JSX.Element {
  return (
    <div class="flex flex-1 items-center justify-center p-6" data-testid={props.testId}>
      <div class="flex max-w-md flex-col items-center gap-3 text-center">
        <span class={cn(props.icon, 'size-7')} aria-hidden="true" />
        <p class="m-0 text-body text-fg" role={props.alert === true ? 'alert' : undefined}>
          {props.message}
        </p>
        {props.children}
        <Button
          type="button"
          variant={props.primary === true ? 'primary' : 'secondary'}
          size="sm"
          onClick={() => props.onAction()}
          data-testid={props.actionTestId}
        >
          {props.action}
        </Button>
      </div>
    </div>
  );
}
