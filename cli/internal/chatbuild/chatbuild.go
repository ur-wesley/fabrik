// Package chatbuild runs one fixed, allowlisted project build for a Fabrik
// chat turn.
//
// A chat turn may ask Fabrik to build; that request must not become a general
// shell. Run therefore accepts only a small set of exact targets, maps each to
// a literal argv and never passes user text to a shell:
//
//	flutter web | flutter build web [--release] -> flutter build web [--release]
//	go build | go build ./...                   -> go build ./...
//	npm run build                               -> npm run build
//	bun run build                               -> bun run build
//
// The build executes in a disposable copy of the project: version control
// metadata, installed dependencies, earlier build output and Fabrik's local
// store are skipped, symlinks are never followed and the source checkout is
// never written to. A successful build's artifact directory is copied to a
// fresh temporary directory outside the project and named in the returned
// message. Nothing is deployed.
//
// Limits: the project copy is capped at 20k files and 512 MiB, each captured
// command stream at 256 KiB, and a build without a caller deadline stops after
// 20 minutes. Symlinked sources are skipped rather than followed, so a project
// that depends on them does not build here and should be built by hand.
package chatbuild

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	// defaultBuildTimeout bounds one build when the caller sets no deadline.
	defaultBuildTimeout = 20 * time.Minute
	// maxReportedOutput bounds how much command output a message quotes.
	maxReportedOutput = 4 * 1024
	// maxProjectFiles and maxProjectBytes bound the isolated project copy.
	maxProjectFiles = 20_000
	maxProjectBytes = 512 << 20
	// maxArtifactFiles and maxArtifactBytes bound the published output copy.
	maxArtifactFiles = 20_000
	maxArtifactBytes = 1024 << 20
	// maxPackageJSONBytes bounds how much package.json is read.
	maxPackageJSONBytes = 1 << 20
	// maxQuotedTarget bounds how much of a rejected target is echoed back.
	maxQuotedTarget = 120
)

// FailureKind classifies why a build stopped without success.
type FailureKind string

const (
	// KindUnsupported means the target is not on the fixed allowlist.
	KindUnsupported FailureKind = "unsupported-target"
	// KindSetup means the project lacks a prerequisite (SDK, web target, script).
	KindSetup FailureKind = "setup-required"
	// KindCopy means the isolated project copy failed or exceeded its budget.
	KindCopy FailureKind = "copy-failed"
	// KindBuild means the build command itself exited unsuccessfully.
	KindBuild FailureKind = "build-failed"
	// KindCanceled means the caller canceled the build or it hit the time limit.
	KindCanceled FailureKind = "canceled"
	// KindOutput means the build passed but its output could not be published.
	KindOutput FailureKind = "output-failed"
)

// Error is a build failure whose message is safe to show to the user.
type Error struct {
	Cause            error
	Message          string
	Kind             FailureKind
	MissingWebTarget bool
}

// Error implements error.
func (e *Error) Error() string { return string(e.Kind) + ": " + e.Message }

// Unwrap exposes the underlying technical error, if any.
func (e *Error) Unwrap() error { return e.Cause }

// targetKind selects the preflight rules for one allowlisted command shape.
type targetKind int

const (
	kindFlutterWeb targetKind = iota
	kindGoBuild
	kindNodeBuild
)

// buildTarget is one fixed command: a label, a binary and its literal argv.
type buildTarget struct {
	display     string
	key         string
	tool        string
	outputLabel string
	args        []string
	artifacts   []string
	kind        targetKind
}

// projectInfo is the resolved project directory inside the repository.
type projectInfo struct {
	dir string
	rel string
}

// Run runs one allowlisted build of the project at repo.
//
// target matches case- and whitespace-insensitively against the fixed
// allowlist described in the package documentation; anything else is refused
// before a process starts. The returned message names the build, any published
// output directory and whether the repository was left untouched. Run never
// deploys, never edits sources and never invokes a shell.
func Run(ctx context.Context, repo, target string) (string, error) {
	return run(ctx, repo, target, osRunner{})
}

