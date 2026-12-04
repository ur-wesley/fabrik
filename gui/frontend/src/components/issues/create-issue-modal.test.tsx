import { describe, expect, test } from 'bun:test';
import { render } from 'solid-js/web';
import { AppContext, type AppActions, type AppState } from '../../context/app-context';
import { emptyNavTarget } from '../../lib/nav-history';
import { emptyCanvasLink } from '../../types/canvas';
import type { CreateIssueInput, Issue } from '../../types/issue';
import { CreateIssueModal } from './create-issue-modal';

const noop = (): void => undefined;
const noopAsync = async (): Promise<void> => undefined;

function createMockAppState(): AppState {
  return {
    currentRepo: 'c:/Arbeit/fabrik',
    recentRepos: [],
    openTabs: ['c:/Arbeit/fabrik'],
    pickerOpen: false,
    pickerQuery: '',
    pickerSelected: 0,
    repoInitialized: true,
    repoIsGit: true,
    initInProgress: false,
    memFilterProject: true,
    screen: 'tasks',
    settingsSection: 'workspace',
    canvas: emptyCanvasLink(),
    searchQuery: '',
    activeLaneFilter: 'all',
    isLoading: false,
    error: null,
    dropDrawerOpen: false,
    commandPaletteOpen: false,
    fileViewerRef: null,
    artifactViewerTarget: null,
    newRootTrigger: 0,
    navTarget: emptyNavTarget(),
    canGoBack: false,
    canGoForward: false,
    backLabel: '',
    forwardLabel: '',
  };
}

function createMockAppActions(): AppActions {
  return {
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
    openArtifactViewer: noop,
    closeArtifactViewer: noop,
    openFileInExternalEditor: noopAsync,
    revealFileInExplorer: noopAsync,
    goBack: noop,
    goForward: noop,
  };
}

function findDialog(): Element | null {
  return document.body.querySelector('[data-testid="create-issue-panel"]');
}

function setControlValue(el: HTMLInputElement | HTMLTextAreaElement, value: string): void {
  el.value = value;
  el.dispatchEvent(new Event('input', { bubbles: true }));
}

async function flushUi(): Promise<void> {
  await Promise.resolve();
  await new Promise((resolve) => setTimeout(resolve, 25));
}

