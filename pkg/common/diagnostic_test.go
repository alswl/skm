package common

import (
	"encoding/json"
	"errors"
	"testing"
)

func TestDiagnosticKeepsErrorChainAndPlanJSON(t *testing.T) {
	cause := errors.New("cause")
	err := Diagnosticf("fixture.failure", "failed %q: %w", "review", cause)
	wrapped := WithExitCode(WithNeedsForce(err), ExitObject)
	if !errors.Is(wrapped, cause) || !IsNeedsForce(wrapped) || ExitCodeOf(wrapped, ExitError) != ExitObject {
		t.Fatalf("error semantics changed: %v", wrapped)
	}
	item := InstallationPlanItem{Target: "codex", Skill: "review", Status: "error"}
	item.SetDiagnostic(wrapped)
	raw, marshalErr := json.Marshal(item)
	if marshalErr != nil {
		t.Fatal(marshalErr)
	}
	const want = `{"directory":"","target":"codex","skill":"review","status":"error","error":"failed \"review\": cause"}`
	if string(raw) != want {
		t.Fatalf("plan item = %s, want %s", raw, want)
	}
}
