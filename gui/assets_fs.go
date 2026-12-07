//go:build !headless

package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"embed"
	"errors"
	"io"
	"io/fs"
	"path"
	"sort"
	"strings"
	"sync"
	"time"
)

// embeddedDistArchive is the location of the optional compressed frontend
// bundle inside the embedded filesystem. `scripts/pack-frontend-dist.mjs`
// writes it as the sole entry of `frontend/dist`, while plain `bun run build`
// (for example in ci.yml) leaves the raw `frontend/dist` tree in place.
const embeddedDistArchive = "frontend/dist/dist.tar.gz"

// newEmbeddedAssetFS returns a filesystem backed by the compressed
// `frontend/dist/dist.tar.gz` archive when it exists in assets. When the
// archive is absent the raw embedded assets are returned unchanged so the
// regular `//go:embed all:frontend/dist` layout keeps working.
func newEmbeddedAssetFS(assets embed.FS) fs.FS {
	return newAssetFS(assets, embeddedDistArchive)
}

// newAssetFS is the fs.FS seam used by newEmbeddedAssetFS. Keeping it generic
// lets tests feed an in-memory archive without requiring a real embed.FS.
func newAssetFS(assets fs.FS, archivePath string) fs.FS {
	if _, err := fs.Stat(assets, archivePath); err != nil {
		return assets
	}
	return &tarGzAssetFS{src: assets, archivePath: archivePath}
}

// tarGzAssetFS lazily extracts a tar.gz archive into memory on first use and
// serves it as an io/fs.FS. It implements fs.ReadDirFS and fs.StatFS so
// fs.WalkDir, fs.Sub, http.FileServer and Wails' assetserver can traverse it.
type tarGzAssetFS struct {
	src         fs.FS
	archivePath string

	once      sync.Once
	err       error
	files     map[string][]byte
	fileInfos map[string]embeddedAssetInfo
	dirInfos  map[string]embeddedAssetInfo
	dirs      map[string][]fs.DirEntry
}

var (
	_ fs.FS        = (*tarGzAssetFS)(nil)
	_ fs.ReadDirFS = (*tarGzAssetFS)(nil)
	_ fs.StatFS    = (*tarGzAssetFS)(nil)
)

// Open implements fs.FS. Files are returned as seekable handles so
// http.ServeContent inside Wails' asset_fileserver.go works natively.
func (t *tarGzAssetFS) Open(name string) (fs.File, error) {
	if err := t.load(); err != nil {
		return nil, err
	}
	clean := cleanAssetName(name)
	if info, ok := t.fileInfos[clean]; ok {
		return &embeddedAssetFile{
			Reader: bytes.NewReader(t.files[clean]),
			info:   info,
		}, nil
	}
	if info, ok := t.dirInfos[clean]; ok {
		entries := t.dirs[clean]
		list := make([]fs.DirEntry, len(entries))
		copy(list, entries)
		return &embeddedAssetDir{info: info, entries: list}, nil
	}
	return nil, &fs.PathError{Op: "open", Path: name, Err: fs.ErrNotExist}
}

// ReadDir implements fs.ReadDirFS.
func (t *tarGzAssetFS) ReadDir(name string) ([]fs.DirEntry, error) {
	if err := t.load(); err != nil {
		return nil, err
	}
	clean := cleanAssetName(name)
	if _, ok := t.fileInfos[clean]; ok {
		return nil, &fs.PathError{Op: "readdir", Path: name, Err: errNotDirectory}
	}
	entries, ok := t.dirs[clean]
	if !ok {
		return nil, &fs.PathError{Op: "readdir", Path: name, Err: fs.ErrNotExist}
	}
	out := make([]fs.DirEntry, len(entries))
	copy(out, entries)
	return out, nil
}

// Stat implements fs.StatFS.
func (t *tarGzAssetFS) Stat(name string) (fs.FileInfo, error) {
	if err := t.load(); err != nil {
		return nil, err
	}
	clean := cleanAssetName(name)
	if info, ok := t.fileInfos[clean]; ok {
		return info, nil
	}
	if info, ok := t.dirInfos[clean]; ok {
		return info, nil
	}
	return nil, &fs.PathError{Op: "stat", Path: name, Err: fs.ErrNotExist}
}

func (t *tarGzAssetFS) load() error {
	t.once.Do(t.extract)
	return t.err
}

