//go:build !server && !headless

package chatgate

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
)

// WebDirEnv is the environment override for the T3 fork web build folder.
const WebDirEnv = "FABRIK_T3_WEB_DIR"

// ExpandHome expands a leading ~/ or ~\ to the user's home folder.
func ExpandHome(p string) string {
	p = strings.TrimSpace(p)
	if p == "~" {
		if home, err := os.UserHomeDir(); err == nil {
			return home
		}
		return p
	}
	if strings.HasPrefix(p, "~/") || strings.HasPrefix(p, `~\`) {
		if home, err := os.UserHomeDir(); err == nil {
			return filepath.Join(home, p[2:])
		}
	}
	return p
}

// InspectWebDir checks that dir is a usable T3 web build and returns the web
// build version found in it (empty when it cannot be read).
func InspectWebDir(dir string) (string, error) {
	dir = ExpandHome(dir)
	if strings.TrimSpace(dir) == "" {
		return "", errors.New("T3 web build folder is not configured (set FABRIK_T3_WEB_DIR or chat_gate.web_dir in settings.toml)")
	}
	abs, err := filepath.Abs(dir)
	if err != nil {
		return "", fmt.Errorf("T3 web build folder %q is invalid: %w", dir, err)
	}
	info, err := os.Stat(abs)
	if err != nil || !info.IsDir() {
		return "", fmt.Errorf("T3 web build folder not found: %s", abs)
	}
	idx, err := os.Stat(filepath.Join(abs, "index.html"))
	if err != nil || idx.IsDir() {
		return "", fmt.Errorf("T3 web build has no index.html: %s", abs)
	}
	return DetectWebVersion(abs), nil
}

var (
	appVersionPattern     = regexp.MustCompile("APP_VERSION:\\s*[`'\"]([0-9][0-9A-Za-z.+-]*)[`'\"]")
	serviceVersionPattern = regexp.MustCompile("serviceVersion:\\s*[`'\"]([0-9][0-9A-Za-z.+-]*)[`'\"]")
	bootVersionPattern    = regexp.MustCompile("let\\s+[A-Za-z_$][\\w$]*=\\s*[`'\"]([0-9]+\\.[0-9]+\\.[0-9]+[0-9A-Za-z.+-]*)[`'\"];return\\{version:[A-Za-z_$][\\w$]*,channel:")
	moduleScriptPattern   = regexp.MustCompile(`<script[^>]*type="module"[^>]*src="(/assets/[^"]+\.js)"`)
	anyScriptPattern      = regexp.MustCompile(`<script[^>]*src="(/assets/[^"]+\.js)"`)
)

type versionCacheEntry struct {
	version string
	mtime   time.Time
	size    int64
}

var versionCache = struct {
	mu sync.Mutex
	m  map[string]versionCacheEntry
}{m: make(map[string]versionCacheEntry)}

// DetectWebVersion reads the web build's version. T3's Vite build stamps
// APP_VERSION (from apps/web/src/branding.ts) into the entry JS chunk, e.g.
// the Vite env object `{APP_VERSION:\`0.1.17\`,...}` or the boot-error version
// literal. We read the module entry script named by index.html and match that
// literal; the directory listing is never scanned.
func DetectWebVersion(dir string) string {
	abs, err := filepath.Abs(ExpandHome(dir))
	if err != nil {
		return ""
	}
	idxPath := filepath.Join(abs, "index.html")
	info, err := os.Stat(idxPath)
	if err != nil {
		return ""
	}
	cacheKey := abs
	versionCache.mu.Lock()
	if entry, ok := versionCache.m[cacheKey]; ok && entry.mtime.Equal(info.ModTime()) && entry.size == info.Size() {
		versionCache.mu.Unlock()
		return entry.version
	}
	versionCache.mu.Unlock()

	version := detectWebVersionUncached(abs, idxPath)
	versionCache.mu.Lock()
	versionCache.m[cacheKey] = versionCacheEntry{version: version, mtime: info.ModTime(), size: info.Size()}
	versionCache.mu.Unlock()
	return version
}

func detectWebVersionUncached(root, indexPath string) string {
	raw, err := os.ReadFile(indexPath) //nolint:gosec // configured web build folder
	if err != nil {
		return ""
	}
	html := string(raw)
	matches := moduleScriptPattern.FindAllStringSubmatch(html, -1)
	if len(matches) == 0 {
		matches = anyScriptPattern.FindAllStringSubmatch(html, -1)
	}
	for _, m := range matches {
		if len(m) < 2 {
			continue
		}
		rel := strings.TrimPrefix(m[1], "/")
		entry := filepath.Join(root, filepath.FromSlash(rel))
		if v := versionFromJSFile(entry); v != "" {
			return v
		}
	}
	// Older or unusual builds may place the literal in a sibling chunk.
	candidates, _ := filepath.Glob(filepath.Join(root, "assets", "*.js"))
	for _, c := range candidates {
		base := strings.ToLower(filepath.Base(c))
		if !strings.HasPrefix(base, "index-") && !strings.HasPrefix(base, "main-") && !strings.HasPrefix(base, "ownerwindow-") {
			continue
		}
		if v := versionFromJSFile(c); v != "" {
			return v
		}
	}
	return ""
}

func versionFromJSFile(path string) string {
	info, err := os.Stat(path)
	if err != nil || info.IsDir() || info.Size() > 32<<20 {
		return ""
	}
	raw, err := os.ReadFile(path) //nolint:gosec // configured web build folder
	if err != nil {
		return ""
	}
	for _, re := range []*regexp.Regexp{appVersionPattern, serviceVersionPattern, bootVersionPattern} {
		if m := re.FindSubmatch(raw); len(m) >= 2 {
			return string(m[1])
		}
	}
	return ""
}
