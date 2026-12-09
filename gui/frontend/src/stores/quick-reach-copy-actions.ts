import { createSignal, type Accessor, type Setter } from 'solid-js';
import { toast } from 'solid-sonner';
import { api } from '../lib/api';
import {
  toQuickReachKind,
  type LauncherProbeResult,
  type QuickReachCopyConflict,
  type QuickReachCopyResult,
  type QuickReachItem,
  type QuickReachKind,
} from '../types/quick-reach';
import { nowISO } from './quick-reach-helpers';

export interface PendingCopyConflict {
  readonly itemId: string;
  readonly targetLabel: string;
  readonly targetDir: string;
  readonly sources: readonly string[];
  readonly conflicts: readonly string[];
  readonly repoPath: string;
}

function normalizeTargetForCompare(raw: string): string {
  const trimmed = raw.trim();
  const stripped = trimmed.replace(/[\\/]+$/u, '');
  const base = stripped === '' ? trimmed : stripped;
  const isWindowsStyle = base.includes('\\') || /^[A-Za-z]:/u.test(base) || base.startsWith('\\\\');
  return isWindowsStyle ? base.toLowerCase() : base;
}

function findDuplicateItem(
  items: readonly QuickReachItem[],
  query: {
    readonly normalizedTarget: string;
    readonly projectKey: string;
    readonly groupId: string;
    readonly pinnedToRail: boolean;
  },
): QuickReachItem | undefined {
  return items.find(
    (it) =>
      normalizeTargetForCompare(it.target) === query.normalizedTarget &&
      (it.project_key ?? '') === query.projectKey &&
      (query.pinnedToRail || (it.group_id ?? '') === query.groupId),
  );
}

function isUrlTarget(trimmed: string): boolean {
  return /^https?:\/\//iu.test(trimmed) || /^mailto:/iu.test(trimmed);
}

function urlLabelForTarget(trimmed: string): string {
  try {
    return new URL(trimmed).hostname || trimmed;
  } catch {
    return trimmed;
  }
}

