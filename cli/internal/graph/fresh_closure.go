package graph

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"sort"
	"sync"
)

// dependentsClosure returns dirty plus every on-disk file holding an edge
// into a dirty file's nodes, sorted. Batched at 900 placeholders to stay
// under SQLite variable limits on large repos.
func (d *DB) dependentsClosure(ctx context.Context, dirty []string) ([]string, error) {
	if len(dirty) == 0 {
		return nil, nil
	}
	in := map[string]bool{}
	for _, rel := range dirty {
		in[rel] = true
	}
	for _, batch := range chunkStrings(dirty, 900) {
		ph, args := inClauseArgs(batch)
		//nolint:gosec // G202: ph is a generated placeholder list.
		rows, err := d.sql.QueryContext(ctx, `
			SELECT DISTINCT n.path FROM nodes n WHERE n.id IN (
				SELECT src FROM edges WHERE dst IN (
					SELECT id FROM nodes WHERE path IN (`+ph+`)))`, args...)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var p string
			if err := rows.Scan(&p); err != nil {
				closeRows(rows)
				return nil, err
			}
			in[p] = true
		}
		if err := rows.Err(); err != nil {
			closeRows(rows)
			return nil, err
		}
		closeRows(rows)
	}
	out := make([]string, 0, len(in))
	for rel := range in {
		out = append(out, rel)
	}
	sort.Strings(out)
	return out, nil
}

// scopeIDs returns the node id set for the closure files (src scoping
// for incremental edge deletes). Batched at 900 placeholders to stay
// under SQLite variable limits on large repos.
func (d *DB) scopeIDs(ctx context.Context, closure []string) map[string]bool {
	out := map[string]bool{}
	if len(closure) == 0 {
		return out
	}
	for _, batch := range chunkStrings(closure, 900) {
		ph, args := inClauseArgs(batch)
		//nolint:gosec // G202: ph is a generated placeholder list.
		rows, err := d.sql.QueryContext(ctx, `SELECT id FROM nodes WHERE path IN (`+ph+`)`, args...)
		if err != nil {
			return out
		}
		for rows.Next() {
			var id string
			if err := rows.Scan(&id); err != nil {
				closeRows(rows)
				return out
			}
			out[id] = true
		}
		if err := rows.Err(); err != nil {
			closeRows(rows)
			return out
		}
		closeRows(rows)
	}
	for _, rel := range closure {
		out[fileID(rel)] = true
	}
	return out
}

// loadBaseExtracts merges fresh closure extracts with stored symbol rows
// for unaffected files, so the resolve index is global without re-parsing.
func (d *DB) loadBaseExtracts(
	ctx context.Context, closure []string, fresh map[string]fileExtract,
) map[string]fileExtract {
	inClosure := map[string]bool{}
	for _, rel := range closure {
		inClosure[rel] = true
	}
	out := make(map[string]fileExtract, len(fresh)+64)
	for rel, fe := range fresh {
		out[rel] = fe
	}
	rows, err := d.sql.QueryContext(ctx, `
		SELECT path, name, kind, ret, id, qname FROM nodes WHERE kind != 'file' ORDER BY id`)
	if err != nil {
		// Pre-qname stores (v3.0 dev): fall back to the id-derived name.
		fallbackBaseExtracts(ctx, d, inClosure, out)
		return out
	}
	defer closeRows(rows)
	scanBaseExtractRows(rows, true, inClosure, out)
	if scanErr := rows.Err(); scanErr != nil {
		return out
	}
	return out
}

func fallbackBaseExtracts(
	ctx context.Context, d *DB, inClosure map[string]bool, out map[string]fileExtract,
) {
	rows2, err2 := d.sql.QueryContext(ctx, `
		SELECT path, name, kind, ret, id FROM nodes WHERE kind != 'file' ORDER BY id`)
	if err2 != nil {
		return
	}
	defer closeRows(rows2)
	scanBaseExtractRows(rows2, false, inClosure, out)
	if err := rows2.Err(); err != nil {
		return
	}
}

