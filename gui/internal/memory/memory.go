package memory

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/ur-wesley/fabrik/cli/guiapi"
	"github.com/ur-wesley/fabrik/gui/internal/clirunner"
)

func isProjectNotFoundErr(err error) bool {
	if err == nil {
		return false
	}
	var svcErr *clirunner.ServiceError
	if errors.As(err, &svcErr) {
		return strings.Contains(svcErr.Message, "project not found in memory")
	}
	return strings.Contains(err.Error(), "project not found in memory")
}

// Client wraps Fabrik CLI memory commands.
type Client struct {
	runner *clirunner.Runner
}

// NewClient constructs a memory Client backed by runner. The memory.db shared
// pool is enabled on the first in-process call (see inProcess).
func NewClient(runner *clirunner.Runner) *Client {
	return &Client{runner: runner}
}

// inProcess reports whether RPCs run in-process through cli/guiapi. An explicit
// CLI binary override (FABRIK_BIN or the GUI custom CLI config) keeps the
// subprocess path so mock/custom runners behave exactly as before.
func (c *Client) inProcess() bool {
	if c.runner == nil {
		return false
	}
	if os.Getenv("FABRIK_BIN") != "" || clirunner.LoadCustomBinPath() != "" {
		return false
	}
	guiapi.Init() // shared memory.db pool for in-process calls (idempotent)
	return true
}

// svcErr keeps the UI-facing *clirunner.ServiceError contract for in-process
// failures so callers keep their bin+args+message diagnostics.
func (c *Client) svcErr(op string, args []string, err error) error {
	if err == nil {
		return nil
	}
	var se *clirunner.ServiceError
	if errors.As(err, &se) {
		return err
	}
	return clirunner.NewError(op, clirunner.BinBaseName(), args, err.Error())
}

// parseErr mirrors clirunner.RunJSON's decode failure shape.
func (c *Client) parseErr(op string, args []string, err error) error {
	return clirunner.NewError(op, clirunner.BinBaseName(), args, fmt.Sprintf("failed to parse %s: %v", op, err))
}

// rpcJSON runs fn in-process and decodes its CLI-compatible JSON payload into T.
// handled is false when an explicit CLI binary override keeps the subprocess
// path, so the caller falls back to the runner.
func rpcJSON[T any](
	c *Client, op string, args []string,
	fn func(context.Context) ([]byte, error),
) (T, bool, error) {
	var zero T
	if !c.inProcess() {
		return zero, false, nil
	}
	raw, err := fn(context.Background())
	if err != nil {
		return zero, true, c.svcErr(op, args, err)
	}
	var out T
	if uerr := json.Unmarshal(raw, &out); uerr != nil {
		return zero, true, c.parseErr(op, args, uerr)
	}
	return out, true, nil
}

// rpcErr runs an in-process mutation that only reports success/failure.
func rpcErr(c *Client, op string, args []string, fn func(context.Context) ([]byte, error)) (bool, error) {
	if !c.inProcess() {
		return false, nil
	}
	if _, err := fn(context.Background()); err != nil {
		return true, c.svcErr(op, args, err)
	}
	return true, nil
}

// Context returns memory context for repo.
func (c *Client) Context(repo string) (*MemContext, error) {
	args := []string{"mem", "context", "--json"}
	mc, ok, err := rpcJSON[MemContext](c, "mem context", args, func(ctx context.Context) ([]byte, error) {
		return guiapi.MemContext(ctx, repo)
	})
	if ok {
		if err != nil {
			return nil, err
		}
		return &mc, nil
	}
	parsed, runErr := clirunner.RunJSON[MemContext](c.runner, repo, "mem context", args...)
	if runErr != nil {
		return nil, runErr
	}
	return &parsed, nil
}

// List returns a paged slice of observations.
func (c *Client) List(repo string, limit, offset int, project, kind string) (*MemListPage, error) {
	args := []string{"mem", "list", "--json", "--limit", fmt.Sprint(limit), "--offset", fmt.Sprint(offset)}
	if project != "" {
		args = append(args, "--project", project)
	}
	if kind != "" {
		args = append(args, "--kind", kind)
	}
	page, ok, err := rpcJSON[MemListPage](c, "mem list", args, func(ctx context.Context) ([]byte, error) {
		return guiapi.MemList(ctx, repo, limit, offset, project, kind)
	})
	if ok {
		if err != nil {
			if project != "" && isProjectNotFoundErr(err) {
				return &MemListPage{
					Observations: []Observation{},
					Kinds:        []MemKindCount{},
				}, nil
			}
			return nil, err
		}
		if page.Observations == nil {
			page.Observations = []Observation{}
		}
		if page.Kinds == nil {
			page.Kinds = []MemKindCount{}
		}
		return &page, nil
	}
	parsed, runErr := clirunner.RunJSON[MemListPage](c.runner, repo, "mem list", args...)
	if runErr != nil {
		if project != "" && isProjectNotFoundErr(runErr) {
			return &MemListPage{
				Observations: []Observation{},
				Kinds:        []MemKindCount{},
			}, nil
		}
		return nil, runErr
	}
	if parsed.Observations == nil {
		parsed.Observations = []Observation{}
	}
	if parsed.Kinds == nil {
		parsed.Kinds = []MemKindCount{}
	}
	return &parsed, nil
}

