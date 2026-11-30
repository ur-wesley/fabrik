import { type JSX, Show } from 'solid-js';
import type { CanvasQueueJob } from '../../../bindings/github.com/ur-wesley/fabrik/gui/models';
import {
  DockedPanel,
  DockedPanelHeader,
  DockedPanelTitle,
} from '../../components/layout/docked-panel';
import { DEFAULT_SPLIT_WIDTHS, SPLIT_MIN_WIDTH, splitPaneKey } from '../../core/constants';
import type { CanvasThought } from '../../types/canvas';
import type { IssueDetail, UpdateIssueInput } from '../../types/issue';
import { MarkdownText } from './detail-markdown';
import { SectionTitle } from './detail-sections';
import { DetailComments } from './detail-comments';
import { DetailEditForm, DetailSubtasks } from './detail-edit';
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
                      onPost={() => void ctrl.handlePostComment()}
                    />
                  </div>

                  <div class="flex min-w-0 flex-col gap-6">
                    <DetailSidebar
                      detail={detail()}
                      blockersCount={blockerNodes(detail()).length}
                      busy={ctrl.writeBusy()}
                      onOpen={(id) => void ctrl.navigateTo(id)}
                      onTransition={(s) => void ctrl.handleTransition(s)}
                      onUpdate={(u) => void ctrl.handleUpdate(u)}
                      linkedThoughts={props.linkedThoughts}
                      linkedJobs={props.linkedJobs}
                      onOpenThought={props.onOpenThought}
                      onOpenJob={props.onOpenJob}
                      onEnqueueBuild={props.onEnqueueBuild}
                      onOpenRoot={props.onOpenRoot}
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
