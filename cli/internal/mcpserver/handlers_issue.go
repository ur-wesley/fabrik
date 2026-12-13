package mcpserver

import (
	"context"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
	"github.com/ur-wesley/fabrik/cli/internal/issuestore"
)

type projectPathIn struct {
	ProjectPath *string `json:"project_path,omitempty"`
}

type issueShowIn struct {
	ProjectPath *string `json:"project_path,omitempty"`
	ID          string  `json:"id"`
}

type issueClaimIn struct {
	Actor       *string `json:"actor,omitempty"`
	ProjectPath *string `json:"project_path,omitempty"`
	ID          string  `json:"id,omitempty"`
}

type issueCloseIn struct {
	Reason      *string `json:"reason,omitempty"`
	Force       *bool   `json:"force,omitempty"`
	ProjectPath *string `json:"project_path,omitempty"`
	ID          string  `json:"id"`
}

type issueTransitionIn struct {
	Note        *string `json:"note,omitempty"`
	Actor       *string `json:"actor,omitempty"`
	Force       *bool   `json:"force,omitempty"`
	ProjectPath *string `json:"project_path,omitempty"`
	ID          string  `json:"id"`
	Status      string  `json:"status"`
}

type issueUpdateIn struct {
	ClearParent   *bool     `json:"clear_parent,omitempty"`
	Labels        *[]string `json:"labels,omitempty"`
	Body          *string   `json:"body,omitempty"`
	Acceptance    *string   `json:"acceptance,omitempty"`
	Priority      *int      `json:"priority,omitempty"`
	Kind          *string   `json:"kind,omitempty"`
	Title         *string   `json:"title,omitempty"`
	Status        *string   `json:"status,omitempty"`
	ProjectPath   *string   `json:"project_path,omitempty"`
	ParentID      *string   `json:"parent_id,omitempty"`
	Assignee      *string   `json:"assignee,omitempty"`
	ClearAssignee *bool     `json:"clear_assignee,omitempty"`
	Reporter      *string   `json:"reporter,omitempty"`
	Actor         *string   `json:"actor,omitempty"`
	Force         *bool     `json:"force,omitempty"`
	ID            string    `json:"id"`
}

type issueListIn struct {
	Status      *string `json:"status,omitempty"`
	Kind        *string `json:"kind,omitempty"`
	Label       *string `json:"label,omitempty"`
	ParentID    *string `json:"parent_id,omitempty"`
	Assignee    *string `json:"assignee,omitempty"`
	Tier        *string `json:"tier,omitempty"`
	ProjectPath *string `json:"project_path,omitempty"`
}

type issueReadyIn struct {
	ProjectPath *string `json:"project_path,omitempty"`
}

// issueSlimListOut wraps slice results so the MCP outputSchema is
// type object (strict clients reject top-level array output schemas).
type issueSlimListOut struct {
	Issues []issuestore.IssueSlim `json:"issues"`
	Count  int                    `json:"count"`
}

type issueCreateIn struct {
	Body        *string  `json:"body,omitempty"`
	Acceptance  *string  `json:"acceptance,omitempty"`
	Priority    *int     `json:"priority,omitempty"`
	Kind        *string  `json:"kind,omitempty"`
	Status      *string  `json:"status,omitempty"`
	ParentID    *string  `json:"parent_id,omitempty"`
	Reporter    *string  `json:"reporter,omitempty"`
	ProjectPath *string  `json:"project_path,omitempty"`
	Title       string   `json:"title"`
	Labels      []string `json:"labels,omitempty"`
}

type issueDepIn struct {
	Kind        *string `json:"kind,omitempty"`
	ProjectPath *string `json:"project_path,omitempty"`
	BlockedID   string  `json:"blocked_id"`
	BlockerID   string  `json:"blocker_id"`
}

type issueNoteIn struct {
	ProjectPath *string `json:"project_path,omitempty"`
	IssueID     string  `json:"issue_id"`
	Body        string  `json:"body"`
}

