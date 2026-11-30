import { Show, createMemo, splitProps, type JSX } from 'solid-js';
import { Badge } from '../../../components/ui/badge';
import { SectionLabel } from '../../../components/ui/section-label';
import { cn } from '../../../lib/utils';
import { formatCompactTokens } from '../../../stores/provider-usage-store';
import type { CanvasACPSession } from '../../../types/canvas';
import { providerBadgeVariant } from '../chats-types';

export interface ChatContextWindowProps {
  readonly session: CanvasACPSession | null;
  readonly estimatedPromptTokens: number;
  readonly messageCount: number;
}

const CONTEXT_SOFT_LIMIT = 128_000;

export function ChatContextWindow(props: ChatContextWindowProps): JSX.Element {
  const [local] = splitProps(props, ['session', 'estimatedPromptTokens', 'messageCount']);

  const persistedIn = (): number => local.session?.tokens_in ?? 0;
  const persistedOut = (): number => local.session?.tokens_out ?? 0;
  const totalPersisted = (): number => persistedIn() + persistedOut();

  const contextUsed = createMemo(() => {
    const pIn = persistedIn();
    if (pIn > 0) {
      return pIn;
    }
    return local.estimatedPromptTokens;
  });

  const fillPct = createMemo(() =>
    Math.min(100, Math.round((contextUsed() / CONTEXT_SOFT_LIMIT) * 100)),
  );

  const barClass = createMemo(() => {
    if (fillPct() >= 85) {
      return 'bg-danger';
    }
    if (fillPct() >= 65) {
      return 'bg-warning';
    }
    return 'bg-accent';
  });

  return (
    <section aria-label="Session context window" class="flex flex-col gap-1.5">
      <SectionLabel as="h4">Session &amp; Context</SectionLabel>
      <div class="rounded-card border border-card-line bg-card px-2.5 py-2">
        <Show
          when={local.session}
          fallback={<p class="text-meta">Draft thread — send a prompt to start tracking tokens.</p>}
        >
          {(sess) => (
            <div class="flex flex-col gap-2">
              <div class="flex flex-wrap items-center gap-1">
                <Badge variant={providerBadgeVariant(sess().provider)}>{sess().provider}</Badge>
                <Badge variant="neutral" class="max-w-40 truncate font-mono">
                  {sess().model}
                </Badge>
                <Show when={(sess().agent ?? '') !== ''}>
                  <Badge variant="neutral">{sess().agent}</Badge>
                </Show>
                <Show when={(sess().thinking_level ?? '') !== ''}>
                  <Badge variant="neutral">{sess().thinking_level}</Badge>
                </Show>
              </div>

              <div class="flex flex-col gap-1">
                <div class="flex items-center justify-between text-meta">
                  <span>Context est.</span>
                  <span class="font-mono tabular-nums text-fg">
                    ~{formatCompactTokens(contextUsed())} / 128k ({fillPct()}%)
                  </span>
                </div>
                <div class="h-1.5 w-full overflow-hidden rounded-pill bg-panel">
                  <div
                    class={cn(
                      'h-full rounded-pill transition-[width,background-color]',
                      barClass(),
                    )}
                    style={{ width: `${Math.max(fillPct(), contextUsed() > 0 ? 4 : 0)}%` }}
                  />
                </div>
              </div>

              <div class="flex flex-wrap items-center justify-between gap-2 text-code tabular-nums text-muted">
                <span>
                  {totalPersisted() > 0
                    ? `in ${formatCompactTokens(persistedIn())} · out ${formatCompactTokens(persistedOut())}`
                    : `~${formatCompactTokens(local.estimatedPromptTokens)} prompt`}
                </span>
                <span>{local.messageCount} msgs</span>
              </div>
            </div>
          )}
        </Show>
      </div>
    </section>
  );
}
