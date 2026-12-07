package canvasstore

import (
	"context"
	"database/sql"
	"fmt"
	"strings"

	"github.com/ur-wesley/fabrik/cli/internal/agentdef"
)

// Drop item statuses.
const (
	DropStatusUnsorted = "unsorted"
	DropStatusTriaged  = "triaged"
	DropStatusArchived = "archived"
)

// Outcome statuses.
const (
	OutcomeStatusPending   = "pending"
	OutcomeStatusRolledUp  = "rolled_up"
	OutcomeStatusDiscarded = "discarded"
)

// Queue job kinds (docs/CANVAS.md §5.3: build|verify sequential, the rest parallel-capable).
const (
	QueueKindBuild      = "build"
	QueueKindVerify     = "verify"
	QueueKindDiscuss    = "discuss"
	QueueKindThread     = "thread"
	QueueKindImprove    = "improve"
	QueueKindDropTriage = "drop-triage"
)

// Queue lanes.
const (
	QueueLaneSequential = "sequential"
	QueueLaneParallel   = "parallel"
)

// Queue job statuses.
const (
	QueueStatusQueued    = "queued"
	QueueStatusRunning   = "running"
	QueueStatusDone      = "done"
	QueueStatusFailed    = "failed"
	QueueStatusCancelled = "cancelled"
)

// Queue failure policies.
const (
	QueueFailPolicyDAG      = "dag"
	QueueFailPolicyFailFast = "fail_fast"
)

// Queue workspace isolation modes.
const (
	QueueIsolationShared   = "shared"
	QueueIsolationWorktree = "worktree"
)

// Build orchestration coordinator agents.
const (
	BuildAgentOrchestrator = agentdef.BuildOrchestratorOrchestrator
	BuildAgentQueueBuild   = agentdef.BuildOrchestratorQueueBuild
	BuildAgentBuild        = agentdef.BuildOrchestratorBuild
)

// NormalizeBuildAgent validates an optional queue job agent identifier.
// Empty string means inherit default from config/kind. Built-in orchestrator
// modes plus "agent:<slug>" and "squad:<slug>" teammate handles are accepted.
func NormalizeBuildAgent(s string) (string, error) {
	v := strings.ToLower(strings.TrimSpace(s))
	if v == "" {
		return "", nil
	}
	if rest, ok := strings.CutPrefix(v, "agent:"); ok {
		slug := strings.TrimSpace(rest)
		if !validHandleSlug(slug) {
			return "", fmt.Errorf("fabrik: invalid build agent %q (want agent:<slug>)", s)
		}
		return "agent:" + slug, nil
	}
	if rest, ok := strings.CutPrefix(v, "squad:"); ok {
		slug := strings.TrimSpace(rest)
		if !validHandleSlug(slug) {
			return "", fmt.Errorf("fabrik: invalid build agent %q (want squad:<slug>)", s)
		}
		return "squad:" + slug, nil
	}
	return normalizeEnum(v, "", "build agent",
		BuildAgentOrchestrator, BuildAgentQueueBuild, BuildAgentBuild, "queue-verify", "discuss")
}

// NormalizeDefaultBuildOrchestrator validates the global default build orchestrator.
func NormalizeDefaultBuildOrchestrator(s string) (string, error) {
	return normalizeEnum(s, BuildAgentOrchestrator, "default build orchestrator",
		BuildAgentOrchestrator, BuildAgentQueueBuild, BuildAgentBuild)
}

// NormalizeAllowedSubagents trims, lowercases, deduplicates, and validates subagent IDs.
func NormalizeAllowedSubagents(in []string) ([]string, error) {
	if len(in) == 0 {
		return []string{}, nil
	}
	seen := make(map[string]struct{}, len(in))
	out := make([]string, 0, len(in))
	for _, raw := range in {
		v := strings.ToLower(strings.TrimSpace(raw))
		if v == "" {
			continue
		}
		if !agentdef.IsBuildSubagent(v) {
			want := strings.Join(agentdef.BuildSubagents, "|")
			return nil, fmt.Errorf("fabrik: invalid build subagent %q (want %s)", raw, want)
		}
		if _, ok := seen[v]; ok {
			continue
		}
		seen[v] = struct{}{}
		out = append(out, v)
	}
	return out, nil
}

