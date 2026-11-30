package graph

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"golang.org/x/mod/modfile"
)

// edgeWeight maps spec section 1.3 confidences to PageRank/community
// weights (ambiguous half-weight, Graphify parity). Unknown confidences
// (e.g. graphify 'imported') resolve to the inferred weight.
func edgeWeight(confidence string) float64 {
	switch confidence {
	case "extracted":
		return 1.0
	case "ambiguous":
		return 0.5
	case "imported":
		return 1.0
	default:
		return 0.75
	}
}

type fileState struct {
	mtime int64
	size  int64
	hash  string
	pkg   string
}

type fileRowInput struct {
	rel   string
	lang  string
	mtime int64
	size  int64
	hash  string
	pkg   string
	dirty int
}

func (d *DB) loadFileRows(ctx context.Context) (map[string]fileState, error) {
	out := map[string]fileState{}
	rows, err := d.sql.QueryContext(ctx, `SELECT path, mtime, size, hash, pkg FROM files`)
	if err != nil {
		// Pre-fresh stores lack ret/pkg/file_imports: fall back to the
		// hash-less shape instead of failing the build.
		if rows2, err2 := d.sql.QueryContext(ctx, `SELECT path, mtime, size, hash FROM files`); err2 == nil {
			defer rows2.Close()
			for rows2.Next() {
				var p string
				var fs fileState
				if err := rows2.Scan(&p, &fs.mtime, &fs.size, &fs.hash); err != nil {
					return nil, err
				}
				out[p] = fs
			}
			return out, rows2.Err()
		}
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var p string
		var fs fileState
		if err := rows.Scan(&p, &fs.mtime, &fs.size, &fs.hash, &fs.pkg); err != nil {
			return nil, err
		}
		out[p] = fs
	}
	return out, rows.Err()
}

func initImportMap(repo string) (importMap, string) {
	m := importMap{
		repo:            repo,
		byDir:           map[string][]string{},
		byName:          map[string][]string{},
		byPkg:           map[string][]string{},
		byNS:            map[string][]string{},
		symInFile:       map[string]map[string]bool{},
		pkgOf:           map[string]string{},
		fileAliasTarget: map[string]map[string]string{},
		goPkg:           map[string]string{},
		fileSymKind:     map[string]map[string][]string{},
		symRet:          map[string]string{},
		tsAlias:         map[string]string{},
		tsReExport:      map[string][]string{},
		pyPkg:           map[string]bool{},
		rsMod:           map[string][]string{},
	}
	if data, err := os.ReadFile(filepath.Join(repo, "go.mod")); err == nil {
		if mf, err := modfile.Parse("go.mod", data, nil); err == nil && mf.Module != nil {
			m.goModule = mf.Module.Mod.Path
		}
	}
	aliases, warn := loadTSAliases(repo)
	m.tsAlias = aliases
	return m, warn
}

// buildImportMapFromExtracts is the full-build import map that reuses the
// already-parsed extracts (fresh.go): repo-wide tables need file-exists
// probes only, and per-file extracts feed alias/re-export binds without
// a second source read.
func buildImportMapFromExtracts(repo string, indexed []string, extracts map[string]fileExtract) importMap {
	m, _ := initImportMapWithWarn(repo, indexed, extracts)
	return m
}

func initImportMapWithWarn(repo string, indexed []string, extracts map[string]fileExtract) (importMap, string) {
	m, warn := initImportMap(repo)
	for _, rel := range indexed {
		lang := langForPath(rel)
		if fe, ok := extracts[rel]; ok {
			indexExtractIntoImportMap(&m, rel, lang, fe)
		}
		if lang == "go" {
			dir := filepath.ToSlash(filepath.Dir(rel))
			m.byDir[dir] = append(m.byDir[dir], rel)
			base := filepath.Base(rel)
			name := strings.TrimSuffix(base, ".go")
			m.byName[name] = append(m.byName[name], rel)
		}
	}
	// Language scoping + alias binds still need per-file extracts; reuse
	// the parse pass instead of re-reading sources.
	for _, rel := range indexed {
		fe, ok := extracts[rel]
		if !ok {
			continue
		}
		applyExtractBindsToImportMap(&m, repo, rel, langForPath(rel), fe)
	}
	sortFileSymKinds(m.fileSymKind)
	return m, warn
}

func indexExtractIntoImportMap(m *importMap, rel, lang string, fe fileExtract) {
	if lang == "go" {
		m.goPkg[rel] = fe.Package
	}
	m.fileSymKind[rel] = map[string][]string{}
	for _, s := range fe.Symbols {
		qid := symID(rel, s.Name)
		if s.ReturnType != "" {
			m.symRet[qid] = s.ReturnType
		}
		m.fileSymKind[rel][s.Short] = append(m.fileSymKind[rel][s.Short], s.Kind)
		if s.Kind == "method" || s.Kind == "field" {
			m.fileSymKind[rel][s.Name] = append(m.fileSymKind[rel][s.Name], s.Kind)
		}
	}
}