// SearchOptions filters memory search queries.
type SearchOptions struct {
	Query   string
	Project string
	Kind    string
	Limit   int
	Offset  int
}

// SaveInput holds parameters for creating a memory observation.
type SaveInput struct {
	Title    string
	Body     string
	Kind     string
	TopicKey string
	SymbolID string
}

// UpdateInput holds fields to patch on an existing observation.
type UpdateInput struct {
	ID       string
	Title    string
	Body     string
	Kind     string
	TopicKey string
	SymbolID string
}

// Search searches memory observations.
func (c *Client) Search(repo string, opts SearchOptions) ([]Observation, error) {
	args := []string{
		"mem", "search", opts.Query, "--json", "--limit", fmt.Sprint(opts.Limit),
		"--offset", fmt.Sprint(opts.Offset),
	}
	if opts.Project != "" {
		args = append(args, "--project", opts.Project)
	}
	if opts.Kind != "" {
		args = append(args, "--kind", opts.Kind)
	}
	obs, ok, err := rpcJSON[[]Observation](c, "mem search", args, func(ctx context.Context) ([]byte, error) {
		return guiapi.MemSearch(ctx, repo, opts.Query, opts.Project, opts.Kind, opts.Limit, opts.Offset)
	})
	if ok {
		if err != nil {
			if opts.Project != "" && isProjectNotFoundErr(err) {
				return []Observation{}, nil
			}
			return nil, err
		}
		if obs == nil {
			return []Observation{}, nil
		}
		return obs, nil
	}
	parsed, runErr := clirunner.RunJSON[[]Observation](c.runner, repo, "mem search", args...)
	if runErr != nil {
		if opts.Project != "" && isProjectNotFoundErr(runErr) {
			return []Observation{}, nil
		}
		return nil, runErr
	}
	if parsed == nil {
		return []Observation{}, nil
	}
	return parsed, nil
}

// Get retrieves an individual observation by ID.
func (c *Client) Get(repo, id string) (*Observation, error) {
	args := []string{"mem", "get", id, "--json"}
	obs, ok, err := rpcJSON[Observation](c, "mem get", args, func(ctx context.Context) ([]byte, error) {
		return guiapi.MemGet(ctx, repo, id)
	})
	if ok {
		if err != nil {
			return nil, err
		}
		return &obs, nil
	}
	parsed, runErr := clirunner.RunJSON[Observation](c.runner, repo, "mem get", args...)
	if runErr != nil {
		return nil, runErr
	}
	return &parsed, nil
}

// Save creates and stores a new observation.
func (c *Client) Save(repo string, in SaveInput) (*Observation, error) {
	args := []string{"mem", "save", "--title", in.Title, "--body", in.Body, "--kind", in.Kind, "--json"}
	if in.TopicKey != "" {
		args = append(args, "--topic-key", in.TopicKey)
	}
	if in.SymbolID != "" {
		args = append(args, "--symbol-id", in.SymbolID)
	}
	obs, ok, err := rpcJSON[Observation](c, "mem save", args, func(ctx context.Context) ([]byte, error) {
		return guiapi.MemSave(ctx, repo, guiapi.MemSaveInput{
			Title:    in.Title,
			Body:     in.Body,
			Kind:     in.Kind,
			TopicKey: in.TopicKey,
			SymbolID: in.SymbolID,
		})
	})
	if ok {
		if err != nil {
			return nil, err
		}
		return &obs, nil
	}
	parsed, runErr := clirunner.RunJSON[Observation](c.runner, repo, "mem save", args...)
	if runErr != nil {
		return nil, runErr
	}
	return &parsed, nil
}

