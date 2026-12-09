package mcpserver

import (
	"context"
	"fmt"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/ur-wesley/fabrik/cli/internal/memory"
)

type memContextIn struct {
	Project *string `json:"project,omitempty"`
	Limit   *int    `json:"limit,omitempty"`
	Scope   *string `json:"scope,omitempty"`
}

type memSearchIn struct {
	Limit       *int    `json:"limit,omitempty"`
	Project     *string `json:"project,omitempty"`
	AllProjects *bool   `json:"all_projects,omitempty"`
	Query       string  `json:"query"`
}

type memSaveIn struct {
	Kind          *string `json:"kind,omitempty"`
	TopicKey      *string `json:"topic_key,omitempty"`
	CapturePrompt *string `json:"capture_prompt,omitempty"`
	SymbolID      *string `json:"symbol_id,omitempty"`
	Title         string  `json:"title"`
	Content       string  `json:"content"`
}

type memUpdateIn struct {
	Title    *string `json:"title,omitempty"`
	Content  *string `json:"content,omitempty"`
	Kind     *string `json:"kind,omitempty"`
	TopicKey *string `json:"topic_key,omitempty"`
	SymbolID *string `json:"symbol_id,omitempty"`
	ID       string  `json:"id"`
}

type memDeleteIn struct {
	ID string `json:"id"`
}

type memTimelineIn struct {
	Limit   *int    `json:"limit,omitempty"`
	Project *string `json:"project,omitempty"`
	ID      string  `json:"id"`
}

type memSavePromptIn struct {
	Title         string `json:"title"`
	CapturePrompt string `json:"capture_prompt"`
}

type memSuggestTopicKeyIn struct {
	Title string `json:"title"`
}

type memSessionSummaryIn struct {
	Goal         *string `json:"goal"`
	Discoveries  *string `json:"discoveries"`
	Accomplished *string `json:"accomplished"`
	NextSteps    *string `json:"next_steps"`
	Files        *string `json:"files"`
}

type memGetIn struct {
	ID string `json:"id" jsonschema:"required observation id o-…"`
}

// memSearchOut wraps slice results so the MCP outputSchema is
// type object (strict clients reject top-level array output schemas).
type memSearchOut struct {
	Observations []memory.Observation `json:"observations"`
	Count        int                  `json:"count"`
}

type currentProjectOut struct {
	Project string `json:"project"`
	Source  string `json:"source"`
}

