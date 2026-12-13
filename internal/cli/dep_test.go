package cli

import (
	"bytes"
	"strings"
	"testing"
	"time"

	"github.com/leeovery/tick/internal/task"
)

// runDep runs a tick dep command and returns stdout, stderr, and exit code.
// Uses IsTTY=true to default to PrettyFormatter for consistent test output.
func runDep(t *testing.T, dir string, args ...string) (stdout string, stderr string, exitCode int) {
	t.Helper()
	var stdoutBuf, stderrBuf bytes.Buffer
	app := &App{
		Stdout: &stdoutBuf,
		Stderr: &stderrBuf,
		Getwd:  func() (string, error) { return dir, nil },
		IsTTY:  true,
	}
	fullArgs := append([]string{"tick", "dep"}, args...)
	code := app.Run(fullArgs)
	return stdoutBuf.String(), stderrBuf.String(), code
}

func TestDepAdd(t *testing.T) {
	now := time.Now().UTC().Truncate(time.Second)

	t.Run("it adds a dependency between two existing tasks", func(t *testing.T) {
		taskA := task.Task{
			ID: "tick-aaa111", Title: "Task A", Status: task.StatusOpen,
			Priority: 2, Created: now, Updated: now,
		}
		taskB := task.Task{
			ID: "tick-bbb222", Title: "Task B", Status: task.StatusOpen,
			Priority: 2, Created: now, Updated: now,
		}
		dir, tickDir := setupTickProjectWithTasks(t, []task.Task{taskA, taskB})

		_, _, exitCode := runDep(t, dir, "add", "tick-aaa111", "tick-bbb222")
		if exitCode != 0 {
			t.Fatalf("exit code = %d, want 0", exitCode)
		}

		tasks := readPersistedTasks(t, tickDir)
		var found task.Task
		for _, tk := range tasks {
			if tk.ID == "tick-aaa111" {
				found = tk
				break
			}
		}
		if len(found.BlockedBy) != 1 || found.BlockedBy[0] != "tick-bbb222" {
			t.Errorf("blocked_by = %v, want [tick-bbb222]", found.BlockedBy)
		}
	})

	t.Run("it outputs confirmation on success (add)", func(t *testing.T) {
		taskA := task.Task{
			ID: "tick-aaa111", Title: "Task A", Status: task.StatusOpen,
			Priority: 2, Created: now, Updated: now,
		}
		taskB := task.Task{
			ID: "tick-bbb222", Title: "Task B", Status: task.StatusOpen,
			Priority: 2, Created: now, Updated: now,
		}
		dir, _ := setupTickProjectWithTasks(t, []task.Task{taskA, taskB})

		stdout, _, exitCode := runDep(t, dir, "add", "tick-aaa111", "tick-bbb222")
		if exitCode != 0 {
			t.Fatalf("exit code = %d, want 0", exitCode)
		}

		expected := "Dependency added: tick-aaa111 blocked by tick-bbb222\n"
		if stdout != expected {
			t.Errorf("stdout = %q, want %q", stdout, expected)
		}
	})

	t.Run("it updates task's updated timestamp (add)", func(t *testing.T) {
		pastTime := now.Add(-1 * time.Hour)
		taskA := task.Task{
			ID: "tick-aaa111", Title: "Task A", Status: task.StatusOpen,
			Priority: 2, Created: pastTime, Updated: pastTime,
		}
		taskB := task.Task{
			ID: "tick-bbb222", Title: "Task B", Status: task.StatusOpen,
			Priority: 2, Created: pastTime, Updated: pastTime,
		}
		dir, tickDir := setupTickProjectWithTasks(t, []task.Task{taskA, taskB})

		before := time.Now().UTC().Truncate(time.Second)
		_, _, exitCode := runDep(t, dir, "add", "tick-aaa111", "tick-bbb222")
		if exitCode != 0 {
			t.Fatalf("exit code = %d, want 0", exitCode)
		}
		after := time.Now().UTC().Truncate(time.Second).Add(time.Second)

		tasks := readPersistedTasks(t, tickDir)
		var found task.Task
		for _, tk := range tasks {
			if tk.ID == "tick-aaa111" {
				found = tk
				break
			}
		}
		if found.Updated.Before(before) || found.Updated.After(after) {
			t.Errorf("updated = %v, want between %v and %v", found.Updated, before, after)
		}
	})

	t.Run("it errors when task_id not found (add)", func(t *testing.T) {
		taskB := task.Task{
			ID: "tick-bbb222", Title: "Task B", Status: task.StatusOpen,
			Priority: 2, Created: now, Updated: now,
		}
		dir, _ := setupTickProjectWithTasks(t, []task.Task{taskB})

		_, stderr, exitCode := runDep(t, dir, "add", "tick-nonexist", "tick-bbb222")
		if exitCode != 1 {
			t.Errorf("exit code = %d, want 1", exitCode)
		}
		if !strings.Contains(stderr, "not found") {
			t.Errorf("stderr should contain 'not found', got %q", stderr)
		}
	})

	t.Run("it errors when blocked_by_id not found (add)", func(t *testing.T) {
		taskA := task.Task{
			ID: "tick-aaa111", Title: "Task A", Status: task.StatusOpen,
			Priority: 2, Created: now, Updated: now,
		}
		dir, _ := setupTickProjectWithTasks(t, []task.Task{taskA})

		_, stderr, exitCode := runDep(t, dir, "add", "tick-aaa111", "tick-nonexist")
		if exitCode != 1 {
			t.Errorf("exit code = %d, want 1", exitCode)
		}
		if !strings.Contains(stderr, "not found") {
			t.Errorf("stderr should contain 'not found', got %q", stderr)
		}
	})

	t.Run("it errors on duplicate dependency (add)", func(t *testing.T) {
		taskA := task.Task{
			ID: "tick-aaa111", Title: "Task A", Status: task.StatusOpen,
			Priority: 2, BlockedBy: []string{"tick-bbb222"},
			Created: now, Updated: now,
		}
		taskB := task.Task{
			ID: "tick-bbb222", Title: "Task B", Status: task.StatusOpen,
			Priority: 2, Created: now, Updated: now,
		}
		dir, _ := setupTickProjectWithTasks(t, []task.Task{taskA, taskB})

		_, stderr, exitCode := runDep(t, dir, "add", "tick-aaa111", "tick-bbb222")
		if exitCode != 1 {
			t.Errorf("exit code = %d, want 1", exitCode)
		}
		if !strings.Contains(stderr, "already") {
			t.Errorf("stderr should contain 'already', got %q", stderr)
		}
	})

	t.Run("it errors on self-reference (add)", func(t *testing.T) {
		taskA := task.Task{
			ID: "tick-aaa111", Title: "Task A", Status: task.StatusOpen,
			Priority: 2, Created: now, Updated: now,
		}
		dir, _ := setupTickProjectWithTasks(t, []task.Task{taskA})

		_, stderr, exitCode := runDep(t, dir, "add", "tick-aaa111", "tick-aaa111")
		if exitCode != 1 {
			t.Errorf("exit code = %d, want 1", exitCode)
		}
		if !strings.Contains(stderr, "cycle") {
			t.Errorf("stderr should contain 'cycle', got %q", stderr)
		}
	})

	t.Run("it errors when add creates cycle", func(t *testing.T) {
		// A blocked by B, now trying to add B blocked by A => cycle
		taskA := task.Task{
			ID: "tick-aaa111", Title: "Task A", Status: task.StatusOpen,
			Priority: 2, BlockedBy: []string{"tick-bbb222"},
			Created: now, Updated: now,
		}
		taskB := task.Task{
			ID: "tick-bbb222", Title: "Task B", Status: task.StatusOpen,
			Priority: 2, Created: now, Updated: now,
		}
		dir, _ := setupTickProjectWithTasks(t, []task.Task{taskA, taskB})

		_, stderr, exitCode := runDep(t, dir, "add", "tick-bbb222", "tick-aaa111")
		if exitCode != 1 {
			t.Errorf("exit code = %d, want 1", exitCode)
		}
		if !strings.Contains(stderr, "cycle") {
			t.Errorf("stderr should contain 'cycle', got %q", stderr)
		}
	})

	t.Run("it errors when add creates child-blocked-by-parent", func(t *testing.T) {
		parentTask := task.Task{
			ID: "tick-ppp111", Title: "Parent", Status: task.StatusOpen,
			Priority: 2, Created: now, Updated: now,
		}
		childTask := task.Task{
			ID: "tick-ccc111", Title: "Child", Status: task.StatusOpen,
			Priority: 2, Parent: "tick-ppp111",
			Created: now, Updated: now,
		}
		dir, _ := setupTickProjectWithTasks(t, []task.Task{parentTask, childTask})

		_, stderr, exitCode := runDep(t, dir, "add", "tick-ccc111", "tick-ppp111")
		if exitCode != 1 {
			t.Errorf("exit code = %d, want 1", exitCode)
		}
		if !strings.Contains(stderr, "parent") {
			t.Errorf("stderr should contain 'parent', got %q", stderr)
		}
	})

	t.Run("it blocks adding dependency on cancelled task", func(t *testing.T) {
		closedAt := now
		taskA := task.Task{
			ID: "tick-aaa111", Title: "Task A", Status: task.StatusOpen,
			Priority: 2, Created: now, Updated: now,
		}
		taskB := task.Task{
			ID: "tick-bbb222", Title: "Task B", Status: task.StatusCancelled,
			Priority: 2, Created: now, Updated: now, Closed: &closedAt,
		}
		dir, _ := setupTickProjectWithTasks(t, []task.Task{taskA, taskB})

		_, stderr, exitCode := runDep(t, dir, "add", "tick-aaa111", "tick-bbb222")
		if exitCode != 1 {
			t.Errorf("exit code = %d, want 1", exitCode)
		}
		if !strings.Contains(stderr, "cannot add dependency on cancelled task") {
			t.Errorf("stderr should contain cancelled task message, got %q", stderr)
		}
	})

	t.Run("it normalizes IDs to lowercase (add)", func(t *testing.T) {
		taskA := task.Task{
			ID: "tick-aaa111", Title: "Task A", Status: task.StatusOpen,
			Priority: 2, Created: now, Updated: now,
		}
		taskB := task.Task{
			ID: "tick-bbb222", Title: "Task B", Status: task.StatusOpen,
			Priority: 2, Created: now, Updated: now,
		}
		dir, tickDir := setupTickProjectWithTasks(t, []task.Task{taskA, taskB})

		stdout, _, exitCode := runDep(t, dir, "add", "TICK-AAA111", "TICK-BBB222")
		if exitCode != 0 {
			t.Fatalf("exit code = %d, want 0", exitCode)
		}

		tasks := readPersistedTasks(t, tickDir)
		var found task.Task
		for _, tk := range tasks {
			if tk.ID == "tick-aaa111" {
				found = tk
				break
			}
		}
		if len(found.BlockedBy) != 1 || found.BlockedBy[0] != "tick-bbb222" {
			t.Errorf("blocked_by = %v, want [tick-bbb222]", found.BlockedBy)
		}
		// Output should use lowercase IDs
		if !strings.Contains(stdout, "tick-aaa111") || !strings.Contains(stdout, "tick-bbb222") {
			t.Errorf("stdout should contain lowercase IDs, got %q", stdout)
		}
	})

	t.Run("it suppresses output with --quiet (add)", func(t *testing.T) {
		taskA := task.Task{
			ID: "tick-aaa111", Title: "Task A", Status: task.StatusOpen,
			Priority: 2, Created: now, Updated: now,
		}
		taskB := task.Task{
			ID: "tick-bbb222", Title: "Task B", Status: task.StatusOpen,
			Priority: 2, Created: now, Updated: now,
		}
		dir, _ := setupTickProjectWithTasks(t, []task.Task{taskA, taskB})

		stdout, stderr, exitCode := runDep(t, dir, "add", "--quiet", "tick-aaa111", "tick-bbb222")
		if exitCode != 0 {
			t.Fatalf("exit code = %d, want 0", exitCode)
		}
		if stdout != "" {
			t.Errorf("stdout should be empty with --quiet, got %q", stdout)
		}
		if stderr != "" {
			t.Errorf("stderr should be empty on success, got %q", stderr)
		}
	})

	t.Run("it errors when fewer than two IDs provided (add)", func(t *testing.T) {
		dir, _ := setupTickProject(t)

		_, stderr, exitCode := runDep(t, dir, "add", "tick-aaa111")
		if exitCode != 2 {
			t.Errorf("exit code = %d, want 2", exitCode)
		}
		if !strings.Contains(stderr, "Usage:") {
			t.Errorf("stderr should contain usage hint, got %q", stderr)
		}
	})

	t.Run("it errors when no IDs provided (add)", func(t *testing.T) {
		dir, _ := setupTickProject(t)

		_, stderr, exitCode := runDep(t, dir, "add")
		if exitCode != 2 {
			t.Errorf("exit code = %d, want 2", exitCode)
		}
		if !strings.Contains(stderr, "Usage:") {
			t.Errorf("stderr should contain usage hint, got %q", stderr)
		}
	})

	t.Run("it persists via atomic write (add)", func(t *testing.T) {
		taskA := task.Task{
			ID: "tick-aaa111", Title: "Task A", Status: task.StatusOpen,
			Priority: 2, Created: now, Updated: now,
		}
		taskB := task.Task{
			ID: "tick-bbb222", Title: "Task B", Status: task.StatusOpen,
			Priority: 2, Created: now, Updated: now,
		}
		dir, tickDir := setupTickProjectWithTasks(t, []task.Task{taskA, taskB})

		_, _, exitCode := runDep(t, dir, "add", "tick-aaa111", "tick-bbb222")
		if exitCode != 0 {
			t.Fatalf("exit code = %d, want 0", exitCode)
		}

		// Read back from disk to confirm persistence
		tasks := readPersistedTasks(t, tickDir)
		if len(tasks) != 2 {
			t.Fatalf("expected 2 tasks, got %d", len(tasks))
		}
		var found task.Task
		for _, tk := range tasks {
			if tk.ID == "tick-aaa111" {
				found = tk
				break
			}
		}
		if len(found.BlockedBy) != 1 || found.BlockedBy[0] != "tick-bbb222" {
			t.Errorf("persisted blocked_by = %v, want [tick-bbb222]", found.BlockedBy)
		}
	})
}

