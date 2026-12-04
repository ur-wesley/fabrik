package main

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/ur-wesley/fabrik/cli/canvasapi"
)

// CanvasTurnChanges is one finished turn's checkpoint, as the diff panel shows it. Available is false when the turn
// has no checkpoint: a non-git working directory, or a turn that is still running.
type CanvasTurnChanges struct {
	Available bool                `json:"available"`
	Files     []CanvasChangedFile `json:"files"`
	Diff      string              `json:"diff"`
	Truncated bool                `json:"truncated"`
	// RepoRoot is the git top level of the turn's checkpoint repository, "" when the turn has none.
	RepoRoot string `json:"repo_root"`
}

// CanvasChangedFile is one file a turn changed, with its status letter and line counts.
type CanvasChangedFile struct {
	Path   string `json:"path"`
	Status string `json:"status"` // "A" | "M" | "D"
	Adds   int    `json:"adds"`
	Dels   int    `json:"dels"`
}

// CanvasRewindResult is what one rewind removed and restored: the truncated session, the removed user message for
// the composer, and the paths put back on disk.
type CanvasRewindResult struct {
	Session         CanvasACPSession `json:"session"`
	Body            string           `json:"body"`
	AttachmentsJSON string           `json:"attachments_json"`
	RestoredPaths   []string         `json:"restored_paths"`
}

// TurnChanges returns one finished turn's changed files and diff, from its checkpoint. A turn without a checkpoint
// reports Available false rather than an error, so the diff panel can say so.
func (s *ChatService) TurnChanges(sessionID, userMessageID string) (*CanvasTurnChanges, error) {
	out, err := canvasapi.GetTurnChanges(sessionID, userMessageID)
	if err != nil {
		return nil, err
	}
	return newCanvasTurnChanges(out), nil
}

// newCanvasTurnChanges maps a canvasapi turn-change payload to the one the window binds to. The checkpoint's file type
// lives in cli/internal/checkpoint, which this module cannot import, so the files are read field by field instead of
// being aliased.
func newCanvasTurnChanges(out canvasapi.TurnChanges) *CanvasTurnChanges {
	files := make([]CanvasChangedFile, 0, len(out.Files))
	for _, f := range out.Files {
		files = append(files, CanvasChangedFile{Path: f.Path, Status: f.Status, Adds: f.Adds, Dels: f.Dels})
	}
	return &CanvasTurnChanges{
		Available: out.Available,
		Files:     files,
		Diff:      out.Diff,
		Truncated: out.Truncated,
		RepoRoot:  out.RepoRoot,
	}
}

// UndoTurn puts the turn's own changed files back to their before snapshot. pathsJSON selects a subset; an empty
// string or "[]" undoes every path the turn changed. It returns the paths it restored and tells every window that
// files changed, so open file views refresh.
func (s *ChatService) UndoTurn(sessionID, userMessageID, pathsJSON string) ([]string, error) {
	sid := strings.TrimSpace(sessionID)
	paths, err := parseTurnPaths(pathsJSON)
	if err != nil {
		return nil, err
	}
	restored, err := canvasapi.UndoTurnFiles(sid, userMessageID, paths)
	// A partial restore still put files back on disk, so every window refreshes its file views.
	if len(restored) > 0 {
		s.emit.Emit(HomeEventChanged, HomeChangedEvent{Namespaces: []string{"*"}})
	}
	if err != nil {
		return nonNilSlice(restored), err
	}
	// The undo held the session's turn slot, so a message queued behind the undone turn may still be waiting.
	s.drainQueuedAfterChange(sid)
	return nonNilSlice(restored), nil
}

// Rewind removes userMessageID and everything after it, and restores that turn's before snapshot over the paths the
// rewound turns changed when restoreFiles is set. It returns the truncated session and the removed message for the
// composer, tells every window that files changed when it restored files, and announces the truncated session so other
// windows and remote viewers refresh.
func (s *ChatService) Rewind(sessionID, userMessageID string, restoreFiles bool) (*CanvasRewindResult, error) {
	sid := strings.TrimSpace(sessionID)
	out, err := canvasapi.RewindChat(sid, userMessageID, restoreFiles)
	// A partial restore still put files back on disk, even though the rewind itself then failed.
	if restoreFiles || len(out.RestoredPaths) > 0 {
		s.emit.Emit(HomeEventChanged, HomeChangedEvent{Namespaces: []string{"*"}})
	}
	if err != nil {
		return nil, err
	}
	// Announce the truncated session so other windows and remote viewers refresh, like Fork does.
	if _, aerr := s.announceSession(&out.Session, nil); aerr != nil {
		return nil, aerr
	}
	// The rewind held the session's turn slot, so a message queued behind the rewound turn may still be waiting.
	s.drainQueuedAfterChange(sid)
	return &CanvasRewindResult{
		Session:         out.Session,
		Body:            out.Body,
		AttachmentsJSON: out.AttachmentsJSON,
		RestoredPaths:   nonNilSlice(out.RestoredPaths),
	}, nil
}

// Fork copies the transcript up to and including the reply after messageID into a new session. The fork replays the
// copied transcript on its first turn.
func (s *ChatService) Fork(sessionID, messageID string) (*CanvasACPSession, error) {
	return s.announceSession(derefResult(canvasapi.ForkChat(sessionID, messageID)))
}

// SetProvider switches a session to another provider or model and asks its next turn to replay the transcript. The
// switch changes a session other windows already show, so it is announced like a fork, and a message queued behind the
// switch is drained.
func (s *ChatService) SetProvider(sessionID, provider, model string) (*CanvasACPSession, error) {
	sid := strings.TrimSpace(sessionID)
	sess, err := s.announceSession(derefResult(canvasapi.SetChatProvider(sid, provider, model)))
	if err != nil {
		return nil, err
	}
	s.drainQueuedAfterChange(sid)
	return sess, nil
}

// parseTurnPaths reads the optional path selection of an undo. An empty body or "[]" selects every path the turn
// changed, which canvasapi reads as nil.
func parseTurnPaths(pathsJSON string) ([]string, error) {
	trimmed := strings.TrimSpace(pathsJSON)
	if trimmed == "" {
		return nil, nil
	}
	var paths []string
	if err := json.Unmarshal([]byte(trimmed), &paths); err != nil {
		return nil, fmt.Errorf("fabrik: invalid paths json: %w", err)
	}
	if len(paths) == 0 {
		return nil, nil
	}
	return paths, nil
}
