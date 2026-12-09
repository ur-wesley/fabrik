import { Show, splitProps, type JSX } from 'solid-js';
import { cn } from '../../lib/utils';
import type { DiffLayoutMode, DiffScope } from '../../stores/diff-prefs';
import { ResizableSplitPane } from '../layout/resizable-split-pane';
import { Sidebar } from '../layout/sidebar';
import { DiffFileTree } from './diff-file-tree';
import { DiffInspectorViewport } from './diff-inspector-viewport';
import { DiffToolbar } from './diff-toolbar';
import { copyClipboard, useDiffInspector } from './use-diff-inspector';
import { EmptyState } from '../ui/empty-state';

export type DiffMode = DiffLayoutMode;

export interface DiffInspectorProps {
  readonly diff: string;
  readonly mode?: DiffMode;
  readonly repoPath?: string;
  readonly defaultScope?: DiffScope;
  readonly hasJob?: boolean;
  readonly onOpenFile?: (fileRef: string) => void;
  readonly onRevealInExplorer?: (fileRef: string) => void;
  readonly onOpenInEditor?: (fileRef: string) => void;
  readonly isFullscreen?: boolean;
  readonly onToggleFullscreen?: () => void;
  readonly onFileCountChange?: (count: number) => void;
  readonly class?: string;
}

