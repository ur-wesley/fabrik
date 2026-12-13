package chatbuild

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// fakeRunner scripts tool discovery and builds without spawning processes.
type fakeRunner struct {
	onRun    func(dir string, args []string) error
	path     map[string]bool
	outputs  map[string]string
	failures map[string]error
	lookErr  error
	calls    []string
	dirs     []string
}

func newFakeRunner(tools ...string) *fakeRunner {
	f := &fakeRunner{
		path:     make(map[string]bool, len(tools)),
		outputs:  map[string]string{},
		failures: map[string]error{},
	}
	for _, tool := range tools {
		f.path[tool] = true
	}
	return f
}

func (f *fakeRunner) LookPath(name string) (string, error) {
	if f.lookErr != nil {
		return "", f.lookErr
	}
	if f.path[name] {
		return "/fake/bin/" + name, nil
	}
	return "", errors.New(name + " not found on PATH")
}

func (f *fakeRunner) RunIn(ctx context.Context, dir, name string, args ...string) (string, error) {
	key := strings.Join(append([]string{name}, args...), " ")
	f.calls = append(f.calls, key)
	f.dirs = append(f.dirs, dir)
	if ctxErr := ctx.Err(); ctxErr != nil {
		return f.outputs[key], ctxErr
	}
	if f.onRun != nil {
		if runErr := f.onRun(dir, args); runErr != nil {
			return f.outputs[key], runErr
		}
	}
	if failErr, ok := f.failures[key]; ok {
		return f.outputs[key], failErr
	}
	return f.outputs[key], nil
}

// writeRepoFile writes rel under root, creating parent directories.
func writeRepoFile(t *testing.T, root, rel, body string) {
	t.Helper()
	path := filepath.Join(root, filepath.FromSlash(rel))
	require.NoError(t, os.MkdirAll(filepath.Dir(path), dirPerm))
	require.NoError(t, os.WriteFile(path, []byte(body), 0o644))
}

// flutterApp writes the minimum tree of a Flutter app with a web target.
func flutterApp(t *testing.T, root string) {
	t.Helper()
	writeRepoFile(t, root, "pubspec.yaml", "name: demo\ndependencies:\n  flutter:\n    sdk: flutter\n")
	writeRepoFile(t, root, "web/index.html", "<html>app</html>")
	writeRepoFile(t, root, "lib/main.dart", "void main() {}\n")
}

// webBuildOutput simulates `flutter build web` writing build/web.
func webBuildOutput(dir string, _ []string) error {
	outDir := filepath.Join(dir, "build", "web")
	if err := os.MkdirAll(outDir, dirPerm); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(outDir, "index.html"), []byte("built"), 0o644)
}

// distBuildOutput simulates `npm run build` writing dist.
func distBuildOutput(dir string, _ []string) error {
	outDir := filepath.Join(dir, "dist")
	if err := os.MkdirAll(outDir, dirPerm); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(outDir, "app.js"), []byte("bundle"), 0o644)
}

// requireRunError asserts a typed failure of the wanted kind.
func requireRunError(t *testing.T, err error, kind FailureKind) *Error {
	t.Helper()
	require.Error(t, err)
	var buildErr *Error
	require.True(t, errors.As(err, &buildErr), "expected *chatbuild.Error, got %T: %v", err, err)
	require.Equal(t, kind, buildErr.Kind, buildErr.Message)
	return buildErr
}

// publishedPath returns the output directory named in msg and registers cleanup.
func publishedPath(t *testing.T, msg string) string {
	t.Helper()
	line := ""
	for _, candidate := range strings.Split(msg, "\n") {
		if strings.HasPrefix(candidate, "Web output: ") || strings.HasPrefix(candidate, "Build output: ") {
			line = candidate
			break
		}
	}
	require.NotEmpty(t, line, "no output location in message:\n%s", msg)
	_, rawPath, found := strings.Cut(line, ": ")
	require.True(t, found, line)
	outDir := strings.TrimSpace(rawPath)
	require.DirExists(t, outDir)
	t.Cleanup(func() { removeAllQuietly(outDir) })
	return outDir
}

