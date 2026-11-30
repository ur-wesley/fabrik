// Legacy import leg of `fabrik migrate`: Beads + Graphify + Engram into the
// Fabrik-native stack, WITHOUT deleting anything.
//
// Mapping:
//
//	beads (.beads/issues.jsonl, else `bd list --all --json`) -> .fabrik/issues.db
//	  issues (id -> deterministic f- id, title/body/status/priority/kind,
//	  design folded into body) plus dependency edges (blocks vs relates) and
//	  notes (comments, notes string, close reason -> issue_notes).
//	  Idempotent via stable ids; reruns skip existing rows.
//	graphify-out/graph.json                             -> .fabrik/graph.db
//	Engram observations (~/.engram/engram.db, FABRIK_ENGRAM_DB override)
//	  project-scoped to the repo                        -> ~/.fabrik/memory.db
//	                                                     (FABRIK_MEMORY_DIR override)
//	  observations (deleted rows skipped, unknown kinds -> discovery,
//	  session_summary -> handoff, FTS mirrored) plus sessions rows with
//	  markdown summaries parsed into goal/discoveries/accomplished/next/files.
//
// Deletes are explicitly out of scope: no code path here removes .beads/,
// graphify-out/, or Engram data, even when --prune is set (--prune only
// drives the pre-existing generated-dump pruning in migrater.go).
package migrater

import (
	"context"
	"fmt"
	"io"
	"path/filepath"
)

// ImportItem is one detected legacy source with its native target.
type ImportItem struct {
	Source  string // beads | graphify | engram
	From    string // human-readable source location
	To      string // human-readable target location
	Summary string // e.g. "12 beads issues", "34 nodes, 41 edges"
	Count   int    // total rows the source holds (imported + already present)
}

// ImportPlan is the result of detection. Payloads (unexported) are reused by
// runImport so detection happens once per Migrate call.
type ImportPlan struct {
	beadsFrom  string
	graphFrom  string
	engramSrc  string
	engramTo   string
	graph      graphPayload
	Items      []ImportItem
	Notices    []string
	beads      []beadsIssue
	beadsDeps  int
	beadsNotes int
	engramObs  int
	engramSess int
}

// PlanImport detects legacy Beads/Graphify/Engram state under repo without
// touching anything on disk (the Engram source opens read-only). Corrupt but
// present sources are errors; missing sources are simply absent.
func PlanImport(repo string, d Deps) (ImportPlan, error) {
	d.defaults()
	abs, err := filepath.Abs(repo)
	if err != nil {
		return ImportPlan{}, err
	}
	ctx := context.Background()
	var plan ImportPlan

	if err := planBeads(ctx, abs, &d, &plan); err != nil {
		return ImportPlan{}, err
	}
	if err := planGraphify(abs, &plan); err != nil {
		return ImportPlan{}, err
	}
	if err := planEngram(abs, &plan); err != nil {
		return ImportPlan{}, err
	}
	return plan, nil
}

func planBeads(ctx context.Context, abs string, d *Deps, plan *ImportPlan) error {
	beads, from, notice, err := detectBeads(ctx, abs, d)
	if err != nil {
		return err
	}
	if notice != "" {
		plan.Notices = append(plan.Notices, notice)
	}
	if len(beads) == 0 {
		return nil
	}
	plan.beads = beads
	plan.beadsFrom = from
	for _, b := range beads {
		plan.beadsDeps += len(b.Deps)
		plan.beadsNotes += len(b.Notes)
	}
	plan.Items = append(plan.Items, ImportItem{
		Source:  "beads",
		From:    from,
		To:      ".fabrik/issues.db",
		Summary: fmt.Sprintf("%d beads issues", len(beads)),
		Count:   len(beads),
	})
	return nil
}

func planGraphify(abs string, plan *ImportPlan) error {
	graph, gfrom, gnotice, err := detectGraphify(abs)
	if err != nil {
		return err
	}
	if gnotice != "" {
		plan.Notices = append(plan.Notices, gnotice)
	}
	if len(graph.nodes) == 0 && len(graph.edges) == 0 {
		return nil
	}
	plan.graph = graph
	plan.graphFrom = gfrom
	plan.Items = append(plan.Items, ImportItem{
		Source:  "graphify",
		From:    gfrom,
		To:      ".fabrik/graph.db",
		Summary: fmt.Sprintf("%d nodes, %d edges", len(graph.nodes), len(graph.edges)),
		Count:   len(graph.nodes) + len(graph.edges),
	})
	return nil
}

