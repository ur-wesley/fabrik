package graph

import (
	"context"
	"database/sql"
	"fmt"
	"path/filepath"
	"sort"
	"strings"
)

// persistChunkSize bounds per-transaction file batches: large enough to
// amortize commit/fsync cost, small enough to keep the write transaction's
// WAL footprint and lock hold time bounded.
const persistChunkSize = 256

// filePersistPlan is one parsed file ready to be written into the store.
//
//nolint:govet // fieldalignment: fileExtract owns the parse payload.
type filePersistPlan struct {
	fe                   fileExtract
	rel, lang, hash, pkg string
	mtime, size          int64
	dirty                int
}

// fileStmts is the prepared statement set reused across one chunk
// transaction so a batch of files costs one parse/plan per statement.
type fileStmts struct {
	delCand, delEdges, delTrigrams, delImports, delNodes *sql.Stmt
	fileNode, symNode, contains                          *sql.Stmt
	upsertFile, bind, importEdge                         *sql.Stmt
}

func prepareFileStmts(ctx context.Context, tx *sql.Tx) (*fileStmts, error) {
	s := &fileStmts{}
	var err error
	prepare := func(dst **sql.Stmt, query string) bool {
		*dst, err = tx.PrepareContext(ctx, query)
		return err == nil
	}
	if !prepare(&s.delCand, `DELETE FROM edge_candidates WHERE src IN (SELECT id FROM nodes WHERE path = ?)
		OR dst IN (SELECT id FROM nodes WHERE path = ?)`) {
		return nil, err
	}
	if !prepare(&s.delEdges, `DELETE FROM edges WHERE src IN (SELECT id FROM nodes WHERE path = ?)
		OR dst IN (SELECT id FROM nodes WHERE path = ?)`) {
		s.closeAll()
		return nil, err
	}
	if !prepare(&s.delTrigrams, `DELETE FROM trigrams WHERE symbol_id IN (SELECT id FROM nodes WHERE path = ?)`) {
		s.closeAll()
		return nil, err
	}
	if !prepare(&s.delImports, `DELETE FROM file_imports WHERE path = ?`) {
		s.closeAll()
		return nil, err
	}
	if !prepare(&s.delNodes, `DELETE FROM nodes WHERE path = ?`) {
		s.closeAll()
		return nil, err
	}
	if !prepare(&s.fileNode, `
		INSERT INTO nodes (id, kind, name, path, lang, line, endline) VALUES (?, 'file', ?, ?, ?, 1, 0)`) {
		s.closeAll()
		return nil, err
	}
	if !prepare(&s.symNode, `
		INSERT INTO nodes (id, kind, name, path, lang, line, endline, signature, doc, ret, qname)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`) {
		s.closeAll()
		return nil, err
	}
	if !prepare(&s.contains, `
		INSERT INTO edges (src, dst, kind, confidence, weight, candidates, line)
		VALUES (?, ?, 'contains', 'extracted', 1.0, 1, 0)`) {
		s.closeAll()
		return nil, err
	}
	if !prepare(&s.upsertFile, `
		INSERT INTO files (path, lang, mtime, size, hash, dirty, pkg) VALUES (?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(path) DO UPDATE SET lang=excluded.lang, mtime=excluded.mtime,
			size=excluded.size, hash=excluded.hash, dirty=excluded.dirty, pkg=excluded.pkg`) {
		s.closeAll()
		return nil, err
	}
	if !prepare(&s.bind, `
		INSERT OR IGNORE INTO file_imports (path, alias, orig, target, kind) VALUES (?, ?, ?, ?, ?)`) {
		s.closeAll()
		return nil, err
	}
	if !prepare(&s.importEdge, `
		INSERT OR IGNORE INTO edges (src, dst, kind, confidence, weight, candidates, line)
		VALUES (?, ?, 'imports', ?, ?, 1, 0)`) {
		s.closeAll()
		return nil, err
	}
	return s, nil
}

func (s *fileStmts) closeAll() {
	for _, st := range []*sql.Stmt{
		s.delCand, s.delEdges, s.delTrigrams, s.delImports, s.delNodes,
		s.fileNode, s.symNode, s.contains, s.upsertFile, s.bind, s.importEdge,
	} {
		if st != nil {
			closeStmt(st)
		}
	}
}

// persistFilePlans writes plans in chunked transactions. purge drops any
// existing rows for each file first (incremental path); a full rebuild has
// already truncated the tables and passes false.
func (d *DB) persistFilePlans(
	ctx context.Context, plans []filePersistPlan, impMap importMap, purge bool,
) error {
	return d.persistFilePlansMode(ctx, plans, impMap, purge, true)
}

func (d *DB) persistFilePlansMode(
	ctx context.Context, plans []filePersistPlan, impMap importMap, purge, writeFileRows bool,
) error {
	for start := 0; start < len(plans); start += persistChunkSize {
		end := start + persistChunkSize
		if end > len(plans) {
			end = len(plans)
		}
		if err := d.persistFileChunk(ctx, plans[start:end], impMap, purge, writeFileRows); err != nil {
			return err
		}
	}
	return nil
}