func TestRunRejectsUnsupportedTargets(t *testing.T) {
	targets := []string{
		"",
		"make",
		"make all",
		"flutter",
		"flutter run -d chrome",
		"flutter build appbundle",
		"flutter build web && rm -rf /",
		"flutter build web; echo done",
		"npm install",
		"npm run build -- --watch",
		"go test ./...",
		"bun build",
	}
	for _, target := range targets {
		t.Run(strings.ReplaceAll(target, "/", "_"), func(t *testing.T) {
			repo := t.TempDir()
			flutterApp(t, repo)
			fake := newFakeRunner("flutter", "go", "npm", "bun")
			_, err := run(context.Background(), repo, target, fake)
			buildErr := requireRunError(t, err, KindUnsupported)
			assert.Contains(t, buildErr.Message, "nothing was executed")
			assert.Empty(t, fake.calls)
		})
	}
}

func TestRunFlutterWebFromRepoRoot(t *testing.T) {
	repo := t.TempDir()
	flutterApp(t, repo)
	writeRepoFile(t, repo, ".git/config", "[core]\n")
	writeRepoFile(t, repo, "node_modules/pkg/index.js", "export {};\n")
	writeRepoFile(t, repo, "build/web/stale.html", "stale")

	var copied []string
	fake := newFakeRunner("flutter")
	fake.onRun = func(dir string, args []string) error {
		for _, name := range []string{".git", "node_modules", "build"} {
			if _, statErr := os.Stat(filepath.Join(dir, name)); !os.IsNotExist(statErr) {
				copied = append(copied, name)
			}
		}
		return webBuildOutput(dir, args)
	}

	msg, err := run(context.Background(), repo, "flutter web", fake)
	require.NoError(t, err)
	assert.Contains(t, msg, "flutter build web succeeded.")
	assert.Contains(t, msg, "nothing was deployed")
	assert.Contains(t, msg, "temporary copy of your project")
	require.Equal(t, []string{"flutter build web"}, fake.calls)
	assert.Empty(t, copied, "excluded directories were copied into the build tree")

	require.Len(t, fake.dirs, 1)
	assert.NotEqual(t, repo, fake.dirs[0])
	assert.True(t, strings.HasPrefix(fake.dirs[0], os.TempDir()), fake.dirs[0])

	outDir := publishedPath(t, msg)
	body, readErr := os.ReadFile(filepath.Join(outDir, "index.html"))
	require.NoError(t, readErr)
	assert.Equal(t, "built", string(body))
	assert.False(t, strings.HasPrefix(outDir, repo), "output must live outside the project")

	staleBody, staleErr := os.ReadFile(filepath.Join(repo, "build", "web", "stale.html"))
	require.NoError(t, staleErr)
	assert.Equal(t, "stale", string(staleBody), "source checkout must not be changed")
}

func TestRunFlutterWebFromMobileDir(t *testing.T) {
	repo := t.TempDir()
	mobile := filepath.Join(repo, "mobile")
	flutterApp(t, mobile)
	fake := newFakeRunner("flutter")
	fake.onRun = webBuildOutput

	msg, err := run(context.Background(), repo, "flutter build web", fake)
	require.NoError(t, err)
	assert.Contains(t, msg, "flutter build web succeeded.")
	require.Len(t, fake.dirs, 1)
	assert.Equal(t, "mobile", filepath.Base(fake.dirs[0]))
	assert.Equal(t, "project", filepath.Base(filepath.Dir(fake.dirs[0])))
	publishedPath(t, msg)
}

func TestRunFlutterWebMissingWebTarget(t *testing.T) {
	repo := t.TempDir()
	writeRepoFile(t, repo, "pubspec.yaml", "name: demo\n")
	writeRepoFile(t, repo, "lib/main.dart", "void main() {}\n")
	fake := newFakeRunner("flutter")

	_, err := run(context.Background(), repo, "flutter build web", fake)
	buildErr := requireRunError(t, err, KindSetup)
	assert.Contains(t, buildErr.Message, "no web/ directory")
	assert.Contains(t, buildErr.Message, "flutter create . --platforms=web")
	assert.Empty(t, fake.calls)
}

func TestRunFlutterWebNoProject(t *testing.T) {
	fake := newFakeRunner("flutter")
	_, err := run(context.Background(), t.TempDir(), "flutter web", fake)
	buildErr := requireRunError(t, err, KindSetup)
	assert.Contains(t, buildErr.Message, "No Flutter project")
	assert.Empty(t, fake.calls)
}

func TestRunFlutterWebAmbiguousProjects(t *testing.T) {
	repo := t.TempDir()
	flutterApp(t, repo)
	flutterApp(t, filepath.Join(repo, "mobile"))
	fake := newFakeRunner("flutter")

	_, err := run(context.Background(), repo, "flutter web", fake)
	buildErr := requireRunError(t, err, KindSetup)
	assert.Contains(t, buildErr.Message, "Two Flutter projects")
	assert.Empty(t, fake.calls)
}

