package mcpserver

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/ur-wesley/fabrik/cli/internal/chatgit"
	"github.com/ur-wesley/fabrik/cli/internal/chatintent"
)

// chatActionSchema is one virtual, host-dispatched chat operation. It has no
// local handler: fabrik_search returns its concise schema and fabrik_call
// forwards the validated request to the live Fabrik host, which owns the actual
// Git, build or implementation work.
type chatActionSchema struct {
	Name        string
	Description string
	Schema      map[string]any
}

// chatActionTools is the narrow operation set an ordinary agent turn may
// request. It deliberately excludes git_ship (PR, merge, force-push), delegation
// and a generic shell; the narrow, evidence-bound git_fetch, git_pull and
// git_push operations stay scoped to the current branch and never rewrite
// history.
//
//nolint:gochecknoglobals // read-only catalog table, intentionally package-level.
var chatActionTools = []chatActionSchema{
	{
		Name: chatintent.OperationGitInspect,
		Description: "Inspect the active checkout before proposing a change: branch, HEAD, index, staged " +
			"and unstaged diffs, renames, deletions and untracked files. Returns a snapshot id.",
		Schema: map[string]any{
			"type":                 "object",
			"properties":           map[string]any{},
			"additionalProperties": false,
		},
	},
	{
		Name: chatintent.OperationGitCommit,
		Description: "Commit local changes in ordered groups. Each group pairs a Conventional Commit subject " +
			"with the observed file or hunk ids it covers; pass the snapshot_id git_inspect returned. " +
			"Local commits only: never pushes, tags or rewrites history.",
		Schema: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"evidence": map[string]any{
					"type":        "string",
					"description": "Exact quote from the user's current message that requests the commit.",
				},
				"snapshot_id": map[string]any{
					"type":        "string",
					"description": "Snapshot id returned by git_inspect for the checkout being committed.",
				},
				"groups": map[string]any{
					"type":     "array",
					"minItems": 1,
					"items": map[string]any{
						"type": "object",
						"properties": map[string]any{
							"subject": map[string]any{"type": "string"},
							"ids": map[string]any{
								"type":     "array",
								"minItems": 1,
								"items":    map[string]any{"type": "string"},
							},
						},
						"required":             []string{"subject", "ids"},
						"additionalProperties": false,
					},
				},
			},
			"required":             []string{"evidence", "snapshot_id", "groups"},
			"additionalProperties": false,
		},
	},
	{
		Name: chatintent.OperationGitFetch,
		Description: "Fetch remote-tracking refs with git fetch --prune and report branch ahead/behind " +
			"status. Never modifies the working tree or local branches.",
		Schema: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"evidence": map[string]any{
					"type":        "string",
					"description": "Exact quote from the user's current message that requests the fetch.",
				},
				"remote": map[string]any{
					"type":        "string",
					"description": "Specific remote name; omit to fetch all remotes.",
				},
			},
			"required":             []string{"evidence"},
			"additionalProperties": false,
		},
	},
	{
		Name: chatintent.OperationGitPull,
		Description: "Fast-forward the active branch from its upstream with git pull --ff-only. " +
			"Refuses if diverged, detached, conflicted, or if local changes would be overwritten.",
		Schema: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"evidence": map[string]any{
					"type":        "string",
					"description": "Exact quote from the user's current message that requests the pull.",
				},
			},
			"required":             []string{"evidence"},
			"additionalProperties": false,
		},
	},
	{
		Name: chatintent.OperationGitPush,
		Description: "Push local commits on the current branch to its remote. Never force-pushes, " +
			"tags, opens a PR, or rewrites history.",
		Schema: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"evidence": map[string]any{
					"type":        "string",
					"description": "Exact quote from the user's current message that requests the push.",
				},
				"set_upstream": map[string]any{
					"type":        "boolean",
					"description": "Set upstream tracking when pushing a branch that has none.",
				},
			},
			"required":             []string{"evidence"},
			"additionalProperties": false,
		},
	},
	{
		Name: chatintent.OperationLocalBuild,
		Description: "Run a local build for one fixed target (for example \"flutter web\", \"go build\", " +
			"\"bun run build\"). It never installs dependencies or scaffolds a missing platform.",
		Schema: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"evidence": map[string]any{
					"type":        "string",
					"description": "Exact quote from the user's current message that requests the build.",
				},
				"target": map[string]any{
					"type":        "string",
					"description": "Build target, such as \"flutter web\" or \"go build\".",
				},
			},
			"required":             []string{"evidence", "target"},
			"additionalProperties": false,
		},
	},
	{
		Name: chatintent.OperationImplement,
		Description: "Implement the requested change in source and verify it. The host stops after the " +
			"requested scope so the thread can continue.",
		Schema: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"evidence": map[string]any{
					"type":        "string",
					"description": "Exact quote from the current message that requests the change.",
				},
				"target": map[string]any{
					"type":        "string",
					"description": "Requested scope, such as \"web support\" or \"the login fix\".",
				},
			},
			"required":             []string{"evidence"},
			"additionalProperties": false,
		},
	},
}

