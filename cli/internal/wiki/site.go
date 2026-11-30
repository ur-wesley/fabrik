package wiki

import (
	"bytes"
	"context"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"html/template"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/ur-wesley/fabrik/cli/internal/exec"
)

//go:embed assets/page.html assets/app.css assets/app.js
var siteAssets embed.FS

// siteNavItem is one page in the static nav tree. Number matches the GUI ("2", "2.1").
// Open marks the active page and each of its ancestors, which the nav expands.
type siteNavItem struct {
	Number   string
	Title    string
	Href     string
	Children []siteNavItem
	Active   bool
	Open     bool
}

type sitePageData struct {
	Prev            *siteNavItem
	Next            *siteNavItem
	FabrikVersion   string
	GitBadge        string
	GeneratedAt     string
	Generator       string
	PageTitle       string
	RelRoot         string
	BodyHTML        template.HTML
	Version         string
	RepoName        string
	SearchIndexJSON template.JS
	Nav             []siteNavItem
	TOC             []HeadingLink
}

// ExportSite renders the GitBook-style static HTML wiki + search-index.json into siteDir.
func ExportSite(_ context.Context, manifest Manifest, pageContents map[string]string, siteDir string) error {
	tmpl, searchBytes, err := writeSiteStatic(siteDir, manifest, pageContents)
	if err != nil {
		return err
	}

	ordered := append([]PageRecord(nil), manifest.Pages...)
	sort.Slice(ordered, func(i, j int) bool { return ordered[i].Order < ordered[j].Order })

	gitBadge := ""
	if manifest.Provenance.GitShortCommit != "" {
		branch := manifest.Provenance.GitBranch
		if branch == "" {
			branch = "HEAD"
		}
		gitBadge = branch + "@" + manifest.Provenance.GitShortCommit
		if manifest.Provenance.GitDirty {
			gitBadge += "*"
		}
	}

	for idx, p := range ordered {
		relRoot := siteRelRoot(p.Slug)
		nav := siteNavTree(ordered, p.Slug, relRoot)

		var prevItem, nextItem *siteNavItem
		if idx > 0 {
			pr := ordered[idx-1]
			prevItem = &siteNavItem{Title: pr.Title, Href: relRoot + pr.Slug + ".html"}
		}
		if idx+1 < len(ordered) {
			nx := ordered[idx+1]
			nextItem = &siteNavItem{Title: nx.Title, Href: relRoot + nx.Slug + ".html"}
		}

		bodyMD := StripFrontmatterAndBanner(pageContents[p.Slug])
		bodyHTML := RenderMarkdownHTML(bodyMD, relRoot)
		toc := ExtractHeadings(bodyMD)

		//nolint:gosec // G203: bodyHTML is our own escaped markdown render, not user HTML.
		safeBody := template.HTML(bodyHTML)
		//nolint:gosec // G203: searchBytes is our own search index JSON, not user input.
		safeIndex := template.JS(searchBytes)
		data := sitePageData{
			PageTitle:       p.Title,
			RepoName:        manifest.RepoName,
			Version:         manifest.Provenance.Version,
			GitBadge:        gitBadge,
			GeneratedAt:     manifest.Provenance.GeneratedAt,
			Generator:       manifest.Provenance.Generator,
			FabrikVersion:   manifest.Provenance.FabrikVersion,
			RelRoot:         relRoot,
			Nav:             nav,
			BodyHTML:        safeBody,
			TOC:             toc,
			Prev:            prevItem,
			Next:            nextItem,
			SearchIndexJSON: safeIndex,
		}

		cleanSlug, ok := safeRelPagePath(p.Slug)
		if !ok {
			return fmt.Errorf("fabrik wiki: unsafe page slug %q in manifest", p.Slug)
		}
		var buf bytes.Buffer
		if err := tmpl.Execute(&buf, data); err != nil {
			return err
		}
		outHTML := filepath.Join(siteDir, cleanSlug+".html")
		if err := writeAtomic(outHTML, buf.Bytes()); err != nil {
			return err
		}
	}
	return nil
}

