import { QueryClientProvider } from '@tanstack/solid-query';
import { RouterProvider } from '@tanstack/solid-router';
import { ErrorBoundary, type JSX, onCleanup, onMount } from 'solid-js';
import { delegateEvents } from 'solid-js/web';
import { toast } from 'solid-sonner';
import { queryClient } from '../lib/query-client';
import { installNativeDragBridge } from '../lib/launcher';
import { registerGuiGlobalErrorHandlers } from '../lib/gui-global-error';
import { installNativeContextMenuSuppression } from '../lib/native-context-menu';
import { fabrikRouter } from '../router';
import { useRuntimeErrorStore } from '../stores/runtime-error-store';
import { AppErrorScreen } from './app-error-screen';

export function FabrikGuiRoot(): JSX.Element {
  const runtimeErrorStore = useRuntimeErrorStore();

  onMount(() => {
    const uninstallErrorHandlers = registerGuiGlobalErrorHandlers((err, source) => {
      const { entry, deduplicated } = runtimeErrorStore.recordError({
        source,
        scope: source === 'promise' ? 'async' : 'runtime',
        err,
      });
      if (!deduplicated) {
        toast.error(entry.message, {
          description:
            source === 'promise' ? 'Unhandled async rejection' : 'Uncaught runtime error',
          action: {
            label: 'Inspect',
            onClick: () => runtimeErrorStore.setInspectorOpen(true),
          },
        });
      }
    });
    // Pre-register Solid's delegated `contextmenu` handler before installing
    // native suppression so lazy-loaded routes (e.g. Flow Studio) still run
    // Kobalte ContextMenuTrigger handlers before `preventDefault()` fires.
    delegateEvents(['contextmenu']);
    const uninstallMenuSuppression = installNativeContextMenuSuppression();
    const uninstallNativeDrag = installNativeDragBridge();
    onCleanup(() => {
      uninstallNativeDrag();
      uninstallErrorHandlers();
      uninstallMenuSuppression();
    });
  });

  return (
    <ErrorBoundary fallback={(err: unknown, reset) => <AppErrorScreen err={err} reset={reset} />}>
      <QueryClientProvider client={queryClient}>
        <RouterProvider router={fabrikRouter} />
      </QueryClientProvider>
    </ErrorBoundary>
  );
}