func strVal(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

func intVal(p *int) int {
	if p == nil {
		return 0
	}
	return *p
}

func boolVal(p *bool) bool {
	if p == nil {
		return false
	}
	return *p
}

func actorFrom(req *mcp.CallToolRequest) string {
	if req != nil && req.Session != nil {
		if p := req.Session.InitializeParams(); p != nil && p.ClientInfo != nil && p.ClientInfo.Name != "" {
			return p.ClientInfo.Name
		}
	}
	return "agent"
}

func handleMemContext(ctx context.Context, req *mcp.CallToolRequest,
	in memContextIn) (*mcp.CallToolResult, memory.ContextResult, error) {
	wd, err := sessionCwd(ctx)
	if err != nil {
		return nil, memory.ContextResult{}, err
	}
	scope := strVal(in.Scope)
	switch scope {
	case "", "project", "personal":
	default:
		return nil, memory.ContextResult{}, fmt.Errorf("fabrik: scope must be project|personal")
	}
	r, err := memory.Context(ctx, memory.ContextOptions{
		Project: strVal(in.Project), Limit: intVal(in.Limit), Scope: scope,
		AgentDefault: strVal(in.Project) == "", Cwd: wd, Actor: actorFrom(req),
	})
	if err != nil {
		return nil, memory.ContextResult{}, err
	}
	return nil, r, nil
}

func handleMemSearch(ctx context.Context,
	_ *mcp.CallToolRequest, in memSearchIn) (*mcp.CallToolResult, memSearchOut, error) {
	allProjects := true
	if in.AllProjects != nil {
		allProjects = *in.AllProjects
	}
	obs, err := memory.Search(ctx, memory.SearchOptions{
		Query: in.Query, Limit: intVal(in.Limit), Project: strVal(in.Project),
		AllProjects: allProjects,
	})
	if err != nil {
		return nil, memSearchOut{}, err
	}
	if obs == nil {
		obs = []memory.Observation{}
	}
	return nil, memSearchOut{Observations: obs, Count: len(obs)}, nil
}

func handleMemSave(ctx context.Context,
	_ *mcp.CallToolRequest, in memSaveIn) (*mcp.CallToolResult, memory.Observation, error) {
	wd, err := sessionCwd(ctx)
	if err != nil {
		return nil, memory.Observation{}, err
	}
	o, err := memory.Save(ctx, memory.SaveOptions{
		Title: in.Title, Body: in.Content, Kind: strVal(in.Kind),
		TopicKey: strVal(in.TopicKey), CapturePrompt: strVal(in.CapturePrompt),
		SymbolID: strVal(in.SymbolID), Cwd: wd,
	})
	if err != nil {
		return nil, memory.Observation{}, err
	}
	afterMemoryWrite(ctx)
	return nil, o, nil
}

func handleMemSessionSummary(ctx context.Context, req *mcp.CallToolRequest,
	in memSessionSummaryIn) (*mcp.CallToolResult, memory.Session, error) {
	wd, err := sessionCwd(ctx)
	if err != nil {
		return nil, memory.Session{}, err
	}
	opt := memory.SessionSummaryOptions{Cwd: wd, Actor: actorFrom(req)}
	if in.Goal != nil {
		opt.GoalSet = true
		opt.Goal = *in.Goal
	}
	if in.Discoveries != nil {
		opt.DiscoveriesSet = true
		opt.Discoveries = *in.Discoveries
	}
	if in.Accomplished != nil {
		opt.AccomplishedSet = true
		opt.Accomplished = *in.Accomplished
	}
	if in.NextSteps != nil {
		opt.NextStepsSet = true
		opt.NextSteps = *in.NextSteps
	}
	if in.Files != nil {
		opt.FilesSet = true
		opt.Files = *in.Files
	}
	if strVal(in.Goal) == "" && strVal(in.Discoveries) == "" && strVal(in.Accomplished) == "" &&
		strVal(in.NextSteps) == "" && strVal(in.Files) == "" {
		return nil, memory.Session{}, fmt.Errorf("fabrik: session summary needs at least one of " +
			"--goal/--discoveries/--accomplished/--next/--files")
	}
	s, err := memory.SessionSummary(ctx, opt)
	if err != nil {
		return nil, memory.Session{}, err
	}
	return nil, s, nil
}

func handleMemGetObservation(ctx context.Context,
	_ *mcp.CallToolRequest, in memGetIn) (*mcp.CallToolResult, memory.Observation, error) {
	o, err := memory.Get(ctx, in.ID)
	if err != nil {
		return nil, memory.Observation{}, err
	}
	return nil, o, nil
}

func handleMemSessionStart(ctx context.Context, req *mcp.CallToolRequest,
	_ struct{}) (*mcp.CallToolResult, memory.SessionStartResult, error) {
	r, err := memory.SessionStart(ctx, actorFrom(req))
	if err != nil {
		return nil, memory.SessionStartResult{}, err
	}
	return nil, r, nil
}

func handleMemSessionEnd(ctx context.Context, req *mcp.CallToolRequest,
	_ struct{}) (*mcp.CallToolResult, memory.Session, error) {
	s, err := memory.SessionEnd(ctx, actorFrom(req))
	if err != nil {
		return nil, memory.Session{}, err
	}
	return nil, s, nil
}

func handleMemCurrentProject(ctx context.Context,
	_ *mcp.CallToolRequest, _ struct{}) (*mcp.CallToolResult, currentProjectOut, error) {
	wd, werr := sessionCwd(ctx)
	if werr != nil {
		return nil, currentProjectOut{}, werr
	}
	//nolint:contextcheck // memory.CurrentProject shells out to git via store.RepoRoot; no context API exists upstream.
	r := memory.CurrentProject(wd)
	return nil, currentProjectOut{Project: r.Project, Source: r.Source}, nil
}

func handleMemStats(ctx context.Context,
	_ *mcp.CallToolRequest, _ struct{}) (*mcp.CallToolResult, memory.ContextStats, error) {
	st, err := memory.Stats(ctx)
	if err != nil {
		return nil, memory.ContextStats{}, err
	}
	return nil, st, nil
}

func handleMemUpdate(ctx context.Context,
	_ *mcp.CallToolRequest, in memUpdateIn) (*mcp.CallToolResult, memory.Observation, error) {
	opt := memory.UpdateOptions{
		ID:       in.ID,
		Title:    in.Title,
		Body:     in.Content,
		Kind:     in.Kind,
		TopicKey: in.TopicKey,
		SymbolID: in.SymbolID,
	}
	o, err := memory.Update(ctx, opt)
	if err != nil {
		return nil, memory.Observation{}, err
	}
	afterMemoryWrite(ctx)
	return nil, o, nil
}

func handleMemDelete(ctx context.Context,
	_ *mcp.CallToolRequest, in memDeleteIn) (*mcp.CallToolResult, map[string]string, error) {
	if err := memory.Delete(ctx, in.ID); err != nil {
		return nil, nil, err
	}
	afterMemoryWrite(ctx)
	return nil, map[string]string{"id": in.ID, "deleted": "true"}, nil
}

func handleMemTimeline(ctx context.Context,
	_ *mcp.CallToolRequest, in memTimelineIn) (*mcp.CallToolResult, memory.TimelineResult, error) {
	r, err := memory.Timeline(ctx, memory.TimelineOptions{
		ID: in.ID, Limit: intVal(in.Limit), Project: strVal(in.Project),
	})
	if err != nil {
		return nil, memory.TimelineResult{}, err
	}
	return nil, r, nil
}

func handleMemSavePrompt(ctx context.Context,
	_ *mcp.CallToolRequest, in memSavePromptIn) (*mcp.CallToolResult, memory.Observation, error) {
	wd, err := sessionCwd(ctx)
	if err != nil {
		return nil, memory.Observation{}, err
	}
	o, err := memory.SavePrompt(ctx, memory.SavePromptOptions{
		Title: in.Title, CapturePrompt: in.CapturePrompt, Cwd: wd,
	})
	if err != nil {
		return nil, memory.Observation{}, err
	}
	return nil, o, nil
}

func handleMemSuggestTopicKey(_ context.Context,
	_ *mcp.CallToolRequest, in memSuggestTopicKeyIn) (*mcp.CallToolResult, map[string]string, error) {
	key := memory.SuggestTopicKey(memory.SuggestTopicKeyOptions{Title: in.Title})
	return nil, map[string]string{"topic_key": key}, nil
}
