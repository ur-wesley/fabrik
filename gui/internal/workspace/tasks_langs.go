package workspace

import (
	"encoding/json"
	"encoding/xml"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"

	"github.com/BurntSushi/toml"
)

var (
	gradleRegisterRe = regexp.MustCompile(`tasks\.register(?:<[^>]+>)?\s*\(\s*["']([a-zA-Z0-9_-]+)["']`)
	gradleGroovyRe   = regexp.MustCompile(`(?m)^\s*task\s+([a-zA-Z0-9_-]+)\b`)
)

func parsePackageJSONTasks(c *taskCollector, d taskDir) {
	pkgPath := filepath.Join(d.abs, "package.json")
	if !fileExists(pkgPath) {
		return
	}
	data, err := os.ReadFile(pkgPath) //nolint:gosec // walk-discovered manifest path
	if err != nil {
		return
	}
	var pkg struct {
		Scripts map[string]string `json:"scripts"`
	}
	if err := json.Unmarshal(data, &pkg); err != nil {
		return
	}
	runner := detectJSRunner(d.abs, c.root)
	srcRel := joinRelPath(d.rel, "package.json")

	for name, script := range pkg.Scripts {
		name = strings.TrimSpace(name)
		if name == "" {
			continue
		}
		c.add(RepoTaskItem{
			Name:       name,
			Runner:     runner,
			RunnerBin:  runner,
			Command:    formatJSRunCommand(runner, name),
			RawCommand: script,
			SourceFile: srcRel,
			WorkingDir: d.rel,
		}, "")
	}

	if _, hasTest := pkg.Scripts["test"]; !hasTest && runner == "bun" && hasJSTestFiles(d.abs) {
		c.add(RepoTaskItem{
			Name:        "test",
			Runner:      "bun",
			RunnerBin:   "bun",
			Command:     "bun test",
			RawCommand:  "bun test",
			Description: "Run Bun test runner",
			SourceFile:  srcRel,
			WorkingDir:  d.rel,
			Category:    "test",
		}, "")
	}
}

func detectJSRunner(pkgDir, repoRoot string) string {
	for _, dir := range []string{pkgDir, repoRoot} {
		if fileExists(filepath.Join(dir, "bun.lock")) ||
			fileExists(filepath.Join(dir, "bun.lockb")) ||
			fileExists(filepath.Join(dir, "bunfig.toml")) {
			return "bun"
		}
		if fileExists(filepath.Join(dir, "pnpm-lock.yaml")) {
			return "pnpm"
		}
		if fileExists(filepath.Join(dir, "yarn.lock")) {
			return "yarn"
		}
		if fileExists(filepath.Join(dir, "package-lock.json")) {
			return "npm"
		}
	}
	return "npm"
}

func formatJSRunCommand(runner, script string) string {
	switch runner {
	case "yarn":
		return "yarn " + script
	case "npm":
		if script == "test" {
			return "npm test"
		}
		return "npm run " + script
	default:
		return runner + " run " + script
	}
}

func hasJSTestFiles(pkgDir string) bool {
	found := false
	//nolint:errcheck // best-effort: unreadable entries are skipped in the callback; nothing to report.
	_ = filepath.WalkDir(filepath.Join(pkgDir, "src"), func(_ string, entry os.DirEntry, err error) error {
		if err != nil || entry.IsDir() || found {
			return nil //nolint:nilerr // skip unreadable entries, continue walk
		}
		name := entry.Name()
		if strings.Contains(name, ".test.") || strings.Contains(name, ".spec.") {
			found = true
			return filepath.SkipAll
		}
		return nil
	})
	return found
}