type issueAssignIn struct {
	ProjectPath  *string `json:"project_path,omitempty"`
	AssigneeType *string `json:"assignee_type,omitempty"`
	Actor        *string `json:"actor,omitempty"`
	ID           string  `json:"id"`
	Assignee     string  `json:"assignee"`
}

type issueCommentIn struct {
	ProjectPath *string `json:"project_path,omitempty"`
	IsNote      *bool   `json:"is_note,omitempty"`
	AuthorType  *string `json:"author_type,omitempty"`
	AuthorID    *string `json:"author_id,omitempty"`
	AuthorName  *string `json:"author_name,omitempty"`
	IssueID     string  `json:"issue_id"`
	Body        string  `json:"body"`
}

func handleIssueReady(ctx context.Context,
	_ *mcp.CallToolRequest, in issueReadyIn) (*mcp.CallToolResult, issueSlimListOut, error) {
	st, err := openIssueStore(ctx, strVal(in.ProjectPath))
	if err != nil {
		return nil, issueSlimListOut{}, err
	}
	defer closeQuiet(st)
	issues, err := st.Ready(ctx)
	if err != nil {
		return nil, issueSlimListOut{}, mapStoreErr(err)
	}
	if issues == nil {
		return nil, issueSlimListOut{Issues: []issuestore.IssueSlim{}}, nil
	}
	slim := issuestore.SlimIssues(issues)
	return nil, issueSlimListOut{Issues: slim, Count: len(slim)}, nil
}

func handleIssueShow(ctx context.Context,
	_ *mcp.CallToolRequest, in issueShowIn) (*mcp.CallToolResult, issuestore.Issue, error) {
	st, err := openIssueStore(ctx, strVal(in.ProjectPath))
	if err != nil {
		return nil, issuestore.Issue{}, err
	}
	defer closeQuiet(st)
	iss, err := st.Show(ctx, in.ID)
	if err != nil {
		return nil, issuestore.Issue{}, mapStoreErr(err)
	}
	return nil, iss, nil
}

func handleIssueClaim(ctx context.Context,
	req *mcp.CallToolRequest, in issueClaimIn) (*mcp.CallToolResult, issuestore.Issue, error) {
	by := strVal(in.Actor)
	if by == "" {
		by = actorFrom(req)
	}
	st, err := openIssueStore(ctx, strVal(in.ProjectPath))
	if err != nil {
		return nil, issuestore.Issue{}, err
	}
	defer closeQuiet(st)
	iss, err := st.Claim(ctx, in.ID, by)
	if err != nil {
		return nil, issuestore.Issue{}, mapStoreErr(err)
	}
	if err := afterIssueWrite(ctx, st, iss.ID, true); err != nil {
		return nil, issuestore.Issue{}, err
	}
	return nil, iss, nil
}

func handleIssueClose(ctx context.Context,
	req *mcp.CallToolRequest, in issueCloseIn) (*mcp.CallToolResult, issuestore.Issue, error) {
	force := in.Force != nil && *in.Force
	st, err := openIssueStore(ctx, strVal(in.ProjectPath))
	if err != nil {
		return nil, issuestore.Issue{}, err
	}
	defer closeQuiet(st)
	res, err := st.CloseIssueBy(ctx, in.ID, strVal(in.Reason), actorFrom(req), force)
	if err != nil {
		return nil, issuestore.Issue{}, mapStoreErr(err)
	}
	if err := afterIssueWrite(ctx, st, res.Issue.ID, true); err != nil {
		return nil, issuestore.Issue{}, err
	}
	return nil, res.Issue, nil
}