func scanBaseExtractRows(rows interface {
	Next() bool
	Scan(...any) error
	Err() error
}, hasQName bool, inClosure map[string]bool, out map[string]fileExtract) {
	for rows.Next() {
		var path, short, kind, ret, id, qname string
		var err error
		if hasQName {
			err = rows.Scan(&path, &short, &kind, &ret, &id, &qname)
		} else {
			err = rows.Scan(&path, &short, &kind, &ret, &id)
		}
		if err != nil {
			return
		}
		if inClosure[path] {
			continue
		}
		if qname == "" {
			var ok bool
			_, qname, ok = parseSymID(id)
			if !hasQName && !ok {
				continue
			}
		}
		fe := out[path]
		fe.Symbols = append(fe.Symbols, extractedSymbol{
			Name: qname, Short: short, Kind: kind, ReturnType: ret,
		})
		out[path] = fe
	}
	if err := rows.Err(); err != nil {
		return
	}
}

type parseJob struct {
	rel  string
	lang string
}

// parseFilesConcurrent reads and parses files with a worker pool, hashing each file
// immediately so raw source bytes are never retained across the full repo.
func parseFilesConcurrent(
	ctx context.Context, repo string, files []string, jobs int,
) (map[string]fileExtract, map[string]string, int, []string) {
	n := resolveJobs(jobs)
	extracts := make(map[string]fileExtract, len(files))
	hashes := make(map[string]string, len(files))
	var mu, warnMu sync.Mutex
	var skipped int
	warnSet := map[string]bool{}

	work := make(chan parseJob)
	var wg sync.WaitGroup
	for w := 0; w < n; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := range work {
				if ctx.Err() != nil {
					return
				}
				fullPath := filepath.Join(repo, j.rel)
				fe, hash, ok := readAndParseJob(fullPath, j)
				if !ok {
					mu.Lock()
					skipped++
					mu.Unlock()
					continue
				}
				mu.Lock()
				extracts[j.rel] = fe
				hashes[j.rel] = hash
				mu.Unlock()
				if fe.Warn != "" {
					warnMu.Lock()
					warnSet[fe.Warn] = true
					warnMu.Unlock()
				}
			}
		}()
	}
	go func() {
		defer close(work)
		for _, rel := range files {
			select {
			case work <- parseJob{rel: rel, lang: langForPath(rel)}:
			case <-ctx.Done():
				return
			}
		}
	}()
	wg.Wait()
	warns := make([]string, 0, len(warnSet))
	for w := range warnSet {
		warns = append(warns, w)
	}
	sort.Strings(warns)
	return extracts, hashes, skipped, warns
}

// readAndParseJob stats, reads, hashes and parses one file. ok is false when the
// file is missing, too large, or unreadable, so the caller counts it as skipped.
func readAndParseJob(fullPath string, j parseJob) (fe fileExtract, hash string, ok bool) {
	fi, statErr := os.Stat(fullPath)
	if statErr != nil || fi.Size() > maxFileSize {
		return fileExtract{}, "", false
	}
	//nolint:gosec // G304: j.rel is a repo scan result.
	data, readErr := os.ReadFile(fullPath)
	if readErr != nil || int64(len(data)) > maxFileSize {
		return fileExtract{}, "", false
	}
	sum := sha256.Sum256(data)
	return parseFile(j.rel, j.lang, data), hex.EncodeToString(sum[:]), true
}

// hashFiles computes sha256 hex digests for files (hash-on-change path).
func hashFiles(repo string, files []string, jobs int) map[string]string {
	n := resolveJobs(jobs)
	if n > len(files) {
		n = len(files)
	}
	if n < 1 {
		n = 1
	}
	out := make(map[string]string, len(files))
	var mu sync.Mutex
	work := make(chan string)
	var wg sync.WaitGroup
	for w := 0; w < n; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for rel := range work {
				//nolint:gosec // G304: rel is a repo scan result.
				data, err := os.ReadFile(filepath.Join(repo, rel))
				if err != nil {
					continue
				}
				sum := sha256.Sum256(data)
				mu.Lock()
				out[rel] = hex.EncodeToString(sum[:])
				mu.Unlock()
			}
		}()
	}
	go func() {
		defer close(work)
		for _, rel := range files {
			work <- rel
		}
	}()
	wg.Wait()
	return out
}
