package mcpserver

import (
	"context"
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/ur-wesley/fabrik/cli/internal/exec"
	"github.com/ur-wesley/fabrik/cli/internal/wiki"
)

type wikiPathIn struct {
	OutDir      *string `json:"out_dir,omitempty"`
	ProjectPath *string `json:"project_path,omitempty"`
}

type wikiReadIn struct {
	OutDir      *string `json:"out_dir,omitempty"`
	ProjectPath *string `json:"project_path,omitempty"`
	Slug        string  `json:"slug"`
}

type wikiSearchIn struct {
	Limit       *int    `json:"limit,omitempty"`
	OutDir      *string `json:"out_dir,omitempty"`
	ProjectPath *string `json:"project_path,omitempty"`
	Query       string  `json:"query"`
}

type wikiBuildIn struct {
	Mode        *string `json:"mode,omitempty"`
	Fresh       *bool   `json:"fresh,omitempty"`
	Site        *bool   `json:"site,omitempty"`
	OutDir      *string `json:"out_dir,omitempty"`
	ProjectPath *string `json:"project_path,omitempty"`
}

type wikiAskIn struct {
	OutDir      *string `json:"out_dir,omitempty"`
	ProjectPath *string `json:"project_path,omitempty"`
	Question    string  `json:"question"`
}

func resolveWikiRepo(ctx context.Context, projectPath string) (string, error) {
	pp := strings.TrimSpace(projectPath)
	if pp == "" {
		cwd, err := sessionCwd(ctx)
		if err != nil {
			return "", err
		}
		pp = cwd
	}
	//nolint:contextcheck // wiki.ResolveRepo shells out to git via store.RepoRoot; no context API exists upstream.
	return wiki.ResolveRepo(pp)
}

func handleWikiStatus(ctx context.Context,
	_ *mcp.CallToolRequest, in wikiPathIn) (*mcp.CallToolResult, wiki.StatusResult, error) {
	//nolint:contextcheck // resolveWikiRepo shells out to git via store.RepoRoot; no context API exists upstream.
	root, err := resolveWikiRepo(ctx, strVal(in.ProjectPath))
	if err != nil {
		return nil, wiki.StatusResult{}, err
	}
	st, err := wiki.CheckStatus(ctx, exec.OSRunner{}, root, strVal(in.OutDir))
	return nil, st, err
}

func handleWikiList(ctx context.Context,
	_ *mcp.CallToolRequest, in wikiPathIn) (*mcp.CallToolResult, wiki.Manifest, error) {
	//nolint:contextcheck // resolveWikiRepo shells out to git via store.RepoRoot; no context API exists upstream.
	root, err := resolveWikiRepo(ctx, strVal(in.ProjectPath))
	if err != nil {
		return nil, wiki.Manifest{}, err
	}
	m, err := wiki.ListManifest(ctx, exec.OSRunner{}, root, strVal(in.OutDir))
	return nil, m, err
}

func handleWikiRead(ctx context.Context,
	_ *mcp.CallToolRequest, in wikiReadIn) (*mcp.CallToolResult, wiki.PageContent, error) {
	//nolint:contextcheck // resolveWikiRepo shells out to git via store.RepoRoot; no context API exists upstream.
	root, err := resolveWikiRepo(ctx, strVal(in.ProjectPath))
	if err != nil {
		return nil, wiki.PageContent{}, err
	}
	p, err := wiki.ReadPage(ctx, exec.OSRunner{}, root, strVal(in.OutDir), in.Slug)
	return nil, p, err
}

func handleWikiSearch(ctx context.Context,
	_ *mcp.CallToolRequest, in wikiSearchIn) (*mcp.CallToolResult, wiki.SearchResult, error) {
	//nolint:contextcheck // resolveWikiRepo shells out to git via store.RepoRoot; no context API exists upstream.
	root, err := resolveWikiRepo(ctx, strVal(in.ProjectPath))
	if err != nil {
		return nil, wiki.SearchResult{}, err
	}
	res, err := wiki.Search(ctx, root, strVal(in.OutDir), in.Query, intVal(in.Limit))
	return nil, res, err
}

func handleWikiBuild(ctx context.Context,
	_ *mcp.CallToolRequest, in wikiBuildIn) (*mcp.CallToolResult, wiki.BuildResult, error) {
	//nolint:contextcheck // resolveWikiRepo shells out to git via store.RepoRoot; no context API exists upstream.
	root, err := resolveWikiRepo(ctx, strVal(in.ProjectPath))
	if err != nil {
		return nil, wiki.BuildResult{}, err
	}
	mode := strVal(in.Mode)
	if mode == "" {
		mode = "deterministic"
	}
	opts := wiki.BuildOpts{
		RepoPath: root,
		OutDir:   strVal(in.OutDir),
		Mode:     mode,
		Fresh:    boolVal(in.Fresh),
		Site:     in.Site == nil || *in.Site,
		SiteSet:  true,
	}
	res, err := wiki.Build(ctx, exec.OSRunner{}, opts, nil)
	return nil, res, err
}

