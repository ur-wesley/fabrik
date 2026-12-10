package canvasstore

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/ur-wesley/fabrik/cli/internal/store"
)

// Handoff modes for canvas_squads.handoff_mode.
const (
	SquadHandoffLeader = "leader"
	SquadHandoffDirect = "direct"
)

// Member types for canvas_squad_members.member_type.
const (
	SquadMemberAgent = "agent"
	SquadMemberHuman = "human"
)

// Activity verdicts for canvas_squad_activity.verdict.
const (
	SquadActivityAction    = "action"
	SquadActivityNoAction  = "no_action"
	SquadActivityFailed    = "failed"
	SquadActivityEscalated = "escalated"
	SquadActivityHandoff   = "handoff"
)

// Squad is one delivery squad stored in canvas_squads.
type Squad struct {
	ID           string `json:"id"`
	Slug         string `json:"slug"`
	Name         string `json:"name"`
	Description  string `json:"description"`
	LeaderID     string `json:"leader_id"`
	Instructions string `json:"instructions"`
	HandoffMode  string `json:"handoff_mode"`
	ArchivedAt   string `json:"archived_at,omitempty"`
	CreatedAt    string `json:"created_at"`
	UpdatedAt    string `json:"updated_at"`
}

// SquadInput carries create/update fields for a squad.
type SquadInput struct {
	Slug         string
	Name         string
	Description  string
	LeaderID     string
	Instructions string
	HandoffMode  string
}

// SquadMember is one row of canvas_squad_members.
type SquadMember struct {
	ID         string `json:"id"`
	SquadID    string `json:"squad_id"`
	MemberType string `json:"member_type"`
	MemberID   string `json:"member_id"`
	Role       string `json:"role"`
}

// SquadActivity is one row of canvas_squad_activity.
type SquadActivity struct { //nolint:govet // fieldalignment: persisted row shape; order is documented.
	ID           string `json:"id"`
	SquadID      string `json:"squad_id"`
	IssueID      string `json:"issue_id"`
	RepoPath     string `json:"repo_path"`
	RunID        string `json:"run_id"`
	Verdict      string `json:"verdict"`
	Reason       string `json:"reason"`
	FromMemberID string `json:"from_member_id"`
	ToMemberID   string `json:"to_member_id"`
	Round        int    `json:"round"`
	CreatedAt    string `json:"created_at"`
}

// SquadActivityInput carries fields for RecordSquadActivity.
type SquadActivityInput struct {
	SquadID      string
	IssueID      string
	RepoPath     string
	RunID        string
	Verdict      string
	Reason       string
	FromMemberID string
	ToMemberID   string
	Round        int
}

func normalizeSquadSlug(s string) (string, error) {
	v := strings.ToLower(strings.TrimSpace(s))
	if v == "" {
		return "", errors.New("fabrik: squad slug is required")
	}
	for _, r := range v {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '-' || r == '_' {
			continue
		}
		return "", fmt.Errorf("fabrik: invalid squad slug %q (want [a-z0-9-_])", s)
	}
	return v, nil
}

func normalizeHandoffMode(s string) (string, error) {
	v := strings.ToLower(strings.TrimSpace(s))
	if v == "" {
		return SquadHandoffLeader, nil
	}
	switch v {
	case SquadHandoffLeader, SquadHandoffDirect:
		return v, nil
	default:
		return "", fmt.Errorf("fabrik: invalid handoff mode %q (want leader|direct)", s)
	}
}

func normalizeMemberType(s string) (string, error) {
	v := strings.ToLower(strings.TrimSpace(s))
	switch v {
	case SquadMemberAgent, SquadMemberHuman:
		return v, nil
	default:
		return "", fmt.Errorf("fabrik: invalid member type %q (want agent|human)", s)
	}
}

func normalizeVerdict(s string) (string, error) {
	v := strings.ToLower(strings.TrimSpace(s))
	if v == "" {
		return SquadActivityAction, nil
	}
	switch v {
	case SquadActivityAction, SquadActivityNoAction, SquadActivityFailed, SquadActivityEscalated, SquadActivityHandoff:
		return v, nil
	default:
		return "", fmt.Errorf("fabrik: invalid squad activity verdict %q", s)
	}
}

