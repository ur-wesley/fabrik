import { api } from '../../lib/api';
import { queryClient } from '../../lib/query-client';

/** Read-only settings probes: cached for half a minute so pane revisits never re-ask. */
const READ_STALE_MS = 30_000;

export async function readGlobalSyncStatus(fresh = false) {
  return queryClient.fetchQuery({
    queryKey: ['settings', 'global-sync-status'] as const,
    queryFn: () => api.syncGlobalStatus(),
    staleTime: fresh ? 0 : READ_STALE_MS,
  });
}

export async function readDetectedEditors(fresh = false) {
  return queryClient.fetchQuery({
    queryKey: ['settings', 'editors'] as const,
    queryFn: () => api.detectEditors(),
    staleTime: fresh ? 0 : READ_STALE_MS,
  });
}
