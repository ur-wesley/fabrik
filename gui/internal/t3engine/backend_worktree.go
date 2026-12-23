package t3engine

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/google/uuid"
	"github.com/ur-wesley/fabrik/cli/canvasapi"
)

type threadContext struct {
	shell ThreadShell
	meta  *ThreadMeta
	repo  string
}

func (b *Backend) threadContext(ctx context.Context, threadID string) (threadContext, error) {
	tid := strings.TrimSpace(threadID)
	if tid == "" {
		return threadContext{}, errors.New("t3engine: thread id is required")
	}
	proj, err := b.getExtendedProjection(ctx, tid)
	if err != nil {
		return threadContext{}, err
	}
	meta, merr := b.getMeta(tid)
	if merr != nil {
		return threadContext{}, merr
	}
	repo := ""
	if meta != nil {
		repo = strings.TrimSpace(meta.RepoPath)
	}
	if repo == "" && strings.TrimSpace(proj.Thread.ProjectID) != "" {
		if snap, serr := b.shellSnapshot(ctx); serr == nil {
			for _, p := range snap.Projects {
				if p.ID == proj.Thread.ProjectID && strings.TrimSpace(p.WorkspaceRoot) != "" {
					repo = strings.TrimSpace(p.WorkspaceRoot)
					break
				}
			}
		}
	}
	if repo == "" && meta != nil && strings.TrimSpace(meta.BoardID) != "" && b.cfg.ResolveBoardRepo != nil {
		if resolved, rerr := b.cfg.ResolveBoardRepo(meta.BoardID); rerr == nil {
			repo = strings.TrimSpace(resolved)
		}
	}
	return threadContext{shell: proj.Thread, meta: meta, repo: repo}, nil
}

func (b *Backend) threadWorkingDir(ctx context.Context, threadID string) (string, error) {
	tc, err := b.threadContext(ctx, threadID)
	if err != nil {
		return "", err
	}
	if wt := strings.TrimSpace(tc.shell.WorktreePath); wt != "" {
		return wt, nil
	}
	if tc.repo != "" {
		return tc.repo, nil
	}
	return "", fmt.Errorf("t3engine: thread %q has no working directory", threadID)
}

func sanitizeBranchSlug(raw string) string {
	s := strings.ToLower(strings.TrimSpace(raw))
	if s == "" {
		return "chat"
	}
	var b strings.Builder
	prevDash := false
	for _, r := range s {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
			prevDash = false
		} else if !prevDash {
			b.WriteByte('-')
			prevDash = true
		}
	}
	out := strings.Trim(b.String(), "-")
	if out == "" {
		return "chat"
	}
	if len(out) > 48 {
		out = strings.Trim(out[:48], "-")
	}
	if out == "" {
		return "chat"
	}
	return out
}

func shortThreadID(threadID string) string {
	clean := strings.TrimSpace(threadID)
	for _, prefix := range []string{"cas-", "ccm-", "ccq-"} {
		clean = strings.TrimPrefix(clean, prefix)
	}
	clean = strings.ReplaceAll(clean, "-", "")
	if len(clean) > 8 {
		return clean[:8]
	}
	if clean == "" {
		return "thread"
	}
	return clean
}

type vcsStatusResult struct {
	IsRepo                bool   `json:"isRepo"`
	RefName               string `json:"refName"`
	HasWorkingTreeChanges bool   `json:"hasWorkingTreeChanges"`
	AheadCount            int    `json:"aheadCount"`
	BehindCount           int    `json:"behindCount"`
	WorkingTree           struct {
		FileCount int               `json:"fileCount"`
		Files     []json.RawMessage `json:"files"`
	} `json:"workingTree"`
	BranchChanges struct {
		BaseRef string `json:"baseRef"`
	} `json:"branchChanges"`
}

func (b *Backend) vcsStatus(ctx context.Context, cwd string) (vcsStatusResult, error) {
	var out vcsStatusResult
	err := b.rpcCall(ctx, MethodVCSRefreshStatus,
		map[string]any{"cwd": cwd, "localOnly": true}, &out)
	return out, err
}

