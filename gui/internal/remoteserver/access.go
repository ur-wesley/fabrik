package remoteserver

import "errors"

// ErrGlobalResource is what a Resolver returns for a resource that belongs to no project, such as a global
// workflow. Only view methods may touch it.
var ErrGlobalResource = errors.New("global resource")

// ResourceKind is what a method argument identifies: a project file path, a project, a board, and so on.
type ResourceKind string

const (
	ResPath            ResourceKind = "path"
	ResProject         ResourceKind = "project"
	ResBoard           ResourceKind = "board"
	ResThought         ResourceKind = "thought"
	ResBranch          ResourceKind = "branch"
	ResEdge            ResourceKind = "edge"
	ResChatSession     ResourceKind = "chat_session"
	ResTerminalSession ResourceKind = "terminal_session"
	ResWorkflow        ResourceKind = "workflow"
	ResWorkflowRun     ResourceKind = "workflow_run"
	ResQueueJob        ResourceKind = "queue_job"
	ResDropItem        ResourceKind = "drop_item"
	ResOutcome         ResourceKind = "outcome"
	ResImproveItem     ResourceKind = "improve_item"
	ResWikiRun         ResourceKind = "wiki_run"
	ResChangeSet       ResourceKind = "change_set"
)

// ResourceArg names one argument that identifies a resource.
// Index is the wire argument position. Each means the argument is a JSON array and every element
// identifies a resource. Field, when set, is the JSON key of the identifier inside the argument
// object (or inside each array element when Each is set).
type ResourceArg struct {
	Index int
	Kind  ResourceKind
	Each  bool
	Field string
	// Optional lets the argument be empty or absent. Without it, an empty or absent ResPath or ResProject
	// argument denies the call (permission_denied: project <none>), so a blank path cannot skip the check.
	// A non-empty value is always checked, Optional or not.
	Optional bool
}

// Scope says how a method's result is bounded.
type Scope string

const (
	// ScopeResource: the method acts on the resources named by its arguments.
	ScopeResource Scope = "resource"
	// ScopeFiltered: the method is global, and its result must pass a registered filter.
	ScopeFiltered Scope = "filtered"
	// ScopeGlobal: the method touches no project data and is allowed to any device with the capability.
	ScopeGlobal Scope = "global"
)

// MethodAccess is what a remote method needs: its capability, its scope and the resources it touches.
type MethodAccess struct {
	Cap       Capability
	Scope     Scope
	Resources []ResourceArg
}

// Resolver maps a resource id to the absolute, cleaned repo path of the project that owns it. An error
// means the resource could not be resolved, and the caller must deny the request.
type Resolver interface {
	RepoFor(kind ResourceKind, id string) (string, error)
}

// AccessTable maps "Service.Method" to its access rule.
type AccessTable map[string]MethodAccess
