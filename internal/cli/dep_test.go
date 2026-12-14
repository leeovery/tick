package cli

import (
	"strings"
	"testing"
	"time"

	"github.com/leeovery/tick/internal/task"
	"github.com/leeovery/tick/internal/task/tasktest"
)

func TestDepAdd(t *testing.T) {
	now := tasktest.Built

	t.Run("it adds a dependency between two existing tasks", func(t *testing.T) {
		taskA := tasktest.New("tick-aaa111", tasktest.Titled("Task A"))
		taskB := tasktest.New("tick-bbb222", tasktest.Titled("Task B"))
		dir, tickDir := setupTickProjectWithTasks(t, []task.Task{taskA, taskB})

		_, _, exitCode := runTick(t, dir, "dep", "add", "tick-aaa111", "tick-bbb222")
		if exitCode != 0 {
			t.Fatalf("tick dep add tick-aaa111 tick-bbb222 exit code = %d, want 0", exitCode)
		}

		tasks := readPersistedTasks(t, tickDir)
		found := findTask(t, tasks, "tick-aaa111")
		if len(found.BlockedBy) != 1 || found.BlockedBy[0] != "tick-bbb222" {
			t.Errorf("blocked_by = %v, want [tick-bbb222]", found.BlockedBy)
		}
	})

	t.Run("it outputs confirmation on success (add)", func(t *testing.T) {
		taskA := tasktest.New("tick-aaa111", tasktest.Titled("Task A"))
		taskB := tasktest.New("tick-bbb222", tasktest.Titled("Task B"))
		dir, _ := setupTickProjectWithTasks(t, []task.Task{taskA, taskB})

		stdout, _, exitCode := runTick(t, dir, "--pretty", "dep", "add", "tick-aaa111", "tick-bbb222")
		if exitCode != 0 {
			t.Fatalf("tick --pretty dep add tick-aaa111 tick-bbb222 exit code = %d, want 0", exitCode)
		}

		expected := "Dependency added: tick-aaa111 blocked by tick-bbb222\n"
		if stdout != expected {
			t.Errorf("stdout = %q, want %q", stdout, expected)
		}
	})

	t.Run("it updates task's updated timestamp (add)", func(t *testing.T) {
		pastTime := now.Add(-1 * time.Hour)
		taskA := tasktest.New("tick-aaa111", tasktest.Titled("Task A"), tasktest.CreatedAt(pastTime))
		taskB := tasktest.New("tick-bbb222", tasktest.Titled("Task B"), tasktest.CreatedAt(pastTime))
		dir, tickDir := setupTickProjectWithTasks(t, []task.Task{taskA, taskB})

		_, _, exitCode := runTick(t, dir, "dep", "add", "tick-aaa111", "tick-bbb222")
		if exitCode != 0 {
			t.Fatalf("tick dep add tick-aaa111 tick-bbb222 exit code = %d, want 0", exitCode)
		}

		tasks := readPersistedTasks(t, tickDir)
		found := findTask(t, tasks, "tick-aaa111")
		if !found.Updated.Equal(testStamp) {
			t.Errorf("updated = %v, want %v", found.Updated, testStamp)
		}
	})

	t.Run("it errors when task_id not found (add)", func(t *testing.T) {
		taskB := tasktest.New("tick-bbb222", tasktest.Titled("Task B"))
		dir, _ := setupTickProjectWithTasks(t, []task.Task{taskB})

		_, stderr, exitCode := runTick(t, dir, "dep", "add", "tick-nonexist", "tick-bbb222")
		if exitCode != 1 {
			t.Errorf("tick dep add tick-nonexist tick-bbb222 exit code = %d, want 1", exitCode)
		}
		if want := "Error: task \"tick-nonexist\" not found\n"; stderr != want {
			t.Errorf("tick dep add tick-nonexist tick-bbb222 stderr = %q, want %q", stderr, want)
		}
	})

	t.Run("it errors when blocked_by_id not found (add)", func(t *testing.T) {
		taskA := tasktest.New("tick-aaa111", tasktest.Titled("Task A"))
		dir, _ := setupTickProjectWithTasks(t, []task.Task{taskA})

		_, stderr, exitCode := runTick(t, dir, "dep", "add", "tick-aaa111", "tick-nonexist")
		if exitCode != 1 {
			t.Errorf("tick dep add tick-aaa111 tick-nonexist exit code = %d, want 1", exitCode)
		}
		if want := "Error: task \"tick-nonexist\" not found\n"; stderr != want {
			t.Errorf("tick dep add tick-aaa111 tick-nonexist stderr = %q, want %q", stderr, want)
		}
	})

	t.Run("it errors on duplicate dependency (add)", func(t *testing.T) {
		taskA := tasktest.New("tick-aaa111", tasktest.Titled("Task A"), tasktest.BlockedBy("tick-bbb222"))
		taskB := tasktest.New("tick-bbb222", tasktest.Titled("Task B"))
		dir, _ := setupTickProjectWithTasks(t, []task.Task{taskA, taskB})

		_, stderr, exitCode := runTick(t, dir, "dep", "add", "tick-aaa111", "tick-bbb222")
		if exitCode != 1 {
			t.Errorf("tick dep add tick-aaa111 tick-bbb222 exit code = %d, want 1", exitCode)
		}
		if want := "Error: dependency already exists: tick-aaa111 is already blocked by tick-bbb222\n"; stderr != want {
			t.Errorf("tick dep add tick-aaa111 tick-bbb222 stderr = %q, want %q", stderr, want)
		}
	})

	t.Run("it errors on self-reference (add)", func(t *testing.T) {
		taskA := tasktest.New("tick-aaa111", tasktest.Titled("Task A"))
		dir, _ := setupTickProjectWithTasks(t, []task.Task{taskA})

		_, stderr, exitCode := runTick(t, dir, "dep", "add", "tick-aaa111", "tick-aaa111")
		if exitCode != 1 {
			t.Errorf("tick dep add tick-aaa111 tick-aaa111 exit code = %d, want 1", exitCode)
		}
		if want := "Error: cannot add dependency: it would make the cycle tick-aaa111 → tick-aaa111\n"; stderr != want {
			t.Errorf("tick dep add tick-aaa111 tick-aaa111 stderr = %q, want %q", stderr, want)
		}
	})

	t.Run("it errors when add creates cycle", func(t *testing.T) {
		// A blocked by B, now trying to add B blocked by A => cycle
		taskA := tasktest.New("tick-aaa111", tasktest.Titled("Task A"), tasktest.BlockedBy("tick-bbb222"))
		taskB := tasktest.New("tick-bbb222", tasktest.Titled("Task B"))
		dir, _ := setupTickProjectWithTasks(t, []task.Task{taskA, taskB})

		_, stderr, exitCode := runTick(t, dir, "dep", "add", "tick-bbb222", "tick-aaa111")
		if exitCode != 1 {
			t.Errorf("tick dep add tick-bbb222 tick-aaa111 exit code = %d, want 1", exitCode)
		}
		if want := "Error: cannot add dependency: it would make the cycle tick-bbb222 → tick-aaa111 → tick-bbb222\n"; stderr != want {
			t.Errorf("tick dep add tick-bbb222 tick-aaa111 stderr = %q, want %q", stderr, want)
		}
	})

	t.Run("it errors when add creates child-blocked-by-parent", func(t *testing.T) {
		parentTask := tasktest.New("tick-ppp111", tasktest.Titled("Parent"))
		childTask := tasktest.New("tick-ccc111", tasktest.Titled("Child"), tasktest.ChildOf("tick-ppp111"))
		dir, _ := setupTickProjectWithTasks(t, []task.Task{parentTask, childTask})

		_, stderr, exitCode := runTick(t, dir, "dep", "add", "tick-ccc111", "tick-ppp111")
		if exitCode != 1 {
			t.Errorf("tick dep add tick-ccc111 tick-ppp111 exit code = %d, want 1", exitCode)
		}
		if want := "Error: cannot add dependency: tick-ppp111 is the parent of tick-ccc111, and a parent is ready only once its children are done, so neither could start\n"; stderr != want {
			t.Errorf("tick dep add tick-ccc111 tick-ppp111 stderr = %q, want %q", stderr, want)
		}
	})

	t.Run("it blocks adding dependency on cancelled task", func(t *testing.T) {
		taskA := tasktest.New("tick-aaa111", tasktest.Titled("Task A"))
		taskB := tasktest.New("tick-bbb222", tasktest.Titled("Task B"), tasktest.Cancelled())
		dir, _ := setupTickProjectWithTasks(t, []task.Task{taskA, taskB})

		_, stderr, exitCode := runTick(t, dir, "dep", "add", "tick-aaa111", "tick-bbb222")
		if exitCode != 1 {
			t.Errorf("tick dep add tick-aaa111 tick-bbb222 exit code = %d, want 1", exitCode)
		}
		want := "Error: cannot add dependency on cancelled task\nReopen tick-bbb222 first.\n"
		if stderr != want {
			t.Errorf("tick dep add tick-aaa111 tick-bbb222 stderr = %q, want %q", stderr, want)
		}
	})

	t.Run("it normalizes IDs to lowercase (add)", func(t *testing.T) {
		taskA := tasktest.New("tick-aaa111", tasktest.Titled("Task A"))
		taskB := tasktest.New("tick-bbb222", tasktest.Titled("Task B"))
		dir, tickDir := setupTickProjectWithTasks(t, []task.Task{taskA, taskB})

		stdout, _, exitCode := runTick(t, dir, "--pretty", "dep", "add", "TICK-AAA111", "TICK-BBB222")
		if exitCode != 0 {
			t.Fatalf("tick --pretty dep add TICK-AAA111 TICK-BBB222 exit code = %d, want 0", exitCode)
		}

		tasks := readPersistedTasks(t, tickDir)
		found := findTask(t, tasks, "tick-aaa111")
		if len(found.BlockedBy) != 1 || found.BlockedBy[0] != "tick-bbb222" {
			t.Errorf("blocked_by = %v, want [tick-bbb222]", found.BlockedBy)
		}
		// Output should use lowercase IDs
		if !strings.Contains(stdout, "tick-aaa111") || !strings.Contains(stdout, "tick-bbb222") {
			t.Errorf("tick --pretty dep add TICK-AAA111 TICK-BBB222 stdout = %q, want it to contain lowercase IDs", stdout)
		}
	})

	t.Run("it suppresses output with --quiet (add)", func(t *testing.T) {
		taskA := tasktest.New("tick-aaa111", tasktest.Titled("Task A"))
		taskB := tasktest.New("tick-bbb222", tasktest.Titled("Task B"))
		dir, _ := setupTickProjectWithTasks(t, []task.Task{taskA, taskB})

		stdout, stderr, exitCode := runTick(t, dir, "dep", "add", "--quiet", "tick-aaa111", "tick-bbb222")
		if exitCode != 0 {
			t.Fatalf("tick dep add --quiet tick-aaa111 tick-bbb222 exit code = %d, want 0", exitCode)
		}
		if stdout != "" {
			t.Errorf("tick dep add --quiet tick-aaa111 tick-bbb222 stdout = %q, want it to be empty with --quiet", stdout)
		}
		if stderr != "" {
			t.Errorf("tick dep add --quiet tick-aaa111 tick-bbb222 stderr = %q, want it to be empty on success", stderr)
		}
	})

	t.Run("it errors when fewer than two IDs provided (add)", func(t *testing.T) {
		dir, _ := setupTickProject(t)

		_, stderr, exitCode := runTick(t, dir, "dep", "add", "tick-aaa111")
		if exitCode != 2 {
			t.Errorf("tick dep add tick-aaa111 exit code = %d, want 2", exitCode)
		}
		if want := "Error: two task IDs are required\nUsage: tick dep add <id> <blocked-by-id>\n"; stderr != want {
			t.Errorf("tick dep add tick-aaa111 stderr = %q, want %q", stderr, want)
		}
	})

	t.Run("it errors when no IDs provided (add)", func(t *testing.T) {
		dir, _ := setupTickProject(t)

		_, stderr, exitCode := runTick(t, dir, "dep", "add")
		if exitCode != 2 {
			t.Errorf("tick dep add exit code = %d, want 2", exitCode)
		}
		if want := "Error: two task IDs are required\nUsage: tick dep add <id> <blocked-by-id>\n"; stderr != want {
			t.Errorf("tick dep add stderr = %q, want %q", stderr, want)
		}
	})

	t.Run("it persists via atomic write (add)", func(t *testing.T) {
		taskA := tasktest.New("tick-aaa111", tasktest.Titled("Task A"))
		taskB := tasktest.New("tick-bbb222", tasktest.Titled("Task B"))
		dir, tickDir := setupTickProjectWithTasks(t, []task.Task{taskA, taskB})

		_, _, exitCode := runTick(t, dir, "dep", "add", "tick-aaa111", "tick-bbb222")
		if exitCode != 0 {
			t.Fatalf("tick dep add tick-aaa111 tick-bbb222 exit code = %d, want 0", exitCode)
		}

		// Read back from disk to confirm persistence
		tasks := readPersistedTasks(t, tickDir)
		if len(tasks) != 2 {
			t.Fatalf("len(tasks) = %d, want 2 tasks", len(tasks))
		}
		found := findTask(t, tasks, "tick-aaa111")
		if len(found.BlockedBy) != 1 || found.BlockedBy[0] != "tick-bbb222" {
			t.Errorf("persisted blocked_by = %v, want [tick-bbb222]", found.BlockedBy)
		}
	})
}

