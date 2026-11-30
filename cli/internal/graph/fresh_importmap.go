package graph

import (
	"context"
	"database/sql"
	"fmt"
	"path/filepath"
	"sort"
	"strings"
)

// reExportBind is one stored TS barrel re-export (file_imports,
// kind='reexport'): spec re-exported by path, resolved to target.
type reExportBind struct {
	path   string
	spec   string
	target string
}

// loadImportMap rebuilds the resolve import map from the store (spec
// section 5: incremental builds never re-parse unchanged files).
func (d *DB) loadImportMap(ctx context.Context) (importMap, []reExportBind, string, error) {
	m, warn := initImportMap(d.Repo)
	rels, err := d.populateImportMapFiles(ctx, &m)
	if err != nil {
		return m, nil, "", err
	}
	if symErr := d.populateImportMapSymbols(ctx, &m, rels); symErr != nil {
		return m, nil, "", symErr
	}
	reExports, err := d.populateImportMapBinds(ctx, &m)
	if err != nil {
		return m, nil, "", err
	}
	return m, reExports, warn, nil
}

func (d *DB) populateImportMapFiles(ctx context.Context, m *importMap) ([]string, error) {
	rows, err := d.sql.QueryContext(ctx, `SELECT path, lang, pkg FROM files ORDER BY path`)
	if err != nil {
		return nil, err
	}
	defer closeRows(rows)
	var rels []string
	for rows.Next() {
		var rel, lang, pkg string
		if err := rows.Scan(&rel, &lang, &pkg); err != nil {
			return nil, err
		}
		rels = append(rels, rel)
		applyFileRowToImportMap(m, rel, lang, pkg)
	}
	return rels, rows.Err()
}

func applyFileRowToImportMap(m *importMap, rel, lang, pkg string) {
	if lang == "go" {
		dir := filepath.ToSlash(filepath.Dir(rel))
		m.byDir[dir] = append(m.byDir[dir], rel)
		base := filepath.Base(rel)
		m.byName[strings.TrimSuffix(base, ".go")] = append(m.byName[strings.TrimSuffix(base, ".go")], rel)
		m.goPkg[rel] = pkg
	}
	if lang == "java" || lang == "kotlin" || lang == "c_sharp" {
		if pkg != "" {
			if lang == "c_sharp" {
				m.byNS[pkg] = append(m.byNS[pkg], rel)
			} else {
				m.byPkg[pkg] = append(m.byPkg[pkg], rel)
			}
			m.pkgOf[rel] = pkg
		}
		m.symInFile[rel] = map[string]bool{}
	}
	switch lang {
	case "go", "typescript", "tsx", "javascript", "jsx", "python", "rust",
		"java", "kotlin", "c_sharp":
		m.fileSymKind[rel] = map[string][]string{}
	}
	if lang == "python" && strings.HasSuffix(rel, "__init__.py") {
		m.pyPkg[filepath.ToSlash(filepath.Dir(rel))] = true
	}
	if lang == "rust" {
		m.rsMod[rel] = rustModPath(rel)
	}
}

func (d *DB) populateImportMapSymbols(ctx context.Context, m *importMap, rels []string) error {
	srows, err := d.sql.QueryContext(ctx, `
		SELECT id, path, name, kind, ret, qname FROM nodes WHERE kind != 'file' ORDER BY id`)
	if err != nil {
		return err
	}
	defer closeRows(srows)
	for srows.Next() {
		var id, path, short, kind, ret, qname string
		if err := srows.Scan(&id, &path, &short, &kind, &ret, &qname); err != nil {
			return err
		}
		_, qualified, ok := parseSymID(id)
		if !ok {
			continue
		}
		if ret != "" {
			m.symRet[id] = ret
		}
		if m.fileSymKind[path] == nil {
			m.fileSymKind[path] = map[string][]string{}
		}
		m.fileSymKind[path][short] = append(m.fileSymKind[path][short], kind)
		if kind == "method" || kind == "field" {
			m.fileSymKind[path][qualified] = append(m.fileSymKind[path][qualified], kind)
		}
		if set := m.symInFile[path]; set != nil {
			set[short] = true
		}
	}
	if err := srows.Err(); err != nil {
		return err
	}
	for _, rel := range rels {
		if set := m.symInFile[rel]; set != nil {
			base := filepath.Base(rel)
			set[strings.TrimSuffix(base, filepath.Ext(base))] = true
		}
	}
	sortFileSymKinds(m.fileSymKind)
	return nil
}

func (d *DB) populateImportMapBinds(ctx context.Context, m *importMap) ([]reExportBind, error) {
	brows, err := d.sql.QueryContext(ctx, `
		SELECT path, alias, orig, target, kind FROM file_imports ORDER BY path, alias, target`)
	if err != nil {
		return nil, err
	}
	defer closeRows(brows)
	var reExports []reExportBind
	for brows.Next() {
		var path, alias, orig, target, kind string
		if err := brows.Scan(&path, &alias, &orig, &target, &kind); err != nil {
			return nil, err
		}
		if kind == "reexport" {
			m.tsReExport[orig] = append(m.tsReExport[orig], target)
			reExports = append(reExports, reExportBind{path: path, spec: orig, target: target})
			continue
		}
		if kind != "file" {
			continue
		}
		if m.fileAliasTarget[path] == nil {
			m.fileAliasTarget[path] = map[string]string{}
		}
		if alias != "" {
			m.fileAliasTarget[path][alias] = target
		}
		if orig != "" {
			m.fileAliasTarget[path][orig] = target
		}
	}
	return reExports, brows.Err()
}

