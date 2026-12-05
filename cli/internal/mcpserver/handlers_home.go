package mcpserver

import (
	"context"
	"fmt"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/ur-wesley/fabrik/cli/homeapi"
)

// homeStagedNote tells the agent that staged changes belong to the user. The
// change set id is returned separately in change_set.id.
const homeStagedNote = "Staged changes are waiting for the user to click Apply in Fabrik. " +
	"Do not apply them yourself; tell the user what you staged."

const homeAPIRules = `Rules: read and additive ops run now. change and destructive ops are staged ` +
	`for the user to apply in Fabrik; never retry a staged change.`

type homeAPIIn struct {
	Namespace *string `json:"namespace,omitempty"`
}

type homeExecIn struct {
	Code string `json:"code"`
}

type homeExecOut struct {
	Note string `json:"note,omitempty"`
	homeapi.ExecResult
}

type homeChangesIn struct {
	ID     *string `json:"id,omitempty"`
	Status *string `json:"status,omitempty"`
	Action string  `json:"action"`
}

func handleFabrikAPI(_ context.Context, _ *mcp.CallToolRequest, in homeAPIIn) (*mcp.CallToolResult, any, error) {
	reg := homeapi.Default()
	ns := strVal(in.Namespace)
	desc := reg.Describe(ns)
	if desc == "" {
		return nil, nil, fmt.Errorf("fabrik_api: no operations in namespace %q; namespaces: %s",
			ns, strings.Join(reg.Namespaces(), ", "))
	}
	text := desc + "\n\n" + homeAPIRules
	return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: text}}}, nil, nil
}

// handleFabrikExec returns an untyped output: change args are json.RawMessage,
// which a generated output schema would reject.
func handleFabrikExec(ctx context.Context, _ *mcp.CallToolRequest, in homeExecIn) (*mcp.CallToolResult, any, error) {
	res := homeapi.Exec(ctx, homeapi.Default(), in.Code, homeapi.ExecOptions{})
	out := homeExecOut{ExecResult: res}
	if res.ChangeSet != nil && res.ChangeSet.Status == "pending" {
		out.Note = homeStagedNote
	}
	return nil, out, nil
}

func handleFabrikChanges(_ context.Context,
	_ *mcp.CallToolRequest, in homeChangesIn) (*mcp.CallToolResult, any, error) {
	switch in.Action {
	case "list":
		sets, err := homeapi.ListChangeSets(strVal(in.Status))
		return nil, sets, err
	case "discard":
		id := strVal(in.ID)
		if id == "" {
			return nil, nil, fmt.Errorf("fabrik_changes: discard requires id")
		}
		cs, err := homeapi.DiscardChangeSet(id)
		return nil, cs, err
	default:
		return nil, nil, fmt.Errorf("fabrik_changes: action %q is not allowed over MCP; "+
			"use list or discard (apply is done by the user in Fabrik or with fabrik home changes apply)", in.Action)
	}
}