// CreateWorktree creates a git worktree for threadID on a Fabrik chat branch
// and binds the thread to it.
func (b *Backend) CreateWorktree(
	ctx context.Context,
	threadID, branchSlug string,
) (*canvasapi.ThreadWorktreeInfo, error) {
	tid := strings.TrimSpace(threadID)
	if tid == "" {
		return nil, errors.New("t3engine: thread id is required")
	}
	tc, err := b.threadContext(ctx, tid)
	if err != nil {
		return nil, err
	}
	repo := strings.TrimSpace(tc.repo)
	if repo == "" {
		return nil, fmt.Errorf("t3engine: thread %q has no repository to create a worktree in", tid)
	}
	slug := sanitizeBranchSlug(branchSlug)
	branch := "fabrik/chat-" + slug + "-" + shortThreadID(tid)
	if strings.HasPrefix(strings.ToLower(strings.TrimSpace(branchSlug)), "build-") {
		branch = "fabrik/" + slug
	}
	baseBranch := ""
	if st, serr := b.vcsStatus(ctx, repo); serr == nil {
		baseBranch = strings.TrimSpace(st.RefName)
	}
	if baseBranch == "" {
		baseBranch = "HEAD"
	}
	wtPath := filepath.Join(repo, ".fabrik", "worktrees", "chat-"+tid)
	payload := map[string]any{
		"cwd":         repo,
		"refName":     baseBranch,
		"newRefName":  branch,
		"baseRefName": baseBranch,
		"path":        wtPath,
	}
	var result VcsWorktreeResult
	if err := b.rpcCall(ctx, MethodVCSCreateWorktree, payload, &result); err != nil {
		return nil, err
	}
	createdPath := strings.TrimSpace(result.Worktree.Path)
	if createdPath == "" {
		createdPath = wtPath
	}
	createdBranch := strings.TrimSpace(result.Worktree.RefName)
	if createdBranch == "" {
		createdBranch = branch
	}
	expected := tc.shell.WorktreePath
	update := map[string]any{
		"type":                 "thread.metadata.update",
		"commandId":            uuid.NewString(),
		"threadId":             tid,
		"branch":               createdBranch,
		"worktreePath":         createdPath,
		"expectedWorktreePath": nil,
	}
	if strings.TrimSpace(expected) != "" {
		update["expectedWorktreePath"] = expected
	}
	if err := b.dispatch(ctx, update); err != nil {
		return nil, err
	}
	return &canvasapi.ThreadWorktreeInfo{
		Path:       createdPath,
		Branch:     createdBranch,
		BaseBranch: baseBranch,
	}, nil
}

// GetWorktreeStatus reports live git state for the thread's worktree.
func (b *Backend) GetWorktreeStatus(
	ctx context.Context,
	threadID string,
) (*canvasapi.ThreadWorktreeStatus, error) {
	tid := strings.TrimSpace(threadID)
	if tid == "" {
		return nil, errors.New("t3engine: thread id is required")
	}
	tc, err := b.threadContext(ctx, tid)
	if err != nil {
		return nil, err
	}
	wtPath := strings.TrimSpace(tc.shell.WorktreePath)
	if wtPath == "" {
		if tc.repo != "" {
			if st, serr := b.vcsStatus(ctx, tc.repo); serr == nil {
				changed := st.WorkingTree.FileCount
				if changed == 0 && len(st.WorkingTree.Files) > 0 {
					changed = len(st.WorkingTree.Files)
				}
				return &canvasapi.ThreadWorktreeStatus{
					Branch:       mapFirstNonEmpty(st.RefName, tc.shell.Branch),
					BaseBranch:   strings.TrimSpace(st.BranchChanges.BaseRef),
					Path:         "",
					AheadCount:   st.AheadCount,
					BehindCount:  st.BehindCount,
					ChangedFiles: changed,
					Dirty:        st.HasWorkingTreeChanges || changed > 0,
				}, nil
			}
		}
		return &canvasapi.ThreadWorktreeStatus{
			Branch: strings.TrimSpace(tc.shell.Branch),
			Path:   "",
		}, nil
	}
	st, err := b.vcsStatus(ctx, wtPath)
	if err != nil {
		return nil, err
	}
	branch := mapFirstNonEmpty(st.RefName, tc.shell.Branch)
	changed := st.WorkingTree.FileCount
	if changed == 0 && len(st.WorkingTree.Files) > 0 {
		changed = len(st.WorkingTree.Files)
	}
	return &canvasapi.ThreadWorktreeStatus{
		Branch:       branch,
		BaseBranch:   strings.TrimSpace(st.BranchChanges.BaseRef),
		Path:         wtPath,
		AheadCount:   st.AheadCount,
		BehindCount:  st.BehindCount,
		ChangedFiles: changed,
		Dirty:        st.HasWorkingTreeChanges || changed > 0,
	}, nil
}

// RemoveWorktree releases PTY/editor locks on the worktree first (Windows
// safety), then removes the git worktree and clears the thread binding.
func (b *Backend) RemoveWorktree(ctx context.Context, threadID string, force bool) error {
	tid := strings.TrimSpace(threadID)
	if tid == "" {
		return errors.New("t3engine: thread id is required")
	}
	tc, err := b.threadContext(ctx, tid)
	if err != nil {
		return err
	}
	wtPath := strings.TrimSpace(tc.shell.WorktreePath)
	if wtPath == "" {
		return fmt.Errorf("t3engine: thread %q has no worktree", tid)
	}
	if b.cfg.OnWorktreeRelease != nil {
		b.cfg.OnWorktreeRelease(wtPath)
	}
	repo := strings.TrimSpace(tc.repo)
	if repo == "" {
		repo = wtPath
	}
	if err := b.rpcCall(ctx, MethodVCSRemoveWorktree, map[string]any{
		"cwd":   repo,
		"path":  wtPath,
		"force": force,
	}, nil); err != nil {
		return err
	}
	_ = b.dispatch(ctx, map[string]any{
		"type":                 "thread.metadata.update",
		"commandId":            uuid.NewString(),
		"threadId":             tid,
		"branch":               nil,
		"worktreePath":         nil,
		"expectedWorktreePath": wtPath,
	})
	return nil
}

