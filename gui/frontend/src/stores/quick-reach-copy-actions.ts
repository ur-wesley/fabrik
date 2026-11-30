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

  const addPaths = async (
    rawPaths: readonly string[],
    opts: {
      readonly groupId?: string;
      readonly projectKey?: string;
      readonly pinnedToRail?: boolean;
    } = {},
  ): Promise<number> => {
    let added = 0;
    for (const raw of rawPaths) {
      const trimmed = raw.trim();
      if (trimmed === '') {
        continue;
      }
      if (/^https?:\/\//iu.test(trimmed) || /^mailto:/iu.test(trimmed)) {
        let label = trimmed;
        try {
          label = new URL(trimmed).hostname || trimmed;
        } catch {
          // keep trimmed
        }
        const saved = await deps.upsertItem({
          label,
          kind: 'url',
          target: trimmed,
          group_id: opts.groupId ?? '',
          project_key: opts.projectKey ?? '',
          pinned_to_rail: opts.pinnedToRail === true,
        });
        if (saved !== null) {
          added += 1;
        }
        continue;
      }

      const probeRes = await api.qrProbePath(trimmed);
      const probe: LauncherProbeResult | null = probeRes.isOk() ? probeRes.value : null;
      const kind = toQuickReachKind(probe?.kind ?? 'file');
      const name =
        probe?.name && probe.name !== ''
          ? probe.name
          : (trimmed.replaceAll('\\', '/').split('/').at(-1) ?? trimmed);
      const saved = await deps.upsertItem({
        label: name,
        kind,
        target: probe?.abs_path && probe.abs_path !== '' ? probe.abs_path : trimmed,
        group_id: opts.groupId ?? '',
        project_key: opts.projectKey ?? '',
        pinned_to_rail: opts.pinnedToRail === true,
      });
      if (saved !== null) {
        added += 1;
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
