package canvasstore

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
)

// GetACPSessionFlow returns a session's flow_json document, or "{}" when unset.
func GetACPSessionFlow(ctx context.Context, id string) (string, error) {
	id, err := requireID(id, "acp session")
	if err != nil {
		return "", err
	}
	db, err := ensureDB(ctx)
	if err != nil {
		return "", err
	}
	defer releaseDB(db)

	var flow string
	err = db.QueryRowContext(ctx, `
		SELECT flow_json FROM canvas_acp_sessions WHERE id = ?`, id).Scan(&flow)
	if errors.Is(err, sql.ErrNoRows) {
		return "", fmt.Errorf("fabrik: acp session %s not found", id)
	}
	if err != nil {
		return "", err
	}
	if strings.TrimSpace(flow) == "" {
		return "{}", nil
	}
	return flow, nil
}

// SetACPSessionFlow validates flowJSON as a JSON object, stores it on the session,
// and returns the stored value.
func SetACPSessionFlow(ctx context.Context, id, flowJSON string) (string, error) {
	id, err := requireID(id, "acp session")
	if err != nil {
		return "", err
	}
	flow, err := normalizeJSONDoc(flowJSON, "{}")
	if err != nil {
		return "", fmt.Errorf("fabrik: invalid flow_json: %w", err)
	}
	if !strings.HasPrefix(flow, "{") {
		return "", fmt.Errorf("fabrik: flow_json must be a JSON object")
	}
	db, err := ensureDB(ctx)
	if err != nil {
		return "", err
	}
	defer releaseDB(db)

	res, err := db.ExecContext(ctx, `
		UPDATE canvas_acp_sessions SET flow_json = ? WHERE id = ?`, flow, id)
	if err != nil {
		return "", err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return "", err
	}
	if n == 0 {
		return "", fmt.Errorf("fabrik: acp session %s not found", id)
	}
	return flow, nil
}
