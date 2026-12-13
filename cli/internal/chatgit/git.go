package chatgit

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"

	iexec "github.com/ur-wesley/fabrik/cli/internal/exec"
)

const (
	// literalPathspec stops git from treating `*`, `?` and `[` in a path as globs.
	literalPathspec = "--literal-pathspecs"
	// maxStderr bounds how much of a failed command's stderr an error quotes.
	maxStderr = 2 << 10
	// maxChunkPaths bounds how many paths one git invocation receives.
	maxChunkPaths = 64
	// maxHashFileBytes bounds how much of a working-tree file is read to count
	// lines and detect binary content.
	maxHashFileBytes = 1 << 20
)

// blockedGitEnv reports environment variables that would redirect git at a
// different repository, index or object store. They are dropped so a parent
// process cannot make us inspect or commit somewhere else.
func blockedGitEnv(name string) bool {
	switch strings.ToUpper(name) {
	case "GIT_DIR", "GIT_WORK_TREE", "GIT_INDEX_FILE", "GIT_COMMON_DIR",
		"GIT_OBJECT_DIRECTORY", "GIT_ALTERNATE_OBJECT_DIRECTORIES",
		"GIT_NAMESPACE", "GIT_PREFIX", "GIT_CEILING_DIRECTORIES",
		"GIT_DISCOVERY_ACROSS_FILESYSTEM":
		return true
	}
	return false
}

// gitEnv builds the child environment: inherited variables minus the ones that
// relocate git, plus no terminal prompt and the caller's extras.
func gitEnv(extra ...string) []string {
	env := make([]string, 0, len(os.Environ())+len(extra)+1)
	for _, kv := range os.Environ() {
		name, _, _ := strings.Cut(kv, "=")
		if blockedGitEnv(name) {
			continue
		}
		env = append(env, kv)
	}
	env = append(env, "GIT_TERMINAL_PROMPT=0")
	return append(env, extra...)
}

// runGitResult is one finished git invocation.
type runGitResult struct {
	stdout []byte
	stderr []byte
	code   int
}

// runGitRaw runs git in dir and reports its output and exit code. A non-zero
// exit code is not an error; err is only set when git could not be run at all.
func runGitRaw(ctx context.Context, dir string, env []string, stdin []byte, args ...string) (runGitResult, error) {
	argv := make([]string, 0, len(args)+12)
	argv = append(argv, "-C", dir, literalPathspec,
		"-c", "core.quotePath=false",
		"-c", "diff.interHunkContext=0",
		"-c", "color.ui=false",
		"-c", "advice.detachedHead=false")
	argv = append(argv, args...)
	//nolint:gosec // G204: the binary is a fixed "git" and args are built from validated paths and refs.
	cmd := exec.CommandContext(ctx, "git", argv...)
	cmd.Env = gitEnv(env...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if stdin != nil {
		cmd.Stdin = bytes.NewReader(stdin)
	}
	iexec.HideWindow(cmd)
	err := cmd.Run()
	res := runGitResult{stdout: stdout.Bytes(), stderr: stderr.Bytes()}
	if err == nil {
		return res, nil
	}
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		res.code = exitErr.ExitCode()
		return res, nil
	}
	return res, err
}

// runGit runs git and requires a zero exit code. The error is a typed
// inspection failure that quotes the tail of git's stderr.
func runGit(ctx context.Context, dir string, env []string, stdin []byte, args ...string) ([]byte, error) {
	res, err := runGitRaw(ctx, dir, env, stdin, args...)
	if err != nil {
		return nil, failureOf(KindInspect, err, "git %s could not be started: %v", strings.Join(args, " "), err)
	}
	if res.code != 0 {
		return nil, failureOf(KindInspect, nil, "git %s failed: %s",
			strings.Join(args, " "), stderrTail(res.stderr))
	}
	return res.stdout, nil
}

// gitText runs git and returns its trimmed standard output.
func gitText(ctx context.Context, dir string, env []string, args ...string) (string, error) {
	out, err := runGit(ctx, dir, env, nil, args...)
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(out)), nil
}

// stderrTail returns a bounded, single-block summary of git stderr.
func stderrTail(stderr []byte) string {
	text := strings.TrimSpace(string(stderr))
	if text == "" {
		return "no output"
	}
	if len(text) > maxStderr {
		text = "..." + text[len(text)-maxStderr:]
	}
	return text
}

