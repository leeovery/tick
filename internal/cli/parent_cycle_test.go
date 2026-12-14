package cli

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/leeovery/tick/internal/task"
)

// parentCycleProject is a project whose store holds a parent cycle, as a hand
// edit could leave it: tick-cy1001 and tick-cy2001 each the other's parent,
// with tick-kid001 under the first.
func parentCycleProject(t *testing.T) string {
	t.Helper()
	now := time.Date(2026, 3, 7, 12, 0, 0, 0, time.UTC)
	tasks := []task.Task{
		{ID: "tick-cy1001", Title: "First", Status: task.StatusOpen, Priority: 2, Parent: "tick-cy2001", Created: now, Updated: now},
		{ID: "tick-cy2001", Title: "Second", Status: task.StatusOpen, Priority: 2, Parent: "tick-cy1001", Created: now, Updated: now},
		{ID: "tick-kid001", Title: "Kid", Status: task.StatusOpen, Priority: 2, Parent: "tick-cy1001", Created: now, Updated: now},
	}
	dir, _ := setupTickProjectWithTasks(t, tasks)
	return dir
}

func TestCommandsEndAtAStoredParentCycle(t *testing.T) {
	tests := []struct {
		name string
		args []string
	}{
		{"list's descendants", []string{"list", "--parent", "tick-cy1001"}},
		{"ready's ancestor blocking", []string{"ready"}},
		{"blocked's ancestor blocking", []string{"blocked"}},
		{"show", []string{"show", "tick-kid001"}},
		{"start's walk up the ancestors", []string{"start", "tick-kid001"}},
		{"cancel's walk down the descendants", []string{"cancel", "tick-cy1001"}},
		{"remove's descendants", []string{"remove", "tick-cy1001", "--force"}},
		{"dep tree", []string{"dep", "tree"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, stderr, code := runTick(t, parentCycleProject(t), tt.args...)

			if code != 0 {
				t.Errorf("tick %s exit code = %d, want 0; stderr = %q", strings.Join(tt.args, " "), code, stderr)
			}
		})
	}
}

func TestDoctorReportsAStoredParentCycle(t *testing.T) {
	stdout, _, code := runTick(t, parentCycleProject(t), "doctor")

	if code != 1 {
		t.Errorf("tick doctor exit code = %d, want 1", code)
	}
	if want := "✗ Parent cycles: Parent cycle: tick-cy1001 → tick-cy2001 → tick-cy1001"; !strings.Contains(stdout, want) {
		t.Errorf("tick doctor stdout = %q, want it to contain %q", stdout, want)
	}
}

func TestUpdateRefusesToWriteAParentCycle(t *testing.T) {
	now := time.Date(2026, 3, 7, 12, 0, 0, 0, time.UTC)
	tasks := []task.Task{
		{ID: "tick-aaa111", Title: "Top", Status: task.StatusOpen, Priority: 2, Created: now, Updated: now},
		{ID: "tick-bbb222", Title: "Middle", Status: task.StatusOpen, Priority: 2, Parent: "tick-aaa111", Created: now, Updated: now},
		{ID: "tick-ccc333", Title: "Bottom", Status: task.StatusOpen, Priority: 2, Parent: "tick-bbb222", Created: now, Updated: now},
	}
	dir, tickDir := setupTickProjectWithTasks(t, tasks)

	_, stderr, code := runTick(t, dir, "update", "aaa", "--parent", "ccc")

	if code != 1 {
		t.Errorf("tick update aaa --parent ccc exit code = %d, want 1", code)
	}
	if want := "Error: task tick-aaa111 cannot be a child of its own descendant tick-ccc333\n"; stderr != want {
		t.Errorf("tick update aaa --parent ccc stderr = %q, want %q", stderr, want)
	}
	if got := readPersistedTasks(t, tickDir)[0].Parent; got != "" {
		t.Errorf("tick-aaa111 parent = %q after the refusal, want none", got)
	}
}

func TestListParentLeavesTheParentOutOfAStoredCycle(t *testing.T) {
	stdout, stderr, code := runTick(t, parentCycleProject(t), "list", "--parent", "tick-cy1001", "--quiet")

	if code != 0 {
		t.Fatalf("tick list --parent tick-cy1001 exit code = %d, want 0; stderr = %q", code, stderr)
	}
	got := strings.Fields(stdout)
	slices.Sort(got)
	if want := []string{"tick-cy2001", "tick-kid001"}; !slices.Equal(got, want) {
		t.Errorf("tick list --parent tick-cy1001 lists %v, want %v", got, want)
	}
}
