package codegraph

import (
	"testing"

	"github.com/ur-wesley/fabrik/gui/internal/clirunner"
)

// benchSetup builds a repo with an indexed graph and returns the CLI + repo.
func benchSetup(b *testing.B) (bin, repo string) {
	b.Helper()
	bin = buildTestCLI(b)
	repo = newGraphRepo(b)
	b.Setenv("FABRIK_BIN", bin)
	client := NewClient(clirunner.New())
	if _, err := client.Build(repo, true, 0); err != nil {
		b.Fatalf("build graph: %v", err)
	}
	return bin, repo
}

// BenchmarkStatusInProcess measures the in-process RPC (no fabrik.exe spawn).
func BenchmarkStatusInProcess(b *testing.B) {
	_, repo := benchSetup(b)
	b.Setenv("FABRIK_BIN", "")
	client := NewClient(clirunner.New())
	if _, err := client.Status(repo); err != nil {
		b.Fatalf("warm-up: %v", err)
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := client.Status(repo); err != nil {
			b.Fatalf("status: %v", err)
		}
	}
}

// BenchmarkStatusSubprocess measures the previous behaviour (fabrik.exe spawn).
func BenchmarkStatusSubprocess(b *testing.B) {
	bin, repo := benchSetup(b)
	b.Setenv("FABRIK_BIN", bin)
	client := NewClient(clirunner.New())
	if _, err := client.Status(repo); err != nil {
		b.Fatalf("warm-up: %v", err)
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := client.Status(repo); err != nil {
			b.Fatalf("status: %v", err)
		}
	}
}
