package graph

import (
	"encoding/json"
	"fmt"
	"io"
)

// Print helpers for the v3 read tools (spec 4 + appendix A): compact
// human lines (one line per node/edge) plus one shared JSON shape per
// tool. Every Print*JSON below routes through EncodeJSON — the same
// single encode path the MCP parity test uses — so CLI --json output
// and MCP tool output agree byte-for-byte (spec 4.10).
// Deleted old query/path/explain/explore/overview/context printers
// carry no compat shims per spec.

// writeLine writes one human line; CLI human output is best-effort.
func writeLine(out io.Writer, s string) {
	_, _ = fmt.Fprintln(out, s) //nolint:errcheck
}

// writef writes one formatted human line; CLI human output is best-effort.
func writef(out io.Writer, format string, args ...any) {
	_, _ = fmt.Fprintf(out, format, args...) //nolint:errcheck
}

func printHeader(out io.Writer, stale bool) {
	if stale {
		writeLine(out, "stale: run fabrik graph build")
	}
}

func PrintBuild(out io.Writer, r BuildResult) {
	writef(out, "parsed %d of %d files, skipped %d\n", r.Parsed, r.Files, r.Skipped)
	writef(out, "%d nodes, %d edges\n", r.Nodes, r.Edges)
}

func PrintBuildJSON(out io.Writer, r BuildResult) error {
	return EncodeJSON(out, r)
}

// PrintCheck prints stale file paths (one per line) for `graph build
// --check` human output; fresh repos print a single "fresh" line.
func PrintCheck(out io.Writer, stale []string) {
	if len(stale) == 0 {
		writeLine(out, "fresh")
		return
	}
	for _, p := range stale {
		writeLine(out, p)
	}
}

func PrintCheckJSON(out io.Writer, stale []string) error {
	if stale == nil {
		stale = []string{}
	}
	return EncodeJSON(out, map[string]any{"stale": stale, "stale_files": len(stale)})
}

// PrintRepair prints repair-fts counters for human output.
func PrintRepair(out io.Writer, r RepairResult) {
	writef(out, "symbols %d  fts %d  trigrams %d  repaired %v\n", r.Symbols, r.FTSRows, r.TrigramRows, r.Repaired)
}

func PrintRepairJSON(out io.Writer, r RepairResult) error {
	return EncodeJSON(out, r)
}

func PrintStatus(out io.Writer, r StatusResult) {
	if r.NeedsFresh {
		writef(out, "graph schema v%d — run: fabrik graph build --fresh\n", r.SchemaVersion)
		return
	}
	if !r.Indexed {
		writeLine(out, "not indexed")
		return
	}
	writef(out, "schema v%d  files %d  symbols %d  edges %d  stale %d  fts %v\n",
		r.SchemaVersion, r.Files, r.Symbols, r.Edges, r.StaleFiles, r.FTSOk)
	writef(out, "communities %d  processes %d\n", r.Communities, r.Processes)
	if r.LastBuildAt != "" {
		writef(out, "last %s\n", r.LastBuildAt)
	}
}

func PrintStatusJSON(out io.Writer, r StatusResult) error {
	return EncodeJSON(out, r)
}

func PrintSmart(out io.Writer, r SmartResult) {
	printHeader(out, r.Extra.StaleWarn)
	for _, g := range r.Extra.Groups {
		proc, comm := "-", "-"
		if g.Process != nil {
			proc = g.Process.Kind + ":" + g.Process.Label
		}
		if g.Community.Label != "" {
			comm = g.Community.Label
		}
		writef(out, "## %s / %s\n", proc, comm)
		for _, n := range g.Nodes {
			writef(out, "%s  %s:%d  %s\n", n.ID, n.Path, n.Line, n.Why)
		}
	}
}

func PrintSmartJSON(out io.Writer, r SmartResult) error {
	return EncodeJSON(out, r)
}

func PrintC360(out io.Writer, r C360Result) {
	printHeader(out, r.Extra.StaleWarn)
	writef(out, "%s  %s  %s:%d\n", r.Symbol.ID, r.Symbol.Kind, r.Symbol.Path, r.Symbol.Line)
	writef(out, "file %d  callers %d  callees %d  processes %d  routes %d\n",
		len(r.Extra.File), len(r.Extra.Callers), len(r.Extra.Callees),
		len(r.Extra.Processes), len(r.Extra.Routes))
}

func PrintC360JSON(out io.Writer, r C360Result) error {
	return EncodeJSON(out, r)
}

