package canvasstore

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"github.com/ur-wesley/fabrik/cli/internal/store"
)

// Notification kinds.
const (
	NotificationKindInputRequired = "inputRequired"
	NotificationKindTaskDone      = "taskDone"
	NotificationKindError         = "error"
	NotificationKindQuota         = "quota"
)

// Notification sources.
const (
	NotificationSourceChat     = "chat"
	NotificationSourceQueue    = "queue"
	NotificationSourceFlow     = "flow"
	NotificationSourceTerminal = "terminal"
)

const maxStoredNotifications = 200

// Notification is a persisted in-app notification entry stored in canvas.db.
type Notification struct {
	ID                string `json:"id"`
	DedupeKey         string `json:"dedupe_key"`
	Kind              string `json:"kind"`
	Source            string `json:"source"`
	Title             string `json:"title"`
	Subtitle          string `json:"subtitle"`
	Body              string `json:"body"`
	RepoPath          string `json:"repo_path"`
	BoardID           string `json:"board_id"`
	Screen            string `json:"screen"`
	SessionID         string `json:"session_id"`
	JobID             string `json:"job_id"`
	RunID             string `json:"run_id"`
	FlowSlug          string `json:"flow_slug"`
	ThoughtID         string `json:"thought_id"`
	IssueID           string `json:"issue_id"`
	TerminalSessionID string `json:"terminal_session_id"`
	ReadAt            string `json:"read_at"`
	ResolvedAt        string `json:"resolved_at"`
	CreatedAt         string `json:"created_at"`
}

// NotificationInput carries fields for inserting a notification.
type NotificationInput struct {
	DedupeKey         string `json:"dedupe_key"`
	Kind              string `json:"kind"`
	Source            string `json:"source"`
	Title             string `json:"title"`
	Subtitle          string `json:"subtitle"`
	Body              string `json:"body"`
	RepoPath          string `json:"repo_path"`
	BoardID           string `json:"board_id"`
	Screen            string `json:"screen"`
	SessionID         string `json:"session_id"`
	JobID             string `json:"job_id"`
	RunID             string `json:"run_id"`
	FlowSlug          string `json:"flow_slug"`
	ThoughtID         string `json:"thought_id"`
	IssueID           string `json:"issue_id"`
	TerminalSessionID string `json:"terminal_session_id"`
	MarkRead          bool   `json:"mark_read"`
}

// NotificationScope identifies a group of notifications to mark read together.
type NotificationScope struct {
	Source            string `json:"source"`
	RepoPath          string `json:"repo_path"`
	SessionID         string `json:"session_id"`
	TerminalSessionID string `json:"terminal_session_id"`
}

func validateNotificationKind(raw string) (string, error) {
	switch strings.TrimSpace(raw) {
	case NotificationKindInputRequired, NotificationKindTaskDone, NotificationKindError, NotificationKindQuota:
		return strings.TrimSpace(raw), nil
	default:
		return "", fmt.Errorf("fabrik: invalid notification kind %q", raw)
	}
}

func validateNotificationSource(raw string) (string, error) {
	switch strings.TrimSpace(raw) {
	case NotificationSourceChat, NotificationSourceQueue, NotificationSourceFlow, NotificationSourceTerminal:
		return strings.TrimSpace(raw), nil
	default:
		return "", fmt.Errorf("fabrik: invalid notification source %q", raw)
	}
}

