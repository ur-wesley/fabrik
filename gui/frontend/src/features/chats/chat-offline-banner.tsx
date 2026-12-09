import { createMemo, For, splitProps, type JSX } from 'solid-js';
import { Button } from '../../components/ui/button';
import {
  acpProviderLabel,
  normalizeCanvasACPProvider,
  type CanvasACPDiscovery,
} from '../../types/canvas';

export interface ChatOfflineBannerProps {
  readonly discovery: readonly CanvasACPDiscovery[];
  /** Active chat provider; when set, only its own fallback warning is shown. */
  readonly provider?: string;
  readonly onOpenProviderSettings: () => void;
}

/**
 * Picks the discovery cards that deserve a fallback warning: enabled providers that are
 * actually running on fallback models, narrowed to the active provider when one is known.
 * Disabled cards (the generic `acp` entry ships `enabled: false`) never qualify.
 */
function fallbackWarnings(
  discovery: readonly CanvasACPDiscovery[],
  provider: string | undefined,
): readonly CanvasACPDiscovery[] {
  const active = (provider ?? '').trim();
  const wanted = active === '' ? null : normalizeCanvasACPProvider(active);
  return discovery.filter((entry) => {
    if (!entry.enabled || !entry.fallback) {
      return false;
    }
    return wanted === null || normalizeCanvasACPProvider(entry.provider) === wanted;
  });
}

/** Shows offline provider fallback warnings below the chat composer. */
export function ChatOfflineBanner(props: ChatOfflineBannerProps): JSX.Element {
  const [local] = splitProps(props, ['discovery', 'provider', 'onOpenProviderSettings']);
  const warnings = createMemo(() => fallbackWarnings(local.discovery, local.provider));
  return (
    <For each={warnings()}>
      {(entry) => {
        const generic = normalizeCanvasACPProvider(entry.provider) === 'acp';
        return (
          <p class="pointer-events-auto mx-auto flex w-full max-w-3xl items-center gap-2 px-4 pb-1 text-meta">
            <span>{acpProviderLabel(entry.provider)} provider offline — fallback models only.</span>
            <Button
              variant="ghost"
              size="sm"
              onClick={() => local.onOpenProviderSettings()}
              class="h-auto gap-1 px-1 py-0.5 font-medium text-accent-text underline-offset-2 hover:underline"
            >
              {generic ? 'Configure in Settings' : 'Install in Settings'}
            </Button>
          </p>
        );
      }}
    </For>
  );
}
