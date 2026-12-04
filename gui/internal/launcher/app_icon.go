package launcher

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"

	"github.com/ur-wesley/fabrik/gui/internal/repopath"
)

// IconLookupRequest identifies one shortcut or stack step whose native OS/file icon should be resolved.
type IconLookupRequest struct {
	Key        string   `json:"key"`
	Kind       string   `json:"kind"`
	Target     string   `json:"target"`
	WorkingDir string   `json:"working_dir,omitempty"`
	ExtraPaths []string `json:"extra_paths,omitempty"`
}

// ResolvedIconTarget represents a normalized existing filesystem path (and cache validator) for icon extraction.
type ResolvedIconTarget struct {
	Path   string
	ModKey string
	IsDir  bool
	Exists bool
}

//nolint:gochecknoglobals // process-wide icon cache guarded by iconMemMu.
var (
	iconMemMu    sync.RWMutex
	iconMemCache = make(map[string]string)
)

const (
	maxThumbnailFileBytes  = 4 << 20 // 4 MiB guard for image thumbnailing
	maxIconMemCacheEntries = 256
)

// ResolveIconTarget resolves req to a concrete existing filesystem path (or executable on PATH) and modKey.
func ResolveIconTarget(req IconLookupRequest) ResolvedIconTarget {
	kind := strings.ToLower(strings.TrimSpace(req.Kind))
	raw := strings.TrimSpace(req.Target)
	if raw == "" || kind == "url" || kind == "stack" || kind == "delay" {
		return ResolvedIconTarget{}
	}
	lowerRaw := strings.ToLower(raw)
	if strings.HasPrefix(lowerRaw, "http://") || strings.HasPrefix(lowerRaw, "https://") {
		return ResolvedIconTarget{}
	}

	cleaned := strings.Trim(raw, `"'`)
	if cleaned == "" {
		return ResolvedIconTarget{}
	}
	expanded := repopath.ExpandHome(cleaned)

	// Try direct stat first so paths containing spaces (e.g. C:\Program Files\App\app.exe) win.
	if info, err := os.Lstat(expanded); err == nil {
		abs := repopath.CleanAbs(expanded)
		if abs == "" {
			abs = filepath.Clean(expanded)
		}
		return buildResolvedTarget(abs, info)
	}

	// For commands, CLI presets, or binaries with arguments, isolate token 0 and resolve on PATH/extra dirs.
	if kind == "command" || kind == "cli" || kind == "tool" || kind == "binary" || kind == "" {
		if target, ok := resolveCommandIconTarget(cleaned, expanded, req); ok {
			return target
		}
	}

	return ResolvedIconTarget{}
}

// resolveCommandIconTarget isolates token 0 of a command and resolves it on
// PATH/extra dirs, returning the first target that stats cleanly.
func resolveCommandIconTarget(cleaned, expanded string, req IconLookupRequest) (ResolvedIconTarget, bool) {
	binTok := expanded
	if toks, err := SplitCommandArgs(cleaned); err == nil && len(toks) > 0 {
		binTok = repopath.ExpandHome(toks[0])
	}
	resolved, _, ok := ResolveExecutable(binTok, req.WorkingDir, req.ExtraPaths)
	if !ok {
		return ResolvedIconTarget{}, false
	}
	preferred := preferSiblingDesktopExe(resolved)
	info, err := os.Lstat(preferred)
	if err != nil {
		return ResolvedIconTarget{}, false
	}
	abs := repopath.CleanAbs(preferred)
	if abs == "" {
		abs = filepath.Clean(preferred)
	}
	return buildResolvedTarget(abs, info), true
}

// preferSiblingDesktopExe handles Windows CLI wrapper shims such as `.../bin/code.cmd`
// next to `../Code.exe` so GUI app shortcuts display the real desktop binary icon.
func preferSiblingDesktopExe(resolved string) string {
	if runtime.GOOS != "windows" {
		return resolved
	}
	ext := strings.ToLower(filepath.Ext(resolved))
	if ext != ".cmd" && ext != ".bat" {
		return resolved
	}
	dir := filepath.Dir(resolved)
	if !strings.EqualFold(filepath.Base(dir), "bin") {
		return resolved
	}
	base := strings.TrimSuffix(filepath.Base(resolved), filepath.Ext(resolved))
	if base == "" {
		return resolved
	}
	sibling := filepath.Join(filepath.Dir(dir), base+".exe")
	if info, err := os.Stat(sibling); err == nil && !info.IsDir() {
		return sibling
	}
	return resolved
}

func buildResolvedTarget(abs string, info os.FileInfo) ResolvedIconTarget {
	modKey := fmt.Sprintf("%d:%d", info.Size(), info.ModTime().UnixNano())
	return ResolvedIconTarget{
		Path:   abs,
		IsDir:  info.IsDir(),
		Exists: true,
		ModKey: modKey,
	}
}

// ResolveIconDataURL returns a base64 PNG data URL for req when a native OS icon or image thumbnail is available.
func ResolveIconDataURL(req IconLookupRequest) string {
	target := ResolveIconTarget(req)
	if !target.Exists || target.Path == "" {
		return ""
	}

	memKey := strings.ToLower(target.Path) + "|" + target.ModKey
	iconMemMu.RLock()
	cached, ok := iconMemCache[memKey]
	iconMemMu.RUnlock()
	if ok {
		return cached
	}

	var dataURL string
	if !target.IsDir {
		ext := strings.ToLower(filepath.Ext(target.Path))
		if ext == ".png" || ext == ".jpg" || ext == ".jpeg" || ext == ".gif" {
			dataURL = buildImageThumbnailDataURL(target.Path)
		}
	}
	if dataURL == "" {
		dataURL = extractPlatformIconDataURL(target.Path, target.IsDir)
	}

	if dataURL != "" {
		iconMemMu.Lock()
		if len(iconMemCache) >= maxIconMemCacheEntries {
			for k := range iconMemCache {
				delete(iconMemCache, k)
				break
			}
		}
		iconMemCache[memKey] = dataURL
		iconMemMu.Unlock()
	}
	return dataURL
}

func buildImageThumbnailDataURL(path string) string {
	info, err := os.Stat(path)
	if err != nil || info.IsDir() || info.Size() <= 0 || info.Size() > maxThumbnailFileBytes {
		return ""
	}
	f, err := os.Open(path) //nolint:gosec // path from validated icon lookup (repo file or executable on PATH)
	if err != nil {
		return ""
	}
	defer closeQuiet(f)

	src, _, err := image.Decode(f)
	if err != nil {
		return ""
	}
	bounds := src.Bounds()
	w, h := bounds.Dx(), bounds.Dy()
	if w <= 0 || h <= 0 {
		return ""
	}

	const maxDim = 40
	dstW, dstH := w, h
	if w > maxDim || h > maxDim {
		if w >= h {
			dstW = maxDim
			dstH = max(1, (h*maxDim)/w)
		} else {
			dstH = maxDim
			dstW = max(1, (w*maxDim)/h)
		}
	}

	dst := image.NewNRGBA(image.Rect(0, 0, dstW, dstH))
	for y := 0; y < dstH; y++ {
		sy := bounds.Min.Y + (y*h)/dstH
		for x := 0; x < dstW; x++ {
			sx := bounds.Min.X + (x*w)/dstW
			dst.Set(x, y, src.At(sx, sy))
		}
	}

	var buf bytes.Buffer
	if err := png.Encode(&buf, dst); err != nil {
		return ""
	}
	return "data:image/png;base64," + base64.StdEncoding.EncodeToString(buf.Bytes())
}