func handleIssueTransition(ctx context.Context,
	req *mcp.CallToolRequest, in issueTransitionIn) (*mcp.CallToolResult, issuestore.Issue, error) {
	by := strVal(in.Actor)
	if by == "" {
		by = actorFrom(req)
	}
	force := in.Force != nil && *in.Force
	st, err := openIssueStore(ctx, strVal(in.ProjectPath))
	if err != nil {
		return nil, issuestore.Issue{}, err
	}
	defer closeQuiet(st)
	res, err := st.Transition(ctx, in.ID, in.Status, by, strVal(in.Note), force)
	if err != nil {
		return nil, issuestore.Issue{}, mapStoreErr(err)
	}
	if err := afterIssueWrite(ctx, st, res.Issue.ID, true); err != nil {
		return nil, issuestore.Issue{}, err
	}
	return nil, res.Issue, nil
}

func handleIssueUpdate(ctx context.Context,
	req *mcp.CallToolRequest, in issueUpdateIn) (*mcp.CallToolResult, issuestore.Issue, error) {
	by := strVal(in.Actor)
	if by == "" {
		by = actorFrom(req)
	}
	st, err := openIssueStore(ctx, strVal(in.ProjectPath))
	if err != nil {
		return nil, issuestore.Issue{}, err
	}
	defer closeQuiet(st)
	iss, err := st.Update(ctx, in.ID, issuestore.UpdateInput{
		Title:         in.Title,
		Body:          in.Body,
		Acceptance:    in.Acceptance,
		Priority:      in.Priority,
		Kind:          in.Kind,
		Status:        in.Status,
		ParentID:      in.ParentID,
		ClearParent:   in.ClearParent != nil && *in.ClearParent,
		Labels:        in.Labels,
		Assignee:      in.Assignee,
		ClearAssignee: in.ClearAssignee != nil && *in.ClearAssignee,
		Reporter:      in.Reporter,
		By:            by,
		Force:         in.Force != nil && *in.Force,
	})
	if err != nil {
		return nil, issuestore.Issue{}, mapStoreErr(err)
	}
	if err := afterIssueWrite(ctx, st, iss.ID, true); err != nil {
		return nil, issuestore.Issue{}, err
	}
	return nil, iss, nil
}

func handleIssueList(ctx context.Context,
	_ *mcp.CallToolRequest, in issueListIn) (*mcp.CallToolResult, issueSlimListOut, error) {
	st, err := openIssueStore(ctx, strVal(in.ProjectPath))
	if err != nil {
		return nil, issueSlimListOut{}, err
	}
	defer closeQuiet(st)
	issues, err := st.ListFiltered(ctx, issuestore.ListFilter{
		Status:   strVal(in.Status),
		Kind:     strVal(in.Kind),
		Label:    strVal(in.Label),
		ParentID: strVal(in.ParentID),
		Assignee: strVal(in.Assignee),
		Tier:     strVal(in.Tier),
	})
	if err != nil {
		return nil, issueSlimListOut{}, mapStoreErr(err)
	}
	if issues == nil {
		return nil, issueSlimListOut{Issues: []issuestore.IssueSlim{}}, nil
	}
	slim := issuestore.SlimIssues(issues)
	return nil, issueSlimListOut{Issues: slim, Count: len(slim)}, nil
}

func handleIssueCreate(ctx context.Context,
	_ *mcp.CallToolRequest, in issueCreateIn) (*mcp.CallToolResult, issuestore.Issue, error) {
	st, err := openIssueStore(ctx, strVal(in.ProjectPath))
	if err != nil {
		return nil, issuestore.Issue{}, err
	}
	defer closeQuiet(st)
	cfg := sessionConfigOrEnv(ctx)
	key := ""
	if cfg.RawTools == "chat" && cfg.SessionID != "" {
		mid, _, e := canvasstore.LastChatRequest(ctx, cfg.SessionID)
		if e != nil {
			return nil, issuestore.Issue{}, e
		}
		if mid != "" {
			key = cfg.SessionID + "/" + mid + "/" + strings.TrimSpace(in.Title)
		}
	}
	iss, err := st.Create(ctx, issuestore.CreateInput{
		RequestKey: key,
		Title:      in.Title,
		Body:       strVal(in.Body),
		Acceptance: strVal(in.Acceptance),
		Priority:   in.Priority,
		Kind:       strVal(in.Kind),
		Status:     strVal(in.Status),
		ParentID:   strVal(in.ParentID),
		Labels:     in.Labels,
		Reporter:   strVal(in.Reporter),
	})
	if err != nil {
		return nil, issuestore.Issue{}, mapStoreErr(err)
	}
	if key != "" {
		if e := canvasstore.LinkChatIssue(ctx, cfg.SessionID, iss.ID); e != nil {
			return nil, issuestore.Issue{}, e
		}
	}
	if err := afterIssueWrite(ctx, st, iss.ID, true); err != nil {
		return nil, issuestore.Issue{}, err
	}
	return nil, iss, nil
}