// writeSiteStatic writes the shared CSS/JS assets, the search index, and the
// machine files, returning the parsed page template and search index bytes.
func writeSiteStatic(
	siteDir string, manifest Manifest, pageContents map[string]string,
) (*template.Template, []byte, error) {
	tmplRaw, err := siteAssets.ReadFile("assets/page.html")
	if err != nil {
		return nil, nil, err
	}
	cssRaw, err := siteAssets.ReadFile("assets/app.css")
	if err != nil {
		return nil, nil, err
	}
	jsRaw, err := siteAssets.ReadFile("assets/app.js")
	if err != nil {
		return nil, nil, err
	}
	tmpl, err := template.New("page").Parse(string(tmplRaw))
	if err != nil {
		return nil, nil, err
	}

	if err = writeAtomic(filepath.Join(siteDir, "app.css"), cssRaw); err != nil {
		return nil, nil, err
	}
	if err = writeAtomic(filepath.Join(siteDir, "app.js"), jsRaw); err != nil {
		return nil, nil, err
	}

	entries := BuildStaticSearchEntries(manifest.Pages, pageContents, manifest.Capabilities)
	searchBytes, err := json.Marshal(entries)
	if err != nil {
		return nil, nil, err
	}
	if err := writeAtomic(filepath.Join(siteDir, "search-index.json"), searchBytes); err != nil {
		return nil, nil, err
	}

	// Copy machine files into siteDir so relative links in static site resolve cleanly.
	wikiDir := filepath.Dir(siteDir)
	for _, mf := range []string{"llms.txt", "llms-full.txt", "manifest.json"} {
		//nolint:gosec // G304: mf is a fixed filename joined to resolved dirs.
		if data, rerr := os.ReadFile(filepath.Join(wikiDir, mf)); rerr == nil {
			if werr := writeAtomic(filepath.Join(siteDir, mf), data); werr != nil {
				return nil, nil, werr
			}
		}
	}
	return tmpl, searchBytes, nil
}

// siteRelRoot is the relative path from a page's HTML file back to the site root: one "../" per slug segment
// after the first, so `gui/features/graph` (site/gui/features/graph.html) needs "../../".
func siteRelRoot(slug string) string {
	return strings.Repeat("../", strings.Count(slug, "/"))
}

// siteNavTree nests pages under their ParentSlug in display order and numbers them like the GUI
// tree ("1", "2.1"). A page with an unknown or self parent, or one inside a parent cycle, becomes a
// root so that no page disappears from the nav.
func siteNavTree(ordered []PageRecord, activeSlug, relRoot string) []siteNavItem {
	known := make(map[string]bool, len(ordered))
	for _, p := range ordered {
		known[p.Slug] = true
	}
	children := make(map[string][]PageRecord)
	var roots []PageRecord
	for _, p := range ordered {
		if p.ParentSlug != "" && p.ParentSlug != p.Slug && known[p.ParentSlug] {
			children[p.ParentSlug] = append(children[p.ParentSlug], p)
		} else {
			roots = append(roots, p)
		}
	}

	visited := make(map[string]bool, len(ordered))
	var visit func(p PageRecord, number string) siteNavItem
	visit = func(p PageRecord, number string) siteNavItem {
		visited[p.Slug] = true
		item := siteNavItem{
			Number: number,
			Title:  strings.TrimPrefix(p.Title, "Module: "),
			Href:   relRoot + p.Slug + ".html",
			Active: p.Slug == activeSlug,
		}
		for i, child := range children[p.Slug] {
			if visited[child.Slug] {
				continue
			}
			c := visit(child, fmt.Sprintf("%s.%d", number, i+1))
			item.Children = append(item.Children, c)
			if c.Open {
				item.Open = true
			}
		}
		item.Open = item.Open || item.Active
		return item
	}

	var nav []siteNavItem
	for _, root := range roots {
		nav = append(nav, visit(root, strconv.Itoa(len(nav)+1)))
	}
	for _, p := range ordered {
		if !visited[p.Slug] {
			nav = append(nav, visit(p, strconv.Itoa(len(nav)+1)))
		}
	}
	return nav
}

// ExportSiteFromRepo loads existing wiki markdown + manifest and exports siteDir.
func ExportSiteFromRepo(
	ctx context.Context, runner exec.Runner, repoPath, outOverride, siteOverride string,
) (string, error) {
	root, err := ResolveRepo(repoPath) //nolint:contextcheck
	if err != nil {
		return "", err
	}
	outDir := ResolveOutDir(root, outOverride)
	m, err := LoadManifest(outDir)
	if err != nil {
		return "", fmt.Errorf("wiki not built yet in %s (run: fabrik wiki build): %w", outDir, err)
	}
	contents := make(map[string]string, len(m.Pages))
	for _, p := range m.Pages {
		rel, ok := safeRelPagePath(p.Path)
		if !ok {
			return "", fmt.Errorf("fabrik wiki: unsafe page path %q in manifest", p.Path)
		}
		//nolint:gosec // G304: rel passed safeRelPagePath validation above.
		raw, rerr := os.ReadFile(filepath.Join(outDir, filepath.FromSlash(rel)))
		if rerr != nil {
			return "", rerr
		}
		contents[p.Slug] = string(raw)
	}
	siteDir := strings.TrimSpace(siteOverride)
	if siteDir == "" {
		siteDir = filepath.Join(outDir, "site")
	} else if !filepath.IsAbs(siteDir) {
		siteDir = filepath.Join(root, filepath.FromSlash(siteDir))
	}
	if err := ExportSite(ctx, m, contents, siteDir); err != nil {
		return "", err
	}
	return siteDir, nil
}

