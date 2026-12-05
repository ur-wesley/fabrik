package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	iexec "github.com/ur-wesley/fabrik/cli/internal/exec"
)

const (
	projectRegistryName    = "project-registry.json"
	projectRegistryVersion = 1
	projectRegistryPerm    = 0o600
)

// ProjectIdentity is the canonical, machine-independent identity of a project
// plus the machine-local path where it currently lives.
type ProjectIdentity struct {
	Remote    string `json:"remote"`
	Slug      string `json:"slug"`
	LocalPath string `json:"local_path"`
}

type projectRegistryDocument struct {
	Projects []ProjectIdentity `json:"projects"`
	Version  int               `json:"version"`
}

// ResolveProjectIdentity derives the canonical identity for repoRoot. It never
// fails: missing git remotes simply yield an empty Remote.
//
//nolint:contextcheck // ctx is defaulted only when a caller passes nil.
func ResolveProjectIdentity(ctx context.Context, repoRoot string) ProjectIdentity {
	abs := strings.TrimSpace(repoRoot)
	if abs == "" {
		if wd, err := os.Getwd(); err == nil {
			abs = wd
		} else {
			abs = "."
		}
	}
	if cleaned, err := filepath.Abs(abs); err == nil {
		abs = cleaned
	}
	abs = filepath.Clean(abs)

	if ctx == nil {
		ctx = context.Background()
	}
	identity := ProjectIdentity{
		Slug:      filepath.Base(abs),
		LocalPath: abs,
	}
	if raw, err := runGitOrigin(ctx, abs); err == nil {
		identity.Remote = NormalizeGitRemote(raw)
	}
	return identity
}

func runGitOrigin(ctx context.Context, repoRoot string) (string, error) {
	//nolint:gosec // G204: git with our own repo path arg
	cmd := exec.CommandContext(ctx, "git", "-C", repoRoot, "remote", "get-url", "origin")
	iexec.HideWindow(cmd)
	out, err := cmd.Output()
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(out)), nil
}

// NormalizeGitRemote canonicalizes an origin URL so ssh and https forms of the
// same project compare equal: credentials are stripped, the host is lowercased,
// and a trailing .git or slash is removed. The result is "host/owner/repo" for
// network remotes and a cleaned path for local remotes.
func NormalizeGitRemote(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return ""
	}

	if strings.Contains(s, "://") {
		u, err := url.Parse(s)
		if err != nil {
			return trimGitSuffix(strings.TrimRight(s, "/"))
		}
		if u.Scheme == "file" {
			return trimGitSuffix(strings.TrimRight(u.Path, "/"))
		}
		u.User = nil
		host := strings.ToLower(u.Host)
		path := trimGitSuffix(strings.Trim(u.Path, "/"))
		switch {
		case host == "" && path == "":
			return ""
		case host == "":
			return path
		case path == "":
			return host
		default:
			return host + "/" + path
		}
	}

	// scp-like syntax: [user@]host:path (a Windows drive path never matches
	// because it contains a slash or backslash).
	if colon := strings.Index(s, ":"); colon > 0 {
		host := s[:colon]
		path := s[colon+1:]
		if at := strings.LastIndex(host, "@"); at >= 0 {
			host = host[at+1:]
		}
		if isValidRemoteHost(host) && !strings.ContainsAny(path, `\`) {
			host = strings.ToLower(host)
			path = trimGitSuffix(strings.Trim(path, "/"))
			switch path {
			case "":
				return host
			default:
				return host + "/" + path
			}
		}
	}

	return trimGitSuffix(strings.TrimRight(s, "/"))
}

func isValidRemoteHost(host string) bool {
	if host == "" || strings.ContainsAny(host, `/\`) {
		return false
	}
	// Reject a bare Windows drive letter such as C:.
	if len(host) == 1 && ((host[0] >= 'a' && host[0] <= 'z') || (host[0] >= 'A' && host[0] <= 'Z')) {
		return false
	}
	return true
}

func trimGitSuffix(s string) string {
	s = strings.TrimRight(s, "/")
	s = strings.TrimSuffix(s, ".git")
	return strings.TrimRight(s, "/")
}

// projectRegistryPath returns <FabrikDir>/project-registry.json.
func projectRegistryPath() (string, error) {
	dir, err := FabrikDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, projectRegistryName), nil
}

// RegisterLocalProject records (Remote, Slug) -> LocalPath in the machine-local
// registry, replacing any previous path for the same identity.
func RegisterLocalProject(identity ProjectIdentity) error {
	identity = normalizeProjectIdentity(identity)
	if identity.Slug == "" {
		return errors.New("project identity: empty slug")
	}

	path, err := projectRegistryPath()
	if err != nil {
		return fmt.Errorf("project registry path: %w", err)
	}
	doc, err := readProjectRegistry(path)
	if err != nil {
		return err
	}

	replaced := false
	for i := range doc.Projects {
		if doc.Projects[i].Remote == identity.Remote && doc.Projects[i].Slug == identity.Slug {
			doc.Projects[i] = identity
			replaced = true
			break
		}
	}
	if !replaced {
		doc.Projects = append(doc.Projects, identity)
	}

	body, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return fmt.Errorf("project registry encode: %w", err)
	}
	body = append(body, '\n')
	if err := writeFileAtomic(path, body, projectRegistryPerm); err != nil {
		return fmt.Errorf("project registry save: %w", err)
	}
	return nil
}

// LookupLocalProject returns the local path registered for a canonical remote
// and slug pair. It reports false when the pair is unknown.
func LookupLocalProject(remote, slug string) (ProjectIdentity, bool, error) {
	want := ProjectIdentity{
		Remote: NormalizeGitRemote(remote),
		Slug:   strings.TrimSpace(slug),
	}
	path, err := projectRegistryPath()
	if err != nil {
		return ProjectIdentity{}, false, fmt.Errorf("project registry path: %w", err)
	}
	doc, err := readProjectRegistry(path)
	if err != nil {
		return ProjectIdentity{}, false, err
	}
	for _, entry := range doc.Projects {
		if entry.Remote == want.Remote && entry.Slug == want.Slug {
			return entry, true, nil
		}
	}
	return ProjectIdentity{}, false, nil
}

func normalizeProjectIdentity(identity ProjectIdentity) ProjectIdentity {
	identity.Remote = NormalizeGitRemote(identity.Remote)
	identity.Slug = strings.TrimSpace(identity.Slug)
	if identity.LocalPath != "" {
		if cleaned, err := filepath.Abs(identity.LocalPath); err == nil {
			identity.LocalPath = filepath.Clean(cleaned)
		} else {
			identity.LocalPath = filepath.Clean(identity.LocalPath)
		}
	}
	if identity.Slug == "" && identity.LocalPath != "" {
		identity.Slug = filepath.Base(identity.LocalPath)
	}
	return identity
}

func readProjectRegistry(path string) (projectRegistryDocument, error) {
	doc := projectRegistryDocument{Version: projectRegistryVersion}
	raw, err := os.ReadFile(filepath.Clean(path))
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return doc, nil
		}
		return doc, fmt.Errorf("project registry read: %w", err)
	}
	if len(strings.TrimSpace(string(raw))) == 0 {
		return doc, nil
	}
	if uerr := json.Unmarshal(raw, &doc); uerr != nil {
		return doc, fmt.Errorf("project registry decode %s: %w", path, uerr)
	}
	if doc.Version == 0 {
		doc.Version = projectRegistryVersion
	}
	return doc, nil
}