func TestDepRemove(t *testing.T) {
	now := tasktest.Built

	t.Run("it removes an existing dependency", func(t *testing.T) {
		taskA := tasktest.New("tick-aaa111", tasktest.Titled("Task A"), tasktest.BlockedBy("tick-bbb222"))
		taskB := tasktest.New("tick-bbb222", tasktest.Titled("Task B"))
		dir, tickDir := setupTickProjectWithTasks(t, []task.Task{taskA, taskB})

		_, _, exitCode := runTick(t, dir, "dep", "remove", "tick-aaa111", "tick-bbb222")
		if exitCode != 0 {
			t.Fatalf("tick dep remove tick-aaa111 tick-bbb222 exit code = %d, want 0", exitCode)
		}

		tasks := readPersistedTasks(t, tickDir)
		found := findTask(t, tasks, "tick-aaa111")
		if len(found.BlockedBy) != 0 {
			t.Errorf("blocked_by = %v, want empty", found.BlockedBy)
		}
	})

	t.Run("it outputs confirmation on success (remove)", func(t *testing.T) {
		taskA := tasktest.New("tick-aaa111", tasktest.Titled("Task A"), tasktest.BlockedBy("tick-bbb222"))
		taskB := tasktest.New("tick-bbb222", tasktest.Titled("Task B"))
		dir, _ := setupTickProjectWithTasks(t, []task.Task{taskA, taskB})

		stdout, _, exitCode := runTick(t, dir, "--pretty", "dep", "remove", "tick-aaa111", "tick-bbb222")
		if exitCode != 0 {
			t.Fatalf("tick --pretty dep remove tick-aaa111 tick-bbb222 exit code = %d, want 0", exitCode)
		}

		expected := "Dependency removed: tick-aaa111 no longer blocked by tick-bbb222\n"
		if stdout != expected {
			t.Errorf("stdout = %q, want %q", stdout, expected)
		}
	})

	t.Run("it updates task's updated timestamp (remove)", func(t *testing.T) {
		pastTime := now.Add(-1 * time.Hour)
		taskA := tasktest.New(
			"tick-aaa111",
			tasktest.Titled("Task A"),
			tasktest.BlockedBy("tick-bbb222"),
			tasktest.CreatedAt(pastTime),
		)
		taskB := tasktest.New("tick-bbb222", tasktest.Titled("Task B"), tasktest.CreatedAt(pastTime))
		dir, tickDir := setupTickProjectWithTasks(t, []task.Task{taskA, taskB})

		_, _, exitCode := runTick(t, dir, "dep", "remove", "tick-aaa111", "tick-bbb222")
		if exitCode != 0 {
			t.Fatalf("tick dep remove tick-aaa111 tick-bbb222 exit code = %d, want 0", exitCode)
		}

		tasks := readPersistedTasks(t, tickDir)
		found := findTask(t, tasks, "tick-aaa111")
		if !found.Updated.Equal(testStamp) {
			t.Errorf("updated = %v, want %v", found.Updated, testStamp)
		}
	})

	t.Run("it errors when task_id not found (remove)", func(t *testing.T) {
		taskB := tasktest.New("tick-bbb222", tasktest.Titled("Task B"))
		dir, _ := setupTickProjectWithTasks(t, []task.Task{taskB})

		_, stderr, exitCode := runTick(t, dir, "dep", "remove", "tick-nonexist", "tick-bbb222")
		if exitCode != 1 {
			t.Errorf("tick dep remove tick-nonexist tick-bbb222 exit code = %d, want 1", exitCode)
		}
		if want := "Error: task \"tick-nonexist\" not found\n"; stderr != want {
			t.Errorf("tick dep remove tick-nonexist tick-bbb222 stderr = %q, want %q", stderr, want)
		}
	})

	t.Run("it errors when dependency not found in blocked_by (remove)", func(t *testing.T) {
		taskA := tasktest.New("tick-aaa111", tasktest.Titled("Task A"))
		taskB := tasktest.New("tick-bbb222", tasktest.Titled("Task B"))
		dir, _ := setupTickProjectWithTasks(t, []task.Task{taskA, taskB})

		_, stderr, exitCode := runTick(t, dir, "dep", "remove", "tick-aaa111", "tick-bbb222")
		if exitCode != 1 {
			t.Errorf("tick dep remove tick-aaa111 tick-bbb222 exit code = %d, want 1", exitCode)
		}
		if want := "Error: tick-bbb222 is not a dependency of tick-aaa111\n"; stderr != want {
			t.Errorf("tick dep remove tick-aaa111 tick-bbb222 stderr = %q, want %q", stderr, want)
		}
	})

	t.Run("it normalizes IDs to lowercase (remove)", func(t *testing.T) {
		taskA := tasktest.New("tick-aaa111", tasktest.Titled("Task A"), tasktest.BlockedBy("tick-bbb222"))
		taskB := tasktest.New("tick-bbb222", tasktest.Titled("Task B"))
		dir, tickDir := setupTickProjectWithTasks(t, []task.Task{taskA, taskB})

		stdout, _, exitCode := runTick(t, dir, "--pretty", "dep", "remove", "TICK-AAA111", "TICK-BBB222")
		if exitCode != 0 {
			t.Fatalf("tick --pretty dep remove TICK-AAA111 TICK-BBB222 exit code = %d, want 0", exitCode)
		}

		tasks := readPersistedTasks(t, tickDir)
		found := findTask(t, tasks, "tick-aaa111")
		if len(found.BlockedBy) != 0 {
			t.Errorf("blocked_by = %v, want empty", found.BlockedBy)
		}
		// Output should use lowercase IDs
		if !strings.Contains(stdout, "tick-aaa111") || !strings.Contains(stdout, "tick-bbb222") {
			t.Errorf("tick --pretty dep remove TICK-AAA111 TICK-BBB222 stdout = %q, want it to contain lowercase IDs", stdout)
		}
	})

	t.Run("it suppresses output with --quiet (remove)", func(t *testing.T) {
		taskA := tasktest.New("tick-aaa111", tasktest.Titled("Task A"), tasktest.BlockedBy("tick-bbb222"))
		taskB := tasktest.New("tick-bbb222", tasktest.Titled("Task B"))
		dir, _ := setupTickProjectWithTasks(t, []task.Task{taskA, taskB})

		stdout, stderr, exitCode := runTick(t, dir, "dep", "remove", "--quiet", "tick-aaa111", "tick-bbb222")
		if exitCode != 0 {
			t.Fatalf("tick dep remove --quiet tick-aaa111 tick-bbb222 exit code = %d, want 0", exitCode)
		}
		if stdout != "" {
			t.Errorf("tick dep remove --quiet tick-aaa111 tick-bbb222 stdout = %q, want it to be empty with --quiet", stdout)
		}
		if stderr != "" {
			t.Errorf("tick dep remove --quiet tick-aaa111 tick-bbb222 stderr = %q, want it to be empty on success", stderr)
		}
	})

	t.Run("it errors when fewer than two IDs provided (remove)", func(t *testing.T) {
		dir, _ := setupTickProject(t)

		_, stderr, exitCode := runTick(t, dir, "dep", "remove", "tick-aaa111")
		if exitCode != 2 {
			t.Errorf("tick dep remove tick-aaa111 exit code = %d, want 2", exitCode)
		}
		if want := "Error: two task IDs are required\nUsage: tick dep remove <id> <blocked-by-id>\n"; stderr != want {
			t.Errorf("tick dep remove tick-aaa111 stderr = %q, want %q", stderr, want)
		}
	})

	t.Run("it errors when no IDs provided (remove)", func(t *testing.T) {
		dir, _ := setupTickProject(t)

		_, stderr, exitCode := runTick(t, dir, "dep", "remove")
		if exitCode != 2 {
			t.Errorf("tick dep remove exit code = %d, want 2", exitCode)
		}
		if want := "Error: two task IDs are required\nUsage: tick dep remove <id> <blocked-by-id>\n"; stderr != want {
			t.Errorf("tick dep remove stderr = %q, want %q", stderr, want)
		}
	})

	t.Run("it persists via atomic write (remove)", func(t *testing.T) {
		taskA := tasktest.New("tick-aaa111", tasktest.Titled("Task A"), tasktest.BlockedBy("tick-bbb222"))
		taskB := tasktest.New("tick-bbb222", tasktest.Titled("Task B"))
		dir, tickDir := setupTickProjectWithTasks(t, []task.Task{taskA, taskB})

		_, _, exitCode := runTick(t, dir, "dep", "remove", "tick-aaa111", "tick-bbb222")
		if exitCode != 0 {
			t.Fatalf("tick dep remove tick-aaa111 tick-bbb222 exit code = %d, want 0", exitCode)
		}

		// Read back from disk to confirm persistence
		tasks := readPersistedTasks(t, tickDir)
		if len(tasks) != 2 {
			t.Fatalf("len(tasks) = %d, want 2 tasks", len(tasks))
		}
		found := findTask(t, tasks, "tick-aaa111")
		if len(found.BlockedBy) != 0 {
			t.Errorf("persisted blocked_by = %v, want empty", found.BlockedBy)
		}
	})

	t.Run("remove errors when blocked_by_id is a stale reference", func(t *testing.T) {
		// Task has a stale ref in blocked_by that no longer exists as a task.
		// ResolveID catches this before the mutation.
		taskA := tasktest.New("tick-aaa111", tasktest.Titled("Task A"), tasktest.BlockedBy("tick-delete"))
		dir, _ := setupTickProjectWithTasks(t, []task.Task{taskA})

		_, stderr, exitCode := runTick(t, dir, "dep", "remove", "tick-aaa111", "tick-delete")
		if exitCode != 1 {
			t.Errorf("tick dep remove tick-aaa111 tick-delete exit code = %d, want 1", exitCode)
		}
		if want := "Error: task \"tick-delete\" not found\n"; stderr != want {
			t.Errorf("tick dep remove tick-aaa111 tick-delete stderr = %q, want %q", stderr, want)
		}
	})
}