// NormalizeSubagentModels trims, validates subagent keys, and canonicalizes per-subagent model overrides.
// Empty values are omitted (default tier behavior); "fast" and "inherit" are lowercased.
func NormalizeSubagentModels(in map[string]string) (map[string]string, error) {
	if len(in) == 0 {
		return map[string]string{}, nil
	}
	out := make(map[string]string, len(in))
	for rawKey, rawVal := range in {
		k := strings.ToLower(strings.TrimSpace(rawKey))
		if !agentdef.IsBuildSubagent(k) {
			want := strings.Join(agentdef.BuildSubagents, "|")
			return nil, fmt.Errorf("fabrik: invalid subagent model key %q (want %s)", rawKey, want)
		}
		if v := normalizeSubagentModelValue(rawVal); v != "" {
			out[k] = v
		}
	}
	return out, nil
}

// SanitizeSubagentModels trims and drops unknown subagent keys without failing.
func SanitizeSubagentModels(in map[string]string) map[string]string {
	if len(in) == 0 {
		return map[string]string{}
	}
	out := make(map[string]string, len(in))
	for rawKey, rawVal := range in {
		k := strings.ToLower(strings.TrimSpace(rawKey))
		if !agentdef.IsBuildSubagent(k) {
			continue
		}
		if v := normalizeSubagentModelValue(rawVal); v != "" {
			out[k] = v
		}
	}
	return out
}

// CloneSubagentModels returns a shallow copy of a normalized subagent model map.
func CloneSubagentModels(in map[string]string) map[string]string {
	if len(in) == 0 {
		return nil
	}
	out := make(map[string]string, len(in))
	for k, v := range in {
		out[k] = v
	}
	return out
}

func normalizeSubagentModelValue(raw string) string {
	v := strings.TrimSpace(raw)
	if v == "" {
		return ""
	}
	switch strings.ToLower(v) {
	case agentdef.SubagentModelFast:
		return agentdef.SubagentModelFast
	case agentdef.SubagentModelInherit:
		return agentdef.SubagentModelInherit
	}
	if target := agentdef.ParseSubagentModelSpec(v); target.Provider != "" {
		// Lowercase only the known provider prefix; preserve model casing.
		return target.Provider + ":" + target.Model
	}
	return v
}

// Improve categories.
const (
	ImproveCategoryTests       = "tests"
	ImproveCategorySecurity    = "security"
	ImproveCategoryTechDebt    = "tech-debt"
	ImproveCategoryPerformance = "performance"
)

// Improve statuses.
const (
	ImproveStatusOpen      = "open"
	ImproveStatusImported  = "imported"
	ImproveStatusDismissed = "dismissed"
)

func normalizeEnum(raw, fallback, label string, allowed ...string) (string, error) {
	v := strings.ToLower(strings.TrimSpace(raw))
	if v == "" {
		return fallback, nil
	}
	for _, a := range allowed {
		if v == a {
			return v, nil
		}
	}
	return "", fmt.Errorf("fabrik: invalid %s %q (want %s)", label, raw, strings.Join(allowed, "|"))
}

// NormalizeDropStatus validates and canonicalizes a drop item status.
func NormalizeDropStatus(s string) (string, error) {
	return normalizeEnum(s, DropStatusUnsorted, "drop status", DropStatusUnsorted, DropStatusTriaged, DropStatusArchived)
}

// NormalizeOutcomeStatus validates and canonicalizes an outcome status.
func NormalizeOutcomeStatus(s string) (string, error) {
	return normalizeEnum(s, OutcomeStatusPending, "outcome status",
		OutcomeStatusPending, OutcomeStatusRolledUp, OutcomeStatusDiscarded)
}

// NormalizeQueueKind validates and canonicalizes a queue job kind.
func NormalizeQueueKind(s string) (string, error) {
	return normalizeEnum(s, QueueKindBuild, "queue kind",
		QueueKindBuild, QueueKindVerify, QueueKindDiscuss,
		QueueKindThread, QueueKindImprove, QueueKindDropTriage)
}