func TestDepRemove(t *testing.T) {
	now := time.Now().UTC().Truncate(time.Second)

	t.Run("it removes an existing dependency", func(t *testing.T) {
		taskA := task.Task{
			ID: "tick-aaa111", Title: "Task A", Status: task.StatusOpen,
			Priority: 2, BlockedBy: []string{"tick-bbb222"},
			Created: now, Updated: now,
		}
		taskB := task.Task{
			ID: "tick-bbb222", Title: "Task B", Status: task.StatusOpen,
			Priority: 2, Created: now, Updated: now,
		}
		dir, tickDir := setupTickProjectWithTasks(t, []task.Task{taskA, taskB})

		_, _, exitCode := runDep(t, dir, "remove", "tick-aaa111", "tick-bbb222")
		if exitCode != 0 {
			t.Fatalf("exit code = %d, want 0", exitCode)
		}

		tasks := readPersistedTasks(t, tickDir)
		var found task.Task
		for _, tk := range tasks {
			if tk.ID == "tick-aaa111" {
				found = tk
				break
			}
		}
		if len(found.BlockedBy) != 0 {
			t.Errorf("blocked_by = %v, want empty", found.BlockedBy)
		}
	})

	t.Run("it outputs confirmation on success (remove)", func(t *testing.T) {
		taskA := task.Task{
			ID: "tick-aaa111", Title: "Task A", Status: task.StatusOpen,
			Priority: 2, BlockedBy: []string{"tick-bbb222"},
			Created: now, Updated: now,
		}
		taskB := task.Task{
			ID: "tick-bbb222", Title: "Task B", Status: task.StatusOpen,
			Priority: 2, Created: now, Updated: now,
		}
		dir, _ := setupTickProjectWithTasks(t, []task.Task{taskA, taskB})

		stdout, _, exitCode := runDep(t, dir, "remove", "tick-aaa111", "tick-bbb222")
		if exitCode != 0 {
			t.Fatalf("exit code = %d, want 0", exitCode)
		}

		expected := "Dependency removed: tick-aaa111 no longer blocked by tick-bbb222\n"
		if stdout != expected {
			t.Errorf("stdout = %q, want %q", stdout, expected)
		}
	})

	t.Run("it updates task's updated timestamp (remove)", func(t *testing.T) {
		pastTime := now.Add(-1 * time.Hour)
		taskA := task.Task{
			ID: "tick-aaa111", Title: "Task A", Status: task.StatusOpen,
			Priority: 2, BlockedBy: []string{"tick-bbb222"},
			Created: pastTime, Updated: pastTime,
		}
		taskB := task.Task{
			ID: "tick-bbb222", Title: "Task B", Status: task.StatusOpen,
			Priority: 2, Created: pastTime, Updated: pastTime,
		}
		dir, tickDir := setupTickProjectWithTasks(t, []task.Task{taskA, taskB})

		before := time.Now().UTC().Truncate(time.Second)
		_, _, exitCode := runDep(t, dir, "remove", "tick-aaa111", "tick-bbb222")
		if exitCode != 0 {
			t.Fatalf("exit code = %d, want 0", exitCode)
		}
		after := time.Now().UTC().Truncate(time.Second).Add(time.Second)

		tasks := readPersistedTasks(t, tickDir)
		var found task.Task
		for _, tk := range tasks {
			if tk.ID == "tick-aaa111" {
				found = tk
				break
			}
		}
		if found.Updated.Before(before) || found.Updated.After(after) {
			t.Errorf("updated = %v, want between %v and %v", found.Updated, before, after)
		}
	})

	t.Run("it errors when task_id not found (remove)", func(t *testing.T) {
		taskB := task.Task{
			ID: "tick-bbb222", Title: "Task B", Status: task.StatusOpen,
			Priority: 2, Created: now, Updated: now,
		}
		dir, _ := setupTickProjectWithTasks(t, []task.Task{taskB})

		_, stderr, exitCode := runDep(t, dir, "remove", "tick-nonexist", "tick-bbb222")
		if exitCode != 1 {
			t.Errorf("exit code = %d, want 1", exitCode)
		}
		if !strings.Contains(stderr, "not found") {
			t.Errorf("stderr should contain 'not found', got %q", stderr)
		}
	})

	t.Run("it errors when dependency not found in blocked_by (remove)", func(t *testing.T) {
		taskA := task.Task{
			ID: "tick-aaa111", Title: "Task A", Status: task.StatusOpen,
			Priority: 2, Created: now, Updated: now,
		}
		taskB := task.Task{
			ID: "tick-bbb222", Title: "Task B", Status: task.StatusOpen,
			Priority: 2, Created: now, Updated: now,
		}
		dir, _ := setupTickProjectWithTasks(t, []task.Task{taskA, taskB})

		_, stderr, exitCode := runDep(t, dir, "remove", "tick-aaa111", "tick-bbb222")
		if exitCode != 1 {
			t.Errorf("exit code = %d, want 1", exitCode)
		}
		if !strings.Contains(stderr, "not a dependency") {
			t.Errorf("stderr should contain 'not a dependency', got %q", stderr)
		}
	})

	t.Run("it normalizes IDs to lowercase (remove)", func(t *testing.T) {
		taskA := task.Task{
			ID: "tick-aaa111", Title: "Task A", Status: task.StatusOpen,
			Priority: 2, BlockedBy: []string{"tick-bbb222"},
			Created: now, Updated: now,
		}
		taskB := task.Task{
			ID: "tick-bbb222", Title: "Task B", Status: task.StatusOpen,
			Priority: 2, Created: now, Updated: now,
		}
		dir, tickDir := setupTickProjectWithTasks(t, []task.Task{taskA, taskB})

		stdout, _, exitCode := runDep(t, dir, "remove", "TICK-AAA111", "TICK-BBB222")
		if exitCode != 0 {
			t.Fatalf("exit code = %d, want 0", exitCode)
		}

		tasks := readPersistedTasks(t, tickDir)
		var found task.Task
		for _, tk := range tasks {
			if tk.ID == "tick-aaa111" {
				found = tk
				break
			}
		}
		if len(found.BlockedBy) != 0 {
			t.Errorf("blocked_by = %v, want empty", found.BlockedBy)
		}
		// Output should use lowercase IDs
		if !strings.Contains(stdout, "tick-aaa111") || !strings.Contains(stdout, "tick-bbb222") {
			t.Errorf("stdout should contain lowercase IDs, got %q", stdout)
		}
	})

	t.Run("it suppresses output with --quiet (remove)", func(t *testing.T) {
		taskA := task.Task{
			ID: "tick-aaa111", Title: "Task A", Status: task.StatusOpen,
			Priority: 2, BlockedBy: []string{"tick-bbb222"},
			Created: now, Updated: now,
		}
		taskB := task.Task{
			ID: "tick-bbb222", Title: "Task B", Status: task.StatusOpen,
			Priority: 2, Created: now, Updated: now,
		}
		dir, _ := setupTickProjectWithTasks(t, []task.Task{taskA, taskB})

		stdout, stderr, exitCode := runDep(t, dir, "remove", "--quiet", "tick-aaa111", "tick-bbb222")
		if exitCode != 0 {
			t.Fatalf("exit code = %d, want 0", exitCode)
		}
		if stdout != "" {
			t.Errorf("stdout should be empty with --quiet, got %q", stdout)
		}
		if stderr != "" {
			t.Errorf("stderr should be empty on success, got %q", stderr)
		}
	})

	t.Run("it errors when fewer than two IDs provided (remove)", func(t *testing.T) {
		dir, _ := setupTickProject(t)

		_, stderr, exitCode := runDep(t, dir, "remove", "tick-aaa111")
		if exitCode != 2 {
			t.Errorf("exit code = %d, want 2", exitCode)
		}
		if !strings.Contains(stderr, "Usage:") {
			t.Errorf("stderr should contain usage hint, got %q", stderr)
		}
	})

	t.Run("it errors when no IDs provided (remove)", func(t *testing.T) {
		dir, _ := setupTickProject(t)

		_, stderr, exitCode := runDep(t, dir, "remove")
		if exitCode != 2 {
			t.Errorf("exit code = %d, want 2", exitCode)
		}
		if !strings.Contains(stderr, "Usage:") {
			t.Errorf("stderr should contain usage hint, got %q", stderr)
		}
	})

	t.Run("it persists via atomic write (remove)", func(t *testing.T) {
		taskA := task.Task{
			ID: "tick-aaa111", Title: "Task A", Status: task.StatusOpen,
			Priority: 2, BlockedBy: []string{"tick-bbb222"},
			Created: now, Updated: now,
		}
		taskB := task.Task{
			ID: "tick-bbb222", Title: "Task B", Status: task.StatusOpen,
			Priority: 2, Created: now, Updated: now,
		}
		dir, tickDir := setupTickProjectWithTasks(t, []task.Task{taskA, taskB})

		_, _, exitCode := runDep(t, dir, "remove", "tick-aaa111", "tick-bbb222")
		if exitCode != 0 {
			t.Fatalf("exit code = %d, want 0", exitCode)
		}

		// Read back from disk to confirm persistence
		tasks := readPersistedTasks(t, tickDir)
		if len(tasks) != 2 {
			t.Fatalf("expected 2 tasks, got %d", len(tasks))
		}
		var found task.Task
		for _, tk := range tasks {
			if tk.ID == "tick-aaa111" {
				found = tk
				break
			}
		}
		if len(found.BlockedBy) != 0 {
			t.Errorf("persisted blocked_by = %v, want empty", found.BlockedBy)
		}
	})

	t.Run("remove errors when blocked_by_id is a stale reference", func(t *testing.T) {
		// Task has a stale ref in blocked_by that no longer exists as a task.
		// ResolveID catches this before the mutation.
		taskA := task.Task{
			ID: "tick-aaa111", Title: "Task A", Status: task.StatusOpen,
			Priority: 2, BlockedBy: []string{"tick-delete"},
			Created: now, Updated: now,
		}
		dir, _ := setupTickProjectWithTasks(t, []task.Task{taskA})

		_, stderr, exitCode := runDep(t, dir, "remove", "tick-aaa111", "tick-delete")
		if exitCode != 1 {
			t.Errorf("exit code = %d, want 1", exitCode)
		}
		if !strings.Contains(stderr, "not found") {
			t.Errorf("stderr should contain 'not found', got %q", stderr)
		}
	})
}

