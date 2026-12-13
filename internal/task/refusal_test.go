package task

import (
	"errors"
	"testing"
)

// assertRefusal checks err is a refusal with message, giving fix through Fix()
// as the CLI's renderer asks for it.
func assertRefusal(t *testing.T, err error, message, fix string) {
	t.Helper()
	if err == nil {
		t.Fatalf("error = nil, want refusal %q", message)
	}
	if err.Error() != message {
		t.Errorf("error = %q, want %q", err.Error(), message)
	}
	f, ok := errors.AsType[interface {
		error
		Fix() string
	}](err)
	if !ok {
		t.Fatalf("error %q has no Fix(), want fix %q", err, fix)
	}
	if f.Fix() != fix {
		t.Errorf("Fix() = %q, want %q", f.Fix(), fix)
	}
}

func TestReopenFirstNamesTheTaskLowerCased(t *testing.T) {
	err := reopenFirst("cannot add child to cancelled task", "TICK-ABC123")

	assertRefusal(t, err, "cannot add child to cancelled task", "Reopen tick-abc123 first.")
}
