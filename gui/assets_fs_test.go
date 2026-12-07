//go:build !headless

package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"embed"
	"io"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"sort"
	"strings"
	"testing"
	"testing/fstest"
	"time"
)

// buildDistArchive builds an in-memory gzip-compressed tar archive with the
// given file contents. Entry names are written verbatim so tests can exercise
// path normalization (for example "./index.html").
func buildDistArchive(t *testing.T, files map[string]string) []byte {
	t.Helper()

	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)

	names := make([]string, 0, len(files))
	for name := range files {
		names = append(names, name)
	}
	sort.Strings(names)

	for _, name := range names {
		data := []byte(files[name])
		hdr := &tar.Header{
			Name:     name,
			Mode:     0o644,
			Size:     int64(len(data)),
			ModTime:  time.Unix(0, 0),
			Typeflag: tar.TypeReg,
		}
		if err := tw.WriteHeader(hdr); err != nil {
			t.Fatalf("write tar header %q: %v", name, err)
		}
		if _, err := tw.Write(data); err != nil {
			t.Fatalf("write tar body %q: %v", name, err)
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatalf("close tar writer: %v", err)
	}
	if err := gz.Close(); err != nil {
		t.Fatalf("close gzip writer: %v", err)
	}
	return buf.Bytes()
}

// TestEmbeddedAssetFSCompressedArchive exercises the compressed archive path:
// WalkDir, ReadFile, seekable handles, Stat/ReadDir, fs.Sub and http.FileServer.
// The fs.FS seam is used because a real embed.FS cannot be constructed with
// arbitrary contents at test time.
func TestEmbeddedAssetFSCompressedArchive(t *testing.T) {
	const (
		indexHTML = "<!doctype html><title>Fabrik</title>"
		appJS     = "console.log('fabrik');"
	)

	archive := buildDistArchive(t, map[string]string{
		"./index.html":  indexHTML, // leading "./" must be normalized away
		"assets/app.js": appJS,
	})
	src := fstest.MapFS{
		embeddedDistArchive: &fstest.MapFile{
			Data:    archive,
			Mode:    0o644,
			ModTime: time.Unix(0, 0),
		},
	}
	assets := newAssetFS(src, embeddedDistArchive)

	if _, ok := assets.(*tarGzAssetFS); !ok {
		t.Fatalf("expected compressed tarGzAssetFS, got %T", assets)
	}
	if _, ok := assets.(fs.ReadDirFS); !ok {
		t.Fatal("expected filesystem to implement fs.ReadDirFS")
	}
	if _, ok := assets.(fs.StatFS); !ok {
		t.Fatal("expected filesystem to implement fs.StatFS")
	}

	var walked []string
	if err := fs.WalkDir(assets, ".", func(name string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		walked = append(walked, name)
		return nil
	}); err != nil {
		t.Fatalf("WalkDir: %v", err)
	}
	if got, want := strings.Join(walked, ","), ".,assets,assets/app.js,index.html"; got != want {
		t.Fatalf("WalkDir paths = %q, want %q", got, want)
	}

	data, err := fs.ReadFile(assets, "index.html")
	if err != nil {
		t.Fatalf("ReadFile index.html: %v", err)
	}
	if string(data) != indexHTML {
		t.Fatalf("index.html = %q, want %q", data, indexHTML)
	}

	info, err := fs.Stat(assets, "index.html")
	if err != nil {
		t.Fatalf("Stat index.html: %v", err)
	}
	if info.IsDir() {
		t.Fatal("expected index.html to be a file")
	}
	if info.Size() != int64(len(indexHTML)) {
		t.Fatalf("index.html size = %d, want %d", info.Size(), len(indexHTML))
	}

	dirInfo, err := fs.Stat(assets, "assets")
	if err != nil {
		t.Fatalf("Stat assets: %v", err)
	}
	if !dirInfo.IsDir() {
		t.Fatal("expected assets to be a directory")
	}

	entries, err := fs.ReadDir(assets, ".")
	if err != nil {
		t.Fatalf("ReadDir .: %v", err)
	}
	if len(entries) != 2 || entries[0].Name() != "assets" || entries[1].Name() != "index.html" {
		t.Fatalf("ReadDir . = %v, want sorted [assets index.html]", entryNames(entries))
	}

	// Open must yield an io.ReadSeeker so Wails' http.ServeContent path works.
	file, err := assets.Open("assets/app.js")
	if err != nil {
		t.Fatalf("Open assets/app.js: %v", err)
	}
	defer file.Close()

	seeker, ok := file.(io.ReadSeeker)
	if !ok {
		t.Fatal("expected file handle to implement io.ReadSeeker")
	}
	if _, err := seeker.Seek(0, io.SeekEnd); err != nil {
		t.Fatalf("Seek end: %v", err)
	}
	if _, err := seeker.Seek(0, io.SeekStart); err != nil {
		t.Fatalf("Seek start: %v", err)
	}
	body, err := io.ReadAll(seeker)
	if err != nil {
		t.Fatalf("ReadAll: %v", err)
	}
	if string(body) != appJS {
		t.Fatalf("app.js = %q, want %q", body, appJS)
	}

	// Directory handles must implement fs.ReadDirFile.
	dirFile, err := assets.Open(".")
	if err != nil {
		t.Fatalf("Open .: %v", err)
	}
	defer dirFile.Close()
	readDirFile, ok := dirFile.(fs.ReadDirFile)
	if !ok {
		t.Fatal("expected directory handle to implement fs.ReadDirFile")
	}
	first, err := readDirFile.ReadDir(1)
	if err != nil {
		t.Fatalf("ReadDir(1): %v", err)
	}
	if len(first) != 1 || first[0].Name() != "assets" {
		t.Fatalf("ReadDir(1) = %v, want [assets]", entryNames(first))
	}
	if _, err := dirFile.Read(make([]byte, 1)); err == nil || !strings.Contains(err.Error(), "is a directory") {
		t.Fatalf("expected directory read error, got %v", err)
	}

	// fs.Sub must resolve nested paths.
	sub, err := fs.Sub(assets, "assets")
	if err != nil {
		t.Fatalf("Sub assets: %v", err)
	}
	subData, err := fs.ReadFile(sub, "app.js")
	if err != nil {
		t.Fatalf("ReadFile sub app.js: %v", err)
	}
	if string(subData) != appJS {
		t.Fatalf("sub app.js = %q, want %q", subData, appJS)
	}
	subEntries, err := fs.ReadDir(sub, ".")
	if err != nil {
		t.Fatalf("ReadDir sub .: %v", err)
	}
	if len(subEntries) != 1 || subEntries[0].Name() != "app.js" {
		t.Fatalf("ReadDir sub . = %v, want [app.js]", entryNames(subEntries))
	}

	// http.FileServer (the primitive Wails' assetserver builds on) must serve
	// both files and the directory index.
	server := httptest.NewServer(http.FileServer(http.FS(assets)))
	defer server.Close()

	for _, tc := range []struct {
		path string
		want string
	}{
		{"/", indexHTML},
		{"/index.html", indexHTML},
		{"/assets/app.js", appJS},
	} {
		resp, err := server.Client().Get(server.URL + tc.path)
		if err != nil {
			t.Fatalf("GET %s: %v", tc.path, err)
		}
		got, err := io.ReadAll(resp.Body)
		resp.Body.Close()
		if err != nil {
			t.Fatalf("read %s body: %v", tc.path, err)
		}
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("GET %s status = %d, want 200", tc.path, resp.StatusCode)
		}
		if string(got) != tc.want {
			t.Fatalf("GET %s body = %q, want %q", tc.path, got, tc.want)
		}
	}
}

