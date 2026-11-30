package mcpserver

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/ur-wesley/fabrik/cli/internal/exec"
	"github.com/ur-wesley/fabrik/cli/internal/graph"
	"github.com/ur-wesley/fabrik/cli/internal/wiki"
)

type wikiPathIn struct {
	OutDir      *string `json:"out_dir,omitempty"`
	ProjectPath *string `json:"project_path,omitempty"`
}

type wikiReadIn struct {
	Slug        string  `json:"slug"`
	OutDir      *string `json:"out_dir,omitempty"`
	ProjectPath *string `json:"project_path,omitempty"`
}

type wikiSearchIn struct {
	Query       string  `json:"query"`
	Limit       *int    `json:"limit,omitempty"`
	OutDir      *string `json:"out_dir,omitempty"`
	ProjectPath *string `json:"project_path,omitempty"`
}

type wikiBuildIn struct {
	Mode        *string `json:"mode,omitempty"`
	Fresh       *bool   `json:"fresh,omitempty"`
	Site        *bool   `json:"site,omitempty"`
	OutDir      *string `json:"out_dir,omitempty"`
	ProjectPath *string `json:"project_path,omitempty"`
}

type wikiAskIn struct {
	Question    string  `json:"question"`
	OutDir      *string `json:"out_dir,omitempty"`
	ProjectPath *string `json:"project_path,omitempty"`
}

func resolveWikiRepo(projectPath string) (string, error) {
	pp := strings.TrimSpace(projectPath)
	if pp == "" {
		cwd, err := os.Getwd()
		if err != nil {
			return "", err
		}
		pp = cwd
	}
	return wiki.ResolveRepo(pp)
}

func handleWikiStatus(ctx context.Context, _ *mcp.CallToolRequest, in wikiPathIn) (*mcp.CallToolResult, wiki.StatusResult, error) {
	root, err := resolveWikiRepo(strVal(in.ProjectPath))
	if err != nil {
		return nil, wiki.StatusResult{}, err
	}
	st, err := wiki.CheckStatus(ctx, exec.OSRunner{}, root, strVal(in.OutDir))
	return nil, st, err
}

func handleWikiList(ctx context.Context, _ *mcp.CallToolRequest, in wikiPathIn) (*mcp.CallToolResult, wiki.Manifest, error) {
	root, err := resolveWikiRepo(strVal(in.ProjectPath))
	if err != nil {
		return nil, wiki.Manifest{}, err
	}
	m, err := wiki.ListManifest(ctx, exec.OSRunner{}, root, strVal(in.OutDir))
	return nil, m, err
}

func handleWikiRead(ctx context.Context, _ *mcp.CallToolRequest, in wikiReadIn) (*mcp.CallToolResult, wiki.PageContent, error) {
	root, err := resolveWikiRepo(strVal(in.ProjectPath))
	if err != nil {
		return nil, wiki.PageContent{}, err
	}
	p, err := wiki.ReadPage(ctx, exec.OSRunner{}, root, strVal(in.OutDir), in.Slug)
	return nil, p, err
}

func handleWikiSearch(ctx context.Context, _ *mcp.CallToolRequest, in wikiSearchIn) (*mcp.CallToolResult, wiki.SearchResult, error) {
	root, err := resolveWikiRepo(strVal(in.ProjectPath))
	if err != nil {
		return nil, wiki.SearchResult{}, err
	}
	res, err := wiki.Search(ctx, root, strVal(in.OutDir), in.Query, intVal(in.Limit))
	return nil, res, err
}

func handleWikiBuild(ctx context.Context, _ *mcp.CallToolRequest, in wikiBuildIn) (*mcp.CallToolResult, wiki.BuildResult, error) {
	root, err := resolveWikiRepo(strVal(in.ProjectPath))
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

func handleWikiAsk(ctx context.Context, _ *mcp.CallToolRequest, in wikiAskIn) (*mcp.CallToolResult, wiki.AskResult, error) {
	root, err := resolveWikiRepo(strVal(in.ProjectPath))
	if err != nil {
		return nil, wiki.AskResult{}, err
	}
	res, err := wiki.Ask(ctx, exec.OSRunner{}, root, strVal(in.OutDir), in.Question, nil)
	return nil, res, err
}

func registerWikiResources(s *mcp.Server) {
	s.AddResource(&mcp.Resource{
		URI:         "fabrik://wiki/index",
		Name:        "Fabrik Wiki llms.txt",
		Description: "Machine-readable wiki index (llms.txt) for the active repository",
		MIMEType:    "text/markdown",
	}, func(ctx context.Context, req *mcp.ReadResourceRequest) (*mcp.ReadResourceResult, error) {
		root, err := resolveWikiRepo("")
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
		root, err := resolveWikiRepo("")
		if err != nil {
			return nil, err
		}
		m, err := wiki.ListManifest(ctx, exec.OSRunner{}, root, "")
		if err != nil {
			return nil, err
		}
		raw, _ := json.MarshalIndent(m, "", "  ")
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
		root, err := resolveWikiRepo("")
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

var _ = graph.ReadOpts{}
