package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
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
	DroppedTurns    int              `json:"dropped_turns"`
}

// CanvasRewindPreview is a dry-run of a rewind: how many user turns would be
// cut, whether a checkpoint exists, which files a restore would touch, and the
// checkpoint repository root.
type CanvasRewindPreview struct {
	HasCheckpoint bool                `json:"has_checkpoint"`
	DroppedTurns  int                 `json:"dropped_turns"`
	Files         []CanvasChangedFile `json:"files"`
	RepoRoot      string              `json:"repo_root"`
}

// TurnChanges returns one finished turn's changed files and diff, from its checkpoint. A turn without a checkpoint
// reports Available false rather than an error, so the diff panel can say so.
func (s *ChatService) TurnChanges(sessionID, userMessageID string) (*CanvasTurnChanges, error) {
	b, err := s.requireT3()
	if err != nil {
		return nil, err
	}
	out, err := b.TurnChanges(s.bgCtx(), sessionID, userMessageID)
	if err != nil {
		return nil, err
	}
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
	}, nil
}

// UndoTurn rewinds the turn's checkpoint in t3code when pathsJSON is empty or
// "[]". Per-file partial undo is rejected explicitly because t3code
// checkpoints are turn-atomic.
func (s *ChatService) UndoTurn(sessionID, userMessageID, pathsJSON string) ([]string, error) {
	b, err := s.requireT3()
	if err != nil {
		return nil, err
	}
	sid := strings.TrimSpace(sessionID)
	paths, err := parseTurnPaths(pathsJSON)
	if err != nil {
		return nil, err
	}
	if len(paths) > 0 {
		return nil, errors.New("fabrik: per-file partial undo is not supported by t3code checkpoints; rewind the turn instead")
	}
	if err := b.Rewind(s.bgCtx(), sid, userMessageID, true); err != nil {
		return nil, err
	}
	boardID := ""
	if sess, gerr := b.GetSession(s.bgCtx(), sid); gerr == nil && sess != nil {
		boardID = sess.BoardID
	}
	if s.emit != nil {
		s.emit.Emit(HomeEventChanged, HomeChangedEvent{Namespaces: []string{"*"}})
		s.emit.Emit(CanvasEventChatHistoryChanged, CanvasChatHistoryChangedEvent{
			SessionID: sid,
			BoardID:   boardID,
			Reason:    "rewind",
		})
	}
	return []string{}, nil
}

// RewindPreview dry-runs a rewind: it validates the session and user message,
// counts the user turns from userMessageID onward, and aggregates the net
// files a restore would touch. The files list is never nil, so the review
// dialog can range over it without a nil check.
func (s *ChatService) RewindPreview(sessionID, userMessageID string) (*CanvasRewindPreview, error) {
	b, err := s.requireT3()
	if err != nil {
		return nil, err
	}
	out, err := b.RewindPreview(s.bgCtx(), sessionID, userMessageID)
	if err != nil {
		return nil, err
	}
	files := make([]CanvasChangedFile, 0, len(out.Files))
	for _, f := range out.Files {
		files = append(files, CanvasChangedFile{Path: f.Path, Status: f.Status, Adds: f.Adds, Dels: f.Dels})
	}
	return &CanvasRewindPreview{
		HasCheckpoint: out.HasCheckpoint,
		DroppedTurns:  out.DroppedTurns,
		Files:         files,
		RepoRoot:      out.RepoRoot,
	}, nil
}

// RestoreFilesFrom restores files via t3code checkpoint rollback for userMessageID
// and tells every window that files changed.
func (s *ChatService) RestoreFilesFrom(sessionID, userMessageID string) ([]string, error) {
	b, err := s.requireT3()
	if err != nil {
		return nil, err
	}
	sid := strings.TrimSpace(sessionID)
	if err := b.Rewind(s.bgCtx(), sid, userMessageID, true); err != nil {
		return nil, err
	}
	if s.emit != nil {
		s.emit.Emit(HomeEventChanged, HomeChangedEvent{Namespaces: []string{"*"}})
	}
	return []string{}, nil
}

// Rewind removes userMessageID and everything after it, and restores that turn's before snapshot over the paths the
// rewound turns changed when restoreFiles is set.
func (s *ChatService) Rewind(sessionID, userMessageID string, restoreFiles bool) (*CanvasRewindResult, error) {
	b, err := s.requireT3()
	if err != nil {
		return nil, err
	}
	sid := strings.TrimSpace(sessionID)
	if err := b.Rewind(s.bgCtx(), sid, userMessageID, restoreFiles); err != nil {
		return nil, err
	}
	var sess CanvasACPSession
	if got, gerr := b.GetSession(s.bgCtx(), sid); gerr == nil && got != nil {
		sess = *got
	}
	if restoreFiles && s.emit != nil {
		s.emit.Emit(HomeEventChanged, HomeChangedEvent{Namespaces: []string{"*"}})
	}
	if s.emit != nil {
		s.emit.Emit(CanvasEventChatHistoryChanged, CanvasChatHistoryChangedEvent{
			SessionID: sid,
			BoardID:   sess.BoardID,
			Reason:    "rewind",
		})
	}
	return &CanvasRewindResult{
		Session:       sess,
		RestoredPaths: []string{},
	}, nil
}

// Fork copies the transcript up to and including the reply after messageID into a new session.
func (s *ChatService) Fork(sessionID, messageID string) (*CanvasACPSession, error) {
	b, err := s.requireT3()
	if err != nil {
		return nil, err
	}
	sess, err := b.Fork(s.bgCtx(), sessionID, messageID)
	if err != nil {
		return nil, err
	}
	s.announceT3Session(b, sess)
	return sess, nil
}

// SetProvider switches a session to another provider or model.
func (s *ChatService) SetProvider(sessionID, provider, model string) (*CanvasACPSession, error) {
	b, err := s.requireT3()
	if err != nil {
		return nil, err
	}
	sid := strings.TrimSpace(sessionID)
	sess, err := b.SetModel(s.bgCtx(), sid, provider, model)
	if err != nil {
		return nil, err
	}
	s.announceT3Session(b, sess)
	return sess, nil
}

// parseTurnPaths reads the optional path selection of an undo. An empty body or "[]" selects every path the turn
// changed, which t3code treats as a full turn rewind.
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