func parseDenoTasks(c *taskCollector, d taskDir) {
	abs, name, ok := firstExistingFile(d.abs, "deno.json", "deno.jsonc")
	if !ok {
		return
	}
	data, err := os.ReadFile(abs) //nolint:gosec // walk-discovered manifest path
	if err != nil {
		return
	}
	clean := stripJSONComments(string(data))
	var doc struct {
		Tasks map[string]any `json:"tasks"`
	}
	if err := json.Unmarshal([]byte(clean), &doc); err != nil {
		return
	}
	srcRel := joinRelPath(d.rel, name)
	for taskName, raw := range doc.Tasks {
		rawCmd := ""
		switch v := raw.(type) {
		case string:
			rawCmd = v
		case map[string]any:
			rawCmd = stringField(v, "command")
		}
		c.add(RepoTaskItem{
			Name:       taskName,
			Runner:     "deno",
			RunnerBin:  "deno",
			Command:    "deno task " + taskName,
			RawCommand: rawCmd,
			SourceFile: srcRel,
			WorkingDir: d.rel,
		}, "")
	}
}

func stripJSONComments(input string) string {
	var b strings.Builder
	inStr := false
	escaped := false
	for i := 0; i < len(input); i++ {
		ch := input[i]
		if inStr {
			b.WriteByte(ch)
			if escaped {
				escaped = false
			} else if ch == '\\' {
				escaped = true
			} else if ch == '"' {
				inStr = false
			}
			continue
		}
		if ch == '"' {
			inStr = true
			b.WriteByte(ch)
			continue
		}
		if ch == '/' && i+1 < len(input) {
			if input[i+1] == '/' {
				for i < len(input) && input[i] != '\n' {
					i++
				}
				b.WriteByte('\n')
				continue
			}
			if input[i+1] == '*' {
				i += 2
				for i+1 < len(input) && (input[i] != '*' || input[i+1] != '/') {
					i++
				}
				i++
				continue
			}
		}
		b.WriteByte(ch)
	}
	return b.String()
}

func parseGoTasks(c *taskCollector, d taskDir) {
	if !fileExists(filepath.Join(d.abs, "go.mod")) {
		return
	}
	srcRel := joinRelPath(d.rel, "go.mod")
	base := []struct {
		name, cmd, desc, cat string
	}{
		{"go test", "go test ./...", "Run Go package tests", "test"},
		{"go vet", "go vet ./...", "Run Go static analyzer", "lint"},
		{"go build", "go build ./...", "Build all Go packages", "build"},
	}
	for _, b := range base {
		c.add(RepoTaskItem{
			Name:        b.name,
			Runner:      "go",
			RunnerBin:   "go",
			Command:     b.cmd,
			RawCommand:  b.cmd,
			Description: b.desc,
			SourceFile:  srcRel,
			WorkingDir:  d.rel,
			Category:    b.cat,
		}, "")
	}
	if fileExists(filepath.Join(d.abs, "main.go")) {
		c.add(RepoTaskItem{
			Name:        "go run .",
			Runner:      "go",
			RunnerBin:   "go",
			Command:     "go run .",
			RawCommand:  "go run .",
			Description: "Run Go main entrypoint",
			SourceFile:  joinRelPath(d.rel, "main.go"),
			WorkingDir:  d.rel,
			Category:    "dev",
		}, "")
	}
	cmdDir := filepath.Join(d.abs, "cmd")
	if entries, err := os.ReadDir(cmdDir); err == nil {
		for _, entry := range entries {
			if !entry.IsDir() {
				continue
			}
			mainPath := filepath.Join(cmdDir, entry.Name(), "main.go")
			if fileExists(mainPath) {
				target := "./cmd/" + entry.Name()
				c.add(RepoTaskItem{
					Name:        "go run " + target,
					Runner:      "go",
					RunnerBin:   "go",
					Command:     "go run " + target,
					RawCommand:  "go run " + target,
					Description: "Run Go binary entrypoint " + entry.Name(),
					SourceFile:  joinRelPath(d.rel, "cmd/"+entry.Name()+"/main.go"),
					WorkingDir:  d.rel,
					Category:    "dev",
				}, "")
			}
		}
	}
}