func TestDepAddPartialID(t *testing.T) {

	t.Run("it adds a dependency using partial IDs for both args", func(t *testing.T) {
		taskA := tasktest.New("tick-a3f1b2", tasktest.Titled("Task A"))
		taskB := tasktest.New("tick-b2c3d4", tasktest.Titled("Task B"))
		dir, tickDir := setupTickProjectWithTasks(t, []task.Task{taskA, taskB})

		_, _, exitCode := runTick(t, dir, "dep", "add", "a3f", "b2c")
		if exitCode != 0 {
			t.Fatalf("tick dep add a3f b2c exit code = %d, want 0", exitCode)
		}

		tasks := readPersistedTasks(t, tickDir)
		found := findTask(t, tasks, "tick-a3f1b2")
		if len(found.BlockedBy) != 1 || found.BlockedBy[0] != "tick-b2c3d4" {
			t.Errorf("blocked_by = %v, want [tick-b2c3d4]", found.BlockedBy)
		}
	})

	t.Run("it resolves mixed full and partial IDs in dep add", func(t *testing.T) {
		taskA := tasktest.New("tick-a3f1b2", tasktest.Titled("Task A"))
		taskB := tasktest.New("tick-b2c3d4", tasktest.Titled("Task B"))
		dir, tickDir := setupTickProjectWithTasks(t, []task.Task{taskA, taskB})

		_, _, exitCode := runTick(t, dir, "dep", "add", "tick-a3f1b2", "b2c")
		if exitCode != 0 {
			t.Fatalf("tick dep add tick-a3f1b2 b2c exit code = %d, want 0", exitCode)
		}

		tasks := readPersistedTasks(t, tickDir)
		found := findTask(t, tasks, "tick-a3f1b2")
		if len(found.BlockedBy) != 1 || found.BlockedBy[0] != "tick-b2c3d4" {
			t.Errorf("blocked_by = %v, want [tick-b2c3d4]", found.BlockedBy)
		}
	})

	t.Run("it errors when both partial IDs resolve to the same task", func(t *testing.T) {
		taskA := tasktest.New("tick-a3f1b2", tasktest.Titled("Task A"))
		dir, _ := setupTickProjectWithTasks(t, []task.Task{taskA})

		_, stderr, exitCode := runTick(t, dir, "dep", "add", "a3f", "a3f")
		if exitCode != 1 {
			t.Errorf("tick dep add a3f a3f exit code = %d, want 1", exitCode)
		}
		if want := "Error: cannot add dependency: it would make the cycle tick-a3f1b2 → tick-a3f1b2\n"; stderr != want {
			t.Errorf("tick dep add a3f a3f stderr = %q, want %q", stderr, want)
		}
	})

	t.Run("it errors with ambiguous prefix in first arg of dep add", func(t *testing.T) {
		taskA := tasktest.New("tick-a3f1b2", tasktest.Titled("Task A"))
		taskA2 := tasktest.New("tick-a3f9c8", tasktest.Titled("Task A2"))
		taskB := tasktest.New("tick-b2c3d4", tasktest.Titled("Task B"))
		dir, _ := setupTickProjectWithTasks(t, []task.Task{taskA, taskA2, taskB})

		_, stderr, exitCode := runTick(t, dir, "dep", "add", "a3f", "b2c")
		if exitCode != 1 {
			t.Errorf("tick dep add a3f b2c exit code = %d, want 1", exitCode)
		}
		if want := "Error: ambiguous ID \"a3f\" matches: tick-a3f1b2, tick-a3f9c8\n"; stderr != want {
			t.Errorf("tick dep add a3f b2c stderr = %q, want %q", stderr, want)
		}
	})

	t.Run("it errors with ambiguous prefix in second arg of dep add", func(t *testing.T) {
		taskA := tasktest.New("tick-a3f1b2", tasktest.Titled("Task A"))
		taskB := tasktest.New("tick-b2c3d4", tasktest.Titled("Task B1"))
		taskB2 := tasktest.New("tick-b2c9e8", tasktest.Titled("Task B2"))
		dir, _ := setupTickProjectWithTasks(t, []task.Task{taskA, taskB, taskB2})

		_, stderr, exitCode := runTick(t, dir, "dep", "add", "a3f", "b2c")
		if exitCode != 1 {
			t.Errorf("tick dep add a3f b2c exit code = %d, want 1", exitCode)
		}
		if want := "Error: ambiguous ID \"b2c\" matches: tick-b2c3d4, tick-b2c9e8\n"; stderr != want {
			t.Errorf("tick dep add a3f b2c stderr = %q, want %q", stderr, want)
		}
	})

	t.Run("it errors with not-found prefix in dep add first arg", func(t *testing.T) {
		taskB := tasktest.New("tick-b2c3d4", tasktest.Titled("Task B"))
		dir, _ := setupTickProjectWithTasks(t, []task.Task{taskB})

		_, stderr, exitCode := runTick(t, dir, "dep", "add", "zzz", "b2c")
		if exitCode != 1 {
			t.Errorf("tick dep add zzz b2c exit code = %d, want 1", exitCode)
		}
		if want := "Error: task \"zzz\" not found\n"; stderr != want {
			t.Errorf("tick dep add zzz b2c stderr = %q, want %q", stderr, want)
		}
	})

	t.Run("it still works with full IDs in dep add", func(t *testing.T) {
		taskA := tasktest.New("tick-a3f1b2", tasktest.Titled("Task A"))
		taskB := tasktest.New("tick-b2c3d4", tasktest.Titled("Task B"))
		dir, tickDir := setupTickProjectWithTasks(t, []task.Task{taskA, taskB})

		_, _, exitCode := runTick(t, dir, "dep", "add", "tick-a3f1b2", "tick-b2c3d4")
		if exitCode != 0 {
			t.Fatalf("tick dep add tick-a3f1b2 tick-b2c3d4 exit code = %d, want 0", exitCode)
		}

		tasks := readPersistedTasks(t, tickDir)
		found := findTask(t, tasks, "tick-a3f1b2")
		if len(found.BlockedBy) != 1 || found.BlockedBy[0] != "tick-b2c3d4" {
			t.Errorf("blocked_by = %v, want [tick-b2c3d4]", found.BlockedBy)
		}
	})
}

