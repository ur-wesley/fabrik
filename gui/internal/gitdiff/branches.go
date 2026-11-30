package gitdiff

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"
)

const branchFormat = "%(refname)%1f%(refname:short)%1f%(objectname:short)%1f%(upstream:short)%1f" +
	"%(upstream:track)%1f%(HEAD)%1f%(committerdate:iso-strict)%1f%(contents:subject)%1e"

// Branch describes one local or remote-tracking branch.
type Branch struct {
	Name        string `json:"name"`
	ShortSHA    string `json:"short_sha"`
	Upstream    string `json:"upstream,omitempty"`
	Subject     string `json:"subject"`
	CommittedAt string `json:"committed_at"`
	Ahead       int    `json:"ahead"`
	Behind      int    `json:"behind"`
	Gone        bool   `json:"gone"`
	Current     bool   `json:"current"`
	Remote      bool   `json:"remote"`
}

// BranchList holds the local and remote-tracking branches of a repository.
type BranchList struct {
	Current  string   `json:"current"`
	Local    []Branch `json:"local"`
	Remote   []Branch `json:"remote"`
	Detached bool     `json:"detached"`
}

// Branches lists local and remote-tracking branches.
func (s *Service) Branches(repoPath string) (*BranchList, error) {
	return s.BranchesContext(context.Background(), repoPath)
}

// BranchesContext lists local and remote-tracking branches while honoring ctx.
func (s *Service) BranchesContext(ctx context.Context, repoPath string) (*BranchList, error) {
	repo, err := validateGitRepo(repoPath)
	if err != nil {
		return nil, err
	}
	out, err := runGit(ctx, repo, "for-each-ref", "--format="+branchFormat, "refs/heads", "refs/remotes")
	if err != nil {
		return nil, err
	}
	list := parseBranches(out)
	if list.Current == "" {
		if name, ok := runGitAllowExit(ctx, repo, "symbolic-ref", "--quiet", "--short", "HEAD"); ok {
			// Unborn branch: HEAD points at a branch that has no commits yet.
			list.Current = strings.TrimSpace(name)
		} else {
			list.Detached = true
		}
	}
	return list, nil
}

func parseBranches(out string) *BranchList {
	list := &BranchList{Local: []Branch{}, Remote: []Branch{}}
	for _, rec := range strings.Split(out, "\x1e") {
		rec = strings.Trim(rec, "\r\n")
		if rec == "" {
			continue
		}
		f := strings.Split(rec, "\x1f")
		if len(f) < 8 {
			continue
		}
		ref := f[0]
		b := Branch{
			Name:        f[1],
			ShortSHA:    f[2],
			Upstream:    f[3],
			Current:     f[5] == "*",
			Subject:     f[7],
			CommittedAt: f[6],
		}
		b.Ahead, b.Behind, b.Gone = parseTrack(f[4])
		switch {
		case strings.HasPrefix(ref, "refs/heads/"):
			if b.Current {
				list.Current = b.Name
			}
			list.Local = append(list.Local, b)
		case strings.HasPrefix(ref, "refs/remotes/"):
			if strings.HasSuffix(ref, "/HEAD") {
				continue
			}
			b.Remote = true
			b.Upstream = ""
			list.Remote = append(list.Remote, b)
		}
	}
	sort.SliceStable(list.Local, func(i, j int) bool { return list.Local[i].Name < list.Local[j].Name })
	sort.SliceStable(list.Remote, func(i, j int) bool { return list.Remote[i].Name < list.Remote[j].Name })
	return list
}

// parseTrack reads "%(upstream:track)" output such as "[ahead 1, behind 2]" or "[gone]".
func parseTrack(track string) (ahead, behind int, gone bool) {
	t := strings.Trim(strings.TrimSpace(track), "[]")
	if t == "" {
		return 0, 0, false
	}
	if t == "gone" {
		return 0, 0, true
	}
	for _, part := range strings.Split(t, ",") {
		fields := strings.Fields(strings.TrimSpace(part))
		if len(fields) != 2 {
			continue
		}
		n, err := strconv.Atoi(fields[1])
		if err != nil {
			continue
		}
		switch fields[0] {
		case "ahead":
			ahead = n
		case "behind":
			behind = n
		}
	}
	return ahead, behind, false
}

