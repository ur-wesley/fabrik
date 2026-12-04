package main

import "github.com/ur-wesley/fabrik/cli/canvasapi"

// SyncService exposes Tier 1 project git sync and Tier 2 personal global sync
// over Wails RPC. Quick Reach is intentionally absent: it is machine-local and
// never synced.
type SyncService struct{}

// Status reports the repo's sync configuration without touching git or stores.
func (s *SyncService) Status(repo string) (*canvasapi.RepoSyncStatus, error) {
	st, err := canvasapi.SyncStatus(repo)
	if err != nil {
		return nil, err
	}
	return &st, nil
}

// Pull pulls the repo snapshot and hash-gated imports changed stores.
func (s *SyncService) Pull(repo string) (*canvasapi.RepoSyncResult, error) {
	res, err := canvasapi.SyncPull(repo)
	if err != nil {
		return nil, err
	}
	return &res, nil
}

// Push exports enabled stores, commits snapshot paths, and pushes.
func (s *SyncService) Push(repo string) (*canvasapi.RepoSyncResult, error) {
	res, err := canvasapi.SyncPush(repo)
	if err != nil {
		return nil, err
	}
	return &res, nil
}

// Sync pulls then pushes the repo snapshot.
func (s *SyncService) Sync(repo string) (*canvasapi.RepoSyncResult, error) {
	res, err := canvasapi.Sync(repo)
	if err != nil {
		return nil, err
	}
	return &res, nil
}

// Import hash-gated imports local .fabrik/export snapshots without pushing.
func (s *SyncService) Import(repo string) (*canvasapi.RepoImportResult, error) {
	res, err := canvasapi.SyncImport(repo)
	if err != nil {
		return nil, err
	}
	return &res, nil
}

// Export writes enabled stores without committing or pushing.
func (s *SyncService) Export(repo string) (*canvasapi.RepoExportResult, error) {
	res, err := canvasapi.SyncExport(repo)
	if err != nil {
		return nil, err
	}
	return &res, nil
}

// GlobalStatus reports the Tier 2 personal global sync configuration.
func (s *SyncService) GlobalStatus() (*canvasapi.GlobalSyncStatusView, error) {
	st, err := canvasapi.GlobalSyncStatus()
	if err != nil {
		return nil, err
	}
	return &st, nil
}

// GlobalInit configures and clones the Tier 2 personal global sync repo.
// globalDir is empty to keep the managed default location.
func (s *SyncService) GlobalInit(remote, globalDir string) (*canvasapi.GlobalSyncStatusView, error) {
	st, err := canvasapi.GlobalSyncInit(remote, globalDir)
	if err != nil {
		return nil, err
	}
	return &st, nil
}

// GlobalPull imports global memory, canvas, and flows.
func (s *SyncService) GlobalPull() (*canvasapi.GlobalSyncResult, error) {
	res, err := canvasapi.GlobalSyncPull()
	if err != nil {
		return nil, err
	}
	return &res, nil
}

// GlobalPush exports and pushes global memory, canvas, and flows.
func (s *SyncService) GlobalPush() (*canvasapi.GlobalSyncResult, error) {
	res, err := canvasapi.GlobalSyncPush()
	if err != nil {
		return nil, err
	}
	return &res, nil
}

// GlobalSync pulls then pushes the Tier 2 personal global sync repo.
func (s *SyncService) GlobalSync() (*canvasapi.GlobalSyncResult, error) {
	res, err := canvasapi.GlobalSync()
	if err != nil {
		return nil, err
	}
	return &res, nil
}
