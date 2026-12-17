package chatgit

import (
	"context"
	"regexp"
	"strings"
)

// credentialRe matches userinfo in a URL such as https://user:token@host.
//
//nolint:gochecknoglobals // read-only pattern, intentionally package-level.
var credentialRe = regexp.MustCompile(`://[^/@\s]+@`)

// Fetch downloads objects from the configured remotes without touching the
// working tree or the current branch.
//
// When remote is empty every configured remote is fetched; otherwise remote
// must be one of the configured remote names. A remote name is validated
// against `git remote`, so a caller cannot smuggle fetch options into the
// command. The result reports the checkout's tracking state after the fetch.
func Fetch(ctx context.Context, dir, remote string) (FetchResult, error) {
	if err := ctx.Err(); err != nil {
		return FetchResult{}, canceledError(err)
	}
	abs, err := existingDir(dir)
	if err != nil {
		return FetchResult{}, err
	}
	root, err := repositoryRoot(ctx, abs)
	if err != nil {
		return FetchResult{}, err
	}
	names, err := configuredRemotes(ctx, root)
	if err != nil {
		return FetchResult{}, err
	}
	if len(names) == 0 {
		return FetchResult{}, failure(KindNoRemote, "no git remote is configured")
	}
	remoteName := strings.TrimSpace(remote)
	if remoteName != "" && !containsName(names, remoteName) {
		return FetchResult{}, failure(KindNoRemote, "git remote %q is not configured", remoteName)
	}
	args := []string{"fetch", "--prune"}
	if remoteName == "" {
		args = append(args, "--all")
	} else {
		args = append(args, "--", remoteName)
	}
	res, err := runGitRaw(ctx, root, nil, nil, args...)
	if err != nil {
		return FetchResult{}, failureOf(KindRemoteFailed, err, "git fetch could not be started: %v", err)
	}
	if res.code != 0 {
		return FetchResult{}, failure(KindRemoteFailed, "git fetch failed: %s", sanitizeRemoteStderr(res.stderr))
	}
	after, err := readStatus(ctx, root)
	if err != nil {
		return FetchResult{}, err
	}
	if remoteName == "" {
		remoteName, _, _ = strings.Cut(after.upstream, "/")
	}
	return FetchResult{
		Branch:   after.branch,
		Upstream: after.upstream,
		Remote:   remoteName,
		Ahead:    after.ahead,
		Behind:   after.behind,
		Detached: after.detached || after.branch == "",
	}, nil
}

