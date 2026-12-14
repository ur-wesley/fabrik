package issues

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

// Client wraps Fabrik CLI issue commands.
type Client struct {
	runner *clirunner.Runner
}

// NewClient constructs an issues Client backed by runner.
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
	return os.Getenv("FABRIK_BIN") == "" && clirunner.LoadCustomBinPath() == ""
}

// svcErr keeps the UI-facing *clirunner.ServiceError contract (bin+args+message)
// for in-process failures.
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
	c *Client, repo, op string, args []string,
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

// List returns all issues in repo.
func (c *Client) List(repo string) ([]Issue, error) {
	args := []string{"issue", "list", "--json"}
	if issues, ok, err := rpcJSON[[]Issue](c, repo, "issue list", args, func(ctx context.Context) ([]byte, error) {
		return guiapi.IssueList(ctx, repo)
	}); ok {
		if err != nil {
			return nil, err
		}
		if issues == nil {
			return []Issue{}, nil
		}
		return issues, nil
	}
	issues, err := clirunner.RunJSON[[]Issue](c.runner, repo, "issue list", args...)
	if err != nil {
		return nil, err
	}
	if issues == nil {
		return []Issue{}, nil
	}
	return issues, nil
}

// Ready returns the IDs of ready, unblocked issues.
func (c *Client) Ready(repo string) ([]string, error) {
	args := []string{"issue", "ready", "--json"}
	var out []byte
	if raw, ok, err := rpcJSON[json.RawMessage](c, repo, "issue ready", args, func(ctx context.Context) ([]byte, error) {
		return guiapi.IssueReady(ctx, repo)
	}); ok {
		if err != nil {
			return nil, err
		}
		out = raw
	} else {
		payload, err := c.runner.Run(repo, args...)
		if err != nil {
			return nil, err
		}
		out = payload
	}
	var ids []string
	if err := json.Unmarshal(out, &ids); err == nil {
		if ids == nil {
			return []string{}, nil
		}
		return ids, nil
	}
	var issues []Issue
	if err := json.Unmarshal(out, &issues); err == nil {
		ids = make([]string, len(issues))
		for i, iss := range issues {
			ids[i] = iss.ID
		}
		return ids, nil
	}
	return nil, clirunner.NewError("issue ready", c.runner.ResolveBin(repo), args, "failed to parse ready issues")
}

// Show returns full details for issue id.
func (c *Client) Show(repo, id string) (*IssueDetail, error) {
	args := []string{"issue", "show", id, "--json"}
	detail, ok, err := rpcJSON[IssueDetail](c, repo, "issue show", args, func(ctx context.Context) ([]byte, error) {
		return guiapi.IssueShow(ctx, repo, id)
	})
	if ok {
		if err != nil {
			return nil, err
		}
	} else {
		parsed, runErr := clirunner.RunJSON[IssueDetail](c.runner, repo, "issue show", args...)
		if runErr != nil {
			return nil, runErr
		}
		detail = parsed
	}
	if detail.Description == "" {
		detail.Description = detail.Body
	}
	if detail.Body == "" {
		detail.Body = detail.Description
	}
	if detail.AcceptanceCriteria == "" {
		detail.AcceptanceCriteria = detail.Acceptance
	}
	if detail.Acceptance == "" {
		detail.Acceptance = detail.AcceptanceCriteria
	}
	if detail.Parent == "" {
		detail.Parent = detail.ParentID
	}
	if detail.ParentID == "" {
		detail.ParentID = detail.Parent
	}
	if detail.Labels == nil {
		detail.Labels = []string{}
	}
	if detail.Children == nil {
		detail.Children = []DepNode{}
	}
	if detail.Blocking == nil {
		detail.Blocking = []DepNode{}
	}
	if detail.Dependencies == nil {
		detail.Dependencies = []DepNode{}
	}
	if detail.Dependents == nil {
		detail.Dependents = []DepNode{}
	}
	if detail.Comments == nil {
		detail.Comments = []Comment{}
	}
	return &detail, nil
}

