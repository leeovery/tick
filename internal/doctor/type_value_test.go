package doctor

import (
	"slices"
	"strings"
	"testing"
)

func TestTypeValueCheck(t *testing.T) {
	withType := func(id, typ string) string {
		return strings.Replace(loadableLine(id), `"priority":2,`, `"priority":2,"type":`+typ+`,`, 1)
	}

	runCheck := func(t *testing.T, lines ...string) []CheckResult {
		t.Helper()
		tickDir := setupTickDir(t)
		writeJSONL(t, tickDir, []byte(strings.Join(lines, "\n")+"\n"))
		return (&TypeValueCheck{}).Run(t.Context(), tickDir, scanOf(tickDir))
	}

	failure := func(details string) CheckResult {
		return CheckResult{
			Name:       "Type values",
			Passed:     false,
			Severity:   SeverityError,
			Details:    details,
			Suggestion: "Correct the type to bug, feature, task or chore, or remove it",
		}
	}

	passing := []CheckResult{{Name: "Type values", Passed: true}}

	t.Run("it passes a store whose every type is one of the four or none", func(t *testing.T) {
		results := runCheck(t,
			withType("tick-aaa111", `"bug"`),
			withType("tick-bbb222", `"feature"`),
			withType("tick-ccc333", `"task"`),
			withType("tick-ddd444", `"chore"`),
			loadableLine("tick-eee555"),
			withType("tick-fff666", `""`),
		)

		if !slices.Equal(results, passing) {
			t.Errorf("results = %+v, want %+v", results, passing)
		}
	})

	t.Run("it reports each type outside the four as an error, naming the task, line and type", func(t *testing.T) {
		results := runCheck(t,
			withType("tick-aaa111", `"Bug"`),
			withType("tick-bbb222", `"chore"`),
			withType("tick-ccc333", `"epic"`),
		)

		want := []CheckResult{
			failure(`line 1 (tick-aaa111) has type "Bug"`),
			failure(`line 3 (tick-ccc333) has type "epic"`),
		}
		if !slices.Equal(results, want) {
			t.Errorf("results = %+v, want %+v", results, want)
		}
	})

	t.Run("it reports a missing tasks.jsonl as the other checks do", func(t *testing.T) {
		tickDir := setupTickDir(t)

		results := (&TypeValueCheck{}).Run(t.Context(), tickDir, scanOf(tickDir))

		if len(results) != 1 || results[0].Passed || results[0].Details != "tasks.jsonl not found" {
			t.Errorf("results = %+v, want one failure reporting tasks.jsonl not found", results)
		}
	})

	t.Run("it does not modify tasks.jsonl (read-only verification)", func(t *testing.T) {
		tickDir := setupTickDir(t)
		content := []byte(withType("tick-aaa111", `"epic"`) + "\n")
		assertReadOnly(t, tickDir, content, func() {
			(&TypeValueCheck{}).Run(t.Context(), tickDir, scanOf(tickDir))
		})
	})
}
