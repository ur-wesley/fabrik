// Package t3engine holds the Go side of Fabrik's t3code (T3 Code v0.1.16 /
// orchestrationProtocol=2) integration: wire types, the Fabrik-only overlay
// metadata store, MCP wiring checks, and pure 1:1 mappers to Fabrik's canvas
// types.
//
// This file defines the JSON-tagged Go structs mirroring the verified t3code
// wire payloads. Unknown JSON fields are ignored by encoding/json so older
// structs keep decoding newer server snapshots.
package t3engine

import (
	"bytes"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
)

// Runtime modes accepted by t3code's ProviderPolicy (RuntimeMode).
const (
	RuntimeModeApprovalRequired = "approval-required"
	RuntimeModeAutoAcceptEdits  = "auto-accept-edits"
	RuntimeModeAuto             = "auto"
	RuntimeModeFullAccess       = "full-access"
	DefaultT3RuntimeMode        = RuntimeModeFullAccess
	InteractionModeDefault      = "default"
	InteractionModePlan         = "plan"
	DefaultProviderInteraction  = InteractionModeDefault
	DefaultThinkingLevel        = "auto"
	DefaultAccessMode           = "full"
	DefaultAgent                = "general"
	DefaultArchitectAgent       = "architect"
	DefaultRepoJSON             = "{}"
)

// ModelOptionChoice is one selectable choice of a ProviderOptionDescriptor
// (packages/contracts/src/model.ts ProviderOptionChoice).
type ModelOptionChoice struct {
	ID          string `json:"id"`
	Label       string `json:"label"`
	Description string `json:"description,omitempty"`
	IsDefault   bool   `json:"isDefault,omitempty"`
}

// ModelOptionDescriptor mirrors t3code's ProviderOptionDescriptor union:
// select descriptors carry Options and a string CurrentValue; boolean
// descriptors carry a bool CurrentValue. Role is "reasoning" or "mode" when
// the descriptor marks Fabrik-relevant controls.
type ModelOptionDescriptor struct {
	ID                   string              `json:"id"`
	Label                string              `json:"label"`
	Description          string              `json:"description,omitempty"`
	Type                 string              `json:"type"` // "select" | "boolean"
	Options              []ModelOptionChoice `json:"options,omitempty"`
	CurrentValue         any                 `json:"currentValue,omitempty"`
	PromptInjectedValues []string            `json:"promptInjectedValues,omitempty"`
	Role                 string              `json:"role,omitempty"` // "reasoning" | "mode"
}

// ModelCapabilities is ServerProviderModel.capabilities.
type ModelCapabilities struct {
	OptionDescriptors []ModelOptionDescriptor `json:"optionDescriptors,omitempty"`
	OptionProfileID   string                  `json:"optionProfileId,omitempty"`
}

// ProviderOptionSelection is one {id, value} target option selection.
// Value is a string or bool on the wire.
type ProviderOptionSelection struct {
	ID    string `json:"id"`
	Value any    `json:"value"`
}

// ProviderOptionSelections decodes both t3code encodings: the canonical array
// of {id, value} entries and the legacy object map ({"effort":"high"}).
type ProviderOptionSelections []ProviderOptionSelection

// UnmarshalJSON accepts either the array form or the legacy object map.
func (s *ProviderOptionSelections) UnmarshalJSON(data []byte) error {
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		*s = nil
		return nil
	}
	switch trimmed[0] {
	case '[':
		var list []ProviderOptionSelection
		if err := json.Unmarshal(trimmed, &list); err != nil {
			return err
		}
		*s = list
		return nil
	case '{':
		var raw map[string]json.RawMessage
		if err := json.Unmarshal(trimmed, &raw); err != nil {
			return err
		}
		keys := make([]string, 0, len(raw))
		for k := range raw {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		list := make([]ProviderOptionSelection, 0, len(keys))
		for _, k := range keys {
			id := strings.TrimSpace(k)
			if id == "" {
				continue
			}
			var strVal string
			if err := json.Unmarshal(raw[k], &strVal); err == nil {
				if v := strings.TrimSpace(strVal); v != "" {
					list = append(list, ProviderOptionSelection{ID: id, Value: v})
				}
				continue
			}
			var boolVal bool
			if err := json.Unmarshal(raw[k], &boolVal); err == nil {
				list = append(list, ProviderOptionSelection{ID: id, Value: boolVal})
			}
		}
		*s = list
		return nil
	default:
		return fmt.Errorf("t3engine: model selection options must be an array or object")
	}
}

