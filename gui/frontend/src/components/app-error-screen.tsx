import { type JSX, createSignal } from 'solid-js';
import { formatAppError, reloadFabrikApp } from '../lib/app-error';
import { Button } from './ui/button';
import { Kbd } from './ui/kbd';

export interface AppErrorScreenProps {
  readonly err: unknown;
  readonly reset: () => void;
}

export function AppErrorScreen(props: AppErrorScreenProps): JSX.Element {
  const [copied, setCopied] = createSignal(false);
  const details = (): string => formatAppError(props.err);

  const handleCopy = (): void => {
    void navigator.clipboard?.writeText(details()).then(() => {
      setCopied(true);
      setTimeout(() => setCopied(false), 1500);
    });
  };

  return (
    <div
      role="alert"
      class="fixed inset-0 z-9999 flex h-dvh w-screen items-center justify-center bg-base p-6 text-fg select-text"
    >
      <div class="surface-banner flex max-h-full w-full max-w-2xl flex-col gap-4 rounded-floating p-5">
        <div class="flex items-start justify-between gap-4">
          <div class="flex items-center gap-2.5">
            <span
              class="i-mdi-alert-circle-outline size-5 shrink-0 text-danger"
              aria-hidden="true"
            />
            <div>
              <h1 class="text-base font-semibold text-fg">Fabrik failed to render</h1>
              <p class="text-meta">
                Press <Kbd combo="Mod+R" variant="inline" /> or <Kbd combo="F5" variant="inline" />{' '}
                to reload the application.
              </p>
            </div>
          </div>
          <div class="flex shrink-0 items-center gap-2">
            <Button variant="secondary" size="sm" onClick={handleCopy}>
              {copied() ? 'Copied' : 'Copy Error'}
            </Button>
            <Button variant="secondary" size="sm" onClick={props.reset}>
              Retry Render
            </Button>
            <Button variant="primary" size="sm" onClick={reloadFabrikApp}>
              Reload App
            </Button>
          </div>
        </div>
        <pre class="max-h-96 overflow-auto rounded-card border border-line bg-base p-3 text-code text-danger whitespace-pre-wrap break-words">
          {details()}
        </pre>
      </div>
    </div>
  );
}
