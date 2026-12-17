// Package projectcreate creates a new local project folder with optional git
// and Fabrik initialization. It is shared by the Home API, the canvas API and
// the MCP tools so every creation path applies the same name and overwrite
// safety rules.
package projectcreate

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
	"unicode"

	fabrikexec "github.com/ur-wesley/fabrik/cli/internal/exec"
	"github.com/ur-wesley/fabrik/cli/internal/initer"
)

// reservedWindowsNames are Windows device names that cannot be used as a
// directory name, with or without an extension, regardless of case.
var reservedWindowsNames = map[string]bool{ //nolint:gochecknoglobals // read-only reserved-name table.
	"CON": true, "PRN": true, "AUX": true, "NUL": true,
	"COM1": true, "COM2": true, "COM3": true, "COM4": true, "COM5": true,
	"COM6": true, "COM7": true, "COM8": true, "COM9": true,
	"LPT1": true, "LPT2": true, "LPT3": true, "LPT4": true, "LPT5": true,
	"LPT6": true, "LPT7": true, "LPT8": true, "LPT9": true,
}

// ValidateName requires name to be one plain local folder name that is safe to
// create under a parent directory on every supported platform.
func ValidateName(name string) error {
	if name == "" {
		return errors.New("fabrik: project name is required")
	}
	if name == "." || name == ".." {
		return fmt.Errorf("fabrik: invalid project name %q", name)
	}
	if strings.HasPrefix(name, "-") {
		return fmt.Errorf("fabrik: project name %q must not start with '-'", name)
	}
	for _, r := range name {
		if r == '/' || r == '\\' {
			return fmt.Errorf("fabrik: project name %q must be a single folder name", name)
		}
		if unicode.IsSpace(r) || r <= ' ' || r == 0x7f {
			return fmt.Errorf("fabrik: project name %q must not contain whitespace or control characters", name)
		}
	}
	if !filepath.IsLocal(name) {
		return fmt.Errorf("fabrik: invalid project name %q", name)
	}
	if strings.HasSuffix(name, ".") || strings.HasSuffix(name, " ") {
		return fmt.Errorf("fabrik: project name %q must not end with a dot or space", name)
	}
	stem := name
	if dot := strings.IndexByte(stem, '.'); dot >= 0 {
		stem = stem[:dot]
	}
	if reservedWindowsNames[strings.ToUpper(stem)] {
		return fmt.Errorf("fabrik: project name %q is a reserved Windows device name", name)
	}
	return nil
}

// CreateOptions configures one new project folder.
type CreateOptions struct {
	Name       string
	ParentDir  string
	Title      string
	Apps       []string
	GitInit    bool
	FabrikInit bool
}

// CreateResult reports what Create created.
type CreateResult struct {
	Path              string   `json:"path"`
	Title             string   `json:"title"`
	GitInitialized    bool     `json:"git_initialized"`
	FabrikInitialized bool     `json:"fabrik_initialized"`
	Warnings          []string `json:"warnings,omitempty"`
}

// Create creates a new project folder under ParentDir. An existing destination
// is always refused, never overwritten; a fatal git or Fabrik init failure rolls
// the new folder back.
func Create(ctx context.Context, opts CreateOptions) (CreateResult, error) {
	if err := ValidateName(opts.Name); err != nil {
		return CreateResult{}, err
	}
	if ctx == nil {
		ctx = context.Background()
	}
	parent := strings.TrimSpace(opts.ParentDir)
	if parent == "" {
		return CreateResult{}, errors.New("fabrik: parent directory is required")
	}
	absParent, err := filepath.Abs(parent)
	if err != nil {
		return CreateResult{}, fmt.Errorf("fabrik: invalid parent directory %q: %w", parent, err)
	}
	info, err := os.Stat(absParent)
	if err != nil {
		if os.IsNotExist(err) {
			return CreateResult{}, fmt.Errorf("fabrik: parent directory %q does not exist", parent)
		}
		return CreateResult{}, fmt.Errorf("fabrik: parent directory %q unreadable: %w", parent, err)
	}
	if !info.IsDir() {
		return CreateResult{}, fmt.Errorf("fabrik: parent path %q is not a directory", parent)
	}

	dest := filepath.Join(absParent, opts.Name)
	if _, statErr := os.Lstat(dest); statErr == nil {
		return CreateResult{}, fmt.Errorf("fabrik: destination %q already exists", dest)
	} else if !os.IsNotExist(statErr) {
		return CreateResult{}, fmt.Errorf("fabrik: cannot inspect destination %q: %w", dest, statErr)
	}
	if err := os.Mkdir(dest, 0o750); err != nil {
		return CreateResult{}, fmt.Errorf("fabrik: create project folder %q: %w", dest, err)
	}

	if opts.GitInit {
		if err := runGitInit(ctx, dest); err != nil {
			removeCreatedProject(dest)
			return CreateResult{}, err
		}
	}
	if opts.FabrikInit {
		initErr := initer.Init(ctx, initer.Config{
			RepoPath:   dest,
			Apps:       opts.Apps,
			Yes:        true,
			SkipChecks: true,
			JSON:       true,
		}, initer.Deps{Out: io.Discard})
		if initErr != nil {
			removeCreatedProject(dest)
			return CreateResult{}, fmt.Errorf("fabrik: initialize project %q: %w", dest, initErr)
		}
	}

	title := strings.TrimSpace(opts.Title)
	if title == "" {
		title = opts.Name
	}
	return CreateResult{
		Path:              dest,
		Title:             title,
		GitInitialized:    opts.GitInit,
		FabrikInitialized: opts.FabrikInit,
	}, nil
}

// removeCreatedProject rolls back a folder this call created after a fatal
// initialization step. Cleanup is best-effort; the original error is returned.
func removeCreatedProject(dest string) {
	//nolint:errcheck,gosec // best-effort rollback of the folder created by this call.
	os.RemoveAll(dest)
}

// runGitInit runs `git init` inside dest without prompting or flashing a
// console window on Windows.
func runGitInit(ctx context.Context, dest string) error {
	if _, ok := ctx.Deadline(); !ok {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, 60*time.Second)
		defer cancel()
	}
	//nolint:gosec // G204: runs the fixed git binary with a fixed init argument in the new folder.
	cmd := exec.CommandContext(ctx, "git", "init")
	fabrikexec.ConfigureProcessTree(cmd)
	cmd.Dir = dest
	cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0")
	out, err := cmd.CombinedOutput()
	if err != nil {
		msg := strings.TrimSpace(string(out))
		if msg == "" {
			msg = err.Error()
		}
		return fmt.Errorf("fabrik: git init in %q: %s", dest, msg)
	}
	return nil
}
