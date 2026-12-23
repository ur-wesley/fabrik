package main

import (
	"context"
	"errors"
	"log"
	"os"
	"os/exec"
	"strings"

	"github.com/ur-wesley/fabrik/cli/canvasapi"
	"github.com/ur-wesley/fabrik/gui/internal/proc"
	"github.com/ur-wesley/fabrik/gui/internal/t3engine"
)

// ensureSessionBoardRepo resolves a board to the repo path of its project. An
// unknown or project-less board yields "".
func (s *ChatService) ensureSessionBoardRepo(boardID string) string {
	bid := strings.TrimSpace(boardID)
	if bid == "" {
		return ""
	}
	board, err := canvasapi.GetBoard(bid)
	if err != nil || strings.TrimSpace(board.ProjectID) == "" {
		return ""
	}
	proj, err := canvasapi.GetProject(board.ProjectID)
	if err != nil || proj.RepoPath == nil {
		return ""
	}
	return strings.TrimSpace(*proj.RepoPath)
}

func (s *ChatService) requestCtx(ctx context.Context) context.Context {
	if ctx != nil {
		return ctx
	}
	return s.bgCtx()
}

func (s *ChatService) t3SessionContext(b *t3engine.Backend, sessionID string) (boardID, repoPath, title string) {
	sid := strings.TrimSpace(sessionID)
	if b == nil || sid == "" {
		return "", "", ""
	}
	if store := b.MetaStore(); store != nil {
		if meta, err := store.Get(sid); err == nil {
			boardID = strings.TrimSpace(meta.BoardID)
			repoPath = strings.TrimSpace(meta.RepoPath)
		}
	}
	if sess, err := b.GetSession(s.bgCtx(), sid); err == nil && sess != nil {
		if boardID == "" {
			boardID = strings.TrimSpace(sess.BoardID)
		}
		title = strings.TrimSpace(sess.Title)
		if repoPath == "" {
			repoPath = strings.TrimSpace(sess.WorktreePath)
		}
	}
	if repoPath == "" && boardID != "" {
		repoPath = s.ensureSessionBoardRepo(boardID)
	}
	return boardID, repoPath, title
}

// announceT3Session emits canvas-chat-session-created for a t3 session that
// the backend did not announce itself (fork, provider switch).
func (s *ChatService) announceT3Session(b *t3engine.Backend, sess *CanvasACPSession) {
	if s == nil || s.emit == nil || sess == nil {
		return
	}
	repoPath := ""
	if b != nil {
		if store := b.MetaStore(); store != nil {
			if meta, err := store.Get(sess.ID); err == nil {
				repoPath = strings.TrimSpace(meta.RepoPath)
			}
		}
	}
	if repoPath == "" && strings.TrimSpace(sess.BoardID) != "" {
		repoPath = s.ensureSessionBoardRepo(sess.BoardID)
	}
	s.emit.Emit(CanvasEventChatSessionCreated, CanvasChatSessionCreatedEvent{
		SessionID: sess.ID,
		BoardID:   sess.BoardID,
		RepoPath:  repoPath,
		Title:     sess.Title,
		Provider:  sess.Provider,
	})
}

// t3ShipCapabilities reports repo/worktree/gh/dirty/branch state for a t3
// thread so the ship menu works for t3 sessions too.
func (s *ChatService) t3ShipCapabilities(b *t3engine.Backend, boardID, sessionID string) (*canvasapi.ShipCapabilities, error) {
	sid := strings.TrimSpace(sessionID)
	if sid == "" {
		return nil, errors.New("fabrik: session id is required")
	}
	caps := &canvasapi.ShipCapabilities{}
	repo := strings.TrimSpace(s.ensureSessionBoardRepo(boardID))
	if repo != "" {
		caps.HasRepo = true
	}
	if _, err := exec.LookPath("gh"); err == nil {
		caps.GhAvailable = true
	}
	sess, err := b.GetSession(s.bgCtx(), sid)
	if err != nil {
		return nil, err
	}
	if sess != nil {
		if wt := strings.TrimSpace(sess.WorktreePath); wt != "" {
			if info, serr := os.Stat(wt); serr == nil && info.IsDir() {
				caps.HasWorktree = true
				caps.Branch = strings.TrimSpace(sess.WorktreeBranch)
			}
		}
	}
	if caps.HasWorktree {
		if st, serr := b.GetWorktreeStatus(s.bgCtx(), sid); serr == nil && st != nil {
			caps.Branch = st.Branch
			caps.BaseBranch = st.BaseBranch
			caps.AheadCount = st.AheadCount
			caps.Dirty = st.Dirty
		}
		return caps, nil
	}
	if repo != "" {
		caps.Branch = gitOutput(repo, "branch", "--show-current")
		if status := gitOutput(repo, "status", "--porcelain"); status != "" {
			caps.Dirty = gitDirtyIgnoringFabrik(status)
		}
	}
	return caps, nil
}

func gitOutput(dir string, args ...string) string {
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	proc.HideWindow(cmd)
	out, err := cmd.Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

func gitDirtyIgnoringFabrik(status string) bool {
	for _, line := range strings.Split(status, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		if len(line) > 2 && line[:2] == "??" {
			path := strings.Trim(strings.TrimSpace(line[2:]), `"`)
			if path == ".fabrik" || strings.HasPrefix(path, ".fabrik/") {
				continue
			}
		}
		return true
	}
	return false
}

// t3QueueEvent reads a t3 thread's queue into a canvas-chat-queue payload.
func (s *ChatService) t3QueueEvent(b *t3engine.Backend, sessionID string) (CanvasChatQueueEvent, error) {
	items, err := b.ListQueue(s.bgCtx(), sessionID)
	if err != nil {
		return CanvasChatQueueEvent{}, err
	}
	return CanvasChatQueueEvent{
		SessionID: sessionID,
		Items:     nonNilSlice(items),
		CanSteer:  true,
	}, nil
}

// emitT3Queue publishes a t3 thread's full queue after a change.
func (s *ChatService) emitT3Queue(b *t3engine.Backend, sessionID string) {
	if s == nil || s.emit == nil || b == nil {
		return
	}
	ev, err := s.t3QueueEvent(b, sessionID)
	if err != nil {
		log.Printf("debug: chat: t3 queue event for session %s skipped: %v", sessionID, err)
		return
	}
	s.emit.Emit(CanvasEventChatQueue, ev)
}