describe('CreateIssueModal', () => {
  test('switches templates cleanly without leaking stale bug boilerplate and submits structured sections', async () => {
    const host = document.createElement('div');
    document.body.appendChild(host);

    const submitted: CreateIssueInput[] = [];
    const handleSubmit = async (input: CreateIssueInput): Promise<void> => {
      submitted.push(input);
    };
    const existingIssues: readonly Issue[] = [
      {
        id: 'f-parent1',
        title: 'Parent Epic',
        status: 'open',
        priority: 1,
        kind: 'epic',
        labels: ['ui', 'board'],
      },
    ];

    const dispose = render(
      () => (
        <AppContext.Provider value={[createMockAppState(), createMockAppActions()]}>
          <CreateIssueModal
            open={true}
            onOpenChange={noop}
            issues={existingIssues}
            onSubmit={handleSubmit}
          />
        </AppContext.Provider>
      ),
      host,
    );

    try {
      await flushUi();
      const dialog = findDialog();
      expect(dialog).not.toBeNull();

      // Default template is Agent Task
      const agentBtn = Array.from(dialog?.querySelectorAll('button') ?? []).find((b) =>
        b.textContent?.includes('Agent Task'),
      );
      expect(agentBtn?.getAttribute('aria-pressed')).toBe('true');
      expect(dialog?.querySelector('#ticket-sec-context')).not.toBeNull();

      // Switch to Bug Report
      const bugBtn = Array.from(dialog?.querySelectorAll('button') ?? []).find((b) =>
        b.textContent?.includes('Bug Report'),
      );
      bugBtn?.click();
      await flushUi();
      expect(bugBtn?.getAttribute('aria-pressed')).toBe('true');
      expect(dialog?.querySelector('#ticket-sec-steps')).not.toBeNull();

      const bugCriterion = dialog?.querySelector<HTMLInputElement>('#create-issue-acceptance');
      expect(bugCriterion?.value).toBe('Reproducer test fails before fix and passes after');

      // Switch to Feature Spec without editing — stale bug criterion must NOT leak
      const featureBtn = Array.from(dialog?.querySelectorAll('button') ?? []).find((b) =>
        b.textContent?.includes('Feature Spec'),
      );
      featureBtn?.click();
      await flushUi();
      expect(featureBtn?.getAttribute('aria-pressed')).toBe('true');
      expect(dialog?.querySelector('#ticket-sec-problem')).not.toBeNull();
      expect(dialog?.querySelector('#ticket-sec-steps')).toBeNull();
      const featureCriterion = dialog?.querySelector<HTMLInputElement>('#create-issue-acceptance');
      expect(featureCriterion?.value).toBe('');

      // Switch back to Bug Report and fill guided sections, steps, acceptance, and label chip
      bugBtn?.click();
      await flushUi();

      const titleInput = dialog?.querySelector<HTMLInputElement>('#create-issue-title');
      const summaryInput = dialog?.querySelector<HTMLTextAreaElement>('#ticket-sec-summary');
      const stepOneInput = dialog?.querySelector<HTMLInputElement>('#ticket-sec-steps');
      expect(titleInput).toBeTruthy();
      expect(summaryInput).toBeTruthy();
      expect(stepOneInput).toBeTruthy();

      if (titleInput !== null && titleInput !== undefined) {
        setControlValue(titleInput, 'Fix modal template leakage');
      }
      if (summaryInput !== null && summaryInput !== undefined) {
        setControlValue(summaryInput, 'Switching templates kept old text');
      }
      if (stepOneInput !== null && stepOneInput !== undefined) {
        setControlValue(stepOneInput, 'Open modal');
      }

      // Add a second step via button
      const addStepBtn = Array.from(dialog?.querySelectorAll('button') ?? []).find((b) =>
        b.textContent?.includes('Add step'),
      );
      addStepBtn?.click();
      await flushUi();
      const stepTwoInput = dialog?.querySelector<HTMLInputElement>(
        '[aria-label="Steps to Reproduce 2"]',
      );
      expect(stepTwoInput).toBeTruthy();
      if (stepTwoInput !== null && stepTwoInput !== undefined) {
        setControlValue(stepTwoInput, 'Click Feature Spec');
      }

      // Click a suggested label chip
      const uiChip = Array.from(dialog?.querySelectorAll('button') ?? []).find(
        (b) => b.textContent?.trim() === 'ui',
      );
      uiChip?.click();
      await flushUi();

      // Submit form
      const formEl = dialog?.querySelector('form');
      formEl?.dispatchEvent(new Event('submit', { bubbles: true, cancelable: true }));
      await flushUi();

      expect(submitted.length).toBe(1);
      expect(document.body.querySelector('[role="dialog"]')).toBeNull();
      expect(submitted[0]).toEqual({
        title: 'Fix modal template leakage',
        body: '## Summary\n\nSwitching templates kept old text\n\n## Steps to Reproduce\n\n1. Open modal\n2. Click Feature Spec',
        acceptance: '- [ ] Reproducer test fails before fix and passes after',
        kind: 'bug',
        status: 'backlog',
        priority: 2,
        parent_id: undefined,
        labels: ['ui'],
      });
    } finally {
      dispose();
      host.remove();
      await flushUi();
    }
  });

  test('syncs content across Guided, Markdown, and Preview tabs', async () => {
    const host = document.createElement('div');
    document.body.appendChild(host);

    const dispose = render(
      () => (
        <AppContext.Provider value={[createMockAppState(), createMockAppActions()]}>
          <CreateIssueModal open={true} onOpenChange={noop} onSubmit={noopAsync} />
        </AppContext.Provider>
      ),
      host,
    );

    try {
      await flushUi();
      const dialog = findDialog();
      expect(dialog).not.toBeNull();
      const contextInput = dialog?.querySelector<HTMLTextAreaElement>('#ticket-sec-context');
      expect(contextInput).toBeTruthy();
      if (contextInput !== null && contextInput !== undefined) {
        setControlValue(contextInput, 'Initial context');
      }

      const mdTab = Array.from(dialog?.querySelectorAll('[role="tab"]') ?? []).find((t) =>
        t.textContent?.includes('Markdown'),
      );
      mdTab?.dispatchEvent(new MouseEvent('click', { bubbles: true }));
      await flushUi();

      const rawDesc = dialog?.querySelector<HTMLTextAreaElement>('#create-issue-desc');
      expect(rawDesc?.value).toBe('## Context\n\nInitial context');

      if (rawDesc !== null && rawDesc !== undefined) {
        setControlValue(rawDesc, '## Context\n\nEdited in markdown\n\n## Changes\n\nUpdate modal');
      }

      const previewTab = Array.from(dialog?.querySelectorAll('[role="tab"]') ?? []).find((t) =>
        t.textContent?.includes('Preview'),
      );
      previewTab?.dispatchEvent(new MouseEvent('click', { bubbles: true }));
      await flushUi();
      expect(dialog?.textContent).toContain('Edited in markdown');
      expect(dialog?.textContent).toContain('Update modal');

      const guidedTab = Array.from(dialog?.querySelectorAll('[role="tab"]') ?? []).find((t) =>
        t.textContent?.includes('Guided'),
      );
      guidedTab?.dispatchEvent(new MouseEvent('click', { bubbles: true }));
      await flushUi();

      expect(dialog?.querySelector<HTMLTextAreaElement>('#ticket-sec-context')?.value).toBe(
        'Edited in markdown',
      );
      expect(dialog?.querySelector<HTMLTextAreaElement>('#ticket-sec-changes')?.value).toBe(
        'Update modal',
      );
    } finally {
      dispose();
      host.remove();
      await flushUi();
    }
  });

  test('retains DOM element identity and focus across sequential keystrokes in every input', async () => {
    const host = document.createElement('div');
    document.body.appendChild(host);

    const dispose = render(
      () => (
        <AppContext.Provider value={[createMockAppState(), createMockAppActions()]}>
          <CreateIssueModal open={true} onOpenChange={noop} onSubmit={noopAsync} />
        </AppContext.Provider>
      ),
      host,
    );

    try {
      await flushUi();
      const dialog = findDialog();
      expect(dialog).not.toBeNull();

      // Switch to Bug Report so we exercise title, prose textarea, steps input, acceptance input, and labels input
      const bugBtn = Array.from(dialog?.querySelectorAll('button') ?? []).find((b) =>
        b.textContent?.includes('Bug Report'),
      );
      bugBtn?.click();
      await flushUi();

      const selectors = [
        '#create-issue-title',
        '#ticket-sec-summary',
        '#ticket-sec-steps',
        '#create-issue-acceptance',
        '#create-issue-labels',
      ] as const;

      for (const selector of selectors) {
        const el = dialog?.querySelector<HTMLInputElement | HTMLTextAreaElement>(selector);
        expect(el).toBeTruthy();
        if (el === null || el === undefined) {
          continue;
        }
        el.focus();
        expect(document.activeElement).toBe(el);

        for (const typed of ['a', 'ab', 'abc']) {
          setControlValue(el, typed);
          await Promise.resolve();
          expect(dialog?.querySelector(selector)).toBe(el);
          expect(document.activeElement).toBe(el);
          expect(el.value).toBe(typed);
        }
      }
    } finally {
      dispose();
      host.remove();
      await flushUi();
    }
  });
});