func parseCargoTasks(c *taskCollector, d taskDir) {
	cargoPath := filepath.Join(d.abs, "Cargo.toml")
	if !fileExists(cargoPath) {
		return
	}
	data, err := os.ReadFile(cargoPath) //nolint:gosec // walk-discovered manifest path
	if err != nil {
		return
	}
	var doc struct {
		Package   map[string]any   `toml:"package"`
		Workspace map[string]any   `toml:"workspace"`
		Bin       []map[string]any `toml:"bin"`
	}
	if _, err := toml.Decode(string(data), &doc); err != nil {
		return
	}
	srcRel := joinRelPath(d.rel, "Cargo.toml")
	suffix := ""
	if len(doc.Workspace) > 0 && len(doc.Package) == 0 {
		suffix = " --workspace"
	}
	stdCmds := []struct {
		name, cmd, desc, cat string
	}{
		{"cargo test", "cargo test" + suffix, "Run Rust test suite", "test"},
		{"cargo check", "cargo check" + suffix, "Typecheck Rust targets", "lint"},
		{"cargo clippy", "cargo clippy" + suffix, "Run Clippy lints", "lint"},
		{"cargo build", "cargo build" + suffix, "Build Rust targets", "build"},
	}
	for _, sc := range stdCmds {
		c.add(RepoTaskItem{
			Name:        sc.name,
			Runner:      "cargo",
			RunnerBin:   "cargo",
			Command:     sc.cmd,
			RawCommand:  sc.cmd,
			Description: sc.desc,
			SourceFile:  srcRel,
			WorkingDir:  d.rel,
			Category:    sc.cat,
		}, "")
	}
	if fileExists(filepath.Join(d.abs, "src", "main.rs")) {
		c.add(RepoTaskItem{
			Name:        "cargo run",
			Runner:      "cargo",
			RunnerBin:   "cargo",
			Command:     "cargo run",
			RawCommand:  "cargo run",
			Description: "Run Rust binary",
			SourceFile:  srcRel,
			WorkingDir:  d.rel,
			Category:    "dev",
		}, "")
	}
	for _, b := range doc.Bin {
		if binName := stringField(b, "name"); binName != "" {
			cmd := "cargo run --bin " + binName
			c.add(RepoTaskItem{
				Name:        "cargo run (" + binName + ")",
				Runner:      "cargo",
				RunnerBin:   "cargo",
				Command:     cmd,
				RawCommand:  cmd,
				Description: "Run binary target " + binName,
				SourceFile:  srcRel,
				WorkingDir:  d.rel,
				Category:    "dev",
			}, "")
		}
	}
}

func parseDartTasks(c *taskCollector, d taskDir) {
	pubPath := filepath.Join(d.abs, "pubspec.yaml")
	if !fileExists(pubPath) {
		return
	}
	data, err := os.ReadFile(pubPath) //nolint:gosec // walk-discovered manifest path
	if err != nil {
		return
	}
	runner := "dart"
	isFlutter := strings.Contains(string(data), "flutter")
	if isFlutter {
		runner = "flutter"
	}
	srcRel := joinRelPath(d.rel, "pubspec.yaml")

	base := []struct {
		name, cmd, desc, cat string
	}{
		{runner + " test", runner + " test", "Run " + runner + " tests", "test"},
		{runner + " analyze", runner + " analyze", "Analyze " + runner + " sources", "lint"},
		{runner + " pub get", runner + " pub get", "Resolve " + runner + " packages", "other"},
		{runner + " run", runner + " run", "Run the " + runner + " entrypoint", "dev"},
	}
	buildCmd := "dart compile exe bin/main.dart"
	buildDesc := "Compile the Dart executable"
	if isFlutter {
		buildCmd = "flutter build apk"
		buildDesc = "Build a Flutter APK"
	}
	for _, b := range base {
		c.add(RepoTaskItem{
			Name:        b.name,
			Runner:      runner,
			RunnerBin:   runner,
			Command:     b.cmd,
			RawCommand:  b.cmd,
			Description: b.desc,
			SourceFile:  srcRel,
			WorkingDir:  d.rel,
			Category:    b.cat,
		}, "")
	}
	c.add(RepoTaskItem{
		Name:        runner + " build",
		Runner:      runner,
		RunnerBin:   runner,
		Command:     buildCmd,
		RawCommand:  buildCmd,
		Description: buildDesc,
		SourceFile:  srcRel,
		WorkingDir:  d.rel,
		Category:    "build",
	}, "")
}