export function createQuickReachCopyActions(deps: {
  readonly items: Accessor<readonly QuickReachItem[]>;
  readonly setItems: Setter<readonly QuickReachItem[]>;
  readonly getActiveRepoPath: () => string;
  readonly upsertItem: (
    input: Partial<QuickReachItem> & {
      readonly label: string;
      readonly kind: QuickReachKind;
      readonly target: string;
    },
  ) => Promise<QuickReachItem | null>;
}) {
  const [pendingCopyConflict, setPendingCopyConflict] = createSignal<PendingCopyConflict | null>(
    null,
  );

  const copyToDirItem = async (
    itemId: string,
    rawSources: readonly string[],
    repoPath: string | null = null,
    conflict: QuickReachCopyConflict = 'ask',
  ): Promise<QuickReachCopyResult | null> => {
    const cleanSources = rawSources.map((s) => s.trim()).filter((s) => s !== '');
    if (cleanSources.length === 0) {
      toast.error('Only existing files or folders can be copied');
      return null;
    }
    const targetItem = deps.items().find((it) => it.id === itemId);
    if (targetItem !== undefined && targetItem.kind !== 'dir') {
      return null;
    }
    const resolvedRepo = (repoPath ?? deps.getActiveRepoPath()).trim();
    const res = await api.qrCopyToItemDir({
      itemId,
      sources: cleanSources,
      repoPath: resolvedRepo,
      conflict,
    });
    if (res.isErr()) {
      toast.error(res.error.message);
      return null;
    }
    const val = res.value;
    if (val.conflicts.length > 0) {
      setPendingCopyConflict({
        itemId,
        targetLabel: targetItem?.label ?? 'Directory',
        targetDir: val.target_dir,
        sources: cleanSources,
        conflicts: val.conflicts,
        repoPath: resolvedRepo,
      });
      return val;
    }

    const dirName = targetItem?.label || 'directory';
    if (val.copied > 0) {
      const now = nowISO();
      deps.setItems((prev) =>
        prev.map((it) =>
          it.id === itemId ? { ...it, use_count: it.use_count + 1, last_used_at: now } : it,
        ),
      );
      const extras: string[] = [];
      if (val.skipped > 0) {
        extras.push(`${val.skipped} skipped`);
      }
      if (val.failed > 0) {
        extras.push(`${val.failed} failed`);
      }
      const suffix = extras.length > 0 ? ` (${extras.join(', ')})` : '';
      toast.success(
        `Copied ${val.copied} item${val.copied === 1 ? '' : 's'} to ${dirName}${suffix}`,
      );
      return val;
    }

    if (val.failed > 0) {
      const firstErr = val.entries.find((e) => e.status === 'error')?.error;
      toast.error(firstErr || `Failed to copy to ${dirName}`);
      return val;
    }

    if (val.skipped > 0) {
      const firstSkip = val.entries.find((e) => e.status === 'skipped')?.error;
      toast.info(firstSkip ? `Skipped: ${firstSkip}` : `Skipped copy to ${dirName}`);
    }
    return val;
  };

  const resolvePendingCopyConflict = async (
    decision: 'rename' | 'overwrite' | 'skip' | 'cancel',
  ): Promise<void> => {
    const pending = pendingCopyConflict();
    setPendingCopyConflict(null);
    if (pending === null || decision === 'cancel') {
      return;
    }
    await copyToDirItem(pending.itemId, pending.sources, pending.repoPath, decision);
  };

  const pinDuplicateIfNeeded = async (
    existing: QuickReachItem,
    pinnedToRail: boolean,
  ): Promise<number> => {
    if (!pinnedToRail || existing.pinned_to_rail) {
      return 0;
    }
    const saved = await deps.upsertItem({ ...existing, pinned_to_rail: true });
    return saved !== null ? 1 : 0;
  };

  const addUrlPath = async (
    trimmed: string,
    groupId: string,
    projectKey: string,
    pinnedToRail: boolean,
  ): Promise<number> => {
    const normalizedNew = normalizeTargetForCompare(trimmed);
    const existing = findDuplicateItem(deps.items(), {
      normalizedTarget: normalizedNew,
      projectKey,
      groupId,
      pinnedToRail,
    });
    if (existing !== undefined) {
      return pinDuplicateIfNeeded(existing, pinnedToRail);
    }
    const saved = await deps.upsertItem({
      label: urlLabelForTarget(trimmed),
      kind: 'url',
      target: trimmed,
      group_id: groupId,
      project_key: projectKey,
      pinned_to_rail: pinnedToRail,
    });
    return saved !== null ? 1 : 0;
  };

  const addFilePath = async (
    trimmed: string,
    groupId: string,
    projectKey: string,
    pinnedToRail: boolean,
  ): Promise<number> => {
    const probeRes = await api.qrProbePath(trimmed);
    const probe: LauncherProbeResult | null = probeRes.isOk() ? probeRes.value : null;
    const kind = toQuickReachKind(probe?.kind ?? 'file');
    const fallbackName = trimmed.replaceAll('\\', '/').split('/').at(-1) ?? trimmed;
    const name = probe?.name && probe.name !== '' ? probe.name : fallbackName;
    const finalTarget = probe?.abs_path && probe.abs_path !== '' ? probe.abs_path : trimmed;
    const normalizedNew = normalizeTargetForCompare(finalTarget);
    const existing = findDuplicateItem(deps.items(), {
      normalizedTarget: normalizedNew,
      projectKey,
      groupId,
      pinnedToRail,
    });
    if (existing !== undefined) {
      return pinDuplicateIfNeeded(existing, pinnedToRail);
    }
    const saved = await deps.upsertItem({
      label: name,
      kind,
      target: finalTarget,
      group_id: groupId,
      project_key: projectKey,
      pinned_to_rail: pinnedToRail,
    });
    return saved !== null ? 1 : 0;
  };

  const addPaths = async (
    rawPaths: readonly string[],
    opts: {
      readonly groupId?: string;
      readonly projectKey?: string;
      readonly pinnedToRail?: boolean;
    } = {},
  ): Promise<number> => {
    const groupId = opts.groupId ?? '';
    const projectKey = opts.projectKey ?? '';
    const pinnedToRail = opts.pinnedToRail === true;
    let added = 0;
    for (const raw of rawPaths) {
      const trimmed = raw.trim();
      if (trimmed === '') {
        continue;
      }
      if (isUrlTarget(trimmed)) {
        added += await addUrlPath(trimmed, groupId, projectKey, pinnedToRail);
      } else {
        added += await addFilePath(trimmed, groupId, projectKey, pinnedToRail);
      }
    }
    return added;
  };

  const pickAndAddPaths = async (
    pickerKind: 'file' | 'dir',
    opts: { readonly groupId?: string; readonly projectKey?: string; readonly initialDir?: string },
  ): Promise<number> => {
    const res = await api.qrPickPaths(pickerKind, opts.initialDir ?? '');
    if (res.isErr()) {
      toast.error(res.error.message);
      return 0;
    }
    if (res.value.length === 0) {
      return 0;
    }
    return addPaths(res.value, opts);
  };

  return {
    pendingCopyConflict,
    copyToDirItem,
    resolvePendingCopyConflict,
    addPaths,
    pickAndAddPaths,
  };
}
