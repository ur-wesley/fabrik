import type {
  RepoBinaryContent,
  RepoFileContent,
} from '../../../bindings/github.com/ur-wesley/fabrik/gui/models';
import type { ArtifactViewerTarget } from '../../context/app-context/types';
import { api } from '../../lib/api';
import { createAsyncDecisionPreset } from '../../lib/decision-machine';
import { isPreviewableBinaryKind, resolveFilePreviewKind } from '../../lib/file-preview-kind';

export interface ArtifactViewerInput {
  readonly sessionId: string;
  readonly artifactId: string;
}

export interface LoadedViewerFile {
  readonly file: RepoFileContent;
  readonly binary: RepoBinaryContent | null;
  readonly binaryError: string | null;
}

/**
 * Reads one session artifact through the session allowlist (plus its previewable
 * image/PDF bytes), so provider-managed files outside the repo preview safely.
 */
export function createArtifactViewerLoader() {
  return createAsyncDecisionPreset<ArtifactViewerInput, LoadedViewerFile>({
    id: 'file-viewer:read-artifact',
    run: async (target) => {
      const res = await api.canvasChatReadArtifact(target.sessionId, target.artifactId);
      if (!res.isOk()) {
        throw new Error(res.error.message);
      }
      const loaded = res.value;
      const kind = resolveFilePreviewKind(loaded.path || target.artifactId, {
        previewKind: loaded.preview_kind,
        mimeType: loaded.mime_type,
        binary: loaded.binary,
      });
      if (loaded.exists && !loaded.is_dir && loaded.binary && isPreviewableBinaryKind(kind)) {
        const binRes = await api.canvasChatReadArtifactBinary(target.sessionId, target.artifactId);
        if (binRes.isOk()) {
          return { file: loaded, binary: binRes.value, binaryError: null };
        }
        return { file: loaded, binary: null, binaryError: binRes.error.message };
      }
      return { file: loaded, binary: null, binaryError: null };
    },
  });
}

/** `Plan · v2` for a revised artifact, `Walkthrough` for a first revision. */
export function artifactBadgeLabel(target: ArtifactViewerTarget): string {
  const kind = target.kind.trim();
  const capitalized = kind === '' ? 'Artifact' : kind.charAt(0).toUpperCase() + kind.slice(1);
  return target.revision > 1 ? `${capitalized} · v${target.revision}` : capitalized;
}

/**
 * Explorer and Code Editor act on repo files on this machine: they stay hidden for
 * external artifacts, where the path lives outside any open repository.
 */
export function artifactAllowsLocalActions(
  target: ArtifactViewerTarget | null,
  repo: string,
): boolean {
  if (target === null) {
    return true;
  }
  return target.scope === 'repo' && repo !== '';
}
