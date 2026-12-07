import { Show, type JSX } from 'solid-js';
import { Button } from '../../components/ui/button';
import {
  Dialog,
  DialogBody,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '../../components/ui/dialog';
import { Progress } from '../../components/ui/progress';
import { Spinner } from '../../components/ui/spinner';
import { useAppUpdatesStore } from '../../stores/app-updates-store';
import type { AppUpdatePhase, AppUpdateProgress } from '../../types/workspace';
import { type ActiveWorkCounts, activeWorkCounts } from './active-work';

const STEP_LABELS: Partial<Record<AppUpdatePhase, string>> = {
  idle: 'Preparing download…',
  checking: 'Preparing download…',
  available: 'Preparing download…',
  verifying: 'Verifying…',
  ready: 'Ready. Fabrik will restart.',
  applying: 'Restarting Fabrik…',
  error: 'The update failed.',
  unsupported: 'This installation cannot update itself.',
};

const PROGRESS_PHASES: ReadonlySet<AppUpdatePhase> = new Set([
  'idle',
  'checking',
  'available',
  'downloading',
  'verifying',
]);

function plural(count: number, singular: string, plainPlural: string): string {
  return count === 1 ? singular : plainPlural;
}

function describeActiveWork(counts: ActiveWorkCounts): string {
  const { agentRuns, terminalTasks } = counts;
  const lines: string[] = [];
  if (agentRuns > 0) {
    lines.push(
      `${agentRuns} agent ${plural(agentRuns, 'run', 'runs')} in progress will be interrupted.`,
    );
  }
  if (terminalTasks > 0) {
    lines.push(
      `${terminalTasks} terminal ${plural(terminalTasks, 'task', 'tasks')} still running will be stopped.`,
    );
  }
  return lines.join(' ');
}

/** Install flow: download with progress, verify, then restart. Opened from the banner or About. */
export function AppUpdateInstallDialog(): JSX.Element {
  const updates = useAppUpdatesStore();
  const progress = (): AppUpdateProgress => updates.appUpdateProgress();
  const phase = (): AppUpdatePhase => progress().phase;
  const busy = (): boolean => phase() === 'applying';
  const version = (): string => updates.summary().app.latestVersion ?? progress().version ?? '';

  const handleOpenChange = (open: boolean): void => {
    if (!open && !busy()) {
      updates.closeInstallDialog();
    }
  };

  return (
    <Dialog open={updates.installDialogOpen()} onOpenChange={handleOpenChange}>
      <DialogContent size="sm">
        <DialogHeader>
          <DialogTitle>Update Fabrik{version() === '' ? '' : ` to ${version()}`}</DialogTitle>
          <DialogDescription>
            <span data-testid="app-update-step" role="status">
              {phase() === 'downloading'
                ? `Downloading… ${Math.round(progress().percent)}%`
                : (STEP_LABELS[phase()] ?? '')}
            </span>
          </DialogDescription>
        </DialogHeader>

        <DialogBody class="flex flex-col gap-3">
          <Show when={PROGRESS_PHASES.has(phase())}>
            <Progress
              value={progress().percent}
              indeterminate={phase() !== 'downloading'}
              aria-label="Update download progress"
              aria-valuetext={
                phase() === 'downloading' ? `${Math.round(progress().percent)}%` : undefined
              }
            />
          </Show>

          <Show when={phase() === 'verifying' || phase() === 'applying'}>
            <div class="flex items-center gap-2 text-meta text-muted">
              <Spinner size="sm" />
              <span>
                {phase() === 'verifying' ? 'Checking the signature and hash' : 'Please wait'}
              </span>
            </div>
          </Show>

          <Show when={phase() === 'ready' && describeActiveWork(activeWorkCounts()) !== ''}>
            <p
              role="alert"
              data-testid="app-update-active-runs"
              class="rounded-control border border-warning/30 bg-warning-bg px-3 py-2 text-meta text-fg"
            >
              {describeActiveWork(activeWorkCounts())}
            </p>
          </Show>

          <Show when={progress().cli_notice}>
            {(notice) => (
              <p
                data-testid="app-update-cli-notice"
                class="flex items-start gap-2 text-meta text-info"
              >
                <span class="i-mdi-information-outline mt-0.5 size-4 shrink-0" aria-hidden="true" />
                <span>{notice()}</span>
              </p>
            )}
          </Show>

          <Show when={phase() === 'error' && progress().error}>
            {(message) => (
              <p data-testid="app-update-error" class="text-meta text-danger">
                {message()}
              </p>
            )}
          </Show>

          <Show when={phase() === 'unsupported' && progress().unsupported_reason}>
            {(reason) => <p class="text-meta text-muted">{reason()}</p>}
          </Show>
        </DialogBody>

        <DialogFooter class="flex-wrap justify-end gap-2">
          <Button
            variant="ghost"
            size="sm"
            disabled={busy()}
            onClick={() => updates.closeInstallDialog()}
          >
            Close
          </Button>
          <Show when={phase() === 'error'}>
            <Button
              variant="secondary"
              size="sm"
              data-testid="app-update-retry"
              onClick={() => {
                void updates.startDownload();
              }}
            >
              Retry
            </Button>
          </Show>
          <Show when={phase() === 'ready' || phase() === 'applying'}>
            <Button
              variant="primary"
              size="sm"
              disabled={busy()}
              data-testid="app-update-restart"
              onClick={() => {
                void updates.install();
              }}
            >
              Restart now
            </Button>
          </Show>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}
