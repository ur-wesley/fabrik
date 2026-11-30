package canvasapi

import (
	"strings"

	"github.com/ur-wesley/fabrik/cli/internal/canvaslink"
)

type AutoLinkResult = canvaslink.Result
type AutoLinkEdgeSuggestion = canvaslink.EdgeSuggestion

func AutoLinkBoard(boardID string, dryRun bool) (AutoLinkResult, error) {
	return canvaslink.AutoLinkBoard(background(), strings.TrimSpace(boardID), dryRun)
}
