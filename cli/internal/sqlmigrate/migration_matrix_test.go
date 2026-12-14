package sqlmigrate

import (
	"context"
	"database/sql"
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ur-wesley/fabrik/cli/internal/sqliteutil"
)

// storeKinds is every embedded migration set.
//
//nolint:gochecknoglobals // read-only table, intentionally package-level.
var storeKinds = []string{"canvas", "issues", "memory", "graph"}

// schemaEntry is one normalized sqlite_master row.
type schemaEntry struct {
	Type    string
	Name    string
	Table   string
	SQL     string
	Columns []string
}

// readSchema returns every sqlite_master object plus the column DDL of each
// table, normalized so a fresh install and an upgraded install compare equal.
func readSchema(t *testing.T, ctx context.Context, dbPath string) []schemaEntry {
	t.Helper()
	db, err := sql.Open("sqlite", sqliteutil.DSN(dbPath))
	if err != nil {
		t.Fatalf("open %s: %v", dbPath, err)
	}
	db.SetMaxOpenConns(1)
	defer closeQuiet(db)

	rows, err := db.QueryContext(ctx, `
		SELECT type, name, tbl_name, COALESCE(sql, '')
		FROM sqlite_master
		ORDER BY type ASC, name ASC`)
	if err != nil {
		t.Fatalf("read sqlite_master: %v", err)
	}
	var out []schemaEntry
	for rows.Next() {
		var entry schemaEntry
		if scanErr := rows.Scan(&entry.Type, &entry.Name, &entry.Table, &entry.SQL); scanErr != nil {
			closeQuiet(rows)
			t.Fatalf("scan sqlite_master: %v", scanErr)
		}
		entry.SQL = strings.Join(strings.Fields(entry.SQL), " ")
		out = append(out, entry)
	}
	if rowsErr := rows.Err(); rowsErr != nil {
		closeQuiet(rows)
		t.Fatalf("read sqlite_master rows: %v", rowsErr)
	}
	closeQuiet(rows)

	for i := range out {
		if out[i].Type != "table" {
			continue
		}
		cols, colErr := readColumns(ctx, db, out[i].Name)
		if colErr != nil {
			t.Fatalf("columns of %s: %v", out[i].Name, colErr)
		}
		out[i].Columns = cols
	}
	return out
}

// readColumns returns "name type notnull default pk" per column, in order.
func readColumns(ctx context.Context, db *sql.DB, table string) ([]string, error) {
	rows, err := db.QueryContext(ctx, `
		SELECT name, type, "notnull", COALESCE(dflt_value, '<nil>'), pk
		FROM pragma_table_info(?)
		ORDER BY cid ASC`, table)
	if err != nil {
		return nil, err
	}
	defer closeQuiet(rows)
	var out []string
	for rows.Next() {
		var (
			name, typ, dflt string
			notNull, pk     int
		)
		if scanErr := rows.Scan(&name, &typ, &notNull, &dflt, &pk); scanErr != nil {
			return nil, scanErr
		}
		out = append(out, fmt.Sprintf("%s|%s|%d|%s|%d", name, typ, notNull, dflt, pk))
	}
	return out, rows.Err()
}

// diffSchema reports the first difference between two schemas.
func diffSchema(want, got []schemaEntry) string {
	for i := 0; i < len(want) && i < len(got); i++ {
		if want[i].Type != got[i].Type || want[i].Name != got[i].Name ||
			want[i].Table != got[i].Table || want[i].SQL != got[i].SQL {
			return fmt.Sprintf("entry %d: fresh {%s %s on %s: %s} != upgraded {%s %s on %s: %s}",
				i, want[i].Type, want[i].Name, want[i].Table, want[i].SQL,
				got[i].Type, got[i].Name, got[i].Table, got[i].SQL)
		}
		if strings.Join(want[i].Columns, ",") != strings.Join(got[i].Columns, ",") {
			return fmt.Sprintf("table %s columns: fresh %v != upgraded %v",
				want[i].Name, want[i].Columns, got[i].Columns)
		}
	}
	if len(want) != len(got) {
		return fmt.Sprintf("object count: fresh %d != upgraded %d", len(want), len(got))
	}
	return ""
}

