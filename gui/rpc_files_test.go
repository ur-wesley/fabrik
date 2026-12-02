package main

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func newFilesTestRepo(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "src"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "src", "main.go"), []byte("package main\n\nfunc main() {}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestFilesServiceReadRepoFileDelegates(t *testing.T) {
	repo := newFilesTestRepo(t)
	svc := &FilesService{}

	got, err := svc.ReadRepoFile(repo, "src/main.go")
	if err != nil {
		t.Fatalf("ReadRepoFile: %v", err)
	}
	if !got.Exists || got.Path != "src/main.go" {
		t.Fatalf("ReadRepoFile = %+v, want existing src/main.go", got)
	}
	if got.Content != "package main\n\nfunc main() {}\n" {
		t.Fatalf("ReadRepoFile content = %q", got.Content)
	}
}

func TestFilesServicePreviewAndBinaryDelegate(t *testing.T) {
	repo := newFilesTestRepo(t)
	svc := &FilesService{}

	preview, err := svc.PreviewRepoFile(repo, "src/main.go:3", 0)
	if err != nil {
		t.Fatalf("PreviewRepoFile: %v", err)
	}
	if preview == nil || !preview.Exists {
		t.Fatalf("PreviewRepoFile = %+v, want existing file", preview)
	}

	bin, err := svc.ReadRepoBinaryFile(repo, "src/main.go")
	if err != nil {
		t.Fatalf("ReadRepoBinaryFile: %v", err)
	}
	if bin == nil || !bin.Exists {
		t.Fatalf("ReadRepoBinaryFile = %+v, want existing file", bin)
	}
}

func TestFilesServiceExistingRepoFiles(t *testing.T) {
	repo := newFilesTestRepo(t)
	svc := &FilesService{}

	got := svc.ExistingRepoFiles(repo, []string{"src/main.go", "missing.go"})
	if want := []string{"src/main.go"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("ExistingRepoFiles = %v, want %v", got, want)
	}
	if got := svc.ExistingRepoFiles(repo, nil); got == nil || len(got) != 0 {
		t.Fatalf("ExistingRepoFiles(nil) = %#v, want empty non-nil slice", got)
	}
}

func TestFilesServiceInRemoteServiceMap(t *testing.T) {
	c := newTestCoreServices()
	c.Files = &FilesService{}
	if _, ok := c.remoteServiceMap(false)["FilesService"]; !ok {
		t.Fatal("remoteServiceMap must expose FilesService")
	}
}
