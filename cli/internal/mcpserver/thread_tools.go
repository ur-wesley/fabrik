package mcpserver

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/ur-wesley/fabrik/cli/internal/hostipc"
)

// callHostThread dispatches one action to the live Fabrik host over hostipc,
// authenticating with FABRIK_HOST_TOKEN. It fails closed with an explicit,
// actionable error when the host is offline or the token is missing — it never
// fakes success or spawns an uncoordinated second scheduler.
func callHostThread(ctx context.Context, endpoint string, payload map[string]any) (map[string]any, error) {
	token := strings.TrimSpace(os.Getenv("FABRIK_HOST_TOKEN"))
	if token == "" {
		return nil, hostOfflineError("FABRIK_HOST_TOKEN is not set")
	}
	c, err := hostipc.LoadClient("")
	if err != nil {
		return nil, hostOfflineError("no host.json: " + err.Error())
	}
	probe, cancel := context.WithTimeout(ctx, 250*time.Millisecond)
	defer cancel()
	if !c.Available(probe) {
		return nil, hostOfflineError("host health probe failed")
	}
	if payload == nil {
		payload = map[string]any{}
	}
	if _, ok := payload["board_id"]; !ok {
		if bid := strings.TrimSpace(os.Getenv("FABRIK_BOARD_ID")); bid != "" {
			payload["board_id"] = bid
		}
	}
	if _, ok := payload["session_id"]; !ok {
		if sid := strings.TrimSpace(os.Getenv("FABRIK_SESSION_ID")); sid != "" {
			payload["session_id"] = sid
		}
	}
	if _, ok := payload["turn_id"]; !ok {
		if tid := strings.TrimSpace(os.Getenv("FABRIK_TURN_ID")); tid != "" {
			payload["turn_id"] = tid
		}
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}
	call, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	respRaw, status, err := c.WithToken(token).Post(call, endpoint, raw)
	if err != nil {
		return nil, hostOfflineError(err.Error())
	}
	var decoded map[string]any
	if err := json.Unmarshal(respRaw, &decoded); err != nil {
		return nil, fmt.Errorf("fabrik: host returned non-JSON (status %d)", status)
	}
	if ok, _ := decoded["ok"].(bool); !ok || status < 200 || status >= 300 {
		msg := "unknown host error"
		if e, _ := decoded["error"].(string); strings.TrimSpace(e) != "" {
			msg = e
		}
		return nil, fmt.Errorf("fabrik: host dispatch failed: %s", msg)
	}
	return decoded, nil
}

type threadDelegateIn struct {
	Agent     string `json:"agent,omitempty"`
	Prompt    string `json:"prompt,omitempty"`
	Provider  string `json:"provider,omitempty"`
	Model     string `json:"model,omitempty"`
	Isolation string `json:"isolation,omitempty"`
	Title     string `json:"title,omitempty"`
}

// ThreadDelegate spawns an async child subagent thread on the live host.
func ThreadDelegate(ctx context.Context, in threadDelegateIn) (any, error) {
	prompt := strings.TrimSpace(in.Prompt)
	if prompt == "" {
		prompt = strings.TrimSpace(in.Title)
	}
	if prompt == "" {
		return nil, fmt.Errorf("fabrik: thread_delegate needs prompt")
	}
	return callHostThread(ctx, "/v1/delegate", map[string]any{
		"action": "thread.delegate", "agent": in.Agent, "prompt": prompt,
		"provider": in.Provider, "model": in.Model, "isolation": in.Isolation,
	})
}

func handleThreadDelegate(ctx context.Context,
	_ *mcp.CallToolRequest, in threadDelegateIn) (*mcp.CallToolResult, any, error) {
	out, err := ThreadDelegate(ctx, in)
	if err != nil {
		return nil, nil, err
	}
	return nil, out, nil
}

type threadStatusIn struct {
	TaskID          string `json:"task_id,omitempty"`
	ParentSessionID string `json:"parent_session_id,omitempty"`
}

// ThreadStatus reports one delegated task or lists a parent's tasks.
func ThreadStatus(ctx context.Context, in threadStatusIn) (any, error) {
	return callHostThread(ctx, "/v1/delegate", map[string]any{
		"action": "thread.status", "task_id": in.TaskID,
		"parent_session_id": in.ParentSessionID,
	})
}

func handleThreadStatus(ctx context.Context,
	_ *mcp.CallToolRequest, in threadStatusIn) (*mcp.CallToolResult, any, error) {
	out, err := ThreadStatus(ctx, in)
	if err != nil {
		return nil, nil, err
	}
	return nil, out, nil
}

