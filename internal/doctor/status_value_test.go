package doctor

import (
	"slices"
	"strings"
	"testing"
)

func TestStatusValueCheck(t *testing.T) {
	withStatus := func(id, status string) string {
		return strings.Replace(loadableLine(id), `"status":"open"`, `"status":`+status, 1)
	}

	runCheck := func(t *testing.T, lines ...string) []CheckResult {
		t.Helper()
		tickDir := setupTickDir(t)
		writeJSONL(t, tickDir, []byte(strings.Join(lines, "\n")+"\n"))
		return (&StatusValueCheck{}).Run(t.Context(), tickDir, scanOf(tickDir))
	}

	failure := func(details string) CheckResult {
		return CheckResult{
			Name:       "Status values",
			Passed:     false,
			Severity:   SeverityError,
			Details:    details,
			Suggestion: "Correct the status to open, in_progress, done or cancelled",
		}
	}

	passing := []CheckResult{{Name: "Status values", Passed: true}}

	t.Run("it passes a store whose every status is one of the four", func(t *testing.T) {
		results := runCheck(t,
			withStatus("tick-aaa111", `"open"`),
			withStatus("tick-bbb222", `"in_progress"`),
			withStatus("tick-ccc333", `"done"`),
			withStatus("tick-ddd444", `"cancelled"`),
		)

		if !slices.Equal(results, passing) {
			t.Errorf("results = %+v, want %+v", results, passing)
		}
	})

	t.Run("it reports each status outside the four as an error, naming the task, line and status", func(t *testing.T) {
		results := runCheck(t,
			withStatus("tick-aaa111", `"Done"`),
			withStatus("tick-bbb222", `"open"`),
			withStatus("tick-ccc333", `"closed"`),
			withStatus("tick-ddd444", `""`),
		)

		want := []CheckResult{
			failure(`line 1 (tick-aaa111) has status "Done"`),
			failure(`line 3 (tick-ccc333) has status "closed"`),
			failure("line 4 (tick-ddd444) has no status"),
		}
		if !slices.Equal(results, want) {
			t.Errorf("results = %+v, want %+v", results, want)
		}
	})

	t.Run("it reports a missing or null status, which loads as empty", func(t *testing.T) {
		missing := strings.Replace(loadableLine("tick-aaa111"), `"status":"open",`, "", 1)
		results := runCheck(t, missing, withStatus("tick-bbb222", "null"))

		want := []CheckResult{
			failure("line 1 (tick-aaa111) has no status"),
			failure("line 2 (tick-bbb222) has no status"),
		}
		if !slices.Equal(results, want) {
			t.Errorf("results = %+v, want %+v", results, want)
		}
	})

	t.Run("it reads the status key as loading does, whatever its case, the last match winning", func(t *testing.T) {
		results := runCheck(t,
			strings.Replace(loadableLine("tick-aaa111"), `"status":"open"`, `"Status":"done"`, 1),
			withStatus("tick-bbb222", `"open","Status":"bogus"`),
			strings.Replace(loadableLine("tick-ccc333"), `"status":"open"`, `"STATUS":"zzz"`, 1),
		)

		want := []CheckResult{
			failure(`line 2 (tick-bbb222) has status "bogus"`),
			failure(`line 3 (tick-ccc333) has status "zzz"`),
		}
		if !slices.Equal(results, want) {
			t.Errorf("results = %+v, want %+v", results, want)
		}
	})

	t.Run("it names the line alone when the task has no id", func(t *testing.T) {
		results := runCheck(t, strings.Replace(withStatus("tick-aaa111", `"closed"`), `"id":"tick-aaa111",`, "", 1))

		want := []CheckResult{failure(`line 1 has status "closed"`)}
		if !slices.Equal(results, want) {
			t.Errorf("results = %+v, want %+v", results, want)
		}
	})

	t.Run("it skips lines that do not load, such as non-JSON or a status that is not a string", func(t *testing.T) {
		results := runCheck(t, "not json", withStatus("tick-aaa111", "3"), withStatus("tick-bbb222", `["open"]`))

		if !slices.Equal(results, passing) {
			t.Errorf("results = %+v, want %+v", results, passing)
		}
	})

	t.Run("it does not modify tasks.jsonl (read-only verification)", func(t *testing.T) {
		tickDir := setupTickDir(t)
		content := []byte(withStatus("tick-aaa111", `"closed"`) + "\n")
		assertReadOnly(t, tickDir, content, func() {
			(&StatusValueCheck{}).Run(t.Context(), tickDir, scanOf(tickDir))
		})
	})
}
