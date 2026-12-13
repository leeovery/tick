package doctor

import (
	"slices"
	"strings"
	"testing"
)

func TestRepeatedListValueCheck(t *testing.T) {
	const suggestion = "Tick reads the first and drops the repeat; the next command that writes removes it from tasks.jsonl"

	withFields := func(id, fields string) string {
		return strings.Replace(loadableLine(id), `"priority":2`, `"priority":2,`+fields, 1)
	}

	runCheck := func(t *testing.T, lines ...string) []CheckResult {
		t.Helper()
		tickDir := setupTickDir(t)
		writeJSONL(t, tickDir, []byte(strings.Join(lines, "\n")+"\n"))
		return (&RepeatedListValueCheck{}).Run(ctxWithTickDir(tickDir), tickDir)
	}

	warning := func(details string) CheckResult {
		return CheckResult{
			Name:       "Repeated list values",
			Passed:     false,
			Severity:   SeverityWarning,
			Details:    details,
			Suggestion: suggestion,
		}
	}

	t.Run("it passes a store whose lists repeat nothing", func(t *testing.T) {
		results := runCheck(t,
			loadableLine("tick-aaa111"),
			withFields("tick-bbb222", `"tags":["ui","api"],"refs":["gh-1"],"blocked_by":["tick-aaa111"]`),
		)

		want := []CheckResult{{Name: "Repeated list values", Passed: true}}
		if !slices.Equal(results, want) {
			t.Errorf("results = %+v, want %+v", results, want)
		}
	})

	t.Run("it warns of each repeated value, naming the task, line, value and list", func(t *testing.T) {
		results := runCheck(t,
			loadableLine("tick-aaa111"),
			withFields("tick-bbb222", `"tags":["ui","api","ui","api","ui"],"refs":["gh-1","gh-1"],"blocked_by":["tick-aaa111","tick-aaa111"]`),
			withFields("tick-ccc333", `"tags":["x","x"]`),
		)

		want := []CheckResult{
			warning(`tick-bbb222 (line 2) repeats "ui" in tags`),
			warning(`tick-bbb222 (line 2) repeats "api" in tags`),
			warning(`tick-bbb222 (line 2) repeats "gh-1" in refs`),
			warning(`tick-bbb222 (line 2) repeats "tick-aaa111" in blocked_by`),
			warning(`tick-ccc333 (line 3) repeats "x" in tags`),
		}
		if !slices.Equal(results, want) {
			t.Errorf("results = %+v, want %+v", results, want)
		}
	})

	t.Run("it matches values exactly", func(t *testing.T) {
		results := runCheck(t, withFields("tick-aaa111", `"tags":["ui","UI"],"refs":["gh-1"," gh-1"]`))

		want := []CheckResult{{Name: "Repeated list values", Passed: true}}
		if !slices.Equal(results, want) {
			t.Errorf("results = %+v, want %+v", results, want)
		}
	})

	t.Run("it names the line alone when the line has no string id", func(t *testing.T) {
		results := runCheck(t, `{"id":7,"tags":["x","x"]}`)

		want := []CheckResult{warning(`line 1 repeats "x" in tags`)}
		if !slices.Equal(results, want) {
			t.Errorf("results = %+v, want %+v", results, want)
		}
	})

	t.Run("it skips lines that are not JSON objects and lists that are not arrays of strings", func(t *testing.T) {
		results := runCheck(t,
			"not json",
			`{"id":"tick-aaa111","tags":"x"}`,
			`{"id":"tick-bbb222","tags":[1,1]}`,
		)

		want := []CheckResult{{Name: "Repeated list values", Passed: true}}
		if !slices.Equal(results, want) {
			t.Errorf("results = %+v, want %+v", results, want)
		}
	})

	t.Run("it does not modify tasks.jsonl (read-only verification)", func(t *testing.T) {
		tickDir := setupTickDir(t)
		content := []byte(withFields("tick-aaa111", `"tags":["x","x"]`) + "\n")
		assertReadOnly(t, tickDir, content, func() {
			(&RepeatedListValueCheck{}).Run(ctxWithTickDir(tickDir), tickDir)
		})
	})
}
