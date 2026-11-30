package launcher

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestCopyToDirectory_SingleAndMultiFile(t *testing.T) {
	srcDir := t.TempDir()
	dstDir := t.TempDir()

	f1 := filepath.Join(srcDir, "notes.md")
	f2 := filepath.Join(srcDir, "data.json")
	if err := os.WriteFile(f1, []byte("# Hello\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(f2, []byte(`{"ok":true}`), 0o644); err != nil {
		t.Fatal(err)
	}

	res, err := CopyToDirectory(CopyToDirRequest{
		TargetDir: dstDir,
		Sources:   []string{f1, f2},
		Conflict:  CopyConflictAsk,
	})
	if err != nil {
		t.Fatalf("CopyToDirectory failed: %v", err)
	}
	if res.Copied != 2 || res.Skipped != 0 || res.Failed != 0 || len(res.Conflicts) != 0 {
		t.Fatalf("unexpected result summary: %+v", res)
	}

	got1, err := os.ReadFile(filepath.Join(dstDir, "notes.md"))
	if err != nil || string(got1) != "# Hello\n" {
		t.Fatalf("unexpected notes.md copy: %q, err=%v", string(got1), err)
	}
	got2, err := os.ReadFile(filepath.Join(dstDir, "data.json"))
	if err != nil || string(got2) != `{"ok":true}` {
		t.Fatalf("unexpected data.json copy: %q, err=%v", string(got2), err)
	}
}

func TestCopyToDirectory_ConflictPolicies(t *testing.T) {
	srcDir := t.TempDir()
	dstDir := t.TempDir()

	src := filepath.Join(srcDir, "report.txt")
	existing := filepath.Join(dstDir, "report.txt")
	if err := os.WriteFile(src, []byte("new-content"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(existing, []byte("old-content"), 0o644); err != nil {
		t.Fatal(err)
	}

	// 1. Ask detects conflict without mutating destination.
	askRes, err := CopyToDirectory(CopyToDirRequest{
		TargetDir: dstDir,
		Sources:   []string{src},
		Conflict:  CopyConflictAsk,
	})
	if err != nil {
		t.Fatalf("ask failed: %v", err)
	}
	if len(askRes.Conflicts) != 1 || askRes.Conflicts[0] != "report.txt" || askRes.Copied != 0 {
		t.Fatalf("expected conflict for report.txt, got %+v", askRes)
	}
	stillOld, err := os.ReadFile(existing)
	if err != nil {
		t.Fatalf("ReadFile existing: %v", err)
	}
	if string(stillOld) != "old-content" {
		t.Fatalf("expected existing file untouched during ask, got %q", string(stillOld))
	}

	// 2. Skip leaves existing untouched.
	skipRes, err := CopyToDirectory(CopyToDirRequest{
		TargetDir: dstDir,
		Sources:   []string{src},
		Conflict:  CopyConflictSkip,
	})
	if err != nil {
		t.Fatalf("skip failed: %v", err)
	}
	if skipRes.Skipped != 1 || skipRes.Copied != 0 {
		t.Fatalf("expected skipped=1, got %+v", skipRes)
	}

	// 3. Rename creates "report (1).txt".
	renRes, err := CopyToDirectory(CopyToDirRequest{
		TargetDir: dstDir,
		Sources:   []string{src},
		Conflict:  CopyConflictRename,
	})
	if err != nil {
		t.Fatalf("rename failed: %v", err)
	}
	if renRes.Copied != 1 {
		t.Fatalf("expected copied=1, got %+v", renRes)
	}
	renamedData, err := os.ReadFile(filepath.Join(dstDir, "report (1).txt"))
	if err != nil || string(renamedData) != "new-content" {
		t.Fatalf("expected renamed copy, got %q err=%v", string(renamedData), err)
	}

	// 4. Overwrite replaces existing.
	ovRes, err := CopyToDirectory(CopyToDirRequest{
		TargetDir: dstDir,
		Sources:   []string{src},
		Conflict:  CopyConflictOverwrite,
	})
	if err != nil {
		t.Fatalf("overwrite failed: %v", err)
	}
	if ovRes.Copied != 1 {
		t.Fatalf("expected copied=1, got %+v", ovRes)
	}
	ovData, err := os.ReadFile(existing)
	if err != nil {
		t.Fatalf("ReadFile existing: %v", err)
	}
	if string(ovData) != "new-content" {
		t.Fatalf("expected overwritten content, got %q", string(ovData))
	}
}

func TestCopyToDirectory_RecursiveDirAndSelfLoopGuard(t *testing.T) {
	root := t.TempDir()
	srcSub := filepath.Join(root, "assets")
	nested := filepath.Join(srcSub, "icons")
	if err := os.MkdirAll(nested, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(nested, "logo.svg"), []byte("<svg/>"), 0o644); err != nil {
		t.Fatal(err)
	}

	dstDir := t.TempDir()
	res, err := CopyToDirectory(CopyToDirRequest{
		TargetDir: dstDir,
		Sources:   []string{srcSub},
		Conflict:  CopyConflictRename,
	})
	if err != nil {
		t.Fatalf("dir copy failed: %v", err)
	}
	if res.Copied != 1 {
		t.Fatalf("expected copied=1, got %+v", res)
	}
	got, err := os.ReadFile(filepath.Join(dstDir, "assets", "icons", "logo.svg"))
	if err != nil || string(got) != "<svg/>" {
		t.Fatalf("expected nested file copied, got %q err=%v", string(got), err)
	}

	// Copying srcSub into itself or nested child must fail cleanly without recursion.
	loopRes, err := CopyToDirectory(CopyToDirRequest{
		TargetDir: nested,
		Sources:   []string{srcSub},
		Conflict:  CopyConflictRename,
	})
	if err != nil {
		t.Fatalf("unexpected top-level err: %v", err)
	}
	if loopRes.Failed != 1 || loopRes.Copied != 0 {
		t.Fatalf("expected failed=1 for self-descendant copy, got %+v", loopRes)
	}
}

func TestCopyToDirectory_SameDirSkipAndRepoRefResolution(t *testing.T) {
	repo := t.TempDir()
	sub := filepath.Join(repo, "docs")
	dst := t.TempDir()
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	fileInRepo := filepath.Join(sub, "spec.md")
	if err := os.WriteFile(fileInRepo, []byte("spec"), 0o644); err != nil {
		t.Fatal(err)
	}

	// Copy using repo-relative path with :line suffix.
	res, err := CopyToDirectory(CopyToDirRequest{
		TargetDir: dst,
		RepoPath:  repo,
		Sources:   []string{"docs/spec.md:12"},
		Conflict:  CopyConflictAsk,
	})
	if err != nil {
		t.Fatalf("CopyToDirectory failed: %v", err)
	}
	if res.Copied != 1 {
		t.Fatalf("expected copied=1, got %+v", res)
	}

	// Copying a file into the exact directory it already resides in skips cleanly.
	sameRes, err := CopyToDirectory(CopyToDirRequest{
		TargetDir: sub,
		RepoPath:  repo,
		Sources:   []string{fileInRepo},
		Conflict:  CopyConflictAsk,
	})
	if err != nil {
		t.Fatalf("same dir check failed: %v", err)
	}
	if sameRes.Skipped != 1 || len(sameRes.Conflicts) != 0 || sameRes.Copied != 0 {
		t.Fatalf("expected same-dir file to skip without conflict, got %+v", sameRes)
	}

	// Batch with duplicate basenames should auto-rename second copy when Conflict=rename.
	otherDir := t.TempDir()
	otherFile := filepath.Join(otherDir, "spec.md")
	if writeErr := os.WriteFile(otherFile, []byte("spec-2"), 0o644); writeErr != nil {
		t.Fatal(writeErr)
	}
	dst2 := t.TempDir()
	batchRes, err := CopyToDirectory(CopyToDirRequest{
		TargetDir: dst2,
		Sources:   []string{fileInRepo, otherFile},
		Conflict:  CopyConflictRename,
	})
	if err != nil {
		t.Fatalf("batch rename failed: %v", err)
	}
	if batchRes.Copied != 2 {
		t.Fatalf("expected copied=2, got %+v", batchRes)
	}
	b2, err := os.ReadFile(filepath.Join(dst2, "spec (1).md"))
	if err != nil || string(b2) != "spec-2" {
		t.Fatalf("expected second duplicate renamed to spec (1).md, got %q err=%v", string(b2), err)
	}
	_ = runtime.GOOS
}