func isChatAction(name string) bool {
	for _, action := range chatActionTools {
		if action.Name == name {
			return true
		}
	}
	return false
}

// matchedChatActions lists the host operations that this turn may request and
// that match the discovery query.
func matchedChatActions(p chatPolicy, query string) []chatActionSchema {
	var out []chatActionSchema
	for _, action := range chatActionTools {
		if p.allowsChatAction(action.Name) && chatToolMatches(query, action.Name) {
			out = append(out, action)
		}
	}
	return out
}

// allowsChatAction applies the live-turn limit to one virtual operation.
// git_inspect is read-only and legal on a live read turn; every mutation needs
// the host-granted agent turn, and a commit additionally needs its Git write
// scope. A read-only session never mutates.
func (p chatPolicy) allowsChatAction(name string) bool {
	switch name {
	case chatintent.OperationGitInspect:
		if p.turnPolicy == "read" || p.agentTurn {
			return true
		}
		return p.turnPolicy == "" && p.readOnly
	case chatintent.OperationGitCommit, chatintent.OperationGitFetch,
		chatintent.OperationGitPull, chatintent.OperationGitPush:
		return !p.readOnly && p.agentTurn && p.gitWrite
	case chatintent.OperationLocalBuild, chatintent.OperationImplement:
		return !p.readOnly && p.agentTurn
	}
	return false
}

type chatActionGroup struct {
	Subject string   `json:"subject"`
	IDs     []string `json:"ids"`
}

type chatActionArgs struct {
	Evidence    string            `json:"evidence"`
	Target      string            `json:"target"`
	SnapshotID  string            `json:"snapshot_id"`
	Remote      string            `json:"remote"`
	SetUpstream bool              `json:"set_upstream"`
	Groups      []chatActionGroup `json:"groups"`
}

// chatActionOverrides are identity values a model must never set: the current
// thread, session, turn and repository are pinned by the host, not the caller.
//
//nolint:gochecknoglobals // read-only deny table, intentionally package-level.
var chatActionOverrides = map[string]bool{
	"repo_path": true, "project_path": true, "cwd": true, "path": true,
	"session_id": true, "turn_id": true, "board_id": true,
	"model": true, "provider": true, "agent": true,
}