// ModelSelection is t3code's ModelSelection (modelSelection.ts):
// {instanceId, model, options?}.
type ModelSelection struct {
	InstanceID string                   `json:"instanceId"`
	Model      string                   `json:"model"`
	Options    ProviderOptionSelections `json:"options,omitempty"`
}

// ServerProviderAuth is the subset of ServerProviderAuth Fabrik displays.
type ServerProviderAuth struct {
	Status              string          `json:"status"`
	Type                string          `json:"type,omitempty"`
	Label               string          `json:"label,omitempty"`
	Email               string          `json:"email,omitempty"`
	Action              json.RawMessage `json:"action,omitempty"`
	CanLogout           *bool           `json:"canLogout,omitempty"`
	SubscriptionSharing *bool           `json:"subscriptionSharing,omitempty"`
	ProfileID           string          `json:"profileId,omitempty"`
	WorkspaceID         string          `json:"workspaceId,omitempty"`
	Endpoint            string          `json:"endpoint,omitempty"`
}

// ServerProviderSetup mirrors ServerProvider.setup.
type ServerProviderSetup struct {
	CanAuthenticate  bool   `json:"canAuthenticate"`
	CanInstall       bool   `json:"canInstall"`
	DocumentationURL string `json:"documentationUrl,omitempty"`
}

// ServerProviderNativeSessions mirrors ServerProvider.nativeSessions.
type ServerProviderNativeSessions struct {
	CanList   bool  `json:"canList"`
	CanLoad   bool  `json:"canLoad"`
	CanResume bool  `json:"canResume"`
	CanDelete *bool `json:"canDelete,omitempty"`
}

// ServerProviderRuntimePaths mirrors ServerProvider.runtimePaths.
type ServerProviderRuntimePaths struct {
	HomePath       string  `json:"homePath"`
	ShadowHomePath *string `json:"shadowHomePath,omitempty"`
}

// ServerProviderSubProvider mirrors ServerProviderSubProvider.
type ServerProviderSubProvider struct {
	Name              string `json:"name"`
	UnavailableReason string `json:"unavailableReason,omitempty"`
}

// ServerProviderModel is one model advertised by a t3code provider
// (server.ts ServerProviderModel).
type ServerProviderModel struct {
	Slug                   string             `json:"slug"`
	Name                   string             `json:"name"`
	ShortName              string             `json:"shortName,omitempty"`
	SubProvider            string             `json:"subProvider,omitempty"`
	Aliases                []string           `json:"aliases,omitempty"`
	Badge                  string             `json:"badge,omitempty"`
	IsCustom               bool               `json:"isCustom"`
	IsDefault              *bool              `json:"isDefault,omitempty"`
	IsLegacy               *bool              `json:"isLegacy,omitempty"`
	SupportsTextGeneration *bool              `json:"supportsTextGeneration,omitempty"`
	SupportsAudioInput     *bool              `json:"supportsAudioInput,omitempty"`
	Capabilities           *ModelCapabilities `json:"capabilities,omitempty"`
}

// McpStartupFailureSignIn identifies the thread session for an agent MCP server
// OAuth flow when startup failed due to authentication.
type McpStartupFailureSignIn struct {
	ThreadID         string `json:"threadId"`
	ProviderThreadID string `json:"providerThreadId"`
}

// McpStartupFailure mirrors server.ts McpStartupFailure.
type McpStartupFailure struct {
	Name       string                   `json:"name"`
	CanDisable bool                     `json:"canDisable"`
	DefinedBy  string                   `json:"definedBy"` // "agent" | "settings" | "project"
	ProjectID  *string                  `json:"projectId,omitempty"`
	SignIn     *McpStartupFailureSignIn `json:"signIn,omitempty"`
	Message    string                   `json:"message,omitempty"`
	Error      string                   `json:"error,omitempty"`
}

// AgentMcpServerTransport describes how an agent MCP server connects.
type AgentMcpServerTransport struct {
	Type    string          `json:"type"`
	URL     string          `json:"url,omitempty"`
	Command string          `json:"command,omitempty"`
	Args    []string        `json:"args,omitempty"`
	Headers json.RawMessage `json:"headers,omitempty"`
}

// AgentMcpServerSource identifies which agent config file defined an MCP server.
type AgentMcpServerSource struct {
	Agent  string `json:"agent,omitempty"`
	Driver string `json:"driver,omitempty"`
	File   string `json:"file,omitempty"`
}

