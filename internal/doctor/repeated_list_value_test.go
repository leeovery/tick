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
		return (&RepeatedListValueCheck{}).Run(t.Context(), tickDir, scanOf(tickDir))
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
			warning(`line 2 (tick-bbb222) repeats "ui" in tags`),
			warning(`line 2 (tick-bbb222) repeats "api" in tags`),
			warning(`line 2 (tick-bbb222) repeats "gh-1" in refs`),
			warning(`line 2 (tick-bbb222) repeats "tick-aaa111" in blocked_by`),
			warning(`line 3 (tick-ccc333) repeats "x" in tags`),
		}
		if !slices.Equal(results, want) {
			t.Errorf("results = %+v, want %+v", results, want)
		}
	})

	t.Run("it matches tags and refs exactly", func(t *testing.T) {
		results := runCheck(t, withFields("tick-aaa111", `"tags":["ui","UI"],"refs":["gh-1"," gh-1"]`))

		want := []CheckResult{{Name: "Repeated list values", Passed: true}}
		if !slices.Equal(results, want) {
			t.Errorf("results = %+v, want %+v", results, want)
		}
	})

	t.Run("it matches blocked_by's values as IDs, lower-cased, naming the repeat as written", func(t *testing.T) {
		results := runCheck(t,
			loadableLine("tick-aaa111"),
			withFields("tick-bbb222", `"blocked_by":["tick-aaa111","TICK-AAA111","Tick-Aaa111"]`),
		)

		want := []CheckResult{warning(`line 2 (tick-bbb222) repeats "TICK-AAA111" in blocked_by`)}
		if !slices.Equal(results, want) {
			t.Errorf("results = %+v, want %+v", results, want)
		}
	})

	t.Run("it reports repeated values in the order each first appears", func(t *testing.T) {
		results := runCheck(t, withFields("tick-aaa111", `"tags":["a","b","b","a"]`))

		want := []CheckResult{
			warning(`line 1 (tick-aaa111) repeats "a" in tags`),
			warning(`line 1 (tick-aaa111) repeats "b" in tags`),
		}
		if !slices.Equal(results, want) {
			t.Errorf("results = %+v, want %+v", results, want)
		}
	})

	t.Run("it names the line alone when the line has no id", func(t *testing.T) {
		results := runCheck(t, `{"created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z","tags":["x","x"]}`)

		want := []CheckResult{warning(`line 1 repeats "x" in tags`)}
		if !slices.Equal(results, want) {
			t.Errorf("results = %+v, want %+v", results, want)
		}
	})

	t.Run("it reads each list the store loads, whatever spelling of the key carried it", func(t *testing.T) {
		tests := []struct {
			name string
			line string
			want []CheckResult
		}{
			{
				name: "lists and ID keyed in another case are read",
				line: `{"ID":"tick-aaa111","created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z","Tags":["x","x"],"REFS":["r","r"],"Blocked_By":["tick-bbb222","tick-bbb222"]}`,
				want: []CheckResult{
					warning(`line 1 (tick-aaa111) repeats "x" in tags`),
					warning(`line 1 (tick-aaa111) repeats "r" in refs`),
					warning(`line 1 (tick-aaa111) repeats "tick-bbb222" in blocked_by`),
				},
			},
			{
				name: "the last of two spellings wins over an earlier repeat",
				line: `{"id":"tick-aaa111","created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z","tags":["x","x"],"Tags":["y"]}`,
				want: []CheckResult{{Name: "Repeated list values", Passed: true}},
			},
			{
				name: "the last of two spellings wins with a repeat of its own",
				line: `{"id":"tick-aaa111","created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z","tags":["y"],"Tags":["x","x"]}`,
				want: []CheckResult{warning(`line 1 (tick-aaa111) repeats "x" in tags`)},
			},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				results := runCheck(t, tt.line)

				if !slices.Equal(results, tt.want) {
					t.Errorf("Run on %s = %+v, want %+v", tt.line, results, tt.want)
				}
			})
		}
	})

	t.Run("it skips lines that do not load, a list that is not an array of strings among them", func(t *testing.T) {
		results := runCheck(t,
			"not json",
			`{"id":"tick-aaa111","created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z","tags":"x"}`,
			`{"id":"tick-bbb222","created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z","tags":[1,1]}`,
			`{"id":"tick-ccc333","created":"not a time","updated":"2026-01-19T10:00:00Z","tags":["x","x"]}`,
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
			(&RepeatedListValueCheck{}).Run(t.Context(), tickDir, scanOf(tickDir))
		})
	})
}
