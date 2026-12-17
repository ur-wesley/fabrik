// Command gen-agent-copies regenerates the shipped agent template copies
// from their canonical sources:
//
//	cli/internal/tmpl/agents          -> install/templates/agents
//	cli/internal/plugin/fabrik/agents -> plugins/fabrik/agents
//
// For each pair it deletes destination files that no longer exist in the
// source, then copies every source file byte-for-byte (names preserved, no
// line-ending conversion). Only the agents/ subdirectories are in scope;
// sibling files are left untouched.
//
// Run from cli/: go run ./cmd/gen-agent-copies (or go generate ./internal/tmpl).
// Paths resolve from the repo root (the directory containing cli/go.mod),
// so the working directory does not matter.
package main

import (
	"fmt"
	"log"
	"os"
	"path/filepath"
)

// agentPair is one canonical source dir and its generated copy, both
// relative to the repo root.
type agentPair struct {
	src string
	dst string
}

// agentPairs lists every generated agent copy and its canonical source.
var agentPairs = []agentPair{ //nolint:gochecknoglobals // static pair table, intentionally package-level and read-only.
	{src: filepath.FromSlash("cli/internal/tmpl/agents"), dst: filepath.FromSlash("install/templates/agents")},
	{src: filepath.FromSlash("cli/internal/plugin/fabrik/agents"), dst: filepath.FromSlash("plugins/fabrik/agents")},
}

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "gen-agent-copies:", err)
		os.Exit(1)
	}
}

func run() error {
	root, err := repoRoot()
	if err != nil {
		return err
	}
	for _, p := range agentPairs {
		copied, removed, err := syncAgentDir(filepath.Join(root, p.src), filepath.Join(root, p.dst))
		if err != nil {
			return err
		}
		log.Printf("gen-agent-copies: %s -> %s: %d copied, %d removed", p.src, p.dst, copied, removed)
	}
	return nil
}

// repoRoot walks up from the working directory to the checkout root, the
// directory containing cli/go.mod.
func repoRoot() (string, error) {
	cwd, err := os.Getwd()
	if err != nil {
		return "", fmt.Errorf("fabrik: working directory: %w", err)
	}
	dir := cwd
	for {
		if _, err := os.Stat(filepath.Join(dir, "cli", "go.mod")); err == nil {
			return dir, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", fmt.Errorf("fabrik: repo root not found (no cli/go.mod above %s)", cwd)
		}
		dir = parent
	}
}

// syncAgentDir makes dst hold exactly the regular files of src,
// byte-for-byte. It returns the copied and removed file counts.
func syncAgentDir(src, dst string) (copied, removed int, err error) {
	entries, err := os.ReadDir(src)
	if err != nil {
		return 0, 0, fmt.Errorf("fabrik: read agent source %s: %w", src, err)
	}
	want := make(map[string]os.DirEntry, len(entries))
	for _, e := range entries {
		if !e.IsDir() {
			want[e.Name()] = e
		}
	}
	if err := os.MkdirAll(dst, 0o750); err != nil {
		return 0, 0, fmt.Errorf("fabrik: create agent dir %s: %w", dst, err)
	}
	dstEntries, err := os.ReadDir(dst)
	if err != nil {
		return 0, 0, fmt.Errorf("fabrik: read agent dir %s: %w", dst, err)
	}
	for _, e := range dstEntries {
		if e.IsDir() {
			continue
		}
		if _, ok := want[e.Name()]; !ok {
			if err := os.Remove(filepath.Join(dst, e.Name())); err != nil {
				return 0, 0, fmt.Errorf("fabrik: remove stale agent copy %s: %w", e.Name(), err)
			}
			removed++
		}
	}
	for name, e := range want {
		//nolint:gosec // G304: reading repo-local agent templates from canonical source dir.
		raw, err := os.ReadFile(filepath.Join(src, name))
		if err != nil {
			return 0, 0, fmt.Errorf("fabrik: read agent template %s: %w", name, err)
		}
		perm := os.FileMode(0o644)
		if info, err := e.Info(); err == nil {
			perm = info.Mode().Perm()
		}
		//nolint:gosec // G703: writing repo-local agent template copy under canonical dest dir.
		if err := os.WriteFile(filepath.Join(dst, name), raw, perm); err != nil {
			return 0, 0, fmt.Errorf("fabrik: write agent copy %s: %w", name, err)
		}
		copied++
	}
	return copied, removed, nil
}
