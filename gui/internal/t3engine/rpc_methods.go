package t3engine

// Pinned t3code contract versions. Keep in sync with cli/internal/deps/deps.json.
const (
	PinnedT3Version              = "0.1.16"
	OrchestrationProtocolVersion = 2
)

// Server RPC method names (packages/contracts/src/rpc.ts).
const (
	MethodServerProbe            = "server.probe"
	MethodServerGetConfig        = "server.getConfig"
	MethodServerRefreshProviders = "server.refreshProviders"
	MethodServerUpdateProvider   = "server.updateProvider"
	MethodServerGetUsageSummary  = "server.getUsageSummary"
	MethodServerGetSettings      = "server.getSettings"
	MethodServerUpdateSettings   = "server.updateSettings"
)

// Project and workspace RPC method names.
const (
	MethodProjectsEnsureScratch = "projects.ensureScratch"
	MethodProjectsMutate        = "projects.mutate"
	MethodProjectsCreateNew     = "projects.createNew"
	MethodProjectsListEntries   = "projects.listEntries"
	MethodProjectsReadFile      = "projects.readFile"
	MethodThreadsMoveWorkspace  = "threads.moveWorkspace"
)

// Orchestration v2 RPC method names (orchestrationV2.ts).
const (
	MethodOrchestrationDispatchCommand          = "orchestration.dispatchCommand"
	MethodOrchestrationSubscribeShell           = "orchestration.subscribeShell"
	MethodOrchestrationSubscribeThread          = "orchestration.subscribeThread"
	MethodOrchestrationGetThreadProjection      = "orchestration.getThreadProjection"
	MethodOrchestrationGetArchivedShellSnapshot = "orchestration.getArchivedShellSnapshot"
	MethodOrchestrationGetTurnDiff              = "orchestration.getTurnDiff"
	MethodOrchestrationGetFullThreadDiff        = "orchestration.getFullThreadDiff"
	MethodOrchestrationGetTurnItem              = "orchestration.getTurnItem"
	MethodOrchestrationGetThreadFamily          = "orchestration.getThreadFamily"
	MethodOrchestrationForceStopThread          = "orchestration.forceStopThread"
	MethodOrchestrationLaunchThread             = "orchestration.launchThread"
	MethodOrchestrationSearchThreads            = "orchestration.searchThreads"
)

// VCS and git RPC method names.
const (
	MethodVCSCreateWorktree = "vcs.createWorktree"
	MethodVCSRemoveWorktree = "vcs.removeWorktree"
	MethodVCSRefreshStatus  = "vcs.refreshStatus"
	MethodVCSListRefs       = "vcs.listRefs"
	MethodVCSPull           = "vcs.pull"

	MethodGitRunStackedAction   = "git.runStackedAction"
	MethodGitResolvePullRequest = "git.resolvePullRequest"
)

// Provider auth/install and tools RPC method names.
const (
	MethodProviderAuthStart    = "provider.auth.start"
	MethodProviderAuthLogout   = "provider.auth.logout"
	MethodProviderInstallStart = "provider.install.start"

	MethodToolsList            = "tools.list"
	MethodToolsAgentMcpServers = "tools.agentMcpServers"
	MethodMcpGatewayServers    = "mcpGateway.servers"
)

// EventEngineStatus is the events.Emitter event name for EngineStatus updates.
const EventEngineStatus = "t3-engine-status"