// patchImportMap applies one freshly-parsed file's import binds to an
// in-memory map (incremental resolve phase).
func patchImportMap(m importMap, rel string, fe fileExtract, reExports []reExportBind) {
	delete(m.fileAliasTarget, rel)
	drop := map[string]map[string]bool{}
	for _, b := range reExports {
		if b.path != rel {
			continue
		}
		if drop[b.spec] == nil {
			drop[b.spec] = map[string]bool{}
		}
		drop[b.spec][b.target] = true
	}
	for spec, targets := range m.tsReExport {
		kept := targets[:0]
		for _, t := range targets {
			if !drop[spec][t] {
				kept = append(kept, t)
			}
		}
		if len(kept) == 0 {
			delete(m.tsReExport, spec)
		} else {
			m.tsReExport[spec] = kept
		}
	}
	for _, rx := range fe.ReExports {
		if target := resolveTSPath(m.repo, rel, rx, m); target != "" {
			m.tsReExport[rx] = append(m.tsReExport[rx], target)
		}
	}
	for _, imp := range fe.Imports {
		if target := resolveFileImport(m.repo, rel, imp, m, fe.Package); target != "" {
			if m.fileAliasTarget[rel] == nil {
				m.fileAliasTarget[rel] = map[string]string{}
			}
			key := imp.Alias
			if key == "" {
				key = imp.Path
			}
			m.fileAliasTarget[rel][key] = target
			if imp.Orig != "" {
				m.fileAliasTarget[rel][imp.Orig] = target
			}
		}
	}
}

// CheckStale reports the sorted repo-relative paths that differ from the store.
func (d *DB) CheckStale(ctx context.Context) ([]string, error) {
	return d.stalePaths(ctx)
}

// stalePaths is the single stale-detection implementation behind Status
// and --check (spec section 5: mtime+size compare, no content reads).
func (d *DB) stalePaths(ctx context.Context) ([]string, error) {
	files, err := walkSourceFiles(d.Repo)
	if err != nil {
		return nil, err
	}
	existing, err := d.loadFileStates(ctx)
	if err != nil {
		return nil, err
	}
	onDisk := map[string]bool{}
	var out []string
	for _, rel := range files {
		onDisk[rel] = true
		mtime, size, err := fileStat(filepath.Join(d.Repo, rel))
		if err != nil {
			continue
		}
		prev, ok := existing[rel]
		if !ok || prev.mtime != mtime || prev.size != size {
			out = append(out, rel)
		}
	}
	for path := range existing {
		if !onDisk[path] {
			out = append(out, path)
		}
	}
	sort.Strings(out)
	return out, nil
}

// RepairResult carries repair-fts counters (spec section 5).
type RepairResult struct {
	Symbols     int  `json:"symbols"`
	FTSRows     int  `json:"fts_rows"`
	TrigramRows int  `json:"trigram_rows"`
	Repaired    bool `json:"repaired"`
}

// RepairFTS rebuilds the FTS5 + trigram seed tables from nodes.
func (d *DB) RepairFTS(ctx context.Context) (RepairResult, error) {
	var res RepairResult
	if err := d.sql.QueryRowContext(
		ctx, `SELECT COUNT(*) FROM nodes WHERE kind != 'file'`,
	).Scan(&res.Symbols); err != nil {
		return RepairResult{}, err
	}
	if err := ensureSearchTables(ctx, d.sql); err != nil {
		return RepairResult{}, err
	}
	var before int
	if err := d.sql.QueryRowContext(ctx, `SELECT COUNT(*) FROM fts_symbols`).Scan(&before); err != nil {
		before = 0
	}
	if err := d.rebuildSearchIndex(ctx); err != nil {
		return RepairResult{}, err
	}
	if err := d.sql.QueryRowContext(ctx, `SELECT COUNT(*) FROM fts_symbols`).Scan(&res.FTSRows); err != nil {
		return RepairResult{}, err
	}
	if err := d.sql.QueryRowContext(ctx, `SELECT COUNT(*) FROM trigrams`).Scan(&res.TrigramRows); err != nil {
		return RepairResult{}, err
	}
	res.Repaired = before != res.FTSRows || !d.ftsHealthy(ctx, res.Symbols) || before == 0
	if res.FTSRows != res.Symbols {
		return res, fmt.Errorf("fabrik: graph: repair-fts rebuilt %d FTS rows for %d symbols", res.FTSRows, res.Symbols)
	}
	return res, nil
}

// ensureSearchTables recreates dropped FTS/trigram tables with schema.sql DDL.
func ensureSearchTables(ctx context.Context, db *sql.DB) error {
	if _, err := db.ExecContext(ctx, `CREATE VIRTUAL TABLE IF NOT EXISTS fts_symbols USING fts5(
		name, signature, doc, path, node_id UNINDEXED,
		tokenize="porter unicode61"
	)`); err != nil {
		return fmt.Errorf("fabrik: graph: ensure fts_symbols: %w", err)
	}
	if _, err := db.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS trigrams (
		symbol_id TEXT NOT NULL,
		trigram TEXT NOT NULL,
		PRIMARY KEY (symbol_id, trigram)
	)`); err != nil {
		return fmt.Errorf("fabrik: graph: ensure trigrams: %w", err)
	}
	if _, err := db.ExecContext(ctx, `CREATE INDEX IF NOT EXISTS idx_trigrams_trigram ON trigrams(trigram)`); err != nil {
		return fmt.Errorf("fabrik: graph: ensure trigrams index: %w", err)
	}
	return nil
}