// newTempIndex reserves a throw-away index path outside the repository. The
// file is removed before use so git creates it instead of parsing it.
func newTempIndex() (string, func(), error) {
	file, err := os.CreateTemp("", "fabrik-chatgit-*.idx")
	if err != nil {
		return "", nil, failureOf(KindIndex, err, "a temporary index could not be created: %v", err)
	}
	name := file.Name()
	if cerr := file.Close(); cerr != nil {
		removeQuietly(name)
		return "", nil, failureOf(KindIndex, cerr, "a temporary index could not be created: %v", cerr)
	}
	if rerr := os.Remove(name); rerr != nil {
		return "", nil, failureOf(KindIndex, rerr, "a temporary index could not be created: %v", rerr)
	}
	cleanup := func() {
		removeQuietly(name)
		removeQuietly(name + ".lock")
	}
	return name, cleanup, nil
}

// removeQuietly deletes a temporary file; a leftover outside the repository is
// harmless, so a failed delete is not reported.
func removeQuietly(path string) {
	err := os.Remove(path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return
	}
}

// indexEntry is one stage of an index record.
type indexEntry struct {
	Mode  string
	OID   string
	Stage int
}

// indexEntries reads the index records of path from the given index (nil
// means the real index). An empty result means the path is not in that index.
func indexEntries(ctx context.Context, root string, env []string, path string) ([]indexEntry, error) {
	out, err := runGit(ctx, root, env, nil, "ls-files", "-s", "-z", "--", path)
	if err != nil {
		return nil, err
	}
	records := strings.Split(string(out), "\x00")
	entries := make([]indexEntry, 0, len(records))
	for _, record := range records {
		if record == "" {
			continue
		}
		meta, name, ok := strings.Cut(record, "\t")
		if !ok || name != path {
			continue
		}
		fields := strings.Fields(meta)
		if len(fields) != 3 {
			return nil, failure(KindInspect, "git reported an unreadable index record for %q", path)
		}
		stage := 0
		if _, serr := fmt.Sscanf(fields[2], "%d", &stage); serr != nil {
			return nil, failureOf(KindInspect, serr, "git reported an unreadable index stage for %q", path)
		}
		entries = append(entries, indexEntry{Mode: fields[0], OID: fields[1], Stage: stage})
	}
	return entries, nil
}

// indexBlob reads a blob from the given index (nil means the real index).
func indexBlob(ctx context.Context, root string, env []string, path string) ([]byte, error) {
	return runGit(ctx, root, env, nil, "cat-file", "blob", ":"+path)
}

// worktreeBlobOID hashes a working-tree file without filters, or reports
// "absent" when the file no longer exists.
func worktreeBlobOID(ctx context.Context, root, path string) (string, error) {
	out, err := runGitRaw(ctx, root, nil, nil, "hash-object", "--", path)
	if err != nil {
		return "", failureOf(KindInspect, err, "git hash-object could not be started: %v", err)
	}
	if out.code != 0 {
		if !fileExists(filepath.Join(root, filepath.FromSlash(path))) {
			return "absent", nil
		}
		return "", failure(KindInspect, "git hash-object %q failed: %s", path, stderrTail(out.stderr))
	}
	return strings.TrimSpace(string(out.stdout)), nil
}

// fileExists reports whether path is an existing regular file.
func fileExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.Mode().IsRegular()
}

// chunkPaths splits paths into invocations small enough for a Windows command
// line, dropping duplicates.
func chunkPaths(paths []string) [][]string {
	chunks := make([][]string, 0, len(paths)/maxChunkPaths+1)
	seen := make(map[string]bool, len(paths))
	current := make([]string, 0, maxChunkPaths)
	for _, path := range paths {
		if path == "" || seen[path] {
			continue
		}
		seen[path] = true
		current = append(current, path)
		if len(current) == maxChunkPaths {
			chunks = append(chunks, current)
			current = make([]string, 0, maxChunkPaths)
		}
	}
	if len(current) > 0 {
		chunks = append(chunks, current)
	}
	return chunks
}

// digest joins parts into a hex SHA-256 digest.
func digest(parts ...string) string {
	var builder strings.Builder
	for _, part := range parts {
		builder.WriteString(strconv.Itoa(len(part)))
		builder.WriteByte(':')
		builder.WriteString(part)
	}
	sum := sha256.Sum256([]byte(builder.String()))
	return hex.EncodeToString(sum[:])
}
