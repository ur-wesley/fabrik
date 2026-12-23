package main

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/ur-wesley/fabrik/cli/canvasapi"
	"github.com/ur-wesley/fabrik/gui/internal/remoteserver"
)

var (
	// errNoRepo means the owning project has no repo path (a virtual project), so no shared folder can contain it.
	errNoRepo = errors.New("project has no repo path")
	// errGlobalWorkflow means the workflow has no project. It is global and carries no repo path.
	errGlobalWorkflow = fmt.Errorf("workflow is global and has no project: %w", remoteserver.ErrGlobalResource)
)

// accessResolver maps a (kind, id) pair to the absolute repo path of the project that owns it. It reads the
// store on every call: there is no cache, because moves, links and unlinks would leave cached paths stale.
type accessResolver struct {
	core *coreServices
}

func newAccessResolver(core *coreServices) accessResolver {
	return accessResolver{core: core}
}

// RepoFor returns the owning project's absolute, cleaned repo path. Every failure is an error, so the
// caller denies the request (fail-closed).
func (r accessResolver) RepoFor(kind remoteserver.ResourceKind, id string) (string, error) {
	switch kind {
	case remoteserver.ResPath:
		return cleanRepoPath(id)
	case remoteserver.ResProject:
		p, err := canvasapi.GetProject(id)
		if err != nil {
			return "", err
		}
		return projectRepo(p.RepoPath)
	case remoteserver.ResBoard:
		b, err := canvasapi.GetBoard(id)
		if err != nil {
			return "", err
		}
		return projectRepoByID(b.ProjectID)
	case remoteserver.ResThought:
		th, err := canvasapi.GetThought(id)
		if err != nil {
			return "", err
		}
		return boardRepo(th.BoardID)
	case remoteserver.ResBranch:
		br, err := canvasapi.GetBranch(id)
		if err != nil {
			return "", err
		}
		return boardRepo(br.BoardID)
	case remoteserver.ResEdge:
		e, err := canvasapi.GetEdge(id)
		if err != nil {
			return "", err
		}
		return boardRepo(e.BoardID)
	case remoteserver.ResChatSession:
		if r.core == nil || r.core.t3 == nil {
			return "", errors.New("t3 engine not available")
		}
		if store := r.core.t3.MetaStore(); store != nil {
			if meta, err := store.Get(id); err == nil {
				if strings.TrimSpace(meta.RepoPath) != "" {
					return cleanRepoPath(meta.RepoPath)
				}
				if strings.TrimSpace(meta.BoardID) != "" {
					return boardRepo(meta.BoardID)
				}
			}
		}
		sess, err := r.core.t3.GetSession(context.Background(), id)
		if err != nil {
			return "", err
		}
		if sess != nil {
			if strings.TrimSpace(sess.BoardID) != "" {
				return boardRepo(sess.BoardID)
			}
			if strings.TrimSpace(sess.WorktreePath) != "" {
				return cleanRepoPath(sess.WorktreePath)
			}
		}
		return "", fmt.Errorf("chat session %s has no repo or board; denied", id)
	case remoteserver.ResQueueJob:
		j, err := canvasapi.GetQueueJob(id)
		if err != nil {
			return "", err
		}
		return boardScopedRepo(kind, id, j.BoardID, j.RepoPath)
	case remoteserver.ResDropItem:
		d, err := canvasapi.GetDropItem(id)
		if err != nil {
			return "", err
		}
		return projectRepoByID(d.ProjectID)
	case remoteserver.ResOutcome:
		o, err := canvasapi.GetOutcome(id)
		if err != nil {
			return "", err
		}
		return boardRepo(o.BoardID)
	case remoteserver.ResImproveItem:
		it, err := canvasapi.GetImproveItem(id)
		if err != nil {
			return "", err
		}
		return boardScopedRepo(kind, id, it.BoardID, it.RepoPath)
	case remoteserver.ResWorkflow:
		w, err := canvasapi.GetWorkflow(id)
		if err != nil {
			return "", err
		}
		return workflowRepo(w.ProjectID)
	case remoteserver.ResWorkflowRun:
		run, err := canvasapi.GetWorkflowRun(id)
		if err != nil {
			return "", err
		}
		if run.RepoPath != "" {
			return cleanRepoPath(run.RepoPath)
		}
		w, err := canvasapi.GetWorkflow(run.WorkflowID)
		if err != nil {
			return "", err
		}
		return workflowRepo(w.ProjectID)
	case remoteserver.ResChangeSet:
		// A change set carries neither a repo path nor a project id, so no owner can be named. Denied.
		if _, err := canvasapi.GetChangeSet(id); err != nil {
			return "", err
		}
		return "", fmt.Errorf("change set %s carries no repo path or project; denied", id)
	case remoteserver.ResTerminalSession:
		if r.core == nil || r.core.terminals == nil {
			return "", errors.New("terminal manager not configured")
		}
		info, err := r.core.terminals.Info(id)
		if err != nil {
			return "", err
		}
		return cleanRepoPath(info.RepoPath)
	case remoteserver.ResWikiRun:
		// Only a build that is still running resolves. An unknown or finished run has no repo, so it is denied.
		repo, ok := canvasapi.WikiBuildRepo(id)
		if !ok {
			return "", fmt.Errorf("wiki run %s is not running; denied", id)
		}
		return cleanRepoPath(repo)
	default:
		return "", fmt.Errorf("unknown resource kind %q", kind)
	}
}

