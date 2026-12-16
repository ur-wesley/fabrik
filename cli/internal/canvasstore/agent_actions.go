package canvasstore

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
)

const (
	agentActionInProgress = "in_progress"
	agentActionDone       = "done"
)

// latestUserMessageID returns the newest user message of a session, or "" when
// the session has none. Turn grants and host actions are bound to this id, so a
// newer user message invalidates any older grant.
func latestUserMessageID(ctx context.Context, q sqlQuerier, sid string) (string, error) {
	var id string
	err := q.QueryRowContext(ctx, `
		SELECT id FROM canvas_chat_messages
		WHERE session_id = ? AND role = 'user'
		ORDER BY rowid DESC LIMIT 1`, sid).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	return id, nil
}

type agentTurnState struct {
	active    bool
	gitWrite  bool
	messageID string
}

// readAgentTurn resolves whether tid is the exact live agent-led turn of sid.
// It is active only when the stored policy is still 'tools', the agent grant is
// set and the granted message is still the session's latest user message, so an
// old 'read'/'tools' turn, another session and a retried turn never match. One
// statement keeps the grant and the latest message on the same snapshot.
func readAgentTurn(ctx context.Context, q sqlQuerier, sid, tid string) (agentTurnState, error) {
	if sid == "" || tid == "" {
		return agentTurnState{}, nil
	}
	var turnID, messageID, policy, latest string
	var agentTurn, gitWrite int
	err := q.QueryRowContext(ctx, `
		SELECT p.turn_id,p.message_id,p.policy,p.agent_turn,p.git_write,
		 COALESCE((SELECT m.id FROM canvas_chat_messages m
		   WHERE m.session_id=p.session_id AND m.role='user'
		   ORDER BY m.rowid DESC LIMIT 1),'')
		FROM canvas_chat_turn_policy p WHERE p.session_id=?`, sid).
		Scan(&turnID, &messageID, &policy, &agentTurn, &gitWrite, &latest)
	if errors.Is(err, sql.ErrNoRows) {
		return agentTurnState{}, nil
	}
	if err != nil {
		return agentTurnState{}, err
	}
	if agentTurn != 1 || policy != "tools" || turnID == "" || turnID != tid {
		return agentTurnState{}, nil
	}
	if latest == "" || latest != messageID {
		return agentTurnState{}, nil
	}
	return agentTurnState{active: true, gitWrite: gitWrite == 1, messageID: messageID}, nil
}

