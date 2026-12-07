import { For, Show, type JSX } from 'solid-js';
import { extractUsedAgentsFromMessage, type UsedChatAgentBadge } from '../../lib/chat-agent-badges';
import { cn } from '../../lib/utils';
import { FastTip } from '../ui/action-tooltip';
import { AgentGlyph } from '../ui/agent-glyph';
import { Badge, type BadgeVariant } from '../ui/badge';

function badgeVariantForTone(tone: 'accent' | 'purple' | 'success' | 'neutral'): BadgeVariant {
  if (tone === 'accent') {
    return 'info';
  }
  return tone;
}

export interface UserTurnAgentBadgesProps {
  readonly text: string;
  readonly agent?: string;
  readonly class?: string;
}

/**
 * Agent/subagent chips for a user message: recognized `/commands` first, then
 * `@mentions`, then the event agent. Renders nothing when empty.
 */
export function UserTurnAgentBadges(props: UserTurnAgentBadgesProps): JSX.Element {
  const badges = (): readonly UsedChatAgentBadge[] =>
    extractUsedAgentsFromMessage(props.text, props.agent);
  return (
    <Show when={badges().length > 0}>
      <div
        class={cn('flex flex-wrap items-center gap-1.5', props.class)}
        data-testid="user-turn-agent-badges"
      >
        <For each={badges()}>
          {(entry) => (
            <FastTip label={`${entry.label} — ${entry.desc} (${entry.via})`}>
              <Badge
                variant={badgeVariantForTone(entry.tone)}
                class="gap-1 bg-surface/85"
                data-used-agent={entry.id}
                data-used-via={entry.via}
              >
                <Show
                  when={entry.glyph}
                  fallback={
                    <span class={cn(entry.fallbackIcon, 'size-3.5 shrink-0')} aria-hidden="true" />
                  }
                >
                  {(glyph) => <AgentGlyph name={glyph()} class="size-3.5 text-current" />}
                </Show>
                <span>{entry.label}</span>
              </Badge>
            </FastTip>
          )}
        </For>
      </div>
    </Show>
  );
}