func TestRunFlutterWebWithoutSDK(t *testing.T) {
	repo := t.TempDir()
	flutterApp(t, repo)
	fake := newFakeRunner()

	_, err := run(context.Background(), repo, "flutter web", fake)
	buildErr := requireRunError(t, err, KindSetup)
	assert.Contains(t, buildErr.Message, "Flutter SDK")
	assert.Empty(t, fake.calls)
}

func TestRunFlutterWebReleaseTarget(t *testing.T) {
	repo := t.TempDir()
	flutterApp(t, repo)
	fake := newFakeRunner("flutter")
	fake.onRun = webBuildOutput

	msg, err := run(context.Background(), repo, "flutter build web --release", fake)
	require.NoError(t, err)
	assert.Contains(t, msg, "flutter build web --release succeeded.")
	assert.Equal(t, []string{"flutter build web --release"}, fake.calls)
}

func TestRunFlutterWebBuildFailure(t *testing.T) {
	repo := t.TempDir()
	flutterApp(t, repo)
	fake := newFakeRunner("flutter")
	fake.outputs["flutter build web"] = "Building...\nCompiling lib/main.dart\n"
	fake.failures["flutter build web"] = errors.New("Error: Compilation failed for main.dart")

	_, err := run(context.Background(), repo, "flutter web", fake)
	buildErr := requireRunError(t, err, KindBuild)
	assert.Contains(t, buildErr.Message, "flutter build web failed")
	assert.Contains(t, buildErr.Message, "temporary copy of your project")
	assert.Contains(t, buildErr.Message, "Compilation failed for main.dart")
}

func TestRunFailureOutputIsBounded(t *testing.T) {
	repo := t.TempDir()
	flutterApp(t, repo)
	fake := newFakeRunner("flutter")
	huge := strings.Repeat("noise-", 20000)
	fake.outputs["flutter build web"] = huge
	fake.failures["flutter build web"] = errors.New(huge)

	_, err := run(context.Background(), repo, "flutter web", fake)
	buildErr := requireRunError(t, err, KindBuild)
	assert.LessOrEqual(t, len(buildErr.Message), 2*maxReportedOutput+512)
}

func TestRunFlutterWebCanceledBeforeStart(t *testing.T) {
	repo := t.TempDir()
	flutterApp(t, repo)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	fake := newFakeRunner("flutter")

	_, err := run(ctx, repo, "flutter web", fake)
	buildErr := requireRunError(t, err, KindCanceled)
	assert.Contains(t, buildErr.Message, "canceled")
	assert.Empty(t, fake.calls)
}

func TestRunFlutterWebCanceledDuringBuild(t *testing.T) {
	repo := t.TempDir()
	flutterApp(t, repo)
	ctx, cancel := context.WithCancel(context.Background())
	fake := newFakeRunner("flutter")
	fake.onRun = func(string, []string) error {
		cancel()
		return context.Canceled
	}

	_, err := run(ctx, repo, "flutter web", fake)
	buildErr := requireRunError(t, err, KindCanceled)
	assert.Contains(t, buildErr.Message, "canceled")
	require.Len(t, fake.calls, 1)
}

func TestRunGoBuild(t *testing.T) {
	repo := t.TempDir()
	writeRepoFile(t, repo, "go.mod", "module example.com/demo\n")
	writeRepoFile(t, repo, "main.go", "package main\n\nfunc main() {}\n")
	fake := newFakeRunner("go")

	msg, err := run(context.Background(), repo, "go build", fake)
	require.NoError(t, err)
	assert.Contains(t, msg, "go build ./... succeeded.")
	assert.Contains(t, msg, "compile check only")
	assert.Contains(t, msg, "temporary copy of your project")
	assert.Equal(t, []string{"go build ./..."}, fake.calls)
	require.Len(t, fake.dirs, 1)
	assert.NotEqual(t, repo, fake.dirs[0])
}

func TestRunGoBuildMissingModule(t *testing.T) {
	fake := newFakeRunner("go")
	_, err := run(context.Background(), t.TempDir(), "go build", fake)
	buildErr := requireRunError(t, err, KindSetup)
	assert.Contains(t, buildErr.Message, "go.mod")
	assert.Empty(t, fake.calls)
}

