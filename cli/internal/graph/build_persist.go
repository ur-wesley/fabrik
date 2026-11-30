package graph

import (
	"context"
	"database/sql"
	"fmt"
	"path/filepath"
	"sort"
	"strings"
)

// persistFile writes nodes + imports for one file (calls/struct deferred to
// the repo-wide pass so resolution sees every file). Also captures the
// per-file import binds into file_imports so incremental rebuilds can
// rebuild the import map from the DB without re-parsing (spec section 5).
func (d *DB) persistFile(ctx context.Context, rel, lang string, _ []byte, fe fileExtract, impMap importMap) error {
	tx, err := d.sql.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer rollbackTx(tx)
	if err := d.purgePath(ctx, tx, rel); err != nil {
		return err
	}
	fid := fileID(rel)
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO nodes (id, kind, name, path, lang, line, endline) VALUES (?, 'file', ?, ?, ?, 1, 0)`,
		fid, filepath.Base(rel), rel, lang); err != nil {
		return err
	}
	if err := persistFileSymbols(ctx, tx, rel, lang, fid, fe.Symbols); err != nil {
		return err
	}
	if err := d.persistFileImportBinds(ctx, tx, rel, fid, fe, impMap); err != nil {
		return err
	}
	return tx.Commit()
}

func persistFileSymbols(ctx context.Context, tx *sql.Tx, rel, lang, fid string, symbols []extractedSymbol) error {
	seenQ := map[string]bool{}
	for _, s := range symbols {
		q := s.Name
		if seenQ[q] {
			q = s.Name + "_" + fmt.Sprint(s.Line)
			for seenQ[q] {
				q = q + "_" + fmt.Sprint(s.Line)
			}
		}
		seenQ[q] = true
		sid := symID(rel, q)
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO nodes (id, kind, name, path, lang, line, endline, signature, doc, ret, qname)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			sid, symbolKind(s.Kind), s.Short, rel, lang, s.Line, s.EndLine,
			s.Signature, s.Doc, s.ReturnType, s.Name); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO edges (src, dst, kind, confidence, weight, candidates, line)
			VALUES (?, ?, 'contains', 'extracted', 1.0, 1, 0)`,
			fid, sid); err != nil {
			return err
		}
	}
	return nil
}

func (d *DB) persistFileImportBinds(
	ctx context.Context, tx *sql.Tx, rel, fid string, fe fileExtract, impMap importMap,
) error {
	bindStmt, err := tx.PrepareContext(ctx, `
		INSERT OR IGNORE INTO file_imports (path, alias, orig, target, kind) VALUES (?, ?, ?, ?, ?)`)
	if err != nil {
		return err
	}
	defer closeStmt(bindStmt)
	for _, rx := range fe.ReExports {
		if target := resolveTSPath(impMap.repo, rel, rx, impMap); target != "" {
			if _, err := bindStmt.ExecContext(ctx, rel, "", rx, target, "reexport"); err != nil {
				return err
			}
		}
	}
	seenImp := map[string]bool{}
	for _, imp := range fe.Imports {
		if seenImp[imp.Raw] {
			continue
		}
		seenImp[imp.Raw] = true
		dst, conf, bindKind := "ext:"+imp.Path, "inferred", "external"
		if target := resolveFileImport(d.Repo, rel, imp, impMap, fe.Package); target != "" {
			dst, conf, bindKind = fileID(target), "extracted", "file"
		} else if imp.Kind == "blank" || imp.Kind == "sideeffect" || imp.Kind == "dot" {
			conf, bindKind = "extracted", "external"
		}
		if _, err := tx.ExecContext(ctx, `
			INSERT OR IGNORE INTO edges (src, dst, kind, confidence, weight, candidates, line)
			VALUES (?, ?, 'imports', ?, ?, 1, 0)`,
			fid, dst, conf, edgeWeight(conf)); err != nil {
			return err
		}
		key := imp.Alias
		if key == "" {
			key = imp.Path
		}
		if _, err := bindStmt.ExecContext(ctx, rel, key, imp.Orig, dst, bindKind); err != nil {
			return err
		}
	}
	return nil
}

// symbolKind maps extractor kinds to node kinds (spec 1.2 set; unknown ->
// func).
func symbolKind(k string) string {
	switch k {
	case "func", "method", "class", "struct", "enum", "interface",
		"trait", "type", "const", "var", "field", "route", "command", "test", "fixture":
		return k
	case "symbol":
		return "func"
	}
	return "func"
}

// persistCalls resolves + writes calls/member-field refs repo-wide.
func (d *DB) persistCalls(
	ctx context.Context, files []string, extracts map[string]fileExtract,
	idx *resolveIndex, impMap importMap, stats map[string]*LangStats,
	scope map[string]bool,
) (unresolved, ambiguous int, err error) {
	if clearErr := d.clearCallRefEdges(ctx, scope); clearErr != nil {
		return 0, 0, clearErr
	}
	tx, err := d.sql.BeginTx(ctx, nil)
	if err != nil {
		return 0, 0, err
	}
	defer rollbackTx(tx)
	callStmt, candStmt, refStmt, err := prepareCallRefStmts(ctx, tx)
	if err != nil {
		return 0, 0, err
	}
	defer closeStmt(callStmt)
	defer closeStmt(candStmt)
	defer closeStmt(refStmt)

	for _, rel := range files {
		fe, ok := extracts[rel]
		if !ok {
			continue
		}
		stat := stats[langForPath(rel)]
		u, a, err := persistFileCalls(ctx, rel, fe, idx, impMap, stat, callStmt, candStmt)
		if err != nil {
			return 0, 0, err
		}
		unresolved += u
		ambiguous += a
		if err := persistFileRefs(ctx, rel, fe, extracts, idx, stat, refStmt); err != nil {
			return 0, 0, err
		}
	}
	if err := tx.Commit(); err != nil {
		return 0, 0, err
	}
	return unresolved, ambiguous, nil
}

