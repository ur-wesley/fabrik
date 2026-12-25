//go:generate go run ./cmd/gen-remote-pathargs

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
	// T3 engine management: status and MCP inspection accept an optional repoPath
	// (path-jailed when non-empty); reconfiguring, installing/updating,
	// restarting, refreshing providers or updating t3 server settings touches
	// host-wide state, so those are machine_setup.
	// MCP wiring edits the repo's (or opt-in user) MCP configs.
	"ChatService.T3EngineStatus":           {Cap: remoteserver.CapView, Scope: remoteserver.ScopeResource, Resources: []remoteserver.ResourceArg{{Index: 0, Kind: remoteserver.ResPath, Optional: true}}},
	"ChatService.UpdateT3EngineConfig":     {Cap: remoteserver.CapMachineSetup, Scope: remoteserver.ScopeGlobal},
	"ChatService.RestartT3Engine":          {Cap: remoteserver.CapMachineSetup, Scope: remoteserver.ScopeGlobal},
	"ChatService.InstallOrUpdateT3Engine":  {Cap: remoteserver.CapMachineSetup, Scope: remoteserver.ScopeGlobal},
	"ChatService.EnsureT3MCPWiring":        {Cap: remoteserver.CapEdit, Scope: remoteserver.ScopeResource, Resources: []remoteserver.ResourceArg{{Index: 0, Kind: remoteserver.ResPath}}},
	"ChatService.InspectT3MCPWiring":       {Cap: remoteserver.CapView, Scope: remoteserver.ScopeResource, Resources: []remoteserver.ResourceArg{{Index: 0, Kind: remoteserver.ResPath, Optional: true}}},
	"ChatService.EnsureT3MCPWiringTargets": {Cap: remoteserver.CapMachineSetup, Scope: remoteserver.ScopeResource, Resources: []remoteserver.ResourceArg{{Index: 0, Kind: remoteserver.ResPath, Optional: true}}},
	"ChatService.RefreshT3Providers":       {Cap: remoteserver.CapMachineSetup, Scope: remoteserver.ScopeGlobal},
	"ChatService.GetT3ServerSettings":      {Cap: remoteserver.CapView, Scope: remoteserver.ScopeGlobal},
	"ChatService.UpdateT3ServerSettings":   {Cap: remoteserver.CapMachineSetup, Scope: remoteserver.ScopeGlobal},
	"ChatService.SetPinned":                {Cap: remoteserver.CapChat, Scope: remoteserver.ScopeResource, Resources: []remoteserver.ResourceArg{{Index: 0, Kind: remoteserver.ResChatSession}}},
	"ChatService.MarkVisited":              {Cap: remoteserver.CapChat, Scope: remoteserver.ScopeResource, Resources: []remoteserver.ResourceArg{{Index: 0, Kind: remoteserver.ResChatSession}}},
	// Usage + error attribution analytics scoped to a repo path. repoPath may be empty for machine-wide totals.
	"ChatService.UsageAndErrorAnalytics": {Cap: remoteserver.CapView, Scope: remoteserver.ScopeResource, Resources: []remoteserver.ResourceArg{{Index: 0, Kind: remoteserver.ResPath, Optional: true}}},
	// Fixed tool version/status probe; no user-controlled command.
	"ChatService.ACPUsage": {Cap: remoteserver.CapView, Scope: remoteserver.ScopeGlobal},
	// Read-only view of persisted quota snapshots.
	"ChatService.QuotaHistory": {Cap: remoteserver.CapView, Scope: remoteserver.ScopeGlobal},
	// Read-only aggregate of persisted token usage events.
	"ChatService.UsageInsights": {Cap: remoteserver.CapView, Scope: remoteserver.ScopeGlobal},
	// Fixed tool version/status probe; no user-controlled command.
	"ChatService.CheckProviderVersions": {Cap: remoteserver.CapView, Scope: remoteserver.ScopeGlobal},
	"ChatService.FlowEvaluateGate":      {Cap: remoteserver.CapChat, Scope: remoteserver.ScopeResource, Resources: []remoteserver.ResourceArg{{Index: 0, Kind: remoteserver.ResBoard, Field: "board_id"}, {Index: 0, Kind: remoteserver.ResThought, Field: "root_id"}}},
	"ChatService.GetSession":            {Cap: remoteserver.CapView, Scope: remoteserver.ScopeResource, Resources: []remoteserver.ResourceArg{{Index: 0, Kind: remoteserver.ResChatSession}}},
	"ChatService.MoveSessionToProject":  {Cap: remoteserver.CapChat, Scope: remoteserver.ScopeResource, Resources: []remoteserver.ResourceArg{{Index: 0, Kind: remoteserver.ResChatSession}, {Index: 1, Kind: remoteserver.ResPath}}},
	// repoPath may be empty: the session's own project is then the resource, and it is checked.
	"ChatService.GetSessionTools":   {Cap: remoteserver.CapView, Scope: remoteserver.ScopeResource, Resources: []remoteserver.ResourceArg{{Index: 0, Kind: remoteserver.ResChatSession}, {Index: 1, Kind: remoteserver.ResPath, Optional: true}}},
	"ChatService.RecheckSessionMCP": {Cap: remoteserver.CapChat, Scope: remoteserver.ScopeResource, Resources: []remoteserver.ResourceArg{{Index: 0, Kind: remoteserver.ResChatSession}, {Index: 1, Kind: remoteserver.ResPath, Optional: true}}},
	"ChatService.SetSessionTools":   {Cap: remoteserver.CapChat, Scope: remoteserver.ScopeResource, Resources: []remoteserver.ResourceArg{{Index: 0, Kind: remoteserver.ResChatSession}, {Index: 1, Kind: remoteserver.ResPath, Optional: true}}},
	"ChatService.History":           {Cap: remoteserver.CapView, Scope: remoteserver.ScopeResource, Resources: []remoteserver.ResourceArg{{Index: 0, Kind: remoteserver.ResChatSession}}},
	// Wave 4 chat control plane: every method scopes to board + session (or
	// board alone when no session arg exists) so remote devices only reach
	// threads on boards they may see.
	"ChatService.SetAutoContinue":          {Cap: remoteserver.CapChat, Scope: remoteserver.ScopeResource, Resources: []remoteserver.ResourceArg{{Index: 0, Kind: remoteserver.ResBoard}, {Index: 1, Kind: remoteserver.ResChatSession}}},
	"ChatService.CreateWorktree":           {Cap: remoteserver.CapEdit, Scope: remoteserver.ScopeResource, Resources: []remoteserver.ResourceArg{{Index: 0, Kind: remoteserver.ResBoard}, {Index: 1, Kind: remoteserver.ResChatSession}}},
	"ChatService.GetWorktreeStatus":        {Cap: remoteserver.CapView, Scope: remoteserver.ScopeResource, Resources: []remoteserver.ResourceArg{{Index: 0, Kind: remoteserver.ResBoard}, {Index: 1, Kind: remoteserver.ResChatSession}}},
	"ChatService.RemoveWorktree":           {Cap: remoteserver.CapEdit, Scope: remoteserver.ScopeResource, Resources: []remoteserver.ResourceArg{{Index: 0, Kind: remoteserver.ResBoard}, {Index: 1, Kind: remoteserver.ResChatSession}}},
	"ChatService.ShipCapabilities":         {Cap: remoteserver.CapView, Scope: remoteserver.ScopeResource, Resources: []remoteserver.ResourceArg{{Index: 0, Kind: remoteserver.ResBoard}, {Index: 1, Kind: remoteserver.ResChatSession}}},
	"ChatService.ShipCommit":               {Cap: remoteserver.CapGitWrite, Scope: remoteserver.ScopeResource, Resources: []remoteserver.ResourceArg{{Index: 0, Kind: remoteserver.ResBoard}, {Index: 1, Kind: remoteserver.ResChatSession}}},
	"ChatService.ShipPush":                 {Cap: remoteserver.CapGitWrite, Scope: remoteserver.ScopeResource, Resources: []remoteserver.ResourceArg{{Index: 0, Kind: remoteserver.ResBoard}, {Index: 1, Kind: remoteserver.ResChatSession}}},
	"ChatService.ShipCreatePR":             {Cap: remoteserver.CapGitWrite, Scope: remoteserver.ScopeResource, Resources: []remoteserver.ResourceArg{{Index: 0, Kind: remoteserver.ResBoard}, {Index: 1, Kind: remoteserver.ResChatSession}}},
	"ChatService.ShipMergeWorktree":        {Cap: remoteserver.CapGitWrite, Scope: remoteserver.ScopeResource, Resources: []remoteserver.ResourceArg{{Index: 0, Kind: remoteserver.ResBoard}, {Index: 1, Kind: remoteserver.ResChatSession}}},
	"ChatService.StartDelegate":            {Cap: remoteserver.CapChat, Scope: remoteserver.ScopeResource, Resources: []remoteserver.ResourceArg{{Index: 0, Kind: remoteserver.ResBoard, Field: "board_id"}, {Index: 0, Kind: remoteserver.ResChatSession, Field: "parent_session_id"}}},
	"ChatService.ListDelegates":            {Cap: remoteserver.CapView, Scope: remoteserver.ScopeResource, Resources: []remoteserver.ResourceArg{{Index: 0, Kind: remoteserver.ResBoard}, {Index: 1, Kind: remoteserver.ResChatSession}}},
	"ChatService.ListBoardDelegates":       {Cap: remoteserver.CapView, Scope: remoteserver.ScopeResource, Resources: []remoteserver.ResourceArg{{Index: 0, Kind: remoteserver.ResBoard}}},
	"ChatService.GetDelegate":              {Cap: remoteserver.CapView, Scope: remoteserver.ScopeResource, Resources: []remoteserver.ResourceArg{{Index: 0, Kind: remoteserver.ResBoard}}},
	"ChatService.CancelDelegate":           {Cap: remoteserver.CapChat, Scope: remoteserver.ScopeResource, Resources: []remoteserver.ResourceArg{{Index: 0, Kind: remoteserver.ResBoard}}},
	"ChatService.ReadDelegateTranscript":   {Cap: remoteserver.CapView, Scope: remoteserver.ScopeResource, Resources: []remoteserver.ResourceArg{{Index: 0, Kind: remoteserver.ResBoard}}},
	"ChatService.ListForwardedPrompts":     {Cap: remoteserver.CapView, Scope: remoteserver.ScopeResource, Resources: []remoteserver.ResourceArg{{Index: 0, Kind: remoteserver.ResBoard}, {Index: 1, Kind: remoteserver.ResChatSession}}},
	"ChatService.ReplyForwardedQuestion":   {Cap: remoteserver.CapChat, Scope: remoteserver.ScopeResource, Resources: []remoteserver.ResourceArg{{Index: 0, Kind: remoteserver.ResBoard}, {Index: 1, Kind: remoteserver.ResChatSession}}},
	"ChatService.ReplyForwardedPermission": {Cap: remoteserver.CapChat, Scope: remoteserver.ScopeResource, Resources: []remoteserver.ResourceArg{{Index: 0, Kind: remoteserver.ResBoard}, {Index: 1, Kind: remoteserver.ResChatSession}}},
	"ChatService.ResumeAutoContinue":       {Cap: remoteserver.CapChat, Scope: remoteserver.ScopeResource, Resources: []remoteserver.ResourceArg{{Index: 0, Kind: remoteserver.ResChatSession}}},
	"ChatService.SpawnBuildChat":           {Cap: remoteserver.CapRun, Scope: remoteserver.ScopeResource, Resources: []remoteserver.ResourceArg{{Index: 0, Kind: remoteserver.ResBoard, Field: "board_id"}, {Index: 0, Kind: remoteserver.ResChatSession, Field: "parent_session_id", Optional: true}}},
	"ChatService.SessionDiffStats":         {Cap: remoteserver.CapView, Scope: remoteserver.ScopeResource, Resources: []remoteserver.ResourceArg{{Index: 0, Kind: remoteserver.ResBoard}}}, "ChatService.InstallOrUpdateProvider": {Cap: remoteserver.CapMachineSetup, Scope: remoteserver.ScopeGlobal},
	"ChatService.CheckProviderAuth":         {Cap: remoteserver.CapView, Scope: remoteserver.ScopeGlobal},
	"ChatService.LogoutProvider":            {Cap: remoteserver.CapMachineSetup, Scope: remoteserver.ScopeGlobal},
	"ChatService.StartProviderAuthSession":  {Cap: remoteserver.CapMachineSetup, Scope: remoteserver.ScopeGlobal},
	"ChatService.WriteProviderAuthSession":  {Cap: remoteserver.CapMachineSetup, Scope: remoteserver.ScopeGlobal},
	"ChatService.ResizeProviderAuthSession": {Cap: remoteserver.CapMachineSetup, Scope: remoteserver.ScopeGlobal},
	"ChatService.CloseProviderAuthSession":  {Cap: remoteserver.CapMachineSetup, Scope: remoteserver.ScopeGlobal},
	"ChatService.ListActiveSessions":        {Cap: remoteserver.CapView, Scope: remoteserver.ScopeFiltered},
	// Board-free mobile chat bootstrap: resolves/creates the project and default Main board for the repo.
	"ChatService.EnsureProjectBoard": {Cap: remoteserver.CapChat, Scope: remoteserver.ScopeResource, Resources: []remoteserver.ResourceArg{{Index: 0, Kind: remoteserver.ResPath}}},
	// Lists non-archived sessions across every board of the repo's project; read-only.
	"ChatService.ListProjectSessions": {Cap: remoteserver.CapView, Scope: remoteserver.ScopeResource, Resources: []remoteserver.ResourceArg{{Index: 0, Kind: remoteserver.ResPath}}},
	// Fixed tool version/status probe; no user-controlled command.
	"ChatService.ListModels": {Cap: remoteserver.CapView, Scope: remoteserver.ScopeGlobal},
	// A rewind restores agent-written files and cuts the transcript: it writes, so it needs edit.
	"ChatService.Rewind": {Cap: remoteserver.CapEdit, Scope: remoteserver.ScopeResource, Resources: []remoteserver.ResourceArg{{Index: 0, Kind: remoteserver.ResChatSession}}},
	// Previewing a rewind reads the session and its checkpoints.
	"ChatService.RewindPreview": {Cap: remoteserver.CapView, Scope: remoteserver.ScopeResource, Resources: []remoteserver.ResourceArg{{Index: 0, Kind: remoteserver.ResChatSession}}},
	// Restoring a rewind's files writes the working tree, so it needs edit.
	"ChatService.RestoreFilesFrom": {Cap: remoteserver.CapEdit, Scope: remoteserver.ScopeResource, Resources: []remoteserver.ResourceArg{{Index: 0, Kind: remoteserver.ResChatSession}}},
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
	// TeamService: the agent/squad/skill registry is machine-local canvas.db state with no
	// project resource, so every method is global (reads view, mutations edit).

	// TeamService reads.
	"TeamService.ListAgents":         {Cap: remoteserver.CapView, Scope: remoteserver.ScopeGlobal},
	"TeamService.GetAgent":           {Cap: remoteserver.CapView, Scope: remoteserver.ScopeGlobal},
	"TeamService.ListAgentWorkloads": {Cap: remoteserver.CapView, Scope: remoteserver.ScopeGlobal},
	// Drafting runs a paid LLM CLI on the host, so it needs chat rather than a plain read.
	"TeamService.DraftAgentWithAI":   {Cap: remoteserver.CapChat, Scope: remoteserver.ScopeGlobal},
	"TeamService.ListSquads":         {Cap: remoteserver.CapView, Scope: remoteserver.ScopeGlobal},
	"TeamService.GetSquad":           {Cap: remoteserver.CapView, Scope: remoteserver.ScopeGlobal},
	"TeamService.ListSquadMembers":   {Cap: remoteserver.CapView, Scope: remoteserver.ScopeGlobal},
	"TeamService.PreviewSquadBriefs": {Cap: remoteserver.CapView, Scope: remoteserver.ScopeGlobal},
	// Activity rows carry a repo, so the result filter keeps only the repos the device may see.
	"TeamService.ListSquadActivity": {Cap: remoteserver.CapView, Scope: remoteserver.ScopeFiltered},
	"TeamService.ListSkills":        {Cap: remoteserver.CapView, Scope: remoteserver.ScopeGlobal},
	"TeamService.GetSkill":          {Cap: remoteserver.CapView, Scope: remoteserver.ScopeGlobal},
	"TeamService.ListSkillFiles":    {Cap: remoteserver.CapView, Scope: remoteserver.ScopeGlobal},
	"TeamService.ListAgentSkills":   {Cap: remoteserver.CapView, Scope: remoteserver.ScopeGlobal},
	"TeamService.ListSkillAgents":   {Cap: remoteserver.CapView, Scope: remoteserver.ScopeGlobal},
	"TeamService.ScanLocalRuntimeSkills": {
		Cap: remoteserver.CapView, Scope: remoteserver.ScopeGlobal,
	},
	// TeamService mutations.
	"TeamService.CreateAgent":        {Cap: remoteserver.CapEdit, Scope: remoteserver.ScopeGlobal},
	"TeamService.UpdateAgent":        {Cap: remoteserver.CapEdit, Scope: remoteserver.ScopeGlobal},
	"TeamService.DuplicateAgent":     {Cap: remoteserver.CapEdit, Scope: remoteserver.ScopeGlobal},
	"TeamService.ArchiveAgent":       {Cap: remoteserver.CapEdit, Scope: remoteserver.ScopeGlobal},
	"TeamService.RestoreAgent":       {Cap: remoteserver.CapEdit, Scope: remoteserver.ScopeGlobal},
	"TeamService.ListQuickActions":   {Cap: remoteserver.CapView, Scope: remoteserver.ScopeGlobal},
	"TeamService.CreateQuickAction":  {Cap: remoteserver.CapEdit, Scope: remoteserver.ScopeGlobal},
	"TeamService.UpdateQuickAction":  {Cap: remoteserver.CapEdit, Scope: remoteserver.ScopeGlobal},
	"TeamService.ArchiveQuickAction": {Cap: remoteserver.CapEdit, Scope: remoteserver.ScopeGlobal},
	"TeamService.RestoreQuickAction": {Cap: remoteserver.CapEdit, Scope: remoteserver.ScopeGlobal},
	// Running a quick action enqueues work against one repo, so it is run scoped to that repo path.
	"TeamService.RunQuickAction":         {Cap: remoteserver.CapRun, Scope: remoteserver.ScopeResource, Resources: []remoteserver.ResourceArg{{Index: 1, Kind: remoteserver.ResPath}}},
	"TeamService.CreateSquad":            {Cap: remoteserver.CapEdit, Scope: remoteserver.ScopeGlobal},
	"TeamService.UpdateSquad":            {Cap: remoteserver.CapEdit, Scope: remoteserver.ScopeGlobal},
	"TeamService.SetSquadLeader":         {Cap: remoteserver.CapEdit, Scope: remoteserver.ScopeGlobal},
	"TeamService.ArchiveSquad":           {Cap: remoteserver.CapEdit, Scope: remoteserver.ScopeGlobal},
	"TeamService.AddSquadMember":         {Cap: remoteserver.CapEdit, Scope: remoteserver.ScopeGlobal},
	"TeamService.RemoveSquadMember":      {Cap: remoteserver.CapEdit, Scope: remoteserver.ScopeGlobal},
	"TeamService.CreateSkill":            {Cap: remoteserver.CapEdit, Scope: remoteserver.ScopeGlobal},
	"TeamService.UpdateSkill":            {Cap: remoteserver.CapEdit, Scope: remoteserver.ScopeGlobal},
	"TeamService.DeleteSkill":            {Cap: remoteserver.CapEdit, Scope: remoteserver.ScopeGlobal},
	"TeamService.UpsertSkillFile":        {Cap: remoteserver.CapEdit, Scope: remoteserver.ScopeGlobal},
	"TeamService.DeleteSkillFile":        {Cap: remoteserver.CapEdit, Scope: remoteserver.ScopeGlobal},
	"TeamService.SetAgentSkillEnabled":   {Cap: remoteserver.CapEdit, Scope: remoteserver.ScopeGlobal},
	"TeamService.ImportLocalSkillDir":    {Cap: remoteserver.CapEdit, Scope: remoteserver.ScopeGlobal},
	"TeamService.ImportSkillURL":         {Cap: remoteserver.CapEdit, Scope: remoteserver.ScopeGlobal},
	"TeamService.RefreshSkillFromSource": {Cap: remoteserver.CapEdit, Scope: remoteserver.ScopeGlobal},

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
	"MemoryService.List":        {Cap: remoteserver.CapView, Scope: remoteserver.ScopeResource, Resources: []remoteserver.ResourceArg{{Index: 0, Kind: remoteserver.ResPath}}},
	"MemoryService.Search":      {Cap: remoteserver.CapView, Scope: remoteserver.ScopeResource, Resources: []remoteserver.ResourceArg{{Index: 0, Kind: remoteserver.ResPath}}},
	"MemoryService.Detail":      {Cap: remoteserver.CapView, Scope: remoteserver.ScopeResource, Resources: []remoteserver.ResourceArg{{Index: 0, Kind: remoteserver.ResPath}}},
	"MemoryService.Stats":       {Cap: remoteserver.CapView, Scope: remoteserver.ScopeResource, Resources: []remoteserver.ResourceArg{{Index: 0, Kind: remoteserver.ResPath}}},
	"MemoryService.Diagnostics": {Cap: remoteserver.CapView, Scope: remoteserver.ScopeResource, Resources: []remoteserver.ResourceArg{{Index: 0, Kind: remoteserver.ResPath}}},
	// Reading one observation's neighbours is a read of the repo, not a write.
	"MemoryService.Timeline": {Cap: remoteserver.CapView, Scope: remoteserver.ScopeResource, Resources: []remoteserver.ResourceArg{{Index: 0, Kind: remoteserver.ResPath}}},

	// GraphService.GodNodes ranks one repo's symbols; it reads, so it needs view rather than run.
	"GraphService.GodNodes": {Cap: remoteserver.CapView, Scope: remoteserver.ScopeResource, Resources: []remoteserver.ResourceArg{{Index: 0, Kind: remoteserver.ResPath}}},

	// IssueService: repo-scoped issue methods (assignees, wakeups, handoffs).
	"IssueService.Ready":                {Cap: remoteserver.CapView, Scope: remoteserver.ScopeResource, Resources: []remoteserver.ResourceArg{{Index: 0, Kind: remoteserver.ResPath}}},
	"IssueService.ListWakeups":          {Cap: remoteserver.CapView, Scope: remoteserver.ScopeResource, Resources: []remoteserver.ResourceArg{{Index: 0, Kind: remoteserver.ResPath}}},
	"IssueService.CreateWakeup":         {Cap: remoteserver.CapEdit, Scope: remoteserver.ScopeResource, Resources: []remoteserver.ResourceArg{{Index: 0, Kind: remoteserver.ResPath}}},
	"IssueService.ToggleWakeup":         {Cap: remoteserver.CapEdit, Scope: remoteserver.ScopeResource, Resources: []remoteserver.ResourceArg{{Index: 0, Kind: remoteserver.ResPath}}},
	"IssueService.TriggerWakeupNow":     {Cap: remoteserver.CapEdit, Scope: remoteserver.ScopeResource, Resources: []remoteserver.ResourceArg{{Index: 0, Kind: remoteserver.ResPath}}},
	"IssueService.DeleteWakeup":         {Cap: remoteserver.CapEdit, Scope: remoteserver.ScopeResource, Resources: []remoteserver.ResourceArg{{Index: 0, Kind: remoteserver.ResPath}}},
	"IssueService.ListWakeupRuns":       {Cap: remoteserver.CapView, Scope: remoteserver.ScopeResource, Resources: []remoteserver.ResourceArg{{Index: 0, Kind: remoteserver.ResPath}}},
	"IssueService.TriggerColumnHandoff": {Cap: remoteserver.CapEdit, Scope: remoteserver.ScopeResource, Resources: []remoteserver.ResourceArg{{Index: 0, Kind: remoteserver.ResPath}}},

	// SchedulerService: Next inbox alerts + snooze, repo-scoped.
	"SchedulerService.ListNextAlerts":     {Cap: remoteserver.CapView, Scope: remoteserver.ScopeResource, Resources: []remoteserver.ResourceArg{{Index: 0, Kind: remoteserver.ResPath}}},
	"SchedulerService.SnoozeTriageItem":   {Cap: remoteserver.CapEdit, Scope: remoteserver.ScopeResource, Resources: []remoteserver.ResourceArg{{Index: 0, Kind: remoteserver.ResPath}}},
	"SchedulerService.UnsnoozeTriageItem": {Cap: remoteserver.CapEdit, Scope: remoteserver.ScopeResource, Resources: []remoteserver.ResourceArg{{Index: 0, Kind: remoteserver.ResPath}}},
	"SchedulerService.ImportImprove":      {Cap: remoteserver.CapRun, Scope: remoteserver.ScopeResource, Resources: []remoteserver.ResourceArg{{Index: 0, Kind: remoteserver.ResBoard}, {Index: 1, Kind: remoteserver.ResImproveItem}, {Index: 3, Kind: remoteserver.ResPath}}},
	"SchedulerService.ReorderQueueJobs":   {Cap: remoteserver.CapRun, Scope: remoteserver.ScopeResource, Resources: []remoteserver.ResourceArg{{Index: 0, Kind: remoteserver.ResBoard}, {Index: 1, Kind: remoteserver.ResQueueJob, Each: true}}},
	"SchedulerService.Rollup":             {Cap: remoteserver.CapRun, Scope: remoteserver.ScopeResource, Resources: []remoteserver.ResourceArg{{Index: 0, Kind: remoteserver.ResBoard}, {Index: 1, Kind: remoteserver.ResThought}, {Index: 2, Kind: remoteserver.ResThought}, {Index: 4, Kind: remoteserver.ResChatSession}}},
	"SchedulerService.DeleteDropItem":     {Cap: remoteserver.CapRun, Scope: remoteserver.ScopeResource, Resources: []remoteserver.ResourceArg{{Index: 0, Kind: remoteserver.ResDropItem}}},
	"SchedulerService.DeleteImproveItem":  {Cap: remoteserver.CapRun, Scope: remoteserver.ScopeResource, Resources: []remoteserver.ResourceArg{{Index: 0, Kind: remoteserver.ResImproveItem}}},
	"SchedulerService.DeleteOutcome":      {Cap: remoteserver.CapRun, Scope: remoteserver.ScopeResource, Resources: []remoteserver.ResourceArg{{Index: 0, Kind: remoteserver.ResOutcome}}},
	"SchedulerService.DeleteQueueJob":     {Cap: remoteserver.CapRun, Scope: remoteserver.ScopeResource, Resources: []remoteserver.ResourceArg{{Index: 0, Kind: remoteserver.ResQueueJob}}},
	"SchedulerService.FeatureGantt":       {Cap: remoteserver.CapView, Scope: remoteserver.ScopeResource, Resources: []remoteserver.ResourceArg{{Index: 0, Kind: remoteserver.ResBoard}, {Index: 1, Kind: remoteserver.ResThought}}},
	"SchedulerService.GetDropItem":        {Cap: remoteserver.CapView, Scope: remoteserver.ScopeResource, Resources: []remoteserver.ResourceArg{{Index: 0, Kind: remoteserver.ResDropItem}}},
	"SchedulerService.GetImproveItem":     {Cap: remoteserver.CapView, Scope: remoteserver.ScopeResource, Resources: []remoteserver.ResourceArg{{Index: 0, Kind: remoteserver.ResImproveItem}}},
	"SchedulerService.GetOutcome":         {Cap: remoteserver.CapView, Scope: remoteserver.ScopeResource, Resources: []remoteserver.ResourceArg{{Index: 0, Kind: remoteserver.ResOutcome}}},
	"SchedulerService.GetQueueJob":        {Cap: remoteserver.CapView, Scope: remoteserver.ScopeResource, Resources: []remoteserver.ResourceArg{{Index: 0, Kind: remoteserver.ResQueueJob}}},
	"SchedulerService.UpdateDropItem":     {Cap: remoteserver.CapRun, Scope: remoteserver.ScopeResource, Resources: []remoteserver.ResourceArg{{Index: 0, Kind: remoteserver.ResDropItem}}},
	"SchedulerService.UpdateImproveItem":  {Cap: remoteserver.CapRun, Scope: remoteserver.ScopeResource, Resources: []remoteserver.ResourceArg{{Index: 0, Kind: remoteserver.ResImproveItem}}},
	"SchedulerService.UpdateOutcome":      {Cap: remoteserver.CapRun, Scope: remoteserver.ScopeResource, Resources: []remoteserver.ResourceArg{{Index: 0, Kind: remoteserver.ResOutcome}}},
	"SchedulerService.UpdateQueueJob":     {Cap: remoteserver.CapRun, Scope: remoteserver.ScopeResource, Resources: []remoteserver.ResourceArg{{Index: 0, Kind: remoteserver.ResQueueJob}}},

	// ServerInfoService: CloneRepo/CreateProject parentDir is confined by the server to the shared roots.
	"ServerInfoService.CloneRepo":          {Cap: remoteserver.CapAddProjects, Scope: remoteserver.ScopeResource, Resources: []remoteserver.ResourceArg{{Index: 1, Kind: remoteserver.ResPath}}},
	"ServerInfoService.CreateProject":      {Cap: remoteserver.CapAddProjects, Scope: remoteserver.ScopeResource, Resources: []remoteserver.ResourceArg{{Index: 1, Kind: remoteserver.ResPath}}},
	"ServerInfoService.Info":               {Cap: remoteserver.CapView, Scope: remoteserver.ScopeGlobal},
	"ServerInfoService.ListListeningPorts": {Cap: remoteserver.CapPortForward, Scope: remoteserver.ScopeGlobal},
	"ServerInfoService.SuggestDirectories": {Cap: remoteserver.CapView, Scope: remoteserver.ScopeGlobal},
	// BrowseDirectories confines itself with remoteserver.NewPathGuard over the shared roots.
	"ServerInfoService.BrowseDirectories": {Cap: remoteserver.CapView, Scope: remoteserver.ScopeGlobal},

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
	// repoPath may be empty: the host's global MCP registrations are then the whole answer.
	"WorkspaceService.GetMCPHostStatus": {Cap: remoteserver.CapView, Scope: remoteserver.ScopeResource, Resources: []remoteserver.ResourceArg{{Index: 0, Kind: remoteserver.ResPath, Optional: true}}},
	// Fixed tool version/status probe over the repo's RTK gain data; no user-controlled command. repoPath may be
	// empty for the machine-wide gain.
	"WorkspaceService.GetRTKGain":         {Cap: remoteserver.CapView, Scope: remoteserver.ScopeResource, Resources: []remoteserver.ResourceArg{{Index: 0, Kind: remoteserver.ResPath, Optional: true}}},
	"WorkspaceService.InitProject":        {Cap: remoteserver.CapAddProjects, Scope: remoteserver.ScopeResource, Resources: []remoteserver.ResourceArg{{Index: 0, Kind: remoteserver.ResPath}}},
	"WorkspaceService.InstallOrUpdateRTK": {Cap: remoteserver.CapMachineSetup, Scope: remoteserver.ScopeGlobal},
	"WorkspaceService.LiveStatus":         {Cap: remoteserver.CapView, Scope: remoteserver.ScopeResource, Resources: []remoteserver.ResourceArg{{Index: 0, Kind: remoteserver.ResPath}}},
	"WorkspaceService.NormalizeRepoPath":  {Cap: remoteserver.CapView, Scope: remoteserver.ScopeGlobal},
	"WorkspaceService.ProjectOverview":    {Cap: remoteserver.CapView, Scope: remoteserver.ScopeResource, Resources: []remoteserver.ResourceArg{{Index: 0, Kind: remoteserver.ResPath}}},
	// repoPath may be empty: only the host's global MCP registrations are written then.
	"WorkspaceService.RegisterFabrikMCP": {Cap: remoteserver.CapMachineSetup, Scope: remoteserver.ScopeResource, Resources: []remoteserver.ResourceArg{{Index: 1, Kind: remoteserver.ResPath, Optional: true}}},
	"WorkspaceService.WikiActiveBuilds":  {Cap: remoteserver.CapView, Scope: remoteserver.ScopeFiltered},
	"WorkspaceService.WikiAsk":           {Cap: remoteserver.CapRun, Scope: remoteserver.ScopeResource, Resources: []remoteserver.ResourceArg{{Index: 0, Kind: remoteserver.ResPath}}},
	"WorkspaceService.WikiBuild":         {Cap: remoteserver.CapRun, Scope: remoteserver.ScopeResource, Resources: []remoteserver.ResourceArg{{Index: 0, Kind: remoteserver.ResPath}}},
	"WorkspaceService.WikiCancelBuild":   {Cap: remoteserver.CapRun, Scope: remoteserver.ScopeResource, Resources: []remoteserver.ResourceArg{{Index: 0, Kind: remoteserver.ResWikiRun}}},
	"WorkspaceService.WikiExportSite":    {Cap: remoteserver.CapRun, Scope: remoteserver.ScopeResource, Resources: []remoteserver.ResourceArg{{Index: 0, Kind: remoteserver.ResPath}}},
	"WorkspaceService.WikiStartBuild":    {Cap: remoteserver.CapRun, Scope: remoteserver.ScopeResource, Resources: []remoteserver.ResourceArg{{Index: 0, Kind: remoteserver.ResPath}}},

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
	"ChatService.ReadHTMLRender": {
		"renderID": "render of the session; the session resource is checked",
	},
	"ChatService.ReplyPermission": {
		"requestID": "permission request of the session; the session resource is checked",
	},
	"ChatService.ReplyQuestion": {
		"formID": "question form of the session; the session resource is checked",
	},
	"ChatService.GetDelegate": {
		"taskID": "delegated task of the board; the board resource is checked",
	},
	"ChatService.CancelDelegate": {
		"taskID": "delegated task of the board; the board resource is checked",
	},
	"ChatService.ReadDelegateTranscript": {
		"taskID": "delegated task of the board; the board resource is checked",
	},
	"ChatService.ReplyForwardedQuestion": {
		"requestID": "forwarded prompt of the session; the session resource is checked",
	},
	"ChatService.ReplyForwardedPermission": {
		"requestID": "forwarded prompt of the session; the session resource is checked",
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
	"ChatService.RewindPreview": {
		"userMessageID": "message of the session whose rewind is previewed; the session resource is checked",
	},
	"ChatService.RestoreFilesFrom": {
		"userMessageID": "message of the session whose files are restored; the session resource is checked",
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
	"ChatService.ReorderQueued": {
		"queueID":       "queued message of the session; the session resource is checked",
		"beforeQueueID": "queued message of the session to insert before; empty moves to the end; the session resource is checked",
	},
	"ChatService.WriteProviderAuthSession": {
		"sessionID": "provider-auth session id; the method is global with no project resource",
	},
	"ChatService.ResizeProviderAuthSession": {
		"sessionID": "provider-auth session id; the method is global with no project resource",
	},
	"ChatService.CloseProviderAuthSession": {
		"sessionID": "provider-auth session id; the method is global with no project resource",
	},
	"ChatService.QuotaHistory": {
		"providerID": "read-only provider filter for quota snapshots; the method is global with no project resource",
	},
	"IssueService.AddComment": {
		"id": "issue id within repo; the repo path resource is checked",
	},
	"IssueService.Assign": {
		"id": "issue id within repo; the repo path resource is checked",
	},
	"IssueService.PostComment": {
		"id":       "issue id within repo; the repo path resource is checked",
		"authorID": "comment author id; the repo path resource is checked",
	},
	"IssueService.PreviewCommentTriggers": {
		"id": "issue id within repo; the repo path resource is checked",
	},
	"IssueService.ListIssueRuns": {
		"id": "issue id within repo; the repo path resource is checked",
	},
	"IssueService.ListWakeups": {
		"id": "issue id within repo; the repo path resource is checked",
	},
	"IssueService.CreateWakeup": {
		"id":      "issue id within repo; the repo path resource is checked",
		"agentID": "agent id for the wakeup target; the repo path resource is checked",
		"squadID": "squad id for the wakeup target; the repo path resource is checked",
	},
	"IssueService.ToggleWakeup": {
		"wakeupID": "wakeup id within repo; the repo path resource is checked",
	},
	"IssueService.TriggerWakeupNow": {
		"wakeupID": "wakeup id within repo; the repo path resource is checked",
	},
	"IssueService.DeleteWakeup": {
		"wakeupID": "wakeup id within repo; the repo path resource is checked",
	},
	"IssueService.ListWakeupRuns": {
		"wakeupID": "wakeup id within repo; the repo path resource is checked",
	},
	"IssueService.TriggerColumnHandoff": {
		"id": "issue id within repo; the repo path resource is checked",
	},
	"ChatService.UsageAndErrorAnalytics": {
		"squadID": "squad filter id; the repo path resource is checked",
	},
	"IssueService.OpenOrCreateIssueChat": {
		"issueID": "issue id within repo; the repo path resource is checked",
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
	// TeamService: the agent/squad/skill registry is machine-local with no
	// project resource, so every method is global and its ids are exempt.
	"TeamService.UpdateAgent": {
		"id": "agent id; the method is global with no project resource",
	},
	"TeamService.DuplicateAgent": {
		"id": "agent id; the method is global with no project resource",
	},
	"TeamService.ArchiveAgent": {
		"id": "agent id; the method is global with no project resource",
	},
	"TeamService.RestoreAgent": {
		"id": "agent id; the method is global with no project resource",
	},
	"TeamService.UpdateSquad": {
		"id": "squad id; the method is global with no project resource",
	},
	"TeamService.SetSquadLeader": {
		"squadID":  "squad id; the method is global with no project resource",
		"leaderID": "agent id; the method is global with no project resource",
	},
	"TeamService.ArchiveSquad": {
		"squadID": "squad id; the method is global with no project resource",
	},
	"TeamService.AddSquadMember": {
		"squadID":  "squad id; the method is global with no project resource",
		"memberID": "member id; the method is global with no project resource",
	},
	"TeamService.RemoveSquadMember": {
		"squadID":  "squad id; the method is global with no project resource",
		"memberID": "member id; the method is global with no project resource",
	},
	"TeamService.ListSquadMembers": {
		"squadID": "squad id; the method is global with no project resource",
	},
	"TeamService.PreviewSquadBriefs": {
		"squadID": "squad id; the method is global with no project resource",
	},
	"TeamService.ListSquadActivity": {
		"squadID": "squad id; the method is global with no project resource",
		"issueID": "issue id filter; the method is global with no project resource",
	},
	"TeamService.UpdateSkill": {
		"id": "skill id; the method is global with no project resource",
	},
	"TeamService.DeleteSkill": {
		"id": "skill id; the method is global with no project resource",
	},
	"TeamService.ListSkillFiles": {
		"skillID": "skill id; the method is global with no project resource",
	},
	"TeamService.UpsertSkillFile": {
		"skillID": "skill id; the method is global with no project resource",
	},
	"TeamService.DeleteSkillFile": {
		"skillID": "skill id; the method is global with no project resource",
	},
	"TeamService.SetAgentSkillEnabled": {
		"agentID": "agent id; the method is global with no project resource",
		"skillID": "skill id; the method is global with no project resource",
	},
	"TeamService.ListAgentSkills": {
		"agentID": "agent id; the method is global with no project resource",
	},
	"TeamService.ListSkillAgents": {
		"skillID": "skill id; the method is global with no project resource",
	},
	"TeamService.RefreshSkillFromSource": {
		"skillID": "skill id; the method is global with no project resource",
	},
	"TeamService.UpdateQuickAction": {
		"id": "quick action id; the method is global with no project resource",
	},
	"TeamService.ArchiveQuickAction": {
		"id": "quick action id; the method is global with no project resource",
	},
	"TeamService.RestoreQuickAction": {
		"id": "quick action id; the method is global with no project resource",
	},
	"TeamService.RunQuickAction": {
		"actionID": "quick action id; the method is global with no project resource",
		"issueID":  "issue id; the method is global with no project resource",
	},
}
