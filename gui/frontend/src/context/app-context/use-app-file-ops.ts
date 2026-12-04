import { createSignal, type Accessor } from 'solid-js';
import { toast } from 'solid-sonner';
import { api } from '../../lib/api';
import { getEditorPrefsStore } from '../../stores/editor-prefs';
import type { ArtifactViewerTarget, DiffReviewRequest } from './types';

export function useAppFileOps(getCurrentRepo: Accessor<string | null>) {
  const [fileViewerRef, setFileViewerRefSignal] = createSignal<string | null>(null);
  const [artifactViewerTarget, setArtifactViewerTargetSignal] =
    createSignal<ArtifactViewerTarget | null>(null);
  const [diffReview, setDiffReviewSignal] = createSignal<DiffReviewRequest | null>(null);

  const requireRepo = (): string | null => {
    const repo = getCurrentRepo();
    if (repo === null || repo === '') {
      toast.error('Open a repository first');
      return null;
    }
    return repo;
  };

  const openFileViewer = (fileRef: string): void => {
    if (requireRepo() === null) {
      return;
    }
    const trimmed = fileRef.trim();
    if (trimmed === '') {
      return;
    }
    setDiffReviewSignal(null);
    setArtifactViewerTargetSignal(null);
    setFileViewerRefSignal(trimmed);
  };

  const openArtifactViewer = (target: ArtifactViewerTarget): void => {
    setDiffReviewSignal(null);
    setFileViewerRefSignal(null);
    setArtifactViewerTargetSignal(target);
  };

  const closeFileViewer = (): void => {
    setFileViewerRefSignal(null);
    setArtifactViewerTargetSignal(null);
  };

  const closeArtifactViewer = (): void => {
    setFileViewerRefSignal(null);
    setArtifactViewerTargetSignal(null);
  };

  const openDiffReview = (request: DiffReviewRequest): void => {
    setFileViewerRefSignal(null);
    setArtifactViewerTargetSignal(null);
    setDiffReviewSignal(request);
  };

  const closeDiffReview = (): void => {
    setDiffReviewSignal(null);
  };

  const openFileInExternalEditor = async (fileRef: string): Promise<void> => {
    const repo = requireRepo();
    if (repo === null) {
      return;
    }
    const prefs = getEditorPrefsStore().prefs();
    const res = await api.openFileInEditor(repo, fileRef, prefs.preset, prefs.customCommand);
    if (!res.isOk()) {
      toast.error(res.error.message);
    }
  };

  const revealFileInExplorer = async (fileRef: string): Promise<void> => {
    const repo = requireRepo();
    if (repo === null) {
      return;
    }
    const res = await api.revealRepoFileInExplorer(repo, fileRef);
    if (!res.isOk()) {
      toast.error(res.error.message);
    }
  };

  return {
    fileViewerRef,
    setFileViewerRefSignal,
    artifactViewerTarget,
    setArtifactViewerTargetSignal,
    diffReview,
    openFileViewer,
    closeFileViewer,
    openArtifactViewer,
    closeArtifactViewer,
    openDiffReview,
    closeDiffReview,
    openFileInExternalEditor,
    revealFileInExplorer,
  };
}
