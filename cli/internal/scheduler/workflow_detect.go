package scheduler

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"

	iexec "github.com/ur-wesley/fabrik/cli/internal/exec"
	"github.com/ur-wesley/fabrik/cli/internal/flowcatalog"
)

var (
	awsAccessKeyRe = regexp.MustCompile(`AKIA[0-9A-Z]{16}`)
	privateKeyRe   = regexp.MustCompile(`-----BEGIN [A-Z0-9 ]*PRIVATE KEY-----`)
)

// DetectRepoGateCommands inspects repoPath for Go, Bun/Node, Rust, Python, or Taskfile/Makefile
// toolchains and returns local CI shell commands matching profile ("fast", "lint", "build", or "full").
func DetectRepoGateCommands(repoPath, profile string) []string {
	repo := strings.TrimSpace(repoPath)
	if repo == "" {
		return nil
	}
	profile = strings.ToLower(strings.TrimSpace(profile))
	if profile == "" {
		profile = "full"
	}

	var cmds []string
	cmds = append(cmds, detectGoCommands(repo, profile)...)
	cmds = append(cmds, detectJSCommands(repo, profile)...)
	cmds = append(cmds, detectRustCommands(repo, profile)...)
	cmds = append(cmds, detectPythonCommands(repo, profile)...)

	if len(cmds) == 0 {
		if fileExists(filepath.Join(repo, "Taskfile.yml")) || fileExists(filepath.Join(repo, "Taskfile.yaml")) {
			cmds = append(cmds, "task --status")
		} else if fileExists(filepath.Join(repo, "Makefile")) {
			cmds = append(cmds, "make test")
		} else if isGitDir(repo) {
			cmds = append(cmds, "git status --short")
		}
	}
	return dedupeStrings(cmds)
}

func detectGoCommands(repo, profile string) []string {
	var dirs []string
	if fileExists(filepath.Join(repo, "go.mod")) {
		dirs = append(dirs, "")
	}
	if fileExists(filepath.Join(repo, "cli", "go.mod")) {
		dirs = append(dirs, "cli")
	}
	if fileExists(filepath.Join(repo, "gui", "go.mod")) {
		dirs = append(dirs, "gui")
	}
	var cmds []string
	for _, sub := range dirs {
		prefix := ""
		if sub != "" {
			prefix = "cd " + sub + " && "
		}
		if profile == "lint" {
			cmds = append(cmds, prefix+"go vet ./...")
			continue
		}
		if profile == "build" {
			cmds = append(cmds, prefix+"go build ./...")
			continue
		}
		cmds = append(cmds, prefix+"go test ./...")
		if profile == "full" {
			cmds = append(cmds, prefix+"go vet ./...", prefix+"go build ./...")
		}
	}
	return cmds
}

func detectJSCommands(repo, profile string) []string {
	var dirs []string
	if fileExists(filepath.Join(repo, "package.json")) {
		dirs = append(dirs, "")
	}
	if fileExists(filepath.Join(repo, "gui", "frontend", "package.json")) {
		dirs = append(dirs, "gui/frontend")
	}
	var cmds []string
	for _, sub := range dirs {
		pkgDir := repo
		prefix := ""
		if sub != "" {
			pkgDir = filepath.Join(repo, filepath.FromSlash(sub))
			prefix = "cd " + sub + " && "
		}
		scripts := readPackageScripts(filepath.Join(pkgDir, "package.json"))
		if len(scripts) == 0 {
			continue
		}
		runner := "npm"
		if fileExists(filepath.Join(pkgDir, "bun.lock")) ||
			fileExists(filepath.Join(pkgDir, "bun.lockb")) ||
			fileExists(filepath.Join(pkgDir, "bunfig.toml")) ||
			fileExists(filepath.Join(repo, "bun.lock")) {
			runner = "bun"
		}
		runCmd := func(name string) string {
			if runner == "bun" {
				if name == "test" {
					return prefix + "bun test"
				}
				return prefix + "bun run " + name
			}
			if name == "test" {
				return prefix + "npm test"
			}
			return prefix + "npm run " + name
		}

		order := jsScriptOrderForProfile(profile)
		for _, s := range order {
			if _, ok := scripts[s]; ok {
				cmds = append(cmds, runCmd(s))
			}
		}
		// Include bun test if bun.lock exists alongside test files even without a "test" script.
		_, hasTest := scripts["test"]
		if !hasTest && runner == "bun" && (profile == "fast" || profile == "full") && hasTestFiles(pkgDir) {
			cmds = append(cmds, prefix+"bun test")
		}
	}
	return cmds
}

