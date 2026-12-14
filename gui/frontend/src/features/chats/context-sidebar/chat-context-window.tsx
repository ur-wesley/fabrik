import { Show, createMemo, splitProps, type JSX } from 'solid-js';
import { toast } from 'solid-sonner';
import { FastTip, TruncateTip } from '../../../components/ui/action-tooltip';
import { Badge } from '../../../components/ui/badge';
import { Button } from '../../../components/ui/button';
import { IconButton } from '../../../components/ui/icon-button';
import { Progress, type ProgressTone } from '../../../components/ui/progress';
import { SectionLabel } from '../../../components/ui/section-label';
import { cn } from '../../../lib/utils';
import { formatCompactTokens } from '../../../stores/provider-usage-store';
import type { CanvasACPSession, CanvasChatMessage, CanvasThought } from '../../../types/canvas';
import { providerBadgeVariant } from '../chats-types';
import { formatAutoCompactHint } from '../compaction-logic';
import {
  computeSessionUsageSummary,
  formatUsdCost,
  resolveModelContextLimit,
  type ChatLiveUsageSnapshot,
  type ContextModelMeta,
} from './chat-context-helpers';

export interface ChatContextWindowProps {
  readonly session: CanvasACPSession | null;
  readonly messages?: readonly CanvasChatMessage[];
  readonly scopedThoughts?: readonly CanvasThought[];
  readonly constraints?: readonly CanvasThought[];
  readonly models?: readonly ContextModelMeta[];
  readonly liveUsage?: ChatLiveUsageSnapshot | null;
  readonly filesCount?: number;
  readonly toolEventsCount?: number;
  readonly activeSkillsCount?: number;
  readonly activeMCPCount?: number;
  readonly estimatedPromptTokens: number;
  readonly messageCount: number;
  readonly onCompact?: () => void;
  readonly compacting?: boolean;
  /** False when the provider has no native /compact and compaction resets and replays instead. */
  readonly supportsNativeCompact?: boolean;
}

function copyProviderSessionId(id: string): void {
  void navigator.clipboard
    .writeText(id)
    .then(() => toast.success('Copied provider session ID'))
    .catch(() => toast.error('Copy failed'));
}

