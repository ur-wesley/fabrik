package workspace

import (
	"path/filepath"
	"runtime"
	"testing"
)

func findTask(tasks []RepoTaskItem, runner, name string) (RepoTaskItem, bool) {
	for _, t := range tasks {
		if t.Runner == runner && t.Name == name {
			return t, true
		}
	}
	return RepoTaskItem{}, false
}

func TestDiscoverRepoTasksRunnersMiseJustTaskMake(t *testing.T) {
	root := t.TempDir()

	mustWriteFile(t, filepath.Join(root, "mise.toml"), `
[tasks."cli:test"]
alias = "test"
description = "Run CLI tests"
dir = "cli"
run = "go test ./..."

[tasks.secret]
hide = true
run = "echo secret"
`)
	mustWriteFile(t, filepath.Join(root, ".mise", "tasks", "lint-all"),
		"#!/usr/bin/env bash\n#MISE description=\"Lint everything\"\necho ok\n")

	mustWriteFile(t, filepath.Join(root, "justfile"), `
set shell := ["bash", "-cu"]

# Build release artifacts
build target="all":
  @echo building {{target}}

_helper:
  echo hidden
`)

	mustWriteFile(t, filepath.Join(root, "Taskfile.yml"), `
version: '3'
tasks:
  dev:
    desc: Start dev server
    cmds:
      - wails3 dev
  hidden:
    internal: true
    cmds:
      - echo skip
`)

	mustWriteFile(t, filepath.Join(root, "Makefile"), `
.PHONY: all clean

all: ## Build default target
	@echo building all

%.o: %.c
	cc -c $<

FOO := bar
`)

	res, err := DiscoverRepoTasks(root)
	if err != nil {
		t.Fatal(err)
	}

	if item, ok := findTask(res.Tasks, "mise", "cli:test"); !ok {
		t.Fatal("expected mise cli:test task")
	} else if item.Command != "mise run cli:test" || item.Alias != "test" || item.Category != "test" {
		t.Fatalf("unexpected mise cli:test task: %+v", item)
	}
	if _, ok := findTask(res.Tasks, "mise", "secret"); ok {
		t.Fatal("expected hidden mise task to be skipped")
	}
	if item, ok := findTask(res.Tasks, "mise", "lint-all"); !ok || item.Description != "Lint everything" {
		t.Fatalf("expected mise script task lint-all, got %+v (ok=%v)", item, ok)
	}

	if item, ok := findTask(res.Tasks, "just", "build"); !ok ||
		item.Description != "Build release artifacts" || item.Command != "just build" {
		t.Fatalf("expected just build task, got %+v (ok=%v)", item, ok)
	}
	if _, ok := findTask(res.Tasks, "just", "_helper"); ok {
		t.Fatal("expected private just recipe _helper to be skipped")
	}

	if item, ok := findTask(res.Tasks, "task", "dev"); !ok || item.Command != "task dev" || item.Category != "dev" {
		t.Fatalf("expected task dev, got %+v (ok=%v)", item, ok)
	}
	if _, ok := findTask(res.Tasks, "task", "hidden"); ok {
		t.Fatal("expected internal Taskfile task to be skipped")
	}

	if item, ok := findTask(res.Tasks, "make", "all"); !ok ||
		item.Description != "Build default target" || item.Command != "make all" {
		t.Fatalf("expected make all task, got %+v (ok=%v)", item, ok)
	}
}

func TestDiscoverRepoTasksEcosystemJS(t *testing.T) {
	tasks := ecoTasksFixture(t)

	if item, ok := findTask(tasks, "bun", "dev"); !ok || item.Command != "bun run dev" {
		t.Fatalf("expected bun dev, got %+v (ok=%v)", item, ok)
	}
	if item, ok := findTask(tasks, "bun", "test"); !ok || item.Command != "bun test" {
		t.Fatalf("expected inferred bun test, got %+v (ok=%v)", item, ok)
	}
	if item, ok := findTask(tasks, "deno", "serve"); !ok || item.Command != "deno task serve" {
		t.Fatalf("expected deno serve, got %+v (ok=%v)", item, ok)
	}
}

func TestDiscoverRepoTasksEcosystemGoRust(t *testing.T) {
	tasks := ecoTasksFixture(t)

	if item, ok := findTask(tasks, "go", "go run ./cmd/app"); !ok || item.WorkingDir != "cli" {
		t.Fatalf("expected go run ./cmd/app in cli, got %+v (ok=%v)", item, ok)
	}
	if item, ok := findTask(tasks, "cargo", "cargo run"); !ok || item.WorkingDir != "core" {
		t.Fatalf("expected cargo run in core, got %+v (ok=%v)", item, ok)
	}
}

func TestDiscoverRepoTasksEcosystemPython(t *testing.T) {
	tasks := ecoTasksFixture(t)

	if item, ok := findTask(tasks, "python", "ruff check"); !ok || item.Command != "uv run ruff check ." {
		t.Fatalf("expected uv run ruff check, got %+v (ok=%v)", item, ok)
	}
	if item, ok := findTask(tasks, "python", "pytest"); !ok || item.Command != "uv run pytest" {
		t.Fatalf("expected uv run pytest, got %+v (ok=%v)", item, ok)
	}
}