func TestDepAddPartialID(t *testing.T) {
	now := time.Now().UTC().Truncate(time.Second)

	t.Run("it adds a dependency using partial IDs for both args", func(t *testing.T) {
		taskA := task.Task{
			ID: "tick-a3f1b2", Title: "Task A", Status: task.StatusOpen,
			Priority: 2, Created: now, Updated: now,
		}
		taskB := task.Task{
			ID: "tick-b2c3d4", Title: "Task B", Status: task.StatusOpen,
			Priority: 2, Created: now, Updated: now,
		}
		dir, tickDir := setupTickProjectWithTasks(t, []task.Task{taskA, taskB})

		_, _, exitCode := runDep(t, dir, "add", "a3f", "b2c")
		if exitCode != 0 {
			t.Fatalf("exit code = %d, want 0", exitCode)
		}

		tasks := readPersistedTasks(t, tickDir)
		var found task.Task
		for _, tk := range tasks {
			if tk.ID == "tick-a3f1b2" {
				found = tk
				break
			}
		}
		if len(found.BlockedBy) != 1 || found.BlockedBy[0] != "tick-b2c3d4" {
			t.Errorf("blocked_by = %v, want [tick-b2c3d4]", found.BlockedBy)
		}
	})

	t.Run("it resolves mixed full and partial IDs in dep add", func(t *testing.T) {
		taskA := task.Task{
			ID: "tick-a3f1b2", Title: "Task A", Status: task.StatusOpen,
			Priority: 2, Created: now, Updated: now,
		}
		taskB := task.Task{
			ID: "tick-b2c3d4", Title: "Task B", Status: task.StatusOpen,
			Priority: 2, Created: now, Updated: now,
		}
		dir, tickDir := setupTickProjectWithTasks(t, []task.Task{taskA, taskB})

		_, _, exitCode := runDep(t, dir, "add", "tick-a3f1b2", "b2c")
		if exitCode != 0 {
			t.Fatalf("exit code = %d, want 0", exitCode)
		}

		tasks := readPersistedTasks(t, tickDir)
		var found task.Task
		for _, tk := range tasks {
			if tk.ID == "tick-a3f1b2" {
				found = tk
				break
			}
		}
		if len(found.BlockedBy) != 1 || found.BlockedBy[0] != "tick-b2c3d4" {
			t.Errorf("blocked_by = %v, want [tick-b2c3d4]", found.BlockedBy)
		}
	})

	t.Run("it errors when both partial IDs resolve to the same task", func(t *testing.T) {
		taskA := task.Task{
			ID: "tick-a3f1b2", Title: "Task A", Status: task.StatusOpen,
			Priority: 2, Created: now, Updated: now,
		}
		dir, _ := setupTickProjectWithTasks(t, []task.Task{taskA})

		_, stderr, exitCode := runDep(t, dir, "add", "a3f", "a3f")
		if exitCode != 1 {
			t.Errorf("exit code = %d, want 1", exitCode)
		}
		if !strings.Contains(stderr, "cycle") {
			t.Errorf("stderr should contain 'cycle', got %q", stderr)
		}
	})

	t.Run("it errors with ambiguous prefix in first arg of dep add", func(t *testing.T) {
		taskA := task.Task{
			ID: "tick-a3f1b2", Title: "Task A", Status: task.StatusOpen,
			Priority: 2, Created: now, Updated: now,
		}
		taskA2 := task.Task{
			ID: "tick-a3f9c8", Title: "Task A2", Status: task.StatusOpen,
			Priority: 2, Created: now, Updated: now,
		}
		taskB := task.Task{
			ID: "tick-b2c3d4", Title: "Task B", Status: task.StatusOpen,
			Priority: 2, Created: now, Updated: now,
		}
		dir, _ := setupTickProjectWithTasks(t, []task.Task{taskA, taskA2, taskB})

		_, stderr, exitCode := runDep(t, dir, "add", "a3f", "b2c")
		if exitCode != 1 {
			t.Errorf("exit code = %d, want 1", exitCode)
		}
		if !strings.Contains(stderr, "ambiguous") {
			t.Errorf("stderr should contain 'ambiguous', got %q", stderr)
		}
	})

	t.Run("it errors with ambiguous prefix in second arg of dep add", func(t *testing.T) {
		taskA := task.Task{
			ID: "tick-a3f1b2", Title: "Task A", Status: task.StatusOpen,
			Priority: 2, Created: now, Updated: now,
		}
		taskB := task.Task{
			ID: "tick-b2c3d4", Title: "Task B1", Status: task.StatusOpen,
			Priority: 2, Created: now, Updated: now,
		}
		taskB2 := task.Task{
			ID: "tick-b2c9e8", Title: "Task B2", Status: task.StatusOpen,
			Priority: 2, Created: now, Updated: now,
		}
		dir, _ := setupTickProjectWithTasks(t, []task.Task{taskA, taskB, taskB2})

		_, stderr, exitCode := runDep(t, dir, "add", "a3f", "b2c")
		if exitCode != 1 {
			t.Errorf("exit code = %d, want 1", exitCode)
		}
		if !strings.Contains(stderr, "ambiguous") {
			t.Errorf("stderr should contain 'ambiguous', got %q", stderr)
		}
	})

	t.Run("it errors with not-found prefix in dep add first arg", func(t *testing.T) {
		taskB := task.Task{
			ID: "tick-b2c3d4", Title: "Task B", Status: task.StatusOpen,
			Priority: 2, Created: now, Updated: now,
		}
		dir, _ := setupTickProjectWithTasks(t, []task.Task{taskB})

		_, stderr, exitCode := runDep(t, dir, "add", "zzz", "b2c")
		if exitCode != 1 {
			t.Errorf("exit code = %d, want 1", exitCode)
		}
		if !strings.Contains(stderr, "not found") {
			t.Errorf("stderr should contain 'not found', got %q", stderr)
		}
	})

	t.Run("it still works with full IDs in dep add", func(t *testing.T) {
		taskA := task.Task{
			ID: "tick-a3f1b2", Title: "Task A", Status: task.StatusOpen,
			Priority: 2, Created: now, Updated: now,
		}
		taskB := task.Task{
			ID: "tick-b2c3d4", Title: "Task B", Status: task.StatusOpen,
			Priority: 2, Created: now, Updated: now,
		}
		dir, tickDir := setupTickProjectWithTasks(t, []task.Task{taskA, taskB})

		_, _, exitCode := runDep(t, dir, "add", "tick-a3f1b2", "tick-b2c3d4")
		if exitCode != 0 {
			t.Fatalf("exit code = %d, want 0", exitCode)
		}

		tasks := readPersistedTasks(t, tickDir)
		var found task.Task
		for _, tk := range tasks {
			if tk.ID == "tick-a3f1b2" {
				found = tk
				break
			}
		}
		if len(found.BlockedBy) != 1 || found.BlockedBy[0] != "tick-b2c3d4" {
			t.Errorf("blocked_by = %v, want [tick-b2c3d4]", found.BlockedBy)
		}
	})
}

