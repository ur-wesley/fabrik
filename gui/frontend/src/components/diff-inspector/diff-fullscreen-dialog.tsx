import type { JSX } from 'solid-js';
import {
  DEFAULT_SPLIT_WIDTHS,
  SPLIT_MIN_WIDTH,
  SPLIT_WIDE_MAX_WIDTH,
  splitPaneKey,
} from '../../core/constants';
import type { DiffScope } from '../../stores/diff-prefs';
import { DockedPanel, DockedPanelHeader, DockedPanelTitle } from '../layout/docked-panel';
import { DiffInspector } from './diff-inspector';

export interface DiffReviewPanelProps {
  readonly open: boolean;
  readonly onOpenChange: (open: boolean) => void;
  readonly title?: string;
  readonly diff: string;
  readonly repoPath?: string;
  readonly defaultScope?: DiffScope;
  readonly hasJob?: boolean;
  readonly onOpenFile?: (fileRef: string) => void;
  readonly onRevealInExplorer?: (fileRef: string) => void;
  readonly onOpenInEditor?: (fileRef: string) => void;
}

export type DiffFullscreenDialogProps = DiffReviewPanelProps;

export function DiffReviewPanel(props: DiffReviewPanelProps): JSX.Element {
  return (
    <DockedPanel
      open={props.open}
      onClose={() => props.onOpenChange(false)}
      variant="peek"
      ariaLabel={props.title ?? 'Diff Review'}
      defaultSize={DEFAULT_SPLIT_WIDTHS['diff-review'] ?? 720}
      minSize={SPLIT_MIN_WIDTH}
      maxSize={SPLIT_WIDE_MAX_WIDTH}
      storageKey={splitPaneKey('diff-review')}
      data-testid="diff-review-panel"
    >
      <DockedPanelHeader
        onClose={() => props.onOpenChange(false)}
        closeLabel="Close diff review"
        class="px-3 py-2"
      >
        <DockedPanelTitle class="flex items-center gap-2 text-sm">
          <span class="i-mdi-file-compare size-4 text-accent-text" aria-hidden="true" />
          <span class="truncate">{props.title ?? 'Diff Review'}</span>
        </DockedPanelTitle>
      </DockedPanelHeader>
      <div class="flex min-h-0 flex-1 flex-col overflow-hidden">
        <DiffInspector
          diff={props.diff}
          repoPath={props.repoPath}
          defaultScope={props.defaultScope}
          hasJob={props.hasJob}
          onOpenFile={props.onOpenFile}
          onRevealInExplorer={props.onRevealInExplorer}
          onOpenInEditor={props.onOpenInEditor}
          isFullscreen={true}
          onToggleFullscreen={() => props.onOpenChange(false)}
        />
      </div>
    </DockedPanel>
  );
}

export const DiffFullscreenDialog = DiffReviewPanel;
