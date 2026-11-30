package scheduler

import (
	"context"
	"errors"
	"strings"
	"sync"
	"time"
)

const (
	SandboxEventExec = "canvas-workflow-sandbox-exec"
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

// SandboxExecResult is returned from the frontend via CanvasCompleteSandboxStep.
type SandboxExecResult struct {
	Files    map[string]string `json:"files,omitempty"`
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

// Emit is the outbound hook (Wails events).
func (b *SandboxBridge) Emit(event string, data any) {
	if b != nil && b.emit != nil {
		b.emit(event, data)
	}
}

// Complete fulfills a pending sandbox step (frontend callback).
func (b *SandboxBridge) Complete(result SandboxExecResult) error {
	if b == nil {
		return errors.New("fabrik: sandbox bridge not configured")
	}
	b.mu.Lock()
	w, ok := b.waiters[result.StepID]
	if ok {
		delete(b.waiters, result.StepID)
	}
	b.mu.Unlock()
	if !ok {
		return errors.New("fabrik: unknown sandbox step")
	}
	w.ch <- result
	return nil
}

// Run executes one sandbox node, waiting for UI completion or ctx cancel.
func (b *SandboxBridge) Run(ctx context.Context, req SandboxExecRequest) (SandboxExecResult, error) {
	if b == nil || b.emit == nil {
		return SandboxExecResult{}, errors.New(SandboxErrGUIRequired)
	}
	w := &sandboxWait{ch: make(chan SandboxExecResult, 1)}
	b.mu.Lock()
	b.waiters[req.StepID] = w
	b.mu.Unlock()
	b.Emit(SandboxEventExec, req)
	select {
	case <-ctx.Done():
		b.mu.Lock()
		delete(b.waiters, req.StepID)
		b.mu.Unlock()
		return SandboxExecResult{}, ctx.Err()
	case res := <-w.ch:
		if strings.TrimSpace(res.Error) != "" {
			return res, errors.New(res.Error)
		}
		return res, nil
	case <-time.After(30 * time.Minute):
		b.mu.Lock()
		delete(b.waiters, req.StepID)
		b.mu.Unlock()
		return SandboxExecResult{}, errors.New("fabrik: sandbox step timed out")
	}
}
