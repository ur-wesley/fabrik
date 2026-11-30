package canvasapi

import (
	"github.com/ur-wesley/fabrik/cli/internal/canvashandoff"
)

type (
	HandoffContextPacket   = canvashandoff.ContextPacket
	HandoffCompileOut      = canvashandoff.CompileOut
	HandoffExecuteResult   = canvashandoff.ExecuteResult
	HandoffSyncStatus      = canvashandoff.SyncStatusResult
	HandoffLineageThought  = canvashandoff.LineageThought
	HandoffVerifiedRef     = canvashandoff.VerifiedRef
)

func HandoffCompile(thoughtID string) (HandoffCompileOut, error) {
	md, pkt, err := canvashandoff.CompileContextPacket(background(), thoughtID)
	if err != nil {
		return HandoffCompileOut{}, err
	}
	return HandoffCompileOut{Markdown: md, Packet: pkt}, nil
}

func HandoffExecute(thoughtID, provider, model string, dryRun bool) (HandoffExecuteResult, error) {
	return canvashandoff.ExecuteHandoff(background(), thoughtID, provider, model, dryRun)
}

func HandoffSyncIssueStatus(boardID string) (map[string]string, error) {
	return canvashandoff.SyncBoardIssueStatus(background(), boardID)
}

func HandoffSyncIssueStatusDetail(boardID string) (HandoffSyncStatus, error) {
	return canvashandoff.SyncBoardIssueStatusDetail(background(), boardID)
}