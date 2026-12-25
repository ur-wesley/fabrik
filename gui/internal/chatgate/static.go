//go:build !server && !headless

package chatgate

import (
	"errors"
	"fmt"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/ur-wesley/fabrik/gui/internal/gatecore"
)

func (g *Gate) writeStatusPage(w http.ResponseWriter, status int, message string) {
	h := w.Header()
	h.Set("Content-Security-Policy", g.csp)
	h.Set("Referrer-Policy", "no-referrer")
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Cache-Control", "no-store")
	gatecore.WritePlain(w, status, message)
}

func (g *Gate) handleStatic(w http.ResponseWriter, r *http.Request, clean string) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.Header().Set("Allow", "GET, HEAD")
		gatecore.WritePlain(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	root, err := resolveWebRoot(g.webDir())
	if err != nil {
		g.writeStatusPage(w, http.StatusServiceUnavailable, err.Error())
		return
	}
	file, err := findStaticFile(root, clean)
	if err != nil {
		gatecore.WritePlain(w, http.StatusForbidden, "forbidden")
		return
	}
	if file != "" {
		g.serveStaticFile(w, r, file, clean)
		return
	}
	if strings.HasPrefix(clean, "/assets/") || strings.HasPrefix(clean, "/.well-known/") {
		gatecore.WritePlain(w, http.StatusNotFound, "not found")
		return
	}
	// Every other path is a client-side route of the web app.
	g.serveIndex(w, r, filepath.Join(root, "index.html"))
}

// resolveWebRoot returns the real path of a usable web build folder.
func resolveWebRoot(webDir string) (string, error) {
	if _, err := InspectWebDir(webDir); err != nil {
		return "", err
	}
	root, err := filepath.Abs(ExpandHome(webDir))
	if err != nil {
		return "", fmt.Errorf("T3 web build folder is invalid: %w", err)
	}
	realRoot, err := filepath.EvalSymlinks(root)
	if err != nil {
		return "", fmt.Errorf("T3 web build folder not found: %s", root)
	}
	return realRoot, nil
}

var errOutsideRoot = errors.New("path leaves the web build folder")

// findStaticFile resolves a cleaned request path to a file below root. A folder
// resolves to its index.html. It returns "" when there is no such file and
// errOutsideRoot when the path or a symlink leaves root.
func findStaticFile(root, clean string) (string, error) {
	candidate := filepath.Join(root, filepath.FromSlash(strings.TrimPrefix(clean, "/")))
	if !withinRoot(root, candidate) {
		return "", errOutsideRoot
	}
	file, err := filepath.EvalSymlinks(candidate)
	if err != nil {
		return "", nil //nolint:nilerr // missing file: the caller picks 404 or the app shell
	}
	if !withinRoot(root, file) {
		return "", errOutsideRoot
	}
	info, err := os.Stat(file)
	if err != nil {
		return "", nil //nolint:nilerr // removed meanwhile: same as missing
	}
	if !info.IsDir() {
		return file, nil
	}
	index, err := filepath.EvalSymlinks(filepath.Join(file, "index.html"))
	if err != nil || !withinRoot(root, index) {
		return "", nil //nolint:nilerr // folder without its own page
	}
	if info, err := os.Stat(index); err != nil || info.IsDir() {
		return "", nil //nolint:nilerr // folder without its own page
	}
	return index, nil
}

func withinRoot(root, candidate string) bool {
	rel, err := filepath.Rel(root, candidate)
	if err != nil || filepath.IsAbs(rel) {
		return false
	}
	return rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

func (g *Gate) serveIndex(w http.ResponseWriter, r *http.Request, indexPath string) {
	eval, err := filepath.EvalSymlinks(indexPath)
	if err != nil {
		g.writeStatusPage(w, http.StatusServiceUnavailable, "T3 web build has no index.html")
		return
	}
	raw, err := os.ReadFile(eval) //nolint:gosec // configured web build folder
	if err != nil {
		g.writeStatusPage(w, http.StatusServiceUnavailable, "T3 web build has no index.html")
		return
	}
	body := gatecore.InjectConfigScript(raw, ConfigScriptTag)
	h := w.Header()
	h.Set("Content-Type", "text/html; charset=utf-8")
	h.Set("Cache-Control", "no-cache")
	h.Set("Content-Security-Policy", g.csp)
	h.Del("X-Frame-Options")
	h.Set("Referrer-Policy", "no-referrer")
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Content-Length", fmt.Sprint(len(body)))
	w.WriteHeader(http.StatusOK)
	if r.Method != http.MethodHead {
		_, _ = w.Write(body)
	}
}

func (g *Gate) serveStaticFile(w http.ResponseWriter, r *http.Request, file, clean string) {
	if strings.EqualFold(filepath.Base(file), "index.html") {
		g.serveIndex(w, r, file)
		return
	}
	f, err := os.Open(file) //nolint:gosec // configured web build folder
	if err != nil {
		gatecore.WritePlain(w, http.StatusNotFound, "not found")
		return
	}
	defer func() { _ = f.Close() }()
	info, err := f.Stat()
	if err != nil || info.IsDir() {
		gatecore.WritePlain(w, http.StatusNotFound, "not found")
		return
	}
	h := w.Header()
	h.Set("Content-Type", contentTypeFor(file))
	h.Set("Cache-Control", "no-cache")
	if strings.HasPrefix(clean, "/assets/") {
		h.Set("Cache-Control", "public, max-age=31536000, immutable")
	}
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Referrer-Policy", "no-referrer")
	http.ServeContent(w, r, filepath.Base(file), info.ModTime(), f)
}

// contentTypes pins the types a web build needs: the Windows registry can map
// extensions such as .js to something browsers refuse to run.
var contentTypes = map[string]string{
	".js":          "text/javascript; charset=utf-8",
	".mjs":         "text/javascript; charset=utf-8",
	".css":         "text/css; charset=utf-8",
	".html":        "text/html; charset=utf-8",
	".htm":         "text/html; charset=utf-8",
	".json":        "application/json; charset=utf-8",
	".map":         "application/json; charset=utf-8",
	".webmanifest": "application/manifest+json; charset=utf-8",
	".svg":         "image/svg+xml",
	".woff2":       "font/woff2",
	".woff":        "font/woff",
	".ttf":         "font/ttf",
	".otf":         "font/otf",
	".png":         "image/png",
	".jpg":         "image/jpeg",
	".jpeg":        "image/jpeg",
	".gif":         "image/gif",
	".webp":        "image/webp",
	".avif":        "image/avif",
	".ico":         "image/x-icon",
	".wasm":        "application/wasm",
	".mp3":         "audio/mpeg",
	".mp4":         "video/mp4",
	".webm":        "video/webm",
	".pdf":         "application/pdf",
	".txt":         "text/plain; charset=utf-8",
	".xml":         "application/xml",
}

func contentTypeFor(name string) string {
	ext := strings.ToLower(filepath.Ext(name))
	if t, ok := contentTypes[ext]; ok {
		return t
	}
	if t := mime.TypeByExtension(ext); t != "" {
		return t
	}
	return "application/octet-stream"
}