type threadCancelIn struct {
	TaskID string `json:"task_id"`
}

// ThreadCancel cancels a delegated task on the live host.
func ThreadCancel(ctx context.Context, in threadCancelIn) (any, error) {
	if strings.TrimSpace(in.TaskID) == "" {
		return nil, fmt.Errorf("fabrik: thread_cancel needs task_id")
	}
	return callHostThread(ctx, "/v1/delegate", map[string]any{
		"action": "thread.cancel", "task_id": in.TaskID,
	})
}

func handleThreadCancel(ctx context.Context,
	_ *mcp.CallToolRequest, in threadCancelIn) (*mcp.CallToolResult, any, error) {
	out, err := ThreadCancel(ctx, in)
	if err != nil {
		return nil, nil, err
	}
	return nil, out, nil
}

type threadReadIn struct {
	TaskID string `json:"task_id"`
	Limit  int    `json:"limit,omitempty"`
}

// ThreadRead reads a delegated task's transcript on the live host.
func ThreadRead(ctx context.Context, in threadReadIn) (any, error) {
	if strings.TrimSpace(in.TaskID) == "" {
		return nil, fmt.Errorf("fabrik: thread_read needs task_id")
	}
	return callHostThread(ctx, "/v1/delegate", map[string]any{
		"action": "thread.read", "task_id": in.TaskID, "limit": in.Limit,
	})
}

func handleThreadRead(ctx context.Context,
	_ *mcp.CallToolRequest, in threadReadIn) (*mcp.CallToolResult, any, error) {
	out, err := ThreadRead(ctx, in)
	if err != nil {
		return nil, nil, err
	}
	return nil, out, nil
}

type threadWorktreeIn struct {
	Action     string `json:"action"`
	BranchSlug string `json:"branch_slug,omitempty"`
	Force      bool   `json:"force,omitempty"`
}

// ThreadWorktree manages the calling thread's isolated git worktree on the host.
func ThreadWorktree(ctx context.Context, in threadWorktreeIn) (any, error) {
	action := strings.ToLower(strings.TrimSpace(in.Action))
	switch action {
	case "create", "status", "remove":
	default:
		return nil, fmt.Errorf("fabrik: invalid thread_worktree action %q (want create|status|remove)", in.Action)
	}
	return callHostThread(ctx, "/v1/worktree", map[string]any{
		"action": "worktree." + action, "branch_slug": in.BranchSlug, "force": in.Force,
	})
}

func handleThreadWorktree(ctx context.Context,
	_ *mcp.CallToolRequest, in threadWorktreeIn) (*mcp.CallToolResult, any, error) {
	out, err := ThreadWorktree(ctx, in)
	if err != nil {
		return nil, nil, err
	}
	return nil, out, nil
}

type gitShipIn struct {
	Action      string `json:"action"`
	Message     string `json:"message,omitempty"`
	StageAll    bool   `json:"stage_all,omitempty"`
	SetUpstream bool   `json:"set_upstream,omitempty"`
	Title       string `json:"title,omitempty"`
	Body        string `json:"body,omitempty"`
	Base        string `json:"base,omitempty"`
	Draft       bool   `json:"draft,omitempty"`
	RemoveAfter bool   `json:"remove_after,omitempty"`
}

// GitShip runs ship-from-chat actions (commit|push|pr|merge|capabilities) on
// the live host, which enforces read-only and Home-board limits server-side.
func GitShip(ctx context.Context, in gitShipIn) (any, error) {
	action := strings.ToLower(strings.TrimSpace(in.Action))
	switch action {
	case "capabilities", "commit", "push", "pr", "merge":
	default:
		return nil, fmt.Errorf("fabrik: invalid git_ship action %q (want capabilities|commit|push|pr|merge)", in.Action)
	}
	return callHostThread(ctx, "/v1/ship", map[string]any{
		"action": "ship." + action, "message": in.Message, "stage_all": in.StageAll,
		"set_upstream": in.SetUpstream, "title": in.Title, "body": in.Body,
		"base": in.Base, "draft": in.Draft, "remove_after": in.RemoveAfter,
	})
}

func handleGitShip(ctx context.Context,
	_ *mcp.CallToolRequest, in gitShipIn) (*mcp.CallToolResult, any, error) {
	out, err := GitShip(ctx, in)
	if err != nil {
		return nil, nil, err
	}
	return nil, out, nil
}
