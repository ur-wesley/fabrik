package canvasapi

import (
	"context"

	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
)

// QuickAction aliases.
type (
	QuickAction      = canvasstore.QuickAction
	QuickActionInput = canvasstore.QuickActionInput
)

// ListQuickActions lists quick actions.
func ListQuickActions(ctx context.Context, includeArchived bool) ([]QuickAction, error) {
	return canvasstore.ListQuickActions(ctx, includeArchived)
}

// CreateQuickAction creates a quick action.
func CreateQuickAction(ctx context.Context, in QuickActionInput) (QuickAction, error) {
	return canvasstore.CreateQuickAction(ctx, in)
}

// UpdateQuickAction updates a quick action.
func UpdateQuickAction(ctx context.Context, id string, in QuickActionInput) (QuickAction, error) {
	return canvasstore.UpdateQuickAction(ctx, id, in)
}

// ArchiveQuickAction archives a quick action.
func ArchiveQuickAction(ctx context.Context, id string) (QuickAction, error) {
	return canvasstore.ArchiveQuickAction(ctx, id)
}

// RestoreQuickAction restores a quick action.
func RestoreQuickAction(ctx context.Context, id string) (QuickAction, error) {
	return canvasstore.RestoreQuickAction(ctx, id)
}