func handleIssueDep(ctx context.Context,
	_ *mcp.CallToolRequest, in issueDepIn) (*mcp.CallToolResult, issuestore.DepResult, error) {
	kind := strVal(in.Kind)
	if kind == "" {
		kind = "blocks"
	}
	st, err := openIssueStore(ctx, strVal(in.ProjectPath))
	if err != nil {
		return nil, issuestore.DepResult{}, err
	}
	defer closeQuiet(st)
	res, err := st.Dep(ctx, in.BlockedID, in.BlockerID, kind)
	if err != nil {
		return nil, issuestore.DepResult{}, mapStoreErr(err)
	}
	if err := afterIssueWrite(ctx, st, res.Issue.ID, !res.AlreadyExists); err != nil {
		return nil, issuestore.DepResult{}, err
	}
	return nil, res, nil
}

func handleIssueNote(ctx context.Context,
	_ *mcp.CallToolRequest, in issueNoteIn) (*mcp.CallToolResult, issuestore.Note, error) {
	st, err := openIssueStore(ctx, strVal(in.ProjectPath))
	if err != nil {
		return nil, issuestore.Note{}, err
	}
	defer closeQuiet(st)
	note, err := st.Note(ctx, in.IssueID, in.Body)
	if err != nil {
		return nil, issuestore.Note{}, mapStoreErr(err)
	}
	if err := afterIssueWrite(ctx, st, in.IssueID, true); err != nil {
		return nil, issuestore.Note{}, err
	}
	return nil, note, nil
}

func handleIssueAssign(ctx context.Context,
	req *mcp.CallToolRequest, in issueAssignIn) (*mcp.CallToolResult, issuestore.Issue, error) {
	by := strVal(in.Actor)
	if by == "" {
		by = actorFrom(req)
	}
	st, err := openIssueStore(ctx, strVal(in.ProjectPath))
	if err != nil {
		return nil, issuestore.Issue{}, err
	}
	defer closeQuiet(st)
	iss, err := st.Assign(ctx, in.ID, strVal(in.AssigneeType), in.Assignee, by)
	if err != nil {
		return nil, issuestore.Issue{}, mapStoreErr(err)
	}
	if err := afterIssueWrite(ctx, st, iss.ID, true); err != nil {
		return nil, issuestore.Issue{}, err
	}
	return nil, iss, nil
}

func handleIssueComment(ctx context.Context,
	_ *mcp.CallToolRequest, in issueCommentIn) (*mcp.CallToolResult, issuestore.Comment, error) {
	isNote := in.IsNote != nil && *in.IsNote
	st, err := openIssueStore(ctx, strVal(in.ProjectPath))
	if err != nil {
		return nil, issuestore.Comment{}, err
	}
	defer closeQuiet(st)
	c, err := st.AddComment(ctx, in.IssueID, issuestore.CommentInput{
		Body: bodyStr(in.Body), IsNote: isNote,
		AuthorType: strVal(in.AuthorType), AuthorID: strVal(in.AuthorID), AuthorName: strVal(in.AuthorName),
	})
	if err != nil {
		return nil, issuestore.Comment{}, mapStoreErr(err)
	}
	if err := afterIssueWrite(ctx, st, in.IssueID, true); err != nil {
		return nil, issuestore.Comment{}, err
	}
	return nil, c, nil
}

func bodyStr(s string) string { return s }