func TestDepRemovePartialID(t *testing.T) {

	t.Run("it removes a dependency using partial IDs for both args", func(t *testing.T) {
		taskA := tasktest.New("tick-a3f1b2", tasktest.Titled("Task A"), tasktest.BlockedBy("tick-b2c3d4"))
		taskB := tasktest.New("tick-b2c3d4", tasktest.Titled("Task B"))
		dir, tickDir := setupTickProjectWithTasks(t, []task.Task{taskA, taskB})

		_, _, exitCode := runTick(t, dir, "dep", "remove", "a3f", "b2c")
		if exitCode != 0 {
			t.Fatalf("tick dep remove a3f b2c exit code = %d, want 0", exitCode)
		}

		tasks := readPersistedTasks(t, tickDir)
		found := findTask(t, tasks, "tick-a3f1b2")
		if len(found.BlockedBy) != 0 {
			t.Errorf("blocked_by = %v, want empty", found.BlockedBy)
		}
	})

	t.Run("it errors with not-found prefix in dep remove", func(t *testing.T) {
		taskA := tasktest.New("tick-a3f1b2", tasktest.Titled("Task A"), tasktest.BlockedBy("tick-b2c3d4"))
		taskB := tasktest.New("tick-b2c3d4", tasktest.Titled("Task B"))
		dir, _ := setupTickProjectWithTasks(t, []task.Task{taskA, taskB})

		_, stderr, exitCode := runTick(t, dir, "dep", "remove", "zzz", "b2c")
		if exitCode != 1 {
			t.Errorf("tick dep remove zzz b2c exit code = %d, want 1", exitCode)
		}
		if want := "Error: task \"zzz\" not found\n"; stderr != want {
			t.Errorf("tick dep remove zzz b2c stderr = %q, want %q", stderr, want)
		}
	})

	t.Run("it still works with full IDs in dep remove", func(t *testing.T) {
		taskA := tasktest.New("tick-a3f1b2", tasktest.Titled("Task A"), tasktest.BlockedBy("tick-b2c3d4"))
		taskB := tasktest.New("tick-b2c3d4", tasktest.Titled("Task B"))
		dir, tickDir := setupTickProjectWithTasks(t, []task.Task{taskA, taskB})

		_, _, exitCode := runTick(t, dir, "dep", "remove", "tick-a3f1b2", "tick-b2c3d4")
		if exitCode != 0 {
			t.Fatalf("tick dep remove tick-a3f1b2 tick-b2c3d4 exit code = %d, want 0", exitCode)
		}

		tasks := readPersistedTasks(t, tickDir)
		found := findTask(t, tasks, "tick-a3f1b2")
		if len(found.BlockedBy) != 0 {
			t.Errorf("blocked_by = %v, want empty", found.BlockedBy)
		}
	})
}

