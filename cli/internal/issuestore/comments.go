package issuestore

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/ur-wesley/fabrik/cli/internal/store"
)

func normalizeAssigneeType(t string) string {
	v := strings.ToLower(strings.TrimSpace(t))
	switch v {
	case "", "human", "agent", "squad":
		return v
	default:
		return "human"
	}
}

// Assign sets assignee + assignee_type on an issue.
func (s *Store) Assign(ctx context.Context, id, assigneeType, assigneeID, by string) (Issue, error) {
	if err := validateIssueID(id); err != nil {
		return Issue{}, err
	}
	assigneeID = strings.TrimSpace(assigneeID)
	assigneeType = normalizeAssigneeType(assigneeType)
	if assigneeID == "" {
		assigneeType = ""
	}
	if assigneeID != "" {
		if err := validateAssignee(assigneeID); err != nil {
			return Issue{}, err
		}
	}
	cur, err := s.Get(ctx, id)
	if err != nil {
		return Issue{}, err
	}
	_ = cur
	_ = by
	ts := nowRFC3339()
	var aval sql.NullString
	if assigneeID != "" {
		aval = sql.NullString{String: assigneeID, Valid: true}
	}
	if _, err := s.DB.ExecContext(ctx,
		`UPDATE issues SET assignee = ?, assignee_type = ?, updated_at = ? WHERE id = ?`,
		aval, assigneeType, ts, id); err != nil {
		return Issue{}, err
	}
	if err := s.Commit(ctx, fmt.Sprintf("issue assign %s", id)); err != nil {
		return Issue{}, err
	}
	return s.Get(ctx, id)
}

func encodeMentions(ms []string) string {
	if len(ms) == 0 {
		return "[]"
	}
	b, err := json.Marshal(ms)
	if err != nil {
		return "[]"
	}
	return string(b)
}

func decodeMentions(raw string) []string {
	raw = strings.TrimSpace(raw)
	if raw == "" || raw == "[]" || raw == "null" {
		return nil
	}
	var out []string
	if err := json.Unmarshal([]byte(raw), &out); err != nil {
		return nil
	}
	return out
}

// AddComment appends a threaded comment to an issue.
func (s *Store) AddComment(ctx context.Context, issueID string, in CommentInput) (Comment, error) {
	if err := validateIssueID(issueID); err != nil {
		return Comment{}, err
	}
	body := strings.TrimSpace(in.Body)
	if body == "" {
		return Comment{}, fmt.Errorf("fabrik: comment body is required")
	}
	if _, err := s.Get(ctx, issueID); err != nil {
		return Comment{}, err
	}
	id, err := store.NewHashID("c-")
	if err != nil {
		return Comment{}, err
	}
	ts := nowRFC3339()
	authorType := strings.ToLower(strings.TrimSpace(in.AuthorType))
	if authorType == "" {
		authorType = "human"
	}
	isNote := 0
	if in.IsNote {
		isNote = 1
	}
	if _, err := s.DB.ExecContext(ctx, `
		INSERT INTO issue_comments (id, issue_id, thread_id, author_type, author_id, author_name,
			body, is_note, source_run_id, mentions_json, delivery_mode, steer_status, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, '', '', ?)`,
		id, issueID, strings.TrimSpace(in.ThreadID), authorType,
		strings.TrimSpace(in.AuthorID), strings.TrimSpace(in.AuthorName),
		body, isNote, strings.TrimSpace(in.SourceRunID), encodeMentions(in.Mentions), ts); err != nil {
		// Table may not exist on old DBs (pre-005): fall back to legacy notes for compat.
		if strings.Contains(err.Error(), "no such table") {
			return s.insertLegacyNote(ctx, issueID, body, ts, in)
		}
		return Comment{}, err
	}
	if _, err := s.DB.ExecContext(ctx, `UPDATE issues SET updated_at = ? WHERE id = ?`, ts, issueID); err != nil {
		return Comment{}, err
	}
	if err := s.Commit(ctx, fmt.Sprintf("issue comment %s", issueID)); err != nil {
		return Comment{}, err
	}
	return Comment{ID: id, IssueID: issueID, ThreadID: strings.TrimSpace(in.ThreadID),
		AuthorType: authorType, AuthorID: strings.TrimSpace(in.AuthorID),
		AuthorName: strings.TrimSpace(in.AuthorName), Body: body, IsNote: in.IsNote,
		SourceRunID: strings.TrimSpace(in.SourceRunID), Mentions: in.Mentions, CreatedAt: ts}, nil
}

// insertLegacyNote stores a comment as a note on a pre-005 database that has no
// issue_comments table yet.
func (s *Store) insertLegacyNote(
	ctx context.Context, issueID, body, ts string, in CommentInput,
) (Comment, error) {
	nid, err := s.insertNoteTx(ctx, issueID, body, ts)
	if err != nil {
		return Comment{}, err
	}
	if cerr := s.Commit(ctx, fmt.Sprintf("issue comment %s", issueID)); cerr != nil {
		return Comment{}, cerr
	}
	return Comment{
		ID: nid, IssueID: issueID, Body: body, IsNote: in.IsNote,
		CreatedAt: ts, Mentions: in.Mentions,
	}, nil
}

// UpdateCommentSteerStatus sets steer_status on a comment.
func (s *Store) UpdateCommentSteerStatus(ctx context.Context, commentID, status string) error {
	status = strings.TrimSpace(status)
	if strings.TrimSpace(commentID) == "" {
		return fmt.Errorf("fabrik: comment id is required")
	}
	_, err := s.DB.ExecContext(ctx,
		`UPDATE issue_comments SET steer_status = ? WHERE id = ?`,
		status, strings.TrimSpace(commentID))
	return err
}

// ListComments returns comments for one issue in creation order.
func (s *Store) ListComments(ctx context.Context, issueID string) ([]Comment, error) {
	rows, err := s.DB.QueryContext(ctx, `
		SELECT id, issue_id, thread_id, author_type, author_id, author_name, body, is_note,
			source_run_id, mentions_json, delivery_mode, steer_status, created_at
		FROM issue_comments WHERE issue_id = ? ORDER BY created_at ASC, id ASC`, issueID)
	if err != nil {
		if strings.Contains(err.Error(), "no such table") {
			notes, nerr := s.loadNotes(ctx, issueID)
			if nerr != nil {
				return nil, nerr
			}
			out := make([]Comment, 0, len(notes))
			for _, n := range notes {
				out = append(out, Comment{ID: n.ID, IssueID: issueID, Body: n.Body, CreatedAt: n.CreatedAt})
			}
			return out, nil
		}
		return nil, err
	}
	defer closeQuiet(rows)
	var out []Comment
	for rows.Next() {
		var c Comment
		var isNote int
		var mentionsRaw string
		if serr := rows.Scan(&c.ID, &c.IssueID, &c.ThreadID, &c.AuthorType, &c.AuthorID,
			&c.AuthorName, &c.Body, &isNote, &c.SourceRunID, &mentionsRaw,
			&c.DeliveryMode, &c.SteerStatus, &c.CreatedAt); serr != nil {
			return nil, serr
		}
		c.IsNote = isNote != 0
		c.Mentions = decodeMentions(mentionsRaw)
		out = append(out, c)
	}
	if out == nil {
		out = []Comment{}
	}
	return out, rows.Err()
}
