package main

import (
	"context"

	"github.com/ur-wesley/fabrik/cli/canvasapi"
	"github.com/ur-wesley/fabrik/gui/internal/events"
)

// IdeasEventChanged tells the frontend to reload the Ideas map. It carries no idea text.
const IdeasEventChanged = "ideas:changed"

// IdeasService exposes the Ideas map over Wails RPC. It is desktop-only like QuickReachService:
// it is not in remoteServiceMap, so remote clients can never reach ideas.
type IdeasService struct {
	ctx context.Context
	// emit is the UI hub, never the shared hub that feeds remote clients.
	emit events.Emitter
	// pickDir opens a native folder dialog; wired in bindWailsServices.
	pickDir func() (string, error)
}

// emitChanged tells the frontend the background runner changed ideas. It goes
// only through the UI hub and carries no idea text.
func (s *IdeasService) emitChanged() {
	if s == nil || s.emit == nil {
		return
	}
	s.emit.Emit(IdeasEventChanged, map[string]any{})
}

func (s *IdeasService) bgCtx() context.Context {
	if s.ctx != nil {
		return s.ctx
	}
	return context.Background()
}

// List returns every live idea and visible link for the map.
func (s *IdeasService) List() (canvasapi.IdeaSnapshot, error) {
	return canvasapi.ListIdeas(s.bgCtx())
}

// GetSheet returns one sheet with its live ideas in reading order.
func (s *IdeasService) GetSheet(id string) (canvasapi.IdeaSheet, error) {
	return canvasapi.GetIdeaSheet(s.bgCtx(), id)
}

// SaveSheet stores the whole sheet text and keeps idea identities.
func (s *IdeasService) SaveSheet(in canvasapi.SaveIdeaSheetData) (canvasapi.IdeaSheet, error) {
	return canvasapi.SaveIdeaSheet(s.bgCtx(), in)
}

// SetPositions stores map positions.
func (s *IdeasService) SetPositions(positions []canvasapi.IdeaPosition) error {
	return canvasapi.SetIdeaPositions(s.bgCtx(), positions)
}

// SetPrivate keeps an idea away from the AI, or allows it again.
func (s *IdeasService) SetPrivate(id string, private bool) error {
	return canvasapi.SetIdeaPrivate(s.bgCtx(), id, private)
}

// AddTag adds a user tag.
func (s *IdeasService) AddTag(id, tag string) error {
	return canvasapi.AddIdeaTag(s.bgCtx(), id, tag)
}

// RemoveTag removes a tag from an idea for good.
func (s *IdeasService) RemoveTag(id, tag string) error {
	return canvasapi.RemoveIdeaTag(s.bgCtx(), id, tag)
}

// Link draws a user link, or accepts the AI suggestion for that pair.
func (s *IdeasService) Link(aID, bID string) error {
	return canvasapi.LinkIdeas(s.bgCtx(), aID, bID)
}

// Unlink removes a link for good.
func (s *IdeasService) Unlink(aID, bID string) error {
	return canvasapi.UnlinkIdeas(s.bgCtx(), aID, bID)
}

// Delete soft-deletes an idea.
func (s *IdeasService) Delete(id string) error { return canvasapi.DeleteIdea(s.bgCtx(), id) }

// Restore undoes Delete.
func (s *IdeasService) Restore(id string) error { return canvasapi.RestoreIdea(s.bgCtx(), id) }

// Visit records that the user looked at an idea.
func (s *IdeasService) Visit(id string) error { return canvasapi.VisitIdea(s.bgCtx(), id) }

// DismissQuestion clears the open question of an idea for good.
func (s *IdeasService) DismissQuestion(id string) error {
	return canvasapi.DismissIdeaQuestion(s.bgCtx(), id)
}

// Nudges returns the stored questions and directions for an idea, without an AI call.
func (s *IdeasService) Nudges(id string) (canvasapi.IdeaNudges, error) {
	return canvasapi.GetIdeaNudges(s.bgCtx(), id)
}

// CreateNudges asks the AI for new questions and directions for an idea.
func (s *IdeasService) CreateNudges(id string) (canvasapi.IdeaNudges, error) {
	return canvasapi.CreateIdeaNudges(s.bgCtx(), id)
}

// SetPromoted remembers the task or canvas thought created from an idea.
func (s *IdeasService) SetPromoted(id, kind, ref string) error {
	return canvasapi.SetIdeaPromoted(s.bgCtx(), id, kind, ref)
}

// AIStatus reports settings and background AI state.
func (s *IdeasService) AIStatus() (canvasapi.IdeaAIStatus, error) {
	return canvasapi.GetIdeaAIStatus(s.bgCtx())
}

// SaveSettings stores the background AI choices.
func (s *IdeasService) SaveSettings(in canvasapi.IdeaSettings) (canvasapi.IdeaSettings, error) {
	return canvasapi.SaveIdeaSettings(s.bgCtx(), in)
}

// ExportMarkdown asks for a folder and writes one Markdown file per sheet.
// It returns 0 when the user cancels the dialog.
func (s *IdeasService) ExportMarkdown() (int, error) {
	if s.pickDir == nil {
		return 0, nil
	}
	dir, err := s.pickDir()
	if err != nil || dir == "" {
		return 0, err
	}
	return canvasapi.ExportIdeasMarkdown(s.bgCtx(), dir)
}
