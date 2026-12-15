// Package issuestore is the SQLite-backed repo issue store and git snapshot sync.
package issuestore

type Issue struct {
	Assignee     *string    `json:"assignee"`
	ParentID     *string    `json:"parent_id,omitempty"`
	Reporter     *string    `json:"reporter,omitempty"`
	StartedAt    *string    `json:"started_at"`
	ClosedAt     *string    `json:"closed_at"`
	Kind         string     `json:"kind"`
	Title        string     `json:"title"`
	Body         string     `json:"body"`
	Acceptance   string     `json:"acceptance"`
	Status       string     `json:"status"`
	ID           string     `json:"id"`
	CreatedAt    string     `json:"created_at"`
	UpdatedAt    string     `json:"updated_at"`
	AssigneeType string     `json:"assignee_type,omitempty"`
	Blockers     []IssueRef `json:"blockers,omitempty"`
	Blocking     []IssueRef `json:"blocking,omitempty"`
	Children     []IssueRef `json:"children,omitempty"`
	Notes        []Note     `json:"notes,omitempty"`
	Comments     []Comment  `json:"comments,omitempty"`
	Labels       []string   `json:"labels,omitempty"`
	Priority     int        `json:"priority"`
	Stage        int        `json:"stage,omitempty"`
	Ready        bool       `json:"ready"`
}

type IssueRef struct {
	ID       string `json:"id"`
	Title    string `json:"title"`
	Status   string `json:"status"`
	Kind     string `json:"kind"`
	DepKind  string `json:"dep_kind,omitempty"`
	Priority int    `json:"priority"`
}

type Note struct {
	ID        string `json:"id"`
	IssueID   string `json:"issue_id,omitempty"`
	Body      string `json:"body"`
	CreatedAt string `json:"created_at"`
}

// Comment is one threaded issue comment with @mention metadata and steering state.
type Comment struct {
	Body         string   `json:"body"`
	IssueID      string   `json:"issue_id,omitempty"`
	ThreadID     string   `json:"thread_id,omitempty"`
	AuthorType   string   `json:"author_type,omitempty"`
	AuthorID     string   `json:"author_id,omitempty"`
	AuthorName   string   `json:"author_name,omitempty"`
	ID           string   `json:"id"`
	SourceRunID  string   `json:"source_run_id,omitempty"`
	DeliveryMode string   `json:"delivery_mode,omitempty"`
	SteerStatus  string   `json:"steer_status,omitempty"`
	CreatedAt    string   `json:"created_at"`
	Mentions     []string `json:"mentions,omitempty"`
	IsNote       bool     `json:"is_note,omitempty"`
}

// CommentInput carries create-time comment fields.
type CommentInput struct {
	Body         string
	ThreadID     string
	AuthorType   string
	AuthorID     string
	AuthorName   string
	SourceRunID  string
	DeliveryMode string
	Mentions     []string
	IsNote       bool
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
	Assignee     *string  `json:"assignee"`
	ParentID     *string  `json:"parent_id,omitempty"`
	Reporter     *string  `json:"reporter,omitempty"`
	StartedAt    *string  `json:"started_at"`
	ClosedAt     *string  `json:"closed_at"`
	ID           string   `json:"id"`
	Title        string   `json:"title"`
	Body         string   `json:"body"`
	Acceptance   string   `json:"acceptance"`
	Status       string   `json:"status"`
	Kind         string   `json:"kind"`
	AssigneeType string   `json:"assignee_type,omitempty"`
	CreatedAt    string   `json:"created_at"`
	UpdatedAt    string   `json:"updated_at"`
	Labels       []string `json:"labels,omitempty"`
	Stage        int      `json:"stage,omitempty"`
	Priority     int      `json:"priority"`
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
	RequestKey   string
	Priority     *int
	Title        string
	Body         string
	Acceptance   string
	Kind         string
	Status       string
	ParentID     string
	Reporter     string
	Assignee     string
	AssigneeType string
	Labels       []string
	Stage        int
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
	ParentID      *string
	Labels        *[]string
	Acceptance    *string
	Priority      *int
	Kind          *string
	Status        *string
	Body          *string
	Assignee      *string
	Title         *string
	AssigneeType  *string
	Reporter      *string
	Stage         *int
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
		AssigneeType: i.AssigneeType, Stage: i.Stage,
	}
}

type Record struct {
	Deps     []Dep     `json:"deps,omitempty"`
	Notes    []Note    `json:"notes,omitempty"`
	Comments []Comment `json:"comments,omitempty"`
	ExportIssue
}
