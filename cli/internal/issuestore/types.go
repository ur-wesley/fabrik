// Package issuestore is the SQLite-backed repo issue store and git snapshot sync.
package issuestore

type Issue struct {
	Assignee   *string    `json:"assignee"`
	ParentID   *string    `json:"parent_id,omitempty"`
	Reporter   *string    `json:"reporter,omitempty"`
	StartedAt  *string    `json:"started_at"`
	ClosedAt   *string    `json:"closed_at"`
	ID         string     `json:"id"`
	Title      string     `json:"title"`
	Body       string     `json:"body"`
	Acceptance string     `json:"acceptance"`
	Status     string     `json:"status"`
	Kind       string     `json:"kind"`
	CreatedAt  string     `json:"created_at"`
	UpdatedAt  string     `json:"updated_at"`
	Labels     []string   `json:"labels,omitempty"`
	Blockers   []IssueRef `json:"blockers,omitempty"`
	Blocking   []IssueRef `json:"blocking,omitempty"`
	Children   []IssueRef `json:"children,omitempty"`
	Notes      []Note     `json:"notes,omitempty"`
	Priority   int        `json:"priority"`
	Ready      bool       `json:"ready"`
}

type IssueRef struct {
	ID       string `json:"id"`
	Title    string `json:"title"`
	Status   string `json:"status"`
	Kind     string `json:"kind"`
	Priority int    `json:"priority"`
}

type Note struct {
	ID        string `json:"id"`
	IssueID   string `json:"issue_id,omitempty"`
	Body      string `json:"body"`
	CreatedAt string `json:"created_at"`
}

type Dep struct {
	BlockerID string `json:"blocker_id"`
	BlockedID string `json:"blocked_id"`
	Kind      string `json:"kind"`
}

type CloseResult struct {
	NoteID string
	Issue  Issue
}

type DepResult struct {
	Issue         Issue
	AlreadyExists bool
}

type ExportIssue struct {
	Assignee   *string  `json:"assignee"`
	ParentID   *string  `json:"parent_id,omitempty"`
	Reporter   *string  `json:"reporter,omitempty"`
	StartedAt  *string  `json:"started_at"`
	ClosedAt   *string  `json:"closed_at"`
	ID         string   `json:"id"`
	Title      string   `json:"title"`
	Body       string   `json:"body"`
	Acceptance string   `json:"acceptance"`
	Status     string   `json:"status"`
	Kind       string   `json:"kind"`
	CreatedAt  string   `json:"created_at"`
	UpdatedAt  string   `json:"updated_at"`
	Labels     []string `json:"labels,omitempty"`
	Priority   int      `json:"priority"`
}

type IssueSlim struct {
	ParentID *string  `json:"parent_id,omitempty"`
	ID       string   `json:"id"`
	Title    string   `json:"title"`
	Status   string   `json:"status"`
	Kind     string   `json:"kind"`
	Labels   []string `json:"labels,omitempty"`
	Priority int      `json:"priority"`
	Ready    bool     `json:"ready,omitempty"`
}

type CreateInput struct {
	Priority   *int
	Title      string
	Body       string
	Acceptance string
	Kind       string
	Status     string
	ParentID   string
	Reporter   string
	Labels     []string
}

type ListFilter struct {
	Status   string
	Kind     string
	Label    string
	ParentID string
	Assignee string
	Tier     string // "human" | "agent" | ""
}

type UpdateInput struct {
	Title         *string
	Body          *string
	Acceptance    *string
	Priority      *int
	Kind          *string
	Status        *string
	Assignee      *string
	ParentID      *string
	Labels        *[]string
	Reporter      *string
	By            string
	ClearParent   bool
	ClearAssignee bool
	Force         bool
}

func (i Issue) Slim() IssueSlim {
	return IssueSlim{
		ID: i.ID, Title: i.Title, Status: i.Status, Priority: i.Priority,
		Kind: i.Kind, ParentID: i.ParentID, Labels: i.Labels, Ready: i.Ready,
	}
}

func SlimIssues(issues []Issue) []IssueSlim {
	out := make([]IssueSlim, len(issues))
	for i, iss := range issues {
		out[i] = iss.Slim()
	}
	return out
}

func (i Issue) Export() ExportIssue {
	return ExportIssue{
		ID: i.ID, Title: i.Title, Body: i.Body, Acceptance: i.Acceptance,
		Status: i.Status, Priority: i.Priority, Kind: i.Kind, Assignee: i.Assignee,
		ParentID: i.ParentID, Labels: i.Labels, Reporter: i.Reporter,
		CreatedAt: i.CreatedAt, UpdatedAt: i.UpdatedAt, StartedAt: i.StartedAt, ClosedAt: i.ClosedAt,
	}
}

type Record struct { //nolint:govet // fieldalignment: API shape mirrors ExportIssue; layout churn not worth it.
	ExportIssue
	Deps  []Dep  `json:"deps,omitempty"`
	Notes []Note `json:"notes,omitempty"`
}