func run(ctx context.Context, repo, target string, r runner) (string, error) {
	if ctxErr := ctx.Err(); ctxErr != nil {
		return "", canceledError(ctxErr)
	}
	spec, err := resolveTarget(target)
	if err != nil {
		return "", err
	}
	root, err := resolveRepoRoot(repo)
	if err != nil {
		return "", err
	}
	project, err := preflight(root, spec, r)
	if err != nil {
		return "", err
	}
	workDir, err := os.MkdirTemp("", "fabrik-chatbuild-*")
	if err != nil {
		return "", &Error{
			Kind:    KindCopy,
			Message: "a temporary build directory could not be created: " + err.Error() + "; nothing was executed.",
			Cause:   err,
		}
	}
	defer removeAllQuietly(workDir)
	buildRoot := filepath.Join(workDir, "project")
	if _, copyErr := copyTree(ctx, root, buildRoot, projectCopyLimits()); copyErr != nil {
		return "", copyFailure(copyErr)
	}
	buildDir := buildRoot
	if project.rel != "" {
		buildDir = filepath.Join(buildRoot, project.rel)
	}
	buildCtx, cancel := withBuildTimeout(ctx)
	defer cancel()
	stdout, runErr := r.RunIn(buildCtx, buildDir, spec.tool, spec.args...)
	if runErr != nil {
		return "", buildRunError(ctx, spec, stdout, runErr)
	}
	outputDir, publishErr := publishArtifact(ctx, spec, buildDir)
	if publishErr != nil {
		return "", publishErr
	}
	return successMessage(spec, outputDir), nil
}

// buildRunError maps a command error to a user-facing failure.
func buildRunError(ctx context.Context, spec buildTarget, stdout string, runErr error) error {
	if ctxErr := ctx.Err(); ctxErr != nil {
		return canceledError(ctxErr)
	}
	if errors.Is(runErr, context.DeadlineExceeded) {
		return &Error{
			Kind: KindCanceled,
			Message: fmt.Sprintf(
				"%s hit the %s time limit and was stopped; no repository files were changed.",
				spec.display, defaultBuildTimeout),
			Cause: runErr,
		}
	}
	return buildFailure(spec, stdout, runErr)
}

// withBuildTimeout applies the default build deadline unless one is set.
func withBuildTimeout(ctx context.Context) (context.Context, context.CancelFunc) {
	if _, ok := ctx.Deadline(); ok {
		return ctx, func() {}
	}
	return context.WithTimeout(ctx, defaultBuildTimeout)
}

// resolveTarget maps the requested target onto the allowlist.
func resolveTarget(raw string) (buildTarget, error) {
	norm := normalizeTarget(raw)
	if norm == "" || strings.ContainsAny(norm, ";&|<>`$()'\"\\\n\r\t") {
		return buildTarget{}, unsupportedTarget(raw)
	}
	if canonical, ok := targetAliases()[norm]; ok {
		norm = canonical
	}
	for _, spec := range targetTable() {
		if spec.display != norm {
			continue
		}
		spec.args = append([]string(nil), spec.args...)
		return spec, nil
	}
	return buildTarget{}, unsupportedTarget(raw)
}

// normalizeTarget lowercases the request and collapses whitespace.
func normalizeTarget(raw string) string {
	return strings.ToLower(strings.Join(strings.Fields(raw), " "))
}

// targetAliases maps the short spellings users type onto a table label.
func targetAliases() map[string]string {
	return map[string]string{
		"flutter web": "flutter build web",
		"go build":    "go build ./...",
	}
}

// targetTable is the complete allowlist. Arguments are literals and are never
// derived from user text.
func targetTable() []buildTarget {
	return []buildTarget{
		{
			key:         "flutter-web",
			display:     "flutter build web",
			tool:        "flutter",
			args:        []string{"build", "web"},
			kind:        kindFlutterWeb,
			artifacts:   []string{"build/web"},
			outputLabel: "Web output",
		},
		{
			key:         "flutter-web",
			display:     "flutter build web --release",
			tool:        "flutter",
			args:        []string{"build", "web", "--release"},
			kind:        kindFlutterWeb,
			artifacts:   []string{"build/web"},
			outputLabel: "Web output",
		},
		{
			key:         "go-build",
			display:     "go build ./...",
			tool:        "go",
			args:        []string{"build", "./..."},
			kind:        kindGoBuild,
			outputLabel: "Build output",
		},
		{
			key:         "npm-build",
			display:     "npm run build",
			tool:        "npm",
			args:        []string{"run", "build"},
			kind:        kindNodeBuild,
			artifacts:   []string{"dist", "build"},
			outputLabel: "Build output",
		},
		{
			key:         "bun-build",
			display:     "bun run build",
			tool:        "bun",
			args:        []string{"run", "build"},
			kind:        kindNodeBuild,
			artifacts:   []string{"dist", "build"},
			outputLabel: "Build output",
		},
	}
}