type gitStackedActionStreamEvent struct {
	Kind    string                  `json:"kind"`
	Message string                  `json:"message,omitempty"`
	Result  *GitStackedActionResult `json:"result,omitempty"`
}

func (b *Backend) runStackedAction(
	ctx context.Context,
	threadID, action, commitMessage string,
) (GitStackedActionResult, error) {
	cwd, err := b.threadWorkingDir(ctx, threadID)
	if err != nil {
		return GitStackedActionResult{}, err
	}
	payload := map[string]any{
		"actionId": uuid.NewString(),
		"cwd":      cwd,
		"action":   action,
		"threadId": threadID,
	}
	if strings.TrimSpace(commitMessage) != "" {
		payload["commitMessage"] = strings.TrimSpace(commitMessage)
	}
	subCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	var (
		result  GitStackedActionResult
		got     bool
		failure string
	)
	err = b.rpcSubscribe(subCtx, MethodGitRunStackedAction, payload,
		func(raw json.RawMessage) error {
			var ev gitStackedActionStreamEvent
			if json.Unmarshal(raw, &ev) != nil {
				return nil
			}
			switch strings.TrimSpace(ev.Kind) {
			case "action_finished":
				if ev.Result != nil {
					result = *ev.Result
					got = true
				}
				return errStreamComplete
			case "action_failed":
				failure = mapFirstNonEmpty(ev.Message, "git action failed")
				return errStreamComplete
			}
			return nil
		})
	if err != nil && !errors.Is(err, errStreamComplete) && !errors.Is(err, context.Canceled) {
		if failure != "" {
			return GitStackedActionResult{}, errors.New(failure)
		}
		return GitStackedActionResult{}, err
	}
	if failure != "" {
		return GitStackedActionResult{}, errors.New(failure)
	}
	if !got {
		return GitStackedActionResult{}, errors.New("t3engine: git action returned no result")
	}
	return result, nil
}

// ShipCommit commits the thread's working directory.
func (b *Backend) ShipCommit(
	ctx context.Context,
	threadID, message string,
	stageAll bool,
) (*canvasapi.ShipCommitResult, error) {
	if strings.TrimSpace(message) == "" {
		return nil, errors.New("t3engine: commit message is required")
	}
	_ = stageAll
	result, err := b.runStackedAction(ctx, threadID, "commit", message)
	if err != nil {
		return nil, err
	}
	sha := mapFirstNonEmpty(result.Commit.CommitSHA)
	subject := mapFirstNonEmpty(result.Commit.Subject, message)
	branch := mapFirstNonEmpty(result.Branch.Name, result.Push.Branch)
	return &canvasapi.ShipCommitResult{CommitSHA: sha, Subject: subject, Branch: branch}, nil
}

// ShipPush pushes the thread's branch.
func (b *Backend) ShipPush(
	ctx context.Context,
	threadID string,
	setUpstream bool,
) (*canvasapi.ShipPushResult, error) {
	_ = setUpstream
	result, err := b.runStackedAction(ctx, threadID, "push", "")
	if err != nil {
		return nil, err
	}
	branch := mapFirstNonEmpty(result.Push.Branch, result.Branch.Name)
	return &canvasapi.ShipPushResult{PushedBranch: branch}, nil
}

// ShipCreatePR opens a pull request for the thread's branch.
func (b *Backend) ShipCreatePR(
	ctx context.Context,
	threadID, title, body, base string,
	draft bool,
) (*canvasapi.ShipPRResult, error) {
	_, _, _, _ = title, body, base, draft
	result, err := b.runStackedAction(ctx, threadID, "create_pr", "")
	if err != nil {
		return nil, err
	}
	return &canvasapi.ShipPRResult{URL: result.PR.URL}, nil
}

// ShipMergeWorktree merges the thread's worktree branch via thread.merge_back.
func (b *Backend) ShipMergeWorktree(
	ctx context.Context,
	threadID string,
	removeAfter bool,
) (*canvasapi.ShipMergeResult, error) {
	tid := strings.TrimSpace(threadID)
	if tid == "" {
		return nil, errors.New("t3engine: thread id is required")
	}
	tc, err := b.threadContext(ctx, tid)
	if err != nil {
		return nil, err
	}
	targetID := tid
	if len(tc.shell.ForkedFrom) > 0 {
		var forked struct {
			ThreadID string `json:"threadId"`
		}
		if json.Unmarshal(tc.shell.ForkedFrom, &forked) == nil && strings.TrimSpace(forked.ThreadID) != "" {
			targetID = strings.TrimSpace(forked.ThreadID)
		}
	}
	if err := b.dispatch(ctx, map[string]any{
		"type":           "thread.merge_back",
		"commandId":      uuid.NewString(),
		"createdBy":      "user",
		"creationSource": "web",
		"sourceThreadId": tid,
		"targetThreadId": targetID,
		"sourcePoint":    map[string]any{"type": "latest_stable"},
	}); err != nil {
		return nil, err
	}
	if removeAfter {
		_ = b.RemoveWorktree(ctx, tid, false)
	}
	return &canvasapi.ShipMergeResult{Merged: true}, nil
}