func PrintImpact(out io.Writer, r ImpactResult) {
	printHeader(out, r.Extra.StaleWarn)
	writef(out, "total %d\n", r.Total)
	for _, d := range r.Extra.Depths {
		writef(out, "depth %d (%d)\n", d.Depth, d.Count)
		for _, n := range d.Nodes {
			amb := ""
			if n.Amb == 1 {
				amb = " amb"
			}
			writef(out, "  %s  %s:%d%s\n", n.ID, n.Path, n.Line, amb)
		}
	}
	if len(r.Extra.ViaHub) > 0 {
		writef(out, "via_hub %d\n", len(r.Extra.ViaHub))
	}
}

func PrintImpactJSON(out io.Writer, r ImpactResult) error {
	return EncodeJSON(out, r)
}

func PrintTrace(out io.Writer, r TraceResult) {
	printHeader(out, r.Extra.StaleWarn)
	if !r.Extra.Found {
		writeLine(out, "no path")
		if r.Extra.Nearest != nil {
			writef(out, "nearest %s distance %d\n", r.Extra.Nearest.Node.ID, r.Extra.Nearest.Distance)
		}
		return
	}
	for i, s := range r.Extra.Chain {
		if i > 0 && s.Via != nil {
			writef(out, "  %s (%s)\n", s.Via.Kind, s.Via.Conf)
		}
		writeLine(out, s.Node.ID)
	}
	if len(r.Extra.Alt) > 0 {
		writeLine(out, "alt:")
		for _, s := range r.Extra.Alt {
			writef(out, "  %s\n", s.Node.ID)
		}
	}
}

func PrintTraceJSON(out io.Writer, r TraceResult) error {
	return EncodeJSON(out, r)
}

func PrintDetect(out io.Writer, r DetectChangesResult) {
	printHeader(out, r.Extra.StaleWarn)
	for _, f := range r.Extra.Files {
		writeLine(out, f)
	}
	for _, s := range r.Extra.Symbols {
		writef(out, "%s  %s:%d\n", s.ID, s.Path, s.Line)
	}
}

func PrintDetectJSON(out io.Writer, r DetectChangesResult) error {
	return EncodeJSON(out, r)
}

func PrintRename(out io.Writer, r RenameResult) {
	printHeader(out, r.Extra.StaleWarn)
	if r.Extra.Refused != "" {
		writef(out, "refused:%s files_touched %d\n", r.Extra.Refused, r.Extra.FilesTouched)
		return
	}
	writef(out, "files_touched %d\n", r.Extra.FilesTouched)
	for _, o := range r.Extra.Occurrences {
		amb := ""
		if o.Amb == 1 {
			amb = " amb"
		}
		writef(out, "%s:%d %s%s\n", o.Path, o.Line, o.Conf, amb)
	}
}

func PrintRenameJSON(out io.Writer, r RenameResult) error {
	return EncodeJSON(out, r)
}

func PrintRouteMap(out io.Writer, r RouteMapResult) {
	printHeader(out, r.Extra.StaleWarn)
	if r.Extra.Hint != "" {
		writeLine(out, r.Extra.Hint)
	}
	for _, rt := range r.Extra.Routes {
		writef(out, "%s %s -> %s (%s)\n", rt.Method, rt.Pattern, rt.Handler, rt.Framework)
	}
}

func PrintRouteMapJSON(out io.Writer, r RouteMapResult) error {
	return EncodeJSON(out, r)
}

func PrintCypher(out io.Writer, r CypherResult) {
	printHeader(out, r.Extra.StaleWarn)
	writef(out, "rows %d limit %d\n", len(r.Extra.Rows), r.Extra.Limit)
	for _, row := range r.Extra.Rows {
		b, marshalErr := json.Marshal(row)
		if marshalErr != nil {
			continue
		}
		writeLine(out, string(b))
	}
}

func PrintCypherJSON(out io.Writer, r CypherResult) error {
	return EncodeJSON(out, r)
}

func PrintGods(out io.Writer, r GodsResult) {
	printHeader(out, r.Extra.StaleWarn)
	for _, g := range r.Extra.Gods {
		writef(out, "%s  pr %.3f  in %d  out %d  %s\n", g.ID, g.PR, g.In, g.Out, g.Reason)
	}
}

func PrintSnapshotJSON(out io.Writer, r SnapshotResult) error {
	return json.NewEncoder(out).Encode(r)
}

func PrintGodsJSON(out io.Writer, r GodsResult) error {
	return EncodeJSON(out, r)
}