// Pull fast-forwards the current branch to its upstream branch.
//
// Pull refuses a detached HEAD, an unresolved conflict, a branch without an
// upstream and any history that cannot be fast-forwarded; it never merges,
// rebases or discards local changes. The result lists the commits the
// fast-forward brought in.
func Pull(ctx context.Context, dir string) (PullResult, error) {
	if err := ctx.Err(); err != nil {
		return PullResult{}, canceledError(err)
	}
	abs, err := existingDir(dir)
	if err != nil {
		return PullResult{}, err
	}
	root, err := repositoryRoot(ctx, abs)
	if err != nil {
		return PullResult{}, err
	}
	info, err := readStatus(ctx, root)
	if err != nil {
		return PullResult{}, err
	}
	if info.detached || info.branch == "" {
		return PullResult{}, failure(KindDetachedHead, "cannot pull a detached HEAD; check out a branch first")
	}
	if info.conflicts > 0 {
		return PullResult{}, failure(KindConflict,
			"the checkout has unresolved merge conflicts; resolve them before pulling")
	}
	if info.upstream == "" {
		return PullResult{}, failure(KindNoUpstream,
			"branch %s has no upstream branch; set an upstream before pulling", info.branch)
	}
	oldHead := info.head
	res, err := runGitRaw(ctx, root, nil, nil, "pull", "--ff-only")
	if err != nil {
		return PullResult{}, failureOf(KindRemoteFailed, err, "git pull could not be started: %v", err)
	}
	if res.code != 0 {
		after, afterErr := readStatus(ctx, root)
		if afterErr != nil {
			after = info
		}
		stderrText := strings.ToLower(string(res.stderr))
		if strings.Contains(stderrText, "not possible to fast-forward") ||
			strings.Contains(stderrText, "diverging branches") ||
			(after.ahead > 0 && after.behind > 0) {
			return PullResult{}, failure(KindDiverged,
				"cannot fast-forward %s from %s (%d ahead, %d behind); reconcile divergence manually",
				info.branch, info.upstream, after.ahead, after.behind)
		}
		if strings.Contains(stderrText, "would be overwritten by merge") ||
			strings.Contains(stderrText, "local changes to the following files") ||
			strings.Contains(stderrText, "untracked working tree files would be overwritten") {
			return PullResult{}, failure(KindDirtyTree,
				"cannot fast-forward %s because local changes would be overwritten: %s",
				info.branch, sanitizeRemoteStderr(res.stderr))
		}
		return PullResult{}, failure(KindRemoteFailed,
			"git pull --ff-only failed: %s", sanitizeRemoteStderr(res.stderr))
	}
	after, err := readStatus(ctx, root)
	if err != nil {
		return PullResult{}, err
	}
	newHead := after.head
	updated := newHead != oldHead
	commits := make([]CommitInfo, 0, 4)
	if updated && oldHead != "" {
		logOut, logErr := runGit(ctx, root, nil, nil, "log", "--format=%H%x09%s", oldHead+".."+newHead)
		if logErr != nil {
			return PullResult{}, logErr
		}
		for _, line := range strings.Split(string(logOut), "\n") {
			if strings.TrimSpace(line) == "" {
				continue
			}
			sha, subject, ok := strings.Cut(line, "\t")
			if !ok {
				continue
			}
			commits = append(commits, CommitInfo{SHA: strings.TrimSpace(sha), Subject: strings.TrimSpace(subject)})
		}
	}
	return PullResult{
		Branch:   info.branch,
		Upstream: info.upstream,
		OldHead:  oldHead,
		NewHead:  newHead,
		Updated:  updated,
		Commits:  commits,
		Ahead:    after.ahead,
		Behind:   after.behind,
	}, nil
}

