package canvasapi

import (
	"context"
	"errors"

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

var errIdeasNotImplemented = errors.New("fabrik: ideas are not implemented yet")

// ListIdeas returns every live idea and visible link for the map.
func ListIdeas(_ context.Context) (IdeaSnapshot, error) {
	return IdeaSnapshot{}, errIdeasNotImplemented
}

// GetIdeaSheet returns one sheet with its live ideas in reading order.
func GetIdeaSheet(_ context.Context, _ string) (IdeaSheet, error) {
	return IdeaSheet{}, errIdeasNotImplemented
}

// SaveIdeaSheet stores the whole sheet text and keeps idea identities.
func SaveIdeaSheet(_ context.Context, _ SaveIdeaSheetData) (IdeaSheet, error) {
	return IdeaSheet{}, errIdeasNotImplemented
}

// SetIdeaPositions stores map positions.
func SetIdeaPositions(_ context.Context, _ []IdeaPosition) error { return errIdeasNotImplemented }

// SetIdeaPrivate keeps an idea away from the AI, or allows it again.
func SetIdeaPrivate(_ context.Context, _ string, _ bool) error { return errIdeasNotImplemented }

// AddIdeaTag adds a user tag.
func AddIdeaTag(_ context.Context, _, _ string) error { return errIdeasNotImplemented }

// RemoveIdeaTag removes a tag and stops the AI from adding it to this idea again.
func RemoveIdeaTag(_ context.Context, _, _ string) error { return errIdeasNotImplemented }

// LinkIdeas draws a user link, or accepts the AI suggestion for that pair.
func LinkIdeas(_ context.Context, _, _ string) error { return errIdeasNotImplemented }

// UnlinkIdeas removes a link and stops the AI from suggesting the pair again.
func UnlinkIdeas(_ context.Context, _, _ string) error { return errIdeasNotImplemented }

// DeleteIdea soft-deletes an idea.
func DeleteIdea(_ context.Context, _ string) error { return errIdeasNotImplemented }

// RestoreIdea undoes DeleteIdea.
func RestoreIdea(_ context.Context, _ string) error { return errIdeasNotImplemented }

// VisitIdea records that the user looked at an idea.
func VisitIdea(_ context.Context, _ string) error { return errIdeasNotImplemented }

// DismissIdeaQuestion clears the open question and stops it from coming back.
func DismissIdeaQuestion(_ context.Context, _ string) error { return errIdeasNotImplemented }

// SetIdeaPromoted remembers the task or canvas thought created from an idea.
func SetIdeaPromoted(_ context.Context, _, _, _ string) error { return errIdeasNotImplemented }

// GetIdeaAIStatus reports settings and background AI state.
func GetIdeaAIStatus(_ context.Context) (IdeaAIStatus, error) {
	return IdeaAIStatus{}, errIdeasNotImplemented
}

// SaveIdeaSettings stores the background AI choices.
func SaveIdeaSettings(_ context.Context, _ IdeaSettings) (IdeaSettings, error) {
	return IdeaSettings{}, errIdeasNotImplemented
}

// ExportIdeasMarkdown writes one Markdown file per sheet into dir and returns the file count.
func ExportIdeasMarkdown(_ context.Context, _ string) (int, error) {
	return 0, errIdeasNotImplemented
}
