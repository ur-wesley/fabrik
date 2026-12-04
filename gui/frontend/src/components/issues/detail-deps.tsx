import { type JSX, For, Show } from 'solid-js';
import { Button } from '../../components/ui/button';
import { FastTip } from '../../components/ui/action-tooltip';
import { Input } from '../../components/ui/input';
import { SelectField } from '../../components/ui/select';
import { DepCard, SectionTitle } from './detail-sections';
import { canSubmitDep, type DepKind } from './detail-helpers';
import type { DepNode } from '../../types/issue';
import { Spinner } from '../../components/ui/spinner';
import { EmptyState } from '../../components/ui/empty-state';

export interface DetailDepsProps {
  readonly blockers: readonly DepNode[];
  readonly dependents: readonly DepNode[];
  readonly depTarget: string;
  readonly depKind: DepKind;
  readonly depBusy: boolean;
  readonly depError: string | null;
  readonly onTargetChange: (value: string) => void;
  readonly onKindChange: (kind: DepKind) => void;
  readonly onAdd: () => void;
  readonly onOpen: (id: string) => void;
}

/** egui dependency_section parity: blockers + outgoing + add row. */
export function DetailDeps(props: DetailDepsProps): JSX.Element {
  return (
    <div class="flex flex-col gap-4">
      <div>
        <SectionTitle
          quiet
          icon="i-mdi-link"
          label="Dependencies & blockers"
          count={props.blockers.length}
        />
        <div class="max-h-48 space-y-1.5 overflow-y-auto pr-1">
          <For each={props.blockers}>{(dep) => <DepCard dep={dep} onOpen={props.onOpen} />}</For>
          <Show when={props.blockers.length === 0}>
            <EmptyState variant="compact" title="No blocking dependencies" />
          </Show>
        </div>
        <div class="mt-2 flex items-center gap-2">
          <Input
            placeholder="Blocker id (f-…) — Enter to add"
            aria-label="Blocker issue id"
            value={props.depTarget}
            onInput={(e) => props.onTargetChange(e.currentTarget.value)}
            onKeyDown={(e) => {
              if (e.key === 'Enter') {
                e.preventDefault();
                props.onAdd();
              }
            }}
            class="h-7 text-body"
            disabled={props.depBusy}
          />
          <SelectField
            value={props.depKind}
            onChange={(next) => props.onKindChange(next === 'relates' ? 'relates' : 'blocks')}
            aria-label="Dependency kind"
            title="Dependency kind"
            options={[
              { value: 'blocks', label: 'blocks' },
              { value: 'relates', label: 'relates' },
            ]}
            class="h-7 w-28 shrink-0 px-2 text-body"
          />
          <FastTip
            label="Add dependency"
            disabled={!canSubmitDep(props.depTarget, props.depBusy)}
            triggerClass="shrink-0"
          >
            <Button
              size="sm"
              variant="secondary"
              onClick={() => props.onAdd()}
              disabled={!canSubmitDep(props.depTarget, props.depBusy)}
              class="h-7 shrink-0 text-body"
            >
              <Show when={props.depBusy} fallback={<span>Add</span>}>
                <Spinner size="sm" />
              </Show>
            </Button>
          </FastTip>
        </div>
        <Show when={props.depError !== null}>
          <p role="alert" class="mt-1 text-meta text-danger">
            {props.depError ?? ''}
          </p>
        </Show>
        <p class="mt-1 text-meta text-muted">
          `fabrik issue dep {'<blocked>'} {'<blocker>'} --kind blocks|relates`
        </p>
      </div>

      <div>
        <SectionTitle
          quiet
          icon="i-mdi-comment-text-outline"
          label="Blocks (outgoing)"
          count={props.dependents.length}
        />
        <div class="max-h-48 space-y-1.5 overflow-y-auto pr-1">
          <For each={props.dependents}>{(dep) => <DepCard dep={dep} onOpen={props.onOpen} />}</For>
          <Show when={props.dependents.length === 0}>
            <EmptyState variant="compact" title="No issues blocked by this" />
          </Show>
        </div>
      </div>
    </div>
  );
}