// AgentMcpServer mirrors one server entry returned by tools.agentMcpServers.
type AgentMcpServer struct {
	Name          string                   `json:"name"`
	Transport     *AgentMcpServerTransport `json:"transport,omitempty"`
	ValuesToEnter []string                 `json:"valuesToEnter,omitempty"`
	Dropped       []string                 `json:"dropped,omitempty"`
	Sources       []AgentMcpServerSource   `json:"sources,omitempty"`
}

// AgentMcpServers is the payload returned by tools.agentMcpServers.
type AgentMcpServers struct {
	Servers []AgentMcpServer `json:"servers"`
}

// McpGatewayServer mirrors provider.ts McpGatewayServer.
type McpGatewayServer struct {
	Name        string `json:"name"`
	Summary     string `json:"summary"`
	Unavailable string `json:"unavailable,omitempty"`
	Icon        string `json:"icon,omitempty"`
	SignIn      string `json:"signIn"`
}

// McpGatewayServers mirrors provider.ts McpGatewayServers.
type McpGatewayServers struct {
	Enabled   bool               `json:"enabled"`
	Servers   []McpGatewayServer `json:"servers"`
	ProjectID string             `json:"projectId,omitempty"`
}

// T3ServerSettings is the subset of t3code ServerSettings exposed to Fabrik.
type T3ServerSettings struct {
	DefaultModelSelection    *ModelSelection `json:"defaultModelSelection,omitempty"`
	IdleCompaction           string          `json:"idleCompaction,omitempty"`
	AutoResumeLimitedThreads *bool           `json:"autoResumeLimitedThreads,omitempty"`
}

// T3ServerSettingsPatch is the partial patch sent to server.updateSettings.
type T3ServerSettingsPatch struct {
	DefaultModelSelection    *ModelSelection `json:"defaultModelSelection,omitempty"`
	IdleCompaction           string          `json:"idleCompaction,omitempty"`
	AutoResumeLimitedThreads *bool           `json:"autoResumeLimitedThreads,omitempty"`
}

// RewindPreviewResult is a dry-run preview of rolling back a thread to a target
// checkpoint, run, or user message.
type RewindPreviewResult struct {
	HasCheckpoint bool          `json:"has_checkpoint"`
	DroppedTurns  int           `json:"dropped_turns"`
	Files         []ChangedFile `json:"files"`
	RepoRoot      string        `json:"repo_root"`
}

// ServerProvider mirrors server.ts ServerProvider (v0.1.16).
type ServerProvider struct {
	McpStartupFailures           []McpStartupFailure           `json:"mcpStartupFailures,omitempty"`
	InstanceID                   string                        `json:"instanceId"`
	Driver                       string                        `json:"driver"`
	DisplayName                  string                        `json:"displayName,omitempty"`
	AccentColor                  string                        `json:"accentColor,omitempty"`
	IconURL                      string                        `json:"iconUrl,omitempty"`
	BadgeLabel                   string                        `json:"badgeLabel,omitempty"`
	Continuation                 json.RawMessage               `json:"continuation,omitempty"`
	ShowInteractionModeToggle    *bool                         `json:"showInteractionModeToggle,omitempty"`
	ReportsContextWindow         *bool                         `json:"reportsContextWindow,omitempty"`
	SupportedRuntimeModes        []string                      `json:"supportedRuntimeModes,omitempty"`
	SupportsConversationRollback *bool                         `json:"supportsConversationRollback,omitempty"`
	SupportsTextGeneration       *bool                         `json:"supportsTextGeneration,omitempty"`
	InvestigatesCheckout         *bool                         `json:"investigatesCheckout,omitempty"`
	Setup                        *ServerProviderSetup          `json:"setup,omitempty"`
	NativeSessions               *ServerProviderNativeSessions `json:"nativeSessions,omitempty"`
	ConfigurableProviders        *bool                         `json:"configurableProviders,omitempty"`
	RuntimePaths                 *ServerProviderRuntimePaths   `json:"runtimePaths,omitempty"`
	Enabled                      bool                          `json:"enabled"`
	Installed                    bool                          `json:"installed"`
	Version                      string                        `json:"version,omitempty"`
	InstalledVersion             string                        `json:"installedVersion,omitempty"`
	Status                       string                        `json:"status,omitempty"`
	Auth                         *ServerProviderAuth           `json:"auth,omitempty"`
	CheckedAt                    string                        `json:"checkedAt,omitempty"`
	Message                      string                        `json:"message,omitempty"`
	Availability                 string                        `json:"availability,omitempty"`
	UnavailableReason            string                        `json:"unavailableReason,omitempty"`
	Models                       []ServerProviderModel         `json:"models"`
	SubProviders                 []ServerProviderSubProvider   `json:"subProviders,omitempty"`
	ModelsRetained               *bool                         `json:"modelsRetained,omitempty"`
	ModelsIncomplete             *bool                         `json:"modelsIncomplete,omitempty"`
	UpdateRequiredModels         json.RawMessage               `json:"updateRequiredModels,omitempty"`
	SlashCommands                json.RawMessage               `json:"slashCommands,omitempty"`
	Skills                       json.RawMessage               `json:"skills,omitempty"`
	WorkspaceSnapshots           json.RawMessage               `json:"workspaceSnapshots,omitempty"`
	WorkspaceRescannedAt         string                        `json:"workspaceRescannedAt,omitempty"`
	UsageLimits                  json.RawMessage               `json:"usageLimits,omitempty"`
	VersionAdvisory              json.RawMessage               `json:"versionAdvisory,omitempty"`
	CompatibilityAdvisory        json.RawMessage               `json:"compatibilityAdvisory,omitempty"`
	UpdateState                  json.RawMessage               `json:"updateState,omitempty"`
	CatalogDigest                string                        `json:"catalogDigest,omitempty"`
	LoadedCatalogDigest          string                        `json:"loadedCatalogDigest,omitempty"`
}

