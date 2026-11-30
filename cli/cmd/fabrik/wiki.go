package main

import (
	"encoding/json"
	"fmt"
	"os/exec"
	"runtime"
	"strings"

	"github.com/spf13/cobra"
	"github.com/ur-wesley/fabrik/cli/canvasapi"
	"github.com/ur-wesley/fabrik/cli/internal/check"
	"github.com/ur-wesley/fabrik/cli/internal/wiki"
)

func newWikiCmd() *cobra.Command {
	root := &cobra.Command{
		Use:   "wiki",
		Short: "Auto-generated code wiki for humans & machines (GitBook site + llms.txt + fuzzy FTS)",
		Long: `Generate, check freshness, search, ask, export, and serve a Fabrik Wiki: a code wiki
of detailed, user-facing and architectural pages from .fabrik/graph.db, git provenance, and optional ACP AI synthesis.`,
	}
	root.AddCommand(
		newWikiBuildCmd(),
		newWikiStatusCmd(),
		newWikiListCmd(),
		newWikiShowCmd(),
		newWikiSearchCmd(),
		newWikiAskCmd(),
		newWikiSiteCmd(),
		newWikiServeCmd(),
	)
	return root
}

func newWikiBuildCmd() *cobra.Command {
	var mode, outDir, provider, model string
	var fresh, replan, siteFlag, rootLLMs, asJSON bool
	var concurrency int

	cmd := &cobra.Command{
		Use:   "build",
		Short: "Generate or incrementally update wiki pages, llms.txt, wiki.db, and static site",
		Long: `Generate or update the wiki pages, llms.txt, wiki.db, and static site.

By default, an update build changes only what the code changes affected. It keeps the
outline, rewrites only the pages whose cited sources changed (editing them in place),
shifts citation line numbers without AI where it can, and keeps the previous page when
an update fails. Pages you edited by hand are used as the base for the update.

  --replan  plan a new outline first, then update pages incrementally
  --fresh   rebuild every page from scratch, ignoring the incremental cache`,
		RunE: func(cmd *cobra.Command, args []string) error {
			opts := wiki.BuildOpts{
				RepoPath:    repoStartDir(),
				OutDir:      outDir,
				Mode:        mode,
				Fresh:       fresh,
				Replan:      replan,
				Site:        siteFlag,
				SiteSet:     cmd.Flags().Changed("site"),
				RootLLMsTxt: rootLLMs,
				Provider:    provider,
				Model:       model,
				Concurrency: concurrency,
			}
			res, err := canvasapi.WikiBuild(cmd.Context(), opts)
			if err != nil {
				return err
			}
			if asJSON {
				return printWikiJSON(cmd, res)
			}
			out := cmd.OutOrStdout()
			fmt.Fprintf(out, "wiki built (%s / %s): %d pages (%d written, %d skipped), %d capabilities, %d search chunks (%dms)\n",
				res.ModeUsed, res.Generator, res.PagesTotal, res.PagesWritten, res.PagesSkipped, res.Capabilities, res.IndexedChunks, res.ElapsedMs)
			fmt.Fprintf(out, "  version: %s | git: %s@%s | generated: %s\n",
				res.Provenance.Version, res.Provenance.GitBranch, res.Provenance.GitShortCommit, res.Provenance.GeneratedAt)
			fmt.Fprintf(out, "  output: %s\n", res.OutDir)
			if res.SiteDir != "" {
				fmt.Fprintf(out, "  site:   %s\n", res.SiteDir)
			}
			for _, w := range res.Warnings {
				fmt.Fprintf(out, "  warn: %s\n", w)
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&mode, "mode", "", "generation mode: auto|deterministic|ai (default from config or auto)")
	cmd.Flags().BoolVar(&fresh, "fresh", false, "regenerate all pages ignoring incremental cache")
	cmd.Flags().BoolVar(&replan, "replan", false, "plan a new outline, then update pages incrementally")
	cmd.Flags().BoolVar(&siteFlag, "site", true, "export GitBook-style static HTML site")
	cmd.Flags().BoolVar(&rootLLMs, "root-llms-txt", false, "also write llms.txt at repository root")
	cmd.Flags().StringVar(&outDir, "out", "", "wiki output directory (default .fabrik/wiki)")
	cmd.Flags().StringVar(&provider, "provider", "", "ACP provider for AI mode (opencode|cursor|antigravity|claude)")
	cmd.Flags().StringVar(&model, "model", "", "ACP model override for AI mode")
	cmd.Flags().IntVar(&concurrency, "concurrency", 3, "parallel page synthesis workers")
	cmd.Flags().BoolVar(&asJSON, "json", false, "machine-readable output")
	return cmd
}

func newWikiStatusCmd() *cobra.Command {
	var outDir string
	var asJSON bool
	cmd := &cobra.Command{
		Use:   "status",
		Short: "Report wiki freshness (exits 2 when missing or stale)",
		RunE: func(cmd *cobra.Command, args []string) error {
			st, err := canvasapi.WikiStatus(repoStartDir(), outDir)
			if err != nil {
				return err
			}
			if asJSON {
				if err := printWikiJSON(cmd, st); err != nil {
					return err
				}
			} else {
				out := cmd.OutOrStdout()
				if !st.Exists {
					fmt.Fprintf(out, "wiki: not built (%s)\n", st.OutDir)
				} else {
					state := "current"
					if st.Stale {
						state = fmt.Sprintf("stale (%d pages, %d files)", st.StalePages, len(st.StaleFiles))
					}
					fmt.Fprintf(out, "wiki: %s | pages %d | version %s | git %s@%s | generated %s\n",
						state, st.PagesTotal, st.Generated.Version, st.Generated.GitBranch, st.Generated.GitShortCommit, st.Generated.GeneratedAt)
				}
			}
			if st.Stale {
				return &check.ExitError{Code: 2, Msg: "fabrik: wiki is missing or stale (run fabrik wiki build)"}
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&outDir, "out", "", "wiki directory override")
	cmd.Flags().BoolVar(&asJSON, "json", false, "machine-readable output")
	return cmd
}

func newWikiListCmd() *cobra.Command {
	var outDir string
	var asJSON bool
	cmd := &cobra.Command{
		Use:   "list",
		Short: "List generated wiki pages and discovered capabilities",
		RunE: func(cmd *cobra.Command, args []string) error {
			m, err := canvasapi.WikiList(repoStartDir(), outDir)
			if err != nil {
				return err
			}
			if asJSON {
				return printWikiJSON(cmd, m)
			}
			out := cmd.OutOrStdout()
			fmt.Fprintf(out, "%s (%s | %s@%s | %s)\n", m.RepoName, m.Provenance.Version, m.Provenance.GitBranch, m.Provenance.GitShortCommit, m.Provenance.GeneratedAt)
			for _, p := range m.Pages {
				flag := ""
				if p.Stale {
					flag = " [STALE]"
				}
				fmt.Fprintf(out, "  %-28s %-12s ~%d tok%s — %s\n", p.Slug, p.Kind, p.TokensEst, flag, p.Title)
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&outDir, "out", "", "wiki directory override")
	cmd.Flags().BoolVar(&asJSON, "json", false, "machine-readable output")
	return cmd
}

func newWikiShowCmd() *cobra.Command {
	var outDir string
	var asJSON bool
	cmd := &cobra.Command{
		Use:   "show <slug|llms|llms-full>",
		Short: "Print a wiki page or llms.txt to stdout",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			page, err := canvasapi.WikiRead(repoStartDir(), outDir, args[0])
			if err != nil {
				return err
			}
			if asJSON {
				return printWikiJSON(cmd, page)
			}
			if page.Stale {
				fmt.Fprintf(cmd.ErrOrStderr(), "warning: wiki page %q is stale (%s)\n", page.Slug, strings.Join(page.StaleReasons, ", "))
			}
			_, err = fmt.Fprint(cmd.OutOrStdout(), page.Markdown)
			return err
		},
	}
	cmd.Flags().StringVar(&outDir, "out", "", "wiki directory override")
	cmd.Flags().BoolVar(&asJSON, "json", false, "machine-readable output")
	return cmd
}

func newWikiSearchCmd() *cobra.Command {
	var outDir string
	var limit int
	var asJSON bool
	cmd := &cobra.Command{
		Use:   "search <query>",
		Short: "Fuzzy full-text search across wiki pages, headings, and capabilities",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			res, err := canvasapi.WikiSearch(repoStartDir(), outDir, args[0], limit)
			if err != nil {
				return err
			}
			if asJSON {
				return printWikiJSON(cmd, res)
			}
			out := cmd.OutOrStdout()
			if len(res.Hits) == 0 {
				fmt.Fprintln(out, "no wiki matches")
				return nil
			}
			for _, h := range res.Hits {
				anchor := ""
				if h.Anchor != "" {
					anchor = "#" + h.Anchor
				}
				fmt.Fprintf(out, "[%s] %s > %s (%s%s)\n  %s\n", h.MatchKind, h.Title, h.Heading, h.Slug, anchor, h.Snippet)
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&outDir, "out", "", "wiki directory override")
	cmd.Flags().IntVar(&limit, "limit", 15, "max hits")
	cmd.Flags().BoolVar(&asJSON, "json", false, "machine-readable output")
	return cmd
}

func newWikiAskCmd() *cobra.Command {
	var outDir, provider, model string
	var asJSON bool
	cmd := &cobra.Command{
		Use:   "ask <question>",
		Short: "Ask a question grounded in the wiki and code graph",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			res, err := canvasapi.WikiAsk(cmd.Context(), repoStartDir(), outDir, args[0], provider, model)
			if err != nil {
				return err
			}
			if asJSON {
				return printWikiJSON(cmd, res)
			}
			_, err = fmt.Fprintln(cmd.OutOrStdout(), res.Answer)
			return err
		},
	}
	cmd.Flags().StringVar(&outDir, "out", "", "wiki directory override")
	cmd.Flags().StringVar(&provider, "provider", "", "ACP provider override")
	cmd.Flags().StringVar(&model, "model", "", "ACP model override")
	cmd.Flags().BoolVar(&asJSON, "json", false, "machine-readable output")
	return cmd
}

func newWikiSiteCmd() *cobra.Command {
	var outDir, siteOut string
	var asJSON bool
	cmd := &cobra.Command{
		Use:   "site",
		Short: "Export the standalone GitBook-style static HTML site + fuzzy search index",
		RunE: func(cmd *cobra.Command, args []string) error {
			dir, err := canvasapi.WikiExportSite(repoStartDir(), outDir, siteOut)
			if err != nil {
				return err
			}
			if asJSON {
				return printWikiJSON(cmd, map[string]string{"site_dir": dir})
			}
			_, err = fmt.Fprintf(cmd.OutOrStdout(), "exported static wiki site to %s\n", dir)
			return err
		},
	}
	cmd.Flags().StringVar(&outDir, "out", "", "wiki directory override")
	cmd.Flags().StringVar(&siteOut, "site-out", "", "destination directory for exported static site")
	cmd.Flags().BoolVar(&asJSON, "json", false, "machine-readable output")
	return cmd
}

func newWikiServeCmd() *cobra.Command {
	var outDir, provider, model string
	var port int
	var openBrowser bool
	cmd := &cobra.Command{
		Use:   "serve",
		Short: "Serve the interactive GitBook-style wiki over HTTP with live fuzzy search & Ask API",
		RunE: func(cmd *cobra.Command, args []string) error {
			addr := fmt.Sprintf("127.0.0.1:%d", port)
			return canvasapi.WikiServeSite(cmd.Context(), repoStartDir(), outDir, addr, provider, model, func(url string) {
				fmt.Fprintf(cmd.OutOrStdout(), "Fabrik Wiki serving at %s (Ctrl+C to stop)\n", url)
				if openBrowser {
					openLocalBrowser(url)
				}
			})
		},
	}
	cmd.Flags().StringVar(&outDir, "out", "", "wiki directory override")
	cmd.Flags().IntVar(&port, "port", 4321, "HTTP listen port (0 = random free port)")
	cmd.Flags().BoolVar(&openBrowser, "open", false, "open browser automatically")
	cmd.Flags().StringVar(&provider, "provider", "", "ACP provider for /api/ask")
	cmd.Flags().StringVar(&model, "model", "", "ACP model for /api/ask")
	return cmd
}

func openLocalBrowser(rawURL string) {
	switch runtime.GOOS {
	case "windows":
		_ = exec.Command("rundll32", "url.dll,FileProtocolHandler", rawURL).Start()
	case "darwin":
		_ = exec.Command("open", rawURL).Start()
	default:
		_ = exec.Command("xdg-open", rawURL).Start()
	}
}

func printWikiJSON(cmd *cobra.Command, v any) error {
	enc := json.NewEncoder(cmd.OutOrStdout())
	enc.SetIndent("", "  ")
	return enc.Encode(v)
}
