package quickreach

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/google/uuid"
	_ "modernc.org/sqlite"

	"github.com/ur-wesley/fabrik/cli/internal/store"
)

const dbSchemaVersion = 2

// Store persists Quick Reach shortcuts, groups, WorkspaceLauncher stacks, variables, tools, runs, and prefs in SQLite.
type Store struct {
	db   *sql.DB
	path string
	mu   sync.Mutex
}

// DefaultDBPath returns <AppData>/io.w4y.fabrik/quick-reach.db (or FABRIK_QUICK_REACH_DB when set).
func DefaultDBPath() (string, error) {
	return store.QuickReachDBPath()
}

func sqliteDSN(path string) string {
	return path + "?_pragma=foreign_keys(1)&_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)"
}

// Open opens (creating parent directory and migrating schema) the default Quick Reach SQLite store.
func Open(ctx context.Context) (*Store, error) {
	path, err := DefaultDBPath()
	if err != nil {
		return nil, err
	}
	return OpenAt(ctx, path)
}

// OpenAt opens and migrates the Quick Reach SQLite database at dbPath.
func OpenAt(ctx context.Context, dbPath string) (*Store, error) {
	if err := os.MkdirAll(filepath.Dir(dbPath), 0o750); err != nil {
		return nil, err
	}
	db, err := sql.Open("sqlite", sqliteDSN(dbPath))
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	if err := db.PingContext(ctx); err != nil {
		closeQuiet(db)
		return nil, err
	}
	if err := migrate(ctx, db); err != nil {
		closeQuiet(db)
		return nil, err
	}
	s := &Store{db: db, path: dbPath}
	if err := s.ensureSeedDefaults(ctx); err != nil {
		closeQuiet(db)
		return nil, err
	}
	return s, nil
}

// Close closes the underlying SQLite connection.
func (s *Store) Close() error {
	if s == nil || s.db == nil {
		return nil
	}
	return s.db.Close()
}

func nowISO() string {
	return time.Now().UTC().Format(time.RFC3339Nano)
}

func newID(prefix string) string {
	return prefix + "-" + uuid.NewString()[:8]
}

