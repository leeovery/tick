package doctor

import (
	"slices"
	"strings"
	"testing"
)

func TestPriorityValueCheck(t *testing.T) {
	withPriority := func(id, priority string) string {
		return strings.Replace(loadableLine(id), `"priority":2`, `"priority":`+priority, 1)
	}

	runCheck := func(t *testing.T, lines ...string) []CheckResult {
		t.Helper()
		tickDir := setupTickDir(t)
		writeJSONL(t, tickDir, []byte(strings.Join(lines, "\n")+"\n"))
		return (&PriorityValueCheck{}).Run(t.Context(), tickDir, scanOf(tickDir))
	}

	failure := func(details string) CheckResult {
		return CheckResult{
			Name:       "Priority values",
			Passed:     false,
			Severity:   SeverityError,
			Details:    details,
			Suggestion: "Correct the priority to an integer from 0 to 4",
		}
	}

	passing := []CheckResult{{Name: "Priority values", Passed: true}}

	t.Run("it passes a store whose every priority lies from 0 to 4", func(t *testing.T) {
		results := runCheck(t,
			withPriority("tick-aaa111", "0"),
			withPriority("tick-bbb222", "4"),
			strings.Replace(loadableLine("tick-ccc333"), `"priority":2,`, "", 1),
		)

		if !slices.Equal(results, passing) {
			t.Errorf("results = %+v, want %+v", results, passing)
		}
	})

	t.Run("it reports each priority outside 0 to 4 as an error, naming the task, line and priority", func(t *testing.T) {
		results := runCheck(t,
			withPriority("tick-aaa111", "9"),
			withPriority("tick-bbb222", "3"),
			withPriority("tick-ccc333", "-1"),
		)

		want := []CheckResult{
			failure("line 1 (tick-aaa111) has priority 9"),
			failure("line 3 (tick-ccc333) has priority -1"),
		}
		if !slices.Equal(results, want) {
			t.Errorf("results = %+v, want %+v", results, want)
		}
	})

	t.Run("it reports a missing tasks.jsonl as the other checks do", func(t *testing.T) {
		tickDir := setupTickDir(t)

		results := (&PriorityValueCheck{}).Run(t.Context(), tickDir, scanOf(tickDir))

		if len(results) != 1 || results[0].Passed || results[0].Details != "tasks.jsonl not found" {
			t.Errorf("results = %+v, want one failure reporting tasks.jsonl not found", results)
		}
	})

	t.Run("it does not modify tasks.jsonl (read-only verification)", func(t *testing.T) {
		tickDir := setupTickDir(t)
		content := []byte(withPriority("tick-aaa111", "9") + "\n")
		assertReadOnly(t, tickDir, content, func() {
			(&PriorityValueCheck{}).Run(t.Context(), tickDir, scanOf(tickDir))
		})
	})
}