func TestDepRmReturnsError(t *testing.T) {
	t.Run("it returns unknown sub-command error for dep rm", func(t *testing.T) {
		taskA := tasktest.New("tick-aaa111", tasktest.Titled("Task A"), tasktest.BlockedBy("tick-bbb222"))
		taskB := tasktest.New("tick-bbb222", tasktest.Titled("Task B"))
		dir, _ := setupTickProjectWithTasks(t, []task.Task{taskA, taskB})

		_, stderr, exitCode := runTick(t, dir, "dep", "rm", "tick-aaa111", "tick-bbb222")
		if exitCode != 2 {
			t.Errorf("tick dep rm tick-aaa111 tick-bbb222 exit code = %d, want 2", exitCode)
		}
		if want := "Error: unknown dep sub-command \"rm\"\nUsage: tick dep add <id> <blocked-by-id>\n       tick dep remove <id> <blocked-by-id>\n       tick dep tree [<id>]\n"; stderr != want {
			t.Errorf("tick dep rm tick-aaa111 tick-bbb222 stderr = %q, want %q", stderr, want)
		}
	})
}

func TestDepNoSubcommand(t *testing.T) {
	t.Run("it errors when no sub-subcommand given", func(t *testing.T) {
		dir, _ := setupTickProject(t)

		_, stderr, exitCode := runTick(t, dir, "dep")
		if exitCode != 2 {
			t.Errorf("tick dep exit code = %d, want 2", exitCode)
		}
		if want := "Error: sub-command is required\nUsage: tick dep add <id> <blocked-by-id>\n       tick dep remove <id> <blocked-by-id>\n       tick dep tree [<id>]\n"; stderr != want {
			t.Errorf("tick dep stderr = %q, want %q", stderr, want)
		}
	})
}