func (t *tarGzAssetFS) extract() {
	raw, err := fs.ReadFile(t.src, t.archivePath)
	if err != nil {
		t.err = err
		return
	}
	gz, err := gzip.NewReader(bytes.NewReader(raw))
	if err != nil {
		t.err = err
		return
	}
	defer gz.Close()

	now := time.Now()
	files := make(map[string][]byte)
	fileInfos := make(map[string]embeddedAssetInfo)
	dirInfos := make(map[string]embeddedAssetInfo)
	children := make(map[string]map[string]fs.DirEntry)

	dirInfos["."] = embeddedAssetInfo{
		name:    ".",
		mode:    fs.ModeDir | 0o755,
		modTime: now,
		dir:     true,
	}

	var ensureDir func(name string, modTime time.Time)
	ensureDir = func(name string, modTime time.Time) {
		name = cleanAssetName(name)
		if name == "." {
			return
		}
		if _, ok := dirInfos[name]; ok {
			return
		}
		ensureDir(path.Dir(name), modTime)
		info := embeddedAssetInfo{
			name:    path.Base(name),
			mode:    fs.ModeDir | 0o755,
			modTime: modTime,
			dir:     true,
		}
		dirInfos[name] = info
		addDirEntry(children, path.Dir(name), info)
	}

	tr := tar.NewReader(gz)
	for {
		hdr, nextErr := tr.Next()
		if errors.Is(nextErr, io.EOF) {
			break
		}
		if nextErr != nil {
			t.err = nextErr
			return
		}

		name := cleanAssetName(hdr.Name)
		if name == "." {
			continue
		}
		modTime := hdr.ModTime
		if modTime.IsZero() {
			modTime = now
		}

		switch hdr.Typeflag {
		case tar.TypeDir:
			ensureDir(name, modTime)
		case tar.TypeReg, tar.TypeRegA:
			data, readErr := io.ReadAll(tr)
			if readErr != nil {
				t.err = readErr
				return
			}
			mode := fs.FileMode(hdr.Mode).Perm()
			if mode == 0 {
				mode = 0o644
			}
			info := embeddedAssetInfo{
				name:    path.Base(name),
				size:    int64(len(data)),
				mode:    mode,
				modTime: modTime,
			}
			files[name] = data
			fileInfos[name] = info
			ensureDir(path.Dir(name), modTime)
			addDirEntry(children, path.Dir(name), info)
		}
	}

	dirs := make(map[string][]fs.DirEntry, len(children))
	for dir, byName := range children {
		list := make([]fs.DirEntry, 0, len(byName))
		for _, entry := range byName {
			list = append(list, entry)
		}
		sort.Slice(list, func(i, j int) bool { return list[i].Name() < list[j].Name() })
		dirs[dir] = list
	}

	t.files = files
	t.fileInfos = fileInfos
	t.dirInfos = dirInfos
	t.dirs = dirs
}

func addDirEntry(children map[string]map[string]fs.DirEntry, parent string, info embeddedAssetInfo) {
	if children[parent] == nil {
		children[parent] = make(map[string]fs.DirEntry)
	}
	children[parent][info.name] = embeddedAssetDirEntry{info: info}
}

// cleanAssetName normalizes an archive or lookup path into a valid fs path:
// forward slashes, no leading "./" or "/", and "." for the root.
func cleanAssetName(name string) string {
	name = strings.ReplaceAll(name, "\\", "/")
	name = strings.TrimPrefix(path.Clean("/"+name), "/")
	if name == "" {
		return "."
	}
	return name
}

var errNotDirectory = errors.New("not a directory")

// embeddedAssetInfo implements fs.FileInfo for both files and directories.
type embeddedAssetInfo struct {
	name    string
	size    int64
	mode    fs.FileMode
	modTime time.Time
	dir     bool
}

func (i embeddedAssetInfo) Name() string       { return i.name }
func (i embeddedAssetInfo) Size() int64        { return i.size }
func (i embeddedAssetInfo) Mode() fs.FileMode  { return i.mode }
func (i embeddedAssetInfo) ModTime() time.Time { return i.modTime }
func (i embeddedAssetInfo) IsDir() bool        { return i.dir }
func (i embeddedAssetInfo) Sys() any           { return nil }

// embeddedAssetDirEntry implements fs.DirEntry.
type embeddedAssetDirEntry struct {
	info embeddedAssetInfo
}

func (e embeddedAssetDirEntry) Name() string               { return e.info.name }
func (e embeddedAssetDirEntry) IsDir() bool                { return e.info.dir }
func (e embeddedAssetDirEntry) Type() fs.FileMode          { return e.info.mode.Type() }
func (e embeddedAssetDirEntry) Info() (fs.FileInfo, error) { return e.info, nil }

// embeddedAssetFile is a seekable in-memory file. Embedding *bytes.Reader
// provides Read, Seek and ReadAt for http.ServeContent.
type embeddedAssetFile struct {
	*bytes.Reader
	info embeddedAssetInfo
}

func (f *embeddedAssetFile) Stat() (fs.FileInfo, error) { return f.info, nil }
func (f *embeddedAssetFile) Close() error               { return nil }

// embeddedAssetDir implements fs.ReadDirFile for directory handles.
type embeddedAssetDir struct {
	info    embeddedAssetInfo
	entries []fs.DirEntry
	offset  int
}

func (d *embeddedAssetDir) Stat() (fs.FileInfo, error) { return d.info, nil }
func (d *embeddedAssetDir) Read([]byte) (int, error)   { return 0, errors.New("is a directory") }
func (d *embeddedAssetDir) Close() error               { return nil }

func (d *embeddedAssetDir) ReadDir(n int) ([]fs.DirEntry, error) {
	if n <= 0 {
		remaining := d.entries[d.offset:]
		d.offset = len(d.entries)
		out := make([]fs.DirEntry, len(remaining))
		copy(out, remaining)
		return out, nil
	}
	if d.offset >= len(d.entries) {
		return nil, io.EOF
	}
	end := d.offset + n
	if end > len(d.entries) {
		end = len(d.entries)
	}
	out := make([]fs.DirEntry, end-d.offset)
	copy(out, d.entries[d.offset:end])
	d.offset = end
	return out, nil
}