func parsePythonTasks(c *taskCollector, d taskDir) {
	pyPath := filepath.Join(d.abs, "pyproject.toml")
	hasPyproject := fileExists(pyPath)
	hasPytestIni := fileExists(filepath.Join(d.abs, "pytest.ini"))
	hasRuff := fileExists(filepath.Join(d.abs, "ruff.toml")) || fileExists(filepath.Join(d.abs, ".ruff.toml"))
	hasSetup := fileExists(filepath.Join(d.abs, "setup.py")) || fileExists(filepath.Join(d.abs, "requirements.txt"))
	if !hasPyproject && !hasPytestIni && !hasRuff && !hasSetup {
		return
	}

	useUV := fileExists(filepath.Join(d.abs, "uv.lock")) || fileExists(filepath.Join(c.root, "uv.lock"))
	usePoetry := fileExists(filepath.Join(d.abs, "poetry.lock")) || fileExists(filepath.Join(c.root, "poetry.lock"))

	prefix := ""
	runnerBin := "python"
	if useUV {
		prefix = "uv run "
		runnerBin = "uv"
	} else if usePoetry {
		prefix = "poetry run "
		runnerBin = "poetry"
	}

	hasPytestSection := false
	hasRuffSection := false
	if hasPyproject {
		hasPytestSection, hasRuffSection = parsePyprojectTasks(c, d, pyPath, prefix, runnerBin)
	}

	if hasPytestIni || hasPytestSection || dirExists(filepath.Join(d.abs, "tests")) {
		src := "pyproject.toml"
		if hasPytestIni {
			src = "pytest.ini"
		}
		bin := runnerBin
		if prefix == "" {
			bin = "pytest"
		}
		c.add(RepoTaskItem{
			Name:        "pytest",
			Runner:      "python",
			RunnerBin:   bin,
			Command:     prefix + "pytest",
			RawCommand:  prefix + "pytest",
			Description: "Run pytest suite",
			SourceFile:  joinRelPath(d.rel, src),
			WorkingDir:  d.rel,
			Category:    "test",
		}, "")
	}

	if hasRuff || hasRuffSection {
		src := "pyproject.toml"
		if fileExists(filepath.Join(d.abs, "ruff.toml")) {
			src = "ruff.toml"
		} else if fileExists(filepath.Join(d.abs, ".ruff.toml")) {
			src = ".ruff.toml"
		}
		bin := runnerBin
		if prefix == "" {
			bin = "ruff"
		}
		c.add(RepoTaskItem{
			Name:        "ruff check",
			Runner:      "python",
			RunnerBin:   bin,
			Command:     prefix + "ruff check .",
			RawCommand:  prefix + "ruff check .",
			Description: "Run Ruff linter",
			SourceFile:  joinRelPath(d.rel, src),
			WorkingDir:  d.rel,
			Category:    "lint",
		}, "")
	}
}