export function DiffInspector(props: DiffInspectorProps): JSX.Element {
  const [local, others] = splitProps(props, [
    'diff',
    'mode',
    'repoPath',
    'defaultScope',
    'hasJob',
    'onOpenFile',
    'onRevealInExplorer',
    'onOpenInEditor',
    'isFullscreen',
    'onToggleFullscreen',
    'onFileCountChange',
    'class',
  ]);

  const vm = useDiffInspector({
    diff: () => local.diff,
    mode: () => local.mode,
    repoPath: () => local.repoPath,
    defaultScope: () => local.defaultScope,
    hasJob: () => local.hasJob,
    onOpenFile: () => local.onOpenFile,
    onFileCountChange: () => local.onFileCountChange,
  });

  const renderViewport = (): JSX.Element => (
    <DiffInspectorViewport
      scope={vm.scope()}
      hasRepo={vm.hasRepo()}
      mode={vm.prefsStore.prefs().mode}
      wrap={vm.prefsStore.prefs().wrap}
      lineDiffType={vm.prefsStore.prefs().lineDiffType}
      activeVirtualizer={vm.activeVirtualizer()}
      windowedDocs={vm.windowedDocs()}
      topSpacerPx={vm.fileWindow().topSpacerPx}
      bottomSpacerPx={vm.fileWindow().bottomSpacerPx}
      collapsedPaths={vm.collapsedPaths()}
      loadedPairs={vm.loadedPairs()}
      loadingContextPath={vm.loadingContextPath()}
      isDiscardArmed={(path) => vm.discardGate.isArmed(path)}
      onDisarmDiscard={() => vm.discardGate.disarm()}
      onToggleCollapse={vm.toggleCollapse}
      onLoadFilePair={vm.loadFilePair}
      onOpenAtLine={local.onOpenFile !== undefined ? vm.openAtLine : undefined}
      onRevealInExplorer={local.onRevealInExplorer}
      onOpenInEditor={local.onOpenInEditor}
      onStageToggle={vm.handleStageToggle}
      onDiscardFile={vm.handleDiscardFile}
      canGitWrite={vm.canGitWrite()}
      gitWriteDeniedTitle={vm.gitWriteDeniedTitle()}
      attachSectionMeasure={vm.attachSectionMeasure}
      setScrollHostRef={vm.setScrollHostRef}
      setContentHostRef={vm.setContentHostRef}
      clearViewportRefs={vm.clearViewportRefs}
    />
  );

  const emptyDiffMessage = (): string => {
    if (vm.gitLoading()) {
      return 'Loading git diff…';
    }
    if (vm.scope() === 'job') {
      return 'No diff recorded for this step yet — switch to Working to inspect live repo changes';
    }
    return `Clean ${vm.scope()} tree — no changes detected`;
  };

  return (
    <div
      aria-label="Diff inspector"
      class={cn('flex min-h-0 flex-1 flex-col overflow-hidden bg-base', local.class)}
      {...others}
    >
      <DiffToolbar
        scope={vm.scope()}
        hasRepo={vm.hasRepo()}
        hasJob={vm.hasJob()}
        onScopeChange={(next) => {
          vm.setScope(next);
          vm.setFocusedPath(null);
          vm.discardGate.disarm();
        }}
        onRefresh={() => void vm.refreshGitDiff()}
        loading={vm.gitLoading()}
        mode={vm.prefsStore.prefs().mode}
        onToggleMode={() =>
          vm.prefsStore.update({
            mode: vm.prefsStore.prefs().mode === 'split' ? 'unified' : 'split',
          })
        }
        wrap={vm.prefsStore.prefs().wrap}
        onToggleWrap={() => vm.prefsStore.update({ wrap: !vm.prefsStore.prefs().wrap })}
        ignoreWhitespace={vm.prefsStore.prefs().ignoreWhitespace}
        onToggleWhitespace={() =>
          vm.prefsStore.update({ ignoreWhitespace: !vm.prefsStore.prefs().ignoreWhitespace })
        }
        lineDiffType={vm.prefsStore.prefs().lineDiffType}
        onCycleLineDiff={vm.cycleGranularity}
        showFileTree={vm.prefsStore.prefs().showFileTree}
        onToggleFileTree={() =>
          vm.prefsStore.update({ showFileTree: !vm.prefsStore.prefs().showFileTree })
        }
        allCollapsed={vm.allCollapsed()}
        onToggleAllCollapsed={vm.toggleAllCollapsed}
        fileCount={vm.allDocs().length}
        totalAdds={vm.totals().adds}
        totalDels={vm.totals().dels}
        hunkIndex={vm.hunkCursor()}
        totalHunks={vm.totals().hunks}
        onStepHunk={vm.stepHunk}
        searchOpen={vm.searchOpen()}
        onToggleSearch={() => {
          vm.setSearchOpen((v) => !v);
          vm.setSearchIndex(0);
        }}
        searchQuery={vm.searchQuery()}
        onSearchQueryChange={(q) => {
          vm.setSearchQuery(q);
          vm.setSearchIndex(0);
        }}
        searchMatches={vm.searchMatches()}
        searchMatchIndex={vm.searchIndex()}
        onStepSearchMatch={vm.stepSearchMatch}
        isFullscreen={local.isFullscreen}
        onToggleFullscreen={local.onToggleFullscreen}
        onCopyPatch={() => void copyClipboard(vm.activeRawDiff(), 'Patch')}
      />

      <Show when={vm.gitError() !== null}>
        <div
          role="alert"
          class="mx-2 mt-2 flex shrink-0 items-center gap-2 rounded-card border border-line bg-warning-bg px-3 py-1.5 text-body text-warning"
        >
          <span class="i-mdi-alert-outline size-4 shrink-0" aria-hidden="true" />
          <span class="min-w-0 flex-1 truncate">{vm.gitError() ?? ''}</span>
        </div>
      </Show>

      <Show when={vm.gitSnap()?.truncated === true}>
        <p class="shrink-0 border-b border-line bg-warning-bg px-3 py-1 text-body text-warning">
          Diff truncated at 2 MB for performance — filter or focus individual files.
        </p>
      </Show>

      <Show
        when={vm.allDocs().length > 0}
        fallback={
          <EmptyState class="flex-1" icon="i-mdi-file-compare" title={emptyDiffMessage()} />
        }
      >
        <div class="flex min-h-0 flex-1 overflow-hidden">
          <ResizableSplitPane
            storageKey="diff-tree-split"
            defaultSizes={[27, 73]}
            minSizes={[140, 220]}
            collapsedIndices={vm.prefsStore.prefs().showFileTree ? [] : [0]}
            collapsedSizes={['0px']}
          >
            <Sidebar
              side="left"
              mode="split-pane"
              open={vm.prefsStore.prefs().showFileTree}
              railWidth={0}
              bordered={false}
              ariaLabel="Changed files"
              class="bg-panel/25"
            >
              <DiffFileTree
                files={vm.treeDocs()}
                totalCount={vm.allDocs().length}
                repoPath={local.repoPath}
                filter={vm.fileFilter()}
                onFilterChange={vm.setFileFilter}
                activePath={vm.activePath()}
                focusedPath={vm.focusedPath()}
                onSelectFile={vm.scrollToFile}
                onToggleFocusFile={vm.setFocusedPath}
                onOpenExternal={local.onOpenInEditor ?? local.onOpenFile}
                class="w-full border-r-0"
              />
            </Sidebar>
            {renderViewport()}
          </ResizableSplitPane>
        </div>
      </Show>
    </div>
  );
}