// TestEmbeddedAssetFSFallbackWithoutArchive verifies that both an empty
// embed.FS and a raw embedded dist layout are returned unchanged when
// dist.tar.gz is absent, so `ci.yml` / plain `bun run build` keep working.
func TestEmbeddedAssetFSFallbackWithoutArchive(t *testing.T) {
	raw := newEmbeddedAssetFS(embed.FS{})
	if _, ok := raw.(embed.FS); !ok {
		t.Fatalf("expected raw embed.FS fallback, got %T", raw)
	}
	if _, err := fs.Stat(raw, embeddedDistArchive); err == nil {
		t.Fatal("expected empty embed.FS to have no dist archive")
	}

	layout := fstest.MapFS{
		"frontend/dist/index.html": &fstest.MapFile{
			Data: []byte("<html>raw</html>"),
		},
		"frontend/dist/assets/app.js": &fstest.MapFile{
			Data: []byte("console.log('raw');"),
		},
	}
	fallback := newAssetFS(layout, embeddedDistArchive)
	if _, ok := fallback.(*tarGzAssetFS); ok {
		t.Fatal("expected raw layout fallback, got compressed filesystem")
	}

	sub, err := fs.Sub(fallback, "frontend/dist")
	if err != nil {
		t.Fatalf("Sub frontend/dist: %v", err)
	}
	data, err := fs.ReadFile(sub, "index.html")
	if err != nil {
		t.Fatalf("ReadFile index.html: %v", err)
	}
	if string(data) != "<html>raw</html>" {
		t.Fatalf("index.html = %q", data)
	}

	entries, err := fs.ReadDir(sub, ".")
	if err != nil {
		t.Fatalf("ReadDir .: %v", err)
	}
	if len(entries) != 2 || entries[0].Name() != "assets" || entries[1].Name() != "index.html" {
		t.Fatalf("ReadDir . = %v, want [assets index.html]", entryNames(entries))
	}

	info, err := fs.Stat(sub, "assets")
	if err != nil {
		t.Fatalf("Stat assets: %v", err)
	}
	if !info.IsDir() {
		t.Fatal("expected assets to be a directory")
	}
}

func entryNames(entries []fs.DirEntry) []string {
	names := make([]string, len(entries))
	for i, entry := range entries {
		names[i] = entry.Name()
	}
	return names
}
