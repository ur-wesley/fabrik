package canvasapi

import (
	"context"

	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
	"github.com/ur-wesley/fabrik/cli/internal/ideas"
)

// Ideas types re-exported for the desktop GUI.
type (
	Idea              = ideas.Idea
	IdeaTag           = ideas.Tag
	IdeaLink          = ideas.Link
	IdeaSnapshot      = ideas.Snapshot
	IdeaParagraph     = ideas.Paragraph
	IdeaSheet         = ideas.Sheet
	IdeaPosition      = ideas.Position
	IdeaSettings      = ideas.Settings
	SaveIdeaSheetData = ideas.SaveSheetInput
)

// IdeaAIStatus is what the settings page shows: choices plus the live state of the background runner.
type IdeaAIStatus struct {
	ResolvedProvider  string       `json:"resolved_provider"`
	ResolvedModel     string       `json:"resolved_model"`
	UnavailableReason string       `json:"unavailable_reason"`
	LastError         string       `json:"last_error"`
	Settings          IdeaSettings `json:"settings"`
	RunsToday         int          `json:"runs_today"`
}

// ListIdeas returns every live idea and visible link for the map.
func ListIdeas(ctx context.Context) (IdeaSnapshot, error) {
	return canvasstore.ListIdeas(nonNilContext(ctx))
}

// GetIdeaSheet returns one sheet with its live ideas in reading order.
func GetIdeaSheet(ctx context.Context, id string) (IdeaSheet, error) {
	return canvasstore.GetIdeaSheet(nonNilContext(ctx), id)
}

// SaveIdeaSheet stores the whole sheet text and keeps idea identities. A stale
// base revision returns the store's conflict error, whose text starts with
// "fabrik: idea sheet conflict". A successful save restarts the quiet timers.
func SaveIdeaSheet(ctx context.Context, in SaveIdeaSheetData) (IdeaSheet, error) {
	sheet, err := canvasstore.SaveIdeaSheet(nonNilContext(ctx), in)
	if err != nil {
		return IdeaSheet{}, err
	}
	ideasActivity()
	return sheet, nil
}

// SetIdeaPositions stores map positions.
func SetIdeaPositions(ctx context.Context, positions []IdeaPosition) error {
	return canvasstore.SetIdeaPositions(nonNilContext(ctx), positions)
}

// SetIdeaPrivate keeps an idea away from the AI, or allows it again. Making an
// idea public is the only direction that wakes the runner; going private never
// leads to a send.
func SetIdeaPrivate(ctx context.Context, id string, private bool) error {
	if err := canvasstore.SetIdeaPrivate(nonNilContext(ctx), id, private); err != nil {
		return err
	}
	if !private {
		ideasWake()
	}
	return nil
}

// AddIdeaTag adds a user tag.
func AddIdeaTag(ctx context.Context, id, tag string) error {
	return canvasstore.AddIdeaTag(nonNilContext(ctx), id, tag)
}

// RemoveIdeaTag removes a tag and stops the AI from adding it to this idea again.
func RemoveIdeaTag(ctx context.Context, id, tag string) error {
	return canvasstore.RemoveIdeaTag(nonNilContext(ctx), id, tag)
}

// LinkIdeas draws a user link, or accepts the AI suggestion for that pair.
func LinkIdeas(ctx context.Context, a, b string) error {
	return canvasstore.LinkIdeas(nonNilContext(ctx), a, b)
}

// UnlinkIdeas removes a link and stops the AI from suggesting the pair again.
func UnlinkIdeas(ctx context.Context, a, b string) error {
	return canvasstore.UnlinkIdeas(nonNilContext(ctx), a, b)
}

// DeleteIdea soft-deletes an idea.
func DeleteIdea(ctx context.Context, id string) error {
	return canvasstore.DeleteIdea(nonNilContext(ctx), id)
}

// RestoreIdea undoes DeleteIdea.
func RestoreIdea(ctx context.Context, id string) error {
	return canvasstore.RestoreIdea(nonNilContext(ctx), id)
}

// VisitIdea records that the user looked at an idea.
func VisitIdea(ctx context.Context, id string) error {
	return canvasstore.VisitIdea(nonNilContext(ctx), id)
}

// DismissIdeaQuestion clears the open question and stops it from coming back.
func DismissIdeaQuestion(ctx context.Context, id string) error {
	return canvasstore.DismissIdeaQuestion(nonNilContext(ctx), id)
}

// SetIdeaPromoted remembers the task or canvas thought created from an idea.
func SetIdeaPromoted(ctx context.Context, id, kind, ref string) error {
	return canvasstore.SetIdeaPromoted(nonNilContext(ctx), id, kind, ref)
}

// SaveIdeaSettings stores the background AI choices and wakes the runner so a
// newly enabled AI is picked up without waiting for the next sheet save.
func SaveIdeaSettings(ctx context.Context, in IdeaSettings) (IdeaSettings, error) {
	saved, err := canvasstore.SaveIdeaSettings(nonNilContext(ctx), in)
	if err != nil {
		return IdeaSettings{}, err
	}
	ideasWake()
	return saved, nil
}