// NormalizeQueueLane validates and canonicalizes a queue lane.
func NormalizeQueueLane(s string) (string, error) {
	return normalizeEnum(s, QueueLaneSequential, "queue lane", QueueLaneSequential, QueueLaneParallel)
}

// DefaultLaneForKind returns the canonical execution lane for a queue job kind.
func DefaultLaneForKind(kind string) string {
	k, err := NormalizeQueueKind(kind)
	if err != nil {
		return QueueLaneSequential
	}
	switch k {
	case QueueKindDiscuss, QueueKindThread, QueueKindImprove, QueueKindDropTriage:
		return QueueLaneParallel
	default:
		return QueueLaneSequential
	}
}

// NormalizeQueueFailPolicy validates and canonicalizes a queue fail policy.
func NormalizeQueueFailPolicy(s string) (string, error) {
	return normalizeEnum(s, QueueFailPolicyDAG, "queue fail policy", QueueFailPolicyDAG, QueueFailPolicyFailFast)
}

// NormalizeQueueIsolation validates and canonicalizes a queue workspace isolation mode.
func NormalizeQueueIsolation(s string) (string, error) {
	return normalizeEnum(s, QueueIsolationShared, "queue isolation", QueueIsolationShared, QueueIsolationWorktree)
}

func validateQueueKindLane(kind, lane, isolation string) error {
	if DefaultLaneForKind(kind) == QueueLaneParallel {
		if lane != QueueLaneParallel {
			return fmt.Errorf("fabrik: queue kind %s requires lane %s (got %s)", kind, QueueLaneParallel, lane)
		}
		return nil
	}
	if lane != QueueLaneSequential && isolation != QueueIsolationWorktree {
		return fmt.Errorf("fabrik: queue kind %s requires lane %s unless isolation is %s (got lane %s, isolation %s)",
			kind, QueueLaneSequential, QueueIsolationWorktree, lane, isolation)
	}
	return nil
}

func isTerminalQueueStatus(status string) bool {
	return status == QueueStatusDone || status == QueueStatusFailed || status == QueueStatusCancelled
}

// NormalizeQueueStatus validates and canonicalizes a queue job status.
func NormalizeQueueStatus(s string) (string, error) {
	return normalizeEnum(s, QueueStatusQueued, "queue status",
		QueueStatusQueued, QueueStatusRunning, QueueStatusDone,
		QueueStatusFailed, QueueStatusCancelled)
}

// NormalizeImproveCategory validates and canonicalizes an improve category.
func NormalizeImproveCategory(s string) (string, error) {
	return normalizeEnum(s, ImproveCategoryTechDebt, "improve category",
		ImproveCategoryTests, ImproveCategorySecurity,
		ImproveCategoryTechDebt, ImproveCategoryPerformance)
}

// NormalizeImproveStatus validates and canonicalizes an improve status.
func NormalizeImproveStatus(s string) (string, error) {
	return normalizeEnum(s, ImproveStatusOpen, "improve status",
		ImproveStatusOpen, ImproveStatusImported, ImproveStatusDismissed)
}

type sqlQuerier interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

func rowExistsTx(ctx context.Context, q sqlQuerier, table, id string) (bool, error) {
	var n int
	if err := q.QueryRowContext(ctx, "SELECT COUNT(*) FROM "+table+" WHERE id = ?", id).Scan(&n); err != nil {
		return false, err
	}
	return n == 1, nil
}

func optStr(ns sql.NullString) *string { return strPtr(ns) }

func nullTrimmed(s string) sql.NullString {
	if trimmed := strings.TrimSpace(s); trimmed != "" {
		return sql.NullString{String: trimmed, Valid: true}
	}
	return sql.NullString{}
}

func requireNullExists(ctx context.Context, q sqlQuerier, table, label string, ns sql.NullString) error {
	if !ns.Valid {
		return nil
	}
	ok, err := rowExistsTx(ctx, q, table, ns.String)
	if err != nil {
		return err
	}
	if !ok {
		return fmt.Errorf("fabrik: %s %s not found", label, ns.String)
	}
	return nil
}
