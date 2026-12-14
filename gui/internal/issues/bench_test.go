package issues

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/ur-wesley/fabrik/gui/internal/clirunner"
)

// benchSetup builds the CLI once and returns it plus an initialized repo with
// a couple of issues.
func benchSetup(b *testing.B) (bin, repo string) {
	b.Helper()
	bin = filepath.Join(b.TempDir(), clirunner.BinBaseName())
	build := exec.Command("go", "build", "-o", bin, "./cmd/fabrik")
	build.Dir = filepath.Join("..", "..", "..", "cli")
	if out, err := build.CombinedOutput(); err != nil {
		b.Fatalf("build cli: %v\n%s", err, string(out))
	}
	repo = b.TempDir()
	home := b.TempDir()
	initCmd := exec.Command(bin, "init", "--yes", "--skip-checks", "--apps", "cursor")
	initCmd.Dir = repo
	initCmd.Env = append(os.Environ(), "HOME="+home, "USERPROFILE="+home)
	if out, err := initCmd.CombinedOutput(); err != nil {
		b.Fatalf("fabrik init: %v\n%s", err, string(out))
	}
	b.Setenv("FABRIK_BIN", bin)
	client := NewClient(clirunner.New())
	for i := 0; i < 5; i++ {
		if _, err := client.Create(repo, CreateInput{
			Title: "Bench issue", Kind: "task", Priority: 2, Labels: []string{"bench"},
		}); err != nil {
			b.Fatalf("seed issue: %v", err)
		}
	}
	return bin, repo
}

// BenchmarkListInProcess measures the in-process RPC (no fabrik.exe spawn).
func BenchmarkListInProcess(b *testing.B) {
	_, repo := benchSetup(b)
	b.Setenv("FABRIK_BIN", "")
	client := NewClient(clirunner.New())
	if _, err := client.List(repo); err != nil {
		b.Fatalf("warm-up: %v", err)
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := client.List(repo); err != nil {
			b.Fatalf("list: %v", err)
		}
	}
}

// BenchmarkListSubprocess measures the previous behaviour (fabrik.exe spawn).
func BenchmarkListSubprocess(b *testing.B) {
	bin, repo := benchSetup(b)
	b.Setenv("FABRIK_BIN", bin)
	client := NewClient(clirunner.New())
	if _, err := client.List(repo); err != nil {
		b.Fatalf("warm-up: %v", err)
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := client.List(repo); err != nil {
			b.Fatalf("list: %v", err)
		}
	}
}
