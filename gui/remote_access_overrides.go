package main

import "github.com/ur-wesley/fabrik/gui/internal/remoteserver"

// remoteAccessOverrides classifies remote methods whose inferred access is missing or wrong. An entry
// replaces the inference for its method entirely. cmd/gen-remote-pathargs reads this literal, so every
// entry must be a keyed remoteserver.MethodAccess literal. Every key must name a remote method: the
// generator fails on an override for an unknown method, so renamed or removed methods are caught.
//
// Non-read methods without a resource are machine_setup and global when they change machine-wide
// settings or install things. Reads that take no project data are global. Reads that take a project
// are view with the project resource. Everything else follows the service default in the generator.
//
//nolint:gochecknoglobals // generated-input policy table, read by cmd/gen-remote-pathargs.
var remoteAccessOverrides = map[string]remoteserver.MethodAccess{
	// CanvasService
	"CanvasService.ArchiveThought":    {Cap: remoteserver.CapEdit, Scope: remoteserver.ScopeResource, Resources: []remoteserver.ResourceArg{{Index: 0, Kind: remoteserver.ResThought, Field: "thought_id"}}},
	"CanvasService.CompressionStatus": {Cap: remoteserver.CapView, Scope: remoteserver.ScopeGlobal},
	"CanvasService.CreateEdge":        {Cap: remoteserver.CapEdit, Scope: remoteserver.ScopeResource, Resources: []remoteserver.ResourceArg{{Index: 0, Kind: remoteserver.ResBoard}, {Index: 1, Kind: remoteserver.ResThought}, {Index: 2, Kind: remoteserver.ResThought}}},
	"CanvasService.DecideCommit":      {Cap: remoteserver.CapEdit, Scope: remoteserver.ScopeResource, Resources: []remoteserver.ResourceArg{{Index: 0, Kind: remoteserver.ResThought}, {Index: 1, Kind: remoteserver.ResBranch}}},
	"CanvasService.DeleteBoard":       {Cap: remoteserver.CapEdit, Scope: remoteserver.ScopeResource, Resources: []remoteserver.ResourceArg{{Index: 0, Kind: remoteserver.ResBoard}}},
	"CanvasService.DeleteBranch":      {Cap: remoteserver.CapEdit, Scope: remoteserver.ScopeResource, Resources: []remoteserver.ResourceArg{{Index: 0, Kind: remoteserver.ResBranch}}},
	"CanvasService.DeleteEdge":        {Cap: remoteserver.CapEdit, Scope: remoteserver.ScopeResource, Resources: []remoteserver.ResourceArg{{Index: 0, Kind: remoteserver.ResEdge}}},
	"CanvasService.DeleteProject":     {Cap: remoteserver.CapEdit, Scope: remoteserver.ScopeResource, Resources: []remoteserver.ResourceArg{{Index: 0, Kind: remoteserver.ResProject}}},
	"CanvasService.DeleteThought":     {Cap: remoteserver.CapEdit, Scope: remoteserver.ScopeResource, Resources: []remoteserver.ResourceArg{{Index: 0, Kind: remoteserver.ResThought}}},
	"CanvasService.GetBoard":          {Cap: remoteserver.CapView, Scope: remoteserver.ScopeResource, Resources: []remoteserver.ResourceArg{{Index: 0, Kind: remoteserver.ResBoard}}},
	"CanvasService.GetBranch":         {Cap: remoteserver.CapView, Scope: remoteserver.ScopeResource, Resources: []remoteserver.ResourceArg{{Index: 0, Kind: remoteserver.ResBranch}}},
	"CanvasService.GetConfig":         {Cap: remoteserver.CapView, Scope: remoteserver.ScopeGlobal},
	"CanvasService.GetEdge":           {Cap: remoteserver.CapView, Scope: remoteserver.ScopeResource, Resources: []remoteserver.ResourceArg{{Index: 0, Kind: remoteserver.ResEdge}}},
	"CanvasService.GetProject":        {Cap: remoteserver.CapView, Scope: remoteserver.ScopeResource, Resources: []remoteserver.ResourceArg{{Index: 0, Kind: remoteserver.ResProject}}},
	"CanvasService.GetThought":        {Cap: remoteserver.CapView, Scope: remoteserver.ScopeResource, Resources: []remoteserver.ResourceArg{{Index: 0, Kind: remoteserver.ResThought}}},
	"CanvasService.LinkRepo":          {Cap: remoteserver.CapEdit, Scope: remoteserver.ScopeResource, Resources: []remoteserver.ResourceArg{{Index: 0, Kind: remoteserver.ResProject}, {Index: 1, Kind: remoteserver.ResPath}}},
	"CanvasService.LinkThoughtIssue":  {Cap: remoteserver.CapEdit, Scope: remoteserver.ScopeResource, Resources: []remoteserver.ResourceArg{{Index: 0, Kind: remoteserver.ResThought}, {Index: 2, Kind: remoteserver.ResPath}}},
	// repoPath may be empty: the board's own repo is used.
	"CanvasService.ListProjectFiles":    {Cap: remoteserver.CapView, Scope: remoteserver.ScopeResource, Resources: []remoteserver.ResourceArg{{Index: 0, Kind: remoteserver.ResBoard}, {Index: 1, Kind: remoteserver.ResPath, Optional: true}}},
	"CanvasService.ListProjects":        {Cap: remoteserver.CapView, Scope: remoteserver.ScopeFiltered},
	"CanvasService.MostRecentProject":   {Cap: remoteserver.CapView, Scope: remoteserver.ScopeFiltered},
	"CanvasService.MoveThoughtToBranch": {Cap: remoteserver.CapEdit, Scope: remoteserver.ScopeResource, Resources: []remoteserver.ResourceArg{{Index: 0, Kind: remoteserver.ResThought}, {Index: 1, Kind: remoteserver.ResBranch}}},
	"CanvasService.MoveThoughtsToBoard": {Cap: remoteserver.CapEdit, Scope: remoteserver.ScopeResource, Resources: []remoteserver.ResourceArg{{Index: 0, Kind: remoteserver.ResThought, Each: true}, {Index: 1, Kind: remoteserver.ResBoard}}},
	"CanvasService.RenameBoard":         {Cap: remoteserver.CapEdit, Scope: remoteserver.ScopeResource, Resources: []remoteserver.ResourceArg{{Index: 0, Kind: remoteserver.ResBoard}}},
	"CanvasService.RenameProject":       {Cap: remoteserver.CapEdit, Scope: remoteserver.ScopeResource, Resources: []remoteserver.ResourceArg{{Index: 0, Kind: remoteserver.ResProject}}},
	"CanvasService.ResetConfig":         {Cap: remoteserver.CapMachineSetup, Scope: remoteserver.ScopeGlobal},
	"CanvasService.SaveConfig":          {Cap: remoteserver.CapMachineSetup, Scope: remoteserver.ScopeGlobal},
	"CanvasService.SetBranchStatus":     {Cap: remoteserver.CapEdit, Scope: remoteserver.ScopeResource, Resources: []remoteserver.ResourceArg{{Index: 0, Kind: remoteserver.ResBranch}}},
	"CanvasService.SetPositions":        {Cap: remoteserver.CapEdit, Scope: remoteserver.ScopeResource, Resources: []remoteserver.ResourceArg{{Index: 0, Kind: remoteserver.ResThought, Each: true, Field: "thought_id"}}},
	"CanvasService.TestDecisionModel":   {Cap: remoteserver.CapMachineSetup, Scope: remoteserver.ScopeGlobal},
	"CanvasService.ThinkMerge":          {Cap: remoteserver.CapEdit, Scope: remoteserver.ScopeResource, Resources: []remoteserver.ResourceArg{{Index: 0, Kind: remoteserver.ResThought}, {Index: 1, Kind: remoteserver.ResThought}}},
	"CanvasService.TouchBoard":          {Cap: remoteserver.CapEdit, Scope: remoteserver.ScopeResource, Resources: []remoteserver.ResourceArg{{Index: 0, Kind: remoteserver.ResBoard}}},
	"CanvasService.TouchProject":        {Cap: remoteserver.CapEdit, Scope: remoteserver.ScopeResource, Resources: []remoteserver.ResourceArg{{Index: 0, Kind: remoteserver.ResProject}}},
	"CanvasService.UnlinkRepo":          {Cap: remoteserver.CapEdit, Scope: remoteserver.ScopeResource, Resources: []remoteserver.ResourceArg{{Index: 0, Kind: remoteserver.ResProject}}},
	"CanvasService.UpdateBranch":        {Cap: remoteserver.CapEdit, Scope: remoteserver.ScopeResource, Resources: []remoteserver.ResourceArg{{Index: 0, Kind: remoteserver.ResBranch}}},
	"CanvasService.UpdateEdge":          {Cap: remoteserver.CapEdit, Scope: remoteserver.ScopeResource, Resources: []remoteserver.ResourceArg{{Index: 0, Kind: remoteserver.ResEdge}}},
	"CanvasService.UpdateThought":       {Cap: remoteserver.CapEdit, Scope: remoteserver.ScopeResource, Resources: []remoteserver.ResourceArg{{Index: 0, Kind: remoteserver.ResThought}}},

	// ChatService
	// Fixed tool version/status probe; no user-controlled command.
	"ChatService.ACPDiscovery": {Cap: remoteserver.CapView, Scope: remoteserver.ScopeGlobal},
	// Fixed tool version/status probe; no user-controlled command.
	"ChatService.ACPUsage": {Cap: remoteserver.CapView, Scope: remoteserver.ScopeGlobal},
	// Fixed tool version/status probe; no user-controlled command.
	"ChatService.CheckProviderVersions": {Cap: remoteserver.CapView, Scope: remoteserver.ScopeGlobal},
	"ChatService.FlowEvaluateGate":      {Cap: remoteserver.CapChat, Scope: remoteserver.ScopeResource, Resources: []remoteserver.ResourceArg{{Index: 0, Kind: remoteserver.ResBoard, Field: "board_id"}, {Index: 0, Kind: remoteserver.ResThought, Field: "root_id"}}},
	"ChatService.GetSession":            {Cap: remoteserver.CapView, Scope: remoteserver.ScopeResource, Resources: []remoteserver.ResourceArg{{Index: 0, Kind: remoteserver.ResChatSession}}},
	// repoPath may be empty: the session's own project is then the resource, and it is checked.
	"ChatService.GetSessionTools":         {Cap: remoteserver.CapView, Scope: remoteserver.ScopeResource, Resources: []remoteserver.ResourceArg{{Index: 0, Kind: remoteserver.ResChatSession}, {Index: 1, Kind: remoteserver.ResPath, Optional: true}}},
	"ChatService.RecheckSessionMCP":       {Cap: remoteserver.CapChat, Scope: remoteserver.ScopeResource, Resources: []remoteserver.ResourceArg{{Index: 0, Kind: remoteserver.ResChatSession}, {Index: 1, Kind: remoteserver.ResPath, Optional: true}}},
	"ChatService.SetSessionTools":         {Cap: remoteserver.CapChat, Scope: remoteserver.ScopeResource, Resources: []remoteserver.ResourceArg{{Index: 0, Kind: remoteserver.ResChatSession}, {Index: 1, Kind: remoteserver.ResPath, Optional: true}}},
	"ChatService.History":                 {Cap: remoteserver.CapView, Scope: remoteserver.ScopeResource, Resources: []remoteserver.ResourceArg{{Index: 0, Kind: remoteserver.ResChatSession}}},
	"ChatService.InstallOrUpdateProvider": {Cap: remoteserver.CapMachineSetup, Scope: remoteserver.ScopeGlobal},
	"ChatService.ListActiveSessions":      {Cap: remoteserver.CapView, Scope: remoteserver.ScopeFiltered},
	// Fixed tool version/status probe; no user-controlled command.
	"ChatService.ListModels": {Cap: remoteserver.CapView, Scope: remoteserver.ScopeGlobal},
	// A rewind restores agent-written files and cuts the transcript: it writes, so it needs edit.
	"ChatService.Rewind": {Cap: remoteserver.CapEdit, Scope: remoteserver.ScopeResource, Resources: []remoteserver.ResourceArg{{Index: 0, Kind: remoteserver.ResChatSession}}},
	// Reading one finished turn's checkpoint is a view of the session.
	"ChatService.TurnChanges": {Cap: remoteserver.CapView, Scope: remoteserver.ScopeResource, Resources: []remoteserver.ResourceArg{{Index: 0, Kind: remoteserver.ResChatSession}}},
	// Undoing a turn's files writes the working tree, so it needs edit.
	"ChatService.UndoTurn":           {Cap: remoteserver.CapEdit, Scope: remoteserver.ScopeResource, Resources: []remoteserver.ResourceArg{{Index: 0, Kind: remoteserver.ResChatSession}}},
	"ChatService.UpdateAllProviders": {Cap: remoteserver.CapMachineSetup, Scope: remoteserver.ScopeGlobal},

	// ProjectConfigService: the repo path gates .fabrik/config.toml reads and writes.
	"ProjectConfigService.Get":  {Cap: remoteserver.CapView, Scope: remoteserver.ScopeResource, Resources: []remoteserver.ResourceArg{{Index: 0, Kind: remoteserver.ResPath}}},
	"ProjectConfigService.Save": {Cap: remoteserver.CapEdit, Scope: remoteserver.ScopeResource, Resources: []remoteserver.ResourceArg{{Index: 0, Kind: remoteserver.ResPath}}},

	// SyncService: repo sync writes snapshots and git refs, so it is git_write scoped to the repo.
	// Tier 2 global sync touches the host's machine-wide stores, so its actions are machine_setup.
	"SyncService.Status":       {Cap: remoteserver.CapView, Scope: remoteserver.ScopeResource, Resources: []remoteserver.ResourceArg{{Index: 0, Kind: remoteserver.ResPath}}},
	"SyncService.Pull":         {Cap: remoteserver.CapGitWrite, Scope: remoteserver.ScopeResource, Resources: []remoteserver.ResourceArg{{Index: 0, Kind: remoteserver.ResPath}}},
	"SyncService.Push":         {Cap: remoteserver.CapGitWrite, Scope: remoteserver.ScopeResource, Resources: []remoteserver.ResourceArg{{Index: 0, Kind: remoteserver.ResPath}}},
	"SyncService.Sync":         {Cap: remoteserver.CapGitWrite, Scope: remoteserver.ScopeResource, Resources: []remoteserver.ResourceArg{{Index: 0, Kind: remoteserver.ResPath}}},
	"SyncService.Import":       {Cap: remoteserver.CapGitWrite, Scope: remoteserver.ScopeResource, Resources: []remoteserver.ResourceArg{{Index: 0, Kind: remoteserver.ResPath}}},
	"SyncService.Export":       {Cap: remoteserver.CapGitWrite, Scope: remoteserver.ScopeResource, Resources: []remoteserver.ResourceArg{{Index: 0, Kind: remoteserver.ResPath}}},
	"SyncService.GlobalStatus": {Cap: remoteserver.CapView, Scope: remoteserver.ScopeGlobal},
	"SyncService.GlobalInit":   {Cap: remoteserver.CapMachineSetup, Scope: remoteserver.ScopeGlobal},
	"SyncService.GlobalPull":   {Cap: remoteserver.CapMachineSetup, Scope: remoteserver.ScopeGlobal},
	"SyncService.GlobalPush":   {Cap: remoteserver.CapMachineSetup, Scope: remoteserver.ScopeGlobal},
	"SyncService.GlobalSync":   {Cap: remoteserver.CapMachineSetup, Scope: remoteserver.ScopeGlobal},

	// HomeService
	"HomeService.ApplyChangeSet":   {Cap: remoteserver.CapEdit, Scope: remoteserver.ScopeResource, Resources: []remoteserver.ResourceArg{{Index: 0, Kind: remoteserver.ResChangeSet}}},
	"HomeService.DiscardChangeSet": {Cap: remoteserver.CapEdit, Scope: remoteserver.ScopeResource, Resources: []remoteserver.ResourceArg{{Index: 0, Kind: remoteserver.ResChangeSet}}},
	"HomeService.ListChangeSets":   {Cap: remoteserver.CapView, Scope: remoteserver.ScopeFiltered},
	"HomeService.UndoChangeSet":    {Cap: remoteserver.CapEdit, Scope: remoteserver.ScopeResource, Resources: []remoteserver.ResourceArg{{Index: 0, Kind: remoteserver.ResChangeSet}}},

	// MemoryService: the project argument is a memory project name, not a fabrik project, so only the repo is checked.
	"MemoryService.List":     {Cap: remoteserver.CapView, Scope: remoteserver.ScopeResource, Resources: []remoteserver.ResourceArg{{Index: 0, Kind: remoteserver.ResPath}}},
	"MemoryService.Search":   {Cap: remoteserver.CapView, Scope: remoteserver.ScopeResource, Resources: []remoteserver.ResourceArg{{Index: 0, Kind: remoteserver.ResPath}}},
	"MemoryService.Timeline": {Cap: remoteserver.CapEdit, Scope: remoteserver.ScopeResource, Resources: []remoteserver.ResourceArg{{Index: 0, Kind: remoteserver.ResPath}}},

	// SchedulerService
	"SchedulerService.ImportImprove":     {Cap: remoteserver.CapRun, Scope: remoteserver.ScopeResource, Resources: []remoteserver.ResourceArg{{Index: 0, Kind: remoteserver.ResBoard}, {Index: 1, Kind: remoteserver.ResImproveItem}, {Index: 3, Kind: remoteserver.ResPath}}},
	"SchedulerService.ReorderQueueJobs":  {Cap: remoteserver.CapRun, Scope: remoteserver.ScopeResource, Resources: []remoteserver.ResourceArg{{Index: 0, Kind: remoteserver.ResBoard}, {Index: 1, Kind: remoteserver.ResQueueJob, Each: true}}},
	"SchedulerService.Rollup":            {Cap: remoteserver.CapRun, Scope: remoteserver.ScopeResource, Resources: []remoteserver.ResourceArg{{Index: 0, Kind: remoteserver.ResBoard}, {Index: 1, Kind: remoteserver.ResThought}, {Index: 2, Kind: remoteserver.ResThought}, {Index: 4, Kind: remoteserver.ResChatSession}}},
	"SchedulerService.DeleteDropItem":    {Cap: remoteserver.CapRun, Scope: remoteserver.ScopeResource, Resources: []remoteserver.ResourceArg{{Index: 0, Kind: remoteserver.ResDropItem}}},
	"SchedulerService.DeleteImproveItem": {Cap: remoteserver.CapRun, Scope: remoteserver.ScopeResource, Resources: []remoteserver.ResourceArg{{Index: 0, Kind: remoteserver.ResImproveItem}}},
	"SchedulerService.DeleteOutcome":     {Cap: remoteserver.CapRun, Scope: remoteserver.ScopeResource, Resources: []remoteserver.ResourceArg{{Index: 0, Kind: remoteserver.ResOutcome}}},
	"SchedulerService.DeleteQueueJob":    {Cap: remoteserver.CapRun, Scope: remoteserver.ScopeResource, Resources: []remoteserver.ResourceArg{{Index: 0, Kind: remoteserver.ResQueueJob}}},
	"SchedulerService.FeatureGantt":      {Cap: remoteserver.CapView, Scope: remoteserver.ScopeResource, Resources: []remoteserver.ResourceArg{{Index: 0, Kind: remoteserver.ResBoard}, {Index: 1, Kind: remoteserver.ResThought}}},
	"SchedulerService.GetDropItem":       {Cap: remoteserver.CapView, Scope: remoteserver.ScopeResource, Resources: []remoteserver.ResourceArg{{Index: 0, Kind: remoteserver.ResDropItem}}},
	"SchedulerService.GetImproveItem":    {Cap: remoteserver.CapView, Scope: remoteserver.ScopeResource, Resources: []remoteserver.ResourceArg{{Index: 0, Kind: remoteserver.ResImproveItem}}},
	"SchedulerService.GetOutcome":        {Cap: remoteserver.CapView, Scope: remoteserver.ScopeResource, Resources: []remoteserver.ResourceArg{{Index: 0, Kind: remoteserver.ResOutcome}}},
	"SchedulerService.GetQueueJob":       {Cap: remoteserver.CapView, Scope: remoteserver.ScopeResource, Resources: []remoteserver.ResourceArg{{Index: 0, Kind: remoteserver.ResQueueJob}}},
	"SchedulerService.UpdateDropItem":    {Cap: remoteserver.CapRun, Scope: remoteserver.ScopeResource, Resources: []remoteserver.ResourceArg{{Index: 0, Kind: remoteserver.ResDropItem}}},
	"SchedulerService.UpdateImproveItem": {Cap: remoteserver.CapRun, Scope: remoteserver.ScopeResource, Resources: []remoteserver.ResourceArg{{Index: 0, Kind: remoteserver.ResImproveItem}}},
	"SchedulerService.UpdateOutcome":     {Cap: remoteserver.CapRun, Scope: remoteserver.ScopeResource, Resources: []remoteserver.ResourceArg{{Index: 0, Kind: remoteserver.ResOutcome}}},
	"SchedulerService.UpdateQueueJob":    {Cap: remoteserver.CapRun, Scope: remoteserver.ScopeResource, Resources: []remoteserver.ResourceArg{{Index: 0, Kind: remoteserver.ResQueueJob}}},

	// ServerInfoService: CloneRepo's parentDir is confined by the server to the shared roots.
	"ServerInfoService.CloneRepo":          {Cap: remoteserver.CapAddProjects, Scope: remoteserver.ScopeResource, Resources: []remoteserver.ResourceArg{{Index: 1, Kind: remoteserver.ResPath}}},
	"ServerInfoService.Info":               {Cap: remoteserver.CapView, Scope: remoteserver.ScopeGlobal},
	"ServerInfoService.ListListeningPorts": {Cap: remoteserver.CapPortForward, Scope: remoteserver.ScopeGlobal},
	"ServerInfoService.SuggestDirectories": {Cap: remoteserver.CapView, Scope: remoteserver.ScopeGlobal},

	// TerminalService: every method, reads included, needs terminal because buffers and listings expose shell output.
	"TerminalService.ActiveCounts": {Cap: remoteserver.CapTerminal, Scope: remoteserver.ScopeFiltered},
	// repoPath may be empty (all repos); the result filter keeps only the repos the device may see.
	"TerminalService.List": {Cap: remoteserver.CapTerminal, Scope: remoteserver.ScopeFiltered},
	// working_dir may be empty: the session then starts in the repo.
	"TerminalService.Create":       {Cap: remoteserver.CapTerminal, Scope: remoteserver.ScopeResource, Resources: []remoteserver.ResourceArg{{Index: 0, Kind: remoteserver.ResPath, Field: "repo_path"}, {Index: 0, Kind: remoteserver.ResPath, Field: "working_dir", Optional: true}}},
	"TerminalService.DetectShells": {Cap: remoteserver.CapTerminal, Scope: remoteserver.ScopeGlobal},

	// WorkflowService
	// projectID is empty for a global workflow, so it is Optional; a repo or workflow argument still gates the call.
	"WorkflowService.Get":  {Cap: remoteserver.CapView, Scope: remoteserver.ScopeResource, Resources: []remoteserver.ResourceArg{{Index: 1, Kind: remoteserver.ResProject, Optional: true}}},
	"WorkflowService.List": {Cap: remoteserver.CapView, Scope: remoteserver.ScopeResource, Resources: []remoteserver.ResourceArg{{Index: 0, Kind: remoteserver.ResProject, Optional: true}}},
	// projectID may be empty: the repo alone identifies the flows.
	"WorkflowService.SyncRepoFlows":       {Cap: remoteserver.CapRun, Scope: remoteserver.ScopeResource, Resources: []remoteserver.ResourceArg{{Index: 0, Kind: remoteserver.ResPath}, {Index: 1, Kind: remoteserver.ResProject, Optional: true}}},
	"WorkflowService.CompleteSandboxStep": {Cap: remoteserver.CapRun, Scope: remoteserver.ScopeResource, Resources: []remoteserver.ResourceArg{{Index: 0, Kind: remoteserver.ResWorkflowRun, Field: "run_id"}}},
	"WorkflowService.Delete":              {Cap: remoteserver.CapRun, Scope: remoteserver.ScopeResource, Resources: []remoteserver.ResourceArg{{Index: 0, Kind: remoteserver.ResWorkflow}}},
	"WorkflowService.GitHooksStatus":      {Cap: remoteserver.CapView, Scope: remoteserver.ScopeResource, Resources: []remoteserver.ResourceArg{{Index: 0, Kind: remoteserver.ResPath}}},
	"WorkflowService.InstallGitHooks":     {Cap: remoteserver.CapMachineSetup, Scope: remoteserver.ScopeResource, Resources: []remoteserver.ResourceArg{{Index: 0, Kind: remoteserver.ResPath}}},
	"WorkflowService.ListMCPTools":        {Cap: remoteserver.CapRun, Scope: remoteserver.ScopeResource, Resources: []remoteserver.ResourceArg{{Index: 0, Kind: remoteserver.ResPath}}},
	"WorkflowService.ListActiveRuns":      {Cap: remoteserver.CapView, Scope: remoteserver.ScopeFiltered},
	"WorkflowService.ParseYAML":           {Cap: remoteserver.CapView, Scope: remoteserver.ScopeGlobal},
	"WorkflowService.PreviewCron":         {Cap: remoteserver.CapView, Scope: remoteserver.ScopeGlobal},
	"WorkflowService.ReadMCPResource":     {Cap: remoteserver.CapRun, Scope: remoteserver.ScopeResource, Resources: []remoteserver.ResourceArg{{Index: 0, Kind: remoteserver.ResPath}}},
	"WorkflowService.SetEnabled":          {Cap: remoteserver.CapRun, Scope: remoteserver.ScopeResource, Resources: []remoteserver.ResourceArg{{Index: 0, Kind: remoteserver.ResWorkflow}}},
	// repo_path is the anchor; project_id and board_id may be empty when it is present.
	"WorkflowService.StartRun":          {Cap: remoteserver.CapRun, Scope: remoteserver.ScopeResource, Resources: []remoteserver.ResourceArg{{Index: 0, Kind: remoteserver.ResProject, Field: "project_id", Optional: true}, {Index: 0, Kind: remoteserver.ResPath, Field: "repo_path"}, {Index: 0, Kind: remoteserver.ResBoard, Field: "board_id", Optional: true}, {Index: 0, Kind: remoteserver.ResWorkflow, Field: "workflow_id"}}},
	"WorkflowService.ToYAML":            {Cap: remoteserver.CapView, Scope: remoteserver.ScopeGlobal},
	"WorkflowService.TriggerStatus":     {Cap: remoteserver.CapView, Scope: remoteserver.ScopeResource, Resources: []remoteserver.ResourceArg{{Index: 0, Kind: remoteserver.ResPath}}},
	"WorkflowService.UninstallGitHooks": {Cap: remoteserver.CapMachineSetup, Scope: remoteserver.ScopeResource, Resources: []remoteserver.ResourceArg{{Index: 0, Kind: remoteserver.ResPath}}},
	// Creates ~/.fabrik/cache/unkernel for the flow runner; not machine setup.
	"WorkflowService.UnkernelCacheDir":   {Cap: remoteserver.CapRun, Scope: remoteserver.ScopeGlobal},
	"WorkflowService.ValidateDefinition": {Cap: remoteserver.CapView, Scope: remoteserver.ScopeGlobal},

	// WorkspaceService
	// Fixed tool version/status probe; no user-controlled command.
	"WorkspaceService.CheckCLI": {Cap: remoteserver.CapView, Scope: remoteserver.ScopeGlobal},
	// Fixed tool version/status probe; no user-controlled command.
	"WorkspaceService.CheckRTK": {Cap: remoteserver.CapView, Scope: remoteserver.ScopeGlobal},
	// relDir is validated as a relative path by PathGuard (remote_pathargs_gen.go), confined to the repo.
	"WorkspaceService.ListRepoDir":       {Cap: remoteserver.CapView, Scope: remoteserver.ScopeResource, Resources: []remoteserver.ResourceArg{{Index: 0, Kind: remoteserver.ResPath}}},
	"WorkspaceService.DiscoverRepoTasks": {Cap: remoteserver.CapView, Scope: remoteserver.ScopeResource, Resources: []remoteserver.ResourceArg{{Index: 0, Kind: remoteserver.ResPath}}},
	"WorkspaceService.DiscoverRepos":     {Cap: remoteserver.CapView, Scope: remoteserver.ScopeResource, Resources: []remoteserver.ResourceArg{{Index: 0, Kind: remoteserver.ResPath}}},
	"WorkspaceService.GetAppVersion":     {Cap: remoteserver.CapView, Scope: remoteserver.ScopeGlobal},
	"WorkspaceService.GetRecentRepos":    {Cap: remoteserver.CapView, Scope: remoteserver.ScopeFiltered},
	// Fixed tool version/status probe over the repo's RTK gain data; no user-controlled command.
	"WorkspaceService.GetRTKGain":         {Cap: remoteserver.CapView, Scope: remoteserver.ScopeResource, Resources: []remoteserver.ResourceArg{{Index: 0, Kind: remoteserver.ResPath}}},
	"WorkspaceService.InitProject":        {Cap: remoteserver.CapAddProjects, Scope: remoteserver.ScopeResource, Resources: []remoteserver.ResourceArg{{Index: 0, Kind: remoteserver.ResPath}}},
	"WorkspaceService.InstallOrUpdateRTK": {Cap: remoteserver.CapMachineSetup, Scope: remoteserver.ScopeGlobal},
	"WorkspaceService.LiveStatus":         {Cap: remoteserver.CapView, Scope: remoteserver.ScopeResource, Resources: []remoteserver.ResourceArg{{Index: 0, Kind: remoteserver.ResPath}}},
	"WorkspaceService.NormalizeRepoPath":  {Cap: remoteserver.CapView, Scope: remoteserver.ScopeGlobal},
	"WorkspaceService.ProjectOverview":    {Cap: remoteserver.CapView, Scope: remoteserver.ScopeResource, Resources: []remoteserver.ResourceArg{{Index: 0, Kind: remoteserver.ResPath}}},
	"WorkspaceService.RegisterFabrikMCP":  {Cap: remoteserver.CapMachineSetup, Scope: remoteserver.ScopeResource, Resources: []remoteserver.ResourceArg{{Index: 1, Kind: remoteserver.ResPath}}},
	"WorkspaceService.WikiActiveBuilds":   {Cap: remoteserver.CapView, Scope: remoteserver.ScopeFiltered},
	"WorkspaceService.WikiAsk":            {Cap: remoteserver.CapRun, Scope: remoteserver.ScopeResource, Resources: []remoteserver.ResourceArg{{Index: 0, Kind: remoteserver.ResPath}}},
	"WorkspaceService.WikiBuild":          {Cap: remoteserver.CapRun, Scope: remoteserver.ScopeResource, Resources: []remoteserver.ResourceArg{{Index: 0, Kind: remoteserver.ResPath}}},
	"WorkspaceService.WikiCancelBuild":    {Cap: remoteserver.CapRun, Scope: remoteserver.ScopeResource, Resources: []remoteserver.ResourceArg{{Index: 0, Kind: remoteserver.ResWikiRun}}},
	"WorkspaceService.WikiExportSite":     {Cap: remoteserver.CapRun, Scope: remoteserver.ScopeResource, Resources: []remoteserver.ResourceArg{{Index: 0, Kind: remoteserver.ResPath}}},
	"WorkspaceService.WikiStartBuild":     {Cap: remoteserver.CapRun, Scope: remoteserver.ScopeResource, Resources: []remoteserver.ResourceArg{{Index: 0, Kind: remoteserver.ResPath}}},

	// GitService: reads that the git_write default would over-restrict.
	"GitService.LastCommitMessage": {Cap: remoteserver.CapView, Scope: remoteserver.ScopeResource, Resources: []remoteserver.ResourceArg{{Index: 0, Kind: remoteserver.ResPath}}},
	"GitService.StashList":         {Cap: remoteserver.CapView, Scope: remoteserver.ScopeResource, Resources: []remoteserver.ResourceArg{{Index: 0, Kind: remoteserver.ResPath}}},
}

