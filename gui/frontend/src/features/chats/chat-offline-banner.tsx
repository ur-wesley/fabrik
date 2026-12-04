import { For, splitProps, type JSX } from 'solid-js';
import { Button } from '../../components/ui/button';
import { normalizeCanvasACPProvider, type CanvasACPDiscovery } from '../../types/canvas';

export interface ChatOfflineBannerProps {
  readonly discovery: readonly CanvasACPDiscovery[];
  readonly onOpenProviderSettings: () => void;
}

/** Shows offline provider fallback warnings below the chat composer. */
export function ChatOfflineBanner(props: ChatOfflineBannerProps): JSX.Element {
  const [local] = splitProps(props, ['discovery', 'onOpenProviderSettings']);
  return (
    <For each={local.discovery.filter((entry) => entry.fallback)}>
      {(entry) => (
        <p class="pointer-events-auto mx-auto flex w-full max-w-3xl items-center gap-2 px-4 pb-1 text-meta">
          <span>
            {normalizeCanvasACPProvider(entry.provider)} provider offline — fallback models only.
          </span>
          <Button
            variant="ghost"
            size="sm"
            onClick={() => local.onOpenProviderSettings()}
            class="h-auto gap-1 px-1 py-0.5 font-medium text-accent-text underline-offset-2 hover:underline"
          >
            Install in Settings
          </Button>
        </p>
      )}
    </For>
  );
}