// applyPrefix applies migrations 1..upTo to a fresh database file, leaving it at
// version upTo, and returns the path.
func applyPrefix(t *testing.T, ctx context.Context, kind string, files []migrationFile, upTo int) string {
	t.Helper()
	dbPath := filepath.Join(t.TempDir(), kind+fmt.Sprintf("_v%d.db", upTo))
	db, err := sql.Open("sqlite", sqliteutil.DSN(dbPath))
	if err != nil {
		t.Fatalf("open %s: %v", dbPath, err)
	}
	db.SetMaxOpenConns(1)
	defer closeQuiet(db)

	applied := 0
	for _, f := range files {
		if f.Version > upTo {
			continue
		}
		changed, applyErr := applyOneSQLite(ctx, db, f)
		if applyErr != nil {
			t.Fatalf("%s: apply v%d (%s): %v", kind, f.Version, f.Filename, applyErr)
		}
		if !changed {
			t.Fatalf("%s: v%d (%s) reported no change on a fresh prefix", kind, f.Version, f.Filename)
		}
		applied++
	}
	if applied != upTo {
		t.Fatalf("%s: applied %d migrations up to v%d", kind, applied, upTo)
	}
	version, versionErr := CurrentVersion(ctx, db)
	if versionErr != nil {
		t.Fatalf("%s: version after prefix: %v", kind, versionErr)
	}
	if version != upTo {
		t.Fatalf("%s: version after prefix = %d, want %d", kind, version, upTo)
	}
	return dbPath
}

// TestMigrationMatrixFreshInstall proves every store kind migrates from version
// 0 to its MaxVersion in one run and reports a schema.
func TestMigrationMatrixFreshInstall(t *testing.T) {
	ctx := context.Background()
	for _, kind := range storeKinds {
		t.Run(kind, func(t *testing.T) {
			max, err := MaxVersion(kind)
			if err != nil {
				t.Fatalf("MaxVersion(%s): %v", kind, err)
			}
			dbPath := filepath.Join(t.TempDir(), kind+".db")
			changed, applyErr := ApplySQLite(ctx, kind, dbPath)
			if applyErr != nil {
				t.Fatalf("ApplySQLite(%s): %v", kind, applyErr)
			}
			if !changed {
				t.Fatalf("fresh %s database reported no change", kind)
			}

			db, openErr := sql.Open("sqlite", sqliteutil.DSN(dbPath))
			if openErr != nil {
				t.Fatalf("open %s: %v", kind, openErr)
			}
			defer closeQuiet(db)
			version, versionErr := CurrentVersion(ctx, db)
			if versionErr != nil {
				t.Fatalf("CurrentVersion(%s): %v", kind, versionErr)
			}
			if version != max {
				t.Fatalf("%s version = %d, want %d", kind, version, max)
			}

			var migrations int
			if scanErr := db.QueryRowContext(ctx,
				`SELECT COUNT(*) FROM schema_migrations`).Scan(&migrations); scanErr != nil {
				t.Fatalf("%s schema_migrations count: %v", kind, scanErr)
			}
			if migrations != max {
				t.Fatalf("%s recorded %d migrations, want %d", kind, migrations, max)
			}

			if schema := readSchema(t, ctx, dbPath); len(schema) == 0 {
				t.Fatalf("%s has an empty schema", kind)
			}
		})
	}
}

