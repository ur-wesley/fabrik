import { createSignal, onCleanup, onMount, type JSX } from 'solid-js';
import type { ErrorComponentProps } from '@tanstack/router-core';
import { extractErrorSummary, formatAppError } from '../lib/app-error';
import { writeClipboardText } from '../lib/clipboard';
import { useRuntimeErrorStore } from '../stores/runtime-error-store';
import { AppErrorScreen } from './app-error-screen';
import { ErrorFallback } from './ui/error-fallback';

export function RouterErrorScreen(props: ErrorComponentProps): JSX.Element {
  return <AppErrorScreen err={props.error} reset={props.reset} />;
}

export function OutletErrorScreen(props: ErrorComponentProps): JSX.Element {
  const runtimeErrorStore = useRuntimeErrorStore();
  const [copied, setCopied] = createSignal(false);
  let copyTimer: ReturnType<typeof setTimeout> | undefined;

  onMount(() => {
    runtimeErrorStore.recordError({
      source: 'router',
      scope: 'router:outlet',
      err: props.error,
    });
  });

  onCleanup(() => {
    if (copyTimer !== undefined) {
      clearTimeout(copyTimer);
    }
  });

  const handleCopy = (): void => {
    void writeClipboardText(formatAppError(props.error))
      .then(() => {
        setCopied(true);
        if (copyTimer !== undefined) {
          clearTimeout(copyTimer);
        }
        copyTimer = setTimeout(() => setCopied(false), 1500);
      })
      .catch(() => {});
  };

  return (
    <ErrorFallback
      title="Route failed to load"
      message={extractErrorSummary(props.error)}
      details={formatAppError(props.error)}
      variant="panel"
      copied={copied()}
      onCopy={handleCopy}
      onRetry={props.reset}
    />
  );
}
