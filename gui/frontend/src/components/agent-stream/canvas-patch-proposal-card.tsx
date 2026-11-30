import { Show, createEffect, createSignal, splitProps, type JSX } from 'solid-js';
import { Button } from '../../components/ui/button';
import { EntityChip } from '../entity-links';
import { TruncateTip } from '../ui/action-tooltip';
import {
  extractCreatedEntitiesFromText,
  parseEntityId,
  type AppEntityRef,
} from '../../lib/entity-links';
import { cn } from '../../lib/utils';
import { Spinner } from '../ui/spinner';

export interface CanvasPatchProposalCardProps {
  readonly eventId: string;
  readonly patchOp?: string;
  readonly label?: string;
  readonly body: string;
  readonly rawPatchJSON: string;
  readonly applied?: boolean;
  readonly disabled?: boolean;
  readonly onApply?: (rawPatchJSON: string, eventId: string) => Promise<string | null>;
  readonly onRefine?: (prompt: string) => void;
}

function opLabel(op: string | undefined): string {
  const clean = (op ?? '').trim().toLowerCase();
  if (clean === '') {
    return 'Canvas Patch';
  }
  return `Patch · ${clean}`;
}

/**
 * Interactive proposal card for streamed ACP canvas patch events (`create`,
 * `split`, `update`, `link`, etc.). Flat `bg-card border-card-line` surface.
 */
function applyButtonIconClass(applied: boolean | undefined): string {
  return applied === true ? 'i-mdi-check' : 'i-mdi-check-circle-outline';
}

export function CanvasPatchProposalCard(props: CanvasPatchProposalCardProps): JSX.Element {
  const [local] = splitProps(props, [
    'eventId',
    'patchOp',
    'label',
    'body',
    'rawPatchJSON',
    'applied',
    'disabled',
    'onApply',
    'onRefine',
  ]);
  const [applying, setApplying] = createSignal(false);
  const [createdRef, setCreatedRef] = createSignal<AppEntityRef | null>(null);

  createEffect(() => {
    if (local.applied !== true || createdRef() !== null) {
      return;
    }
    const fromPatch = extractCreatedEntitiesFromText('canvas_patch', local.rawPatchJSON);
    const first = fromPatch[0];
    if (first !== undefined) {
      setCreatedRef(first);
    }
  });

  const handleApply = (): void => {
    if (local.onApply === undefined || local.applied === true || applying()) {
      return;
    }
    setApplying(true);
    void local
      .onApply(local.rawPatchJSON, local.eventId)
      .then((createdId) => {
        if (createdId !== null && createdId.trim() !== '') {
          const ref = parseEntityId(createdId.trim());
          if (ref !== null) {
            setCreatedRef(ref);
          }
        }
      })
      .finally(() => {
        setApplying(false);
      });
  };

  const handleRefine = (): void => {
    const title = (local.label ?? '').trim();
    const hint = title !== '' ? title : opLabel(local.patchOp);
    local.onRefine?.(`Refine "${hint}": `);
  };

  return (
    <div
      data-patch-event-id={local.eventId}
      class="flex flex-col gap-1.5 rounded-card border border-card-line bg-card p-2.5 text-card-fg"
    >
      <div class="flex items-center gap-2">
        <span class="i-mdi-vector-polyline-edit size-4 shrink-0 text-accent" aria-hidden="true" />
        <span class="min-w-0 flex-1 truncate text-meta font-semibold text-fg">
          <TruncateTip
            title={local.label?.trim() || opLabel(local.patchOp)}
            triggerClass="block truncate"
          >
            {local.label?.trim() || opLabel(local.patchOp)}
          </TruncateTip>
        </span>
        <span class="shrink-0 rounded-pill border border-line bg-panel px-1.5 py-px text-code text-muted">
          {local.patchOp ?? 'patch'}
        </span>
      </div>
      <Show when={local.body.trim() !== ''}>
        <p class="whitespace-pre-wrap break-words text-meta leading-relaxed text-muted">
          {local.body}
        </p>
      </Show>
      <Show when={createdRef()}>{(item) => <EntityChip entity={item()} class="max-w-full" />}</Show>
      <div class="flex flex-wrap items-center gap-1.5 pt-0.5">
        <Show when={local.onApply !== undefined}>
          <Button
            variant={local.applied === true ? 'secondary' : 'primary'}
            size="sm"
            disabled={local.applied === true || local.disabled === true || applying()}
            onClick={handleApply}
          >
            <Show when={!applying()} fallback={<Spinner size="sm" />}>
              <span
                class={cn('size-3.5', applyButtonIconClass(local.applied))}
                aria-hidden="true"
              />
            </Show>
            <span>{local.applied === true ? 'Applied to Canvas' : 'Apply to Canvas'}</span>
          </Button>
        </Show>
        <Show when={local.onRefine !== undefined}>
          <Button
            variant="secondary"
            size="sm"
            disabled={local.disabled === true || applying()}
            onClick={handleRefine}
          >
            <span class="i-mdi-reply size-3.5" aria-hidden="true" />
            <span>Refine</span>
          </Button>
        </Show>
      </div>
    </div>
  );
}
