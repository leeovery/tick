package cli

import (
	"strings"
	"testing"
)

// unknownStatusContent is a three-task store whose second task holds the
// status "closed", none of the four.
func unknownStatusContent() string {
	closed := strings.Replace(plainTaskLine("tick-bbb222"), `"status":"open"`, `"status":"closed"`, 1)
	return plainTaskLine("tick-aaa111") + "\n" + closed + "\n" + plainTaskLine("tick-ccc333") + "\n"
}

func TestStatusValues(t *testing.T) {
	t.Run("it opens a store whose task holds a status outside the four", func(t *testing.T) {
		dir := setupVerbatimProject(t, unknownStatusContent())

		assertListedIDs(t, dir, "tick-aaa111", "tick-bbb222", "tick-ccc333")
	})

	t.Run("it has doctor report the status as an error and exit 1", func(t *testing.T) {
		dir := setupListedProject(t, unknownStatusContent())

		stdout, _, code := runTick(t, dir, "doctor")

		if code != 1 {
			t.Fatalf("doctor exit code = %d, want 1; stdout = %q", code, stdout)
		}
		want := `✗ Status values: tick-bbb222 (line 2) has status "closed"` + "\n" +
			"  → Correct the status to open, in_progress, done or cancelled\n"
		if !strings.Contains(stdout, want) {
			t.Errorf("doctor stdout = %q, want it to contain %q", stdout, want)
		}
		if !strings.Contains(stdout, "✓ JSONL syntax: OK\n") {
			t.Errorf("doctor stdout = %q, want a passing JSONL syntax check", stdout)
		}
		if !strings.HasSuffix(stdout, "\n1 issue found.\n") {
			t.Errorf("doctor stdout = %q, want it to end with the 1 issue summary", stdout)
		}
	})

	t.Run("it has doctor pass the check when every status is one of the four", func(t *testing.T) {
		dir := setupListedProject(t, twoTaskContent())

		stdout, _, code := runTick(t, dir, "doctor")

		if code != 0 {
			t.Fatalf("doctor exit code = %d, want 0; stdout = %q", code, stdout)
		}
		if !strings.Contains(stdout, "✓ Status values: OK\n") {
			t.Errorf("doctor stdout = %q, want a passing status values check", stdout)
		}
	})
}
