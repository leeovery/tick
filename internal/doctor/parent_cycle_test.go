package doctor

import (
	"slices"
	"strings"
	"testing"
)

// taskLine is a stored task line with id and, when non-empty, parent.
func taskLine(id, parent string) string {
	line := `{"id":"` + id + `","created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z"`
	if parent != "" {
		line += `,"parent":"` + parent + `"`
	}
	return line + "}\n"
}

func runParentCycleCheck(t *testing.T, lines ...string) []CheckResult {
	t.Helper()
	tickDir := setupTickDir(t)
	writeJSONL(t, tickDir, []byte(strings.Join(lines, "")))
	return (&ParentCycleCheck{}).Run(t.Context(), tickDir, scanOf(tickDir))
}

func TestParentCycleCheckPassesAStoreWithNoCycle(t *testing.T) {
	tests := []struct {
		name  string
		lines []string
	}{
		{"it passes an empty store", nil},
		{"it passes a chain of parents", []string{taskLine("tick-aaa111", ""), taskLine("tick-bbb222", "tick-aaa111"), taskLine("tick-ccc333", "tick-bbb222")}},
		{"it passes a parent no task holds", []string{taskLine("tick-aaa111", "tick-fff999")}},
		{"it passes two children of one parent", []string{taskLine("tick-aaa111", ""), taskLine("tick-bbb222", "tick-aaa111"), taskLine("tick-ccc333", "tick-aaa111")}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			results := runParentCycleCheck(t, tt.lines...)

			if len(results) != 1 || !results[0].Passed || results[0].Name != "Parent cycles" {
				t.Errorf("ParentCycleCheck over %q = %+v, want one pass", tt.lines, results)
			}
		})
	}
}

func TestParentCycleCheckReportsEachCycleAsAnError(t *testing.T) {
	tests := []struct {
		name  string
		lines []string
		want  []string
	}{
		{
			"it reports a task that is its own parent",
			[]string{taskLine("tick-aaa111", "tick-aaa111")},
			[]string{"Parent cycle: tick-aaa111 → tick-aaa111"},
		},
		{
			"it reports a cycle once, from its smallest ID, with the tasks hanging off it left out",
			[]string{taskLine("tick-ccc333", "tick-bbb222"), taskLine("tick-bbb222", "tick-aaa111"), taskLine("tick-aaa111", "tick-ccc333"), taskLine("tick-ddd444", "tick-bbb222")},
			[]string{"Parent cycle: tick-aaa111 → tick-ccc333 → tick-bbb222 → tick-aaa111"},
		},
		{
			"it reports two cycles in order",
			[]string{taskLine("tick-eee555", "tick-fff666"), taskLine("tick-fff666", "tick-eee555"), taskLine("tick-aaa111", "tick-bbb222"), taskLine("tick-bbb222", "tick-aaa111")},
			[]string{"Parent cycle: tick-aaa111 → tick-bbb222 → tick-aaa111", "Parent cycle: tick-eee555 → tick-fff666 → tick-eee555"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			results := runParentCycleCheck(t, tt.lines...)

			var got []string
			for _, r := range results {
				if r.Passed || r.Severity != SeverityError || r.Name != "Parent cycles" {
					t.Errorf("ParentCycleCheck result = %+v, want a failing error named Parent cycles", r)
				}
				got = append(got, r.Details)
			}
			if !slices.Equal(got, tt.want) {
				t.Errorf("ParentCycleCheck over %q details = %q, want %q", tt.lines, got, tt.want)
			}
		})
	}
}
