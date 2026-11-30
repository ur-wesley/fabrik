package memory

import (
	"errors"
	"fmt"
	"strings"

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

// NewClient constructs a memory Client backed by runner.
func NewClient(runner *clirunner.Runner) *Client {
	return &Client{runner: runner}
}

// Context returns memory context for repo.
func (c *Client) Context(repo string) (*MemContext, error) {
	ctx, err := clirunner.RunJSON[MemContext](c.runner, repo, "mem context", "mem", "context", "--json")
	if err != nil {
		return nil, err
	}
	return &ctx, nil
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
	page, err := clirunner.RunJSON[MemListPage](c.runner, repo, "mem list", args...)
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
	obs, err := clirunner.RunJSON[[]Observation](c.runner, repo, "mem search", args...)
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

// Get retrieves an individual observation by ID.
func (c *Client) Get(repo, id string) (*Observation, error) {
	obs, err := clirunner.RunJSON[Observation](c.runner, repo, "mem get", "mem", "get", id, "--json")
	if err != nil {
		return nil, err
	}
	return &obs, nil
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
	obs, err := clirunner.RunJSON[Observation](c.runner, repo, "mem save", args...)
	if err != nil {
		return nil, err
	}
	return &obs, nil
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
	obs, err := clirunner.RunJSON[Observation](c.runner, repo, "mem update", args...)
	if err != nil {
		return nil, err
	}
	return &obs, nil
}

// Delete removes an observation by ID.
func (c *Client) Delete(repo, id string) error {
	_, err := c.runner.Run(repo, "mem", "delete", "--id", id)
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
	tl, err := clirunner.RunJSON[MemTimeline](c.runner, repo, "mem timeline", args...)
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

// Stats returns memory observation/session totals.
func (c *Client) Stats(repo string) (*MemStats, error) {
	st, err := clirunner.RunJSON[MemStats](c.runner, repo, "mem stats", "mem", "stats", "--json")
	if err != nil {
		return nil, err
	}
	if st.Projects == nil {
		st.Projects = []string{}
	}
	return &st, nil
}

// Check reports memory.db health.
func (c *Client) Check(repo string) (*MemCheck, error) {
	ck, err := clirunner.RunJSON[MemCheck](c.runner, repo, "mem check", "mem", "check", "--json")
	if err != nil {
		return nil, err
	}
	if ck.Projects == nil {
		ck.Projects = []string{}
	}
	return &ck, nil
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
