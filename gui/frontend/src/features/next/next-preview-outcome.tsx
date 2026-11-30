/**
 * Outcome preview panel and shared triage preview action primitives.
 */

import { Show, type JSX } from 'solid-js';
import { toast } from 'solid-sonner';
import type { CanvasOutcome } from '../../../bindings/github.com/ur-wesley/fabrik/gui/models';
import {
  ActionBar as UiActionBar,
  ActionBarButton,
  ActionBarGroup,
  ActionBarSpacer,
} from '../../components/ui/action-bar';
import { Badge } from '../../components/ui/badge';
import { SectionLabel } from '../../components/ui/section-label';
import type { TriageSelection } from './triage-model';

export function ActionBar(props: { readonly children: JSX.Element }): JSX.Element {
  return (
    <UiActionBar variant="plain" density="md" compactBelow={320} aria-label="Preview actions">
      {props.children}
    </UiActionBar>
  );
}

export function DismissButton(props: {
  readonly selection: TriageSelection;
  readonly busy: boolean;
  readonly onDismiss: (selection: TriageSelection) => void;
}): JSX.Element {
  return (
    <ActionBarButton
      label="Dismiss"
      tooltip="Dismiss (optimistic, with Undo)"
      icon="i-mdi-trash-can-outline"
      variant="ghost"
      collapseLabel="auto"
      disabled={props.busy}
      onClick={() => props.onDismiss(props.selection)}
    />
  );
}

export function copyText(text: string, label: string): void {
  void navigator.clipboard
    .writeText(text)
    .then(() => {
      toast.success(label.concat(' copied'));
    })
    .catch(() => {
      toast.error('Copy failed');
    });
}

export function OutcomePreview(props: {
  readonly selection: Extract<TriageSelection, { kind: 'outcome' }>;
  readonly busy: boolean;
  readonly onRollupOutcome: (outcome: CanvasOutcome) => void;
  readonly onDismiss: (selection: TriageSelection) => void;
}): JSX.Element {
  const outcome = (): CanvasOutcome => props.selection.outcome;
  return (
    <div class="flex min-h-0 flex-1 flex-col gap-3 overflow-y-auto px-3 py-2.5">
      <div class="flex items-center gap-2">
        <span class="i-mdi-call-merge size-4 shrink-0 text-accent-text" aria-hidden="true" />
        <SectionLabel class="flex-1">Outcome · ready for roll-up</SectionLabel>
        <Badge variant="info">{outcome().status}</Badge>
      </div>
      <p class="whitespace-pre-wrap text-body leading-relaxed text-fg">{outcome().summary}</p>
      <Show when={(outcome().target_thought_id ?? '') !== ''}>
        <p class="text-code text-muted">Target: {outcome().target_thought_id ?? ''}</p>
      </Show>
      <ActionBar>
        <ActionBarGroup variant="attached" label="Outcome actions">
          <ActionBarButton
            label="Roll up & Continue"
            tooltip="Insert outcome into target thread"
            icon="i-mdi-call-merge"
            variant="primary"
            collapseLabel="never"
            disabled={props.busy}
            onClick={() => props.onRollupOutcome(outcome())}
          />
        </ActionBarGroup>
        <ActionBarSpacer />
        <DismissButton selection={props.selection} busy={props.busy} onDismiss={props.onDismiss} />
      </ActionBar>
    </div>
  );
}
