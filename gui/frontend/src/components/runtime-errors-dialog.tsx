import { For, Show, createSignal, onCleanup, type JSX } from 'solid-js';
import { writeClipboardText } from '../lib/clipboard';
import { useRuntimeErrorStore, type RuntimeErrorEntry } from '../stores/runtime-error-store';
import { Badge } from './ui/badge';
import { Button } from './ui/button';
import {
  Dialog,
  DialogBody,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
} from './ui/dialog';
import { EmptyState } from './ui/empty-state';

function formatEntryForClipboard(entry: RuntimeErrorEntry): string {
  const time = new Date(entry.timestamp).toISOString();
  const countSuffix = entry.count > 1 ? ` (×${String(entry.count)})` : '';
  return `[${time}] [${entry.source}] (${entry.scope})${countSuffix}\n${entry.details}`;
}

export function RuntimeErrorsDialog(): JSX.Element {
  const store = useRuntimeErrorStore();
  const [copiedId, setCopiedId] = createSignal<string | null>(null);
  let copyTimer: ReturnType<typeof setTimeout> | undefined;

  onCleanup(() => {
    if (copyTimer !== undefined) {
      clearTimeout(copyTimer);
    }
  });

  const markCopied = (key: string): void => {
    setCopiedId(key);
    if (copyTimer !== undefined) {
      clearTimeout(copyTimer);
    }
    copyTimer = setTimeout(() => setCopiedId(null), 1500);
  };

  const handleCopyEntry = (entry: RuntimeErrorEntry): void => {
    void writeClipboardText(formatEntryForClipboard(entry))
      .then(() => markCopied(entry.id))
      .catch(() => {});
  };

  const handleCopyAll = (): void => {
    const all = store.errors().map(formatEntryForClipboard).join('\n\n---\n\n');
    if (all === '') {
      return;
    }
    void writeClipboardText(all)
      .then(() => markCopied('all'))
      .catch(() => {});
  };

  return (
    <Dialog open={store.inspectorOpen()} onOpenChange={store.setInspectorOpen} modal>
      <DialogContent size="md">
        <DialogHeader
          closeLabel="Close runtime errors dialog"
          icon={
            <span
              class="i-mdi-alert-circle-outline size-5 shrink-0 text-danger"
              aria-hidden="true"
            />
          }
          actions={
            <Show when={store.errors().length > 0}>
              <Button variant="secondary" size="sm" onClick={handleCopyAll}>
                {copiedId() === 'all' ? 'Copied All' : 'Copy All'}
              </Button>
              <Button variant="ghost" size="sm" onClick={() => store.clearErrors()}>
                Clear
              </Button>
            </Show>
          }
        >
          <DialogTitle>Runtime Errors</DialogTitle>
          <DialogDescription>
            Scoped errors and uncaught async rejections captured without blocking the app.
          </DialogDescription>
        </DialogHeader>

        <DialogBody class="flex flex-col gap-2.5 p-4 select-text">
          <Show
            when={store.errors().length > 0}
            fallback={
              <EmptyState
                icon="i-mdi-check-circle-outline"
                title="No runtime errors recorded"
                hint="Unhandled rejections and scoped panel failures appear here."
              />
            }
          >
            <For each={store.errors()}>
              {(entry) => (
                <article class="flex flex-col gap-2 rounded-card border border-card-line bg-card p-3">
                  <div class="flex items-start justify-between gap-2">
                    <div class="flex min-w-0 flex-wrap items-center gap-1.5">
                      <Badge variant="danger">{entry.source}</Badge>
                      <span class="text-code text-muted">{entry.scope}</span>
                      <Show when={entry.count > 1}>
                        <Badge variant="neutral">×{entry.count}</Badge>
                      </Show>
                      <time class="text-code text-muted">
                        {new Date(entry.timestamp).toLocaleTimeString()}
                      </time>
                    </div>
                    <div class="flex shrink-0 items-center gap-1">
                      <Button
                        variant="ghost"
                        size="sm"
                        onClick={() => handleCopyEntry(entry)}
                        class="h-6 px-1.5 text-body"
                      >
                        {copiedId() === entry.id ? 'Copied' : 'Copy'}
                      </Button>
                      <Button
                        variant="ghost"
                        size="icon"
                        aria-label={`Dismiss error ${entry.id}`}
                        onClick={() => store.dismissError(entry.id)}
                        class="size-6 text-muted hover:text-fg"
                      >
                        <span class="i-mdi-close size-3.5" aria-hidden="true" />
                      </Button>
                    </div>
                  </div>
                  <p class="break-words text-body font-medium text-fg">{entry.message}</p>
                  <pre class="max-h-40 overflow-auto rounded-control border border-line bg-base p-2 text-code whitespace-pre-wrap break-words text-danger">
                    {entry.details}
                  </pre>
                </article>
              )}
            </For>
          </Show>
        </DialogBody>
      </DialogContent>
    </Dialog>
  );
}
