package wiki

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/ur-wesley/fabrik/cli/internal/exec"
	"github.com/ur-wesley/fabrik/cli/internal/repo"
	"github.com/ur-wesley/fabrik/cli/internal/version"
)

// CollectProvenance gathers current timestamp, project version, git state, and Fabrik CLI version.
func CollectProvenance(ctx context.Context, runner exec.Runner, repoRoot, generator string) Provenance {
	if runner == nil {
		runner = exec.OSRunner{}
	}
	prov := Provenance{
		GeneratedAt:   time.Now().UTC().Format(time.RFC3339),
		FabrikVersion: version.Get(),
		Generator:     generator,
	}
	if repo.IsGitRepo(repoRoot) {
		collectGitProvenance(ctx, runner, repoRoot, &prov)
	}
	prov.Version = detectProjectVersion(repoRoot, prov.GitDescribe)
	return prov
}

// collectGitProvenance fills the git fields of prov. The five git invocations
// are independent, so they run concurrently.
func collectGitProvenance(ctx context.Context, runner exec.Runner, repoRoot string, prov *Provenance) {
	git := func(out *string, args ...string) func() {
		return func() {
			full := append([]string{"--no-optional-locks"}, args...)
			if s, err := runner.RunIn(ctx, repoRoot, "git", full...); err == nil {
				*out = s
			}
		}
	}
	var branch, sha, status, describe, remote string
	var wg sync.WaitGroup
	for _, f := range []func(){
		git(&branch, "rev-parse", "--abbrev-ref", "HEAD"),
		git(&sha, "rev-parse", "HEAD"),
		git(&status, "status", "--porcelain"),
		git(&describe, "describe", "--tags", "--always", "--dirty"),
		git(&remote, "remote", "get-url", "origin"),
	} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			f()
		}()
	}
	wg.Wait()
	prov.GitBranch = strings.TrimSpace(branch)
	if c := strings.TrimSpace(sha); c != "" {
		prov.GitCommit = c
		if len(c) >= 7 {
			prov.GitShortCommit = c[:7]
		} else {
			prov.GitShortCommit = c
		}
	}
	prov.GitDirty = strings.TrimSpace(status) != ""
	prov.GitDescribe = strings.TrimSpace(describe)
	prov.GitRemote = sanitizeRemoteURL(remote)
}

func sanitizeRemoteURL(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}
	if u, err := url.Parse(trimmed); err == nil && u.User != nil {
		u.User = nil
		return u.String()
	}
	return trimmed
}

var (
	cargoVersionRe  = regexp.MustCompile(`(?m)^\s*version\s*=\s*"([^"]+)"`)
	pyprojVersionRe = regexp.MustCompile(`(?m)^\s*version\s*=\s*["']([^"']+)["']`)
)

func detectProjectVersion(repoRoot, gitDescribe string) string {
	for _, rel := range []string{"package.json", "cli/package.json"} {
		//nolint:gosec // G304: rel is a fixed filename joined to the repo root.
		if raw, err := os.ReadFile(filepath.Join(repoRoot, filepath.FromSlash(rel))); err == nil {
			var pkg struct {
				Version string `json:"version"`
			}
			if json.Unmarshal(raw, &pkg) == nil && strings.TrimSpace(pkg.Version) != "" {
				return normalizeSemverTag(pkg.Version)
			}
		}
	}
	for _, rel := range []string{"VERSION", "version.txt"} {
		//nolint:gosec // G304: rel is a fixed filename joined to the repo root.
		if raw, err := os.ReadFile(filepath.Join(repoRoot, filepath.FromSlash(rel))); err == nil {
			if v := strings.TrimSpace(string(raw)); v != "" {
				return normalizeSemverTag(v)
			}
		}
	}
	//nolint:gosec // G304: fixed Cargo.toml joined to the repo root.
	if raw, err := os.ReadFile(filepath.Join(repoRoot, "Cargo.toml")); err == nil {
		if m := cargoVersionRe.FindSubmatch(raw); len(m) == 2 {
			return normalizeSemverTag(string(m[1]))
		}
	}
	//nolint:gosec // G304: fixed pyproject.toml joined to the repo root.
	if raw, err := os.ReadFile(filepath.Join(repoRoot, "pyproject.toml")); err == nil {
		if m := pyprojVersionRe.FindSubmatch(raw); len(m) == 2 {
			return normalizeSemverTag(string(m[1]))
		}
	}
	if strings.TrimSpace(gitDescribe) != "" {
		return gitDescribe
	}
	return "unreleased"
}

