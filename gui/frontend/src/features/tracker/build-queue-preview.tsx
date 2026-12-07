import { For, Show, createEffect, createMemo, type JSX } from 'solid-js';
import type {
  CanvasQueueJob,
  CanvasQueueJobPreview,
} from '../../../bindings/github.com/ur-wesley/fabrik/gui/models';
import { RichMarkdown } from '../../components/markdown';
import {
  ActionBar,
  ActionBarButton,
  ActionBarGroup,
  ActionBarSpacer,
} from '../../components/ui/action-bar';
import { Badge } from '../../components/ui/badge';
import { Button } from '../../components/ui/button';
import { IconButton } from '../../components/ui/icon-button';
import { trackSignals } from '../../lib/utils';
import { FastTip, TruncateTooltip } from '../../components/ui/action-tooltip';
import { SectionLabel } from '../../components/ui/section-label';
import { api } from '../../lib/api';
import {
  BUILD_SUBAGENTS,
  SUBAGENT_MODEL_FAST,
  SUBAGENT_MODEL_INHERIT,
  type SubagentModelMap,
  effectiveSubagentsForAgent,
  normalizeBuildOrchestrator,
  normalizeBuildSubagents,
  normalizeSubagentModels,
  orchestrationWarnings,
  qualifiedProviderModelOptions,
  shortOrchestratorLabel,
  type BuildOrchestratorId,
  type BuildSubagentId,
} from '../../lib/build-orchestration';
import { createAsyncDecisionPreset } from '../../lib/decision-machine';
import { ModelPickerPopover, type ModelPickerOption } from '../chats/model-picker-popover';
import { OrchestratorPickerPopover } from './orchestrator-picker-popover';
import { shortModelLabel } from './queue-progress';
import { getJobDependents, resolveJobDependencyState } from './tracker-model';
import { Spinner } from '../../components/ui/spinner';
import { useRemotePermissions } from '../environments/use-remote-permissions';
import { Capability } from '../../../bindings/github.com/ur-wesley/fabrik/gui/internal/remoteserver/models';

export interface BuildQueuePreviewProps {
  readonly job: CanvasQueueJob;
  readonly allJobs: readonly CanvasQueueJob[];
  readonly providerOptions: readonly ModelPickerOption[];
  readonly modelsForProvider: (provider: string) => readonly ModelPickerOption[];
  readonly busy: boolean;
  readonly onUpdateModel: (jobId: string, provider: string, model: string) => Promise<void>;
  readonly onUpdateOrchestration: (
    jobId: string,
    agent: BuildOrchestratorId,
    allowedSubagents: readonly BuildSubagentId[],
    subagentModels: SubagentModelMap,
  ) => Promise<void>;
  readonly onRunQueue: () => void;
  readonly onCancelJob: (jobId: string) => void;
  readonly onSelectJob?: (jobId: string) => void;
  readonly onOpenIssue?: (issueId: string) => void;
  readonly onOpenThought?: (thoughtId: string) => void;
}