func (d *DB) clearCallRefEdges(ctx context.Context, scope map[string]bool) error {
	for _, kind := range []string{"calls", "references"} {
		if scope == nil {
			if _, err := d.sql.ExecContext(ctx, `DELETE FROM edge_candidates WHERE kind = ?`, kind); err != nil {
				return err
			}
			if _, err := d.sql.ExecContext(ctx, `DELETE FROM edges WHERE kind = ?`, kind); err != nil {
				return err
			}
			continue
		}
		if err := d.deleteScopedEdges(ctx, scope, kind); err != nil {
			return err
		}
	}
	return nil
}

func prepareCallRefStmts(ctx context.Context, tx *sql.Tx) (callStmt, candStmt, refStmt *sql.Stmt, err error) {
	callStmt, err = tx.PrepareContext(ctx, `
		INSERT OR IGNORE INTO edges (src, dst, kind, confidence, weight, candidates, line)
		VALUES (?, ?, 'calls', ?, ?, ?, ?)`)
	if err != nil {
		return nil, nil, nil, err
	}
	candStmt, err = tx.PrepareContext(ctx, `
		INSERT OR IGNORE INTO edge_candidates (src, dst, kind, candidate_id, score)
		VALUES (?, ?, ?, ?, ?)`)
	if err != nil {
		closeStmt(callStmt)
		return nil, nil, nil, err
	}
	refStmt, err = tx.PrepareContext(ctx, `
		INSERT OR IGNORE INTO edges (src, dst, kind, confidence, weight, candidates, line)
		VALUES (?, ?, 'references', ?, ?, ?, ?)`)
	if err != nil {
		closeStmt(callStmt)
		closeStmt(candStmt)
		return nil, nil, nil, err
	}
	return callStmt, candStmt, refStmt, nil
}

func persistFileCalls(
	ctx context.Context, rel string, fe fileExtract, idx *resolveIndex,
	impMap importMap, stat *LangStats, callStmt, candStmt *sql.Stmt,
) (unresolved, ambiguous int, err error) {
	calls := append([]extractedCall{}, fe.Calls...)
	sort.Slice(calls, func(i, j int) bool {
		if calls[i].Line != calls[j].Line {
			return calls[i].Line < calls[j].Line
		}
		return calls[i].Qualified < calls[j].Qualified
	})
	for _, c := range calls {
		callerQ := enclosingSym(fe.Symbols, c.Line)
		src := fileID(rel)
		if callerQ != "" {
			src = symID(rel, callerQ)
		}
		out := resolveCall(rel, c, fe, idx, impMap)
		if out.dst == "" {
			unresolved++
			if stat != nil {
				stat.UnresolvedCalls++
			}
			continue
		}
		n := len(out.candidates)
		if out.confidence == "ambiguous" {
			ambiguous++
			if stat != nil {
				stat.AmbiguousEdges++
			}
		}
		if _, err := callStmt.ExecContext(
			ctx, src, out.dst, out.confidence, edgeWeight(out.confidence), n, c.Line,
		); err != nil {
			return 0, 0, err
		}
		if stat != nil {
			stat.Edges++
		}
		if out.confidence == "ambiguous" {
			for i, cand := range out.candidates {
				if _, err := candStmt.ExecContext(
					ctx, src, out.dst, "calls", cand, float64(len(out.candidates)-i),
				); err != nil {
					return 0, 0, err
				}
			}
		}
	}
	return unresolved, ambiguous, nil
}

func persistFileRefs(
	ctx context.Context, rel string, fe fileExtract, extracts map[string]fileExtract,
	idx *resolveIndex, stat *LangStats, refStmt *sql.Stmt,
) error {
	refs := append([]extractedRef{}, fe.Refs...)
	sort.Slice(refs, func(i, j int) bool {
		if refs[i].Line != refs[j].Line {
			return refs[i].Line < refs[j].Line
		}
		if refs[i].From != refs[j].From {
			return refs[i].From < refs[j].From
		}
		return refs[i].To < refs[j].To
	})
	for _, r := range refs {
		dst := resolveRefTarget(extracts, idx, rel, r)
		if dst == "" {
			continue
		}
		src := symID(rel, r.From)
		conf := "inferred"
		if dst == symID(rel, r.To) {
			conf = "extracted"
		}
		if _, err := refStmt.ExecContext(ctx, src, dst, conf, edgeWeight(conf), 1, r.Line); err != nil {
			return err
		}
		if stat != nil {
			stat.Edges++
		}
	}
	return nil
}

func resolveRefTarget(_ map[string]fileExtract, idx *resolveIndex, rel string, r extractedRef) string {
	if ids := idx.byQualified[r.To]; len(ids) == 1 {
		return ids[0]
	}
	if ids := idx.byFileShort[rel+":"+lastSegRef(r.To)]; len(ids) >= 1 {
		return ids[0]
	}
	if ids := idx.byQualified[rel+"::"+r.To]; len(ids) == 1 {
		return ids[0]
	}
	if ids := idx.byShort[lastSegRef(r.To)]; len(ids) >= 1 {
		return ids[0]
	}
	return ""
}

func lastSegRef(s string) string {
	if i := strings.LastIndex(s, "."); i >= 0 {
		return s[i+1:]
	}
	return s
}
