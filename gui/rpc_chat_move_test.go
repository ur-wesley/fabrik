//go:build !headless

package main

import (
	"path/filepath"
	"testing"
)

// TestChatMoveSessionToProjectMovesHomeSession moves a Home chat session into
// a project repo through the RPC method and verifies the updated result.
func TestChatMoveSessionToProjectMovesHomeSession(t *testing.T) {
	useTempCanvasDir(t)
	rec := &chatQueueRecorder{}
	app := NewApp(rec.emitter())
	waitQueueDrainsOnCleanup(t, app)

	homeProj, err := app.Canvas.CreateProject("Home chats", "")
	if err != nil {
		t.Fatalf("CreateProject home: %v", err)
	}
	homeBoard, err := app.Canvas.CreateBoard(homeProj.ID, "Main")
	if err != nil {
		t.Fatalf("CreateBoard home: %v", err)
	}
	sess, err := app.Chat.Start(homeBoard.ID, "opencode", "fake-default", "[]")
	if err != nil {
		t.Fatalf("Chat.Start home: %v", err)
	}

	repo := t.TempDir()
	res, err := app.Chat.MoveSessionToProject(sess.ID, repo, true)
	if err != nil {
		t.Fatalf("MoveSessionToProject: %v", err)
	}
	if !res.OK {
		t.Fatalf("MoveSessionToProject result ok = false: %+v", res)
	}
	if res.Deferred {
		t.Fatalf("MoveSessionToProject result = %+v, want an immediate move", res)
	}
	if res.RepoPath != repo {
		t.Fatalf("MoveSessionToProject repo_path = %q, want %q", res.RepoPath, repo)
	}
	if res.ProjectTitle != filepath.Base(repo) {
		t.Fatalf("MoveSessionToProject project_title = %q, want %q", res.ProjectTitle, filepath.Base(repo))
	}
	if res.ProjectID == "" || res.BoardID == "" {
		t.Fatalf("MoveSessionToProject ids = project:%q board:%q, want both non-empty", res.ProjectID, res.BoardID)
	}
	if res.Session.ID != sess.ID {
		t.Fatalf("MoveSessionToProject session id = %q, want %q", res.Session.ID, sess.ID)
	}
	if res.Session.BoardID != res.BoardID || res.Session.BoardID == homeBoard.ID {
		t.Fatalf("MoveSessionToProject session board = %q, want target board %q (not home %q)",
			res.Session.BoardID, res.BoardID, homeBoard.ID)
	}
	if !res.Session.ReplayPending {
		t.Fatalf("MoveSessionToProject ReplayPending = false, want true")
	}
	if res.Session.ProviderSessionID != "" {
		t.Fatalf("MoveSessionToProject ProviderSessionID = %q, want empty", res.Session.ProviderSessionID)
	}

	stored, err := app.Chat.GetSession(sess.ID)
	if err != nil {
		t.Fatalf("Chat.GetSession: %v", err)
	}
	if stored == nil || stored.BoardID != res.BoardID || !stored.ReplayPending {
		t.Fatalf("stored session = %+v, want board %q with ReplayPending true", stored, res.BoardID)
	}
	proj, err := app.Canvas.GetProject(res.ProjectID)
	if err != nil {
		t.Fatalf("Canvas.GetProject(%q): %v", res.ProjectID, err)
	}
	if proj == nil || proj.RepoPath == nil || *proj.RepoPath != repo {
		t.Fatalf("target project = %+v, want repo_path %q", proj, repo)
	}
}