func jsScriptOrderForProfile(profile string) []string {
	switch profile {
	case "fast":
		return []string{"test", "guard", "lint"}
	case "lint":
		return []string{"guard", "check", "lint", "typecheck"}
	case "build":
		return []string{"build"}
	default:
		return []string{"test", "guard", "check", "lint", "typecheck", "build"}
	}
}

func detectRustCommands(repo, profile string) []string {
	if !fileExists(filepath.Join(repo, "Cargo.toml")) {
		return nil
	}
	switch profile {
	case "lint":
		return []string{"cargo check"}
	case "build":
		return []string{"cargo build"}
	case "fast":
		return []string{"cargo test"}
	default:
		return []string{"cargo check", "cargo test"}
	}
}

func detectPythonCommands(repo, profile string) []string {
	hasPy := fileExists(filepath.Join(repo, "pyproject.toml")) || fileExists(filepath.Join(repo, "pytest.ini"))
	if !hasPy {
		return nil
	}
	var cmds []string
	if profile != "lint" && profile != "build" {
		cmds = append(cmds, "pytest")
	}
	if fileExists(filepath.Join(repo, "ruff.toml")) || fileContains(filepath.Join(repo, "pyproject.toml"), "[tool.ruff]") {
		cmds = append(cmds, "ruff check .")
	}
	return cmds
}

func readPackageScripts(path string) map[string]string {
	// #nosec G304 -- path is a repo-joined package.json built by DetectRepoGateCommands, not user input.
	b, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	var pkg struct {
		Scripts map[string]string `json:"scripts"`
	}
	if err := json.Unmarshal(b, &pkg); err != nil {
		return nil
	}
	return pkg.Scripts
}

func hasTestFiles(dir string) bool {
	found := false
	// The callback swallows per-entry errors by design; partial results stand.
	if werr := filepath.WalkDir(filepath.Join(dir, "src"), func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() || found {
			return nil //nolint:nilerr // best-effort scan: skip unreadable entries.
		}
		name := d.Name()
		if strings.Contains(name, ".test.") || strings.Contains(name, ".spec.") {
			found = true
			return filepath.SkipAll
		}
		return nil
	}); werr != nil {
		return found
	}
	return found
}

