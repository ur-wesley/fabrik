package guiapi

import (
	"bytes"
	"context"

	"github.com/ur-wesley/fabrik/cli/internal/memory"
)

// MemSaveInput mirrors `fabrik mem save` flags.
type MemSaveInput struct {
	Title    string
	Body     string
	Kind     string
	TopicKey string
	SymbolID string
}

// MemUpdateInput mirrors `fabrik mem update` flags: empty strings mean "flag
// absent" (the CLI only forwards changed flags).
type MemUpdateInput struct {
	ID       string
	Title    string
	Body     string
	Kind     string
	TopicKey string
	SymbolID string
}

// memPrepare mirrors the `fabrik mem` persistent pre-run hook.
func memPrepare(ctx context.Context, repo string) {
	autoImportRepo(ctx, repo)
}

// MemContext returns the `fabrik mem context --json` payload.
func MemContext(ctx context.Context, repo string) ([]byte, error) {
	memPrepare(ctx, repo)
	r, err := memory.Context(ctx, memory.ContextOptions{})
	if err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	if err := memory.PrintContextJSON(&buf, r); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// MemList returns the `fabrik mem list --json` payload.
func MemList(ctx context.Context, repo string, limit, offset int, project, kind string) ([]byte, error) {
	memPrepare(ctx, repo)
	r, err := memory.List(ctx, memory.ListOptions{
		Project: project, Kind: kind, Limit: limit, Offset: offset,
	})
	if err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	if err := memory.PrintListJSON(&buf, r); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// MemSearch returns the `fabrik mem search <query> --json` payload.
func MemSearch(ctx context.Context, repo, query, project, kind string, limit, offset int) ([]byte, error) {
	memPrepare(ctx, repo)
	obs, err := memory.Search(ctx, memory.SearchOptions{
		Query: query, Project: project, Kind: kind, Limit: limit, Offset: offset,
		AllProjects: true, // mirrors the CLI --all-projects default.
	})
	if err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	if err := memory.PrintSearchJSON(&buf, obs); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// MemGet returns the `fabrik mem get <id> --json` payload.
func MemGet(ctx context.Context, repo, id string) ([]byte, error) {
	memPrepare(ctx, repo)
	o, err := memory.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	if err := memory.PrintGetJSON(&buf, o); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// MemSave returns the `fabrik mem save ... --json` payload and runs the same
// repo snapshot export side effect.
func MemSave(ctx context.Context, repo string, in MemSaveInput) ([]byte, error) {
	memPrepare(ctx, repo)
	o, err := memory.Save(ctx, memory.SaveOptions{
		Title:    in.Title,
		Body:     in.Body,
		Kind:     in.Kind,
		TopicKey: in.TopicKey,
		SymbolID: in.SymbolID,
		Cwd:      repo, // the CLI runs with cwd = repo.
	})
	if err != nil {
		return nil, err
	}
	publishMemoryRepo(repo)
	var buf bytes.Buffer
	if err := memory.PrintObservationJSON(&buf, o); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// MemUpdate returns the `fabrik mem update ... --json` payload and runs the
// same repo snapshot export side effect.
func MemUpdate(ctx context.Context, repo string, in MemUpdateInput) ([]byte, error) {
	memPrepare(ctx, repo)
	opt := memory.UpdateOptions{ID: in.ID}
	if in.Title != "" {
		title := in.Title
		opt.Title = &title
	}
	if in.Body != "" {
		body := in.Body
		opt.Body = &body
	}
	if in.Kind != "" {
		kind := in.Kind
		opt.Kind = &kind
	}
	if in.TopicKey != "" {
		topicKey := in.TopicKey
		opt.TopicKey = &topicKey
	}
	if in.SymbolID != "" {
		symbolID := in.SymbolID
		opt.SymbolID = &symbolID
	}
	o, err := memory.Update(ctx, opt)
	if err != nil {
		return nil, err
	}
	publishMemoryRepo(repo)
	var buf bytes.Buffer
	if err := memory.PrintObservationJSON(&buf, o); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// MemDelete runs `fabrik mem delete --id <id>` plus the repo snapshot export.
func MemDelete(ctx context.Context, repo, id string) error {
	memPrepare(ctx, repo)
	if err := memory.Delete(ctx, id); err != nil {
		return err
	}
	publishMemoryRepo(repo)
	return nil
}

// MemTimeline returns the `fabrik mem timeline --json` payload.
func MemTimeline(ctx context.Context, repo, id string, limit int, project string) ([]byte, error) {
	memPrepare(ctx, repo)
	if limit <= 0 {
		limit = 5 // the CLI --limit default.
	}
	r, err := memory.Timeline(ctx, memory.TimelineOptions{ID: id, Limit: limit, Project: project})
	if err != nil {
		return nil, err
	}
	return encode(r)
}

// MemStats returns the `fabrik mem stats --json` payload.
func MemStats(ctx context.Context, repo string) ([]byte, error) {
	memPrepare(ctx, repo)
	st, err := memory.Stats(ctx)
	if err != nil {
		return nil, err
	}
	return encode(st)
}

// MemCheck returns the `fabrik mem check --json` payload.
//
// Note: cli/internal/memory.Check opens its own connection and, with the shared
// pool enabled, leaves it to the pool (releaseDB skips closing pooled handles).
// This mirrors the CLI's own MCP-daemon behaviour; it is a diagnostic-only path,
// never a hot RPC.
func MemCheck(ctx context.Context, repo string) ([]byte, error) {
	memPrepare(ctx, repo)
	r, err := memory.Check(ctx)
	if err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	if err := memory.PrintCheckJSON(&buf, r); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}
