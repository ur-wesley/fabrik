import { createEffect, type JSX, Show } from 'solid-js';
import type { CanvasQueueJob } from '../../../bindings/github.com/ur-wesley/fabrik/gui/models';
import {
  DockedPanel,
  DockedPanelHeader,
  DockedPanelTitle,
} from '../../components/layout/docked-panel';
import { DEFAULT_SPLIT_WIDTHS, SPLIT_MIN_WIDTH, splitPaneKey } from '../../core/constants';
import type { CanvasThought } from '../../types/canvas';
import { EMPTY_ASSIGNEE } from '../../lib/api';
import { isChatAvailable } from '../../lib/embed';
import type { IssueDetail, UpdateIssueInput } from '../../types/issue';
import { parseAssigneeType } from '../../types/issue';
import { MarkdownText } from './detail-markdown';
import { SectionTitle } from './detail-sections';
import { DetailComments } from './detail-comments';
import { DetailEditForm, DetailSubtasks, StageBarrierChip } from './detail-edit';
import { DetailModalHeader } from './detail-header';
import { DetailOpsForm } from './detail-ops';
import { DetailDeps } from './detail-deps';
import { DetailSidebar } from './detail-sidebar';
import {
  blockerNodes,
  isActiveIssue,
  isClosedIssue,
  splitDescriptionAcceptance,
} from './detail-helpers';
import { useIssueDetailController } from './use-issue-detail-controller';
import { useIssuePhase3 } from './use-issue-phase3';
import { useAppContext } from '../../context/app-context';
import { EmptyState } from '../../components/ui/empty-state';

export interface TransitionOpts {
  readonly note?: string;
  readonly by?: string;
  readonly force?: boolean;
}

export interface IssueDetailModalProps {
  readonly issue: IssueDetail | null;
  readonly open: boolean;
  readonly onOpenChange: (open: boolean) => void;
  readonly onClaim: (id: string, by?: string, force?: boolean) => Promise<void>;
  readonly onUnclaim: (id: string, by?: string, force?: boolean) => Promise<void>;
  readonly onCloseIssue: (
    id: string,
    reason: string,
    by?: string,
    force?: boolean,
  ) => Promise<void>;
  readonly onAddComment: (id: string, body: string) => Promise<void>;
  readonly onAddDep: (blocked: string, blocker: string, kind?: string) => Promise<void>;
  readonly onTransition?: (id: string, status: string, opts?: TransitionOpts) => Promise<void>;
  readonly onUpdateIssue?: (id: string, input: UpdateIssueInput) => Promise<void>;
  readonly onCreateSubtask?: (parentId: string, title: string) => Promise<void>;
  readonly onNavigate?: (id: string) => void | Promise<void>;
  readonly linkedThoughts?: readonly CanvasThought[];
  readonly linkedJobs?: readonly CanvasQueueJob[];
  readonly onOpenThought?: (thoughtId: string) => void;
  readonly onOpenJob?: (jobId: string) => void;
  readonly onEnqueueBuild?: (issueId: string) => void;
  readonly onOpenRoot?: (issueId: string) => void;
}

