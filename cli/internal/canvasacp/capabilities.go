package canvasacp

// ProviderCapabilities describes what a provider backend can do natively.
// It is returned in ACPDiscovery so the UI can gate capability-driven controls
// (e.g. Ask mode, compact, resume) without hardcoding provider names.
type ProviderCapabilities struct {
	QueuedMessages       bool `json:"queued_messages"`
	ActiveSteering       bool `json:"active_steering"`
	InterruptTurn        bool `json:"interrupt_turn"`
	InteractiveAsk       bool `json:"interactive_ask"`
	InteractiveQuestions bool `json:"interactive_questions"`
	NativeFork           bool `json:"native_fork"`
	Compact              bool `json:"compact"`
	NonCodeToolBoundary  bool `json:"non_code_tool_boundary"`
	StrongTerminalStatus bool `json:"strong_terminal_status"`
	ResumeSession        bool `json:"resume_session"`
}

// CapabilitiesForProvider returns the static capability matrix for a provider.
// Unknown providers report zero capabilities (fail-closed for UI gating).
func CapabilitiesForProvider(p Provider) ProviderCapabilities {
	switch p {
	case ProviderOpenCode:
		return ProviderCapabilities{
			QueuedMessages:       true,
			ActiveSteering:       true,
			InterruptTurn:        true,
			InteractiveAsk:       true,
			InteractiveQuestions: true,
			Compact:              true,
			NonCodeToolBoundary:  true,
			StrongTerminalStatus: true,
			ResumeSession:        true,
		}
	case ProviderClaude:
		return ProviderCapabilities{
			QueuedMessages:       true,
			ActiveSteering:       true,
			InterruptTurn:        true,
			InteractiveAsk:       true,
			InteractiveQuestions: true,
			Compact:              true,
			NonCodeToolBoundary:  true,
			StrongTerminalStatus: true,
			ResumeSession:        true,
		}
	case ProviderCursor:
		return ProviderCapabilities{
			QueuedMessages:      true,
			InterruptTurn:       true,
			Compact:             true,
			NonCodeToolBoundary: true,
			ResumeSession:       true,
		}
	case ProviderAntigravity:
		return ProviderCapabilities{
			QueuedMessages:      true,
			InterruptTurn:       true,
			NonCodeToolBoundary: true,
			ResumeSession:       true,
		}
	case ProviderACP:
		return CapabilitiesForACP(false, false)
	default:
		return ProviderCapabilities{}
	}
}

// CapabilitiesForACP builds capabilities for the generic ACP (stdio JSON-RPC)
// backend from its dynamic `initialize` handshake: loadSupport reports whether
// the agent supports queued follow-up messages, supportsPerm reports whether
// it surfaces interactive permission prompts.
func CapabilitiesForACP(loadSupport, supportsPerm bool) ProviderCapabilities {
	return ProviderCapabilities{
		QueuedMessages:       loadSupport,
		ActiveSteering:       loadSupport,
		InterruptTurn:        true,
		InteractiveAsk:       supportsPerm,
		InteractiveQuestions: supportsPerm,
		ResumeSession:        true,
	}
}