func (d *DB) persistFileChunk(
	ctx context.Context, plans []filePersistPlan, impMap importMap, purge, writeFileRows bool,
) error {
	tx, err := d.sql.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer rollbackTx(tx)
	stmts, err := prepareFileStmts(ctx, tx)
	if err != nil {
		return err
	}
	defer stmts.closeAll()
	for _, p := range plans {
		if err := d.writeFilePlan(ctx, stmts, p, impMap, purge, writeFileRows); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// writeFilePlan writes nodes + imports for one file (calls/struct deferred to
// the repo-wide pass so resolution sees every file). Also captures the
// per-file import binds into file_imports so incremental rebuilds can
// rebuild the import map from the DB without re-parsing (spec section 5).
func (d *DB) writeFilePlan(
	ctx context.Context, stmts *fileStmts, p filePersistPlan, impMap importMap, purge, writeFileRow bool,
) error {
	rel := p.rel
	if purge {
		if err := purgeFileRows(ctx, stmts, rel); err != nil {
			return err
		}
	}
	fid := fileID(rel)
	if _, err := stmts.fileNode.ExecContext(ctx, fid, filepath.Base(rel), rel, p.lang); err != nil {
		return err
	}
	if err := persistFileSymbols(ctx, stmts.symNode, stmts.contains, rel, p.lang, fid, p.fe.Symbols); err != nil {
		return err
	}
	if err := d.persistFileImportBinds(ctx, stmts, rel, fid, p.fe, impMap); err != nil {
		return err
	}
	if !writeFileRow {
		return nil
	}
	_, err := stmts.upsertFile.ExecContext(ctx, rel, p.lang, p.mtime, p.size, p.hash, p.dirty, p.pkg)
	return err
}

// purgeFileRows drops every row owned by one path inside the current chunk
// transaction (incremental writes only).
func purgeFileRows(ctx context.Context, stmts *fileStmts, rel string) error {
	if _, err := stmts.delCand.ExecContext(ctx, rel, rel); err != nil {
		return err
	}
	if _, err := stmts.delEdges.ExecContext(ctx, rel, rel); err != nil {
		return err
	}
	if _, err := stmts.delTrigrams.ExecContext(ctx, rel); err != nil {
		return err
	}
	if _, err := stmts.delImports.ExecContext(ctx, rel); err != nil {
		return err
	}
	_, err := stmts.delNodes.ExecContext(ctx, rel)
	return err
}

func persistFileSymbols(
	ctx context.Context, symStmt, containsStmt *sql.Stmt, rel, lang, fid string, symbols []extractedSymbol,
) error {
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
		if _, err := symStmt.ExecContext(ctx, sid, symbolKind(s.Kind), s.Short, rel, lang,
			s.Line, s.EndLine, s.Signature, s.Doc, s.ReturnType, s.Name); err != nil {
			return err
		}
		if _, err := containsStmt.ExecContext(ctx, fid, sid); err != nil {
			return err
		}
	}
	return nil
}

func (d *DB) persistFileImportBinds(
	ctx context.Context, stmts *fileStmts, rel, fid string, fe fileExtract, impMap importMap,
) error {
	for _, rx := range fe.ReExports {
		if target := resolveReExportCached(impMap, rel, rx); target != "" {
			if _, err := stmts.bind.ExecContext(ctx, rel, "", rx, target, "reexport"); err != nil {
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
		if target := resolveImportTargetCached(d.Repo, rel, imp, impMap, fe.Package); target != "" {
			dst, conf, bindKind = fileID(target), "extracted", "file"
		} else if imp.Kind == "blank" || imp.Kind == "sideeffect" || imp.Kind == "dot" {
			conf, bindKind = "extracted", "external"
		}
		if _, err := stmts.importEdge.ExecContext(ctx, fid, dst, conf, edgeWeight(conf)); err != nil {
			return err
		}
		key := imp.Alias
		if key == "" {
			key = imp.Path
		}
		if _, err := stmts.bind.ExecContext(ctx, rel, key, imp.Orig, dst, bindKind); err != nil {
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
	tx, err := d.sql.BeginTx(ctx, nil)
	if err != nil {
		return 0, 0, err
	}
	defer rollbackTx(tx)
	if clearErr := clearCallRefEdgesTx(ctx, tx, scope); clearErr != nil {
		return 0, 0, clearErr
	}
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

func clearCallRefEdgesTx(ctx context.Context, tx *sql.Tx, scope map[string]bool) error {
	for _, kind := range []string{"calls", "references"} {
		if scope == nil {
			if _, err := tx.ExecContext(ctx, `DELETE FROM edge_candidates WHERE kind = ?`, kind); err != nil {
				return err
			}
			if _, err := tx.ExecContext(ctx, `DELETE FROM edges WHERE kind = ?`, kind); err != nil {
				return err
			}
			continue
		}
		if err := deleteScopedEdgesExec(ctx, tx, scope, kind); err != nil {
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
