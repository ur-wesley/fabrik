import { For, Show, type JSX } from 'solid-js';
import type { NextAlert } from '../../../bindings/github.com/ur-wesley/fabrik/cli/canvasapi/models';
import {
  ActionBar,
  ActionBarButton,
  ActionBarGroup,
  ActionBarSpacer,
} from '../../components/ui/action-bar';
import { Badge } from '../../components/ui/badge';
import { SNOOZE_PRESETS, failureClassVariant } from '../../lib/api';
import { TruncateTooltip } from '../../components/ui/action-tooltip';
import {
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuRoot,
  DropdownMenuTrigger,
} from '../../components/ui/dropdown-menu';
import { SectionLabel } from '../../components/ui/section-label';
import type { TriageSelection } from './triage-model';
import { DismissButton } from './next-preview-outcome';

export interface AlertPreviewActions {
  readonly onRetryAlert: (alert: NextAlert) => void;
  readonly onOpenAlertIssue: (issueId: string) => void;
  readonly onSnoozeAlert: (key: string, preset: string) => void;
  readonly onOpenChats?: () => void;
  readonly onDismiss: (selection: TriageSelection) => void;
}

/** Live preview for a squad escalation or non-retryable failed run with 1-click actions. */
export function AlertPreview(props: {
  readonly selection: Extract<TriageSelection, { kind: 'alert' }>;
  readonly busy: boolean;
  readonly actions: AlertPreviewActions;
}): JSX.Element {
  const alert = (): NextAlert => props.selection.alert;
  return (
    <div class="flex min-h-0 flex-1 flex-col gap-3 overflow-y-auto px-3 py-2.5">
      <div class="flex items-center gap-2">
        <span
          class="i-mdi-alert-decagram-outline size-4 shrink-0 text-warning"
          aria-hidden="true"
        />
        <SectionLabel class="flex-1">
          {alert().kind === 'escalation' ? 'Squad escalation' : 'Failed run'}
        </SectionLabel>
        <Badge variant={failureClassVariant(alert().failure_class)} class="capitalize">
          {alert().failure_class}
        </Badge>
      </div>
      <h4 class="m-0 text-body font-semibold leading-snug text-fg">{alert().title}</h4>
      <dl class="grid grid-cols-[auto_minmax(0,1fr)] gap-x-3 gap-y-1 text-body">
        <dt class="text-muted">Key</dt>
        <dd class="min-w-0 text-code text-fg">
          <TruncateTooltip title={alert().key} triggerClass="block truncate">
            {alert().key}
          </TruncateTooltip>
        </dd>
        <Show when={alert().issue_id !== ''}>
          <dt class="text-muted">Issue</dt>
          <dd class="min-w-0 text-code text-fg">{alert().issue_id}</dd>
        </Show>
        <Show when={alert().job_id !== ''}>
          <dt class="text-muted">Run</dt>
          <dd class="min-w-0 text-code text-fg">{alert().job_id}</dd>
        </Show>
        <Show when={alert().failure_code !== ''}>
          <dt class="text-muted">Error</dt>
          <dd class="min-w-0 text-code text-fg">
            <TruncateTooltip title={alert().failure_code} triggerClass="block truncate">
              {alert().failure_code}
            </TruncateTooltip>
          </dd>
        </Show>
      </dl>
      <ActionBar>
        <ActionBarGroup variant="attached" label="Alert actions">
          <Show when={alert().job_id !== ''}>
            <ActionBarButton
              label="Retry"
              tooltip="Retry the failed run with the same agent"
              icon="i-mdi-refresh"
              variant="primary"
              collapseLabel="never"
              disabled={props.busy}
              onClick={() => props.actions.onRetryAlert(alert())}
            />
          </Show>
          <Show when={alert().issue_id !== ''}>
            <ActionBarButton
              label="Open Issue"
              tooltip="Open the issue as a graph root node"
              icon="i-mdi-source-commit-start"
              variant="secondary"
              collapseLabel="auto"
              disabled={props.busy}
              onClick={() => props.actions.onOpenAlertIssue(alert().issue_id)}
            />
          </Show>
          <Show when={props.actions.onOpenChats !== undefined}>
            <ActionBarButton
              label="Open in Chat"
              icon="i-mdi-forum-outline"
              variant="outline"
              collapseLabel="auto"
              onClick={() => props.actions.onOpenChats?.()}
            />
          </Show>
          <DropdownMenuRoot placement="bottom-end">
            <DropdownMenuTrigger
              type="button"
              aria-label={`Snooze alert ${alert().key}`}
              class="flex h-control-md cursor-pointer items-center gap-1 px-2 text-body text-muted transition-fast hover:text-fg focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-accent data-[expanded]:text-fg"
            >
              <span class="i-mdi-bell-snooze-outline size-4" aria-hidden="true" />
              <span>Snooze</span>
            </DropdownMenuTrigger>
            <DropdownMenuContent class="min-w-52" aria-label="Snooze alert">
              <For each={SNOOZE_PRESETS}>
                {(preset) => (
                  <DropdownMenuItem
                    iconClass="i-mdi-clock-outline"
                    disabled={props.busy}
                    onSelect={() => props.actions.onSnoozeAlert(alert().key, preset.key)}
                  >
                    {preset.label}
                  </DropdownMenuItem>
                )}
              </For>
            </DropdownMenuContent>
          </DropdownMenuRoot>
        </ActionBarGroup>
        <ActionBarSpacer />
        <DismissButton
          selection={props.selection}
          busy={props.busy}
          onDismiss={props.actions.onDismiss}
        />
      </ActionBar>
    </div>
  );
}
