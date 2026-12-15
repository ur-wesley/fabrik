package guiapi

import (
	"context"
	"errors"

	"github.com/ur-wesley/fabrik/cli/internal/issuestore"
)

// IssueCreateInput mirrors `fabrik issue create` flags.
type IssueCreateInput struct {
	RequestKey   string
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
	Priority     int
}

// IssueUpdateInput mirrors `fabrik issue edit` flags: nil means "flag absent".
type IssueUpdateInput struct {
	Title         *string
	Body          *string
	Acceptance    *string
	Priority      *int
	Kind          *string
	Status        *string
	ParentID      *string
	Labels        *[]string
	Assignee      *string
	AssigneeType  *string
	Reporter      *string
	By            string
	ClearParent   bool
	ClearAssignee bool
	Force         bool
}

// IssueList returns the `fabrik issue list --json` payload.
func IssueList(ctx context.Context, repo string) ([]byte, error) {
	st, err := openIssueStore(ctx, repo)
	if err != nil {
		return nil, err
	}
	defer closeQuiet(st)
	issues, err := st.ListFiltered(ctx, issuestore.ListFilter{})
	if err != nil {
		return nil, issuestore.StoreErr(err)
	}
	if issues == nil {
		issues = []issuestore.Issue{}
	}
	return encode(issues)
}

// IssueReady returns the `fabrik issue ready --json` payload.
func IssueReady(ctx context.Context, repo string) ([]byte, error) {
	st, err := openIssueStore(ctx, repo)
	if err != nil {
		return nil, err
	}
	defer closeQuiet(st)
	issues, err := st.Ready(ctx)
	if err != nil {
		return nil, issuestore.StoreErr(err)
	}
	if issues == nil {
		issues = []issuestore.Issue{}
	}
	return encode(issues)
}

// IssueShow returns the `fabrik issue show <id> --json` payload.
func IssueShow(ctx context.Context, repo, id string) ([]byte, error) {
	st, err := openIssueStore(ctx, repo)
	if err != nil {
		return nil, err
	}
	defer closeQuiet(st)
	iss, err := st.Show(ctx, id)
	if err != nil {
		return nil, issueStoreErr(id, err)
	}
	return encode(iss)
}

// IssueCreate returns the `fabrik issue create ... --json` payload and runs the
// same repo snapshot export side effect.
func IssueCreate(ctx context.Context, repo string, in IssueCreateInput) ([]byte, error) {
	st, err := openIssueStore(ctx, repo)
	if err != nil {
		return nil, err
	}
	defer closeQuiet(st)
	p := in.Priority
	iss, err := st.Create(ctx, issuestore.CreateInput{
		RequestKey:   in.RequestKey,
		Title:        in.Title,
		Body:         in.Body,
		Acceptance:   in.Acceptance,
		Priority:     &p,
		Kind:         in.Kind,
		Status:       in.Status,
		ParentID:     in.ParentID,
		Labels:       in.Labels,
		Reporter:     in.Reporter,
		Assignee:     in.Assignee,
		AssigneeType: in.AssigneeType,
	})
	if err != nil {
		return nil, issueStoreErr(in.ParentID, err)
	}
	if err := publishIssueWrite(ctx, st, iss.ID); err != nil {
		return nil, err
	}
	return encode(iss)
}

// IssueMove returns the `fabrik issue move <id> <status> --json` payload.
func IssueMove(ctx context.Context, repo, id, status, by, note string, force bool) ([]byte, error) {
	st, err := openIssueStore(ctx, repo)
	if err != nil {
		return nil, err
	}
	defer closeQuiet(st)
	res, err := st.Transition(ctx, id, status, by, note, force)
	if err != nil {
		return nil, issueStoreErr(id, err)
	}
	if err := publishIssueWrite(ctx, st, res.Issue.ID); err != nil {
		return nil, err
	}
	return encode(res.Issue)
}

// IssueEdit returns the `fabrik issue edit <id> --json` payload.
func IssueEdit(ctx context.Context, repo, id string, in IssueUpdateInput) ([]byte, error) {
	st, err := openIssueStore(ctx, repo)
	if err != nil {
		return nil, err
	}
	defer closeQuiet(st)
	iss, err := st.Update(ctx, id, issuestore.UpdateInput{
		Title:         in.Title,
		Body:          in.Body,
		Acceptance:    in.Acceptance,
		Priority:      in.Priority,
		Kind:          in.Kind,
		Status:        in.Status,
		ParentID:      in.ParentID,
		Labels:        in.Labels,
		Assignee:      in.Assignee,
		AssigneeType:  in.AssigneeType,
		Reporter:      in.Reporter,
		By:            in.By,
		ClearParent:   in.ClearParent,
		ClearAssignee: in.ClearAssignee,
		Force:         in.Force,
	})
	if err != nil {
		return nil, issueStoreErr(id, err)
	}
	if err := publishIssueWrite(ctx, st, iss.ID); err != nil {
		return nil, err
	}
	return encode(iss)
}

