package main

// remoteDeniedMethods lists core-service methods that a remote client may never call.
// They open native dialogs, touch the local CLI install, or drive the host desktop. SuggestDirectories,
// BrowseDirectories, DiscoverOpenCodeProjects, and CloneRepo reach folders by path without a root check
// of their own, so remotes use the ServerInfoService equivalents, which confine themselves to the shared
// roots. RecoverOrphans is store-wide maintenance: it re-queues work of every project on this machine, so
// no single project can be checked for it and remotes may not call it.
//
//nolint:gochecknoglobals // read-only policy table.
var remoteDeniedMethods = map[string]bool{
	"WorkspaceService.SelectDirectory":          true,
	"WorkspaceService.SelectCLIBinary":          true,
	"WorkspaceService.ClearCustomCLIPath":       true,
	"WorkspaceService.InstallOrUpdateCLI":       true,
	"WorkspaceService.SuggestDirectories":       true,
	"WorkspaceService.BrowseDirectories":        true,
	"WorkspaceService.DiscoverOpenCodeProjects": true,
	"WorkspaceService.CloneRepo":                true,
	"WorkspaceService.CreateProject":            true,
	"WorkspaceService.DefaultProjectsDir":       true,
	"SchedulerService.RecoverOrphans":           true,
	// SetT3Backend is a startup/test wiring seam, not an RPC.
	"ChatService.SetT3Backend": true,
}