// BeginAgentTurn grants the ordinary agent-led turn for sid/tid. It never
// widens provider access: the stored chat policy must already be 'tools' for
// exactly this turn and message. gitWrite is only a host-side scope flag for a
// later ClaimAgentAction, not a provider permission.
func BeginAgentTurn(ctx context.Context, sid, tid, messageID string, gitWrite bool) error {
	if sid == "" || tid == "" || messageID == "" {
		return fmt.Errorf("fabrik: missing chat turn identity")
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

	var turnID, storedMessage, policy string
	err = tx.QueryRowContext(ctx, `
		SELECT turn_id,message_id,policy FROM canvas_chat_turn_policy WHERE session_id=?`, sid).
		Scan(&turnID, &storedMessage, &policy)
	if errors.Is(err, sql.ErrNoRows) {
		return fmt.Errorf("fabrik: chat turn has no active policy")
	}
	if err != nil {
		return err
	}
	if turnID == "" || turnID != tid || storedMessage != messageID {
		return fmt.Errorf("fabrik: chat turn is no longer active")
	}
	if policy != "tools" {
		return fmt.Errorf("fabrik: agent turn requires the tools policy")
	}
	latest, err := latestUserMessageID(ctx, tx, sid)
	if err != nil {
		return err
	}
	if latest != messageID {
		return fmt.Errorf("fabrik: chat turn message is not the latest user message")
	}
	grant := 0
	if gitWrite {
		grant = 1
	}
	if _, err := tx.ExecContext(ctx, `
		UPDATE canvas_chat_turn_policy SET agent_turn=1,git_write=?
		WHERE session_id=? AND turn_id=?`, grant, sid, tid); err != nil {
		return err
	}
	return commitWriteTx(tx, cleanup)
}

// AgentTurn reports whether sid/tid is the exact live agent-led turn and whether
// this turn was granted host-side Git write scope. Anything stale or unmatched
// reports inactive without an error so callers can deny by default.
func AgentTurn(ctx context.Context, sid, tid string) (bool, bool, error) {
	db, err := ensureDB(ctx)
	if err != nil {
		return false, false, err
	}
	defer releaseDB(db)
	state, err := readAgentTurn(ctx, db, sid, tid)
	if err != nil {
		return false, false, err
	}
	return state.active, state.gitWrite, nil
}

// LookupAgentAction reads one claimed host side effect for sid/tid without
// writing to the store. It resolves the live turn's current user message exactly
// like ClaimAgentAction, so callers can tell an in-progress retry from a first
// attempt before deciding whether pre-claim validation still applies. A missing
// row reports found=false with no error; a stale turn reports an error.
func LookupAgentAction(ctx context.Context, sid, tid, operation string) (string, string, string, bool, error) {
	sid = strings.TrimSpace(sid)
	tid = strings.TrimSpace(tid)
	operation = strings.TrimSpace(operation)
	if sid == "" || tid == "" || operation == "" {
		return "", "", "", false, fmt.Errorf("fabrik: missing agent action identity")
	}
	db, err := ensureDB(ctx)
	if err != nil {
		return "", "", "", false, err
	}
	defer releaseDB(db)

	state, err := readAgentTurn(ctx, db, sid, tid)
	if err != nil {
		return "", "", "", false, err
	}
	if !state.active {
		return "", "", "", false, fmt.Errorf("fabrik: agent turn is no longer active")
	}

	var storedKey, status, result string
	err = db.QueryRowContext(ctx, `
		SELECT action_key,status,result FROM canvas_agent_actions
		WHERE session_id=? AND message_id=? AND operation=?`,
		sid, state.messageID, operation).Scan(&storedKey, &status, &result)
	if errors.Is(err, sql.ErrNoRows) {
		return "", "", "", false, nil
	}
	if err != nil {
		return "", "", "", false, err
	}
	return storedKey, status, result, true, nil
}

// ClaimAgentAction records one host side effect for the live agent turn. It is
// scoped to the managed session, the turn's current user message and the
// operation, and binds the concrete action key. A replay with the same key is
// not won again: prior is empty while the action is in progress and holds the
// finished result afterwards. A different key for the same operation is a
// competing mutation and is rejected. A stale turn is rejected outright, so a
// restart or failover cannot execute the same side effect twice.
func ClaimAgentAction(ctx context.Context, sid, tid, operation, key string) (bool, string, error) {
	sid = strings.TrimSpace(sid)
	operation = strings.TrimSpace(operation)
	key = strings.TrimSpace(key)
	if sid == "" || tid == "" || operation == "" || key == "" {
		return false, "", fmt.Errorf("fabrik: missing agent action identity")
	}
	db, err := ensureDB(ctx)
	if err != nil {
		return false, "", err
	}
	defer releaseDB(db)

	tx, cleanup, err := beginWriteTx(ctx, db)
	if err != nil {
		return false, "", err
	}
	defer cleanup()

	state, err := readAgentTurn(ctx, tx, sid, tid)
	if err != nil {
		return false, "", err
	}
	if !state.active {
		return false, "", fmt.Errorf("fabrik: agent turn is no longer active")
	}

	var storedKey, status, result string
	err = tx.QueryRowContext(ctx, `
		SELECT action_key,status,result FROM canvas_agent_actions
		WHERE session_id=? AND message_id=? AND operation=?`,
		sid, state.messageID, operation).Scan(&storedKey, &status, &result)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		ts := nowRFC3339()
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO canvas_agent_actions
				(session_id,message_id,operation,turn_id,action_key,status,result,created_at,updated_at)
			VALUES(?,?,?,?,?,?,'',?,?)`,
			sid, state.messageID, operation, tid, key, agentActionInProgress, ts, ts); err != nil {
			return false, "", err
		}
		if err := commitWriteTx(tx, cleanup); err != nil {
			return false, "", err
		}
		return true, "", nil
	case err != nil:
		return false, "", err
	}
	if storedKey != key {
		return false, "", fmt.Errorf("fabrik: agent action %s is already bound to a different request", operation)
	}
	if err := commitWriteTx(tx, cleanup); err != nil {
		return false, "", err
	}
	if status == agentActionDone {
		return false, result, nil
	}
	return false, "", nil
}

// FinishAgentAction records the result of a claimed host action. It is scoped to
// the claiming turn so a different turn cannot settle another turn's action.
// Repeating the same result is a no-op; a conflicting result is rejected.
func FinishAgentAction(ctx context.Context, sid, tid, operation, key, result string) error {
	sid = strings.TrimSpace(sid)
	operation = strings.TrimSpace(operation)
	key = strings.TrimSpace(key)
	if sid == "" || tid == "" || operation == "" || key == "" {
		return fmt.Errorf("fabrik: missing agent action identity")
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

	var storedKey, status, storedResult string
	err = tx.QueryRowContext(ctx, `
		SELECT action_key,status,result FROM canvas_agent_actions
		WHERE session_id=? AND turn_id=? AND operation=?`,
		sid, tid, operation).Scan(&storedKey, &status, &storedResult)
	if errors.Is(err, sql.ErrNoRows) {
		return fmt.Errorf("fabrik: no agent action %s claimed by this turn", operation)
	}
	if err != nil {
		return err
	}
	if storedKey != key {
		return fmt.Errorf("fabrik: agent action %s belongs to a different request", operation)
	}
	if status == agentActionDone {
		if storedResult != result {
			return fmt.Errorf("fabrik: agent action %s already finished with a different result", operation)
		}
		return commitWriteTx(tx, cleanup)
	}
	if _, err := tx.ExecContext(ctx, `
		UPDATE canvas_agent_actions SET status=?,result=?,updated_at=?
		WHERE session_id=? AND turn_id=? AND operation=? AND action_key=? AND status=?`,
		agentActionDone, result, nowRFC3339(), sid, tid, operation, key, agentActionInProgress); err != nil {
		return err
	}
	return commitWriteTx(tx, cleanup)
}
