package task

import (
	"errors"
	"testing"
)

// assertCancelledTask checks err is a *CancelledTaskError reading message and
// naming id, the task whose reopen lifts it.
func assertCancelledTask(t *testing.T, err error, message string, id ID) {
	t.Helper()
	if err == nil {
		t.Fatalf("error = nil, want refusal %q", message)
	}
	if err.Error() != message {
		t.Errorf("error = %q, want %q", err.Error(), message)
	}
	e, ok := errors.AsType[*CancelledTaskError](err)
	if !ok {
		t.Fatalf("error %q is no *CancelledTaskError", err)
	}
	if e.ID != id {
		t.Errorf("CancelledTaskError.ID = %q, want %q", e.ID, id)
	}
}