func TestDepRemovePartialID(t *testing.T) {
	now := time.Now().UTC().Truncate(time.Second)

	t.Run("it removes a dependency using partial IDs for both args", func(t *testing.T) {
		taskA := task.Task{
			ID: "tick-a3f1b2", Title: "Task A", Status: task.StatusOpen,
			Priority: 2, BlockedBy: []string{"tick-b2c3d4"},
			Created: now, Updated: now,
		}
		taskB := task.Task{
			ID: "tick-b2c3d4", Title: "Task B", Status: task.StatusOpen,
			Priority: 2, Created: now, Updated: now,
		}
		dir, tickDir := setupTickProjectWithTasks(t, []task.Task{taskA, taskB})

		_, _, exitCode := runDep(t, dir, "remove", "a3f", "b2c")
		if exitCode != 0 {
			t.Fatalf("exit code = %d, want 0", exitCode)
		}

		tasks := readPersistedTasks(t, tickDir)
		var found task.Task
		for _, tk := range tasks {
			if tk.ID == "tick-a3f1b2" {
				found = tk
				break
			}
		}
		if len(found.BlockedBy) != 0 {
			t.Errorf("blocked_by = %v, want empty", found.BlockedBy)
		}
	})

	t.Run("it errors with not-found prefix in dep remove", func(t *testing.T) {
		taskA := task.Task{
			ID: "tick-a3f1b2", Title: "Task A", Status: task.StatusOpen,
			Priority: 2, BlockedBy: []string{"tick-b2c3d4"},
			Created: now, Updated: now,
		}
		taskB := task.Task{
			ID: "tick-b2c3d4", Title: "Task B", Status: task.StatusOpen,
			Priority: 2, Created: now, Updated: now,
		}
		dir, _ := setupTickProjectWithTasks(t, []task.Task{taskA, taskB})

		_, stderr, exitCode := runDep(t, dir, "remove", "zzz", "b2c")
		if exitCode != 1 {
			t.Errorf("exit code = %d, want 1", exitCode)
		}
		if !strings.Contains(stderr, "not found") {
			t.Errorf("stderr should contain 'not found', got %q", stderr)
		}
	})

	t.Run("it still works with full IDs in dep remove", func(t *testing.T) {
		taskA := task.Task{
			ID: "tick-a3f1b2", Title: "Task A", Status: task.StatusOpen,
			Priority: 2, BlockedBy: []string{"tick-b2c3d4"},
			Created: now, Updated: now,
		}
		taskB := task.Task{
			ID: "tick-b2c3d4", Title: "Task B", Status: task.StatusOpen,
			Priority: 2, Created: now, Updated: now,
		}
		dir, tickDir := setupTickProjectWithTasks(t, []task.Task{taskA, taskB})

		_, _, exitCode := runDep(t, dir, "remove", "tick-a3f1b2", "tick-b2c3d4")
		if exitCode != 0 {
			t.Fatalf("exit code = %d, want 0", exitCode)
		}

		tasks := readPersistedTasks(t, tickDir)
		var found task.Task
		for _, tk := range tasks {
			if tk.ID == "tick-a3f1b2" {
				found = tk
				break
			}
		}
		if len(found.BlockedBy) != 0 {
			t.Errorf("blocked_by = %v, want empty", found.BlockedBy)
		}
	})
}

