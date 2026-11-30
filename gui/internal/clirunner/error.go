package clirunner

import (
	"fmt"
	"strings"
)

// ServiceError is a structured backend CLI failure surfaced to the UI.
// It carries the resolved binary plus the exact argv so toasts and
// banners can show what was attempted without re-running anything.
type ServiceError struct {
	Op        string   `json:"op"`
	Bin       string   `json:"bin"`
	Args      []string `json:"args"`
	Message   string   `json:"message"`
	Attempted []string `json:"attempted,omitempty"`
}

// Error implements the error interface.
func (e *ServiceError) Error() string {
	base := fmt.Sprintf("%s failed (%s %s): %s", e.Op, e.Bin, strings.Join(e.Args, " "), e.Message)
	if len(e.Attempted) > 0 {
		base += fmt.Sprintf(" [tried %s; set FABRIK_BIN or install the fabrik CLI on PATH]",
			strings.Join(e.Attempted, ", "))
	}
	return base
}

// NewError builds a ServiceError with a defensive copy of args.
func NewError(op, bin string, args []string, msg string) *ServiceError {
	cp := make([]string, len(args))
	copy(cp, args)
	return &ServiceError{Op: op, Bin: bin, Args: cp, Message: msg}
}
