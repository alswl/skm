package providers

import "fmt"

// diagnostic preserves provider-layer errors without importing domain packages.
type diagnostic struct {
	key  string
	args []any
	err  error
}

func diagnosticf(key, format string, args ...any) *diagnostic {
	return &diagnostic{key: key, args: append([]any(nil), args...), err: fmt.Errorf(format, args...)}
}

func (d *diagnostic) Error() string { return d.err.Error() }
func (d *diagnostic) Unwrap() error { return d.err }
func (d *diagnostic) Message() (string, []any) {
	return d.key, append([]any(nil), d.args...)
}

func classifiedError(code string, err error) *ProviderError {
	return &ProviderError{Code: code, Message: err.Error(), Diagnostic: err}
}
