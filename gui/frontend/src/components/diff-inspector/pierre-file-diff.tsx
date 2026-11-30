import {
  DIFFS_TAG_NAME,
  FileDiff,
  VirtualizedFileDiff,
  type Virtualizer,
  type VirtualFileMetrics,
  parseDiffFromFile,
  type FileDiffOptions,
} from '@pierre/diffs';
import { createEffect, onCleanup, onMount, type JSX } from 'solid-js';
import type { DiffLayoutMode, DiffLineGranularity } from '../../stores/diff-prefs';
import type { DiffDocumentFile } from './diff-model';
import { createResolvedDark, getDiffWorkerPool } from './diff-worker-pool';

export interface LoadedFilePair {
  readonly oldContent: string;
  readonly newContent: string;
}

export interface PierreFileDiffProps {
  readonly doc: DiffDocumentFile;
  readonly mode: DiffLayoutMode;
  readonly wrap: boolean;
  readonly lineDiffType: DiffLineGranularity;
  readonly virtualizer?: Virtualizer;
  readonly loadedPair?: LoadedFilePair | null;
  readonly onLoadFilePair?: (path: string) => Promise<LoadedFilePair | null>;
  readonly onOpenAtLine?: (path: string, line: number) => void;
}

const PIERRE_CUSTOM_CSS = `
:host {
  --diffs-font-family: var(--font-mono, 'JetBrains Mono Variable', ui-monospace, monospace);
  --diffs-font-size: 12px;
  --diffs-font-features: 'liga' 1, 'calt' 1;
  --diffs-line-height: 1.55;
  --diffs-tab-size: 2;
}
`;

const PIERRE_VIRTUAL_METRICS: Partial<VirtualFileMetrics> = {
  lineHeight: 19,
  hunkLineCount: 40,
  diffHeaderHeight: 0,
  spacing: 8,
};

export function PierreFileDiff(props: PierreFileDiffProps): JSX.Element {
  let hostRef: HTMLDivElement | undefined;
  let containerEl: HTMLElement | undefined;
  let instance: FileDiff | VirtualizedFileDiff | undefined;
  let boundVirtualizer: Virtualizer | undefined;
  const prefersDark = createResolvedDark();

  const buildOptions = (): FileDiffOptions<undefined, undefined> => ({
    theme: { light: 'github-light', dark: 'github-dark' },
    themeType: prefersDark() ? 'dark' : 'light',
    diffStyle: props.mode,
    overflow: props.wrap ? 'wrap' : 'scroll',
    lineDiffType: props.lineDiffType,
    diffIndicators: 'bars',
    hunkSeparators: 'line-info',
    expansionLineCount: 20,
    disableFileHeader: true,
    unsafeCSS: PIERRE_CUSTOM_CSS,
    loadDiffFiles:
      props.onLoadFilePair === undefined
        ? undefined
        : async (fileDiff) => {
            const loader = props.onLoadFilePair;
            const loaded = loader === undefined ? null : await loader(fileDiff.name);
            if (loaded === null) {
              return {
                oldFile: { name: fileDiff.prevName ?? fileDiff.name, contents: '' },
                newFile: { name: fileDiff.name, contents: '' },
              };
            }
            return {
              oldFile: { name: fileDiff.prevName ?? fileDiff.name, contents: loaded.oldContent },
              newFile: { name: fileDiff.name, contents: loaded.newContent },
            };
          },
    onLineClick: (lineInfo) => {
      if (lineInfo.numberColumn) {
        props.onOpenAtLine?.(props.doc.path, lineInfo.lineNumber);
      }
    },
  });

  const mountInstance = (virt: Virtualizer | undefined): FileDiff | VirtualizedFileDiff => {
    instance?.cleanUp();
    boundVirtualizer = virt;
    const opts = buildOptions();
    const created =
      virt !== undefined
        ? new VirtualizedFileDiff(opts, virt, PIERRE_VIRTUAL_METRICS, getDiffWorkerPool())
        : new FileDiff(opts, getDiffWorkerPool());
    instance = created;
    return created;
  };

  onMount(() => {
    if (hostRef === undefined) {
      return;
    }
    containerEl = document.createElement(DIFFS_TAG_NAME);
    hostRef.appendChild(containerEl);
    onCleanup(() => {
      instance?.cleanUp();
      containerEl?.remove();
      instance = undefined;
      boundVirtualizer = undefined;
      containerEl = undefined;
    });
  });

  createEffect(() => {
    const el = containerEl;
    if (el === undefined) {
      return;
    }
    const virt = props.virtualizer;
    const inst =
      instance === undefined || boundVirtualizer !== virt ? mountInstance(virt) : instance;
    const opts = buildOptions();
    inst.setOptions(opts);
    inst.setThemeType(prefersDark() ? 'dark' : 'light');

    const pair = props.loadedPair;
    if (pair !== undefined && pair !== null) {
      const fullMeta = parseDiffFromFile(
        {
          name: props.doc.oldPath ?? props.doc.path,
          contents: pair.oldContent,
          cacheKey: `old:${props.doc.path}:${pair.oldContent.length}`,
        },
        {
          name: props.doc.path,
          contents: pair.newContent,
          cacheKey: `new:${props.doc.path}:${pair.newContent.length}`,
        },
      );
      inst.render({
        fileDiff: fullMeta,
        fileContainer: el,
      });
      return;
    }

    inst.render({
      fileDiff: props.doc.metadata,
      fileContainer: el,
    });
  });

  return (
    <div
      ref={(el) => {
        hostRef = el;
      }}
      class="min-w-0 w-full overflow-hidden bg-base"
    />
  );
}
