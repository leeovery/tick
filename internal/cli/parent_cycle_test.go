package cli

import (
	"slices"
	"strings"
	"testing"

	"github.com/leeovery/tick/internal/task"
	"github.com/leeovery/tick/internal/task/tasktest"
)

// parentCycleProject is a project whose store holds a parent cycle, as a hand
// edit could leave it: tick-cy1001 and tick-cy2001 each the other's parent,
// with tick-kid001 under the first.
func parentCycleProject(t *testing.T) string {
	t.Helper()
	tasks := []task.Task{
		tasktest.New(
			"tick-cy1001",
			tasktest.Titled("First"),
			tasktest.ChildOf("tick-cy2001"),
		),
		tasktest.New(
			"tick-cy2001",
			tasktest.Titled("Second"),
			tasktest.ChildOf("tick-cy1001"),
		),
		tasktest.New("tick-kid001", tasktest.Titled("Kid"), tasktest.ChildOf("tick-cy1001")),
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
	tasks := []task.Task{
		tasktest.New("tick-aaa111", tasktest.Titled("Top")),
		tasktest.New(
			"tick-bbb222",
			tasktest.Titled("Middle"),
			tasktest.ChildOf("tick-aaa111"),
		),
		tasktest.New(
			"tick-ccc333",
			tasktest.Titled("Bottom"),
			tasktest.ChildOf("tick-bbb222"),
		),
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
