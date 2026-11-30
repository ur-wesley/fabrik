import { For, type JSX, Show } from 'solid-js';
import { Button } from '../../components/ui/button';
import { Input } from '../../components/ui/input';
import { FastTip } from '../../components/ui/action-tooltip';
import { Badge } from '../../components/ui/badge';
import { EmptyState } from '../../components/ui/empty-state';
import { cn } from '../../lib/utils';
import type { Issue, LaneKey } from '../../types/issue';
import { IssueCard } from './issue-card';
import type { LaneConfig } from './board-model';

export interface KanbanLaneColumnProps {
  readonly lane: LaneConfig;
  readonly issues: readonly Issue[];
  readonly collapsed: boolean;
  readonly readyIds: ReadonlySet<string>;
  readonly selectedId: string | null;
  readonly quickDraft: string;
  readonly quickBusy: boolean;
  readonly onToggleCollapse: (key: LaneKey) => void;
  readonly onQuickDraftChange: (value: string) => void;
  readonly onQuickCreate: (lane: 'backlog' | 'ready') => void;
  readonly onSelectIssue: (id: string) => void;
}

export function KanbanLaneColumn(props: KanbanLaneColumnProps): JSX.Element {
  return (
    <Show
      when={props.collapsed}
      fallback={
        <div class="flex min-h-0 min-w-0 flex-col">
          <FastTip label={`Collapse ${props.lane.label}`} triggerClass="w-full">
            <Button
              variant="ghost"
              size="sm"
              aria-label={`Collapse ${props.lane.label}`}
              aria-expanded={true}
              onClick={() => props.onToggleCollapse(props.lane.key)}
              class="h-7 w-full shrink-0 justify-start gap-1.5 px-1.5 text-left"
            >
              <span class={cn('size-1.5 rounded-pill', props.lane.dotColor)} aria-hidden="true" />
              <h3 class="m-0 text-label leading-none">{props.lane.label}</h3>
              <Badge variant="neutral" class="ml-auto tabular-nums">
                {props.issues.length}
              </Badge>
              <span class="i-mdi-chevron-up size-3.5 opacity-60" aria-hidden="true" />
            </Button>
          </FastTip>
          <Show when={props.lane.key === 'backlog' || props.lane.key === 'ready'}>
            <form
              class="mt-1 flex gap-1 pr-1"
              onSubmit={(e) => {
                e.preventDefault();
                if (props.lane.key === 'backlog' || props.lane.key === 'ready') {
                  props.onQuickCreate(props.lane.key);
                }
              }}
            >
              <Input
                aria-label={`Quick add to ${props.lane.label}`}
                placeholder={
                  props.lane.key === 'backlog'
                    ? '+ Quick feature/idea (Enter)…'
                    : '+ Quick agent task (Enter)…'
                }
                value={props.quickDraft}
                disabled={props.quickBusy}
                onInput={(e) => props.onQuickDraftChange(e.currentTarget.value)}
                class="h-7 flex-1 text-body"
              />
            </form>
          </Show>
          <div class="space-y-1.5 overflow-y-auto grow pr-1 pt-1.5 min-h-0">
            <For each={props.issues}>
              {(issue) => (
                <IssueCard
                  issue={issue}
                  isReady={props.readyIds.has(issue.id)}
                  isSelected={props.selectedId === issue.id}
                  onSelect={props.onSelectIssue}
                />
              )}
            </For>
            <Show when={props.issues.length === 0}>
              <EmptyState variant="compact" title="No issues" />
            </Show>
          </div>
        </div>
      }
    >
      <FastTip label={`${props.lane.label} — expand`}>
        <Button
          variant="ghost"
          size="sm"
          aria-label={`Expand ${props.lane.label}`}
          aria-expanded={false}
          onClick={() => props.onToggleCollapse(props.lane.key)}
          class="flex h-auto w-9 flex-col items-center gap-2 rounded-floating border border-line bg-panel/40 px-0 py-2"
        >
          <span class={cn('size-2 rounded-pill', props.lane.dotColor)} aria-hidden="true" />
          <span class={cn(props.lane.icon, 'size-4 text-muted')} aria-hidden="true" />
          <Badge variant="neutral" class="tabular-nums">
            {props.issues.length}
          </Badge>
          <span class="i-mdi-chevron-down size-4 text-muted" aria-hidden="true" />
          <span class="text-meta text-muted" style={{ 'writing-mode': 'vertical-rl' }}>
            {props.lane.label}
          </span>
        </Button>
      </FastTip>
    </Show>
  );
}
