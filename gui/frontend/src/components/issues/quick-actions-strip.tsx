import { For, Show, type JSX } from 'solid-js';
import type { QuickAction } from '../../lib/api';
import { Button } from '../ui/button';
import { FastTip } from '../ui/action-tooltip';
import { SectionTitle } from './detail-sections';
import { Spinner } from '../ui/spinner';

export interface QuickActionsStripProps {
  readonly actions: readonly QuickAction[];
  readonly loading?: boolean;
  readonly busyActionId?: string | null;
  readonly compact?: boolean;
  readonly onRun: (actionId: string) => void;
}

function actionTargetLabel(action: QuickAction): string {
  if (action.target_type === 'agent' && action.target_id !== '') return `@${action.target_id}`;
  if (action.target_type === 'squad' && action.target_id !== '') return `@${action.target_id}`;
  return 'prompt';
}

/** 1-click saved agent prompt buttons for an issue. */
export function QuickActionsStrip(props: QuickActionsStripProps): JSX.Element {
  return (
    <Show when={props.loading === true || props.actions.length > 0}>
      <div data-testid="quick-actions-strip">
        <Show when={props.compact !== true}>
          <SectionTitle quiet icon="i-mdi-lightning-bolt-outline" label="Quick Actions" />
        </Show>
        <Show
          when={props.loading !== true}
          fallback={
            <span class="flex items-center gap-1.5 text-meta text-muted">
              <Spinner size="xs" />
              <span>Loading quick actions…</span>
            </span>
          }
        >
          <div class="flex flex-wrap gap-1">
            <For each={props.actions}>
              {(action) => (
                <FastTip
                  label={`${action.name} · ${actionTargetLabel(action)}`}
                  triggerClass="inline-flex"
                >
                  <Button
                    variant="secondary"
                    size="sm"
                    disabled={props.busyActionId !== undefined && props.busyActionId !== null}
                    onClick={() => props.onRun(action.id)}
                    class="h-6 gap-1 px-1.5 text-meta"
                    aria-label={`Run quick action ${action.name}`}
                  >
                    <Show
                      when={props.busyActionId === action.id}
                      fallback={<span class="i-mdi-lightning-bolt size-3" aria-hidden="true" />}
                    >
                      <Spinner size="xs" />
                    </Show>
                    <span class="max-w-32 truncate">{action.name}</span>
                  </Button>
                </FastTip>
              )}
            </For>
          </div>
        </Show>
      </div>
    </Show>
  );
}