// parsePyprojectTasks adds script/pytest/ruff tasks from pyproject.toml.
// It reports whether pytest and ruff sections were found.
func parsePyprojectTasks(c *taskCollector, d taskDir, pyPath, prefix, runnerBin string) (bool, bool) {
	data, err := os.ReadFile(pyPath) //nolint:gosec // walk-discovered manifest path
	if err != nil {
		return false, false
	}
	var doc struct {
		Project struct {
			Scripts map[string]string `toml:"scripts"`
		} `toml:"project"`
		Tool struct {
			Poetry struct {
				Scripts map[string]any `toml:"scripts"`
			} `toml:"poetry"`
			Poe struct {
				Tasks map[string]any `toml:"tasks"`
			} `toml:"poe"`
			Pytest map[string]any `toml:"pytest"`
			Ruff   map[string]any `toml:"ruff"`
		} `toml:"tool"`
	}
	if _, derr := toml.Decode(string(data), &doc); derr != nil {
		return false, false
	}
	srcRel := joinRelPath(d.rel, "pyproject.toml")
	for name, target := range doc.Project.Scripts {
		c.add(RepoTaskItem{
			Name:       name,
			Runner:     "python",
			RunnerBin:  runnerBin,
			Command:    prefix + name,
			RawCommand: target,
			SourceFile: srcRel,
			WorkingDir: d.rel,
		}, "")
	}
	for name, target := range doc.Tool.Poetry.Scripts {
		raw := ""
		if s, ok := target.(string); ok {
			raw = s
		}
		c.add(RepoTaskItem{
			Name:       name,
			Runner:     "python",
			RunnerBin:  runnerBin,
			Command:    prefix + name,
			RawCommand: raw,
			SourceFile: srcRel,
			WorkingDir: d.rel,
		}, "")
	}
	for name, raw := range doc.Tool.Poe.Tasks {
		rawCmd := ""
		switch v := raw.(type) {
		case string:
			rawCmd = v
		case map[string]any:
			rawCmd = firstNonEmpty(stringField(v, "cmd"), stringField(v, "shell"), stringField(v, "script"))
		}
		c.add(RepoTaskItem{
			Name:       "poe " + name,
			Runner:     "python",
			RunnerBin:  runnerBin,
			Command:    prefix + "poe " + name,
			RawCommand: rawCmd,
			SourceFile: srcRel,
			WorkingDir: d.rel,
		}, "")
	}
	return len(doc.Tool.Pytest) > 0, len(doc.Tool.Ruff) > 0
}

func dirExists(p string) bool {
	fi, err := os.Stat(p)
	return err == nil && fi.IsDir()
}

func hasDotnetSolution(dir string) bool {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return false
	}
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		lower := strings.ToLower(entry.Name())
		if strings.HasSuffix(lower, ".sln") || strings.HasSuffix(lower, ".slnx") {
			return true
		}
	}
	return false
}

func parseDotnetTasks(c *taskCollector, d taskDir) {
	entries, err := os.ReadDir(d.abs)
	if err != nil {
		return
	}
	var slnName string
	var csprojs []string
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		name := entry.Name()
		lower := strings.ToLower(name)
		if (strings.HasSuffix(lower, ".sln") || strings.HasSuffix(lower, ".slnx")) && slnName == "" {
			slnName = name
		} else if strings.HasSuffix(lower, ".csproj") {
			csprojs = append(csprojs, name)
		}
	}
	if slnName != "" {
		srcRel := joinRelPath(d.rel, slnName)
		for _, op := range []struct {
			name, cmd, desc, cat string
		}{
			{"dotnet build", "dotnet build", "Build .NET solution", "build"},
			{"dotnet test", "dotnet test", "Run .NET solution tests", "test"},
			{"dotnet restore", "dotnet restore", "Restore NuGet packages", "build"},
			{"dotnet format", "dotnet format --verify-no-changes", "Verify .NET code formatting", "lint"},
		} {
			c.add(RepoTaskItem{
				Name:        op.name,
				Runner:      "dotnet",
				RunnerBin:   "dotnet",
				Command:     op.cmd,
				RawCommand:  op.cmd,
				Description: op.desc,
				SourceFile:  srcRel,
				WorkingDir:  d.rel,
				Category:    op.cat,
			}, "")
		}
	}

	for _, csproj := range csprojs {
		abs := filepath.Join(d.abs, csproj)
		info := inspectCsproj(abs)
		srcRel := joinRelPath(d.rel, csproj)
		projLabel := strings.TrimSuffix(csproj, filepath.Ext(csproj))

		if slnName == "" && (!c.hasRootSL || d.rel == "") {
			c.add(RepoTaskItem{
				Name:        "dotnet build",
				Runner:      "dotnet",
				RunnerBin:   "dotnet",
				Command:     "dotnet build",
				RawCommand:  "dotnet build",
				Description: "Build " + projLabel,
				SourceFile:  srcRel,
				WorkingDir:  d.rel,
				Category:    "build",
			}, "")
			if info.isTest {
				c.add(RepoTaskItem{
					Name:        "dotnet test",
					Runner:      "dotnet",
					RunnerBin:   "dotnet",
					Command:     "dotnet test",
					RawCommand:  "dotnet test",
					Description: "Test " + projLabel,
					SourceFile:  srcRel,
					WorkingDir:  d.rel,
					Category:    "test",
				}, "")
			}
		}

		if info.isRunnable {
			c.add(RepoTaskItem{
				Name:        "dotnet run (" + projLabel + ")",
				Runner:      "dotnet",
				RunnerBin:   "dotnet",
				Command:     "dotnet run",
				RawCommand:  "dotnet run",
				Description: "Run " + projLabel,
				SourceFile:  srcRel,
				WorkingDir:  d.rel,
				Category:    "dev",
			}, "")
			c.add(RepoTaskItem{
				Name:        "dotnet watch (" + projLabel + ")",
				Runner:      "dotnet",
				RunnerBin:   "dotnet",
				Command:     "dotnet watch run",
				RawCommand:  "dotnet watch run",
				Description: "Watch and run " + projLabel,
				SourceFile:  srcRel,
				WorkingDir:  d.rel,
				Category:    "dev",
			}, "")
		}
	}
}