// IssueClaim returns the `fabrik issue claim <id> --json` payload.
func IssueClaim(ctx context.Context, repo, id, by string) ([]byte, error) {
	st, err := openIssueStore(ctx, repo)
	if err != nil {
		return nil, err
	}
	defer closeQuiet(st)
	iss, err := st.Claim(ctx, id, by)
	if err != nil {
		return nil, issueStoreErr(id, err)
	}
	if err := publishIssueWrite(ctx, st, iss.ID); err != nil {
		return nil, err
	}
	return encode(iss)
}

// IssueUnclaim returns the `fabrik issue unclaim <id> --json` payload.
func IssueUnclaim(ctx context.Context, repo, id, by string, force bool) ([]byte, error) {
	st, err := openIssueStore(ctx, repo)
	if err != nil {
		return nil, err
	}
	defer closeQuiet(st)
	iss, err := st.Unclaim(ctx, id, by, force)
	if err != nil {
		return nil, issueStoreErr(id, err)
	}
	if err := publishIssueWrite(ctx, st, iss.ID); err != nil {
		return nil, err
	}
	return encode(iss)
}

// IssueClose returns the `fabrik issue close <id> --json` payload.
func IssueClose(ctx context.Context, repo, id, reason, by string, force bool) ([]byte, error) {
	st, err := openIssueStore(ctx, repo)
	if err != nil {
		return nil, err
	}
	defer closeQuiet(st)
	res, err := st.CloseIssueBy(ctx, id, reason, by, force)
	if err != nil {
		return nil, issueStoreErr(id, err)
	}
	if err := publishIssueWrite(ctx, st, res.Issue.ID); err != nil {
		return nil, err
	}
	return encode(res.Issue)
}

// IssueDep returns the `fabrik issue dep <blocked> <blocker> --json` payload.
func IssueDep(ctx context.Context, repo, blocked, blocker, kind string) ([]byte, error) {
	st, err := openIssueStore(ctx, repo)
	if err != nil {
		return nil, err
	}
	defer closeQuiet(st)
	res, err := st.Dep(ctx, blocked, blocker, kind)
	if err != nil {
		if errors.Is(err, issuestore.ErrNotFound) {
			if _, getErr := st.Get(ctx, blocked); errors.Is(getErr, issuestore.ErrNotFound) {
				return nil, issueStoreErr(blocked, getErr)
			}
			return nil, issueStoreErr(blocker, err)
		}
		return nil, issueStoreErr(blocked, err)
	}
	if !res.AlreadyExists {
		if err := publishIssueWrite(ctx, st, res.Issue.ID); err != nil {
			return nil, err
		}
	}
	return encode(res.Issue)
}

// IssueNote returns the `fabrik issue note <id> <body> --json` payload.
func IssueNote(ctx context.Context, repo, id, body string) ([]byte, error) {
	st, err := openIssueStore(ctx, repo)
	if err != nil {
		return nil, err
	}
	defer closeQuiet(st)
	note, err := st.Note(ctx, id, body)
	if err != nil {
		return nil, issueStoreErr(id, err)
	}
	if err := publishIssueNote(ctx, st, id); err != nil {
		return nil, err
	}
	return encode(note)
}

// IssueAssign returns the `fabrik issue assign <id> <assignee> --json` payload.
func IssueAssign(ctx context.Context, repo, id, assigneeType, assignee, by string) ([]byte, error) {
	st, err := openIssueStore(ctx, repo)
	if err != nil {
		return nil, err
	}
	defer closeQuiet(st)
	iss, err := st.Assign(ctx, id, assigneeType, assignee, by)
	if err != nil {
		return nil, issueStoreErr(id, err)
	}
	if err := publishIssueWrite(ctx, st, iss.ID); err != nil {
		return nil, err
	}
	return encode(iss)
}

// IssueComment returns the `fabrik issue comment <id> <body> --json` payload.
func IssueComment(
	ctx context.Context, repo, id, body string, isNote bool,
	authorType, authorID, authorName string,
) ([]byte, error) {
	st, err := openIssueStore(ctx, repo)
	if err != nil {
		return nil, err
	}
	defer closeQuiet(st)
	c, err := st.AddComment(ctx, id, issuestore.CommentInput{
		Body:       body,
		IsNote:     isNote,
		AuthorType: authorType,
		AuthorID:   authorID,
		AuthorName: authorName,
	})
	if err != nil {
		return nil, issueStoreErr(id, err)
	}
	if err := publishIssueWrite(ctx, st, id); err != nil {
		return nil, err
	}
	return encode(c)
}
