package issues

// Issue represents a Fabrik issue item.
type Issue struct {
	Reporter           string   `json:"reporter,omitempty"`
	UpdatedAt          string   `json:"updated_at,omitempty"`
	Status             string   `json:"status"`
	ClosedAt           string   `json:"closed_at,omitempty"`
	Kind               string   `json:"kind"`
	Assignee           string   `json:"assignee,omitempty"`
	ParentID           string   `json:"parent_id,omitempty"`
	StartedAt          string   `json:"started_at,omitempty"`
	Title              string   `json:"title"`
	Body               string   `json:"body,omitempty"`
	ID                 string   `json:"id"`
	Description        string   `json:"description,omitempty"`
	Acceptance         string   `json:"acceptance,omitempty"`
	AcceptanceCriteria string   `json:"acceptance_criteria,omitempty"`
	Labels             []string `json:"labels,omitempty"`
	Priority           int      `json:"priority"`
	Ready              bool     `json:"ready,omitempty"`
}

// DepNode represents a dependency relationship.
type DepNode struct {
	ID       string `json:"id"`
	Title    string `json:"title"`
	Status   string `json:"status,omitempty"`
	Priority *int   `json:"priority,omitempty"`
	Kind     string `json:"kind,omitempty"`
	DepType  string `json:"dep_type,omitempty"`
}

// Comment represents a comment on an issue.
type Comment struct {
	Author    string `json:"author,omitempty"`
	Body      string `json:"body"`
	CreatedAt string `json:"created_at,omitempty"`
}

// IssueDetail represents the full details of an issue.
type IssueDetail struct {
	ClosedAt           string    `json:"closed_at,omitempty"`
	Assignee           string    `json:"assignee,omitempty"`
	Body               string    `json:"body,omitempty"`
	Description        string    `json:"description,omitempty"`
	Reporter           string    `json:"reporter,omitempty"`
	AcceptanceCriteria string    `json:"acceptance_criteria,omitempty"`
	Status             string    `json:"status"`
	ID                 string    `json:"id"`
	Kind               string    `json:"kind"`
	CreatedAt          string    `json:"created_at,omitempty"`
	Owner              string    `json:"owner,omitempty"`
	Parent             string    `json:"parent,omitempty"`
	Title              string    `json:"title"`
	ParentID           string    `json:"parent_id,omitempty"`
	Acceptance         string    `json:"acceptance,omitempty"`
	StartedAt          string    `json:"started_at,omitempty"`
	UpdatedAt          string    `json:"updated_at,omitempty"`
	Dependents         []DepNode `json:"dependents"`
	Blocking           []DepNode `json:"blocking"`
	Children           []DepNode `json:"children"`
	Dependencies       []DepNode `json:"dependencies"`
	Labels             []string  `json:"labels,omitempty"`
	Comments           []Comment `json:"comments"`
	Priority           int       `json:"priority"`
	DependencyCount    int       `json:"dependency_count"`
	DependentCount     int       `json:"dependent_count"`
	CommentCount       int       `json:"comment_count"`
	Ready              bool      `json:"ready,omitempty"`
}

// CreateInput holds parameters for creating a Fabrik issue.
type CreateInput struct {
	Title      string   `json:"title"`
	Body       string   `json:"body"`
	Acceptance string   `json:"acceptance"`
	Kind       string   `json:"kind"`
	Status     string   `json:"status,omitempty"`
	ParentID   string   `json:"parent_id,omitempty"`
	Reporter   string   `json:"reporter,omitempty"`
	Labels     []string `json:"labels,omitempty"`
	Priority   int      `json:"priority"`
}

// UpdateInput holds partial updates for an existing Fabrik issue.
type UpdateInput struct {
	Title         *string   `json:"title,omitempty"`
	Body          *string   `json:"body,omitempty"`
	Acceptance    *string   `json:"acceptance,omitempty"`
	Priority      *int      `json:"priority,omitempty"`
	Kind          *string   `json:"kind,omitempty"`
	Status        *string   `json:"status,omitempty"`
	ParentID      *string   `json:"parent_id,omitempty"`
	Labels        *[]string `json:"labels,omitempty"`
	Assignee      *string   `json:"assignee,omitempty"`
	Reporter      *string   `json:"reporter,omitempty"`
	ClearParent   bool      `json:"clear_parent,omitempty"`
	ClearAssignee bool      `json:"clear_assignee,omitempty"`
}