func planEngram(abs string, plan *ImportPlan) error {
	src, to, obs, sess, enotice, err := detectEngram(abs)
	if err != nil {
		return err
	}
	if enotice != "" {
		plan.Notices = append(plan.Notices, enotice)
	}
	if obs == 0 && sess == 0 {
		return nil
	}
	plan.engramSrc = src
	plan.engramTo = to
	plan.engramObs = obs
	plan.engramSess = sess
	summary := fmt.Sprintf("%d engram %s", obs, pluralize(obs, "observation", "observations"))
	if sess > 0 {
		summary += fmt.Sprintf(", %d %s", sess, pluralize(sess, "session", "sessions"))
	}
	plan.Items = append(plan.Items, ImportItem{
		Source:  "engram",
		From:    src,
		To:      to,
		Summary: summary,
		Count:   obs + sess,
	})
	return nil
}

func pluralize(n int, one, many string) string {
	if n == 1 {
		return one
	}
	return many
}

// runImport executes a plan produced by PlanImport and reports per-source
// results. It never deletes source data.
func runImport(
	ctx context.Context, abs string, _ Deps, plan ImportPlan, out io.Writer,
) ([]ImportItem, []string, error) {
	notices := append([]string{}, plan.Notices...)
	var done []ImportItem
	if len(plan.beads) > 0 {
		res, err := importBeads(ctx, abs, plan.beads)
		if err != nil {
			return done, notices, err
		}
		done = append(done, ImportItem{Source: "beads", From: plan.beadsFrom,
			To: ".fabrik/issues.db", Summary: fmt.Sprintf("%d beads issues", res.issues), Count: res.issues})
		importf(out, "imported %d beads issues to .fabrik/issues.db (%d already present)\n",
			res.issues, res.issuesPresent)
		if res.deps+res.notes > 0 || res.depsPresent+res.notesPresent > 0 {
			importf(out, "imported %d beads deps and %d beads notes to .fabrik/issues.db (%d already present)\n",
				res.deps, res.notes, res.depsPresent+res.notesPresent)
		}
		if res.skippedDeps > 0 {
			notices = append(notices, fmt.Sprintf(
				"beads: %d dependencies reference issues outside the import set — skipped", res.skippedDeps))
		}
	}
	if len(plan.graph.nodes) > 0 || len(plan.graph.edges) > 0 {
		nodes, edges, err := importGraphify(ctx, abs, plan.graph)
		if err != nil {
			return done, notices, err
		}
		done = append(done, ImportItem{Source: "graphify", From: plan.graphFrom,
			To: ".fabrik/graph.db", Summary: fmt.Sprintf("%d nodes, %d edges", nodes, edges),
			Count: nodes + edges})
		importf(out, "imported %d graphify nodes, %d edges to .fabrik/graph.db\n", nodes, edges)
	}
	if plan.engramSrc != "" {
		obsIns, obsPresent, sessIns, sessPresent, err := importEngram(ctx, plan.engramSrc, plan.engramTo, abs)
		if err != nil {
			return done, notices, err
		}
		summary := fmt.Sprintf("%d engram %s", obsIns, pluralize(obsIns, "observation", "observations"))
		if plan.engramSess > 0 {
			summary += fmt.Sprintf(", %d %s", sessIns, pluralize(sessIns, "session", "sessions"))
		}
		done = append(done, ImportItem{Source: "engram", From: plan.engramSrc,
			To: plan.engramTo, Summary: summary, Count: obsIns + sessIns})
		importf(out, "imported %d engram %s to %s (%d already present)\n",
			obsIns, pluralize(obsIns, "observation", "observations"), plan.engramTo, obsPresent)
		if plan.engramSess > 0 {
			importf(out, "imported %d engram %s to %s (%d already present)\n",
				sessIns, pluralize(sessIns, "session", "sessions"), plan.engramTo, sessPresent)
		}
	}
	for _, n := range notices {
		importln(out, n)
	}
	return done, notices, nil
}

//nolint:errcheck // best-effort CLI progress output; write failures have no handler.
func importf(out io.Writer, format string, args ...any) {
	fmt.Fprintf(out, format, args...)
}

//nolint:errcheck // best-effort CLI progress output; write failures have no handler.
func importln(out io.Writer, args ...any) {
	fmt.Fprintln(out, args...)
}
