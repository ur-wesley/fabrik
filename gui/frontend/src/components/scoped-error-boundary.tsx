import { ErrorBoundary, createSignal, onCleanup, onMount, splitProps, type JSX } from 'solid-js';
import { extractErrorSummary, formatAppError } from '../lib/app-error';
import { writeClipboardText } from '../lib/clipboard';
import { useRuntimeErrorStore, type RuntimeErrorSource } from '../stores/runtime-error-store';
import { ErrorFallback, type ErrorFallbackVariant } from './ui/error-fallback';

export interface ScopedErrorBoundaryProps {
  readonly scope: string;
  readonly title: string;
  readonly source?: RuntimeErrorSource;
  readonly variant?: ErrorFallbackVariant;
  readonly dismissLabel?: string;
  readonly onDismiss?: () => void;
  readonly onReset?: () => void;
  readonly class?: string;
  readonly children: JSX.Element;
}

interface ScopedFallbackViewProps {
  readonly err: unknown;
  readonly scope: string;
  readonly title: string;
  readonly source: RuntimeErrorSource;
  readonly variant: ErrorFallbackVariant;
  readonly dismissLabel?: string;
  readonly onDismiss?: () => void;
  readonly onRetry: () => void;
  readonly class?: string;
}

function ScopedFallbackView(props: ScopedFallbackViewProps): JSX.Element {
  const [local] = splitProps(props, [
    'err',
    'scope',
    'title',
    'source',
    'variant',
    'dismissLabel',
    'onDismiss',
    'onRetry',
    'class',
  ]);
  const runtimeErrorStore = useRuntimeErrorStore();
  const [copied, setCopied] = createSignal(false);
  let copyTimer: ReturnType<typeof setTimeout> | undefined;

  onMount(() => {
    runtimeErrorStore.recordError({
      source: local.source,
      scope: local.scope,
      err: local.err,
    });
  });

  onCleanup(() => {
    if (copyTimer !== undefined) {
      clearTimeout(copyTimer);
    }
  });

  const summary = (): string => extractErrorSummary(local.err);
  const details = (): string => formatAppError(local.err);

  const handleCopy = (): void => {
    void writeClipboardText(details())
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
      title={local.title}
      message={summary()}
      details={details()}
      variant={local.variant}
      copied={copied()}
      onCopy={handleCopy}
      onRetry={local.onRetry}
      onDismiss={local.onDismiss}
      dismissLabel={local.dismissLabel}
      class={local.class}
    />
  );
}

export function ScopedErrorBoundary(props: ScopedErrorBoundaryProps): JSX.Element {
  const [local] = splitProps(props, [
    'scope',
    'title',
    'source',
    'variant',
    'dismissLabel',
    'onDismiss',
    'onReset',
    'class',
    'children',
  ]);

  return (
    <ErrorBoundary
      fallback={(err: unknown, reset) => (
        <ScopedFallbackView
          err={err}
          scope={local.scope}
          title={local.title}
          source={local.source ?? 'boundary'}
          variant={local.variant ?? 'panel'}
          dismissLabel={local.dismissLabel}
          onDismiss={local.onDismiss}
          onRetry={() => {
            local.onReset?.();
            reset();
          }}
          class={local.class}
        />
      )}
    >
      {local.children}
    </ErrorBoundary>
  );
}
