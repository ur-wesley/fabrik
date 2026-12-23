package canvasapi

import (
	"context"
	"log"
	"path/filepath"
	"strings"

	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
)

// SpawnBuildChatInput carries create-time fields for an inline build/verify thread.
type SpawnBuildChatInput struct {
	Provider        string   `json:"provider,omitempty"`
	ParentSessionID string   `json:"parent_session_id,omitempty"`
	Title           string   `json:"title,omitempty"`
	Prompt          string   `json:"prompt,omitempty"`
	PlanMarkdown    string   `json:"plan_markdown,omitempty"`
	BoardID         string   `json:"board_id"`
	Model           string   `json:"model,omitempty"`
	ThinkingLevel   string   `json:"thinking_level,omitempty"`
	AccessMode      string   `json:"access_mode,omitempty"`
	Isolation       string   `json:"isolation,omitempty"`
	ThreadKind      string   `json:"thread_kind,omitempty"`
	ScopeThoughtIDs []string `json:"scope_thought_ids,omitempty"`
	AutoStart       bool     `json:"auto_start,omitempty"`
}

// SpawnBuildChatResult is the spawned session plus its initial brief.
type SpawnBuildChatResult struct {
	InitialPrompt   string     `json:"initial_prompt"`
	Session         ACPSession `json:"session"`
	WorktreeCreated bool       `json:"worktree_created"`
}

// SessionDiffStat is one session's git diff summary.
type SessionDiffStat struct {
	SessionID    string `json:"session_id"`
	FilesChanged int    `json:"files_changed"`
	Additions    int    `json:"additions"`
	Deletions    int    `json:"deletions"`
	Dirty        bool   `json:"dirty"`
}

// discardOrphanSession drops a session whose setup failed, so a failed
// delegation never leaves an orphaned thread behind.
func discardOrphanSession(ctx context.Context, sessionID string) {
	if err := canvasstore.DeleteACPSession(ctx, sessionID); err != nil {
		log.Printf("canvasapi: discard orphaned session %s: %v", sessionID, err)
	}
}

func samePath(a, b string) bool {
	a = strings.TrimSpace(a)
	b = strings.TrimSpace(b)
	if a == b {
		return true
	}
	if filepath.IsAbs(a) && filepath.IsAbs(b) {
		ca, errA := filepath.Abs(a)
		cb, errB := filepath.Abs(b)
		if errA == nil && errB == nil && ca == cb {
			return true
		}
	}
	return false
}