// buildChatActionPayload validates one requested operation and shapes the host
// contract: only evidence, target, snapshot_id and groups from the model; the
// live turn id from the session config. It returns an error for missing or
// inconsistent input instead of forwarding a partial request.
func (p chatPolicy) buildChatActionPayload(
	name string, raw map[string]any,
) (map[string]any, error) {
	for key := range chatActionOverrides {
		if _, ok := raw[key]; ok {
			return nil, fmt.Errorf("fabrik: %s uses the current thread's %s", name, key)
		}
	}
	encoded, err := json.Marshal(raw)
	if err != nil {
		return nil, err
	}
	var in chatActionArgs
	if err := json.Unmarshal(encoded, &in); err != nil {
		return nil, err
	}
	in.Evidence = strings.TrimSpace(in.Evidence)
	in.Target = strings.TrimSpace(in.Target)
	in.SnapshotID = strings.TrimSpace(in.SnapshotID)
	in.Remote = strings.TrimSpace(in.Remote)
	for i := range in.Groups {
		in.Groups[i].Subject = strings.TrimSpace(in.Groups[i].Subject)
		ids := make([]string, 0, len(in.Groups[i].IDs))
		for _, id := range in.Groups[i].IDs {
			if trimmed := strings.TrimSpace(id); trimmed != "" {
				ids = append(ids, trimmed)
			}
		}
		in.Groups[i].IDs = ids
	}
	switch name {
	case chatintent.OperationGitInspect:
	case chatintent.OperationGitCommit:
		if in.Evidence == "" {
			return nil, fmt.Errorf("fabrik: git_commit needs evidence from the current message")
		}
		if in.SnapshotID == "" {
			return nil, fmt.Errorf("fabrik: snapshot_id is required for git_commit (inspect the checkout first)")
		}
		if len(in.Groups) == 0 {
			return nil, fmt.Errorf("fabrik: git_commit needs at least one group")
		}
		for _, group := range in.Groups {
			if group.Subject == "" || len(group.IDs) == 0 {
				return nil, fmt.Errorf("fabrik: every git_commit group needs a subject and ids")
			}
		}
	case chatintent.OperationGitFetch, chatintent.OperationGitPull, chatintent.OperationGitPush:
		if in.Evidence == "" {
			return nil, fmt.Errorf("fabrik: %s needs evidence from the current message", name)
		}
	case chatintent.OperationLocalBuild:
		if in.Evidence == "" || in.Target == "" {
			return nil, fmt.Errorf("fabrik: local_build needs evidence and a target")
		}
	case chatintent.OperationImplement:
		if in.Evidence == "" {
			return nil, fmt.Errorf("fabrik: implement needs evidence from the current message")
		}
	}
	groups := in.Groups
	if groups == nil {
		groups = []chatActionGroup{}
	}
	return map[string]any{
		"action":       "chat_action",
		"turn_id":      strings.TrimSpace(p.cfg.TurnID),
		"operation":    name,
		"evidence":     in.Evidence,
		"target":       in.Target,
		"snapshot_id":  in.SnapshotID,
		"remote":       in.Remote,
		"set_upstream": in.SetUpstream,
		"groups":       groups,
	}, nil
}

// runChatAction forwards one validated operation to the live host. There is no
// in-process fallback: when the host is offline or the dispatch fails, the call
// fails and the turn reports the actual limitation.
//
// A chat action is not a generic ship call: the host may run one grouped commit
// or build for up to chatActionHostTimeout (matching the host's own 15m
// operation budget), so the RPC must not hit the generic 5m ship cap first.
func (p chatPolicy) runChatAction(
	ctx context.Context, name string, raw map[string]any,
) (*mcp.CallToolResult, any, error) {
	payload, err := p.buildChatActionPayload(name, raw)
	if err != nil {
		return nil, nil, err
	}
	out, err := callHostThreadWithTimeout(ctx, "/v1/ship", payload, chatActionHostTimeout)
	if err != nil {
		if partial := chatActionFailureResult(err); partial != nil {
			return partial, nil, nil
		}
		return nil, nil, err
	}
	return chatActionToolResult(out)
}

// chatActionHostTimeout mirrors canvasapi's chatActionOperationTimeout: one
// inspect, grouped commit or build may legitimately run for 15 minutes.
const chatActionHostTimeout = 15 * time.Minute