func migrate(ctx context.Context, db *sql.DB) error {
	var version int
	if err := db.QueryRowContext(ctx, "PRAGMA user_version").Scan(&version); err != nil {
		return err
	}
	if version >= dbSchemaVersion {
		return nil
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer rollbackQuiet(tx)
	for _, stmt := range quickReachSchema() {
		if _, err := tx.ExecContext(ctx, stmt); err != nil {
			return fmt.Errorf("migration error: %w", err)
		}
	}
	return tx.Commit()
}

// quickReachSchema returns every DDL statement for a fresh database plus the
// user_version bump, in apply order.
func quickReachSchema() []string {
	schema := quickReachItemSchema()
	schema = append(schema, quickReachLauncherSchema()...)
	schema = append(schema, quickReachPrefsSchema()...)
	return append(schema, fmt.Sprintf(`PRAGMA user_version = %d;`, dbSchemaVersion))
}

// quickReachItemSchema holds the groups/items tables and their indexes.
func quickReachItemSchema() []string {
	return []string{
		`CREATE TABLE IF NOT EXISTS quick_reach_groups (
			id TEXT PRIMARY KEY,
			name TEXT NOT NULL,
			icon TEXT NOT NULL DEFAULT 'i-mdi-folder-outline',
			color TEXT NOT NULL DEFAULT 'default',
			collapsed INTEGER NOT NULL DEFAULT 0,
			sort_order INTEGER NOT NULL DEFAULT 0,
			project_key TEXT NOT NULL DEFAULT '',
			created_at TEXT NOT NULL,
			updated_at TEXT NOT NULL
		);`,
		`CREATE TABLE IF NOT EXISTS quick_reach_items (
			id TEXT PRIMARY KEY,
			label TEXT NOT NULL,
			kind TEXT NOT NULL,
			target TEXT NOT NULL,
			args TEXT NOT NULL DEFAULT '',
			working_dir TEXT NOT NULL DEFAULT '',
			open_with TEXT NOT NULL DEFAULT 'default',
			group_id TEXT NOT NULL DEFAULT '',
			stack_id TEXT NOT NULL DEFAULT '',
			project_key TEXT NOT NULL DEFAULT '',
			icon TEXT NOT NULL DEFAULT '',
			color TEXT NOT NULL DEFAULT 'default',
			pinned_to_rail INTEGER NOT NULL DEFAULT 0,
			sort_order INTEGER NOT NULL DEFAULT 0,
			use_count INTEGER NOT NULL DEFAULT 0,
			last_used_at TEXT NOT NULL DEFAULT '',
			created_at TEXT NOT NULL,
			updated_at TEXT NOT NULL
		);`,
		`CREATE INDEX IF NOT EXISTS idx_qr_items_group ON quick_reach_items(group_id, sort_order);`,
		`CREATE INDEX IF NOT EXISTS idx_qr_items_project ON quick_reach_items(project_key);`,
	}
}

// quickReachLauncherSchema holds the stacks/actions/variables/tools/runs/logs tables.
func quickReachLauncherSchema() []string {
	return []string{
		`CREATE TABLE IF NOT EXISTS launcher_stacks (
			id TEXT PRIMARY KEY,
			name TEXT NOT NULL,
			description TEXT NOT NULL DEFAULT '',
			icon TEXT NOT NULL DEFAULT 'i-mdi-layers-outline',
			color TEXT NOT NULL DEFAULT 'accent',
			project_key TEXT NOT NULL DEFAULT '',
			sort_order INTEGER NOT NULL DEFAULT 0,
			created_at TEXT NOT NULL,
			updated_at TEXT NOT NULL
		);`,
		`CREATE TABLE IF NOT EXISTS launcher_actions (
			id TEXT PRIMARY KEY,
			stack_id TEXT NOT NULL,
			name TEXT NOT NULL,
			action_type TEXT NOT NULL,
			config_json TEXT NOT NULL DEFAULT '{}',
			dependencies_json TEXT NOT NULL DEFAULT '[]',
			timeout_seconds INTEGER NOT NULL DEFAULT 0,
			detached INTEGER NOT NULL DEFAULT 1,
			track_process INTEGER NOT NULL DEFAULT 0,
			auto_launch INTEGER NOT NULL DEFAULT 1,
			os_overrides_json TEXT NOT NULL DEFAULT '{}',
			sort_order INTEGER NOT NULL DEFAULT 0,
			created_at TEXT NOT NULL,
			updated_at TEXT NOT NULL,
			FOREIGN KEY(stack_id) REFERENCES launcher_stacks(id) ON DELETE CASCADE
		);`,
		`CREATE INDEX IF NOT EXISTS idx_launcher_actions_stack ON launcher_actions(stack_id, sort_order);`,
		`CREATE TABLE IF NOT EXISTS launcher_variables (
			id TEXT PRIMARY KEY,
			stack_id TEXT NOT NULL DEFAULT '',
			var_key TEXT NOT NULL,
			var_value TEXT NOT NULL DEFAULT '',
			is_secret INTEGER NOT NULL DEFAULT 0,
			enabled INTEGER NOT NULL DEFAULT 1,
			created_at TEXT NOT NULL,
			updated_at TEXT NOT NULL,
			UNIQUE(stack_id, var_key)
		);`,
		`CREATE TABLE IF NOT EXISTS launcher_tools (
			id TEXT PRIMARY KEY,
			name TEXT NOT NULL,
			description TEXT NOT NULL DEFAULT '',
			icon TEXT NOT NULL DEFAULT 'i-mdi-wrench-outline',
			enabled INTEGER NOT NULL DEFAULT 1,
			tool_type TEXT NOT NULL DEFAULT 'cli',
			template TEXT NOT NULL,
			placeholders_json TEXT NOT NULL DEFAULT '[]',
			category TEXT NOT NULL DEFAULT 'Editor',
			created_at TEXT NOT NULL,
			updated_at TEXT NOT NULL
		);`,
		`CREATE TABLE IF NOT EXISTS launcher_runs (
			id TEXT PRIMARY KEY,
			stack_id TEXT NOT NULL,
			action_id TEXT NOT NULL DEFAULT '',
			status TEXT NOT NULL,
			pid INTEGER NOT NULL DEFAULT 0,
			started_at TEXT NOT NULL,
			completed_at TEXT NOT NULL DEFAULT '',
			exit_code INTEGER,
			error_message TEXT NOT NULL DEFAULT '',
			created_at TEXT NOT NULL
		);`,
		`CREATE INDEX IF NOT EXISTS idx_launcher_runs_stack ON launcher_runs(stack_id, created_at DESC);`,
		`CREATE TABLE IF NOT EXISTS launcher_logs (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			run_id TEXT NOT NULL,
			stack_id TEXT NOT NULL,
			action_id TEXT NOT NULL DEFAULT '',
			level TEXT NOT NULL DEFAULT 'info',
			message TEXT NOT NULL,
			timestamp TEXT NOT NULL
		);`,
		`CREATE INDEX IF NOT EXISTS idx_launcher_logs_run ON launcher_logs(run_id, id);`,
	}
}

// quickReachPrefsSchema holds the prefs and icon-cache tables.
func quickReachPrefsSchema() []string {
	return []string{
		`CREATE TABLE IF NOT EXISTS quick_reach_prefs (
			key TEXT PRIMARY KEY,
			value_json TEXT NOT NULL,
			updated_at TEXT NOT NULL
		);`,
		`CREATE TABLE IF NOT EXISTS quick_reach_icon_cache (
			cache_key TEXT PRIMARY KEY,
			mod_key TEXT NOT NULL DEFAULT '',
			data_url TEXT NOT NULL,
			updated_at TEXT NOT NULL
		);`,
	}
}

func defaultPrefs() Prefs {
	return Prefs{
		SortMode:            "manual",
		GroupMode:           "custom",
		ScopeFilter:         "all",
		PanelTab:            "shortcuts",
		DropCollapsed:       false,
		QuickReachCollapsed: false,
		SidebarSplitRatio:   []int{50, 50},
		ExtraPathDirs:       []string{},
		LogRetentionDays:    14,
	}
}

func (s *Store) ensureSeedDefaults(ctx context.Context) error {
	var count int
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM launcher_tools`).Scan(&count); err != nil {
		return err
	}
	if count == 0 {
		now := nowISO()
		seeds := []Tool{
			{
				ID:          "tool-vscode",
				Name:        "VS Code",
				Description: "Open folder or file in Visual Studio Code",
				Icon:        "i-mdi-microsoft-visual-studio-code",
				Enabled:     true,
				ToolType:    "cli",
				Template:    "code",
				PlaceholdersJSON: `[{"name":"target","description":"Folder or file path",` +
					`"required":true,"type":"path","default":"${REPO_PATH}"}]`,
				Category:  "Editor",
				CreatedAt: now,
				UpdatedAt: now,
			},
			{
				ID:          "tool-cursor",
				Name:        "Cursor",
				Description: "Open workspace in Cursor editor",
				Icon:        "i-mdi-cursor-default-click-outline",
				Enabled:     true,
				ToolType:    "cli",
				Template:    "cursor",
				PlaceholdersJSON: `[{"name":"target","description":"Folder or file path",` +
					`"required":true,"type":"path","default":"${REPO_PATH}"}]`,
				Category:  "Editor",
				CreatedAt: now,
				UpdatedAt: now,
			},
			{
				ID:               "tool-terminal-cmd",
				Name:             "Shell Command",
				Description:      "Run a custom command or script with variables",
				Icon:             "i-mdi-console",
				Enabled:          true,
				ToolType:         "cli",
				Template:         "",
				PlaceholdersJSON: `[]`,
				Category:         "Shell",
				CreatedAt:        now,
				UpdatedAt:        now,
			},
		}
		for _, tool := range seeds {
			if _, err := s.UpsertTool(ctx, tool); err != nil {
				return err
			}
		}
	}

	var prefsCount int
	if err := s.db.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM quick_reach_prefs WHERE key = 'ui'`).Scan(&prefsCount); err != nil {
		return err
	}
	if prefsCount == 0 {
		raw, err := json.Marshal(defaultPrefs())
		if err != nil {
			return err
		}
		_, err = s.db.ExecContext(
			ctx,
			`INSERT OR IGNORE INTO quick_reach_prefs(key, value_json, updated_at) VALUES ('ui', ?, ?)`,
			string(raw),
			nowISO(),
		)
		return err
	}
	return nil
}

func boolToInt(v bool) int {
	if v {
		return 1
	}
	return 0
}