// ServerConfig is the server.getConfig payload (server.ts ServerConfig).
// Only the fields Fabrik consumes are typed; the rest round-trips as raw JSON.
type ServerConfig struct {
	Environment             json.RawMessage                    `json:"environment,omitempty"`
	Auth                    json.RawMessage                    `json:"auth,omitempty"`
	Cwd                     string                             `json:"cwd,omitempty"`
	Hostname                string                             `json:"hostname,omitempty"`
	HomeDirectory           string                             `json:"homeDirectory,omitempty"`
	KeybindingsConfigPath   string                             `json:"keybindingsConfigPath,omitempty"`
	Keybindings             json.RawMessage                    `json:"keybindings,omitempty"`
	Issues                  json.RawMessage                    `json:"issues,omitempty"`
	Providers               []ServerProvider                   `json:"providers"`
	AvailableEditors        []string                           `json:"availableEditors,omitempty"`
	RemoteOpenTargets       json.RawMessage                    `json:"remoteOpenTargets,omitempty"`
	Observability           json.RawMessage                    `json:"observability,omitempty"`
	Settings                json.RawMessage                    `json:"settings,omitempty"`
	ModelCapabilityProfiles map[string][]ModelOptionDescriptor `json:"modelCapabilityProfiles,omitempty"`
	FeatureFlags            map[string]bool                    `json:"featureFlags,omitempty"`
	ServerTime              string                             `json:"serverTime,omitempty"`
}

// VcsWorktree is one {path, refName} worktree reference.
type VcsWorktree struct {
	Path    string `json:"path"`
	RefName string `json:"refName"`
}

// VcsWorktreeResult mirrors VcsCreateWorktreeResult ({worktree}).
type VcsWorktreeResult struct {
	Worktree VcsWorktree `json:"worktree"`
}

// GitStackedAction branch step result.
type GitStackedActionBranchStep struct {
	Status string `json:"status"`
	Name   string `json:"name,omitempty"`
}

// GitStackedAction commit step result.
type GitStackedActionCommitStep struct {
	Status    string `json:"status"`
	CommitSHA string `json:"commitSha,omitempty"`
	Subject   string `json:"subject,omitempty"`
}

// GitStackedAction push step result.
type GitStackedActionPushStep struct {
	Status         string `json:"status"`
	Branch         string `json:"branch,omitempty"`
	UpstreamBranch string `json:"upstreamBranch,omitempty"`
	SetUpstream    *bool  `json:"setUpstream,omitempty"`
}

// GitStackedAction PR step result.
type GitStackedActionPRStep struct {
	Status     string `json:"status"`
	URL        string `json:"url,omitempty"`
	Number     int    `json:"number,omitempty"`
	BaseBranch string `json:"baseBranch,omitempty"`
	HeadBranch string `json:"headBranch,omitempty"`
	Title      string `json:"title,omitempty"`
}

// GitStackedActionToastRunAction is the run_action CTA payload.
type GitStackedActionToastRunAction struct {
	Kind string `json:"kind"`
}

