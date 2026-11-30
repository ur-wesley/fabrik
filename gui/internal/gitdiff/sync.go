package gitdiff

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sort"
	"strings"

	"github.com/ur-wesley/fabrik/gui/internal/repopath"
)

// Remote describes one configured git remote. URLs have credentials removed.
type Remote struct {
	Name     string `json:"name"`
	FetchURL string `json:"fetch_url"`
	PushURL  string `json:"push_url"`
}

// Remotes lists configured remotes with sanitized URLs.
func (s *Service) Remotes(repoPath string) ([]Remote, error) {
	return s.RemotesContext(context.Background(), repoPath)
}

// RemotesContext lists configured remotes while honoring ctx.
func (s *Service) RemotesContext(ctx context.Context, repoPath string) ([]Remote, error) {
	repo, err := validateGitRepo(repoPath)
	if err != nil {
		return nil, err
	}
	out, err := runGit(ctx, repo, "remote", "-v")
	if err != nil {
		return nil, err
	}
	return parseRemotes(out), nil
}

func parseRemotes(out string) []Remote {
	byName := map[string]*Remote{}
	order := []string{}
	for _, line := range strings.Split(out, "\n") {
		fields := strings.Fields(strings.TrimSpace(line))
		if len(fields) < 2 {
			continue
		}
		name := fields[0]
		r, ok := byName[name]
		if !ok {
			r = &Remote{Name: name}
			byName[name] = r
			order = append(order, name)
		}
		u := repopath.SanitizeRemoteURL(fields[1])
		kind := ""
		if len(fields) >= 3 {
			kind = fields[2]
		}
		switch kind {
		case "(push)":
			r.PushURL = u
		default:
			r.FetchURL = u
		}
	}
	sort.Strings(order)
	remotes := make([]Remote, 0, len(order))
	for _, name := range order {
		remotes = append(remotes, *byName[name])
	}
	return remotes
}

func remoteNames(ctx context.Context, repo string) ([]string, error) {
	out, err := runGit(ctx, repo, "remote")
	if err != nil {
		return nil, err
	}
	names := []string{}
	for _, line := range strings.Split(out, "\n") {
		if n := strings.TrimSpace(line); n != "" {
			names = append(names, n)
		}
	}
	return names, nil
}

// Fetch downloads objects and refs and prunes deleted remote branches. An
// empty remote fetches all remotes.
func (s *Service) Fetch(repoPath, remote string) error {
	return s.FetchContext(context.Background(), repoPath, remote)
}

// FetchContext fetches while honoring ctx.
func (s *Service) FetchContext(ctx context.Context, repoPath, remote string) error {
	repo, err := validateGitRepo(repoPath)
	if err != nil {
		return err
	}
	names, err := remoteNames(ctx, repo)
	if err != nil {
		return err
	}
	if len(names) == 0 {
		return errors.New("no remote configured")
	}
	args := []string{"fetch", "--prune"}
	if r := strings.TrimSpace(remote); r != "" {
		if !slices.Contains(names, r) {
			return fmt.Errorf("remote %q not found", r)
		}
		args = append(args, r)
	} else {
		args = append(args, "--all")
	}
	_, err = runGitTimeout(ctx, repo, networkTimeout, args...)
	return err
}

// Pull fast-forwards the current branch from its upstream. Diverged branches
// fail with git's own message; merging and rebasing are out of scope.
func (s *Service) Pull(repoPath string) error {
	return s.PullContext(context.Background(), repoPath)
}

// PullContext pulls while honoring ctx.
func (s *Service) PullContext(ctx context.Context, repoPath string) error {
	repo, err := validateGitRepo(repoPath)
	if err != nil {
		return err
	}
	_, err = runGitTimeout(ctx, repo, networkTimeout, "pull", "--ff-only")
	return err
}

// Push publishes the current branch. A branch without upstream is pushed to
// origin (or the only remote) and set to track it. force uses
// --force-with-lease, which refuses to overwrite commits it has not seen.
func (s *Service) Push(repoPath string, force bool) error {
	return s.PushContext(context.Background(), repoPath, force)
}

// PushContext pushes while honoring ctx.
func (s *Service) PushContext(ctx context.Context, repoPath string, force bool) error {
	repo, err := validateGitRepo(repoPath)
	if err != nil {
		return err
	}
	st, err := s.RepoStatusContext(ctx, repo)
	if err != nil {
		return err
	}
	if st.Detached || st.Branch == "" {
		return errors.New("cannot push a detached HEAD; switch to a branch first")
	}
	args := []string{"push"}
	if force {
		args = append(args, "--force-with-lease")
	}
	if st.Upstream == "" {
		remote, rerr := defaultPushRemote(ctx, repo)
		if rerr != nil {
			return rerr
		}
		args = append(args, "--set-upstream", remote, st.Branch)
	}
	_, err = runGitTimeout(ctx, repo, networkTimeout, args...)
	return err
}

func defaultPushRemote(ctx context.Context, repo string) (string, error) {
	names, err := remoteNames(ctx, repo)
	if err != nil {
		return "", err
	}
	switch {
	case len(names) == 0:
		return "", errors.New("no remote configured")
	case slices.Contains(names, "origin"):
		return "origin", nil
	case len(names) == 1:
		return names[0], nil
	default:
		return "", fmt.Errorf("branch has no upstream and there is no origin remote (remotes: %s)", strings.Join(names, ", "))
	}
}