func normalizeSemverTag(v string) string {
	v = strings.TrimSpace(v)
	if v == "" {
		return "unreleased"
	}
	if !strings.HasPrefix(v, "v") && len(v) > 0 && v[0] >= '0' && v[0] <= '9' {
		return "v" + v
	}
	return v
}

// IsGeneratedPath reports whether a workspace-relative path points to build,
// binding, vendored, or lock artifacts that should not trigger wiki staleness.
func IsGeneratedPath(rel string) bool {
	norm := strings.ReplaceAll(strings.TrimSpace(rel), "\\", "/")
	norm = strings.TrimPrefix(norm, "./")
	if norm == "" {
		return false
	}
	lower := strings.ToLower(norm)
	generatedPrefixes := []string{
		"node_modules/", "coverage/", "tmp/", "target/",
		".git/", ".fabrik/wiki/", ".fabrik/export/",
	}
	for _, p := range generatedPrefixes {
		if strings.HasPrefix(lower, p) || strings.Contains(lower, "/"+p) {
			return true
		}
	}
	if isBuildOutputPath(lower) {
		return true
	}
	if strings.Contains(lower, "/bindings/") || strings.HasPrefix(lower, "bindings/") {
		return true
	}
	if strings.HasPrefix(lower, ".fabrik/graph.db") || strings.HasPrefix(lower, ".fabrik/issues.db") {
		return true
	}
	generatedSuffixes := []string{".gen.go", ".gen.ts", ".gen.tsx", ".pb.go", "_templ.go", ".exe"}
	for _, suf := range generatedSuffixes {
		if strings.HasSuffix(lower, suf) {
			return true
		}
	}
	base := lower
	if idx := strings.LastIndex(base, "/"); idx >= 0 {
		base = base[idx+1:]
	}
	switch base {
	case "go.sum", "package-lock.json", "bun.lock", "bun.lockb", "yarn.lock", "pnpm-lock.yaml":
		return true
	}
	return false
}

// HashFile returns a hex SHA-256 hash of a workspace-relative file, or "" if missing.
func HashFile(repoRoot, relPath string) string {
	clean, ok := safeRelPagePath(relPath)
	if !ok {
		return ""
	}
	//nolint:gosec // G304: clean passed safeRelPagePath validation above.
	raw, err := os.ReadFile(filepath.Join(repoRoot, clean))
	if err != nil {
		return ""
	}
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

// HashFiles computes a map of relPath -> sha256 for existing non-generated files.
func HashFiles(repoRoot string, relPaths []string) map[string]string {
	out := make(map[string]string, len(relPaths))
	for _, rel := range relPaths {
		rel = strings.ReplaceAll(filepath.ToSlash(strings.TrimSpace(rel)), "\\", "/")
		if rel == "" || IsGeneratedPath(rel) {
			continue
		}
		if h := HashFile(repoRoot, rel); h != "" {
			out[rel] = h
		}
	}
	return out
}

// LoadManifest reads <outDir>/manifest.json if present.
func LoadManifest(outDir string) (Manifest, error) {
	//nolint:gosec // G304: fixed manifest.json joined to the resolved output dir.
	raw, err := os.ReadFile(filepath.Join(outDir, "manifest.json"))
	if err != nil {
		return Manifest{}, err
	}
	var m Manifest
	if err := json.Unmarshal(raw, &m); err != nil {
		return Manifest{}, err
	}
	for _, p := range m.Pages {
		if _, ok := safeRelPagePath(p.Path); !ok {
			return Manifest{}, fmt.Errorf("fabrik wiki: unsafe page path %q in manifest", p.Path)
		}
		if _, ok := safeRelPagePath(p.Slug); !ok {
			return Manifest{}, fmt.Errorf("fabrik wiki: unsafe page slug %q in manifest", p.Slug)
		}
	}
	return m, nil
}

func pageStaleReasons(repoRoot, outDir string, p *PageRecord) []string {
	var reasons []string
	if _, err := os.Stat(filepath.Join(outDir, filepath.FromSlash(p.Path))); err != nil {
		reasons = append(reasons, "missing:"+p.Path)
	}
	for rel, oldHash := range p.SourceHashes {
		if IsGeneratedPath(rel) {
			continue
		}
		curHash := hashFileCached(repoRoot, rel)
		if curHash == "" {
			reasons = append(reasons, "deleted:"+rel)
			continue
		}
		if curHash != oldHash {
			reasons = append(reasons, rel)
		}
	}
	sort.Strings(reasons)
	return reasons
}