// Create creates a new issue in repo.
func (c *Client) Create(repo string, in CreateInput) (*Issue, error) {
	kind := in.Kind
	if kind == "" {
		kind = "task"
	}
	args := []string{"issue", "create", in.Title, "--priority", fmt.Sprintf("%d", in.Priority), "--kind", kind, "--json"}
	if in.RequestKey != "" {
		args = append(args, "--request-key", in.RequestKey)
	}
	if in.Body != "" {
		args = append(args, "--body", in.Body)
	}
	if in.Acceptance != "" {
		args = append(args, "--acceptance", in.Acceptance)
	}
	if in.Status != "" {
		args = append(args, "--status", in.Status)
	}
	if in.ParentID != "" {
		args = append(args, "--parent", in.ParentID)
	}
	if len(in.Labels) > 0 {
		args = append(args, "--label", strings.Join(in.Labels, ","))
	}
	if in.Reporter != "" {
		args = append(args, "--reporter", in.Reporter)
	}
	created, ok, err := rpcJSON[Issue](c, repo, "issue create", args, func(ctx context.Context) ([]byte, error) {
		return guiapi.IssueCreate(ctx, repo, guiapi.IssueCreateInput{
			RequestKey: in.RequestKey,
			Title:      in.Title,
			Body:       in.Body,
			Acceptance: in.Acceptance,
			Kind:       kind,
			Status:     in.Status,
			ParentID:   in.ParentID,
			Reporter:   in.Reporter,
			Labels:     in.Labels,
			Priority:   in.Priority,
		})
	})
	if ok {
		if err != nil {
			return nil, err
		}
		return &created, nil
	}
	parsed, runErr := clirunner.RunJSON[Issue](c.runner, repo, "issue create", args...)
	if runErr != nil {
		return nil, runErr
	}
	return &parsed, nil
}

// Transition moves an issue to a workflow status.
func (c *Client) Transition(repo, id, status, note, by string, force bool) (*Issue, error) {
	args := []string{"issue", "move", id, status, "--json"}
	if note != "" {
		args = append(args, "--note", note)
	}
	if by != "" {
		args = append(args, "--by", by)
	}
	if force {
		args = append(args, "--force")
	}
	updated, ok, err := rpcJSON[Issue](c, repo, "issue move", args, func(ctx context.Context) ([]byte, error) {
		return guiapi.IssueMove(ctx, repo, id, status, by, note, force)
	})
	if ok {
		if err != nil {
			return nil, err
		}
		return &updated, nil
	}
	parsed, runErr := clirunner.RunJSON[Issue](c.runner, repo, "issue move", args...)
	if runErr != nil {
		return nil, runErr
	}
	return &parsed, nil
}

// Update applies partial edits to an existing issue.
func (c *Client) Update(repo, id string, in UpdateInput) (*Issue, error) {
	args := []string{"issue", "edit", id, "--json"}
	if in.Title != nil {
		args = append(args, "--title", *in.Title)
	}
	if in.Body != nil {
		args = append(args, "--body", *in.Body)
	}
	if in.Acceptance != nil {
		args = append(args, "--acceptance", *in.Acceptance)
	}
	if in.Priority != nil {
		args = append(args, "--priority", fmt.Sprintf("%d", *in.Priority))
	}
	if in.Kind != nil {
		args = append(args, "--kind", *in.Kind)
	}
	if in.Status != nil {
		args = append(args, "--status", *in.Status)
	}
	if in.ClearParent {
		args = append(args, "--clear-parent")
	} else if in.ParentID != nil {
		args = append(args, "--parent", *in.ParentID)
	}
	if in.Labels != nil {
		args = append(args, "--label="+strings.Join(*in.Labels, ","))
	}
	if in.ClearAssignee {
		args = append(args, "--clear-assignee")
	} else if in.Assignee != nil {
		args = append(args, "--assignee", *in.Assignee)
	}
	if in.Reporter != nil {
		args = append(args, "--reporter", *in.Reporter)
	}
	updated, ok, err := rpcJSON[Issue](c, repo, "issue edit", args, func(ctx context.Context) ([]byte, error) {
		return guiapi.IssueEdit(ctx, repo, id, guiapi.IssueUpdateInput{
			Title:         in.Title,
			Body:          in.Body,
			Acceptance:    in.Acceptance,
			Priority:      in.Priority,
			Kind:          in.Kind,
			Status:        in.Status,
			ParentID:      in.ParentID,
			Labels:        in.Labels,
			Assignee:      in.Assignee,
			Reporter:      in.Reporter,
			ClearParent:   in.ClearParent,
			ClearAssignee: in.ClearAssignee,
		})
	})
	if ok {
		if err != nil {
			return nil, err
		}
		return &updated, nil
	}
	parsed, runErr := clirunner.RunJSON[Issue](c.runner, repo, "issue edit", args...)
	if runErr != nil {
		return nil, runErr
	}
	return &parsed, nil
}

