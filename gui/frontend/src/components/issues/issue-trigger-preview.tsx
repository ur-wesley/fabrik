import { For, Show, type JSX } from 'solid-js';
import type { DeliveryMode, IssueTriggerPreview } from '../../lib/api';
import { deliveryOptionsForTarget, parseDeliveryMode } from '../../lib/api';
import { toneDotClass } from '../../lib/status-tone';
import { cn } from '../../lib/utils';
import { Checkbox } from '../ui/checkbox';
import { FastTip } from '../ui/action-tooltip';
import { SelectField } from '../ui/select';

export interface TriggerDeliveryState {
  readonly skipped: boolean;
  readonly mode: DeliveryMode;
}

export interface IssueTriggerPreviewProps {
  readonly preview: IssueTriggerPreview | null;
  readonly loading?: boolean;
  readonly states: ReadonlyMap<string, TriggerDeliveryState>;
  readonly onToggleSkip: (targetId: string, skipped: boolean) => void;
  readonly onDeliveryChange: (targetId: string, mode: DeliveryMode) => void;
}

function targetKey(kind: string, id: string, slug: string): string {
  return `${kind}:${id !== '' ? id : slug}`;
}

export function triggerStateKey(kind: string, id: string, slug: string): string {
  return targetKey(kind, id, slug);
}

/**
 * Trigger Preview strip: who a comment will wake, per-target skip
 * checkboxes, and a delivery-mode selector when the target is running.
 */
export function IssueTriggerPreview(props: IssueTriggerPreviewProps): JSX.Element {
  return (
    <Show when={props.preview !== null || props.loading === true}>
      <div
        class="flex flex-col gap-1.5 rounded-card border border-line-subtle bg-sunken px-2 py-1.5"
        data-testid="trigger-preview"
      >
        <Show
          when={props.loading === true}
          fallback={
            <Show
              when={(props.preview?.targets ?? []).length > 0}
              fallback={<p class="text-meta text-muted">No agent will wake — posts as a note.</p>}
            >
              <p class="text-meta text-muted">This comment will wake:</p>
              <For each={props.preview?.targets ?? []}>
                {(target) => {
                  const key = (): string => targetKey(target.kind, target.id, target.slug);
                  const state = (): TriggerDeliveryState =>
                    props.states.get(key()) ?? { skipped: false, mode: 'queued' };
                  const options = () => deliveryOptionsForTarget(target);
                  return (
                    <div class="flex items-center gap-2">
                      <FastTip
                        label={state().skipped ? 'Include this target' : 'Skip this target'}
                        triggerClass="shrink-0"
                      >
                        <Checkbox
                          aria-label={`Wake ${target.slug}`}
                          checked={!state().skipped}
                          onChange={(checked) => props.onToggleSkip(key(), !checked)}
                        />
                      </FastTip>
                      <span
                        class={cn(
                          'size-1.5 shrink-0 rounded-pill',
                          toneDotClass(target.available ? 'success' : 'neutral'),
                        )}
                        aria-hidden="true"
                      />
                      <span
                        class={cn(
                          'min-w-0 flex-1 truncate text-body text-fg',
                          state().skipped && 'line-through text-muted',
                        )}
                      >
                        @{target.slug}
                        <span class="text-muted"> · {target.reason}</span>
                      </span>
                      <Show when={(target.active_job_id ?? '') !== '' && !state().skipped}>
                        <SelectField
                          aria-label={`Delivery for ${target.slug}`}
                          title="How to deliver while the target is running"
                          value={state().mode}
                          onChange={(next) =>
                            props.onDeliveryChange(key(), parseDeliveryMode(next))
                          }
                          options={options().map((o) => ({ value: o.value, label: o.label }))}
                          class="h-6 max-w-44 px-1.5 text-meta"
                        />
                      </Show>
                    </div>
                  );
                }}
              </For>
            </Show>
          }
        >
          <p class="text-meta italic text-muted">Resolving triggers…</p>
        </Show>
      </div>
    </Show>
  );
}