func TestDepRmReturnsError(t *testing.T) {
	t.Run("it returns unknown sub-command error for dep rm", func(t *testing.T) {
		now := time.Now().UTC().Truncate(time.Second)
		taskA := task.Task{
			ID: "tick-aaa111", Title: "Task A", Status: task.StatusOpen,
			Priority: 2, BlockedBy: []string{"tick-bbb222"},
			Created: now, Updated: now,
		}
		taskB := task.Task{
			ID: "tick-bbb222", Title: "Task B", Status: task.StatusOpen,
			Priority: 2, Created: now, Updated: now,
		}
		dir, _ := setupTickProjectWithTasks(t, []task.Task{taskA, taskB})

		_, stderr, exitCode := runDep(t, dir, "rm", "tick-aaa111", "tick-bbb222")
		if exitCode != 2 {
			t.Errorf("exit code = %d, want 2", exitCode)
		}
		if want := "Error: unknown dep sub-command \"rm\"\nUsage: tick dep <add|remove|tree> <task_id> <blocked_by_id>\n"; stderr != want {
			t.Errorf("stderr = %q, want %q", stderr, want)
		}
	})
}

func TestDepNoSubcommand(t *testing.T) {
	t.Run("it errors when no sub-subcommand given", func(t *testing.T) {
		dir, _ := setupTickProject(t)

		_, stderr, exitCode := runDep(t, dir)
		if exitCode != 2 {
			t.Errorf("exit code = %d, want 2", exitCode)
		}
		if !strings.Contains(stderr, "Usage:") {
			t.Errorf("stderr should contain usage hint, got %q", stderr)
		}
	})
}
