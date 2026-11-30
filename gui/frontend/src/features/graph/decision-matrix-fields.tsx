import { For, Show, splitProps, type JSX } from 'solid-js';
import { RowButton } from '../../components/ui/row-button';
import { Input } from '../../components/ui/input';
import { Textarea } from '../../components/ui/textarea';
import { cn } from '../../lib/utils';
import {
  DEFAULT_DECIDE_SCORE,
  type CanvasDecideCriterion,
  type CanvasDecideOptionInput,
  type CanvasWorkingBackwards,
} from '../../types/canvas';
import { EmptyState } from '../../components/ui/empty-state';

export function WorkingBackwardsFields(props: {
  readonly wb: CanvasWorkingBackwards;
  readonly onChange: (next: CanvasWorkingBackwards) => void;
}): JSX.Element {
  const [local] = splitProps(props, ['wb', 'onChange']);
  return (
    <div class="flex flex-col gap-1.5 rounded-control border border-warning/40 bg-warning-bg/30 p-2">
      <p class="text-body-strong text-fg">Working Backwards (required for Type-1)</p>
      <Input
        value={local.wb.customer_problem}
        onInput={(e) => local.onChange({ ...local.wb, customer_problem: e.currentTarget.value })}
        placeholder="Customer problem…"
        aria-label="Customer problem"
        class="h-8 text-body"
      />
      <Textarea
        value={local.wb.press_release}
        onInput={(e) => local.onChange({ ...local.wb, press_release: e.currentTarget.value })}
        placeholder="Press release headline & outcome…"
        aria-label="Press release"
        class="min-h-14 text-body"
      />
      <Input
        value={local.wb.faq_risks}
        onInput={(e) => local.onChange({ ...local.wb, faq_risks: e.currentTarget.value })}
        placeholder="FAQ & key risks…"
        aria-label="FAQ and risks"
        class="h-8 text-body"
      />
      <Input
        value={local.wb.reversal_cost}
        onInput={(e) => local.onChange({ ...local.wb, reversal_cost: e.currentTarget.value })}
        placeholder="Reversal cost…"
        aria-label="Reversal cost"
        class="h-8 text-body"
      />
    </div>
  );
}

export function DecisionMatrixList(props: {
  readonly options: readonly CanvasDecideOptionInput[];
  readonly criteria: readonly CanvasDecideCriterion[];
  readonly totalsByBranch: ReadonlyMap<string, number>;
  readonly selectedBranchId: string;
  readonly onSelectBranch: (branchId: string) => void;
  readonly onScoreChange: (branchId: string, critName: string, raw: string) => void;
}): JSX.Element {
  const [local] = splitProps(props, [
    'options',
    'criteria',
    'totalsByBranch',
    'selectedBranchId',
    'onSelectBranch',
    'onScoreChange',
  ]);
  return (
    <Show
      when={local.options.length > 0}
      fallback={
        <EmptyState variant="compact" title="No active branches on this board to score yet" />
      }
    >
      <div class="flex flex-col gap-2">
        <For each={local.options}>
          {(opt) => {
            const total = (): number => local.totalsByBranch.get(opt.branch_id) ?? 0;
            const picked = (): boolean => local.selectedBranchId === opt.branch_id;
            return (
              <div
                class={cn(
                  'rounded-control border px-2 py-1.5',
                  picked() ? 'border-accent bg-accent/8' : 'border-line bg-base/40',
                )}
              >
                <div class="mb-1.5 flex items-center justify-between gap-2">
                  <RowButton
                    onClick={() => local.onSelectBranch(opt.branch_id)}
                    class="min-w-0 flex-1 cursor-pointer gap-1.5"
                  >
                    <span
                      class={cn(
                        picked()
                          ? 'i-mdi-radiobox-marked text-accent-text'
                          : 'i-mdi-radiobox-blank text-muted',
                        'size-4 shrink-0',
                      )}
                      aria-hidden="true"
                    />
                    <span class="truncate text-body-strong text-fg">{opt.label}</span>
                  </RowButton>
                  <span class="text-code font-semibold tabular-nums text-fg">
                    {total().toFixed(2)}
                  </span>
                </div>
                <div class="grid grid-cols-1 gap-1">
                  <For each={local.criteria}>
                    {(crit) => (
                      <div class="flex items-center justify-between gap-2">
                        <span class="truncate text-meta">{crit.name}</span>
                        <Input
                          type="number"
                          min="1"
                          max="5"
                          step="0.5"
                          value={String(opt.scores[crit.name] ?? DEFAULT_DECIDE_SCORE)}
                          onInput={(e) =>
                            local.onScoreChange(opt.branch_id, crit.name, e.currentTarget.value)
                          }
                          aria-label={`${opt.label} ${crit.name} score`}
                          class="h-7 w-16 text-right text-code tabular-nums"
                        />
                      </div>
                    )}
                  </For>
                </div>
              </div>
            );
          }}
        </For>
      </div>
    </Show>
  );
}