// RunGitHygieneCheck scans modified and untracked files in repoPath for merge conflict markers,
// oversized files (>5 MiB), and common leaked secret patterns.
func RunGitHygieneCheck(ctx context.Context, repoPath string, node flowcatalog.PresetNode) (StepOutput, string, error) {
	repo := strings.TrimSpace(repoPath)
	if repo == "" || !isGitRepository(ctx, repo) {
		return StepOutput{NodeID: node.ID, Kind: node.Kind, Status: StepStatusPassed,
			Stdout:   "Not a git repository; hygiene check skipped.",
		}, "pass", nil
	}

	files, err := collectDirtyAndUntrackedFiles(ctx, repo)
	if err != nil {
		return StepOutput{NodeID: node.ID, Kind: node.Kind, Status: StepStatusFailed, Error: err.Error()}, "fail", err
	}

	const maxBinaryBytes = 5 * 1024 * 1024
	const maxScanBytes = 512 * 1024
	var findings []string
	for _, rel := range files {
		abs := filepath.Join(repo, filepath.FromSlash(rel))
		info, statErr := os.Stat(abs)
		if statErr != nil || info.IsDir() {
			continue
		}
		if info.Size() > maxBinaryBytes {
			findings = append(findings, fmt.Sprintf("%s: oversized file (%d bytes > 5 MiB)", rel, info.Size()))
			continue
		}
		if info.Size() > maxScanBytes {
			continue
		}
		// #nosec G304 -- abs is repo-joined with a git-status relative path; validated working tree.
		data, readErr := os.ReadFile(abs)
		if readErr != nil || bytes.IndexByte(data, 0) >= 0 {
			continue
		}
		text := string(data)
		for idx, line := range strings.Split(text, "\n") {
			trimmed := strings.TrimRight(line, "\r")
			if strings.HasPrefix(trimmed, "<<<<<<< ") || trimmed == "=======" || strings.HasPrefix(trimmed, ">>>>>>> ") {
				findings = append(findings, fmt.Sprintf("%s:%d: unresolved merge conflict marker", rel, idx+1))
				break
			}
		}
		if awsAccessKeyRe.MatchString(text) {
			findings = append(findings, fmt.Sprintf("%s: potential AWS access key detected", rel))
		}
		if privateKeyRe.MatchString(text) {
			findings = append(findings, fmt.Sprintf("%s: private key header detected", rel))
		}
	}

	payload := marshalPayload(map[string]any{
		"checked_files": len(files),
		"findings":      findings,
	})
	if len(findings) > 0 {
		msg := strings.Join(findings, "\n")
		return StepOutput{
			NodeID:   node.ID,
			Kind:     node.Kind,
			Status:   StepStatusFailed,
			Payload:  payload,
			Stderr:   msg,
			ExitCode: 1,
			Error:    fmt.Sprintf("git hygiene check found %d issue(s)", len(findings)),
		}, "fail", fmt.Errorf("git hygiene check found %d issue(s)", len(findings))
	}
	return StepOutput{
		NodeID:  node.ID,
		Kind:    node.Kind,
		Status:  StepStatusPassed,
		Payload: payload,
		Stdout: fmt.Sprintf("Checked %d changed/untracked file(s): no conflict markers, secrets, or oversized files.",
			len(files)),
	}, "pass", nil
}

func collectDirtyAndUntrackedFiles(ctx context.Context, repo string) ([]string, error) {
	// #nosec G204 -- fixed "git" binary; repo is a validated working-tree path, flags are constants.
	statusCmd := exec.CommandContext(ctx, "git", "-C", repo, "status", "--porcelain", "-uall")
	iexec.HideWindow(statusCmd)
	out, err := statusCmd.Output()
	if err != nil {
		return nil, err
	}
	var files []string
	for _, rawLine := range strings.Split(string(out), "\n") {
		line := strings.TrimRight(rawLine, "\r")
		if len(line) < 4 {
			continue
		}
		// Deleted entries start with 'D' in index/worktree and have no file to read.
		if line[0] == 'D' || line[1] == 'D' {
			continue
		}
		pathPart := strings.TrimSpace(line[3:])
		if idx := strings.LastIndex(pathPart, " -> "); idx >= 0 {
			pathPart = strings.TrimSpace(pathPart[idx+4:])
		}
		if pathPart != "" {
			files = append(files, filepath.ToSlash(pathPart))
		}
	}
	return dedupeStrings(files), nil
}

func fileExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}

func isGitDir(repo string) bool {
	info, err := os.Stat(filepath.Join(repo, ".git"))
	return err == nil && info.IsDir()
}

func fileContains(path, substr string) bool {
	// #nosec G304 -- path is a repo-joined config filename built by DetectRepoGateCommands.
	b, err := os.ReadFile(path)
	return err == nil && strings.Contains(string(b), substr)
}

func dedupeStrings(in []string) []string {
	seen := make(map[string]bool, len(in))
	var out []string
	for _, s := range in {
		if s == "" || seen[s] {
			continue
		}
		seen[s] = true
		out = append(out, s)
	}
	return out
}