type csprojSummary struct {
	isRunnable bool
	isTest     bool
}

func inspectCsproj(path string) csprojSummary {
	data, err := os.ReadFile(path) //nolint:gosec // walk-discovered project path
	if err != nil {
		return csprojSummary{}
	}
	var proj struct {
		SDK            string `xml:"Sdk,attr"`
		PropertyGroups []struct {
			OutputType    string `xml:"OutputType"`
			IsTestProject string `xml:"IsTestProject"`
		} `xml:"PropertyGroup"`
		ItemGroups []struct {
			PackageRefs []struct {
				Include string `xml:"Include,attr"`
			} `xml:"PackageReference"`
		} `xml:"ItemGroup"`
	}
	if err := xml.Unmarshal(data, &proj); err != nil {
		return csprojSummary{}
	}
	var out csprojSummary
	if strings.Contains(strings.ToLower(proj.SDK), "microsoft.net.sdk.web") {
		out.isRunnable = true
	}
	for _, pg := range proj.PropertyGroups {
		ot := strings.ToLower(strings.TrimSpace(pg.OutputType))
		if ot == "exe" || ot == "winexe" {
			out.isRunnable = true
		}
		if strings.EqualFold(strings.TrimSpace(pg.IsTestProject), "true") {
			out.isTest = true
		}
	}
	for _, ig := range proj.ItemGroups {
		for _, pkg := range ig.PackageRefs {
			inc := strings.ToLower(pkg.Include)
			if strings.Contains(inc, "microsoft.net.test.sdk") ||
				strings.Contains(inc, "xunit") ||
				strings.Contains(inc, "nunit") ||
				strings.Contains(inc, "mstest") {
				out.isTest = true
			}
		}
	}
	return out
}