func applyExtractBindsToImportMap(m *importMap, repo, rel, lang string, fe fileExtract) {
	switch lang {
	case "java", "kotlin", "c_sharp":
		if fe.Package != "" {
			if lang == "c_sharp" {
				m.byNS[fe.Package] = append(m.byNS[fe.Package], rel)
			} else {
				m.byPkg[fe.Package] = append(m.byPkg[fe.Package], rel)
			}
			m.pkgOf[rel] = fe.Package
		}
		syms := map[string]bool{}
		for _, s := range fe.Symbols {
			syms[s.Short] = true
		}
		base := filepath.Base(rel)
		syms[strings.TrimSuffix(base, filepath.Ext(base))] = true
		m.symInFile[rel] = syms
	}
	for _, imp := range fe.Imports {
		target := resolveFileImport(repo, rel, imp, *m, fe.Package)
		if target == "" {
			continue
		}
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
		if lang == "go" && imp.Alias == "" {
			if pkg, ok := m.goPkg[target]; ok && pkg != "" {
				m.fileAliasTarget[rel][pkg] = target
			} else {
				m.fileAliasTarget[rel][filepath.Base(filepath.Dir(target))] = target
			}
		}
	}
	for _, rx := range fe.ReExports {
		if target := resolveTSPath(repo, rel, rx, *m); target != "" {
			m.tsReExport[rx] = append(m.tsReExport[rx], target)
		}
	}
	if lang == "python" && strings.HasSuffix(rel, "__init__.py") {
		m.pyPkg[filepath.ToSlash(filepath.Dir(rel))] = true
	}
	if lang == "rust" {
		m.rsMod[rel] = rustModPath(rel)
	}
}

func sortFileSymKinds(kinds map[string]map[string][]string) {
	for _, v := range kinds {
		for k := range v {
			sort.Strings(v[k])
		}
	}
}

func collectWarn(warns *[]string, w string) {
	if w == "" {
		return
	}
	for _, have := range *warns {
		if have == w {
			return
		}
	}
	*warns = append(*warns, w)
}

// buildPersistIndex assembles the resolve index from in-memory extracts.
func buildPersistIndex(extracts map[string]fileExtract) *resolveIndex {
	var syms []persistSym
	for rel, fe := range extracts {
		for _, s := range fe.Symbols {
			syms = append(syms, persistSym{
				ID: symID(rel, s.Name), Path: rel, Short: s.Short,
				Qualified: s.Name, Kind: s.Kind, Ret: s.ReturnType,
			})
		}
	}
	return buildResolveIndex(syms)
}

func (d *DB) loadFileStates(ctx context.Context) (map[string]fileState, error) {
	return d.loadFileRows(ctx)
}

// RefreshStale is kept for API compatibility but is a no-op by design:
// reads never auto-heal (spec section 5: stale surfaces as stale_warn,
// never as a hidden write). Use Build, CheckStale, or RepairFTS explicitly.
func (d *DB) RefreshStale(ctx context.Context) error {
	_ = ctx
	return nil
}

func (d *DB) upsertFileRow(ctx context.Context, in fileRowInput) error {
	_, err := d.sql.ExecContext(ctx, `
		INSERT INTO files (path, lang, mtime, size, hash, dirty, pkg) VALUES (?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(path) DO UPDATE SET lang=excluded.lang, mtime=excluded.mtime,
			size=excluded.size, hash=excluded.hash, dirty=excluded.dirty, pkg=excluded.pkg`,
		in.rel, in.lang, in.mtime, in.size, in.hash, in.dirty, in.pkg)
	return err
}

func (d *DB) deleteFile(ctx context.Context, rel string) error {
	tx, err := d.sql.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if err := d.purgePath(ctx, tx, rel); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM files WHERE path = ?`, rel); err != nil {
		return err
	}
	return tx.Commit()
}

func (d *DB) purgePath(ctx context.Context, tx *sql.Tx, rel string) error {
	rows, err := tx.QueryContext(ctx, `SELECT id FROM nodes WHERE path = ?`, rel)
	if err != nil {
		return err
	}
	var ids []string
	defer rows.Close()
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return err
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	for _, id := range ids {
		if _, err := tx.ExecContext(ctx, `DELETE FROM edge_candidates WHERE src = ? OR dst = ?`, id, id); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM edges WHERE src = ? OR dst = ?`, id, id); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM trigrams WHERE symbol_id = ?`, id); err != nil {
			return err
		}
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM file_imports WHERE path = ?`, rel); err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `DELETE FROM nodes WHERE path = ?`, rel)
	return err
}

func (d *DB) stampLastBuild(ctx context.Context) error {
	_, err := d.sql.ExecContext(ctx, `
		INSERT INTO meta (key, value) VALUES ('last_build', ?)
		ON CONFLICT(key) DO UPDATE SET value = excluded.value`,
		fmt.Sprintf("%d", time.Now().UTC().Unix()))
	return err
}