export function IssueDetailPanel(props: IssueDetailModalProps): JSX.Element {
  const ctrl = useIssueDetailController(props);
  const [appState] = useAppContext();
  const panelRepo = (): string => appState.currentRepo ?? '';
  const phase3 = useIssuePhase3({
    issueId: () => props.issue?.id ?? ctrl.displayed()?.id ?? null,
    status: () => ctrl.displayed()?.status ?? props.issue?.status ?? '',
    assigneeLabel: () => ctrl.displayed()?.assignee ?? ctrl.displayed()?.owner ?? '',
    draft: ctrl.commentText,
    onDetailRefresh: () => void ctrl.refresh(),
  });

  // Seed the picker from the loaded detail; keep the user's pick afterwards.
  createEffect(() => {
    const detail = ctrl.displayed();
    if (detail === undefined || detail === null) return;
    if (detail.assignee === undefined || detail.assignee === '') {
      phase3.setAssignee(EMPTY_ASSIGNEE);
      return;
    }
    const parsed = parseAssigneeType(detail.assignee_type);
    phase3.setAssignee({
      type: parsed === '' ? 'human' : parsed,
      id: detail.assignee,
      label: detail.assignee,
    });
  });

  const handlePostComment = async (): Promise<void> => {
    const draft = ctrl.commentText();
    const ok = await phase3.postRichComment(draft);
    if (ok) {
      ctrl.setCommentText('');
      return;
    }
    await ctrl.handlePostComment();
  };

  const activeRunName = (): string | null => {
    const active = phase3.runs().find((r) => r.status === 'running' || r.status === 'queued');
    if (!active) return null;
    return (
      active.agent_profile_id ||
      (active.agent ?? '').replace(/^agent:/, '') ||
      phase3.assignee().label ||
      'Agent'
    );
  };

  return (
    <DockedPanel
      open={props.open}
      onClose={() => ctrl.handleOpenChange(false)}
      ariaLabel={ctrl.displayed()?.title ?? 'Issue detail'}
      defaultSize={DEFAULT_SPLIT_WIDTHS['issue-detail'] ?? 540}
      minSize={SPLIT_MIN_WIDTH}
      maxSize={920}
      storageKey={splitPaneKey('issue-detail')}
      data-testid="issue-detail-panel"
    >
      <Show
        when={ctrl.displayed()}
        fallback={
          <>
            <DockedPanelHeader
              onClose={() => ctrl.handleOpenChange(false)}
              closeLabel="Close issue detail"
            >
              <DockedPanelTitle class="text-title">Issue detail</DockedPanelTitle>
            </DockedPanelHeader>
            <EmptyState icon="i-mdi-file-search-outline" title="No issue selected" />
          </>
        }
      >
        {(detail) => {
          const active = (): boolean =>
            isActiveIssue(detail().status, detail().assignee ?? detail().owner);
          const isClosed = (): boolean => isClosedIssue(detail().status);
          const description = (): string | null => detail().description ?? detail().body ?? null;
          const acceptanceField = (): string | null =>
            detail().acceptance_criteria ?? detail().acceptance ?? null;
          const splitBody = () =>
            splitDescriptionAcceptance(description() ?? '', acceptanceField());
          const descriptionLead = (): string => splitBody().lead;
          const acceptanceText = (): string | null => splitBody().acceptance;
          const parentId = (): string => detail().parent_id ?? detail().parent ?? '';
          const children = () => detail().children ?? [];
          return (
            <>
              <DetailModalHeader
                detail={detail()}
                parentId={parentId()}
                isClosed={isClosed()}
                copied={ctrl.copied()}
                editing={ctrl.editing()}
                draftTitle={ctrl.draftTitle()}
                navBusy={ctrl.navBusy()}
                navError={ctrl.navError()}
                workingName={activeRunName()}
                workingRunning
                onOpenRun={() => {
                  const run = phase3
                    .runs()
                    .find((r) => r.status === 'running' || r.status === 'queued');
                  if (run !== undefined) props.onOpenJob?.(run.id);
                }}
                onNavigate={(id) => void ctrl.navigateTo(id)}
                onCopyId={(id) => void ctrl.handleCopyId(id)}
                onBeginEdit={() => ctrl.beginEdit(detail())}
                onCancelEdit={() => ctrl.setEditing(false)}
                onDraftTitleChange={ctrl.setDraftTitle}
                onClose={() => ctrl.handleOpenChange(false)}
              />

              <div class="@container min-h-0 flex-1 overflow-y-auto">
                <div class="grid gap-6 px-4 py-4 @[700px]:grid-cols-[minmax(0,1fr)_17.5rem]">
                  <div class="flex min-w-0 flex-col gap-6">
                    <Show
                      when={ctrl.editing()}
                      fallback={
                        <>
                          <div>
                            <SectionTitle
                              quiet
                              icon="i-mdi-file-text-outline"
                              label="Description"
                            />
                            <Show
                              when={descriptionLead().trim() !== ''}
                              fallback={
                                <EmptyState variant="compact" title="No description provided" />
                              }
                            >
                              <MarkdownText text={descriptionLead()} />
                            </Show>
                          </div>
                          <Show
                            when={
                              acceptanceText() !== null && (acceptanceText() ?? '').trim() !== ''
                            }
                          >
                            <div>
                              <SectionTitle quiet icon="i-mdi-check" label="Acceptance criteria" />
                              <MarkdownText text={acceptanceText() ?? ''} />
                            </div>
                          </Show>
                        </>
                      }
                    >
                      <DetailEditForm
                        body={ctrl.draftBody()}
                        acceptance={ctrl.draftAcceptance()}
                        parentId={ctrl.draftParent()}
                        busy={ctrl.writeBusy()}
                        onBodyChange={ctrl.setDraftBody}
                        onAcceptanceChange={ctrl.setDraftAcceptance}
                        onParentChange={ctrl.setDraftParent}
                        onCancel={() => ctrl.setEditing(false)}
                        onSave={() => void ctrl.saveEdit(detail())}
                      />
                    </Show>

                    <DetailSubtasks
                      children={children()}
                      draftTitle={ctrl.subtaskTitle()}
                      busy={ctrl.writeBusy()}
                      onDraftChange={ctrl.setSubtaskTitle}
                      onAdd={() => void ctrl.handleAddSubtask(detail())}
                      onOpen={(id) => void ctrl.navigateTo(id)}
                    />

                    <StageBarrierChip
                      assigneeLabel={detail().assignee ?? detail().owner ?? ''}
                      assigneeType={detail().assignee_type ?? ''}
                      subtaskCount={children().length}
                    />

                    <DetailDeps
                      blockers={blockerNodes(detail())}
                      dependents={detail().dependents}
                      depTarget={ctrl.depTarget()}
                      depKind={ctrl.depKind()}
                      depBusy={ctrl.depBusy()}
                      depError={ctrl.depError()}
                      onTargetChange={ctrl.setDepTarget}
                      onKindChange={ctrl.setDepKind}
                      onAdd={() => void ctrl.handleAddDep()}
                      onOpen={(id) => void ctrl.navigateTo(id)}
                    />

                    <DetailComments
                      comments={detail().comments}
                      commentCount={detail().comment_count}
                      draft={ctrl.commentText()}
                      posting={ctrl.postingComment()}
                      error={ctrl.commentError()}
                      onDraftChange={ctrl.setCommentText}
                      onPost={() => void handlePostComment()}
                      issueId={detail().id}
                      agents={phase3.pickerAgents().map((a) => ({ slug: a.slug, name: a.name }))}
                      squads={phase3.pickerSquads().map((s) => ({ slug: s.slug, name: s.name }))}
                      quickActions={[...phase3.quickActions()]}
                      skills={phase3.skillOptions()}
                      preview={phase3.preview()}
                      previewLoading={phase3.previewLoading()}
                      triggerStates={phase3.triggerStates()}
                      onToggleSkip={phase3.toggleSkip}
                      onDeliveryChange={phase3.setDelivery}
                      squadActivity={[...phase3.squadActivity()]}
                    />
                  </div>

                  <div class="flex min-w-0 flex-col gap-6">
                    <DetailSidebar
                      detail={detail()}
                      blockersCount={blockerNodes(detail()).length}
                      busy={ctrl.writeBusy() || phase3.assigning()}
                      onOpen={(id) => void ctrl.navigateTo(id)}
                      onTransition={(s) => void ctrl.handleTransition(s)}
                      onUpdate={(u) => void ctrl.handleUpdate(u)}
                      linkedThoughts={props.linkedThoughts}
                      linkedJobs={props.linkedJobs}
                      onOpenThought={props.onOpenThought}
                      onOpenJob={props.onOpenJob}
                      onEnqueueBuild={props.onEnqueueBuild}
                      onOpenRoot={props.onOpenRoot}
                      assigneeValue={phase3.assignee()}
                      agents={phase3.pickerAgents()}
                      squads={phase3.pickerSquads()}
                      workloads={[...phase3.workloads()]}
                      onAssign={(next) => void phase3.assign(next)}
                      onDiscussInChat={
                        isChatAvailable() ? () => void phase3.discussInChat() : undefined
                      }
                      runs={[...phase3.runs()]}
                      runsLoading={phase3.runsLoading()}
                      busyJobId={phase3.busyJobId()}
                      onStopRun={(id) => void phase3.stopRun(id)}
                      onRetryRun={(id, fresh) => void phase3.retryRun(id, fresh)}
                      quickActions={[...phase3.quickActions()]}
                      quickActionsLoading={phase3.quickLoading()}
                      busyQuickActionId={phase3.busyQuickActionId()}
                      onRunQuickAction={(id) => void phase3.runQuickAction(id)}
                      repo={panelRepo()}
                    />
                    <DetailOpsForm
                      status={detail().status}
                      active={active()}
                      closed={isClosed()}
                      by={ctrl.opsBy()}
                      closeReason={ctrl.closeReason()}
                      force={ctrl.force()}
                      busy={ctrl.writeBusy()}
                      error={ctrl.writeError()}
                      onByChange={ctrl.setOpsBy}
                      onReasonChange={ctrl.setCloseReason}
                      onForceChange={ctrl.setForce}
                      onClaim={() => void ctrl.handleClaim()}
                      onUnclaim={() => void ctrl.handleUnclaim()}
                      onClose={() => void ctrl.handleClose()}
                      onTransition={(s) => void ctrl.handleTransition(s)}
                    />
                  </div>
                </div>
              </div>
            </>
          );
        }}
      </Show>
    </DockedPanel>
  );
}

export const IssueDetailModal = IssueDetailPanel;