func parseMavenTasks(c *taskCollector, d taskDir) {
	pomPath := filepath.Join(d.abs, "pom.xml")
	if !fileExists(pomPath) {
		return
	}
	data, err := os.ReadFile(pomPath) //nolint:gosec // walk-discovered manifest path
	if err != nil {
		return
	}
	srcRel := joinRelPath(d.rel, "pom.xml")
	cmdBin, wrapperAbs := resolveBuildWrapper(d.abs, c.root, "mvn", "mvnw", "mvnw.cmd")

	var pom struct {
		Packaging string `xml:"packaging"`
	}
	if xmlErr := xml.Unmarshal(data, &pom); xmlErr != nil {
		pom.Packaging = ""
	}
	lowerText := strings.ToLower(string(data))

	goals := []struct {
		name, goal, desc, cat string
	}{
		{"mvn test", "test", "Run Maven tests", "test"},
		{"mvn verify", "verify", "Run Maven verification checks", "test"},
		{"mvn package", "package", "Package Maven artifact", "build"},
		{"mvn clean", "clean", "Clean Maven target directory", "other"},
	}
	for _, g := range goals {
		c.add(RepoTaskItem{
			Name:        g.name,
			Runner:      "maven",
			RunnerBin:   "mvn",
			Command:     cmdBin + " " + g.goal,
			RawCommand:  cmdBin + " " + g.goal,
			Description: g.desc,
			SourceFile:  srcRel,
			WorkingDir:  d.rel,
			Category:    g.cat,
		}, wrapperAbs)
	}

	if strings.Contains(lowerText, "spring-boot-maven-plugin") {
		c.add(RepoTaskItem{
			Name:        "mvn spring-boot:run",
			Runner:      "maven",
			RunnerBin:   "mvn",
			Command:     cmdBin + " spring-boot:run",
			RawCommand:  cmdBin + " spring-boot:run",
			Description: "Run Spring Boot application",
			SourceFile:  srcRel,
			WorkingDir:  d.rel,
			Category:    "dev",
		}, wrapperAbs)
	}
	if strings.Contains(lowerText, "quarkus-maven-plugin") {
		c.add(RepoTaskItem{
			Name:        "mvn quarkus:dev",
			Runner:      "maven",
			RunnerBin:   "mvn",
			Command:     cmdBin + " quarkus:dev",
			RawCommand:  cmdBin + " quarkus:dev",
			Description: "Run Quarkus dev mode",
			SourceFile:  srcRel,
			WorkingDir:  d.rel,
			Category:    "dev",
		}, wrapperAbs)
	}
	if strings.Contains(lowerText, "exec-maven-plugin") {
		c.add(RepoTaskItem{
			Name:        "mvn exec:java",
			Runner:      "maven",
			RunnerBin:   "mvn",
			Command:     cmdBin + " exec:java",
			RawCommand:  cmdBin + " exec:java",
			Description: "Execute Java main class",
			SourceFile:  srcRel,
			WorkingDir:  d.rel,
			Category:    "dev",
		}, wrapperAbs)
	}
}

func parseGradleTasks(c *taskCollector, d taskDir) {
	abs, name, ok := firstExistingFile(d.abs, "build.gradle.kts", "build.gradle")
	if !ok {
		return
	}
	data, err := os.ReadFile(abs) //nolint:gosec // walk-discovered manifest path
	if err != nil {
		return
	}
	srcRel := joinRelPath(d.rel, name)
	cmdBin, wrapperAbs := resolveBuildWrapper(d.abs, c.root, "gradle", "gradlew", "gradlew.bat")

	addGradleBaseTasks(c, d, srcRel, cmdBin, wrapperAbs)

	text := string(data)
	lowerText := strings.ToLower(text)
	addGradleFrameworkTasks(c, d, srcRel, cmdBin, wrapperAbs, lowerText)
	addGradleRegisteredTasks(c, d, srcRel, cmdBin, wrapperAbs, text)
}

// addGradleBaseTasks adds the standard Gradle lifecycle tasks.
func addGradleBaseTasks(c *taskCollector, d taskDir, srcRel, cmdBin, wrapperAbs string) {
	base := []struct {
		name, task, desc, cat string
	}{
		{"gradle test", "test", "Run Gradle tests", "test"},
		{"gradle check", "check", "Run Gradle verification checks", "lint"},
		{"gradle build", "build", "Assemble and test project", "build"},
		{"gradle assemble", "assemble", "Assemble project outputs", "build"},
		{"gradle clean", "clean", "Clean Gradle build directory", "other"},
	}
	for _, b := range base {
		c.add(RepoTaskItem{
			Name:        b.name,
			Runner:      "gradle",
			RunnerBin:   "gradle",
			Command:     cmdBin + " " + b.task,
			RawCommand:  cmdBin + " " + b.task,
			Description: b.desc,
			SourceFile:  srcRel,
			WorkingDir:  d.rel,
			Category:    b.cat,
		}, wrapperAbs)
	}
}

