package memory

import (
	"testing"

	"github.com/ur-wesley/fabrik/cli/guiapi"
	"github.com/ur-wesley/fabrik/gui/internal/clirunner"
)

// benchSetup isolates memory.db and seeds one observation.
func benchSetup(b *testing.B) (bin, repo string) {
	b.Helper()
	bin = buildTestCLI(b)
	b.Setenv("FABRIK_MEMORY_DIR", b.TempDir())
	guiapi.ResetForTest()
	b.Cleanup(guiapi.ResetForTest)
	repo = b.TempDir()
	b.Setenv("FABRIK_BIN", bin)
	client := NewClient(clirunner.New())
	for i := 0; i < 5; i++ {
		if _, err := client.Save(repo, SaveInput{
			Title: "Bench observation", Body: "body text", Kind: "discovery",
		}); err != nil {
			b.Fatalf("seed observation: %v", err)
		}
	}
	return bin, repo
}

// BenchmarkListInProcess measures the in-process RPC (no fabrik.exe spawn).
func BenchmarkListInProcess(b *testing.B) {
	_, repo := benchSetup(b)
	b.Setenv("FABRIK_BIN", "")
	client := NewClient(clirunner.New())
	if _, err := client.List(repo, 20, 0, "", ""); err != nil {
		b.Fatalf("warm-up: %v", err)
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := client.List(repo, 20, 0, "", ""); err != nil {
			b.Fatalf("list: %v", err)
		}
	}
}

// BenchmarkListSubprocess measures the previous behaviour (fabrik.exe spawn).
func BenchmarkListSubprocess(b *testing.B) {
	bin, repo := benchSetup(b)
	b.Setenv("FABRIK_BIN", bin)
	client := NewClient(clirunner.New())
	if _, err := client.List(repo, 20, 0, "", ""); err != nil {
		b.Fatalf("warm-up: %v", err)
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := client.List(repo, 20, 0, "", ""); err != nil {
			b.Fatalf("list: %v", err)
		}
	}
}