func TestDiscoverRepoTasksEcosystemDotnet(t *testing.T) {
	tasks := ecoTasksFixture(t)

	if item, ok := findTask(tasks, "dotnet", "dotnet build"); !ok || item.WorkingDir != "" {
		t.Fatalf("expected root dotnet build, got %+v (ok=%v)", item, ok)
	}
	if item, ok := findTask(tasks, "dotnet", "dotnet run (WebApi)"); !ok || item.WorkingDir != "src/WebApi" {
		t.Fatalf("expected dotnet run (WebApi), got %+v (ok=%v)", item, ok)
	}
}

func TestDiscoverRepoTasksEcosystemJava(t *testing.T) {
	tasks := ecoTasksFixture(t)

	if item, ok := findTask(tasks, "maven", "mvn spring-boot:run"); !ok || !item.RunnerAvailable {
		t.Fatalf("expected available mvn spring-boot:run via wrapper, got %+v (ok=%v)", item, ok)
	}
	if item, ok := findTask(tasks, "gradle", "gradle bootRun"); !ok || item.Category != "dev" {
		t.Fatalf("expected gradle bootRun, got %+v (ok=%v)", item, ok)
	}
	if item, ok := findTask(tasks, "gradle", "smokeCheck"); !ok || item.Command != "gradle smokeCheck" {
		t.Fatalf("expected custom gradle smokeCheck task, got %+v (ok=%v)", item, ok)
	}
}

// ecoTasksFixture builds a multi-ecosystem repo and returns its discovered tasks.
func ecoTasksFixture(t *testing.T) []RepoTaskItem {
	t.Helper()
	root := t.TempDir()

	// JS/TS (Bun + Deno)
	mustWriteFile(t, filepath.Join(root, "bun.lock"), "")
	mustWriteFile(t, filepath.Join(root, "package.json"), `{"scripts":{"dev":"vite","guard":"bun scripts/guard.ts"}}`)
	mustWriteFile(t, filepath.Join(root, "src", "app.test.ts"), "test('ok', () => {})\n")
	mustWriteFile(t, filepath.Join(root, "deno.jsonc"),
		"{\n  // deno comment\n  \"tasks\": {\n    \"serve\": \"deno run -A main.ts\"\n  }\n}\n")

	// Go sub-module
	mustWriteFile(t, filepath.Join(root, "cli", "go.mod"), "module example.com/cli\n")
	mustWriteFile(t, filepath.Join(root, "cli", "cmd", "app", "main.go"), "package main\nfunc main(){}\n")

	// Rust sub-crate
	mustWriteFile(t, filepath.Join(root, "core", "Cargo.toml"), "[package]\nname = \"core\"\nversion = \"0.1.0\"\n")
	mustWriteFile(t, filepath.Join(root, "core", "src", "main.rs"), "fn main() {}\n")

	// Python with uv
	mustWriteFile(t, filepath.Join(root, "py", "uv.lock"), "")
	mustWriteFile(t, filepath.Join(root, "py", "pyproject.toml"),
		"[project.scripts]\nserve = \"app:main\"\n[tool.ruff]\nline-length = 100\n")
	mustMkdir(t, filepath.Join(root, "py", "tests"))

	// C# / .NET solution + web app + test project
	mustWriteFile(t, filepath.Join(root, "App.sln"), "Microsoft Visual Studio Solution File\n")
	mustWriteFile(t, filepath.Join(root, "src", "WebApi", "WebApi.csproj"),
		`<Project Sdk="Microsoft.NET.Sdk.Web"><PropertyGroup>` +
			`<TargetFramework>net9.0</TargetFramework></PropertyGroup></Project>`)
	mustWriteFile(t, filepath.Join(root, "tests", "WebApi.Tests", "WebApi.Tests.csproj"),
		`<Project Sdk="Microsoft.NET.Sdk"><ItemGroup>` +
			`<PackageReference Include="xunit" Version="2.9.0" /></ItemGroup></Project>`)

	// Java Maven + wrapper
	mustWriteFile(t, filepath.Join(root, "svc-maven", "pom.xml"),
		`<project><build><plugins><plugin><artifactId>spring-boot-maven-plugin</artifactId>` +
			`</plugin></plugins></build></project>`)
	if runtime.GOOS == "windows" {
		mustWriteFile(t, filepath.Join(root, "svc-maven", "mvnw.cmd"), "@echo off\n")
	} else {
		mustWriteFile(t, filepath.Join(root, "svc-maven", "mvnw"), "#!/bin/sh\n")
	}

	// Java Gradle
	mustWriteFile(t, filepath.Join(root, "svc-gradle", "build.gradle.kts"),
		"plugins {\n  id(\"org.springframework.boot\") version \"3.4.0\"\n}\ntasks.register(\"smokeCheck\") {}\n")

	res, err := DiscoverRepoTasks(root)
	if err != nil {
		t.Fatal(err)
	}
	return res.Tasks
}