// supportedTargetList is the allowlist as human-readable text.
func supportedTargetList() string {
	return "`flutter web` / `flutter build web` (optionally `--release`), `go build`, " +
		"`npm run build`, `bun run build`"
}

// unsupportedTarget explains why nothing ran and what is available.
func unsupportedTarget(raw string) error {
	shown := strings.TrimSpace(raw)
	if shown == "" {
		shown = "(empty target)"
	} else {
		shown = tailText(shown, maxQuotedTarget)
	}
	return &Error{
		Kind: KindUnsupported,
		Message: fmt.Sprintf(
			"Available local builds include %s. I couldn't match %q, so nothing was executed. Which target should I build?",
			supportedTargetList(), shown),
	}
}

// resolveRepoRoot turns repo into an existing directory without symlinked
// indirection, so the copy walk starts at a real path.
func resolveRepoRoot(repo string) (string, error) {
	if strings.TrimSpace(repo) == "" {
		return "", &Error{Kind: KindSetup, Message: "no project directory was given for the build."}
	}
	abs, err := filepath.Abs(repo)
	if err != nil {
		return "", &Error{
			Kind:    KindSetup,
			Message: fmt.Sprintf("the project directory %q could not be resolved: %v.", repo, err),
			Cause:   err,
		}
	}
	info, err := os.Stat(abs)
	if err != nil || !info.IsDir() {
		return "", &Error{
			Kind:    KindSetup,
			Message: fmt.Sprintf("the project directory %s is not available, so nothing was built.", abs),
			Cause:   err,
		}
	}
	resolved, err := filepath.EvalSymlinks(abs)
	if err != nil {
		return "", &Error{
			Kind:    KindSetup,
			Message: fmt.Sprintf("the project directory %s could not be resolved: %v.", abs, err),
			Cause:   err,
		}
	}
	return resolved, nil
}

// preflight checks the setup each target needs before any copy or build.
func preflight(root string, spec buildTarget, r runner) (projectInfo, error) {
	switch spec.kind {
	case kindFlutterWeb:
		return preflightFlutter(root, spec, r)
	case kindGoBuild:
		return preflightGo(root, r)
	case kindNodeBuild:
		return preflightNode(root, spec, r)
	default:
		return projectInfo{}, &Error{Kind: KindUnsupported, Message: "internal error: unknown build kind."}
	}
}

// preflightFlutter finds the Flutter app, checks its web target and the SDK.
func preflightFlutter(root string, spec buildTarget, r runner) (projectInfo, error) {
	dir, err := findFlutterProject(root)
	if err != nil {
		return projectInfo{}, err
	}
	webDir := filepath.Join(dir, "web")
	webInfo, statErr := os.Stat(webDir)
	if statErr != nil || !webInfo.IsDir() {
		return projectInfo{}, &Error{
			MissingWebTarget: errors.Is(statErr, os.ErrNotExist),
			Kind:             KindSetup,
			Message: fmt.Sprintf(
				"The Flutter project at %s has no web/ directory, so it cannot build for the web yet. "+
					"Running `flutter create . --platforms=web` would change the project. I stopped before making changes.",
				labelProject(root, dir)),
			Cause: statErr,
		}
	}
	indexInfo, indexErr := os.Stat(filepath.Join(webDir, "index.html"))
	if indexErr != nil || !indexInfo.Mode().IsRegular() {
		return projectInfo{}, &Error{
			Kind: KindSetup,
			Message: fmt.Sprintf(
				"The Flutter web target at %s is incomplete: web/index.html is missing. "+
					"Repairing it changes project files, so Fabrik stopped here; repair the target and ask again.",
				labelProject(root, dir)),
			Cause: indexErr,
		}
	}
	if _, lookErr := r.LookPath(spec.tool); lookErr != nil {
		return projectInfo{}, &Error{
			Kind: KindSetup,
			Message: "The Flutter SDK is not on PATH, so `flutter build web` cannot run. " +
				"Install Flutter and make sure `flutter` is on PATH.",
			Cause: lookErr,
		}
	}
	return projectInfo{dir: dir, rel: mustRel(root, dir)}, nil
}

