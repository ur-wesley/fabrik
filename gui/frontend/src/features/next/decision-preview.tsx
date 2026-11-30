import { For, Show, type JSX } from 'solid-js';
import {
  ActionBar,
  ActionBarButton,
  ActionBarGroup,
  ActionBarSpacer,
} from '../../components/ui/action-bar';
import { Badge } from '../../components/ui/badge';
import { SectionLabel } from '../../components/ui/section-label';
import { blastRadiusSignalsHint, type CanvasDecideClassifyOut } from '../../types/canvas';
import type { TriageSelection } from './triage-model';

export function DecisionPreview(props: {
  readonly selection: Extract<TriageSelection, { kind: 'decision' }>;
  readonly classification: CanvasDecideClassifyOut | null;
  readonly busy: boolean;
  readonly onOpenInGraph: (thoughtId: string) => void;
  readonly onClassify: (thoughtId: string) => void;
  readonly onDismiss: (selection: TriageSelection) => void;
}): JSX.Element {
  const thought = () => props.selection.thought;
  const decision = () => props.selection.decision;
  const rev = (): string => {
    const clsRev = props.classification?.classification.reversibility ?? '';
    if (clsRev !== '') {
      return clsRev;
    }
    const storedRev = decision()?.reversibility ?? '';
    return storedRev !== '' ? storedRev : 'unclassified';
  };
  const modelUsed = (): string => {
    const raw = props.classification?.classification.signals?.model_used;
    return typeof raw === 'string' ? raw : '';
  };
  return (
    <div class="flex min-h-0 flex-1 flex-col gap-3 overflow-y-auto px-3 py-2.5">
      <div class="flex flex-wrap items-center gap-2">
        <span class="i-mdi-scale-balance size-4 shrink-0 text-accent-text" aria-hidden="true" />
        <SectionLabel class="flex-1">Open Decision · {thought().id}</SectionLabel>
        <Badge variant={rev() === 'type1' ? 'warning' : 'info'}>{rev()}</Badge>
      </div>
      <h4 class="m-0 text-body font-semibold leading-snug text-fg">{thought().title}</h4>
      <Show when={thought().body.trim() !== ''}>
        <p class="whitespace-pre-wrap text-meta leading-relaxed">{thought().body.slice(0, 1200)}</p>
      </Show>
      <Show when={props.classification}>
        {(cls) => (
          <div class="rounded-card border border-card-line bg-card p-2.5 text-body">
            <div class="flex flex-wrap items-center gap-1.5">
              <span class="font-medium text-fg">
                {cls().classification.reversibility} · {cls().classification.confidence}%
              </span>
              <Show when={modelUsed() !== ''}>
                <Badge variant="purple">{modelUsed()}</Badge>
              </Show>
            </div>
            <p class="mt-1 text-muted">{blastRadiusSignalsHint(cls().classification.signals)}</p>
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
      <ActionBar variant="plain" density="md" compactBelow={320} aria-label="Decision actions">
        <ActionBarGroup variant="attached" label="Decision actions">
          <ActionBarButton
            label="Open Decision Gate"
            tooltip="Open node in Graph Decision Gate"
            icon="i-mdi-graph-outline"
            variant="primary"
            collapseLabel="never"
            disabled={props.busy}
            onClick={() => props.onOpenInGraph(thought().id)}
          />
          <ActionBarButton
            label="Classify"
            tooltip="Classify reversibility with configured decision model"
            icon="i-mdi-radar"
            variant="secondary"
            collapseLabel="auto"
            disabled={props.busy}
            onClick={() => props.onClassify(thought().id)}
          />
        </ActionBarGroup>
        <ActionBarSpacer />
        <ActionBarButton
          label="Dismiss"
          tooltip="Dismiss (optimistic, with Undo)"
          icon="i-mdi-trash-can-outline"
          variant="ghost"
          collapseLabel="auto"
          disabled={props.busy}
          onClick={() => props.onDismiss(props.selection)}
        />
      </ActionBar>
    </div>
  );
}