// validateBranchName rejects names git would not accept as a branch and names
// that could be read as an option.
func validateBranchName(ctx context.Context, repo, name string) (string, error) {
	n := strings.TrimSpace(name)
	if n == "" {
		return "", errors.New("branch name is required")
	}
	if strings.HasPrefix(n, "-") {
		return "", fmt.Errorf("invalid branch name %q", n)
	}
	if _, err := runGit(ctx, repo, "check-ref-format", "--branch", n); err != nil {
		return "", fmt.Errorf("invalid branch name %q", n)
	}
	return n, nil
}

func refExists(ctx context.Context, repo, ref string) bool {
	_, ok := runGitAllowExit(ctx, repo, "show-ref", "--verify", "--quiet", ref)
	return ok
}

// SwitchBranch checks out a local branch. A remote-tracking branch name such as
// "origin/feature" creates a local branch that tracks it.
func (s *Service) SwitchBranch(repoPath, name string) error {
	return s.SwitchBranchContext(context.Background(), repoPath, name)
}

// SwitchBranchContext checks out a branch while honoring ctx.
func (s *Service) SwitchBranchContext(ctx context.Context, repoPath, name string) error {
	repo, err := validateGitRepo(repoPath)
	if err != nil {
		return err
	}
	n := strings.TrimSpace(name)
	if n == "" || strings.HasPrefix(n, "-") {
		return fmt.Errorf("invalid branch name %q", n)
	}
	switch {
	case refExists(ctx, repo, "refs/heads/"+n):
		_, err = runGit(ctx, repo, "switch", n)
	case refExists(ctx, repo, "refs/remotes/"+n):
		_, err = runGit(ctx, repo, "switch", "--track", n)
	default:
		return fmt.Errorf("branch %q not found", n)
	}
	return err
}

// CreateBranch creates a branch at startPoint (HEAD when empty) and optionally
// checks it out.
func (s *Service) CreateBranch(repoPath, name, startPoint string, checkout bool) error {
	return s.CreateBranchContext(context.Background(), repoPath, name, startPoint, checkout)
}

// CreateBranchContext creates a branch while honoring ctx.
func (s *Service) CreateBranchContext(ctx context.Context, repoPath, name, startPoint string, checkout bool) error {
	repo, err := validateGitRepo(repoPath)
	if err != nil {
		return err
	}
	n, err := validateBranchName(ctx, repo, name)
	if err != nil {
		return err
	}
	start := strings.TrimSpace(startPoint)
	if strings.HasPrefix(start, "-") {
		return fmt.Errorf("invalid start point %q", start)
	}
	var args []string
	if checkout {
		args = []string{"switch", "-c", n}
	} else {
		args = []string{"branch", n}
	}
	if start != "" {
		args = append(args, start)
	}
	_, err = runGit(ctx, repo, args...)
	return err
}

// DeleteBranch deletes a local branch. Without force git refuses to delete a
// branch that is not fully merged.
func (s *Service) DeleteBranch(repoPath, name string, force bool) error {
	return s.DeleteBranchContext(context.Background(), repoPath, name, force)
}

// DeleteBranchContext deletes a local branch while honoring ctx.
func (s *Service) DeleteBranchContext(ctx context.Context, repoPath, name string, force bool) error {
	repo, err := validateGitRepo(repoPath)
	if err != nil {
		return err
	}
	n := strings.TrimSpace(name)
	if n == "" || strings.HasPrefix(n, "-") {
		return fmt.Errorf("invalid branch name %q", n)
	}
	if !refExists(ctx, repo, "refs/heads/"+n) {
		return fmt.Errorf("branch %q not found", n)
	}
	flag := "-d"
	if force {
		flag = "-D"
	}
	_, err = runGit(ctx, repo, "branch", flag, n)
	return err
}