// addGradleFrameworkTasks adds run tasks for detected Gradle application frameworks.
func addGradleFrameworkTasks(c *taskCollector, d taskDir, srcRel, cmdBin, wrapperAbs, lowerText string) {
	isApplication := strings.Contains(lowerText, "id(\"application\")") ||
		strings.Contains(lowerText, "id 'application'") ||
		strings.Contains(lowerText, "apply plugin: 'application'") ||
		strings.Contains(lowerText, "mainclass")
	if strings.Contains(lowerText, "application") && isApplication {
		c.add(RepoTaskItem{
			Name:        "gradle run",
			Runner:      "gradle",
			RunnerBin:   "gradle",
			Command:     cmdBin + " run",
			RawCommand:  cmdBin + " run",
			Description: "Run Gradle application",
			SourceFile:  srcRel,
			WorkingDir:  d.rel,
			Category:    "dev",
		}, wrapperAbs)
	}
	if strings.Contains(lowerText, "org.springframework.boot") {
		c.add(RepoTaskItem{
			Name:        "gradle bootRun",
			Runner:      "gradle",
			RunnerBin:   "gradle",
			Command:     cmdBin + " bootRun",
			RawCommand:  cmdBin + " bootRun",
			Description: "Run Spring Boot application",
			SourceFile:  srcRel,
			WorkingDir:  d.rel,
			Category:    "dev",
		}, wrapperAbs)
	}
	if strings.Contains(lowerText, "io.quarkus") {
		c.add(RepoTaskItem{
			Name:        "gradle quarkusDev",
			Runner:      "gradle",
			RunnerBin:   "gradle",
			Command:     cmdBin + " quarkusDev",
			RawCommand:  cmdBin + " quarkusDev",
			Description: "Run Quarkus dev mode",
			SourceFile:  srcRel,
			WorkingDir:  d.rel,
			Category:    "dev",
		}, wrapperAbs)
	}
}

// addGradleRegisteredTasks adds tasks registered via `tasks.register` in build scripts.
func addGradleRegisteredTasks(c *taskCollector, d taskDir, srcRel, cmdBin, wrapperAbs, text string) {
	for _, m := range gradleRegisterRe.FindAllStringSubmatch(text, -1) {
		taskName := m[1]
		c.add(RepoTaskItem{
			Name:       taskName,
			Runner:     "gradle",
			RunnerBin:  "gradle",
			Command:    cmdBin + " " + taskName,
			RawCommand: cmdBin + " " + taskName,
			SourceFile: srcRel,
			WorkingDir: d.rel,
		}, wrapperAbs)
	}
	for _, m := range gradleGroovyRe.FindAllStringSubmatch(text, -1) {
		taskName := m[1]
		c.add(RepoTaskItem{
			Name:       taskName,
			Runner:     "gradle",
			RunnerBin:  "gradle",
			Command:    cmdBin + " " + taskName,
			RawCommand: cmdBin + " " + taskName,
			SourceFile: srcRel,
			WorkingDir: d.rel,
		}, wrapperAbs)
	}
}

func resolveBuildWrapper(dir, repoRoot, fallbackBin, unixWrapper, winWrapper string) (string, string) {
	wrapperName := unixWrapper
	invokePrefix := "./" + unixWrapper
	if runtime.GOOS == "windows" {
		wrapperName = winWrapper
		invokePrefix = `.\` + winWrapper
	}
	if p := filepath.Join(dir, wrapperName); fileExists(p) {
		return invokePrefix, p
	}
	if dir != repoRoot {
		if p := filepath.Join(repoRoot, wrapperName); fileExists(p) {
			return invokePrefix, p
		}
	}
	return fallbackBin, ""
}