// Update patches non-empty fields on an existing observation.
func (c *Client) Update(repo string, in UpdateInput) (*Observation, error) {
	args := []string{"mem", "update", "--id", in.ID, "--json"}
	if in.Title != "" {
		args = append(args, "--title", in.Title)
	}
	if in.Body != "" {
		args = append(args, "--body", in.Body)
	}
	if in.Kind != "" {
		args = append(args, "--kind", in.Kind)
	}
	if in.TopicKey != "" {
		args = append(args, "--topic-key", in.TopicKey)
	}
	if in.SymbolID != "" {
		args = append(args, "--symbol-id", in.SymbolID)
	}
	obs, ok, err := rpcJSON[Observation](c, "mem update", args, func(ctx context.Context) ([]byte, error) {
		return guiapi.MemUpdate(ctx, repo, guiapi.MemUpdateInput{
			ID:       in.ID,
			Title:    in.Title,
			Body:     in.Body,
			Kind:     in.Kind,
			TopicKey: in.TopicKey,
			SymbolID: in.SymbolID,
		})
	})
	if ok {
		if err != nil {
			return nil, err
		}
		return &obs, nil
	}
	parsed, runErr := clirunner.RunJSON[Observation](c.runner, repo, "mem update", args...)
	if runErr != nil {
		return nil, runErr
	}
	return &parsed, nil
}

// Delete removes an observation by ID.
func (c *Client) Delete(repo, id string) error {
	args := []string{"mem", "delete", "--id", id}
	if ok, err := rpcErr(c, "mem delete", args, func(ctx context.Context) ([]byte, error) {
		return nil, guiapi.MemDelete(ctx, repo, id)
	}); ok {
		return err
	}
	_, err := c.runner.Run(repo, args...)
	return err
}

// Timeline returns observations around an observation ID.
func (c *Client) Timeline(repo, id string, limit int, project string) (*MemTimeline, error) {
	args := []string{"mem", "timeline", "--id", id, "--json"}
	if limit > 0 {
		args = append(args, "--limit", fmt.Sprintf("%d", limit))
	}
	if project != "" {
		args = append(args, "--project", project)
	}
	tl, ok, err := rpcJSON[MemTimeline](c, "mem timeline", args, func(ctx context.Context) ([]byte, error) {
		return guiapi.MemTimeline(ctx, repo, id, limit, project)
	})
	if ok {
		if err != nil {
			return nil, err
		}
		if tl.Before == nil {
			tl.Before = []Observation{}
		}
		if tl.After == nil {
			tl.After = []Observation{}
		}
		return &tl, nil
	}
	parsed, runErr := clirunner.RunJSON[MemTimeline](c.runner, repo, "mem timeline", args...)
	if runErr != nil {
		return nil, runErr
	}
	if parsed.Before == nil {
		parsed.Before = []Observation{}
	}
	if parsed.After == nil {
		parsed.After = []Observation{}
	}
	return &parsed, nil
}

// Stats returns memory observation/session totals.
func (c *Client) Stats(repo string) (*MemStats, error) {
	args := []string{"mem", "stats", "--json"}
	st, ok, err := rpcJSON[MemStats](c, "mem stats", args, func(ctx context.Context) ([]byte, error) {
		return guiapi.MemStats(ctx, repo)
	})
	if ok {
		if err != nil {
			return nil, err
		}
		if st.Projects == nil {
			st.Projects = []string{}
		}
		return &st, nil
	}
	parsed, runErr := clirunner.RunJSON[MemStats](c.runner, repo, "mem stats", args...)
	if runErr != nil {
		return nil, runErr
	}
	if parsed.Projects == nil {
		parsed.Projects = []string{}
	}
	return &parsed, nil
}

// Check reports memory.db health.
func (c *Client) Check(repo string) (*MemCheck, error) {
	args := []string{"mem", "check", "--json"}
	ck, ok, err := rpcJSON[MemCheck](c, "mem check", args, func(ctx context.Context) ([]byte, error) {
		return guiapi.MemCheck(ctx, repo)
	})
	if ok {
		if err != nil {
			return nil, err
		}
		if ck.Projects == nil {
			ck.Projects = []string{}
		}
		return &ck, nil
	}
	parsed, runErr := clirunner.RunJSON[MemCheck](c.runner, repo, "mem check", args...)
	if runErr != nil {
		return nil, runErr
	}
	if parsed.Projects == nil {
		parsed.Projects = []string{}
	}
	return &parsed, nil
}

// Diagnostics composes Check and Stats server-side.
func (c *Client) Diagnostics(repo string) (*MemDiagnostics, error) {
	ck, err := c.Check(repo)
	if err != nil {
		return nil, err
	}
	st, err := c.Stats(repo)
	if err != nil {
		return nil, err
	}
	return &MemDiagnostics{Check: ck, Stats: st}, nil
}
