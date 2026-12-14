package doctor

import (
	"slices"
	"testing"

	"github.com/leeovery/tick/internal/task"
	"github.com/leeovery/tick/internal/task/tasktest"
)

// child is a stored task id whose parent is parent.
func child(id, parent task.ID) task.Task {
	return tasktest.New(id, tasktest.ChildOf(parent))
}

// parentLinks names each task by its ID and its parent's, as "id→parent", or
// its ID alone when it has none: a parent cycle check's input, for a message.
func parentLinks(tasks []task.Task) []string {
	links := make([]string, len(tasks))
	for i, tk := range tasks {
		links[i] = string(tk.ID)
		if tk.Parent != "" {
			links[i] += "→" + string(tk.Parent)
		}
	}
	return links
}

func runParentCycleCheck(t *testing.T, tasks ...task.Task) []CheckResult {
	t.Helper()
	tickDir := setupTickDir(t)
	writeJSONL(t, tickDir, []byte(storedJSONL(t, tasks...)))
	return (&ParentCycleCheck{}).Run(t.Context(), tickDir, scanOf(tickDir))
}

func TestParentCycleCheckPassesAStoreWithNoCycle(t *testing.T) {
	tests := []struct {
		name  string
		tasks []task.Task
	}{
		{"it passes an empty store", nil},
		{"it passes a chain of parents", []task.Task{tasktest.New("tick-aaa111"), child("tick-bbb222", "tick-aaa111"), child("tick-ccc333", "tick-bbb222")}},
		{"it passes a parent no task holds", []task.Task{child("tick-aaa111", "tick-fff999")}},
		{"it passes two children of one parent", []task.Task{tasktest.New("tick-aaa111"), child("tick-bbb222", "tick-aaa111"), child("tick-ccc333", "tick-aaa111")}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			results := runParentCycleCheck(t, tt.tasks...)

			if len(results) != 1 || !results[0].Passed || results[0].Name != "Parent cycles" {
				t.Errorf("ParentCycleCheck over %q = %+v, want one pass", parentLinks(tt.tasks), results)
			}
		})
	}
}

func TestParentCycleCheckReportsEachCycleAsAnError(t *testing.T) {
	tests := []struct {
		name  string
		tasks []task.Task
		want  []string
	}{
		{
			"it reports a task that is its own parent",
			[]task.Task{child("tick-aaa111", "tick-aaa111")},
			[]string{"Parent cycle: tick-aaa111 → tick-aaa111"},
		},
		{
			"it reports a cycle once, from its smallest ID, with the tasks hanging off it left out",
			[]task.Task{child("tick-ccc333", "tick-bbb222"), child("tick-bbb222", "tick-aaa111"), child("tick-aaa111", "tick-ccc333"), child("tick-ddd444", "tick-bbb222")},
			[]string{"Parent cycle: tick-aaa111 → tick-ccc333 → tick-bbb222 → tick-aaa111"},
		},
		{
			"it reports two cycles in order",
			[]task.Task{child("tick-eee555", "tick-fff666"), child("tick-fff666", "tick-eee555"), child("tick-aaa111", "tick-bbb222"), child("tick-bbb222", "tick-aaa111")},
			[]string{"Parent cycle: tick-aaa111 → tick-bbb222 → tick-aaa111", "Parent cycle: tick-eee555 → tick-fff666 → tick-eee555"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			results := runParentCycleCheck(t, tt.tasks...)

			var got []string
			for _, r := range results {
				if r.Passed || r.Severity != SeverityError || r.Name != "Parent cycles" {
					t.Errorf("ParentCycleCheck result = %+v, want a failing error named Parent cycles", r)
				}
				got = append(got, r.Details)
			}
			if !slices.Equal(got, tt.want) {
				t.Errorf("ParentCycleCheck over %q details = %q, want %q", parentLinks(tt.tasks), got, tt.want)
			}
		})
	}
}
