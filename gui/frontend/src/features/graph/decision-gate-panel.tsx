import { For, Show, createEffect, createMemo, createSignal, splitProps, type JSX } from 'solid-js';
import { toast } from 'solid-sonner';
import { FastTip } from '../../components/ui/action-tooltip';
import { Badge } from '../../components/ui/badge';
import { Button } from '../../components/ui/button';
import { RowButton } from '../../components/ui/row-button';
import { Input } from '../../components/ui/input';
import { SelectField } from '../../components/ui/select';
import {
  DEFAULT_DECIDE_CRITERIA,
  blastRadiusSignalsHint,
  clampDecideScore,
  emptyWorkingBackwards,
  parseStoredCriteria,
  parseWorkingBackwards,
  type CanvasBranch,
  type CanvasDecideClassifyOut,
  type CanvasDecideCriterion,
  type CanvasDecideOptionInput,
  type CanvasDecision,
  type CanvasThought,
  type CanvasWorkingBackwards,
} from '../../types/canvas';
import { buildDecisionOptions, weightedOptionTotal } from './decision-gate-helpers';
import { createBranchesLoaderMachine, createDecisionGateMachine } from './decision-gate-machine';
import { DecisionMatrixList, WorkingBackwardsFields } from './decision-matrix-fields';
import { Spinner } from '../../components/ui/spinner';

export interface DecisionGatePanelProps {
  readonly thought: CanvasThought;
  readonly boardId: string;
  readonly decision: CanvasDecision | null;
  readonly defaultExpanded?: boolean;
  readonly onDecisionChange: (next: CanvasDecision | null) => void;
  readonly onDeleteDecision?: () => void;
}

const MODEL_OVERRIDE_OPTIONS: readonly { readonly value: string; readonly label: string }[] = [
  { value: '', label: 'Default model' },
  { value: 'local', label: 'local' },
  { value: 'jev', label: 'jev' },
  { value: 'gemini-decision-1', label: 'gemini-decision-1' },
] as const;

const REVERSIBILITY_OPTIONS: readonly { readonly value: string; readonly label: string }[] = [
  { value: 'type2', label: 'Type-2 (two-way door)' },
  { value: 'type1', label: 'Type-1 (one-way door)' },
] as const;