// ServeOpts configures the local GitBook HTTP server.
type ServeOpts struct {
	Synth    Synthesizer
	Runner   exec.Runner
	RepoPath string
	OutDir   string
	Addr     string
}

// NewSiteHandler builds the HTTP mux serving static site files + /api/search, /api/status, /api/ask.
func NewSiteHandler(opts ServeOpts) (http.Handler, string, error) {
	root, err := ResolveRepo(opts.RepoPath) //nolint:contextcheck
	if err != nil {
		return nil, "", err
	}
	outDir := ResolveOutDir(root, opts.OutDir)
	siteDir := filepath.Join(outDir, "site")
	if _, err := os.Stat(filepath.Join(siteDir, "index.html")); os.IsNotExist(err) {
		if _, err := ExportSiteFromRepo(context.Background(), opts.Runner, root, outDir, siteDir); err != nil {
			return nil, "", err
		}
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/api/status", func(w http.ResponseWriter, r *http.Request) {
		st, err := CheckStatus(r.Context(), opts.Runner, root, outDir)
		writeJSONResp(w, st, err)
	})
	mux.HandleFunc("/api/manifest", func(w http.ResponseWriter, r *http.Request) {
		m, err := ListManifest(r.Context(), opts.Runner, root, outDir)
		writeJSONResp(w, m, err)
	})
	mux.HandleFunc("/api/search", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query().Get("q")
		limit, lerr := strconv.Atoi(r.URL.Query().Get("limit"))
		if lerr != nil {
			limit = 0
		}
		res, err := Search(r.Context(), root, outDir, q, limit)
		writeJSONResp(w, res, err)
	})
	mux.HandleFunc("/api/ask", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		if !isSafeLocalPostRequest(r) {
			http.Error(w, "forbidden cross-origin request", http.StatusForbidden)
			return
		}
		var body struct {
			Question string `json:"question"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		res, err := Ask(r.Context(), opts.Runner, root, outDir, body.Question, opts.Synth)
		writeJSONResp(w, res, err)
	})

	fileSrv := http.FileServer(http.Dir(siteDir))
	mux.Handle("/", fileSrv)
	return mux, siteDir, nil
}

// ServeSite starts the local HTTP server until ctx is cancelled.
func ServeSite(ctx context.Context, opts ServeOpts, onListen func(url string)) error {
	handler, _, err := NewSiteHandler(opts) //nolint:contextcheck
	if err != nil {
		return err
	}
	addr := strings.TrimSpace(opts.Addr)
	if addr == "" {
		addr = "127.0.0.1:4321"
	}
	ln, err := (&net.ListenConfig{}).Listen(ctx, "tcp", addr)
	if err != nil {
		return err
	}
	srv := &http.Server{Handler: handler, ReadHeaderTimeout: 10 * time.Second}
	if onListen != nil {
		onListen("http://" + ln.Addr().String() + "/")
	}
	go func() {
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer cancel()
		if serr := srv.Shutdown(shutdownCtx); serr != nil {
			return
		}
	}()
	err = srv.Serve(ln)
	if errors.Is(err, http.ErrServerClosed) {
		return nil
	}
	return err
}

func writeJSONResp(w http.ResponseWriter, v any, err error) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	if err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		//nolint:errcheck,gosec // best-effort error report; the client may already be gone (G104).
		json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
		return
	}
	//nolint:errcheck,gosec // best-effort response; encode failures mean the client is gone (G104).
	json.NewEncoder(w).Encode(v)
}

func isSafeLocalPostRequest(r *http.Request) bool {
	ct := strings.ToLower(strings.TrimSpace(r.Header.Get("Content-Type")))
	if !strings.HasPrefix(ct, "application/json") {
		return false
	}
	if strings.EqualFold(strings.TrimSpace(r.Header.Get("Sec-Fetch-Site")), "cross-site") {
		return false
	}
	if origin := strings.TrimSpace(r.Header.Get("Origin")); origin != "" {
		u, err := url.Parse(origin)
		if err != nil || !strings.EqualFold(u.Host, r.Host) {
			return false
		}
	}
	return true
}
