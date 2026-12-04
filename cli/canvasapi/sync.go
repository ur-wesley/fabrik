package canvasapi

import (
	"github.com/ur-wesley/fabrik/cli/internal/export"
	"github.com/ur-wesley/fabrik/cli/internal/store"
)

// ProjectConfig re-exports .fabrik/config.toml for the GUI.
type ProjectConfig = store.ProjectConfig

// SyncConfig re-exports the project [sync] section.
type SyncConfig = store.SyncConfig

// GlobalSyncConfig re-exports the machine [sync.global] section.
type GlobalSyncConfig = store.GlobalSyncConfig

// RepoSyncStatus re-exports repo sync status.
type RepoSyncStatus = export.RepoSyncStatus

// RepoSyncResult re-exports one repo pull/push/sync outcome.
type RepoSyncResult = export.RepoSyncResult

// RepoImportResult re-exports one hash-gated repo import.
type RepoImportResult = export.RepoImportResult

// RepoExportResult re-exports one enabled-store export.
type RepoExportResult = export.RepoExportResult

// GlobalSyncStatusView re-exports Tier 2 global sync status.
type GlobalSyncStatusView = export.GlobalSyncStatusInfo

// GlobalSyncResult re-exports one Tier 2 pull/push/sync outcome.
type GlobalSyncResult = export.GlobalSyncResult

// LoadProjectConfig reads .fabrik/config.toml for a repo.
func LoadProjectConfig(repoRoot string) (ProjectConfig, error) {
	return store.LoadProjectConfig(repoRoot)
}

// SaveProjectConfig validates and writes .fabrik/config.toml.
func SaveProjectConfig(repoRoot string, cfg ProjectConfig) error {
	return store.SaveProjectConfig(repoRoot, cfg)
}

// SyncStatus reports the repo sync configuration.
func SyncStatus(repoRoot string) (RepoSyncStatus, error) {
	return export.SyncRepoStatus(background(), repoRoot)
}

// SyncPull pulls and hash-gated imports the repo snapshot.
func SyncPull(repoRoot string) (RepoSyncResult, error) {
	return export.SyncRepoPull(background(), repoRoot)
}

// SyncPush exports enabled stores, commits snapshot paths, and pushes.
func SyncPush(repoRoot string) (RepoSyncResult, error) {
	return export.SyncRepoPush(background(), repoRoot)
}

// Sync pulls then pushes the repo snapshot.
func Sync(repoRoot string) (RepoSyncResult, error) {
	return export.SyncRepo(background(), repoRoot)
}

// SyncImport hash-gated imports local .fabrik/export snapshots without pushing.
func SyncImport(repoRoot string) (RepoImportResult, error) {
	return export.ImportRepoIfChanged(background(), repoRoot)
}

// SyncExport writes enabled stores without committing or pushing.
func SyncExport(repoRoot string) (RepoExportResult, error) {
	return export.ExportRepoEnabled(background(), repoRoot)
}

// LoadGlobalSyncConfig reads [sync.global] from machine settings.toml.
func LoadGlobalSyncConfig() (GlobalSyncConfig, error) {
	return store.LoadGlobalSyncConfig()
}

// SaveGlobalSyncConfig preserves unknown settings.toml fields.
func SaveGlobalSyncConfig(cfg GlobalSyncConfig) error {
	return store.SaveGlobalSyncConfig(cfg)
}

// GlobalSyncStatus reports the Tier 2 global sync configuration.
func GlobalSyncStatus() (GlobalSyncStatusView, error) {
	return export.GlobalSyncStatus(background())
}

// GlobalSync pulls then pushes the Tier 2 global sync repo.
func GlobalSync() (GlobalSyncResult, error) {
	return export.GlobalSync(background())
}

// GlobalSyncInit configures and clones the Tier 2 global sync repo.
func GlobalSyncInit(remote, dir string) (GlobalSyncStatusView, error) {
	return export.GlobalSyncInit(background(), remote, dir)
}

// GlobalSyncPull imports global memory, canvas, and flows.
func GlobalSyncPull() (GlobalSyncResult, error) {
	return export.GlobalSyncPull(background())
}

// GlobalSyncPush exports and pushes global memory, canvas, and flows.
func GlobalSyncPush() (GlobalSyncResult, error) {
	return export.GlobalSyncPush(background())
}
