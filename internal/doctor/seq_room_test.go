package doctor

import (
	"fmt"
	"math"
	"strings"
	"testing"
)

func TestSeqRoomCheck(t *testing.T) {
	line := func(id, seqField string) string {
		return `{"id":"` + id + `","title":"T","status":"open","priority":2,` + seqField +
			`"created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z"}`
	}
	seq := func(n int) string { return fmt.Sprintf(`"seq":%d,`, n) }
	runCheck := func(t *testing.T, lines ...string) []CheckResult {
		t.Helper()
		tickDir := setupTickDir(t)
		writeJSONL(t, tickDir, []byte(strings.Join(lines, "\n")+"\n"))
		return (&SeqRoomCheck{}).Run(t.Context(), tickDir, scanOf(tickDir))
	}
	pass := CheckResult{Name: "Sequence room", Passed: true}

	t.Run("it passes a store whose tasks without a sequence can all be numbered", func(t *testing.T) {
		results := runCheck(t, line("tick-aaa111", seq(math.MaxInt-3)), line("tick-bbb222", ""))

		if len(results) != 1 || results[0] != pass {
			t.Errorf("results = %+v, want [%+v]", results, pass)
		}
	})

	t.Run("it passes a store whose next task takes one below the largest int", func(t *testing.T) {
		results := runCheck(t, line("tick-aaa111", seq(3)), line("tick-bbb222", seq(math.MaxInt-2)))

		if len(results) != 1 || results[0] != pass {
			t.Errorf("results = %+v, want [%+v]", results, pass)
		}
	})

	t.Run("it fails a store that loads but leaves no sequence for a new task, naming the task carrying the highest", func(t *testing.T) {
		results := runCheck(t, line("tick-aaa111", seq(3)), line("tick-bbb222", seq(math.MaxInt-1)))

		want := CheckResult{
			Name:       "Sequence room",
			Passed:     false,
			Severity:   SeverityError,
			Details:    fmt.Sprintf("seq %d on task tick-bbb222 leaves no sequence for a new task", math.MaxInt-1),
			Suggestion: "Lower that seq in tasks.jsonl",
		}
		if len(results) != 1 || results[0] != want {
			t.Errorf("results = %+v, want [%+v]", results, want)
		}
	})

	t.Run("it fails a store whose numbering of the tasks without a sequence takes a new task's last one", func(t *testing.T) {
		results := runCheck(t, line("tick-aaa111", seq(math.MaxInt-2)), line("tick-bbb222", ""))

		want := CheckResult{
			Name:       "Sequence room",
			Passed:     false,
			Severity:   SeverityError,
			Details:    fmt.Sprintf("seq %d on task tick-aaa111 leaves no sequence for a new task", math.MaxInt-2),
			Suggestion: "Lower that seq in tasks.jsonl",
		}
		if len(results) != 1 || results[0] != want {
			t.Errorf("results = %+v, want [%+v]", results, want)
		}
	})

	t.Run("it fails a store the loader refuses to number, naming the task carrying the highest sequence", func(t *testing.T) {
		results := runCheck(t, line("tick-aaa111", ""), line("tick-bbb222", seq(math.MaxInt-1)), line("tick-ccc333", seq(4)))

		want := CheckResult{
			Name:       "Sequence room",
			Passed:     false,
			Severity:   SeverityError,
			Details:    fmt.Sprintf("seq %d on task tick-bbb222 leaves no sequence for the tasks stored without one", math.MaxInt-1),
			Suggestion: "Lower that seq in tasks.jsonl, or give each task without one a seq of its own",
		}
		if len(results) != 1 || results[0] != want {
			t.Errorf("results = %+v, want [%+v]", results, want)
		}
	})

	t.Run("it reports a missing tasks.jsonl as the other checks do", func(t *testing.T) {
		tickDir := setupTickDir(t)

		results := (&SeqRoomCheck{}).Run(t.Context(), tickDir, scanOf(tickDir))

		if len(results) != 1 || results[0].Passed || results[0].Details != "tasks.jsonl not found" {
			t.Errorf("results = %+v, want one failure reporting tasks.jsonl not found", results)
		}
	})
}