// GitStackedActionToastCTA mirrors GitRunStackedActionToastCta.
type GitStackedActionToastCTA struct {
	Kind   string                          `json:"kind"`
	Label  string                          `json:"label,omitempty"`
	URL    string                          `json:"url,omitempty"`
	Action *GitStackedActionToastRunAction `json:"action,omitempty"`
}

// GitStackedActionToast mirrors GitRunStackedActionToast.
type GitStackedActionToast struct {
	Title       string                   `json:"title"`
	Description string                   `json:"description,omitempty"`
	CTA         GitStackedActionToastCTA `json:"cta"`
}

// GitStackedActionResult mirrors git.ts GitRunStackedActionResult.
type GitStackedActionResult struct {
	Action string                     `json:"action"`
	Branch GitStackedActionBranchStep `json:"branch"`
	Commit GitStackedActionCommitStep `json:"commit"`
	Push   GitStackedActionPushStep   `json:"push"`
	PR     GitStackedActionPRStep     `json:"pr"`
	Toast  GitStackedActionToast      `json:"toast"`
}

// NormalizeToT3Provider maps a Fabrik provider id onto the t3code driver /
// instance id. Fabrik's "claude" is t3code's "claudeAgent"; every other
// provider id (codex, opencode, cursor, antigravity, grok, pi, ...) is
// preserved as supplied.
func NormalizeToT3Provider(fabrikProvider string) string {
	p := strings.TrimSpace(fabrikProvider)
	if p == "" {
		return ""
	}
	switch strings.ToLower(p) {
	case "claude", "claudeagent", "claude-agent", "claude_agent":
		return "claudeAgent"
	default:
		return p
	}
}

// NormalizeToFabrikProvider maps a t3code driver / instance id onto Fabrik's
// provider id: "claudeAgent" becomes "claude"; other ids are preserved.
func NormalizeToFabrikProvider(t3InstanceOrDriver string) string {
	p := strings.TrimSpace(t3InstanceOrDriver)
	if p == "" {
		return ""
	}
	switch strings.ToLower(p) {
	case "claudeagent", "claude-agent", "claude_agent":
		return "claude"
	default:
		return p
	}
}

// ThreadLineage mirrors the lineage object on OrchestrationV2ThreadShell:
// {"parentThreadId", "relationshipToParent", "rootThreadId", "sideChat",
// "workflowStep"}.
type ThreadLineage struct {
	ParentThreadID       string `json:"parentThreadId"`
	RelationshipToParent string `json:"relationshipToParent"`
	RootThreadID         string `json:"rootThreadId"`
	SideChat             bool   `json:"sideChat,omitempty"`
	WorkflowStep         bool   `json:"workflowStep,omitempty"`
}

// ThreadDelegatedFrom mirrors the delegatedFrom object on
// OrchestrationV2ThreadShell: {"environmentId", "threadId", "title"}.
type ThreadDelegatedFrom struct {
	EnvironmentID string `json:"environmentId"`
	ThreadID      string `json:"threadId"`
	Title         string `json:"title"`
}

// ParseThreadLineage extracts the parent thread id, relationship and
// subagent flag from a thread shell's raw lineage/delegatedFrom JSON. It is
// tolerant: empty, null or malformed JSON yields zero values.
//
// parentID is the first non-empty of lineage.parentThreadId or
// delegatedFrom.threadId, cleared when it names the thread itself. isSubagent
// is true when lineage.relationshipToParent is "subagent" or delegatedFrom
// names a parent thread. When isSubagent is true and no relationship was
// decoded, relationship defaults to "subagent".
func ParseThreadLineage(t ThreadShell) (parentID string, relationship string, isSubagent bool) {
	var lineage ThreadLineage
	if raw := bytes.TrimSpace(t.Lineage); len(raw) > 0 {
		_ = json.Unmarshal(raw, &lineage)
	}
	var delegated ThreadDelegatedFrom
	if raw := bytes.TrimSpace(t.DelegatedFrom); len(raw) > 0 {
		_ = json.Unmarshal(raw, &delegated)
	}

	relationship = strings.TrimSpace(lineage.RelationshipToParent)
	parentID = strings.TrimSpace(lineage.ParentThreadID)
	if parentID == "" {
		parentID = strings.TrimSpace(delegated.ThreadID)
	}
	if parentID == strings.TrimSpace(t.ID) {
		parentID = ""
	}
	isSubagent = strings.EqualFold(relationship, "subagent") ||
		strings.TrimSpace(delegated.ThreadID) != ""
	if relationship == "" && isSubagent {
		relationship = "subagent"
	}
	return parentID, relationship, isSubagent
}
