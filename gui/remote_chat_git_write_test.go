//go:build !headless

package main

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/ur-wesley/fabrik/cli/canvasapi"
	"github.com/ur-wesley/fabrik/gui/internal/remoteserver"
)

// TestChatSendVariantsCarryRemoteGitWriteCeiling proves the per-request ceiling
// flows from the trusted remote context into every send/stream variant. A local
// call keeps Git write ability; a remote call without CapGitWrite still runs
// ordinary chat but hands canvasapi a false Git-write ceiling.
func TestChatSendVariantsCarryRemoteGitWriteCeiling(t *testing.T) {
	useTempCanvasDir(t)
	rec := &chatQueueRecorder{}
	app := NewApp(rec.emitter())
	waitQueueDrainsOnCleanup(t, app)
	p, err := app.Canvas.CreateProject("GitCeiling", "")
	if err != nil {
		t.Fatalf("CreateProject: %v", err)
	}
	b, err := app.Canvas.CreateBoard(p.ID, "b")
	if err != nil {
		t.Fatalf("CreateBoard: %v", err)
	}
	sess, err := app.Chat.Start(b.ID, "opencode", "fake-default", "[]")
	if err != nil {
		t.Fatalf("Chat.Start: %v", err)
	}

	orig := streamChatWithGitAccess
	t.Cleanup(func() { streamChatWithGitAccess = orig })

	var mu sync.Mutex
	var ceilings []bool
	streamChatWithGitAccess = func(
		_, _, _ string, _ func(canvasapi.PatchEvent, int, string), gitWrite bool,
	) (canvasapi.ChatSendOut, error) {
		mu.Lock()
		ceilings = append(ceilings, gitWrite)
		mu.Unlock()
		return canvasapi.ChatSendOut{}, nil
	}

	takeCeilings := func() []bool {
		mu.Lock()
		defer mu.Unlock()
		out := append([]bool(nil), ceilings...)
		ceilings = nil
		return out
	}

	cases := []struct {
		name string
		ctx  context.Context
		want bool
	}{
		{"local desktop", context.Background(), true},
		{"remote with git_write", remoteserver.WithRemoteGitWrite(context.Background(), true), true},
		{"remote without git_write", remoteserver.WithRemoteGitWrite(context.Background(), false), false},
	}

	for _, tc := range cases {
		t.Run(tc.name+"/Send", func(t *testing.T) {
			if _, err := app.Chat.Send(tc.ctx, sess.ID, "ping"); err != nil {
				t.Fatalf("Send: %v", err)
			}
			if got := takeCeilings(); len(got) != 1 || got[0] != tc.want {
				t.Fatalf("Send ceiling = %v, want [%v]", got, tc.want)
			}
		})
		t.Run(tc.name+"/SendStreamWithAttachments", func(t *testing.T) {
			before := rec.doneCount()
			if _, err := app.Chat.SendStreamWithAttachments(tc.ctx, sess.ID, "ping", ""); err != nil {
				t.Fatalf("SendStreamWithAttachments: %v", err)
			}
			if got := takeCeilings(); len(got) != 1 || got[0] != tc.want {
				t.Fatalf("stream ceiling = %v, want [%v]", got, tc.want)
			}
			// Denying Git writes must never deny ordinary chat: the turn still
			// completes and reports done.
			if rec.doneCount() <= before {
				t.Fatal("ordinary chat must still complete when Git writes are denied")
			}
		})
	}
}

// TestEnqueueCarriesRemoteGitWriteCeiling proves a queued message keeps the
// ceiling of the request that enqueued it, so a remote device without CapGitWrite
// cannot enqueue a message that later commits on its behalf even when a local
// drain starts it.
func TestEnqueueCarriesRemoteGitWriteCeiling(t *testing.T) {
	useTempCanvasDir(t)
	rec := &chatQueueRecorder{}
	app := NewApp(rec.emitter())
	waitQueueDrainsOnCleanup(t, app)
	p, err := app.Canvas.CreateProject("GitCeilingQueue", "")
	if err != nil {
		t.Fatalf("CreateProject: %v", err)
	}
	b, err := app.Canvas.CreateBoard(p.ID, "b")
	if err != nil {
		t.Fatalf("CreateBoard: %v", err)
	}
	sess, err := app.Chat.Start(b.ID, "opencode", "fake-default", "[]")
	if err != nil {
		t.Fatalf("Chat.Start: %v", err)
	}

	orig := streamChatWithGitAccess
	t.Cleanup(func() { streamChatWithGitAccess = orig })

	ceilings := make(chan bool, 1)
	streamChatWithGitAccess = func(
		_, _, _ string, _ func(canvasapi.PatchEvent, int, string), gitWrite bool,
	) (canvasapi.ChatSendOut, error) {
		select {
		case ceilings <- gitWrite:
		default:
		}
		return canvasapi.ChatSendOut{}, nil
	}

	ctx := remoteserver.WithRemoteGitWrite(context.Background(), false)
	if _, err := app.Chat.Enqueue(ctx, sess.ID, "queued", ""); err != nil {
		t.Fatalf("Enqueue: %v", err)
	}
	select {
	case gitWrite := <-ceilings:
		if gitWrite {
			t.Fatal("queued drain inherited Git write access from a device without CapGitWrite")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the queue drain never started the queued message")
	}
}