// TestMigrationMatrixStepwiseUpgrade applies every intermediate prefix and then
// upgrades to MaxVersion. The resulting schema must be identical to a fresh
// install at MaxVersion, so no migration can depend on being run in one batch.
func TestMigrationMatrixStepwiseUpgrade(t *testing.T) {
	ctx := context.Background()
	for _, kind := range storeKinds {
		t.Run(kind, func(t *testing.T) {
			files, err := listMigrations(kind)
			if err != nil {
				t.Fatalf("listMigrations(%s): %v", kind, err)
			}
			max, err := MaxVersion(kind)
			if err != nil {
				t.Fatalf("MaxVersion(%s): %v", kind, err)
			}

			freshPath := filepath.Join(t.TempDir(), kind+"_fresh.db")
			if _, applyErr := ApplySQLite(ctx, kind, freshPath); applyErr != nil {
				t.Fatalf("fresh install %s: %v", kind, applyErr)
			}
			fresh := readSchema(t, ctx, freshPath)

			for upTo := 1; upTo < max; upTo++ {
				t.Run(fmt.Sprintf("upgrade_from_v%02d", upTo), func(t *testing.T) {
					dbPath := applyPrefix(t, ctx, kind, files, upTo)

					changed, upgradeErr := ApplySQLite(ctx, kind, dbPath)
					if upgradeErr != nil {
						t.Fatalf("%s v%d -> v%d: %v", kind, upTo, max, upgradeErr)
					}
					if !changed {
						t.Fatalf("%s v%d -> v%d reported no change", kind, upTo, max)
					}

					db, openErr := sql.Open("sqlite", sqliteutil.DSN(dbPath))
					if openErr != nil {
						t.Fatalf("open upgraded %s: %v", kind, openErr)
					}
					version, versionErr := CurrentVersion(ctx, db)
					closeQuiet(db)
					if versionErr != nil {
						t.Fatalf("%s version after upgrade: %v", kind, versionErr)
					}
					if version != max {
						t.Fatalf("%s version after upgrade = %d, want %d", kind, version, max)
					}

					upgraded := readSchema(t, ctx, dbPath)
					if diff := diffSchema(fresh, upgraded); diff != "" {
						t.Fatalf("%s upgraded from v%d differs from a fresh install: %s", kind, upTo, diff)
					}

					// Re-running at MaxVersion is a no-op and keeps the schema.
					again, againErr := ApplySQLite(ctx, kind, dbPath)
					if againErr != nil {
						t.Fatalf("%s idempotent rerun: %v", kind, againErr)
					}
					if again {
						t.Fatalf("%s rerun at v%d applied another migration", kind, max)
					}
					reread := readSchema(t, ctx, dbPath)
					if diff := diffSchema(upgraded, reread); diff != "" {
						t.Fatalf("%s rerun changed the schema: %s", kind, diff)
					}
				})
			}
		})
	}
}

// TestMigrationMatrixIdempotentAtMax proves a second and third run at MaxVersion
// is a pure no-op: no error, no version change, no extra migration row.
func TestMigrationMatrixIdempotentAtMax(t *testing.T) {
	ctx := context.Background()
	for _, kind := range storeKinds {
		t.Run(kind, func(t *testing.T) {
			dbPath := filepath.Join(t.TempDir(), kind+".db")
			if _, err := ApplySQLite(ctx, kind, dbPath); err != nil {
				t.Fatalf("first ApplySQLite(%s): %v", kind, err)
			}
			before := readSchema(t, ctx, dbPath)
			max, err := MaxVersion(kind)
			if err != nil {
				t.Fatalf("MaxVersion(%s): %v", kind, err)
			}

			for run := 0; run < 2; run++ {
				changed, applyErr := ApplySQLite(ctx, kind, dbPath)
				if applyErr != nil {
					t.Fatalf("%s rerun %d: %v", kind, run+2, applyErr)
				}
				if changed {
					t.Fatalf("%s rerun %d applied a migration at v%d", kind, run+2, max)
				}
			}

			db, openErr := sql.Open("sqlite", sqliteutil.DSN(dbPath))
			if openErr != nil {
				t.Fatalf("open %s: %v", kind, openErr)
			}
			defer closeQuiet(db)
			version, versionErr := CurrentVersion(ctx, db)
			if versionErr != nil {
				t.Fatalf("CurrentVersion(%s): %v", kind, versionErr)
			}
			if version != max {
				t.Fatalf("%s version = %d, want %d", kind, version, max)
			}
			after := readSchema(t, ctx, dbPath)
			if diff := diffSchema(before, after); diff != "" {
				t.Fatalf("%s rerun changed the schema: %s", kind, diff)
			}
		})
	}
}
