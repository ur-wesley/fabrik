// Action tier: read = side-effect free, preview = dry-run/compute only,
// write/destructive = domain mutations. Stage 1 executes read + preview
// only; write/destructive always fail closed (mutations_disabled).
package actionapi

// Tiers.
const (
	TierRead        = "read"
	TierPreview     = "preview"
	TierWrite       = "write"
	TierDestructive = "destructive"
)

// Execution modes.
const (
	ModeSync = "sync"
	ModeJob  = "job"
)

// Current registry schema version. Bump when the ActionDef shape changes.
const SchemaVersion = "v1"

// Error codes.
const (
	CodeUnknownCapability    = "unknown_capability"
	CodeUnknownAction        = "unknown_action"
	CodeInvalidArgs          = "invalid_args"
	CodeInvalidTargets       = "invalid_targets"
	CodeAmbiguousIntent      = "ambiguous_intent"
	CodeMutationsDisabled    = "mutations_disabled"
	CodeUnsupportedWithoutHS = "unsupported_without_host"
)

// Capability adapter binding: which domain backs the executor.
const (
	AdapterWiki   = "wiki"
	AdapterCanvas = "canvas"
	AdapterIssues = "issues"
	AdapterMemory = "memory"
	AdapterGraph  = "graph"
	AdapterFlow   = "flow"
	AdapterQueue  = "queue"
)

// Retry classes for future Stage B scheduling.
const (
	RetryNone        = "none"
	RetryIdempotent  = "idempotent"
	RetryAtLeastOnce = "at_least_once"
)