// Claim claims an issue for work. The CLI claim subcommand has no --force flag,
// so force is only meaningful on the subprocess path.
func (c *Client) Claim(repo, id, by string, force bool) error {
	args := []string{"issue", "claim", id, "--json"}
	if by != "" {
		args = append(args, "--by", by)
	}
	if force {
		args = append(args, "--force")
	}
	if ok, err := rpcErr(c, "issue claim", args, func(ctx context.Context) ([]byte, error) {
		return guiapi.IssueClaim(ctx, repo, id, by)
	}); ok {
		return err
	}
	_, err := c.runner.Run(repo, args...)
	return err
}

// Unclaim releases a claimed issue.
func (c *Client) Unclaim(repo, id, by string, force bool) error {
	args := []string{"issue", "unclaim", id, "--json"}
	if by != "" {
		args = append(args, "--by", by)
	}
	if force {
		args = append(args, "--force")
	}
	if ok, err := rpcErr(c, "issue unclaim", args, func(ctx context.Context) ([]byte, error) {
		return guiapi.IssueUnclaim(ctx, repo, id, by, force)
	}); ok {
		return err
	}
	_, err := c.runner.Run(repo, args...)
	return err
}

// Close marks an issue as closed.
func (c *Client) Close(repo, id, reason, by string, force bool) error {
	args := []string{"issue", "close", id, "--reason", reason, "--json"}
	if by != "" {
		args = append(args, "--by", by)
	}
	if force {
		args = append(args, "--force")
	}
	if ok, err := rpcErr(c, "issue close", args, func(ctx context.Context) ([]byte, error) {
		return guiapi.IssueClose(ctx, repo, id, reason, by, force)
	}); ok {
		return err
	}
	_, err := c.runner.Run(repo, args...)
	return err
}

// AddDependency adds a dependency link between blocked and blocker.
func (c *Client) AddDependency(repo, blocked, blocker, kind string) error {
	args := []string{"issue", "dep", blocked, blocker, "--json"}
	if kind != "" {
		args = append(args, "--kind", kind)
	}
	if ok, err := rpcErr(c, "issue dep", args, func(ctx context.Context) ([]byte, error) {
		return guiapi.IssueDep(ctx, repo, blocked, blocker, kind)
	}); ok {
		return err
	}
	_, err := c.runner.Run(repo, args...)
	return err
}

// AddComment appends a note to an issue.
func (c *Client) AddComment(repo, id, body string) error {
	args := []string{"issue", "note", id, body, "--json"}
	if ok, err := rpcErr(c, "issue note", args, func(ctx context.Context) ([]byte, error) {
		return guiapi.IssueNote(ctx, repo, id, body)
	}); ok {
		return err
	}
	_, err := c.runner.Run(repo, args...)
	return err
}

// Assign assigns an issue via CLI.
func (c *Client) Assign(repo, id, assigneeType, assignee, by string) (*Issue, error) {
	args := []string{"issue", "assign", id, assignee, "--json"}
	if assigneeType != "" {
		args = append(args, "--type", assigneeType)
	}
	if by != "" {
		args = append(args, "--by", by)
	}
	assigned, ok, err := rpcJSON[Issue](c, repo, "issue assign", args, func(ctx context.Context) ([]byte, error) {
		return guiapi.IssueAssign(ctx, repo, id, assigneeType, assignee, by)
	})
	if ok {
		if err != nil {
			return nil, err
		}
		return &assigned, nil
	}
	parsed, runErr := clirunner.RunJSON[Issue](c.runner, repo, "issue assign", args...)
	if runErr != nil {
		return nil, runErr
	}
	return &parsed, nil
}

// PostComment posts a threaded comment via CLI.
func (c *Client) PostComment(repo, id, body string, isNote bool, authorType, authorID, authorName string) (*Comment, error) {
	args := []string{"issue", "comment", id, body, "--json"}
	if isNote {
		args = append(args, "--note")
	}
	if authorType != "" {
		args = append(args, "--author-type", authorType)
	}
	if authorID != "" {
		args = append(args, "--author-id", authorID)
	}
	if authorName != "" {
		args = append(args, "--author-name", authorName)
	}
	comment, ok, err := rpcJSON[Comment](c, repo, "issue comment", args, func(ctx context.Context) ([]byte, error) {
		return guiapi.IssueComment(ctx, repo, id, body, isNote, authorType, authorID, authorName)
	})
	if ok {
		if err != nil {
			return nil, err
		}
		return &comment, nil
	}
	parsed, runErr := clirunner.RunJSON[Comment](c.runner, repo, "issue comment", args...)
	if runErr != nil {
		return nil, runErr
	}
	return &parsed, nil
}
