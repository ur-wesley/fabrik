import { createSignal, type Accessor } from 'solid-js';
import { toast } from 'solid-sonner';
import { api } from '../../lib/api';
import { getEditorPrefsStore } from '../../stores/editor-prefs';
import type { DiffReviewRequest } from './types';

export function useAppFileOps(getCurrentRepo: Accessor<string | null>) {
  const [fileViewerRef, setFileViewerRefSignal] = createSignal<string | null>(null);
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
    setFileViewerRefSignal(trimmed);
  };

  const closeFileViewer = (): void => {
    setFileViewerRefSignal(null);
  };

  const openDiffReview = (request: DiffReviewRequest): void => {
    setFileViewerRefSignal(null);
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
    diffReview,
    openFileViewer,
    closeFileViewer,
    openDiffReview,
    closeDiffReview,
    openFileInExternalEditor,
    revealFileInExplorer,
  };
}
