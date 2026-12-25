import { Show, createEffect, createMemo, onCleanup, onMount, type JSX } from 'solid-js';
import { Spinner } from '../../components/ui/spinner';
import { isChatAvailable } from '../../lib/embed';
import { setIdeasMapActive, setIdeasWriting } from '../../stores/ideas-focus';
import { aiStatusLabel } from './ai-label';
import { IdeaAINotice } from './idea-ai-notice';
import { IdeaAIStatus } from './idea-ai-status';
import { ideaConnections } from './idea-chat';
import { IdeaDetails } from './idea-details';
import { IdeaList } from './idea-list';
import { IdeaPromoteDialog } from './idea-promote-dialog';
import { IdeaReview } from './idea-review';
import { IdeasToolbar } from './ideas-toolbar';
import { IdeaMap } from './map/idea-map';
import { IdeaSheet } from './sheet/idea-sheet';
import { isContinueKey, sheetKeyFor } from './sheet-key';
import { useIdeasController } from './use-ideas-controller';

function focusedElement(target: EventTarget | null): Element | null {
  if (target instanceof Element) {
    return target;
  }
  return document.activeElement instanceof Element ? document.activeElement : null;
}

/** Screen composition for Ideas: map or list, a details panel, the sheet overlay and dialogs. */
export function IdeasView(): JSX.Element {
  const controller = useIdeasController();

  createEffect(() => {
    const writing = controller.sheet() !== null;
    const contentVisible = controller.loaded() || !controller.loading();
    setIdeasWriting(writing);
    setIdeasMapActive(!writing && contentVisible && controller.viewMode() === 'map');
  });

  onCleanup(() => {
    setIdeasWriting(false);
    setIdeasMapActive(false);
  });

  const handleKeyDown = (event: KeyboardEvent): void => {
    if (event.defaultPrevented || controller.sheet() !== null) {
      return;
    }
    if (isContinueKey(event, focusedElement(event.target))) {
      event.preventDefault();
      void controller.continueWriting();
      return;
    }
    if (controller.viewMode() !== 'map') {
      return;
    }
    const key = sheetKeyFor(
      {
        key: event.key,
        ctrlKey: event.ctrlKey,
        metaKey: event.metaKey,
        altKey: event.altKey,
        isComposing: event.isComposing,
        repeat: event.repeat,
      },
      focusedElement(event.target),
    );
    if (key === null) {
      return;
    }
    event.preventDefault();
    controller.openNewSheet(key);
  };

  onMount(() => {
    window.addEventListener('keydown', handleKeyDown);
    onCleanup(() => window.removeEventListener('keydown', handleKeyDown));
  });

  const aiLabel = createMemo(() => {
    const status = controller.aiStatus();
    return status === null ? '' : aiStatusLabel(status);
  });

  const selectedNeighbours = createMemo(() => {
    const idea = controller.selectedIdea();
    return idea === null ? [] : ideaConnections(idea.id, controller.snapshot());
  });

  const handleOpenSheet = (id: string): void => {
    void controller.openSheetForIdea(id);
  };

  const handleReviewThinkFurther = (id: string): void => {
    controller.closeReview();
    void controller.openSheetForIdea(id);
  };

  return (
    <div
      class="flex h-full min-h-0 w-full flex-col overflow-hidden bg-surface text-fg"
      data-testid="ideas-view"
    >
      <IdeasToolbar
        query={controller.query()}
        onQueryChange={controller.setQuery}
        tags={controller.allTags()}
        activeTags={controller.activeTags()}
        onToggleTag={controller.toggleTag}
        onClearTags={controller.clearTags}
        viewMode={controller.viewMode()}
        onViewModeChange={controller.setViewMode}
        aiStatus={
          <Show when={controller.aiStatus()}>
            {(status) => (
              <IdeaAIStatus
                status={status()}
                waiting={controller.waitingForAI()}
                onRefresh={() => void controller.refreshAIStatus()}
                onOpenSettings={controller.openAISettings}
              />
            )}
          </Show>
        }
        onWrite={() => controller.openNewSheet('')}
        canContinue={controller.canContinue()}
        onContinue={() => void controller.continueWriting()}
        onRearrange={() => void controller.rearrange()}
        onUndoRearrange={() => void controller.undoRearrange()}
        canUndoRearrange={controller.rearrangeUndo() !== null}
        rearranging={controller.rearranging()}
        onLookBack={() => controller.openReview()}
        onExport={() => void controller.exportMarkdown()}
      />

      <Show when={controller.notice()}>
        {(notice) => (
          <IdeaAINotice
            notice={notice()}
            onAction={(action) => void controller.dismissNotice(action)}
          />
        )}
      </Show>

      <Show when={controller.error() !== null}>
        <p
          role="alert"
          class="surface-banner mx-3 mt-2 shrink-0 rounded-floating px-3 py-2 text-body text-danger"
        >
          {controller.error()}
        </p>
      </Show>

      <Show
        when={!controller.loading() || controller.loaded()}
        fallback={
          <div class="flex flex-1 items-center justify-center gap-2 text-meta text-muted">
            <Spinner size="sm" /> Loading ideas…
          </div>
        }
      >
        <div class="flex min-h-0 flex-1 flex-col overflow-hidden md:flex-row">
          <Show
            when={controller.viewMode() === 'map'}
            fallback={
              <IdeaList
                ideas={controller.visibleIdeas()}
                allIdeas={controller.snapshot().ideas}
                links={controller.snapshot().links}
                selectedId={controller.selectedId()}
                onSelect={controller.select}
                onOpenSheet={handleOpenSheet}
              />
            }
          >
            <IdeaMap
              snapshot={controller.snapshot()}
              selectedId={controller.selectedId()}
              activeTags={controller.activeTags()}
              query={controller.query()}
              focusIds={controller.focusIds()}
              onSelect={controller.select}
              onOpenSheet={handleOpenSheet}
              onMove={controller.moveIdeas}
              onLink={controller.linkPair}
              onUnlink={controller.unlinkPair}
              onTogglePrivate={controller.togglePrivate}
              onDelete={controller.deleteIdea}
            />
          </Show>
          <Show when={controller.selectedIdea()}>
            {(idea) => (
              <IdeaDetails
                idea={idea()}
                neighbours={selectedNeighbours()}
                nudges={controller.nudges()}
                onAskNudges={controller.askForNudges}
                onAnswer={(id, question) =>
                  void controller.openSheetForIdea(id, { text: '', question })
                }
                onUseDirection={(id, text) =>
                  void controller.openSheetForIdea(id, { text, question: '' })
                }
                onOpenSheet={handleOpenSheet}
                onThinkFurther={isChatAvailable() ? controller.thinkFurther : undefined}
                onTurnIntoTask={(id) => controller.startPromote(id, 'task')}
                onAddToCanvas={(id) => controller.startPromote(id, 'thought')}
                onLink={controller.linkPair}
                onUnlink={controller.unlinkPair}
                onAddTag={controller.addTag}
                onRemoveTag={controller.removeTag}
                onDismissQuestion={controller.dismissQuestion}
                onDelete={controller.deleteIdea}
              />
            )}
          </Show>
        </div>
      </Show>

      <Show when={controller.sheet()}>
        {(session) => (
          <div
            class="fixed inset-0 z-40 flex h-dvh w-screen flex-col bg-base"
            data-testid="ideas-sheet-overlay"
          >
            <IdeaSheet
              sheet={session().sheet}
              initialText={session().initialText}
              focusIdeaId={session().focusIdeaId}
              continuation={session().continuation}
              aiLabel={aiLabel()}
              onNudged={() => void controller.refreshAIStatus()}
              save={(input) => controller.saveSheet(input)}
              reload={(sheetId) => controller.reloadSheet(sheetId)}
              onClose={(ideaIds) => controller.closeSheet(ideaIds)}
            />
          </div>
        )}
      </Show>

      <IdeaReview
        open={controller.showReview()}
        ideas={controller.reviewList()}
        onClose={controller.closeReview}
        onKeep={controller.keepReviewed}
        onThinkFurther={isChatAvailable() ? handleReviewThinkFurther : undefined}
        onLetGo={controller.deleteIdea}
      />
      <IdeaPromoteDialog
        request={controller.promoteRequest()}
        projects={controller.promoteProjects()}
        onPick={(project) => void controller.confirmPromote(project)}
        onCancel={controller.cancelPromote}
      />
    </div>
  );
}
