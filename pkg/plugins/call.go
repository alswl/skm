package plugins

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os/exec"

	"github.com/alswl/skm/skm/pkg/common"
)

// CallErrorKind classifies a subprocess call failure so the caller can map it
// into its own domain error type/code.
type CallErrorKind string

const (
	KindTimeout  CallErrorKind = "timeout"
	KindProtocol CallErrorKind = "protocol_error"
)

// Wire error codes every plugin protocol shares. They live here, not in a
// domain package, because the transport is what produces them.
const (
	CodeProtocolError = "protocol_error"
	CodeTimeout       = "timeout"
	CodeDuplicateID   = "duplicate_id"
	CodeEmptyID       = "empty_id"
)

// CallError is a classified failure from Call.
type CallError struct {
	Kind       CallErrorKind
	Message    string
	Diagnostic error
}

func (e *CallError) DiagnosticDetail() error { return e.Diagnostic }

func (e *CallError) Error() string { return e.Message }

// Code maps the failure onto the wire error code its protocol reports.
func (e *CallError) Code() string {
	if e.Kind == KindTimeout {
		return CodeTimeout
	}
	return CodeProtocolError
}

func callFailure(kind CallErrorKind, detail error) *CallError {
	return &CallError{Kind: kind, Message: detail.Error(), Diagnostic: detail}
}

// Call executes path as a subprocess implementing the JSON-over-stdin/stdout
// plugin protocol: req is marshaled to JSON and written to stdin, and the
// process's stdout is unmarshaled as JSON into resp. label prefixes error
// messages (e.g. "plugin" or "target plugin") to match each domain's
// existing wording. The caller is responsible for bounding ctx with a
// timeout where one is wanted — Call does not impose one itself.
func Call(ctx context.Context, label, path string, req, resp any) error {
	data, err := json.Marshal(req)
	if err != nil {
		return err
	}
	cmd := exec.CommandContext(ctx, path)
	cmd.Stdin = bytes.NewReader(data)
	out, err := cmd.Output()
	if err != nil {
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			return callFailure(KindTimeout, common.Diagnosticf("plugin.call_timeout", "%s %s: timed out", label, path))
		}
		return callFailure(KindProtocol, common.Diagnosticf("plugin.call_execution", "%s %s: %s", label, path, err.Error()))
	}
	if err := json.Unmarshal(out, resp); err != nil {
		return callFailure(KindProtocol, common.Diagnosticf("plugin.call_json", "%s %s: invalid JSON response: %s", label, path, err.Error()))
	}
	return nil
}