func handleWikiAsk(ctx context.Context,
	_ *mcp.CallToolRequest, in wikiAskIn) (*mcp.CallToolResult, wiki.AskResult, error) {
	//nolint:contextcheck // resolveWikiRepo shells out to git via store.RepoRoot; no context API exists upstream.
	root, err := resolveWikiRepo(ctx, strVal(in.ProjectPath))
	if err != nil {
		return nil, wiki.AskResult{}, err
	}
	res, err := wiki.Ask(ctx, exec.OSRunner{}, root, strVal(in.OutDir), in.Question, nil)
	return nil, res, err
}

// registerWikiResources registers the wiki resources using the process
// environment as the session config.
func registerWikiResources(s *mcp.Server) {
	registerWikiResourcesWithConfig(s, SessionConfigFromEnv())
}

// registerWikiResourcesWithConfig registers the wiki resources, resolving the
// repository from cfg for every read.
func registerWikiResourcesWithConfig(s *mcp.Server, cfg SessionConfig) {
	s.AddResource(&mcp.Resource{
		URI:         "fabrik://wiki/index",
		Name:        "Fabrik Wiki llms.txt",
		Description: "Machine-readable wiki index (llms.txt) for the active repository",
		MIMEType:    "text/markdown",
	}, func(ctx context.Context, req *mcp.ReadResourceRequest) (*mcp.ReadResourceResult, error) {
		//nolint:contextcheck // resolveWikiRepo shells out to git via store.RepoRoot; no context API exists upstream.
		root, err := resolveWikiRepo(WithSessionConfig(ctx, cfg), "")
		if err != nil {
			return nil, err
		}
		p, err := wiki.ReadPage(ctx, exec.OSRunner{}, root, "", "llms")
		if err != nil {
			return nil, err
		}
		return &mcp.ReadResourceResult{
			Contents: []*mcp.ResourceContents{{
				URI:      req.Params.URI,
				MIMEType: "text/markdown",
				Text:     p.Markdown,
			}},
		}, nil
	})

	s.AddResource(&mcp.Resource{
		URI:         "fabrik://wiki/manifest",
		Name:        "Fabrik Wiki Manifest",
		Description: "JSON catalog of wiki pages, provenance, file hashes, and capabilities",
		MIMEType:    "application/json",
	}, func(ctx context.Context, req *mcp.ReadResourceRequest) (*mcp.ReadResourceResult, error) {
		//nolint:contextcheck // resolveWikiRepo shells out to git via store.RepoRoot; no context API exists upstream.
		root, err := resolveWikiRepo(WithSessionConfig(ctx, cfg), "")
		if err != nil {
			return nil, err
		}
		m, err := wiki.ListManifest(ctx, exec.OSRunner{}, root, "")
		if err != nil {
			return nil, err
		}
		raw, merr := json.MarshalIndent(m, "", "  ")
		if merr != nil {
			return nil, merr
		}
		return &mcp.ReadResourceResult{
			Contents: []*mcp.ResourceContents{{
				URI:      req.Params.URI,
				MIMEType: "application/json",
				Text:     string(raw),
			}},
		}, nil
	})

	s.AddResourceTemplate(&mcp.ResourceTemplate{
		URITemplate: "fabrik://wiki/page/{slug}",
		Name:        "Fabrik Wiki Page",
		Description: "Read a generated wiki page by slug",
		MIMEType:    "text/markdown",
	}, func(ctx context.Context, req *mcp.ReadResourceRequest) (*mcp.ReadResourceResult, error) {
		slug := strings.TrimPrefix(req.Params.URI, "fabrik://wiki/page/")
		slug = strings.TrimSpace(filepath.ToSlash(slug))
		if slug == "" {
			return nil, fmt.Errorf("missing wiki slug in URI %q", req.Params.URI)
		}
		//nolint:contextcheck // resolveWikiRepo shells out to git via store.RepoRoot; no context API exists upstream.
		root, err := resolveWikiRepo(WithSessionConfig(ctx, cfg), "")
		if err != nil {
			return nil, err
		}
		p, err := wiki.ReadPage(ctx, exec.OSRunner{}, root, "", slug)
		if err != nil {
			return nil, err
		}
		return &mcp.ReadResourceResult{
			Contents: []*mcp.ResourceContents{{
				URI:      req.Params.URI,
				MIMEType: "text/markdown",
				Text:     p.Markdown,
			}},
		}, nil
	})
}