// remoteAccessIDExemptions lists id parameters that are deliberately not a resource of their method's
// entry. Each needs a reason. The generator fails on an uncovered id parameter that is not listed here,
// and on a listed exemption that matches no id parameter.
//
//nolint:gochecknoglobals // generated-input policy table, read by cmd/gen-remote-pathargs.
var remoteAccessIDExemptions = map[string]map[string]string{
	"CanvasService.LinkThoughtIssue": {
		"issueID": "issue id within issueRepo; the issueRepo path resource is checked",
	},
	"ChatService.RejectQuestion": {
		"formID": "question form of the session; the session resource is checked",
	},
	"ChatService.ReadArtifact": {
		"artifactID": "artifact of the session; the session resource is checked",
	},
	"ChatService.ReadArtifactBinary": {
		"artifactID": "artifact of the session; the session resource is checked",
	},
	"ChatService.ReplyPermission": {
		"requestID": "permission request of the session; the session resource is checked",
	},
	"ChatService.ReplyQuestion": {
		"formID": "question form of the session; the session resource is checked",
	},
	"ChatService.EditQueued": {
		"queueID": "queued message of the session; the session resource is checked",
	},
	"ChatService.Fork": {
		"messageID": "message of the session the fork copies; the session resource is checked",
	},
	"ChatService.RemoveQueued": {
		"queueID": "queued message of the session; the session resource is checked",
	},
	"ChatService.Rewind": {
		"userMessageID": "message of the session being rewound; the session resource is checked",
	},
	"ChatService.TurnChanges": {
		"userMessageID": "message of the session whose turn is read; the session resource is checked",
	},
	"ChatService.UndoTurn": {
		"userMessageID": "message of the session whose turn is undone; the session resource is checked",
	},
	"ChatService.Steer": {
		"queueID": "queued message of the session; the session resource is checked",
	},
	"IssueService.AddComment": {
		"id": "issue id within repo; the repo path resource is checked",
	},
	"IssueService.Claim": {
		"id": "issue id within repo; the repo path resource is checked",
	},
	"IssueService.Close": {
		"id": "issue id within repo; the repo path resource is checked",
	},
	"IssueService.Show": {
		"id": "issue id within repo; the repo path resource is checked",
	},
	"IssueService.Transition": {
		"id": "issue id within repo; the repo path resource is checked",
	},
	"IssueService.Unclaim": {
		"id": "issue id within repo; the repo path resource is checked",
	},
	"IssueService.Update": {
		"id": "issue id within repo; the repo path resource is checked",
	},
	"MemoryService.Delete": {
		"id": "observation id within repo; the repo path resource is checked",
	},
	"MemoryService.Detail": {
		"id": "observation id within repo; the repo path resource is checked",
	},
	"MemoryService.GetObservation": {
		"id": "observation id within repo; the repo path resource is checked",
	},
	"MemoryService.Save": {
		"symbolID": "code-graph symbol id, not a project resource; the repo path resource is checked",
	},
	"MemoryService.Timeline": {
		"id": "observation id within repo; the repo path resource is checked",
	},
	"MemoryService.Update": {
		"id":       "observation id within repo; the repo path resource is checked",
		"symbolID": "code-graph symbol id, not a project resource; the repo path resource is checked",
	},
	"SchedulerService.OpenIssueAsRoot": {
		"issueID": "issue id within repoPath; the repo path resource is checked",
	},
	"SchedulerService.RetryRun": {
		"runID": "canvas run id with no run resource kind; the board resource is checked",
	},
	"WorkflowService.TestFireTrigger": {
		"nodeID": "node id within the workflow; the workflow resource is checked",
	},
}