// preflightGo requires a module in the repository root and the Go toolchain.
func preflightGo(root string, r runner) (projectInfo, error) {
	info, err := os.Stat(filepath.Join(root, "go.mod"))
	if err != nil || !info.Mode().IsRegular() {
		return projectInfo{}, &Error{
			Kind: KindSetup,
			Message: "There is no go.mod in the repository root, so `go build ./...` has nothing to build. " +
				"Point Fabrik at a Go module or run the build yourself.",
			Cause: err,
		}
	}
	if _, lookErr := r.LookPath("go"); lookErr != nil {
		return projectInfo{}, &Error{
			Kind: KindSetup,
			Message: "The Go toolchain is not on PATH, so `go build ./...` cannot run. " +
				"Install Go or fix PATH and ask again.",
			Cause: lookErr,
		}
	}
	return projectInfo{dir: root}, nil
}

// preflightNode requires package.json with a build script and the CLI.
func preflightNode(root string, spec buildTarget, r runner) (projectInfo, error) {
	pkgPath := filepath.Join(root, "package.json")
	raw, err := readFileBounded(pkgPath, maxPackageJSONBytes)
	if err != nil {
		return projectInfo{}, &Error{
			Kind: KindSetup,
			Message: fmt.Sprintf(
				"There is no readable package.json in the repository root, so `%s` has nothing to build. "+
					"Point Fabrik at a Node project or run the build yourself.", spec.display),
			Cause: err,
		}
	}
	var pkg struct {
		Scripts map[string]string `json:"scripts"`
	}
	if jsonErr := json.Unmarshal(raw, &pkg); jsonErr != nil {
		return projectInfo{}, &Error{
			Kind:    KindSetup,
			Message: "package.json in the repository root is not valid JSON, so no build was attempted. Fix it and ask again.",
			Cause:   jsonErr,
		}
	}
	if _, ok := pkg.Scripts["build"]; !ok {
		return projectInfo{}, &Error{
			Kind: KindSetup,
			Message: fmt.Sprintf(
				"package.json in the repository root has no \"build\" script, so `%s` would fail. "+
					"Add one or run a different build yourself.",
				spec.display),
		}
	}
	if _, lookErr := r.LookPath(spec.tool); lookErr != nil {
		return projectInfo{}, &Error{
			Kind: KindSetup,
			Message: fmt.Sprintf(
				"The %s CLI is not on PATH, so `%s` cannot run. Install it or fix PATH and ask again.",
				spec.tool, spec.display),
			Cause: lookErr,
		}
	}
	return projectInfo{dir: root}, nil
}

// findFlutterProject locates the one Flutter app in root or root/mobile.
func findFlutterProject(root string) (string, error) {
	candidates := []string{root, filepath.Join(root, "mobile")}
	found := make([]string, 0, len(candidates))
	for _, dir := range candidates {
		if info, err := os.Stat(filepath.Join(dir, "pubspec.yaml")); err == nil && info.Mode().IsRegular() {
			found = append(found, dir)
		}
	}
	switch len(found) {
	case 0:
		return "", &Error{
			Kind: KindSetup,
			Message: "No Flutter project was found: expected pubspec.yaml in the repository root or in mobile/. " +
				"Nothing was executed.",
		}
	case 1:
		return found[0], nil
	}
	withWeb := make([]string, 0, len(found))
	for _, dir := range found {
		if info, err := os.Stat(filepath.Join(dir, "web")); err == nil && info.IsDir() {
			withWeb = append(withWeb, dir)
		}
	}
	if len(withWeb) == 1 {
		return withWeb[0], nil
	}
	return "", &Error{
		Kind: KindSetup,
		Message: fmt.Sprintf(
			"Two Flutter projects were found (%s and %s) and Fabrik will not guess which one to build. "+
				"Keep one app per repository, or run the build yourself.",
			labelProject(root, found[0]), labelProject(root, found[1])),
	}
}

// labelProject names a project directory relative to the repository.
func labelProject(root, dir string) string {
	if filepath.Clean(dir) == filepath.Clean(root) {
		return "the repository root"
	}
	rel, err := filepath.Rel(root, dir)
	if err != nil {
		return dir
	}
	return filepath.ToSlash(rel) + "/"
}

// mustRel returns dir relative to root, or "" when that is not possible.
func mustRel(root, dir string) string {
	rel, err := filepath.Rel(root, dir)
	if err != nil || rel == "." {
		return ""
	}
	return rel
}

// readFileBounded reads at most max bytes and rejects larger files.
func readFileBounded(path string, max int64) ([]byte, error) {
	//nolint:gosec // G304: path is a fixed config file inside the checked project.
	info, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	if info.Size() > max {
		return nil, fmt.Errorf("%s is larger than %d bytes", filepath.Base(path), max)
	}
	//nolint:gosec // G304: path is a fixed config file inside the checked project.
	return os.ReadFile(path)
}

