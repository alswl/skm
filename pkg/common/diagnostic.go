package common

import "fmt"

// Diagnostic carries a stable message key and its arguments alongside the
// original error used by machine reports and business logic.
type Diagnostic struct {
	key  string
	args []any
	err  error
}

// Diagnosticf constructs a diagnostic without consulting the process locale.
func Diagnosticf(key, format string, args ...any) *Diagnostic {
	return &Diagnostic{key: key, args: append([]any(nil), args...), err: fmt.Errorf(format, args...)}
}

func (d *Diagnostic) Error() string { return d.err.Error() }
func (d *Diagnostic) Unwrap() error { return d.err }

// Message returns the catalog key and a copy of the arguments for rendering.
func (d *Diagnostic) Message() (string, []any) {
	return d.key, append([]any(nil), d.args...)
}
