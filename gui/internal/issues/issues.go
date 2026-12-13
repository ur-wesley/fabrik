package issues

import (
	"encoding/json"
	"fmt"
	"strings"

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

// List returns all issues in repo.
func (c *Client) List(repo string) ([]Issue, error) {
	issues, err := clirunner.RunJSON[[]Issue](c.runner, repo, "issue list", "issue", "list", "--json")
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
	out, err := c.runner.Run(repo, args...)
	if err != nil {
		return nil, err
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
	detail, err := clirunner.RunJSON[IssueDetail](c.runner, repo, "issue show", "issue", "show", id, "--json")
	if err != nil {
		return nil, err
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
	created, err := clirunner.RunJSON[Issue](c.runner, repo, "issue create", args...)
	if err != nil {
		return nil, err
	}
	return &created, nil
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
	updated, err := clirunner.RunJSON[Issue](c.runner, repo, "issue move", args...)
	if err != nil {
		return nil, err
	}
	return &updated, nil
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
	updated, err := clirunner.RunJSON[Issue](c.runner, repo, "issue edit", args...)
	if err != nil {
		return nil, err
	}
	return &updated, nil
}

// Claim claims an issue for work.
func (c *Client) Claim(repo, id, by string, force bool) error {
	args := []string{"issue", "claim", id, "--json"}
	if by != "" {
		args = append(args, "--by", by)
	}
	if force {
		args = append(args, "--force")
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
	_, err := c.runner.Run(repo, args...)
	return err
}

// AddDependency adds a dependency link between blocked and blocker.
func (c *Client) AddDependency(repo, blocked, blocker, kind string) error {
	args := []string{"issue", "dep", blocked, blocker, "--json"}
	if kind != "" {
		args = append(args, "--kind", kind)
	}
	_, err := c.runner.Run(repo, args...)
	return err
}

// AddComment appends a note to an issue.
func (c *Client) AddComment(repo, id, body string) error {
	_, err := c.runner.Run(repo, "issue", "note", id, body, "--json")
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
	assigned, err := clirunner.RunJSON[Issue](c.runner, repo, "issue assign", args...)
	if err != nil {
		return nil, err
	}
	return &assigned, nil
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
	comment, err := clirunner.RunJSON[Comment](c.runner, repo, "issue comment", args...)
	if err != nil {
		return nil, err
	}
	return &comment, nil
}
