//go:build !headless

package main

import (
	"context"
	"errors"
	"testing"

	"github.com/ur-wesley/fabrik/gui/internal/remoteserver"
)

// TestChatSendAndEnqueueDelegateToT3 verifies Send, SendStreamWithAttachments,
// and Enqueue work cleanly under both local and remote contexts via the T3
// backend and fail explicitly when T3 is not configured.
func TestChatSendAndEnqueueDelegateToT3(t *testing.T) {
	useTempCanvasDir(t)
	rec := &chatQueueRecorder{}
	app := NewApp(rec.emitter())
	attachTestT3App(t, app)
	p, err := app.Canvas.CreateProject("GitCeiling", "")
	if err != nil {
		t.Fatalf("CreateProject: %v", err)
	}
	b, err := app.Canvas.CreateBoard(p.ID, "b")
	if err != nil {
		t.Fatalf("CreateBoard: %v", err)
	}
	sess, err := app.Chat.Start(b.ID, "opencode", "fake-default", "{}")
	if err != nil {
		t.Fatalf("Chat.Start: %v", err)
	}

	cases := []struct {
		name string
		ctx  context.Context
	}{
		{"local desktop", context.Background()},
		{"remote with git_write", remoteserver.WithRemoteGitWrite(context.Background(), true)},
		{"remote without git_write", remoteserver.WithRemoteGitWrite(context.Background(), false)},
	}

	for _, tc := range cases {
		t.Run(tc.name+"/Send", func(t *testing.T) {
			out, err := app.Chat.Send(tc.ctx, sess.ID, "ping")
			if err != nil {
				t.Fatalf("Send: %v", err)
			}
			if out == nil || len(out.Replies) == 0 {
				t.Fatalf("Send result = %+v, want replies", out)
			}
		})
		t.Run(tc.name+"/SendStreamWithAttachments", func(t *testing.T) {
			before := rec.doneCount()
			if _, err := app.Chat.SendStreamWithAttachments(tc.ctx, sess.ID, "ping", ""); err != nil {
				t.Fatalf("SendStreamWithAttachments: %v", err)
			}
			if rec.doneCount() <= before {
				t.Fatal("SendStreamWithAttachments must emit done")
			}
		})
		t.Run(tc.name+"/Enqueue", func(t *testing.T) {
			item, err := app.Chat.Enqueue(tc.ctx, sess.ID, "queued", "")
			if err != nil {
				t.Fatalf("Enqueue: %v", err)
			}
			if item == nil || item.ID == "" {
				t.Fatalf("Enqueue item = %+v", item)
			}
		})
	}

	unconfigured := &ChatService{}
	if _, err := unconfigured.Send(context.Background(), sess.ID, "ping"); !errors.Is(err, errT3EngineNotConfigured) {
		t.Fatalf("unconfigured Send err = %v, want %v", err, errT3EngineNotConfigured)
	}
}