func TestRunNPMRunBuildPublishesDist(t *testing.T) {
	repo := t.TempDir()
	writeRepoFile(t, repo, "package.json", `{"name":"demo","scripts":{"build":"vite build"}}`)
	writeRepoFile(t, repo, "src/index.ts", "export {};\n")
	fake := newFakeRunner("npm")
	fake.onRun = distBuildOutput

	msg, err := run(context.Background(), repo, "npm run build", fake)
	require.NoError(t, err)
	assert.Contains(t, msg, "npm run build succeeded.")
	assert.Contains(t, msg, "Build output: ")
	assert.Equal(t, []string{"npm run build"}, fake.calls)

	outDir := publishedPath(t, msg)
	body, readErr := os.ReadFile(filepath.Join(outDir, "app.js"))
	require.NoError(t, readErr)
	assert.Equal(t, "bundle", string(body))
}

func TestRunNPMBuildWithoutBuildScript(t *testing.T) {
	repo := t.TempDir()
	writeRepoFile(t, repo, "package.json", `{"name":"demo","scripts":{"test":"bun test"}}`)
	fake := newFakeRunner("npm")

	_, err := run(context.Background(), repo, "npm run build", fake)
	buildErr := requireRunError(t, err, KindSetup)
	assert.Contains(t, buildErr.Message, `"build" script`)
	assert.Empty(t, fake.calls)
}

func TestRunNodeBuildWithoutCLI(t *testing.T) {
	repo := t.TempDir()
	writeRepoFile(t, repo, "package.json", `{"scripts":{"build":"vite build"}}`)
	fake := newFakeRunner()

	_, err := run(context.Background(), repo, "npm run build", fake)
	buildErr := requireRunError(t, err, KindSetup)
	assert.Contains(t, buildErr.Message, "npm CLI")
	assert.Empty(t, fake.calls)
}

func TestRunNodeBuildWithoutArtifact(t *testing.T) {
	repo := t.TempDir()
	writeRepoFile(t, repo, "package.json", `{"scripts":{"build":"vite build"}}`)
	fake := newFakeRunner("npm")

	msg, err := run(context.Background(), repo, "npm run build", fake)
	require.NoError(t, err)
	assert.Contains(t, msg, "No build artifact directory was produced")
}

func TestRunBunRunBuild(t *testing.T) {
	repo := t.TempDir()
	writeRepoFile(t, repo, "package.json", `{"scripts":{"build":"bun build ./src/index.ts --outdir dist"}}`)
	fake := newFakeRunner("bun")
	fake.onRun = distBuildOutput

	msg, err := run(context.Background(), repo, "bun run build", fake)
	require.NoError(t, err)
	assert.Contains(t, msg, "bun run build succeeded.")
	assert.Equal(t, []string{"bun run build"}, fake.calls)
	publishedPath(t, msg)
}

func TestRunNormalizesTargetWhitespaceAndCase(t *testing.T) {
	repo := t.TempDir()
	writeRepoFile(t, repo, "go.mod", "module example.com/demo\n")
	fake := newFakeRunner("go")

	_, err := run(context.Background(), repo, "  GO   Build  ", fake)
	require.NoError(t, err)
	assert.Equal(t, []string{"go build ./..."}, fake.calls)
}

func TestRunRejectsMissingRepo(t *testing.T) {
	fake := newFakeRunner("go")
	_, err := run(context.Background(), "", "go build", fake)
	buildErr := requireRunError(t, err, KindSetup)
	assert.Contains(t, buildErr.Message, "no project directory")
	assert.Empty(t, fake.calls)
}

func TestRunRejectsRepoThatIsAFile(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "repo.txt")
	require.NoError(t, os.WriteFile(file, []byte("x"), 0o644))
	fake := newFakeRunner("go")

	_, err := run(context.Background(), file, "go build", fake)
	buildErr := requireRunError(t, err, KindSetup)
	assert.Contains(t, buildErr.Message, "not available")
	assert.Empty(t, fake.calls)
}

func TestTailWriterKeepsTail(t *testing.T) {
	w := &tailWriter{max: 3}
	n, err := w.Write([]byte("abcdef"))
	require.NoError(t, err)
	assert.Equal(t, 6, n)
	assert.Equal(t, "def", w.String())

	_, err = w.Write([]byte("XY"))
	require.NoError(t, err)
	assert.Equal(t, "fXY", w.String())
}

func TestTailTextKeepsTail(t *testing.T) {
	assert.Equal(t, "short", tailText("  short  ", 10))
	tail := tailText("0123456789", 4)
	assert.Equal(t, "...6789", tail)
	assert.Equal(t, "", tailText("   ", 4))
}
