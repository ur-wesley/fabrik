package canvasstore

import (
	"context"
	"errors"

	"github.com/ur-wesley/fabrik/cli/internal/ideas"
)

func scanIdeaLink(scan func(dest ...any) error) (ideas.Link, error) {
	var l ideas.Link
	var state, relation string
	if err := scan(&l.AID, &l.BID, &state, &relation, &l.Reason); err != nil {
		return ideas.Link{}, err
	}
	l.State = ideas.LinkState(state)
	l.Relation = ideas.Relation(relation)
	return l, nil
}

func requireIdeaPair(a, b string) (string, string, error) {
	a, err := requireID(a, "idea")
	if err != nil {
		return "", "", err
	}
	b, err = requireID(b, "idea")
	if err != nil {
		return "", "", err
	}
	if a == b {
		return "", "", errors.New("fabrik: an idea cannot link to itself")
	}
	first, second := orderIdeaPair(a, b)
	return first, second, nil
}

// LinkIdeas draws a user link, or accepts the AI suggestion for that pair. An
// accepted suggestion keeps its relation and reason.
func LinkIdeas(ctx context.Context, a, b string) error {
	a, b, err := requireIdeaPair(a, b)
	if err != nil {
		return err
	}
	db, err := ensureDB(ctx)
	if err != nil {
		return err
	}
	defer releaseDB(db)
	tx, cleanup, err := beginWriteTx(ctx, db)
	if err != nil {
		return err
	}
	defer cleanup()
	if err := requireLiveIdeaQ(ctx, tx, a); err != nil {
		return err
	}
	if err := requireLiveIdeaQ(ctx, tx, b); err != nil {
		return err
	}
	ts := nowRFC3339()
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO idea_links (a_id, b_id, state, relation, reason, created_at, updated_at)
		VALUES (?, ?, ?, '', '', ?, ?)
		ON CONFLICT(a_id, b_id) DO UPDATE SET state = excluded.state, updated_at = excluded.updated_at`,
		a, b, string(ideas.LinkOwn), ts, ts); err != nil {
		return err
	}
	return commitWriteTx(tx, cleanup)
}

// UnlinkIdeas removes a link and records the pair as rejected so the AI never
// suggests it again. The user can still link the pair by hand later.
func UnlinkIdeas(ctx context.Context, a, b string) error {
	a, b, err := requireIdeaPair(a, b)
	if err != nil {
		return err
	}
	db, err := ensureDB(ctx)
	if err != nil {
		return err
	}
	defer releaseDB(db)
	tx, cleanup, err := beginWriteTx(ctx, db)
	if err != nil {
		return err
	}
	defer cleanup()
	if err := requireLiveIdeaQ(ctx, tx, a); err != nil {
		return err
	}
	if err := requireLiveIdeaQ(ctx, tx, b); err != nil {
		return err
	}
	ts := nowRFC3339()
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO idea_links (a_id, b_id, state, relation, reason, created_at, updated_at)
		VALUES (?, ?, ?, '', '', ?, ?)
		ON CONFLICT(a_id, b_id) DO UPDATE SET state = excluded.state, updated_at = excluded.updated_at`,
		a, b, string(ideas.LinkRejected), ts, ts); err != nil {
		return err
	}
	return commitWriteTx(tx, cleanup)
}

// AILinks returns every link including rejected ones, so the AI never proposes
// a pair the user already accepted or rejected.
func AILinks(ctx context.Context) ([]ideas.Link, error) {
	db, err := ensureDB(ctx)
	if err != nil {
		return nil, err
	}
	defer releaseDB(db)
	return listIdeaLinksQ(ctx, db, `
		SELECT a_id, b_id, state, relation, reason FROM idea_links
		ORDER BY a_id ASC, b_id ASC`)
}

// listVisibleLinksQ returns non-rejected links whose both ideas are live.
func listVisibleLinksQ(ctx context.Context, q sqlQuerier) ([]ideas.Link, error) {
	return listIdeaLinksQ(ctx, q, `
		SELECT l.a_id, l.b_id, l.state, l.relation, l.reason
		FROM idea_links l
		JOIN ideas a ON a.id = l.a_id AND a.deleted_at IS NULL
		JOIN ideas b ON b.id = l.b_id AND b.deleted_at IS NULL
		WHERE l.state <> ?
		ORDER BY l.a_id ASC, l.b_id ASC`, string(ideas.LinkRejected))
}

func listIdeaLinksQ(ctx context.Context, q sqlQuerier, query string, args ...any) ([]ideas.Link, error) {
	rows, err := q.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer closeQuiet(rows)
	out := []ideas.Link{}
	for rows.Next() {
		l, scanErr := scanIdeaLink(rows.Scan)
		if scanErr != nil {
			return nil, scanErr
		}
		out = append(out, l)
	}
	return out, rows.Err()
}
