import { toast } from 'solid-sonner';
import type { DropItem } from '../../types/drop';

/** MIME payload used when dragging a drop card onto the Graph canvas. */
export const FABRIK_DROP_MIME = 'application/x-fabrik-drop';

export interface DropScratchpadDrawerProps {
  readonly items: readonly DropItem[];
  readonly open?: boolean;
  readonly overlay?: boolean;
  readonly isSorting?: boolean;
  readonly class?: string;
  readonly activeProjectId?: string | null;
  readonly activeProjectLabel?: string | null;
  readonly projectLabels?: Readonly<Record<string, string>>;
  readonly repoPath?: string | null;
  readonly onOpenInTerminal?: (opts: {
    readonly title: string;
    readonly command?: string;
    readonly cwd: string;
  }) => void;
  readonly onOpenInViewer?: (fileRef: string) => void;
  readonly onOpenChange?: (open: boolean) => void;
  readonly onCreate?: (body: string, scopedProjectId: string) => void;
  readonly onUpdate?: (item: DropItem, body: string, kind: string, scopedProjectId: string) => void;
  readonly onDelete?: (id: string) => boolean | void | Promise<boolean | void>;
  readonly onRestore?: (item: DropItem) => void;
  readonly onAutoSort?: () => void;
  readonly onDropItems?: (
    bodies: readonly string[],
    source: string,
    scopedProjectId: string,
  ) => void;
  readonly onSelectDrop?: (item: DropItem) => void;
  readonly onPromoteToRoot?: (item: DropItem) => void;
  readonly onClearAll?: () => void;
}

export function dropPayload(item: DropItem): string {
  return JSON.stringify({ id: item.id, body: item.body, kind: item.kind });
}

export function unsortedCount(items: readonly DropItem[]): number {
  return items.filter((item) => item.status === 'unsorted').length;
}

const TEXT_DROP_EXT_RE =
  /\.(?:md|markdown|txt|json|ya?ml|toml|ts|tsx|js|jsx|go|py|rs|sql|sh|css|html)$/i;
const MAX_TEXT_DROP_BYTES = 32768;

function isTextDropFile(file: File): boolean {
  return file.type.startsWith('text/') || TEXT_DROP_EXT_RE.test(file.name);
}

export async function readDroppedEntries(
  textData: string,
  files: readonly File[],
): Promise<readonly string[]> {
  const bodies: string[] = [];
  if (textData.trim() !== '') {
    bodies.push(textData.trim());
  }
  for (const file of files) {
    const filePath: unknown = Reflect.get(file, 'path');
    if (typeof filePath === 'string' && filePath.trim() !== '') {
      bodies.push(`@${filePath.trim()}`);
      continue;
    }
    if (file.size > 0 && file.size <= MAX_TEXT_DROP_BYTES && isTextDropFile(file)) {
      try {
        const text = (await file.text()).trim();
        if (text !== '') {
          bodies.push(`[${file.name}]\n${text}`);
          continue;
        }
      } catch {
        // Ignore unreadably encoded file and fall back to file name.
      }
    }
    if (file.name.trim() !== '') {
      bodies.push(file.name.trim());
    }
  }
  return bodies;
}

export function handleDragOver(event: DragEvent): void {
  event.preventDefault();
  if (event.dataTransfer !== null) {
    event.dataTransfer.dropEffect = 'copy';
  }
}

export function handleCardDragStart(event: DragEvent, item: DropItem): void {
  event.dataTransfer?.setData(FABRIK_DROP_MIME, dropPayload(item));
  event.dataTransfer?.setData('text/plain', item.body);
  if (event.dataTransfer !== null) {
    event.dataTransfer.effectAllowed = 'copy';
  }
}

export function handleCopy(item: DropItem): void {
  void navigator.clipboard
    .writeText(item.body)
    .then(() => toast.success('Copied to clipboard'))
    .catch(() => toast.error('Copy failed'));
}