export function ChatContextWindow(props: ChatContextWindowProps): JSX.Element {
  const [local] = splitProps(props, [
    'session',
    'messages',
    'scopedThoughts',
    'constraints',
    'models',
    'liveUsage',
    'filesCount',
    'toolEventsCount',
    'activeSkillsCount',
    'activeMCPCount',
    'estimatedPromptTokens',
    'messageCount',
    'onCompact',
    'compacting',
    'supportsNativeCompact',
  ]);

  const modelLimits = createMemo(() => {
    const sess = local.session;
    if (sess === null) {
      return { contextWindow: 128_000, maxOutput: 16_384 };
    }
    return resolveModelContextLimit(sess.model, sess.provider, local.models ?? []);
  });

  const summary = createMemo(() =>
    computeSessionUsageSummary({
      session: local.session,
      messages: local.messages ?? [],
      scopedThoughts: local.scopedThoughts ?? [],
      constraints: local.constraints ?? [],
      liveUsage: local.liveUsage ?? null,
      contextLimit: modelLimits().contextWindow,
      maxOutput: modelLimits().maxOutput,
      toolEventsCount: local.toolEventsCount ?? 0,
    }),
  );

  const progressTone = createMemo((): ProgressTone => {
    const pct = summary().fillPct;
    if (pct >= 85) {
      return 'danger';
    }
    if (pct >= 65) {
      return 'warning';
    }
    return 'accent';
  });

  const segmentShares = createMemo(() => {
    const s = summary();
    const hasSegments = !s.isEstimated && (s.lastCacheRead > 0 || s.lastCacheWrite > 0);
    if (!hasSegments || s.contextLimit <= 0) {
      return null;
    }
    const toPct = (n: number): number => Math.min(100, (Math.max(0, n) / s.contextLimit) * 100);
    return {
      inputPct: toPct(s.lastInput),
      cacheReadPct: toPct(s.lastCacheRead),
      cacheWritePct: toPct(s.lastCacheWrite),
    };
  });

  return (
    <section aria-label="Session context window" class="flex flex-col gap-1.5">
      <SectionLabel as="h3">Session &amp; Context</SectionLabel>
      <div class="rounded-card border border-card-line bg-card px-2.5 py-2">
        <Show
          when={local.session}
          fallback={
            <div class="flex flex-col gap-1.5">
              <p class="text-meta">Draft thread — send a prompt to start tracking tokens.</p>
              <Show
                when={
                  local.estimatedPromptTokens > 0 ||
                  (local.activeSkillsCount ?? 0) > 0 ||
                  (local.activeMCPCount ?? 0) > 0
                }
              >
                <div class="flex flex-wrap items-center gap-2 border-t border-line-subtle pt-1.5 text-code tabular-nums text-muted">
                  <Show when={local.estimatedPromptTokens > 0}>
                    <span>~{formatCompactTokens(local.estimatedPromptTokens)} scoped</span>
                  </Show>
                  <Show when={(local.activeSkillsCount ?? 0) > 0}>
                    <span>{local.activeSkillsCount} skills</span>
                  </Show>
                  <Show when={(local.activeMCPCount ?? 0) > 0}>
                    <span>{local.activeMCPCount} MCP</span>
                  </Show>
                </div>
              </Show>
            </div>
          }
        >
          {(sess) => (
            <div class="flex flex-col gap-2.5">
              <div class="flex flex-wrap items-center gap-1">
                <Badge variant={providerBadgeVariant(sess().provider)}>{sess().provider}</Badge>
                <TruncateTip title={sess().model} triggerClass="inline-flex max-w-40">
                  <Badge variant="neutral" class="max-w-40 truncate font-mono">
                    {sess().model}
                  </Badge>
                </TruncateTip>
                <Show when={(sess().agent ?? '') !== ''}>
                  <Badge variant="neutral">{sess().agent}</Badge>
                </Show>
                <Show when={(sess().thinking_level ?? '') !== ''}>
                  <Badge variant="neutral">{sess().thinking_level}</Badge>
                </Show>
                <Show when={(sess().access_mode ?? '') !== ''}>
                  <Badge variant="neutral">{sess().access_mode}</Badge>
                </Show>
                <Show when={sess().provider_session_id !== ''}>
                  <IconButton
                    icon="i-mdi-content-copy"
                    label={`Copy session ID: ${sess().provider_session_id}`}
                    size="sm"
                    onClick={() => copyProviderSessionId(sess().provider_session_id)}
                  />
                </Show>
              </div>

              <div class="flex flex-col gap-1">
                <div class="flex items-center justify-between text-meta">
                  <span>{summary().isEstimated ? 'Context (est.)' : 'Context window'}</span>
                  <span class="font-mono tabular-nums tnum text-fg">
                    {summary().isEstimated ? '~' : ''}
                    {formatCompactTokens(summary().contextUsed)} /{' '}
                    {formatCompactTokens(summary().contextLimit)} ({summary().fillPct}%)
                  </span>
                </div>
                <Show
                  when={segmentShares()}
                  fallback={
                    <Progress
                      value={Math.max(summary().fillPct, summary().contextUsed > 0 ? 4 : 0)}
                      max={100}
                      tone={progressTone()}
                      aria-label="Context usage"
                      aria-valuetext={`${summary().fillPct}% of ${formatCompactTokens(summary().contextLimit)} context used`}
                    />
                  }
                >
                  {(shares) => (
                    <div
                      role="progressbar"
                      aria-label="Context usage breakdown"
                      aria-valuemin={0}
                      aria-valuemax={100}
                      aria-valuenow={summary().fillPct}
                      aria-valuetext={`${summary().fillPct}% of ${formatCompactTokens(summary().contextLimit)} context used`}
                      class="flex h-1.5 w-full overflow-hidden rounded-pill bg-panel ring-1 ring-line-subtle"
                    >
                      <Show when={shares().inputPct > 0}>
                        <div
                          class="h-full bg-accent transition-[width] duration-base"
                          style={{ width: `${shares().inputPct}%` }}
                        />
                      </Show>
                      <Show when={shares().cacheReadPct > 0}>
                        <div
                          class="h-full bg-success transition-[width] duration-base"
                          style={{ width: `${shares().cacheReadPct}%` }}
                        />
                      </Show>
                      <Show when={shares().cacheWritePct > 0}>
                        <div
                          class="h-full bg-purple transition-[width] duration-base"
                          style={{ width: `${shares().cacheWritePct}%` }}
                        />
                      </Show>
                    </div>
                  )}
                </Show>
                <Show
                  when={
                    !summary().isEstimated &&
                    (summary().lastCacheRead > 0 || summary().lastCacheWrite > 0)
                  }
                >
                  <div class="flex flex-wrap items-center gap-x-2.5 gap-y-0.5 text-code tabular-nums text-muted">
                    <span class="inline-flex items-center gap-1">
                      <span class="size-1.5 rounded-pill bg-accent" aria-hidden="true" />
                      in {formatCompactTokens(summary().lastInput)}
                    </span>
                    <Show when={summary().lastCacheRead > 0}>
                      <span class="inline-flex items-center gap-1">
                        <span class="size-1.5 rounded-pill bg-success" aria-hidden="true" />
                        cache {formatCompactTokens(summary().lastCacheRead)}
                      </span>
                    </Show>
                    <Show when={summary().lastCacheWrite > 0}>
                      <span class="inline-flex items-center gap-1">
                        <span class="size-1.5 rounded-pill bg-purple" aria-hidden="true" />
                        write {formatCompactTokens(summary().lastCacheWrite)}
                      </span>
                    </Show>
                  </div>
                </Show>
                <Show when={summary().fillPct >= 80}>
                  <p
                    class={cn(
                      'text-meta',
                      summary().fillPct >= 90 ? 'text-danger' : 'text-warning',
                    )}
                  >
                    {formatAutoCompactHint(sess().auto_compact_threshold)}
                  </p>
                </Show>
                <Show
                  when={
                    local.session !== null &&
                    local.onCompact !== undefined &&
                    (summary().fillPct >= 65 || local.messageCount >= 4)
                  }
                >
                  <Show
                    when={local.supportsNativeCompact !== false}
                    fallback={
                      <FastTip
                        label="This provider has no native /compact command. Resets the provider session and replays recent turns."
                        triggerClass="inline-flex w-full"
                      >
                        <Button
                          type="button"
                          variant="secondary"
                          size="sm"
                          disabled={local.compacting === true}
                          onClick={() => local.onCompact?.()}
                          class="w-full"
                        >
                          <span class="i-mdi-refresh size-4" aria-hidden="true" />
                          <span>
                            {local.compacting === true ? 'Compacting…' : 'Reset & replay context'}
                          </span>
                        </Button>
                      </FastTip>
                    }
                  >
                    <Button
                      type="button"
                      variant={summary().fillPct >= 80 ? 'primary' : 'secondary'}
                      size="sm"
                      disabled={local.compacting === true}
                      onClick={() => local.onCompact?.()}
                      class="w-full"
                    >
                      <span class="i-mdi-compress size-4" aria-hidden="true" />
                      <span>{local.compacting === true ? 'Compacting…' : 'Compact context'}</span>
                    </Button>
                  </Show>
                </Show>
              </div>

              <div class="grid grid-cols-2 gap-x-3 gap-y-1 border-t border-line-subtle pt-2 text-dense">
                <div class="flex items-center justify-between gap-1">
                  <span class="text-muted">Input</span>
                  <span class="font-mono tabular-nums tnum text-fg">
                    {formatCompactTokens(summary().totalIn)}
                  </span>
                </div>
                <div class="flex items-center justify-between gap-1">
                  <span class="text-muted">Output</span>
                  <span class="font-mono tabular-nums tnum text-fg">
                    {formatCompactTokens(summary().totalOut)}
                  </span>
                </div>
                <div class="flex items-center justify-between gap-1">
                  <span class="text-muted">Reasoning</span>
                  <span class="font-mono tabular-nums tnum text-fg">
                    {summary().totalReasoning > 0
                      ? formatCompactTokens(summary().totalReasoning)
                      : '—'}
                  </span>
                </div>
                <div class="flex items-center justify-between gap-1">
                  <span class="text-muted">Cache read</span>
                  <span class="font-mono tabular-nums tnum text-fg">
                    {summary().totalCacheRead > 0
                      ? formatCompactTokens(summary().totalCacheRead)
                      : '—'}
                  </span>
                </div>
                <div class="flex items-center justify-between gap-1">
                  <span class="text-muted">Cache hit</span>
                  <span class="font-mono tabular-nums tnum text-fg">
                    {summary().cacheHitPct !== null ? `${summary().cacheHitPct}%` : '—'}
                  </span>
                </div>
                <div class="flex items-center justify-between gap-1">
                  <span class="text-muted">Cost</span>
                  <span class="font-mono tabular-nums tnum text-fg">
                    {formatUsdCost(summary().costUSD)}
                  </span>
                </div>
                <div class="flex items-center justify-between gap-1">
                  <span class="text-muted">Messages</span>
                  <span class="font-mono tabular-nums tnum text-fg">
                    {local.messageCount}
                    <Show when={summary().userMessages > 0 || summary().assistantMessages > 0}>
                      <span class="text-muted">
                        {' '}
                        ({summary().userMessages}u/{summary().assistantMessages}a)
                      </span>
                    </Show>
                  </span>
                </div>
                <div class="flex items-center justify-between gap-1">
                  <span class="text-muted">Max out</span>
                  <span class="font-mono tabular-nums tnum text-fg">
                    {formatCompactTokens(summary().maxOutput)}
                  </span>
                </div>
              </div>

              <div class="flex flex-wrap items-center gap-x-2.5 gap-y-0.5 border-t border-line-subtle pt-1.5 text-code tabular-nums text-muted">
                <span>Msgs ~{formatCompactTokens(summary().messagesEstTokens)}</span>
                <Show when={summary().scopedContextEstTokens > 0}>
                  <span>Scope ~{formatCompactTokens(summary().scopedContextEstTokens)}</span>
                </Show>
                <Show when={(local.filesCount ?? 0) > 0}>
                  <span>{local.filesCount} files</span>
                </Show>
                <Show when={summary().toolEventsCount > 0}>
                  <span>{summary().toolEventsCount} tool calls</span>
                </Show>
                <Show when={(local.activeSkillsCount ?? 0) > 0 || (local.activeMCPCount ?? 0) > 0}>
                  <span>
                    {local.activeSkillsCount ?? 0} skills · {local.activeMCPCount ?? 0} MCP
                  </span>
                </Show>
              </div>
            </div>
          )}
        </Show>
      </div>
    </section>
  );
}