// publishArtifact copies a produced artifact directory outside the project.
func publishArtifact(ctx context.Context, spec buildTarget, buildDir string) (string, error) {
	srcDir, ok, err := findArtifact(spec, buildDir)
	if err != nil {
		return "", &Error{
			Kind:    KindOutput,
			Message: "the build succeeded, but its output directory could not be inspected: " + err.Error(),
			Cause:   err,
		}
	}
	if !ok {
		return "", nil
	}
	outDir, err := os.MkdirTemp("", "fabrik-"+spec.key+"-out-*")
	if err != nil {
		return "", &Error{
			Kind:    KindOutput,
			Message: "the build succeeded, but a temporary output directory could not be created: " + err.Error(),
			Cause:   err,
		}
	}
	stats, copyErr := copyTree(ctx, srcDir, outDir, artifactCopyLimits())
	if copyErr != nil {
		removeAllQuietly(outDir)
		return "", &Error{
			Kind:    KindOutput,
			Message: "the build succeeded, but its output could not be copied to a temporary directory: " + copyErr.Error(),
			Cause:   copyErr,
		}
	}
	if stats.files == 0 {
		removeAllQuietly(outDir)
		return "", nil
	}
	return outDir, nil
}

// findArtifact returns the first non-empty artifact directory of spec.
func findArtifact(spec buildTarget, buildDir string) (string, bool, error) {
	for _, rel := range spec.artifacts {
		dir := filepath.Join(buildDir, filepath.FromSlash(rel))
		entries, err := os.ReadDir(dir)
		if err != nil {
			if errors.Is(err, os.ErrNotExist) {
				continue
			}
			return "", false, err
		}
		if len(entries) > 0 {
			return dir, true, nil
		}
	}
	return "", false, nil
}

// successMessage describes a finished build and where its output went.
func successMessage(spec buildTarget, outputDir string) string {
	lines := []string{spec.display + " succeeded."}
	if outputDir != "" {
		lines = append(lines,
			spec.outputLabel+": "+outputDir,
			"The output is in a temporary directory and nothing was deployed.",
			"Serve that directory with any static file server.")
	} else {
		lines = append(lines, "No build artifact directory was produced, so this was a compile check only.")
	}
	lines = append(lines, "The build ran in a temporary copy of your project.")
	return strings.Join(lines, "\n")
}

// buildFailure reports a command that ran and failed, quoting bounded output.
func buildFailure(spec buildTarget, stdout string, cause error) error {
	details := make([]string, 0, 2)
	if tail := tailText(stdout, maxReportedOutput); tail != "" {
		details = append(details, tail)
	}
	if tail := tailText(cause.Error(), maxReportedOutput); tail != "" {
		details = append(details, tail)
	}
	report := strings.Join(details, "\n")
	if report == "" {
		report = "(the command produced no output)"
	}
	return &Error{
		Kind: KindBuild,
		Message: fmt.Sprintf(
			"%s failed in a temporary copy of your project.\n%s",
			spec.display, report),
		Cause: cause,
	}
}

// copyFailure maps a copy error to a user-facing failure.
func copyFailure(cause error) error {
	if errors.Is(cause, errCopyLimit) {
		return &Error{
			Kind: KindCopy,
			Message: fmt.Sprintf(
				"The project exceeds the isolated build copy budget (%d files or %d MiB), so nothing was executed. "+
					"Run the build yourself, or trim the project and ask again.",
				maxProjectFiles, maxProjectBytes>>20),
			Cause: cause,
		}
	}
	if errors.Is(cause, context.Canceled) || errors.Is(cause, context.DeadlineExceeded) {
		return canceledError(cause)
	}
	return &Error{
		Kind:    KindCopy,
		Message: "The project could not be copied for an isolated build: " + cause.Error() + ". Nothing was executed.",
		Cause:   cause,
	}
}

// canceledError reports cancellation without claiming any mutation.
func canceledError(cause error) error {
	return &Error{
		Kind:    KindCanceled,
		Message: "The build was canceled; no repository files were changed.",
		Cause:   cause,
	}
}

// tailText trims s and keeps at most max bytes of its tail on a rune boundary.
func tailText(s string, max int) string {
	s = strings.TrimSpace(s)
	if max <= 0 || len(s) <= max {
		return s
	}
	cut := s[len(s)-max:]
	for len(cut) > 0 && !utf8.RuneStart(cut[0]) {
		cut = cut[1:]
	}
	return "..." + cut
}
