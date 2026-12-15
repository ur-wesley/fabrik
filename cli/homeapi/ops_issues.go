package homeapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/ur-wesley/fabrik/cli/internal/export"
	"github.com/ur-wesley/fabrik/cli/internal/issuestore"
	"github.com/ur-wesley/fabrik/cli/internal/store"
)

type issueListArgs struct {
	Repo   string `json:"repo"`
	Status string `json:"status"`
}

type issueCreateArgs struct {
	Priority *int   `json:"priority"`
	Repo     string `json:"repo"`
	Title    string `json:"title"`
	Body     string `json:"body"`
}

func registerIssues(r *Registry) {
	r.Register(Op{
		Namespace: "issues", Name: "list",
		Signature: "list(args: {repo: string; status?: string}): Issue[]",
		Doc:       "list issues in a repo (repo must be an existing directory)", Risk: RiskRead,
		Validate: func(raw json.RawMessage) error {
			var a issueListArgs
			if err := decodeArgs(raw, &a); err != nil {
				return err
			}
			return checkIssueRepo(a.Repo)
		},
		Run: func(ctx context.Context, args json.RawMessage) (any, *OpCall, error) {
			var a issueListArgs
			if err := decodeArgs(args, &a); err != nil {
				return nil, nil, err
			}
			return withIssueStore(ctx, a.Repo, func(ctx context.Context, store *issuestore.Store) (any, *OpCall, error) {
				issues, err := store.ListFiltered(ctx, issuestore.ListFilter{Status: a.Status})
				if err != nil {
					return nil, nil, err
				}
				if issues == nil {
					issues = []issuestore.Issue{}
				}
				return issues, nil, nil
			})
		},
	})

	r.Register(Op{
		Namespace: "issues", Name: "create",
		Signature: "create(args: {repo: string; title: string; body?: string; priority?: number}): Issue",
		Doc:       "create an issue in a repo (repo must be an existing directory)", Risk: RiskAdditive,
		Validate: func(raw json.RawMessage) error {
			var a issueCreateArgs
			if err := decodeArgs(raw, &a); err != nil {
				return err
			}
			if strings.TrimSpace(a.Title) == "" {
				return errors.New("title is required")
			}
			return checkIssueRepo(a.Repo)
		},
		Summarize: func(raw json.RawMessage) string {
			var a issueCreateArgs
			if decodeArgs(raw, &a) != nil {
				return "Issues › create"
			}
			return fmt.Sprintf("Issues › create %q", a.Title)
		},
		Run: func(ctx context.Context, args json.RawMessage) (any, *OpCall, error) {
			var a issueCreateArgs
			if err := decodeArgs(args, &a); err != nil {
				return nil, nil, err
			}
			if strings.TrimSpace(a.Title) == "" {
				return nil, nil, errors.New("title is required")
			}
			return withIssueStore(ctx, a.Repo, func(ctx context.Context, store *issuestore.Store) (any, *OpCall, error) {
				created, err := store.Create(ctx, issuestore.CreateInput{Title: a.Title, Body: a.Body, Priority: a.Priority})
				if err != nil {
					return nil, nil, err
				}
				if perr := export.PublishAfterSave(ctx, store, created.ID, "write"); perr != nil {
					return nil, nil, perr
				}
				return created, nil, nil
			})
		},
	})
}

// withIssueStore opens the issue store of an initialised repo, runs fn, and
// closes it, folding a close failure into the returned error when fn
// succeeded.
func withIssueStore(
	ctx context.Context,
	repo string,
	fn func(ctx context.Context, store *issuestore.Store) (any, *OpCall, error),
) (result any, undo *OpCall, err error) {
	store, err := openIssueRepo(ctx, repo)
	if err != nil {
		return nil, nil, err
	}
	defer func() {
		if cerr := store.Close(); cerr != nil && err == nil {
			err = cerr
		}
	}()
	return fn(ctx, store)
}

// checkIssueRepo requires repo to be an existing directory that already has a
// Fabrik issue store. It never creates anything.
func checkIssueRepo(repo string) error {
	if strings.TrimSpace(repo) == "" {
		return errors.New("repo is required")
	}
	info, err := os.Stat(repo)
	if err != nil || !info.IsDir() {
		return fmt.Errorf("repo is not an existing directory: %s", repo)
	}
	if _, err := os.Stat(store.IssuesDBPath(repo)); err != nil {
		return errors.New(`repo has no Fabrik issue store (run "fabrik init" there)`)
	}
	return nil
}

// openIssueRepo opens the issue store of an already-initialised repo.
func openIssueRepo(ctx context.Context, repo string) (*issuestore.Store, error) {
	if err := checkIssueRepo(repo); err != nil {
		return nil, err
	}
	return issuestore.Open(ctx, repo)
}