// projectRepo returns the cleaned repo path of a project's optional repo path.
func projectRepo(repoPath *string) (string, error) {
	if repoPath == nil {
		return "", errNoRepo
	}
	return cleanRepoPath(*repoPath)
}

// projectRepoByID resolves the repo path of the project with the given id.
func projectRepoByID(projectID string) (string, error) {
	p, err := canvasapi.GetProject(projectID)
	if err != nil {
		return "", err
	}
	return projectRepo(p.RepoPath)
}

// boardRepo resolves the repo path of the project that owns a board.
func boardRepo(boardID string) (string, error) {
	b, err := canvasapi.GetBoard(boardID)
	if err != nil {
		return "", err
	}
	return projectRepoByID(b.ProjectID)
}

// boardScopedRepo resolves a row that executes in its own RepoPath and belongs to a board (queue jobs, improve
// items). A non-empty RepoPath is the answer. When the board's project has a repo that differs from it, the row
// is denied. Only a row without a RepoPath falls back to its board's project repo.
func boardScopedRepo(kind remoteserver.ResourceKind, id, boardID, repoPath string) (string, error) {
	if repoPath == "" {
		if boardID == "" {
			return "", fmt.Errorf("%s %s has no board or repo path; denied", kind, id)
		}
		return boardRepo(boardID)
	}
	rowPath, err := cleanRepoPath(repoPath)
	if err != nil {
		return "", err
	}
	if boardID == "" {
		return rowPath, nil
	}
	boardPath, err := boardRepo(boardID)
	switch {
	case errors.Is(err, errNoRepo):
		return rowPath, nil
	case err != nil:
		return "", fmt.Errorf("%s %s: board project cannot be verified: %w", kind, id, err)
	case sameRepoPath(boardPath, rowPath):
		return rowPath, nil
	default:
		return "", fmt.Errorf("%s %s runs in %s but its board belongs to %s; denied", kind, id, rowPath, boardPath)
	}
}

// sameRepoPath compares two cleaned paths. Windows paths compare case-insensitively.
func sameRepoPath(a, b string) bool {
	if runtime.GOOS == "windows" {
		return strings.EqualFold(a, b)
	}
	return a == b
}

// workflowRepo resolves a workflow's project. A workflow without a project is global, so it returns
// errGlobalWorkflow with no path.
func workflowRepo(projectID *string) (string, error) {
	if projectID == nil || *projectID == "" {
		return "", errGlobalWorkflow
	}
	return projectRepoByID(*projectID)
}

// cleanRepoPath requires an absolute path and returns it cleaned.
func cleanRepoPath(p string) (string, error) {
	if strings.TrimSpace(p) == "" {
		return "", errNoRepo
	}
	if !filepath.IsAbs(p) {
		return "", fmt.Errorf("repo path %q is not absolute; denied", p)
	}
	return filepath.Clean(p), nil
}