export function DecisionGatePanel(props: DecisionGatePanelProps): JSX.Element {
  const [local] = splitProps(props, [
    'thought',
    'boardId',
    'decision',
    'defaultExpanded',
    'onDecisionChange',
    'onDeleteDecision',
  ]);
  const [expanded, setExpanded] = createSignal(false);
  const [modelOverride, setModelOverride] = createSignal('');
  const [reversibility, setReversibility] = createSignal('type2');
  const [confidence, setConfidence] = createSignal(65);
  const [wb, setWb] = createSignal<CanvasWorkingBackwards>(emptyWorkingBackwards());
  const [criteria, setCriteria] =
    createSignal<readonly CanvasDecideCriterion[]>(DEFAULT_DECIDE_CRITERIA);
  const [options, setOptions] = createSignal<readonly CanvasDecideOptionInput[]>([]);
  const [selectedBranchId, setSelectedBranchId] = createSignal('');
  const [disagree, setDisagree] = createSignal('');
  const [decidedBy, setDecidedBy] = createSignal('');

  const branchesMachine = createBranchesLoaderMachine();
  const branches = (): readonly CanvasBranch[] => branchesMachine.context().data ?? [];

  const gateMachine = createDecisionGateMachine('', '', {
    onClassified: (out) => {
      setReversibility(out.classification.reversibility || 'type2');
      setConfidence(out.classification.confidence);
      const modelUsed = out.classification.signals?.model_used;
      const label = typeof modelUsed === 'string' && modelUsed !== '' ? modelUsed : 'local';
      toast.success(
        `Classified ${out.classification.reversibility} (${out.classification.confidence}%) via ${label}`,
      );
    },
    onScored: (out) => {
      const scoredOptions = out.options ?? [];
      const byBranch = new Map(scoredOptions.map((item) => [item.branch_id, item.scores]));
      setOptions((prev) =>
        prev.map((opt) => {
          const suggested = byBranch.get(opt.branch_id);
          if (suggested === undefined || suggested === null) {
            return opt;
          }
          const nextScores: Record<string, number> = { ...opt.scores };
          for (const c of criteria()) {
            const raw = suggested[c.name];
            if (typeof raw === 'number' && Number.isFinite(raw)) {
              nextScores[c.name] = clampDecideScore(Math.round(raw * 10) / 10);
            }
          }
          return { ...opt, scores: nextScores };
        }),
      );
      toast.success(`Scored ${scoredOptions.length} option(s) via ${out.model_key}`);
    },
    onSaved: (decision) => {
      local.onDecisionChange(decision);
      toast.success('Decision matrix saved');
    },
    onCommitted: (out) => {
      local.onDecisionChange(out.decision);
      const suffix =
        typeof out.memory_id === 'string' && out.memory_id !== '' ? ' · saved to memory.db' : '';
      toast.success(`Decision committed${suffix}`);
    },
    onError: (op, message) => {
      toast.error(`${op} failed: ${message}`);
    },
  });

  const classifying = (): boolean => gateMachine.status() === 'classifying';
  const scoring = (): boolean => gateMachine.status() === 'scoring';
  const saving = (): boolean => gateMachine.status() === 'saving';
  const committing = (): boolean => gateMachine.status() === 'committing';
  const classifyOut = (): CanvasDecideClassifyOut | null => gateMachine.context().classifyOut;

  createEffect(() => {
    const bid = local.boardId;
    if (bid === '') {
      branchesMachine.send({ type: 'RESET' });
      return;
    }
    branchesMachine.send({ type: 'LOAD', input: bid });
  });

  createEffect(() => {
    const rec = local.decision;
    const brList = branches();
    const parsedCrit = parseStoredCriteria(rec?.criteria_json);
    const activeCrit = parsedCrit.length > 0 ? parsedCrit : DEFAULT_DECIDE_CRITERIA;
    setCriteria(activeCrit);
    setReversibility(rec !== null && rec.reversibility !== '' ? rec.reversibility : 'type2');
    setConfidence(rec !== null ? rec.info_confidence : 65);
    setWb(parseWorkingBackwards(rec?.working_backwards_json));
    const opts = buildDecisionOptions(brList, rec?.options_json, activeCrit);
    setOptions(opts);
    const prevBranch = rec?.selected_branch_id ?? '';
    setSelectedBranchId(prevBranch !== '' ? prevBranch : (opts[0]?.branch_id ?? ''));
    setDisagree(rec?.disagree_and_commit ?? '');
    setDecidedBy(rec?.decided_by ?? '');
    if (rec !== null || Boolean(local.defaultExpanded)) {
      setExpanded(true);
    }
  });

  createEffect(() => {
    gateMachine.send({
      type: 'SYNC_TARGET',
      thoughtId: local.thought.id,
      boardId: local.boardId,
    });
  });

  const totalsByBranch = createMemo(() => {
    const crit = criteria();
    const map = new Map<string, number>();
    for (const opt of options()) {
      map.set(opt.branch_id, weightedOptionTotal(crit, opt.scores));
    }
    return map;
  });

  const runClassify = (): void => {
    gateMachine.send({ type: 'CLASSIFY', modelOverride: modelOverride() });
  };

  const runAutoScore = (): void => {
    const currentOpts = options();
    if (currentOpts.length === 0) {
      toast.error('Create at least one branch before auto-scoring.');
      return;
    }
    gateMachine.send({
      type: 'AUTO_SCORE',
      modelOverride: modelOverride(),
      options: currentOpts,
    });
  };

  const updateScore = (branchId: string, critName: string, raw: string): void => {
    const parsed = Number.parseFloat(raw);
    if (!Number.isFinite(parsed)) {
      return;
    }
    const clamped = clampDecideScore(parsed);
    setOptions((prev) =>
      prev.map((opt) =>
        opt.branch_id === branchId
          ? { ...opt, scores: { ...opt.scores, [critName]: clamped } }
          : opt,
      ),
    );
  };

  const currentMatrixPayload = () => ({
    reversibility: reversibility(),
    confidence: confidence(),
    workingBackwards: wb(),
    criteria: criteria(),
    options: options(),
  });

  const handleSave = (): void => {
    if (options().length === 0) {
      toast.error('At least one board branch is required to score a decision.');
      return;
    }
    gateMachine.send({ type: 'SAVE', matrix: currentMatrixPayload() });
  };

  const handleCommit = (): void => {
    const branchId = selectedBranchId().trim();
    if (branchId === '') {
      toast.error('Select a branch to commit.');
      return;
    }
    if (options().length === 0) {
      toast.error('At least one board branch is required to score a decision.');
      return;
    }
    gateMachine.send({
      type: 'COMMIT',
      matrix: currentMatrixPayload(),
      commit: {
        selectedBranchId: branchId,
        disagreeAndCommit: disagree().trim(),
        decidedBy: decidedBy().trim(),
      },
    });
  };

  const isCommitted = (): boolean => (local.decision?.selected_branch_id ?? '') !== '';
  const signalModelUsed = (): string => {
    const raw = classifyOut()?.classification.signals?.model_used;
    return typeof raw === 'string' ? raw : '';
  };

  return (
    <div
      class="mb-3 rounded-card border border-card-line bg-card p-2.5"
      data-testid="graph-decision-gate"
    >
      <div class="flex items-center gap-2">
        <span class="i-mdi-scale-balance size-4 shrink-0 text-muted" aria-hidden="true" />
        <RowButton
          onClick={() => setExpanded((prev) => !prev)}
          class="flex-1 cursor-pointer gap-1.5"
        >
          <span class="text-label">Decision Gate</span>
          <Badge variant={reversibility() === 'type1' ? 'warning' : 'info'}>
            {reversibility()}
          </Badge>
          <Show when={isCommitted()}>
            <Badge variant="success">Committed</Badge>
          </Show>
        </RowButton>
        <Show when={local.decision !== null && local.onDeleteDecision !== undefined}>
          <FastTip label="Delete decision">
            <Button
              type="button"
              variant="outline"
              size="sm"
              onClick={() => local.onDeleteDecision?.()}
              aria-label="Delete decision"
              class="shrink-0 hover:bg-danger-bg hover:text-danger"
            >
              <span class="i-mdi-trash-can-outline size-3.5" aria-hidden="true" />
              Delete
            </Button>
          </FastTip>
        </Show>
      </div>
      <Show when={expanded()}>
        <div class="mt-2.5 flex flex-col gap-2.5">
          <div class="flex flex-wrap items-center gap-1.5">
            <SelectField
              value={modelOverride()}
              onChange={setModelOverride}
              options={MODEL_OVERRIDE_OPTIONS}
              disabled={classifying() || scoring()}
              aria-label="Decision model"
              title="Decision model"
              class="h-8 flex-1 text-body"
            />
            <Button
              type="button"
              variant="secondary"
              size="sm"
              disabled={classifying()}
              onClick={runClassify}
            >
              <Show
                when={classifying()}
                fallback={<span class="i-mdi-radar size-3.5" aria-hidden="true" />}
              >
                <Spinner size="sm" />
              </Show>
              Classify
            </Button>
            <Button
              type="button"
              variant="outline"
              size="sm"
              disabled={scoring() || options().length === 0}
              onClick={runAutoScore}
            >
              <Show
                when={scoring()}
                fallback={<span class="i-mdi-auto-fix size-3.5" aria-hidden="true" />}
              >
                <Spinner size="sm" />
              </Show>
              Auto-score
            </Button>
          </div>
          <Show when={classifyOut()}>
            {(cls) => (
              <div class="rounded-control border border-line bg-base/60 px-2.5 py-2 text-body">
                <div class="flex flex-wrap items-center gap-1.5">
                  <span class="font-medium text-fg">
                    {cls().classification.reversibility} · {cls().classification.confidence}%
                  </span>
                  <Show when={signalModelUsed() !== ''}>
                    <Badge variant="purple">{signalModelUsed()}</Badge>
                  </Show>
                </div>
                <p class="mt-1 text-muted">
                  {blastRadiusSignalsHint(cls().classification.signals)}
                </p>
                <Show when={cls().classification.reasons.length > 0}>
                  <ul class="mt-1 list-disc pl-4 text-muted">
                    <For each={cls().classification.reasons.slice(0, 4)}>
                      {(reason) => <li>{reason}</li>}
                    </For>
                  </ul>
                </Show>
              </div>
            )}
          </Show>
          <div class="grid grid-cols-2 gap-2">
            <div>
              <p class="mb-1 text-meta">Reversibility</p>
              <SelectField
                value={reversibility()}
                onChange={setReversibility}
                options={REVERSIBILITY_OPTIONS}
                aria-label="Reversibility"
                title="Reversibility"
                class="h-8 text-body"
              />
            </div>
            <div>
              <p class="mb-1 text-meta">Confidence (0..100)</p>
              <Input
                type="number"
                min="0"
                max="100"
                value={String(confidence())}
                onInput={(e) => {
                  const v = Number.parseInt(e.currentTarget.value, 10);
                  if (Number.isFinite(v)) {
                    setConfidence(Math.max(0, Math.min(100, v)));
                  }
                }}
                aria-label="Info confidence"
                class="h-8 text-right text-code tabular-nums"
              />
            </div>
          </div>
          <Show when={reversibility() === 'type1'}>
            <WorkingBackwardsFields wb={wb()} onChange={setWb} />
          </Show>
          <DecisionMatrixList
            options={options()}
            criteria={criteria()}
            totalsByBranch={totalsByBranch()}
            selectedBranchId={selectedBranchId()}
            onSelectBranch={setSelectedBranchId}
            onScoreChange={updateScore}
          />
          <div class="grid grid-cols-2 gap-2">
            <Input
              value={decidedBy()}
              onInput={(e) => setDecidedBy(e.currentTarget.value)}
              placeholder="Decided by…"
              aria-label="Decided by"
              class="h-8 text-body"
            />
            <Input
              value={disagree()}
              onInput={(e) => setDisagree(e.currentTarget.value)}
              placeholder="Disagree & commit note…"
              aria-label="Disagree and commit"
              class="h-8 text-body"
            />
          </div>
          <div class="flex items-center justify-end gap-2">
            <Button
              type="button"
              variant="outline"
              size="sm"
              disabled={saving() || committing() || options().length === 0}
              onClick={handleSave}
            >
              {saving() ? 'Saving…' : 'Save matrix'}
            </Button>
            <Button
              type="button"
              variant="primary"
              size="sm"
              disabled={saving() || committing() || selectedBranchId().trim() === ''}
              onClick={handleCommit}
            >
              {committing() ? 'Committing…' : 'Commit decision'}
            </Button>
          </div>
        </div>
      </Show>
    </div>
  );
}