export function BuildQueuePreview(props: BuildQueuePreviewProps): JSX.Element {
  const perms = useRemotePermissions();
  const previewMachine = createAsyncDecisionPreset<string, CanvasQueueJobPreview>({
    id: 'build-queue-preview:load',
    run: async (jobId) => {
      const res = await api.canvasSchedulerPreviewJob(jobId);
      if (!res.isOk()) {
        throw new Error(res.error.message);
      }
      return res.value;
    },
  });

  const preview = (): CanvasQueueJobPreview | null => previewMachine.context().data;
  const loading = (): boolean =>
    previewMachine.status() === 'loading' || previewMachine.status() === 'revalidating';
  const error = (): string | null => previewMachine.context().error;

  createEffect(() => {
    const id = props.job.id;
    const prov = props.job.provider;
    const mod = props.job.model;
    const ag = props.job.agent;
    const subs = (props.job.allowed_subagents ?? []).join(',');
    const subModels = JSON.stringify(props.job.subagent_models ?? {});
    trackSignals(prov, mod, ag, subs, subModels);
    previewMachine.send({ type: 'LOAD', input: id, force: true });
  });

  const jobsById = createMemo(
    () => new Map<string, CanvasQueueJob>(props.allJobs.map((j) => [j.id, j] as const)),
  );
  const depState = createMemo(() => resolveJobDependencyState(props.job, jobsById()));
  const dependents = createMemo(() => getJobDependents(props.job.id, props.allJobs));

  const activeProvider = (): string => {
    const p = props.job.provider.trim();
    if (p !== '') {
      return p;
    }
    return preview()?.provider ?? 'opencode';
  };

  const activeModel = (): string => {
    const m = props.job.model.trim();
    if (m !== '') {
      return m;
    }
    return preview()?.model ?? '';
  };

  const activeOrchestrator = (): BuildOrchestratorId => {
    const raw = (props.job.agent ?? '').trim();
    if (raw !== '') {
      return normalizeBuildOrchestrator(raw);
    }
    return normalizeBuildOrchestrator(preview()?.agent);
  };

  const activeSubagents = (): readonly BuildSubagentId[] => {
    const raw = props.job.allowed_subagents;
    if (raw !== undefined && raw !== null) {
      return normalizeBuildSubagents(raw);
    }
    return normalizeBuildSubagents(preview()?.allowed_subagents);
  };

  const activeSubagentModels = (): SubagentModelMap => {
    const raw = props.job.subagent_models;
    if (raw !== undefined && raw !== null && Object.keys(raw).length > 0) {
      return normalizeSubagentModels(raw);
    }
    return normalizeSubagentModels(preview()?.subagent_models);
  };

  const effectiveActiveSubagents = (): readonly BuildSubagentId[] =>
    effectiveSubagentsForAgent(activeOrchestrator(), activeSubagents());

  const subagentPillSuffix = (sub: BuildSubagentId): string => {
    const ov = activeSubagentModels()[sub] ?? '';
    const fast = preview()?.fast_subagent_model ?? '';
    const meta = BUILD_SUBAGENTS.find((b) => b.id === sub);
    if (ov === SUBAGENT_MODEL_INHERIT) {
      return '';
    }
    if (ov === SUBAGENT_MODEL_FAST) {
      return fast !== '' ? shortModelLabel(fast) : 'fast';
    }
    if (ov !== '') {
      return shortModelLabel(ov);
    }
    if (meta?.fastTier === true && fast !== '') {
      return shortModelLabel(fast);
    }
    return '';
  };

  const activeWarnings = (): readonly string[] =>
    props.job.kind === 'build'
      ? orchestrationWarnings(activeOrchestrator(), activeSubagents())
      : [];

  const modelOptions = (): readonly ModelPickerOption[] =>
    props.modelsForProvider(activeProvider());

  const subagentModelOptions = createMemo(() =>
    qualifiedProviderModelOptions(props.providerOptions, props.modelsForProvider),
  );

  const handleProviderChange = (nextProvider: string): void => {
    const list = props.modelsForProvider(nextProvider);
    const firstModel = list[0]?.value ?? '';
    void props.onUpdateModel(props.job.id, nextProvider, firstModel);
  };

  const handleModelChange = (nextModel: string): void => {
    void props.onUpdateModel(props.job.id, activeProvider(), nextModel);
  };

  const handleOrchestrationChange = (
    nextAgent: BuildOrchestratorId,
    nextSubagents: readonly BuildSubagentId[],
    nextSubagentModels: SubagentModelMap,
  ): void => {
    void props.onUpdateOrchestration(props.job.id, nextAgent, nextSubagents, nextSubagentModels);
  };

  return (
    <div class="flex min-h-0 flex-1 flex-col overflow-hidden bg-base">
      <ActionBar
        variant="bar"
        density="md"
        compactBelow={480}
        aria-label="Queued job actions"
        class="border-card-line bg-panel/25 py-2"
      >
        <ActionBarGroup wrap>
          <FastTip label={props.job.kind}>
            <Badge variant="info" class="capitalize">
              {props.job.kind}
            </Badge>
          </FastTip>
          <FastTip label="queued · preview">
            <Badge variant="warning">queued · preview</Badge>
          </FastTip>
          <Show when={(props.job.isolation ?? '') === 'worktree'}>
            <FastTip label="Runs in isolated git worktree">
              <Badge variant="neutral">worktree</Badge>
            </FastTip>
          </Show>
          <Show when={(props.job.issue_id ?? '') !== ''}>
            <FastTip label="Open linked issue in Tasks">
              <Button
                variant="outline"
                size="sm"
                onClick={() => props.onOpenIssue?.(props.job.issue_id ?? '')}
                class="rounded-pill px-2 text-code text-purple hover:border-accent"
              >
                <span class="i-mdi-checkbox-marked-outline size-3" aria-hidden="true" />
                <span>{props.job.issue_id ?? ''}</span>
              </Button>
            </FastTip>
          </Show>
          <Show when={(props.job.thought_id ?? '') !== ''}>
            <FastTip label="Open linked node on Canvas">
              <Button
                variant="outline"
                size="sm"
                onClick={() => props.onOpenThought?.(props.job.thought_id ?? '')}
                class="rounded-pill px-2 text-code text-accent-text hover:border-accent"
              >
                <span class="i-mdi-graph-outline size-3" aria-hidden="true" />
                <span>{props.job.thought_id ?? ''}</span>
              </Button>
            </FastTip>
          </Show>
        </ActionBarGroup>
        <ActionBarSpacer />
        <ActionBarGroup variant="attached" label="Job execution controls">
          <ModelPickerPopover
            provider={activeProvider()}
            onProviderChange={handleProviderChange}
            providerOptions={props.providerOptions}
            providerLocked={false}
            model={activeModel()}
            onModelChange={handleModelChange}
            modelOptions={modelOptions()}
            disabled={props.busy}
            placement="bottom"
            shortcut={false}
          />
          <Show when={props.job.kind === 'build'}>
            <OrchestratorPickerPopover
              agent={activeOrchestrator()}
              allowedSubagents={activeSubagents()}
              subagentModels={activeSubagentModels()}
              fastSubagentModel={preview()?.fast_subagent_model ?? ''}
              modelOptions={subagentModelOptions()}
              parentProvider={activeProvider()}
              onChange={handleOrchestrationChange}
              disabled={props.busy}
              placement="bottom"
            />
          </Show>
          <ActionBarButton
            label="Run Queue"
            tooltip={perms.deniedTitle(Capability.CapRun) ?? 'Run Queue'}
            icon="i-mdi-play"
            variant="primary"
            collapseLabel="never"
            disabled={props.busy || !perms.can(Capability.CapRun)}
            onClick={() => props.onRunQueue()}
          />
          <IconButton
            size="md"
            icon="i-mdi-close"
            label="Cancel queued job"
            disabled={props.busy}
            onClick={() => props.onCancelJob(props.job.id)}
          />
        </ActionBarGroup>
      </ActionBar>

      <div class="min-h-0 flex-1 overflow-y-auto p-3">
        <Show when={loading()}>
          <div class="flex items-center gap-2 text-meta" role="status">
            <Spinner size="md" />
            <span>Loading execution preview…</span>
          </div>
        </Show>

        <Show when={error() !== null}>
          <p
            role="alert"
            class="rounded-card border border-card-line bg-warning-bg px-3 py-2 text-body text-warning"
          >
            {error() ?? ''}
          </p>
        </Show>

        <Show when={!loading() ? preview() : null}>
          {(data) => (
            <div class="flex flex-col gap-3">
              <dl class="grid grid-cols-[auto_minmax(0,1fr)] gap-x-3 gap-y-1 rounded-card border border-card-line bg-card px-3 py-2 text-body">
                <dt class="text-meta">Provider / Model</dt>
                <dd class="min-w-0 font-mono text-fg">
                  <TruncateTooltip
                    title={`${activeProvider()} · ${shortModelLabel(activeModel())}`}
                    triggerClass="block truncate font-mono text-fg"
                  >
                    {activeProvider()} · {shortModelLabel(activeModel())}
                  </TruncateTooltip>
                </dd>
                <dt class="text-meta">Lane / Isolation</dt>
                <dd class="min-w-0 font-mono text-fg">
                  {props.job.lane || 'sequential'} · {props.job.isolation || 'shared'}
                  <Show when={(props.job.run_id ?? '') !== ''}>
                    <span class="ml-2 text-muted">
                      batch {props.job.run_id} (wave {props.job.wave ?? 0})
                    </span>
                  </Show>
                </dd>
                <Show when={props.job.kind === 'build'}>
                  <dt class="text-meta">Orchestrator</dt>
                  <dd class="min-w-0 font-mono text-fg">
                    {shortOrchestratorLabel(activeOrchestrator())}
                    <Show when={(data().fast_subagent_model ?? '') !== ''}>
                      <span class="ml-2 text-muted">
                        fast tier: {shortModelLabel(data().fast_subagent_model ?? '')}
                      </span>
                    </Show>
                  </dd>
                  <dt class="text-meta">Subagents</dt>
                  <dd class="flex flex-wrap gap-1">
                    <Show
                      when={effectiveActiveSubagents().length > 0}
                      fallback={<span class="text-code text-muted">none (direct)</span>}
                    >
                      <For each={effectiveActiveSubagents()}>
                        {(sub) => {
                          const suffix = (): string => subagentPillSuffix(sub);
                          return (
                            <span class="rounded-pill border border-line bg-panel px-2 py-0.5 text-code text-fg">
                              {sub}
                              <Show when={suffix() !== ''}>
                                <span class="ml-1 text-muted">· {suffix()}</span>
                              </Show>
                            </span>
                          );
                        }}
                      </For>
                    </Show>
                  </dd>
                </Show>
                <Show when={data().repo_path !== ''}>
                  <dt class="text-meta">Repository</dt>
                  <dd class="min-w-0 font-mono text-fg">
                    <TruncateTooltip
                      title={data().repo_path}
                      triggerClass="block truncate font-mono text-fg"
                    >
                      {data().repo_path}
                    </TruncateTooltip>
                  </dd>
                </Show>
                <Show when={(data().issue_title ?? '') !== ''}>
                  <dt class="text-meta">Issue</dt>
                  <dd class="min-w-0 text-body-strong text-fg">
                    <TruncateTooltip
                      title={`${data().issue_id}: ${data().issue_title}`}
                      triggerClass="block truncate text-body-strong text-fg"
                    >
                      {data().issue_id}: {data().issue_title}
                    </TruncateTooltip>
                  </dd>
                </Show>
                <Show when={(data().thought_title ?? '') !== ''}>
                  <dt class="text-meta">Thought</dt>
                  <dd class="min-w-0 text-body-strong text-fg">
                    <TruncateTooltip
                      title={`[${data().thought_kind}] ${data().thought_title}`}
                      triggerClass="block truncate text-body-strong text-fg"
                    >
                      [{data().thought_kind}] {data().thought_title}
                    </TruncateTooltip>
                  </dd>
                </Show>
                <Show when={depState().blockers.length > 0}>
                  <dt class="text-meta">Depends On</dt>
                  <dd class="flex flex-wrap gap-1">
                    <For each={depState().blockers}>
                      {(blocker) => (
                        <Button
                          variant="outline"
                          size="sm"
                          onClick={() => props.onSelectJob?.(blocker.id)}
                          class="rounded-pill px-2 hover:border-accent"
                        >
                          <span class="font-mono text-muted">{blocker.status}</span>
                          <span>{blocker.title || blocker.id}</span>
                        </Button>
                      )}
                    </For>
                  </dd>
                </Show>
                <Show when={dependents().length > 0}>
                  <dt class="text-meta">Blocks</dt>
                  <dd class="flex flex-wrap gap-1">
                    <For each={dependents()}>
                      {(child) => (
                        <Button
                          variant="outline"
                          size="sm"
                          onClick={() => props.onSelectJob?.(child.id)}
                          class="rounded-pill px-2 hover:border-accent"
                        >
                          <span>{child.title || child.id}</span>
                        </Button>
                      )}
                    </For>
                  </dd>
                </Show>
              </dl>

              <Show when={activeWarnings().length > 0}>
                <p
                  role="alert"
                  class="rounded-card border border-card-line bg-warning-bg px-3 py-2 text-body text-warning"
                >
                  {activeWarnings()[0]}
                </p>
              </Show>

              <Show when={(data().issue_acceptance ?? '') !== ''}>
                <div class="rounded-card border border-card-line bg-card px-3 py-2">
                  <SectionLabel class="mb-1">Acceptance Criteria</SectionLabel>
                  <p class="whitespace-pre-wrap text-body leading-relaxed text-fg">
                    {data().issue_acceptance}
                  </p>
                </div>
              </Show>

              <div class="rounded-card border border-card-line bg-card px-3 py-2.5">
                <SectionLabel class="mb-1.5">Compiled Execution Context</SectionLabel>
                <RichMarkdown source={data().prompt_markdown} />
              </div>
            </div>
          )}
        </Show>
      </div>
    </div>
  );
}
