package scheduler

import (
	"context"
	"errors"
	"strings"
	"sync"
	"time"
)

const (
	SandboxEventExec      = "canvas-workflow-sandbox-exec"
	SandboxErrGUIRequired = "fabrik: sandbox.unkernel requires Fabrik GUI (WebView2 JSPI); " +
		"use fallback: host or run from gui"
)

// SandboxExecRequest is sent to the WebView2 frontend.
type SandboxExecRequest struct {
	Config     map[string]any    `json:"config"`
	Files      map[string]string `json:"files,omitempty"`
	RunID      string            `json:"run_id"`
	StepID     string            `json:"step_id"`
	NodeID     string            `json:"node_id"`
	RepoPath   string            `json:"repo_path"`
	MountPaths []string          `json:"mount_paths,omitempty"`
}

// SandboxExecResult is returned from the frontend via CanvasCompleteSandboxStep. RunID and StepID together
// identify the waiting step, because step ids are only unique within one run.
type SandboxExecResult struct {
	Files    map[string]string `json:"files,omitempty"`
	RunID    string            `json:"run_id"`
	StepID   string            `json:"step_id"`
	Stdout   string            `json:"stdout"`
	Stderr   string            `json:"stderr"`
	Error    string            `json:"error,omitempty"`
	ExitCode int               `json:"exit_code"`
}

type sandboxWait struct {
	ch chan SandboxExecResult
}

// SandboxBridge coordinates sandbox steps between Go and the Wails UI.
type SandboxBridge struct {
	waiters map[string]*sandboxWait
	emit    func(event string, data any)
	mu      sync.Mutex
}

func NewSandboxBridge(emit func(event string, data any)) *SandboxBridge {
	return &SandboxBridge{waiters: map[string]*sandboxWait{}, emit: emit}
}

// sandboxKey is the waiter key for one step of one run.
func sandboxKey(runID, stepID string) string {
	return runID + "\x00" + stepID
}

// Emit is the outbound hook (Wails events).
func (b *SandboxBridge) Emit(event string, data any) {
	if b != nil && b.emit != nil {
		b.emit(event, data)
	}
}

// Complete fulfills the pending sandbox step of (RunID, StepID). The lookup and removal happen under one lock
// hold, so a step completes at most once.
func (b *SandboxBridge) Complete(result SandboxExecResult) error {
	if b == nil {
		return errors.New("fabrik: sandbox bridge not configured")
	}
	key := sandboxKey(result.RunID, result.StepID)
	b.mu.Lock()
	w, ok := b.waiters[key]
	if ok {
		delete(b.waiters, key)
	}
	b.mu.Unlock()
	if !ok {
		return errors.New("fabrik: unknown sandbox step")
	}
	w.ch <- result
	return nil
}

// Run executes one sandbox node, waiting for UI completion or ctx cancel. Only the caller's own (run, step)
// waiter is ever removed.
func (b *SandboxBridge) Run(ctx context.Context, req SandboxExecRequest) (SandboxExecResult, error) {
	if b == nil || b.emit == nil {
		return SandboxExecResult{}, errors.New(SandboxErrGUIRequired)
	}
	key := sandboxKey(req.RunID, req.StepID)
	w := &sandboxWait{ch: make(chan SandboxExecResult, 1)}
	b.mu.Lock()
	if _, busy := b.waiters[key]; busy {
		b.mu.Unlock()
		return SandboxExecResult{}, errors.New("fabrik: sandbox step already pending")
	}
	b.waiters[key] = w
	b.mu.Unlock()
	b.Emit(SandboxEventExec, req)
	select {
	case <-ctx.Done():
		b.release(key, w)
		return SandboxExecResult{}, ctx.Err()
	case res := <-w.ch:
		if strings.TrimSpace(res.Error) != "" {
			return res, errors.New(res.Error)
		}
		return res, nil
	case <-time.After(30 * time.Minute):
		b.release(key, w)
		return SandboxExecResult{}, errors.New("fabrik: sandbox step timed out")
	}
}

// release removes the waiter under key only if it is still w.
func (b *SandboxBridge) release(key string, w *sandboxWait) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.waiters[key] == w {
		delete(b.waiters, key)
	}
}
