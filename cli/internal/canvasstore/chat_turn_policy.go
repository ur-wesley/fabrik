package canvasstore

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
)

// BeginChatPolicy publishes the host's decision to the out-of-process MCP server.
// Retain one row per chat, including after completion, so a detached client
// cannot fall back to legacy session permissions. Republishing the identical
// turn keeps any agent-turn grant; any replacement (another turn, message or
// policy, including an explicit 'execute' continuation) revokes it.
func BeginChatPolicy(ctx context.Context, sid, tid, messageID, policy string) error {
	if sid == "" || tid == "" || messageID == "" {
		return fmt.Errorf("fabrik: missing chat turn identity")
	}
	db, err := ensureDB(ctx)
	if err != nil {
		return err
	}
	defer releaseDB(db)
	_, err = execWrite(ctx, db, `INSERT INTO canvas_chat_turn_policy(session_id,turn_id,message_id,policy,agent_turn,git_write)
 VALUES(?,?,?,?,0,0) ON CONFLICT(session_id) DO UPDATE SET
 agent_turn=CASE WHEN canvas_chat_turn_policy.turn_id=excluded.turn_id
   AND canvas_chat_turn_policy.message_id=excluded.message_id
   AND canvas_chat_turn_policy.policy=excluded.policy
  THEN canvas_chat_turn_policy.agent_turn ELSE 0 END,
 git_write=CASE WHEN canvas_chat_turn_policy.turn_id=excluded.turn_id
   AND canvas_chat_turn_policy.message_id=excluded.message_id
   AND canvas_chat_turn_policy.policy=excluded.policy
  THEN canvas_chat_turn_policy.git_write ELSE 0 END,
 turn_id=excluded.turn_id,message_id=excluded.message_id,policy=excluded.policy`, sid, tid, messageID, policy)
	return err
}

// EndChatPolicy closes the live turn. It also revokes any agent-turn grant so a
// later caller for the same turn id cannot reuse the scope.
func EndChatPolicy(ctx context.Context, sid, tid string) error {
	db, err := ensureDB(ctx)
	if err != nil {
		return err
	}
	defer releaseDB(db)
	_, err = execWrite(ctx, db, `UPDATE canvas_chat_turn_policy
 SET turn_id='',policy='read',agent_turn=0,git_write=0 WHERE session_id=? AND turn_id=?`, sid, tid)
	return err
}

// ChatPolicy returns an empty policy for non-interactive callers that never
// started a managed chat turn. A managed call must match the exact live turn.
func ChatPolicy(ctx context.Context, sid, tid string) (policy, messageID string, err error) {
	db, err := ensureDB(ctx)
	if err != nil {
		return "", "", err
	}
	defer releaseDB(db)
	var current string
	err = db.QueryRowContext(ctx, `SELECT turn_id,policy,message_id FROM canvas_chat_turn_policy WHERE session_id=?`, sid).Scan(&current, &policy, &messageID)
	if errors.Is(err, sql.ErrNoRows) {
		return "", "", nil
	}
	if err != nil {
		return "", "", err
	}
	if current == "" || current != tid {
		return "", "", fmt.Errorf("fabrik: chat turn is no longer active")
	}
	return policy, messageID, nil
}
