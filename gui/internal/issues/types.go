package issues

// Issue represents a Fabrik issue item.
type Issue struct {
	ID                 string   `json:"id"`
	Title              string   `json:"title"`
	Status             string   `json:"status"`
	Priority           int      `json:"priority"`
	Kind               string   `json:"kind"`
	Assignee           string   `json:"assignee,omitempty"`
	ParentID           string   `json:"parent_id,omitempty"`
	Labels             []string `json:"labels,omitempty"`
	Reporter           string   `json:"reporter,omitempty"`
	UpdatedAt          string   `json:"updated_at,omitempty"`
	Body               string   `json:"body,omitempty"`
	Description        string   `json:"description,omitempty"`
	Acceptance         string   `json:"acceptance,omitempty"`
	AcceptanceCriteria string   `json:"acceptance_criteria,omitempty"`
	Ready              bool     `json:"ready,omitempty"`
	StartedAt          string   `json:"started_at,omitempty"`
	ClosedAt           string   `json:"closed_at,omitempty"`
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
	ID                 string    `json:"id"`
	Title              string    `json:"title"`
	Body               string    `json:"body,omitempty"`
	Description        string    `json:"description,omitempty"`
	Acceptance         string    `json:"acceptance,omitempty"`
	AcceptanceCriteria string    `json:"acceptance_criteria,omitempty"`
	Status             string    `json:"status"`
	Priority           int       `json:"priority"`
	Kind               string    `json:"kind"`
	Assignee           string    `json:"assignee,omitempty"`
	Owner              string    `json:"owner,omitempty"`
	Parent             string    `json:"parent,omitempty"`
	ParentID           string    `json:"parent_id,omitempty"`
	Labels             []string  `json:"labels,omitempty"`
	Reporter           string    `json:"reporter,omitempty"`
	Children           []DepNode `json:"children"`
	Blocking           []DepNode `json:"blocking"`
	Ready              bool      `json:"ready,omitempty"`
	CreatedAt          string    `json:"created_at,omitempty"`
	UpdatedAt          string    `json:"updated_at,omitempty"`
	StartedAt          string    `json:"started_at,omitempty"`
	ClosedAt           string    `json:"closed_at,omitempty"`
	Dependencies       []DepNode `json:"dependencies"`
	Dependents         []DepNode `json:"dependents"`
	DependencyCount    int       `json:"dependency_count"`
	DependentCount     int       `json:"dependent_count"`
	CommentCount       int       `json:"comment_count"`
	Comments           []Comment `json:"comments"`
}

// CreateInput holds parameters for creating a Fabrik issue.
type CreateInput struct {
	Title      string   `json:"title"`
	Body       string   `json:"body"`
	Acceptance string   `json:"acceptance"`
	Kind       string   `json:"kind"`
	Priority   int      `json:"priority"`
	Status     string   `json:"status,omitempty"`
	ParentID   string   `json:"parent_id,omitempty"`
	Labels     []string `json:"labels,omitempty"`
	Reporter   string   `json:"reporter,omitempty"`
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
	ClearParent   bool      `json:"clear_parent,omitempty"`
	Labels        *[]string `json:"labels,omitempty"`
	Assignee      *string   `json:"assignee,omitempty"`
	ClearAssignee bool      `json:"clear_assignee,omitempty"`
	Reporter      *string   `json:"reporter,omitempty"`
}
