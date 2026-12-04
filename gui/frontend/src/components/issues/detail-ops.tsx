import { type JSX, Show } from 'solid-js';
import { Button } from '../../components/ui/button';
import { FastTip } from '../../components/ui/action-tooltip';
import { Checkbox } from '../../components/ui/checkbox';
import { Input } from '../../components/ui/input';
import { Disclosure } from '../../components/ui/collapsible';
import { FormField } from '../../components/ui/form-field';
import { SectionTitle } from './detail-sections';
import { Spinner } from '../../components/ui/spinner';

export interface DetailOpsFormProps {
  readonly status: string;
  readonly active: boolean;
  readonly closed: boolean;
  readonly by: string;
  readonly closeReason: string;
  readonly force: boolean;
  readonly busy: boolean;
  readonly error: string | null;
  readonly onByChange: (value: string) => void;
  readonly onReasonChange: (value: string) => void;
  readonly onForceChange: (value: boolean) => void;
  readonly onClaim: () => void;
  readonly onUnclaim: () => void;
  readonly onClose: () => void;
  readonly onTransition?: (status: string) => void;
}

/** Sidebar actions: claim/unclaim, quick workflow handoffs, and close. */
export function DetailOpsForm(props: DetailOpsFormProps): JSX.Element {
  return (
    <div>
      <SectionTitle quiet icon="i-mdi-cog-outline" label="Actions" />
      <div class="flex gap-1.5">
        <Show
          when={props.active}
          fallback={
            <FastTip
              label="Claim this issue"
              disabled={props.busy || props.closed}
              triggerClass="flex-1"
            >
              <Button
                size="sm"
                variant="secondary"
                onClick={() => props.onClaim()}
                disabled={props.busy || props.closed}
                class="h-7 flex-1 text-body"
              >
                Claim
              </Button>
            </FastTip>
          }
        >
          <FastTip
            label="Unclaim this issue"
            disabled={props.busy || props.closed}
            triggerClass="flex-1"
          >
            <Button
              size="sm"
              variant="secondary"
              onClick={() => props.onUnclaim()}
              disabled={props.busy || props.closed}
              class="h-7 flex-1 text-body"
            >
              Unclaim
            </Button>
          </FastTip>
        </Show>
        <FastTip
          label="Close this issue"
          disabled={props.busy || props.closed}
          triggerClass="flex-1"
        >
          <Button
            size="sm"
            variant="danger"
            onClick={() => props.onClose()}
            disabled={props.busy || props.closed}
            class="h-7 flex-1 text-body"
          >
            Close
          </Button>
        </FastTip>
      </div>
      <Show when={props.onTransition !== undefined && !props.closed}>
        <div class="mt-1.5 flex gap-1">
          <Show when={props.status === 'backlog'}>
            <FastTip
              label="Promote from Backlog to Ready (Open)"
              disabled={props.busy}
              triggerClass="flex-1"
            >
              <Button
                size="sm"
                variant="outline"
                onClick={() => props.onTransition?.('open')}
                disabled={props.busy}
                class="h-7 flex-1 text-body"
              >
                Promote
              </Button>
            </FastTip>
          </Show>
          <Show when={props.status !== 'in_review'}>
            <FastTip label="Move to In Review" disabled={props.busy} triggerClass="flex-1">
              <Button
                size="sm"
                variant="outline"
                onClick={() => props.onTransition?.('in_review')}
                disabled={props.busy}
                class="h-7 flex-1 text-body"
              >
                Review
              </Button>
            </FastTip>
          </Show>
          <Show when={props.status !== 'needs_testing'}>
            <FastTip label="Move to Needs Testing" disabled={props.busy} triggerClass="flex-1">
              <Button
                size="sm"
                variant="outline"
                onClick={() => props.onTransition?.('needs_testing')}
                disabled={props.busy}
                class="h-7 flex-1 text-body"
              >
                Testing
              </Button>
            </FastTip>
          </Show>
        </div>
      </Show>
      <Show when={props.busy}>
        <p class="mt-1.5 flex items-center gap-1.5 text-meta italic text-muted">
          <Spinner size="sm" />
          Working…
        </p>
      </Show>
      <Disclosure summary="Advanced" class="mt-1.5" summaryClass="text-meta text-muted">
        <div class="mt-1.5 space-y-1.5">
          <FormField label="by" for="detail-ops-by">
            <Input
              id="detail-ops-by"
              placeholder="fabrik"
              aria-label="Operator name"
              value={props.by}
              onInput={(e) => props.onByChange(e.currentTarget.value)}
              class="h-7 text-body"
              disabled={props.busy}
            />
          </FormField>
          <FormField label="reason" for="detail-ops-reason">
            <Input
              id="detail-ops-reason"
              placeholder="close reason — --reason …"
              aria-label="Close reason"
              value={props.closeReason}
              onInput={(e) => props.onReasonChange(e.currentTarget.value)}
              class="h-7 text-body"
              disabled={props.busy}
            />
          </FormField>
          <Checkbox
            size="sm"
            checked={props.force}
            onChange={(next) => props.onForceChange(next)}
            disabled={props.busy}
            aria-label="Force close"
            class="text-pop-fg"
            label="force"
          />
        </div>
      </Disclosure>
      <Show when={props.error !== null}>
        <p role="alert" class="mt-1 text-meta text-danger">
          {props.error ?? ''}
        </p>
      </Show>
    </div>
  );
}