func normalizeNotificationRepoPath(raw string) string {
	out := strings.ReplaceAll(strings.TrimSpace(raw), `\`, `/`)
	for len(out) > 1 && strings.HasSuffix(out, "/") {
		out = strings.TrimSuffix(out, "/")
	}
	if len(out) >= 2 && out[1] == ':' {
		return strings.ToLower(out)
	}
	return out
}

func scanNotification(scan func(dest ...any) error) (Notification, error) {
	var n Notification
	err := scan(
		&n.ID,
		&n.DedupeKey,
		&n.Kind,
		&n.Source,
		&n.Title,
		&n.Subtitle,
		&n.Body,
		&n.RepoPath,
		&n.BoardID,
		&n.Screen,
		&n.SessionID,
		&n.JobID,
		&n.RunID,
		&n.FlowSlug,
		&n.ThoughtID,
		&n.IssueID,
		&n.TerminalSessionID,
		&n.ReadAt,
		&n.ResolvedAt,
		&n.CreatedAt,
	)
	return n, err
}

const notificationColumns = `id, dedupe_key, kind, source, title, subtitle, body,
	repo_path, board_id, screen, session_id, job_id, run_id, flow_slug,
	thought_id, issue_id, terminal_session_id, read_at, resolved_at, created_at`

func findDedupeNotificationTx(ctx context.Context, tx *sql.Tx, dedupeKey, kind string) (Notification, bool, error) {
	if dedupeKey == "" {
		return Notification{}, false, nil
	}
	query := `SELECT ` + notificationColumns + ` FROM canvas_notifications WHERE dedupe_key = ?`
	if kind == NotificationKindInputRequired {
		query += ` AND resolved_at = ''`
	}
	query += ` ORDER BY created_at DESC LIMIT 1`
	n, err := scanNotification(tx.QueryRowContext(ctx, query, dedupeKey).Scan)
	if errors.Is(err, sql.ErrNoRows) {
		return Notification{}, false, nil
	}
	if err != nil {
		return Notification{}, false, err
	}
	return n, true, nil
}

// CreateNotification inserts a persisted notification, deduplicating by non-empty dedupe_key
// and pruning oldest rows beyond 200 entries.
func CreateNotification(ctx context.Context, in NotificationInput) (Notification, error) {
	kind, err := validateNotificationKind(in.Kind)
	if err != nil {
		return Notification{}, err
	}
	source, err := validateNotificationSource(in.Source)
	if err != nil {
		return Notification{}, err
	}

	dedupeKey := strings.TrimSpace(in.DedupeKey)
	screen := strings.TrimSpace(in.Screen)
	if screen == "" {
		screen = "chats"
	}

	db, err := ensureDB(ctx)
	if err != nil {
		return Notification{}, err
	}
	defer releaseDB(db)

	tx, cleanup, err := beginWriteTx(ctx, db)
	if err != nil {
		return Notification{}, err
	}
	defer cleanup()

	if existing, found, findErr := findDedupeNotificationTx(ctx, tx, dedupeKey, kind); findErr != nil {
		return Notification{}, findErr
	} else if found {
		return existing, commitWriteTx(tx, cleanup)
	}

	id, err := store.NewHashID("cn-")
	if err != nil {
		return Notification{}, err
	}
	now := nowRFC3339()
	readAt := ""
	if in.MarkRead {
		readAt = now
	}

	n := Notification{
		ID:                id,
		DedupeKey:         dedupeKey,
		Kind:              kind,
		Source:            source,
		Title:             strings.TrimSpace(in.Title),
		Subtitle:          strings.TrimSpace(in.Subtitle),
		Body:              strings.TrimSpace(in.Body),
		RepoPath:          strings.TrimSpace(in.RepoPath),
		BoardID:           strings.TrimSpace(in.BoardID),
		Screen:            screen,
		SessionID:         strings.TrimSpace(in.SessionID),
		JobID:             strings.TrimSpace(in.JobID),
		RunID:             strings.TrimSpace(in.RunID),
		FlowSlug:          strings.TrimSpace(in.FlowSlug),
		ThoughtID:         strings.TrimSpace(in.ThoughtID),
		IssueID:           strings.TrimSpace(in.IssueID),
		TerminalSessionID: strings.TrimSpace(in.TerminalSessionID),
		ReadAt:            readAt,
		ResolvedAt:        "",
		CreatedAt:         now,
	}

	if _, err := tx.ExecContext(ctx, `
		INSERT INTO canvas_notifications (
			id, dedupe_key, kind, source, title, subtitle, body,
			repo_path, board_id, screen, session_id, job_id, run_id, flow_slug,
			thought_id, issue_id, terminal_session_id, read_at, resolved_at, created_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		n.ID, n.DedupeKey, n.Kind, n.Source, n.Title, n.Subtitle, n.Body,
		n.RepoPath, n.BoardID, n.Screen, n.SessionID, n.JobID, n.RunID, n.FlowSlug,
		n.ThoughtID, n.IssueID, n.TerminalSessionID, n.ReadAt, n.ResolvedAt, n.CreatedAt,
	); err != nil {
		return Notification{}, err
	}

	if _, err := tx.ExecContext(ctx, `
		DELETE FROM canvas_notifications
		WHERE id NOT IN (
			SELECT id FROM canvas_notifications ORDER BY created_at DESC LIMIT ?
		)`, maxStoredNotifications); err != nil {
		return Notification{}, err
	}

	if err := commitWriteTx(tx, cleanup); err != nil {
		return Notification{}, err
	}
	return n, nil
}

func execNotificationWrite(ctx context.Context, fn func(tx *sql.Tx, now string) error) error {
	db, err := OpenReadOnly(ctx)
	if err != nil || db == nil {
		return err
	}
	defer releaseDB(db)

	tx, cleanup, err := beginWriteTx(ctx, db)
	if err != nil {
		return err
	}
	defer cleanup()

	if err := fn(tx, nowRFC3339()); err != nil {
		return err
	}
	return commitWriteTx(tx, cleanup)
}

// ListNotifications returns newest-first notifications (default 100, capped at 200).
func ListNotifications(ctx context.Context, limit int) ([]Notification, error) {
	if limit <= 0 {
		limit = 100
	}
	if limit > maxStoredNotifications {
		limit = maxStoredNotifications
	}
	db, err := OpenReadOnly(ctx)
	if err != nil {
		return nil, err
	}
	if db == nil {
		return []Notification{}, nil
	}
	defer releaseDB(db)

	rows, err := db.QueryContext(ctx,
		`SELECT `+notificationColumns+` FROM canvas_notifications ORDER BY created_at DESC LIMIT ?`,
		limit,
	)
	if err != nil {
		return nil, err
	}
	defer closeQuiet(rows)

	var out []Notification
	for rows.Next() {
		n, scanErr := scanNotification(rows.Scan)
		if scanErr != nil {
			return nil, scanErr
		}
		out = append(out, n)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if out == nil {
		out = []Notification{}
	}
	return out, nil
}

// CountUnreadNotifications returns the number of persisted notifications that are still unread.
func CountUnreadNotifications(ctx context.Context) (int, error) {
	db, err := OpenReadOnly(ctx)
	if err != nil {
		return 0, err
	}
	if db == nil {
		return 0, nil
	}
	defer releaseDB(db)

	var count int
	if err := db.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM canvas_notifications WHERE read_at = ''`,
	).Scan(&count); err != nil {
		return 0, err
	}
	return count, nil
}

// MarkNotificationRead marks a single notification read.
func MarkNotificationRead(ctx context.Context, id string) error {
	id, err := requireID(id, "notification")
	if err != nil {
		return err
	}
	return execNotificationWrite(ctx, func(tx *sql.Tx, now string) error {
		_, err := tx.ExecContext(ctx,
			`UPDATE canvas_notifications SET read_at = ? WHERE id = ? AND read_at = ''`,
			now, id,
		)
		return err
	})
}

// MarkAllNotificationsRead marks every unread notification as read.
func MarkAllNotificationsRead(ctx context.Context) error {
	return execNotificationWrite(ctx, func(tx *sql.Tx, now string) error {
		_, err := tx.ExecContext(ctx,
			`UPDATE canvas_notifications SET read_at = ? WHERE read_at = ''`,
			now,
		)
		return err
	})
}

// MarkNotificationsReadByScope marks unread notifications matching a session, terminal, or source+repo as read.
func MarkNotificationsReadByScope(ctx context.Context, scope NotificationScope) error {
	sessionID := strings.TrimSpace(scope.SessionID)
	terminalID := strings.TrimSpace(scope.TerminalSessionID)
	source := strings.TrimSpace(scope.Source)
	repoNorm := normalizeNotificationRepoPath(scope.RepoPath)

	if sessionID == "" && terminalID == "" && source == "" {
		return nil
	}

	return execNotificationWrite(ctx, func(tx *sql.Tx, now string) error {
		switch {
		case sessionID != "":
			_, err := tx.ExecContext(ctx,
				`UPDATE canvas_notifications SET read_at = ? WHERE session_id = ? AND read_at = ''`,
				now, sessionID,
			)
			return err
		case terminalID != "":
			_, err := tx.ExecContext(ctx,
				`UPDATE canvas_notifications SET read_at = ? WHERE terminal_session_id = ? AND read_at = ''`,
				now, terminalID,
			)
			return err
		case repoNorm == "":
			_, err := tx.ExecContext(ctx,
				`UPDATE canvas_notifications SET read_at = ? WHERE source = ? AND read_at = ''`,
				now, source,
			)
			return err
		default:
			rows, err := tx.QueryContext(ctx,
				`SELECT id, repo_path FROM canvas_notifications WHERE source = ? AND read_at = ''`,
				source,
			)
			if err != nil {
				return err
			}
			var ids []string
			for rows.Next() {
				var id, rp string
				if scanErr := rows.Scan(&id, &rp); scanErr != nil {
					closeQuiet(rows)
					return scanErr
				}
				if normalizeNotificationRepoPath(rp) == repoNorm {
					ids = append(ids, id)
				}
			}
			if rowsErr := rows.Err(); rowsErr != nil {
				closeQuiet(rows)
				return rowsErr
			}
			closeQuiet(rows)
			for _, id := range ids {
				if _, err := tx.ExecContext(ctx,
					`UPDATE canvas_notifications SET read_at = ? WHERE id = ? AND read_at = ''`,
					now, id,
				); err != nil {
					return err
				}
			}
			return nil
		}
	})
}

// ResolveNotificationByDedupeKey marks matching unresolved notifications as resolved and read.
func ResolveNotificationByDedupeKey(ctx context.Context, dedupeKey string) error {
	key := strings.TrimSpace(dedupeKey)
	if key == "" {
		return nil
	}
	return execNotificationWrite(ctx, func(tx *sql.Tx, now string) error {
		_, err := tx.ExecContext(ctx, `
			UPDATE canvas_notifications
			SET resolved_at = ?,
				read_at = CASE WHEN read_at = '' THEN ? ELSE read_at END
			WHERE dedupe_key = ? AND resolved_at = ''`,
			now, now, key,
		)
		return err
	})
}

// DismissNotification deletes a single notification by id.
func DismissNotification(ctx context.Context, id string) error {
	id, err := requireID(id, "notification")
	if err != nil {
		return err
	}
	return execNotificationWrite(ctx, func(tx *sql.Tx, _ string) error {
		_, err := tx.ExecContext(ctx, `DELETE FROM canvas_notifications WHERE id = ?`, id)
		return err
	})
}

// ClearNotifications deletes all stored notifications.
func ClearNotifications(ctx context.Context) error {
	return execNotificationWrite(ctx, func(tx *sql.Tx, _ string) error {
		_, err := tx.ExecContext(ctx, `DELETE FROM canvas_notifications`)
		return err
	})
}