func scanSquadRow(row *sql.Row) (Squad, error) {
	var s Squad
	if err := row.Scan(&s.ID, &s.Slug, &s.Name, &s.Description, &s.LeaderID,
		&s.Instructions, &s.HandoffMode, &s.ArchivedAt, &s.CreatedAt, &s.UpdatedAt); err != nil {
		return Squad{}, err
	}
	return s, nil
}

func scanSquadRows(rows *sql.Rows) ([]Squad, error) {
	defer closeQuiet(rows)
	var out []Squad
	for rows.Next() {
		var s Squad
		if err := rows.Scan(&s.ID, &s.Slug, &s.Name, &s.Description, &s.LeaderID,
			&s.Instructions, &s.HandoffMode, &s.ArchivedAt, &s.CreatedAt, &s.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

// ensureSquadMember adds (squad_id, member_type, member_id) when missing.
func ensureSquadMemberTx(ctx context.Context, tx *sql.Tx, squadID, memberType, memberID, role string) error {
	mid, err := store.NewHashID("csm-")
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `
		INSERT INTO canvas_squad_members (id, squad_id, member_type, member_id, role)
		SELECT ?, ?, ?, ?, ? WHERE NOT EXISTS (
		  SELECT 1 FROM canvas_squad_members WHERE squad_id = ? AND member_type = ? AND member_id = ?)`,
		mid, squadID, memberType, memberID, role, squadID, memberType, memberID)
	return err
}

func ensureAgentMemberTx(ctx context.Context, tx *sql.Tx, squadID, agentID string) error {
	return ensureSquadMemberTx(ctx, tx, squadID, SquadMemberAgent, agentID, "")
}

// CreateSquad inserts a squad; when LeaderID is set the leader is auto-added
// as an agent member and must reference an existing agent profile.
func CreateSquad(ctx context.Context, in SquadInput) (Squad, error) {
	slug, err := normalizeSquadSlug(in.Slug)
	if err != nil {
		return Squad{}, err
	}
	mode, err := normalizeHandoffMode(in.HandoffMode)
	if err != nil {
		return Squad{}, err
	}
	leaderID := strings.TrimSpace(in.LeaderID)
	if leaderID != "" {
		if _, gerr := GetAgent(ctx, leaderID); gerr != nil {
			// Accept slugs too.
			lead, serr := GetAgentBySlug(ctx, leaderID)
			if serr != nil {
				return Squad{}, fmt.Errorf("fabrik: squad leader %q not found", in.LeaderID)
			}
			leaderID = lead.ID
		}
	}
	id, err := store.NewHashID("csq-")
	if err != nil {
		return Squad{}, err
	}
	ts := nowRFC3339()
	db, err := ensureDB(ctx)
	if err != nil {
		return Squad{}, err
	}
	defer releaseDB(db)
	tx, cleanup, err := beginWriteTx(ctx, db)
	if err != nil {
		return Squad{}, err
	}
	defer cleanup()
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO canvas_squads (id, slug, name, description, leader_id, instructions, handoff_mode,
			archived_at, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, '', ?, ?)`,
		id, slug, strings.TrimSpace(in.Name), strings.TrimSpace(in.Description),
		leaderID, in.Instructions, mode, ts, ts); err != nil {
		return Squad{}, err
	}
	if leaderID != "" {
		if err := ensureAgentMemberTx(ctx, tx, id, leaderID); err != nil {
			return Squad{}, err
		}
	}
	if err := commitWriteTx(tx, cleanup); err != nil {
		return Squad{}, err
	}
	return GetSquad(ctx, id)
}

// GetSquad fetches a squad by id.
func GetSquad(ctx context.Context, id string) (Squad, error) {
	id = strings.TrimSpace(id)
	if id == "" {
		return Squad{}, errors.New("fabrik: squad id is required")
	}
	db, err := ensureDB(ctx)
	if err != nil {
		return Squad{}, err
	}
	defer releaseDB(db)
	s, err := scanSquadRow(db.QueryRowContext(ctx, `
		SELECT id, slug, name, description, leader_id, instructions, handoff_mode, archived_at, created_at, updated_at
		FROM canvas_squads WHERE id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return Squad{}, fmt.Errorf("fabrik: squad %s not found", id)
	}
	return s, err
}

// GetSquadBySlug fetches a squad by slug.
func GetSquadBySlug(ctx context.Context, slug string) (Squad, error) {
	slug = strings.ToLower(strings.TrimSpace(slug))
	if slug == "" {
		return Squad{}, errors.New("fabrik: squad slug is required")
	}
	db, err := ensureDB(ctx)
	if err != nil {
		return Squad{}, err
	}
	defer releaseDB(db)
	s, err := scanSquadRow(db.QueryRowContext(ctx, `
		SELECT id, slug, name, description, leader_id, instructions, handoff_mode, archived_at, created_at, updated_at
		FROM canvas_squads WHERE slug = ?`, slug))
	if errors.Is(err, sql.ErrNoRows) {
		return Squad{}, fmt.Errorf("fabrik: squad %q not found", slug)
	}
	return s, err
}

// ListSquads returns squads ordered by slug; includeArchived adds archived rows.
func ListSquads(ctx context.Context, includeArchived bool) ([]Squad, error) {
	db, err := ensureDB(ctx)
	if err != nil {
		return nil, err
	}
	defer releaseDB(db)
	q := `
		SELECT id, slug, name, description, leader_id, instructions, handoff_mode, archived_at, created_at, updated_at
		FROM canvas_squads`
	if !includeArchived {
		q += ` WHERE archived_at = ''`
	}
	q += ` ORDER BY slug`
	rows, err := db.QueryContext(ctx, q)
	if err != nil {
		return nil, err
	}
	out, err := scanSquadRows(rows)
	if err != nil {
		return nil, err
	}
	if out == nil {
		out = []Squad{}
	}
	return out, nil
}

// UpdateSquad replaces mutable fields (slug immutable; leader via SetSquadLeader).
func UpdateSquad(ctx context.Context, id string, in SquadInput) (Squad, error) {
	id = strings.TrimSpace(id)
	if id == "" {
		return Squad{}, errors.New("fabrik: squad id is required")
	}
	existing, err := GetSquad(ctx, id)
	if err != nil {
		return Squad{}, err
	}
	mode := existing.HandoffMode
	if strings.TrimSpace(in.HandoffMode) != "" {
		if mode, err = normalizeHandoffMode(in.HandoffMode); err != nil {
			return Squad{}, err
		}
	}
	name := orDefault(strings.TrimSpace(in.Name), existing.Name)
	description := in.Description
	if in.Description == "" {
		description = existing.Description
	}
	instructions := in.Instructions
	if in.Instructions == "" {
		instructions = existing.Instructions
	}
	db, err := ensureDB(ctx)
	if err != nil {
		return Squad{}, err
	}
	defer releaseDB(db)
	ts := nowRFC3339()
	if _, err := execWrite(ctx, db, `
		UPDATE canvas_squads SET name = ?, description = ?, instructions = ?, handoff_mode = ?, updated_at = ? WHERE id = ?`,
		name, description, instructions, mode, ts, id); err != nil {
		return Squad{}, err
	}
	return GetSquad(ctx, id)
}

// SetSquadLeader reassigns the squad lead and auto-adds the new leader as a member.
func SetSquadLeader(ctx context.Context, squadID, newLeaderID string) (Squad, error) {
	squadID = strings.TrimSpace(squadID)
	newLeaderID = strings.TrimSpace(newLeaderID)
	if squadID == "" || newLeaderID == "" {
		return Squad{}, errors.New("fabrik: squad id and new leader id are required")
	}
	lead, err := GetAgent(ctx, newLeaderID)
	if err != nil {
		if bySlug, serr := GetAgentBySlug(ctx, newLeaderID); serr == nil {
			lead = bySlug
		} else {
			return Squad{}, fmt.Errorf("fabrik: squad leader %q not found", newLeaderID)
		}
	}
	if strings.TrimSpace(lead.ArchivedAt) != "" {
		return Squad{}, fmt.Errorf("fabrik: cannot set archived agent %q as squad lead", lead.Slug)
	}
	if _, err4 := GetSquad(ctx, squadID); err4 != nil {
		return Squad{}, err4
	}
	db, err := ensureDB(ctx)
	if err != nil {
		return Squad{}, err
	}
	defer releaseDB(db)
	tx, cleanup, err := beginWriteTx(ctx, db)
	if err != nil {
		return Squad{}, err
	}
	defer cleanup()
	ts := nowRFC3339()
	if _, err := tx.ExecContext(ctx, `UPDATE canvas_squads SET leader_id = ?, updated_at = ? WHERE id = ?`,
		lead.ID, ts, squadID); err != nil {
		return Squad{}, err
	}
	if err := ensureAgentMemberTx(ctx, tx, squadID, lead.ID); err != nil {
		return Squad{}, err
	}
	if err := commitWriteTx(tx, cleanup); err != nil {
		return Squad{}, err
	}
	return GetSquad(ctx, squadID)
}

// ArchiveSquad marks a squad archived and returns the squad with its former
// leader_id preserved; activity history is kept intact.
func ArchiveSquad(ctx context.Context, id string) (Squad, error) {
	id = strings.TrimSpace(id)
	if id == "" {
		return Squad{}, errors.New("fabrik: squad id is required")
	}
	existing, err := GetSquad(ctx, id)
	if err != nil {
		return Squad{}, err
	}
	db, err := ensureDB(ctx)
	if err != nil {
		return Squad{}, err
	}
	defer releaseDB(db)
	ts := nowRFC3339()
	if _, err4 := execWrite(ctx, db, `UPDATE canvas_squads SET archived_at = ?, updated_at = ? WHERE id = ?`,
		ts, ts, id); err4 != nil {
		return Squad{}, err4
	}
	archived, err := GetSquad(ctx, id)
	if err != nil {
		return Squad{}, err
	}
	// Preserve former leader id explicitly (no leader wipe on archive).
	if archived.LeaderID == "" {
		archived.LeaderID = existing.LeaderID
	}
	return archived, nil
}

// AddSquadMember adds a member row to a squad.
func AddSquadMember(ctx context.Context, squadID, memberType, memberID, role string) (SquadMember, error) {
	squadID = strings.TrimSpace(squadID)
	memberID = strings.TrimSpace(memberID)
	if squadID == "" || memberID == "" {
		return SquadMember{}, errors.New("fabrik: squad id and member id are required")
	}
	mt, err := normalizeMemberType(memberType)
	if err != nil {
		return SquadMember{}, err
	}
	if _, err4 := GetSquad(ctx, squadID); err4 != nil {
		return SquadMember{}, err4
	}
	if mt == SquadMemberAgent {
		if _, gerr := GetAgent(ctx, memberID); gerr != nil {
			if bySlug, serr := GetAgentBySlug(ctx, memberID); serr == nil {
				memberID = bySlug.ID
			} else {
				return SquadMember{}, fmt.Errorf("fabrik: member agent %q not found", memberID)
			}
		}
	}
	id, err := store.NewHashID("csm-")
	if err != nil {
		return SquadMember{}, err
	}
	db, err := ensureDB(ctx)
	if err != nil {
		return SquadMember{}, err
	}
	defer releaseDB(db)
	if _, err4 := execWrite(ctx, db, `
		INSERT INTO canvas_squad_members (id, squad_id, member_type, member_id, role)
		VALUES (?, ?, ?, ?, ?)
		ON CONFLICT(squad_id, member_type, member_id) DO UPDATE SET role = excluded.role`,
		id, squadID, mt, memberID, strings.TrimSpace(role)); err4 != nil {
		return SquadMember{}, err4
	}
	var out SquadMember
	err = db.QueryRowContext(ctx, `
		SELECT id, squad_id, member_type, member_id, role
		FROM canvas_squad_members WHERE squad_id = ? AND member_type = ? AND member_id = ?`,
		squadID, mt, memberID).Scan(&out.ID, &out.SquadID, &out.MemberType, &out.MemberID, &out.Role)
	return out, err
}

// resolveSquadMemberID maps an agent id-or-slug to its stored id and refuses to
// drop the squad lead, which would leave the squad unroutable.
func resolveSquadMemberID(ctx context.Context, sq Squad, memberID string) (string, error) {
	resolved := memberID
	if _, gerr := GetAgent(ctx, memberID); gerr != nil {
		if bySlug, serr := GetAgentBySlug(ctx, memberID); serr == nil {
			resolved = bySlug.ID
		}
	}
	// Match raw and resolved ids: either spelling may be the stored lead id.
	if sq.LeaderID != "" && (resolved == sq.LeaderID || memberID == sq.LeaderID) {
		return "", fmt.Errorf("fabrik: cannot remove squad leader %q (reassign the squad's lead first)", memberID)
	}
	return resolved, nil
}

// RemoveSquadMember removes a member; removing the current leader is rejected
// until the lead is reassigned.
func RemoveSquadMember(ctx context.Context, squadID, memberType, memberID string) error {
	squadID = strings.TrimSpace(squadID)
	memberID = strings.TrimSpace(memberID)
	if squadID == "" || memberID == "" {
		return errors.New("fabrik: squad id and member id are required")
	}
	mt, err := normalizeMemberType(memberType)
	if err != nil {
		return err
	}
	sq, err := GetSquad(ctx, squadID)
	if err != nil {
		return err
	}
	resolveID := memberID
	if mt == SquadMemberAgent {
		resolved, rerr := resolveSquadMemberID(ctx, sq, memberID)
		if rerr != nil {
			return rerr
		}
		resolveID = resolved
	}
	db, err := ensureDB(ctx)
	if err != nil {
		return err
	}
	defer releaseDB(db)
	candidates := []string{memberID}
	if resolveID != memberID {
		candidates = append(candidates, resolveID)
	}
	for _, cand := range candidates {
		res, err := execWrite(ctx, db, `
			DELETE FROM canvas_squad_members WHERE squad_id = ? AND member_type = ? AND member_id = ?`,
			squadID, mt, cand)
		if err != nil {
			return err
		}
		n, nerr := res.RowsAffected()
		if nerr != nil {
			return nerr
		}
		if n > 0 {
			return nil
		}
	}
	return fmt.Errorf("fabrik: squad member %q not found in squad %s", memberID, squadID)
}

// ListSquadMembers returns members of a squad ordered by type then id.
func ListSquadMembers(ctx context.Context, squadID string) ([]SquadMember, error) {
	squadID = strings.TrimSpace(squadID)
	if squadID == "" {
		return nil, errors.New("fabrik: squad id is required")
	}
	db, err := ensureDB(ctx)
	if err != nil {
		return nil, err
	}
	defer releaseDB(db)
	rows, err := db.QueryContext(ctx, `
		SELECT id, squad_id, member_type, member_id, role
		FROM canvas_squad_members WHERE squad_id = ? ORDER BY member_type, member_id`,
		squadID)
	if err != nil {
		return nil, err
	}
	defer closeQuiet(rows)
	var out []SquadMember
	for rows.Next() {
		var m SquadMember
		if err := rows.Scan(&m.ID, &m.SquadID, &m.MemberType, &m.MemberID, &m.Role); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	if out == nil {
		out = []SquadMember{}
	}
	return out, rows.Err()
}

// RecordSquadActivity appends a verdict row for a squad.
func RecordSquadActivity(ctx context.Context, in SquadActivityInput) (SquadActivity, error) {
	squadID := strings.TrimSpace(in.SquadID)
	if squadID == "" {
		return SquadActivity{}, errors.New("fabrik: squad id is required")
	}
	verdict, verr := normalizeVerdict(in.Verdict)
	if verr != nil {
		return SquadActivity{}, verr
	}
	if _, gerr := GetSquad(ctx, squadID); gerr != nil {
		return SquadActivity{}, gerr
	}
	id, herr := store.NewHashID("csa-")
	if herr != nil {
		return SquadActivity{}, herr
	}
	ts := nowRFC3339()
	db, err := ensureDB(ctx)
	if err != nil {
		return SquadActivity{}, err
	}
	defer releaseDB(db)
	if _, xerr := execWrite(ctx, db, `
		INSERT INTO canvas_squad_activity (id, squad_id, issue_id, repo_path, run_id, verdict, reason,
			from_member_id, to_member_id, round, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		id, squadID, strings.TrimSpace(in.IssueID), strings.TrimSpace(in.RepoPath),
		strings.TrimSpace(in.RunID), verdict, in.Reason,
		strings.TrimSpace(in.FromMemberID), strings.TrimSpace(in.ToMemberID), in.Round, ts); xerr != nil {
		return SquadActivity{}, xerr
	}
	var out SquadActivity
	err = db.QueryRowContext(ctx, `
		SELECT id, squad_id, issue_id, repo_path, run_id, verdict, reason, from_member_id, to_member_id, round, created_at
		FROM canvas_squad_activity WHERE id = ?`, id).Scan(
		&out.ID, &out.SquadID, &out.IssueID, &out.RepoPath, &out.RunID, &out.Verdict,
		&out.Reason, &out.FromMemberID, &out.ToMemberID, &out.Round, &out.CreatedAt)
	return out, err
}

// ListSquadActivity returns activity rows for a squad ordered by creation time.
func ListSquadActivity(ctx context.Context, squadID string) ([]SquadActivity, error) {
	squadID = strings.TrimSpace(squadID)
	if squadID == "" {
		return nil, errors.New("fabrik: squad id is required")
	}
	db, err := ensureDB(ctx)
	if err != nil {
		return nil, err
	}
	defer releaseDB(db)
	rows, err := db.QueryContext(ctx, `
		SELECT id, squad_id, issue_id, repo_path, run_id, verdict, reason, from_member_id, to_member_id, round, created_at
		FROM canvas_squad_activity WHERE squad_id = ? ORDER BY created_at, id`, squadID)
	if err != nil {
		return nil, err
	}
	defer closeQuiet(rows)
	var out []SquadActivity
	for rows.Next() {
		var a SquadActivity
		if err := rows.Scan(&a.ID, &a.SquadID, &a.IssueID, &a.RepoPath, &a.RunID,
			&a.Verdict, &a.Reason, &a.FromMemberID, &a.ToMemberID, &a.Round, &a.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	if out == nil {
		out = []SquadActivity{}
	}
	return out, rows.Err()
}

// HasNoActionInRun reports whether the run logged a no_action verdict.
func HasNoActionInRun(ctx context.Context, runID string) (bool, error) {
	runID = strings.TrimSpace(runID)
	if runID == "" {
		return false, errors.New("fabrik: run id is required")
	}
	db, err := ensureDB(ctx)
	if err != nil {
		return false, err
	}
	defer releaseDB(db)
	var n int
	if err := db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM canvas_squad_activity WHERE run_id = ? AND verdict = 'no_action'`, runID).Scan(&n); err != nil {
		return false, err
	}
	return n > 0, nil
}

// CountRecentDirectHandoffs counts handoff verdicts for an issue since a time.
func CountRecentDirectHandoffs(ctx context.Context, repoPath, issueID string, since time.Time) (int, error) {
	db, err := ensureDB(ctx)
	if err != nil {
		return 0, err
	}
	defer releaseDB(db)
	sinceStr := since.UTC().Format(time.RFC3339Nano)
	var n int
	q := `SELECT COUNT(*) FROM canvas_squad_activity WHERE verdict = 'handoff' AND created_at >= ?`
	args := []any{sinceStr}
	if rp := strings.TrimSpace(repoPath); rp != "" {
		q += ` AND repo_path = ?`
		args = append(args, rp)
	}
	if iid := strings.TrimSpace(issueID); iid != "" {
		q += ` AND issue_id = ?`
		args = append(args, iid)
	}
	if err := db.QueryRowContext(ctx, q, args...).Scan(&n); err != nil {
		return 0, err
	}
	return n, nil
}

// CountPairRounds counts handoffs between two members (either direction) for an issue.
func CountPairRounds(ctx context.Context, repoPath, issueID, memberA, memberB string) (int, error) {
	db, err := ensureDB(ctx)
	if err != nil {
		return 0, err
	}
	defer releaseDB(db)
	q := `SELECT COUNT(*) FROM canvas_squad_activity WHERE verdict = 'handoff' AND ((from_member_id = ?
			AND to_member_id = ?) OR (from_member_id = ? AND to_member_id = ?))`
	args := []any{strings.TrimSpace(memberA), strings.TrimSpace(memberB), strings.TrimSpace(memberB),
		strings.TrimSpace(memberA)}
	if rp := strings.TrimSpace(repoPath); rp != "" {
		q += ` AND repo_path = ?`
		args = append(args, rp)
	}
	if iid := strings.TrimSpace(issueID); iid != "" {
		q += ` AND issue_id = ?`
		args = append(args, iid)
	}
	var n int
	if err := db.QueryRowContext(ctx, q, args...).Scan(&n); err != nil {
		return 0, err
	}
	return n, nil
}