// Push sends the current branch to its upstream, or sets up an upstream on the
// unambiguous default remote when none is configured yet.
//
// Push never forces: a remote that has newer commits is refused with
// KindDiverged instead of rewriting remote history.
func Push(ctx context.Context, dir string, setUpstream bool) (PushResult, error) {
	if err := ctx.Err(); err != nil {
		return PushResult{}, canceledError(err)
	}
	abs, err := existingDir(dir)
	if err != nil {
		return PushResult{}, err
	}
	root, err := repositoryRoot(ctx, abs)
	if err != nil {
		return PushResult{}, err
	}
	info, err := readStatus(ctx, root)
	if err != nil {
		return PushResult{}, err
	}
	if info.detached || info.branch == "" {
		return PushResult{}, failure(KindDetachedHead, "cannot push a detached HEAD; check out a branch first")
	}
	if info.unborn {
		return PushResult{}, failure(KindRemoteFailed,
			"branch %s has no commits yet; create a commit before pushing", info.branch)
	}
	if info.conflicts > 0 {
		return PushResult{}, failure(KindConflict,
			"the checkout has unresolved merge conflicts; resolve them before pushing")
	}
	var (
		args           []string
		remoteName     string
		didSetUpstream bool
	)
	if info.upstream != "" {
		remoteName, _, _ = strings.Cut(info.upstream, "/")
		args = []string{"push"}
	} else {
		names, listErr := configuredRemotes(ctx, root)
		if listErr != nil {
			return PushResult{}, listErr
		}
		if len(names) == 0 {
			return PushResult{}, failure(KindNoRemote, "no git remote is configured")
		}
		remoteName = defaultRemote(names)
		if remoteName == "" {
			return PushResult{}, failure(KindNoUpstream,
				"branch %s has no upstream and no unambiguous default remote; set one with git push --set-upstream <remote> %s",
				info.branch, info.branch)
		}
		// The remote is unambiguous and the branch has no upstream yet: set it
		// so later pulls and pushes know where the branch belongs, whether or
		// not the caller asked for it explicitly.
		didSetUpstream = true
		args = []string{"push", "--set-upstream", remoteName, info.branch}
	}
	res, err := runGitRaw(ctx, root, nil, nil, args...)
	if err != nil {
		return PushResult{}, failureOf(KindRemoteFailed, err, "git push could not be started: %v", err)
	}
	if res.code != 0 {
		stderrText := strings.ToLower(string(res.stderr))
		if strings.Contains(stderrText, "non-fast-forward") ||
			strings.Contains(stderrText, "fetch first") ||
			strings.Contains(stderrText, "rejected") {
			return PushResult{}, failure(KindDiverged,
				"git push rejected (remote has newer commits; pull first): %s", sanitizeRemoteStderr(res.stderr))
		}
		return PushResult{}, failure(KindRemoteFailed,
			"git push failed: %s", sanitizeRemoteStderr(res.stderr))
	}
	after, err := readStatus(ctx, root)
	if err != nil {
		return PushResult{}, err
	}
	upstream := after.upstream
	if upstream == "" && didSetUpstream {
		upstream = remoteName + "/" + info.branch
	}
	head := after.head
	if head == "" {
		head = info.head
	}
	upToDate := strings.Contains(string(res.stderr), "Everything up-to-date")
	return PushResult{
		Branch:      info.branch,
		Remote:      remoteName,
		Upstream:    upstream,
		Head:        head,
		UpToDate:    upToDate,
		SetUpstream: didSetUpstream,
	}, nil
}

// defaultRemote returns the remote a branch without an upstream should use:
// origin when configured, a sole remote, or "" when the choice is ambiguous.
func defaultRemote(names []string) string {
	if containsName(names, "origin") {
		return "origin"
	}
	if len(names) == 1 {
		return names[0]
	}
	return ""
}

// containsName reports whether names contains want.
func containsName(names []string, want string) bool {
	for _, name := range names {
		if name == want {
			return true
		}
	}
	return false
}

// configuredRemotes lists the configured remote names.
func configuredRemotes(ctx context.Context, root string) ([]string, error) {
	res, err := runGitRaw(ctx, root, nil, nil, "remote")
	if err != nil {
		return nil, failureOf(KindRemoteFailed, err, "git remote could not be started: %v", err)
	}
	if res.code != 0 {
		return nil, failure(KindRemoteFailed, "git remote failed: %s", stderrTail(res.stderr))
	}
	names := make([]string, 0, 2)
	for _, line := range strings.Split(string(res.stdout), "\n") {
		if name := strings.TrimSpace(line); name != "" {
			names = append(names, name)
		}
	}
	return names, nil
}

// readStatus reads and parses `git status --porcelain=v2 --branch -z`.
func readStatus(ctx context.Context, root string) (statusInfo, error) {
	res, err := runGitRaw(ctx, root, nil, nil, "status", "--porcelain=v2", "--branch", "-z")
	if err != nil {
		return statusInfo{}, failureOf(KindInspect, err, "git status could not be started: %v", err)
	}
	if res.code != 0 {
		return statusInfo{}, failure(KindInspect, "git status failed: %s", stderrTail(res.stderr))
	}
	return parseStatus(res.stdout)
}

// sanitizeRemoteStderr masks credentials in remote URLs before quoting git's
// stderr in a user-facing error.
func sanitizeRemoteStderr(stderr []byte) string {
	cleaned := credentialRe.ReplaceAllString(string(stderr), "://***@")
	return stderrTail([]byte(cleaned))
}
