import { createSignal } from 'solid-js';
import { describe, expect, test } from 'bun:test';
import { render } from 'solid-js/web';
import { AppContext, type AppActions, type AppState } from '../../context/app-context';
import { IssueDetailPanel } from '../../features/board/issue-detail-modal';
import { NewRootPanel } from '../../features/graph/new-root-dialog';
import { MemoryEditorPanel } from '../../features/memory/create-memory-modal';
import { emptyNavTarget } from '../../lib/nav-history';
import { emptyCanvasLink } from '../../types/canvas';
import { DiffReviewPanel } from '../diff-inspector/diff-fullscreen-dialog';
import { RollupPreviewPanel } from '../graph/rollup-preview-modal';

const noop = (): void => undefined;
const noopAsync = async (): Promise<void> => undefined;

function createMockAppContext(): readonly [AppState, AppActions] {
  const state: AppState = {
    currentRepo: 'c:/Arbeit/fabrik',
    recentRepos: [],
    openTabs: ['c:/Arbeit/fabrik'],
    pickerOpen: false,
    pickerQuery: '',
    pickerSelected: 0,
    repoInitialized: true,
    repoIsGit: true,
    initInProgress: false,
    collapsedLanes: [],
    memFilterProject: true,
    screen: 'graph',
    settingsSection: 'workspace',
    canvas: emptyCanvasLink(),
    searchQuery: '',
    activeLaneFilter: 'all',
    isLoading: false,
    error: null,
    dropDrawerOpen: false,
    commandPaletteOpen: false,
    fileViewerRef: null,
    diffReview: null,
    newRootTrigger: 0,
    navTarget: emptyNavTarget(),
    canGoBack: false,
    canGoForward: false,
    backLabel: '',
    forwardLabel: '',
  };
  const actions: AppActions = {
    setScreen: noop,
    setScreenState: noop,
    setSettingsSectionState: noop,
    openSettings: noop,
    navigateCanvas: noop,
    setCanvasState: noop,
    resetCanvas: noop,
    setCurrentRepo: noop,
    closeTab: noop,
    stepTab: noop,
    selectTabSlot: noop,
    reopenTab: noop,
    setPicker: noop,
    setPickerQuery: noop,
    movePicker: noop,
    setSearchQuery: noop,
    setActiveLaneFilter: noop,
    setCollapsedLanes: noop,
    toggleCollapsedLane: noop,
    setMemFilterProject: noop,
    toggleMemFilterProject: noop,
    removeRecentRepo: noop,
    clearRecentRepos: noop,
    refreshRepos: noopAsync,
    initProject: noopAsync,
    toggleDropDrawer: noop,
    setDropDrawerOpen: noop,
    setDropDrawerOpenState: noop,
    setCommandPaletteOpen: noop,
    toggleCommandPalette: noop,
    requestNewRoot: noop,
    consumeNewRoot: () => false,
    openEntity: noopAsync,
    openFileViewer: noop,
    closeFileViewer: noop,
    openDiffReview: noop,
    closeDiffReview: noop,
    openFileInExternalEditor: noopAsync,
    revealFileInExplorer: noopAsync,
    goBack: noop,
    goForward: noop,
  };
  return [state, actions] as const;
}

describe('Migrated docked panels', () => {
  test('render NewRootPanel, RollupPreviewPanel, MemoryEditorPanel, IssueDetailPanel, and DiffReviewPanel as floating glass overlays without dialog popups', async () => {
    const host = document.createElement('div');
    document.body.appendChild(host);
    const [rootOpen, setRootOpen] = createSignal(true);
    const [rollupOpen, setRollupOpen] = createSignal(true);
    const [memoryOpen, setMemoryOpen] = createSignal(true);
    const [issueOpen, setIssueOpen] = createSignal(true);
    const [diffOpen, setDiffOpen] = createSignal(true);
    let closedRoot = 0;
    let closedRollup = 0;
    let closedMemory = 0;
    let closedIssue = 0;
    let closedDiff = 0;

    const dispose = render(
      () => (
        <AppContext.Provider value={createMockAppContext()}>
          <NewRootPanel
            open={rootOpen()}
            onCancel={() => {
              closedRoot += 1;
              setRootOpen(false);
            }}
            onCreate={noop}
          />
          <RollupPreviewPanel
            open={rollupOpen()}
            onOpenChange={(open) => {
              if (!open) {
                closedRollup += 1;
                setRollupOpen(false);
              }
            }}
            transcript={[{ role: 'assistant', body: 'Option A' }]}
            outcome="Select Option A"
            onOutcomeChange={noop}
            saveToMemory={true}
            onSaveToMemoryChange={noop}
            onRollup={noop}
          />
          <MemoryEditorPanel
            open={memoryOpen()}
            onOpenChange={(open) => {
              if (!open) {
                closedMemory += 1;
                setMemoryOpen(false);
              }
            }}
            onSubmit={noopAsync}
          />
          <IssueDetailPanel
            open={issueOpen()}
            onOpenChange={(open) => {
              if (!open) {
                closedIssue += 1;
                setIssueOpen(false);
              }
            }}
            issue={{
              id: 'f-1234',
              title: 'Docked issue',
              status: 'open',
              priority: 2,
              kind: 'task',
              description: 'Details',
              labels: [],
              comments: [],
              comment_count: 0,
              blocking: [],
              dependencies: [],
              dependents: [],
              dependency_count: 0,
              dependent_count: 0,
            }}
            onClaim={noopAsync}
            onUnclaim={noopAsync}
            onCloseIssue={noopAsync}
            onAddComment={noopAsync}
            onAddDep={noopAsync}
          />
          <DiffReviewPanel
            open={diffOpen()}
            onOpenChange={(open) => {
              if (!open) {
                closedDiff += 1;
                setDiffOpen(false);
              }
            }}
            diff=""
            title="Test Diff"
          />
        </AppContext.Provider>
      ),
      host,
    );

    try {
      await Promise.resolve();
      expect(document.body.querySelector('[role="dialog"]')).toBeNull();
      expect(document.body.querySelector('.scrim-blur')).toBeNull();

      const ids = [
        'new-root-panel',
        'rollup-preview-panel',
        'memory-editor-panel',
        'issue-detail-panel',
        'diff-review-panel',
      ] as const;

      for (const id of ids) {
        const el = document.body.querySelector(`[data-testid="${id}"]`);
        expect(el).not.toBeNull();
        expect(el?.classList.contains('surface-floating')).toBe(true);
      }

      for (let i = 0; i < ids.length; i += 1) {
        window.dispatchEvent(new window.KeyboardEvent('keydown', { key: 'Escape', bubbles: true }));
        await Promise.resolve();
      }

      expect(closedRoot).toBe(1);
      expect(closedRollup).toBe(1);
      expect(closedMemory).toBe(1);
      expect(closedIssue).toBe(1);
      expect(closedDiff).toBe(1);
    } finally {
      dispose();
      host.remove();
    }
  });
});