// chatActionInspectMaxBytes is the tool-result budget for one git_inspect
// snapshot. Larger snapshots lose only their hunk previews, never the ids,
// paths, or counts the commit step needs.
const chatActionInspectMaxBytes = 24 * 1024

// gitInspectResult is the ordered tool result for git_inspect: the snapshot id
// and the snapshot's own id come before the change list so a truncated result
// still carries the handles a git_commit call needs.
type gitInspectResult struct {
	OK         bool              `json:"ok"`
	Action     string            `json:"action"`
	SnapshotID string            `json:"snapshot_id,omitempty"`
	Dir        string            `json:"dir,omitempty"`
	MessageID  string            `json:"message_id,omitempty"`
	Snapshot   *chatgit.Snapshot `json:"snapshot,omitempty"`
}

// chatActionToolResult encodes one successful host answer as the tool result.
func chatActionToolResult(out map[string]any) (*mcp.CallToolResult, any, error) {
	if action, _ := out["action"].(string); action == chatintent.OperationGitInspect {
		return chatInspectToolResult(out)
	}
	encoded, err := json.Marshal(out)
	if err != nil {
		return nil, nil, err
	}
	return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: string(encoded)}}}, nil, nil
}

// chatInspectToolResult renders one git_inspect answer as indented JSON with a
// stable field order, eliding hunk previews when the snapshot would exceed the
// tool result budget.
func chatInspectToolResult(out map[string]any) (*mcp.CallToolResult, any, error) {
	resp := gitInspectResult{
		OK:         boolField(out, "ok"),
		Action:     stringField(out, "action"),
		SnapshotID: stringField(out, "snapshot_id"),
		Dir:        stringField(out, "dir"),
		MessageID:  stringField(out, "message_id"),
	}
	if raw, ok := out["snapshot"]; ok && raw != nil {
		if buf, err := json.Marshal(raw); err == nil {
			var snap chatgit.Snapshot
			if err := json.Unmarshal(buf, &snap); err == nil {
				resp.Snapshot = &snap
			}
		}
	}
	if resp.SnapshotID == "" && resp.Snapshot != nil {
		resp.SnapshotID = resp.Snapshot.ID
	}
	encoded, err := json.MarshalIndent(resp, "", "  ")
	if err != nil {
		return nil, nil, err
	}
	if len(encoded) > chatActionInspectMaxBytes && resp.Snapshot != nil {
		for i := range resp.Snapshot.Changes {
			change := &resp.Snapshot.Changes[i]
			if change.Hunk != nil {
				change.Hunk.Preview = ""
			}
			for j := range change.Hunks {
				change.Hunks[j].Preview = ""
			}
		}
		encoded, err = json.MarshalIndent(resp, "", "  ")
		if err != nil {
			return nil, nil, err
		}
		if len(encoded) > chatActionInspectMaxBytes {
			encoded, err = json.Marshal(resp)
			if err != nil {
				return nil, nil, err
			}
		}
	}
	return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: string(encoded)}}}, nil, nil
}

// chatActionFailureResult turns a 2xx host answer that reported ok:false into a
// structured MCP tool error. Grouped commits can land partially and still answer
// HTTP 200 with ok:false; dropping that body would hide the commits that exist,
// their hashes, the remaining changes and the exact failure, and reporting it as
// success would claim work that did not happen. Policy refusals (403) and other
// non-2xx answers keep their plain error, and non-chat callers still see only
// the error message.
func chatActionFailureResult(err error) *mcp.CallToolResult {
	var dispatch *hostDispatchError
	if !errors.As(err, &dispatch) || dispatch.Body == nil {
		return nil
	}
	if dispatch.Status < 200 || dispatch.Status >= 300 || boolField(dispatch.Body, "ok") {
		return nil
	}
	encoded, merr := json.Marshal(dispatch.Body)
	if merr != nil {
		return nil
	}
	return &mcp.CallToolResult{
		IsError: true,
		Content: []mcp.Content{&mcp.TextContent{Text: string(encoded)}},
	}
}
