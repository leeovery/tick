package cli

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/leeovery/tick/internal/storage"
	"github.com/leeovery/tick/internal/task"
	"github.com/leeovery/tick/internal/task/tasktest"
)

// promptRefusingWriter refuses its first write, the prompt, and accepts the
// rest.
type promptRefusingWriter struct {
	refused bool
}

func (w *promptRefusingWriter) Write(p []byte) (int, error) {
	if !w.refused {
		w.refused = true
		return 0, errStdoutFull
	}
	return len(p), nil
}

func TestRunRemove(t *testing.T) {

	t.Run("it removes a single task from JSONL when --force is provided", func(t *testing.T) {
		taskA := tasktest.New("tick-abc123", tasktest.Titled("Task to remove"))
		taskB := tasktest.New("tick-def456", tasktest.Titled("Task to keep"))
		dir, tickDir := setupTickProjectWithTasks(t, []task.Task{taskA, taskB})

		_, _, exitCode := runTick(t, dir, "remove", "tick-abc123", "--force")
		if exitCode != 0 {
			t.Fatalf("tick remove tick-abc123 --force exit code = %d, want 0", exitCode)
		}

		tasks := readPersistedTasks(t, tickDir)
		if len(tasks) != 1 {
			t.Fatalf("len(tasks) = %d, want 1 task", len(tasks))
		}
		if tasks[0].ID != "tick-def456" {
			t.Errorf("remaining task ID = %q, want %q", tasks[0].ID, "tick-def456")
		}
	})

	t.Run("it matches task ID case-insensitively", func(t *testing.T) {
		taskA := tasktest.New("tick-abc123", tasktest.Titled("Task to remove"))
		dir, tickDir := setupTickProjectWithTasks(t, []task.Task{taskA})

		_, _, exitCode := runTick(t, dir, "remove", "TICK-ABC123", "--force")
		if exitCode != 0 {
			t.Fatalf("tick remove TICK-ABC123 --force exit code = %d, want 0", exitCode)
		}

		tasks := readPersistedTasks(t, tickDir)
		if len(tasks) != 0 {
			t.Fatalf("len(tasks) = %d, want 0 tasks", len(tasks))
		}
	})

	t.Run("it cleans up BlockedBy references on surviving tasks", func(t *testing.T) {
		taskA := tasktest.New("tick-abc123", tasktest.Titled("Blocker task"))
		taskB := tasktest.New("tick-def456", tasktest.Titled("Blocked task"), tasktest.BlockedBy("tick-abc123"))
		taskC := tasktest.New("tick-ghi789", tasktest.Titled("Also blocked"), tasktest.BlockedBy("tick-abc123", "tick-def456"))
		dir, tickDir := setupTickProjectWithTasks(t, []task.Task{taskA, taskB, taskC})

		_, _, exitCode := runTick(t, dir, "remove", "tick-abc123", "--force")
		if exitCode != 0 {
			t.Fatalf("tick remove tick-abc123 --force exit code = %d, want 0", exitCode)
		}

		tasks := readPersistedTasks(t, tickDir)
		if len(tasks) != 2 {
			t.Fatalf("len(tasks) = %d, want 2 tasks", len(tasks))
		}

		for _, tk := range tasks {
			for _, dep := range tk.BlockedBy {
				if dep == "tick-abc123" {
					t.Errorf("task %s still has tick-abc123 in BlockedBy", tk.ID)
				}
			}
			if !tk.Updated.Equal(testStamp) {
				t.Errorf("task %s updated = %v, want %v, stamped as its blocked_by changed", tk.ID, tk.Updated, testStamp)
			}
		}

		// taskC should still have tick-def456 in BlockedBy
		tk := findTask(t, tasks, "tick-ghi789")
		if len(tk.BlockedBy) != 1 || tk.BlockedBy[0] != "tick-def456" {
			t.Errorf("task tick-ghi789 BlockedBy = %v, want [tick-def456]", tk.BlockedBy)
		}
	})

	t.Run("it reports dependency-updated tasks in RemovalResult", func(t *testing.T) {
		taskA := tasktest.New("tick-abc123", tasktest.Titled("Blocker"))
		taskB := tasktest.New("tick-def456", tasktest.Titled("Blocked one"), tasktest.BlockedBy("tick-abc123"))
		taskC := tasktest.New("tick-ghi789", tasktest.Titled("Blocked two"), tasktest.BlockedBy("tick-abc123"))
		dir, _ := setupTickProjectWithTasks(t, []task.Task{taskA, taskB, taskC})

		stdout, _, exitCode := runTick(t, dir, "--pretty", "remove", "tick-abc123", "--force")
		if exitCode != 0 {
			t.Fatalf("tick --pretty remove tick-abc123 --force exit code = %d, want 0", exitCode)
		}

		// Output should mention dependency updates for both tasks
		if !strings.Contains(stdout, "tick-def456") {
			t.Errorf("tick --pretty remove tick-abc123 --force stdout = %q, want it to mention tick-def456 in dep update", stdout)
		}
		if !strings.Contains(stdout, "tick-ghi789") {
			t.Errorf("tick --pretty remove tick-abc123 --force stdout = %q, want it to mention tick-ghi789 in dep update", stdout)
		}
		if !strings.Contains(stdout, "Updated dependencies") {
			t.Errorf("tick --pretty remove tick-abc123 --force stdout = %q, want it to contain 'Updated dependencies'", stdout)
		}
	})

	t.Run("it outputs removal through formatter when not quiet", func(t *testing.T) {
		taskA := tasktest.New("tick-abc123", tasktest.Titled("My task"))
		dir, _ := setupTickProjectWithTasks(t, []task.Task{taskA})

		stdout, _, exitCode := runTick(t, dir, "--pretty", "remove", "tick-abc123", "--force")
		if exitCode != 0 {
			t.Fatalf("tick --pretty remove tick-abc123 --force exit code = %d, want 0", exitCode)
		}

		if !strings.Contains(stdout, "Removed tick-abc123") {
			t.Errorf("tick --pretty remove tick-abc123 --force stdout = %q, want it to contain 'Removed tick-abc123'", stdout)
		}
		if !strings.Contains(stdout, "My task") {
			t.Errorf("tick --pretty remove tick-abc123 --force stdout = %q, want it to contain task title", stdout)
		}
	})

	t.Run("it suppresses output with --quiet flag", func(t *testing.T) {
		taskA := tasktest.New("tick-abc123", tasktest.Titled("My task"))
		dir, _ := setupTickProjectWithTasks(t, []task.Task{taskA})

		stdout, stderr, exitCode := runTick(t, dir, "remove", "--quiet", "tick-abc123", "--force")
		if exitCode != 0 {
			t.Fatalf("tick remove --quiet tick-abc123 --force exit code = %d, want 0", exitCode)
		}
		if stdout != "" {
			t.Errorf("tick remove --quiet tick-abc123 --force stdout = %q, want it to be empty with --quiet", stdout)
		}
		if stderr != "" {
			t.Errorf("tick remove --quiet tick-abc123 --force stderr = %q, want it to be empty on success", stderr)
		}
	})

	t.Run("it aborts when --force is omitted and stdin is empty (EOF)", func(t *testing.T) {
		taskA := tasktest.New("tick-abc123", tasktest.Titled("My task"))
		dir, _ := setupTickProjectWithTasks(t, []task.Task{taskA})

		_, stderr, exitCode := runTick(t, dir, "remove", "tick-abc123")
		if exitCode != 1 {
			t.Errorf("tick remove tick-abc123 exit code = %d, want 1", exitCode)
		}
		if want := "Remove task tick-abc123 \"My task\"? [y/N] Aborted.\n"; stderr != want {
			t.Errorf("tick remove tick-abc123 stderr = %q, want %q", stderr, want)
		}
	})

	t.Run("it errors when no task ID is provided", func(t *testing.T) {
		dir, _ := setupTickProject(t)

		_, stderr, exitCode := runTick(t, dir, "remove", "--force")
		if exitCode != 2 {
			t.Errorf("tick remove --force exit code = %d, want 2", exitCode)
		}
		if want := "Error: task ID is required\nUsage: tick remove <id> [<id>...] [flags]\n"; stderr != want {
			t.Errorf("tick remove --force stderr = %q, want %q", stderr, want)
		}
	})

	t.Run("it errors when task ID is not found", func(t *testing.T) {
		dir, _ := setupTickProject(t)

		_, stderr, exitCode := runTick(t, dir, "remove", "tick-nonexist", "--force")
		if exitCode != 1 {
			t.Errorf("tick remove tick-nonexist --force exit code = %d, want 1", exitCode)
		}
		if want := "Error: task \"tick-nonexist\" not found\n"; stderr != want {
			t.Errorf("tick remove tick-nonexist --force stderr = %q, want %q", stderr, want)
		}
	})

	t.Run("it dispatches remove command through App.Run", func(t *testing.T) {
		taskA := tasktest.New("tick-abc123", tasktest.Titled("Dispatch test"))
		dir, tickDir := setupTickProjectWithTasks(t, []task.Task{taskA})

		_, stderr, code := runTick(t, dir, "remove", "tick-abc123", "--force")
		if code != 0 {
			t.Fatalf("tick remove tick-abc123 --force exit code = %d, want 0; stderr = %q", code, stderr)
		}

		tasks := readPersistedTasks(t, tickDir)
		if len(tasks) != 0 {
			t.Errorf("len(tasks) = %d, want 0 tasks after remove", len(tasks))
		}
	})

	t.Run("it removes nothing when the confirmation prompt cannot be shown", func(t *testing.T) {
		taskA := tasktest.New("tick-abc123", tasktest.Titled("Unseen prompt"))
		dir, tickDir := setupTickProjectWithTasks(t, []task.Task{taskA})

		app := newTestApp(t, inDir(dir), withStdin(strings.NewReader("y\n")), withStderr(&promptRefusingWriter{}))
		_, stderr, code := app.run(t, "remove", "tick-abc123")
		if code != 1 {
			t.Errorf("tick remove tick-abc123 exit code = %d, want 1", code)
		}
		if want := "Error: could not show the confirmation prompt: no space left on device\n"; stderr != want {
			t.Errorf("stderr after the prompt = %q, want %q", stderr, want)
		}

		if tasks := readPersistedTasks(t, tickDir); len(tasks) != 1 {
			t.Errorf("len(tasks) = %d, want 1: the task survives", len(tasks))
		}
	})

	t.Run("it returns exact spec-mandated message when no arguments provided", func(t *testing.T) {
		dir, _ := setupTickProject(t)

		_, stderr, exitCode := runTick(t, dir, "remove")
		if exitCode != 2 {
			t.Errorf("tick remove exit code = %d, want 2", exitCode)
		}
		wantErr := "Error: task ID is required\nUsage: tick remove <id> [<id>...] [flags]\n"
		if stderr != wantErr {
			t.Errorf("stderr = %q, want %q", stderr, wantErr)
		}
	})

	t.Run("it returns not-found error for nonexistent task ID", func(t *testing.T) {
		dir, _ := setupTickProject(t)

		_, stderr, exitCode := runTick(t, dir, "remove", "tick-nonexist", "--force")
		if exitCode != 1 {
			t.Errorf("tick remove tick-nonexist --force exit code = %d, want 1", exitCode)
		}
		wantErr := "Error: task \"tick-nonexist\" not found\n"
		if stderr != wantErr {
			t.Errorf("stderr = %q, want %q", stderr, wantErr)
		}
	})

	t.Run("it includes Stdin field on App struct and threads to RunRemove", func(t *testing.T) {
		taskA := tasktest.New("tick-abc123", tasktest.Titled("Stdin test"))
		dir, tickDir := setupTickProjectWithTasks(t, []task.Task{taskA})

		app := newTestApp(t, inDir(dir), withStdin(strings.NewReader("y\n")))
		_, stderr, code := app.run(t, "remove", "tick-abc123")
		if code != 0 {
			t.Fatalf("tick remove tick-abc123 exit code = %d, want 0; stderr = %q", code, stderr)
		}

		tasks := readPersistedTasks(t, tickDir)
		if len(tasks) != 0 {
			t.Errorf("len(tasks) = %d, want 0: the confirmed task removed", len(tasks))
		}
	})

	t.Run("it passes nil stdin safely for non-remove commands", func(t *testing.T) {
		dir, _ := setupTickProject(t)

		// Run a non-remove command (list) with nil Stdin — should not panic or error.
		_, stderr, code := newTestApp(t, inDir(dir), withStdin(nil)).run(t, "list")
		if code != 0 {
			t.Errorf("tick list exit code = %d, want 0; stderr = %q", code, stderr)
		}
	})

	t.Run("it returns exact spec-mandated message when only --force provided without ID", func(t *testing.T) {
		dir, _ := setupTickProject(t)

		_, stderr, exitCode := runTick(t, dir, "remove", "--force")
		if exitCode != 2 {
			t.Errorf("tick remove --force exit code = %d, want 2", exitCode)
		}
		wantErr := "Error: task ID is required\nUsage: tick remove <id> [<id>...] [flags]\n"
		if stderr != wantErr {
			t.Errorf("stderr = %q, want %q", stderr, wantErr)
		}
	})

	t.Run("it does not modify other tasks when removing one", func(t *testing.T) {
		taskA := tasktest.New("tick-abc123", tasktest.Titled("Task to remove"))
		taskB := tasktest.New(
			"tick-def456",
			tasktest.Titled("Untouched task"),
			tasktest.InProgress(),
			tasktest.Prioritised(3),
			tasktest.Described("Keep me intact"),
		)
		dir, tickDir := setupTickProjectWithTasks(t, []task.Task{taskA, taskB})

		_, _, exitCode := runTick(t, dir, "remove", "tick-abc123", "--force")
		if exitCode != 0 {
			t.Fatalf("tick remove tick-abc123 --force exit code = %d, want 0", exitCode)
		}

		tasks := readPersistedTasks(t, tickDir)
		if len(tasks) != 1 {
			t.Fatalf("len(tasks) = %d, want 1 task", len(tasks))
		}
		if tasks[0].ID != "tick-def456" {
			t.Errorf("remaining task ID = %q, want %q", tasks[0].ID, "tick-def456")
		}
		if tasks[0].Title != "Untouched task" {
			t.Errorf("title = %q, want %q", tasks[0].Title, "Untouched task")
		}
		if tasks[0].Status != task.StatusInProgress {
			t.Errorf("status = %q, want %q", tasks[0].Status, task.StatusInProgress)
		}
		if tasks[0].Priority != 3 {
			t.Errorf("priority = %d, want 3", tasks[0].Priority)
		}
		if tasks[0].Description != "Keep me intact" {
			t.Errorf("description = %q, want %q", tasks[0].Description, "Keep me intact")
		}
	})

	t.Run("it prompts for confirmation on stderr when --force is not provided", func(t *testing.T) {
		taskA := tasktest.New("tick-abc123", tasktest.Titled("My task"))
		dir, _ := setupTickProjectWithTasks(t, []task.Task{taskA})

		_, stderr, _ := newTestApp(t, inDir(dir), withStdin(strings.NewReader("n\n"))).run(t, "remove", "tick-abc123")
		if want := "Remove task tick-abc123 \"My task\"? [y/N] Aborted.\n"; stderr != want {
			t.Errorf("tick remove tick-abc123 stderr = %q, want %q", stderr, want)
		}
	})

	t.Run("it proceeds with removal when user enters y", func(t *testing.T) {
		taskA := tasktest.New("tick-abc123", tasktest.Titled("Confirm me"))
		dir, tickDir := setupTickProjectWithTasks(t, []task.Task{taskA})

		stdout, _, exitCode := newTestApp(t, inDir(dir), withStdin(strings.NewReader("y\n"))).run(t, "--pretty", "remove", "tick-abc123")
		if exitCode != 0 {
			t.Fatalf("tick --pretty remove tick-abc123 exit code = %d, want 0", exitCode)
		}

		tasks := readPersistedTasks(t, tickDir)
		if len(tasks) != 0 {
			t.Errorf("len(tasks) = %d, want 0 tasks after confirmed remove", len(tasks))
		}
		if !strings.Contains(stdout, "Removed tick-abc123") {
			t.Errorf("tick --pretty remove tick-abc123 stdout = %q, want it to contain 'Removed tick-abc123'", stdout)
		}
	})

	t.Run("it proceeds with removal when user enters Y (uppercase)", func(t *testing.T) {
		taskA := tasktest.New("tick-abc123", tasktest.Titled("Upper Y"))
		dir, tickDir := setupTickProjectWithTasks(t, []task.Task{taskA})

		_, _, exitCode := newTestApp(t, inDir(dir), withStdin(strings.NewReader("Y\n"))).run(t, "remove", "tick-abc123")
		if exitCode != 0 {
			t.Fatalf("tick remove tick-abc123 exit code = %d, want 0", exitCode)
		}

		tasks := readPersistedTasks(t, tickDir)
		if len(tasks) != 0 {
			t.Errorf("len(tasks) = %d, want 0 tasks after confirmed remove", len(tasks))
		}
	})

	t.Run("it proceeds with removal when user enters yes", func(t *testing.T) {
		taskA := tasktest.New("tick-abc123", tasktest.Titled("Yes test"))
		dir, tickDir := setupTickProjectWithTasks(t, []task.Task{taskA})

		_, _, exitCode := newTestApp(t, inDir(dir), withStdin(strings.NewReader("yes\n"))).run(t, "remove", "tick-abc123")
		if exitCode != 0 {
			t.Fatalf("tick remove tick-abc123 exit code = %d, want 0", exitCode)
		}

		tasks := readPersistedTasks(t, tickDir)
		if len(tasks) != 0 {
			t.Errorf("len(tasks) = %d, want 0 tasks after confirmed remove", len(tasks))
		}
	})

	t.Run("it proceeds with removal when user enters YES (case-insensitive)", func(t *testing.T) {
		taskA := tasktest.New("tick-abc123", tasktest.Titled("YES test"))
		dir, tickDir := setupTickProjectWithTasks(t, []task.Task{taskA})

		_, _, exitCode := newTestApp(t, inDir(dir), withStdin(strings.NewReader("YES\n"))).run(t, "remove", "tick-abc123")
		if exitCode != 0 {
			t.Fatalf("tick remove tick-abc123 exit code = %d, want 0", exitCode)
		}

		tasks := readPersistedTasks(t, tickDir)
		if len(tasks) != 0 {
			t.Errorf("len(tasks) = %d, want 0 tasks after confirmed remove", len(tasks))
		}
	})

	t.Run("it aborts when user presses Enter (empty input)", func(t *testing.T) {
		taskA := tasktest.New("tick-abc123", tasktest.Titled("Empty enter"))
		dir, tickDir := setupTickProjectWithTasks(t, []task.Task{taskA})

		_, stderr, exitCode := newTestApp(t, inDir(dir), withStdin(strings.NewReader("\n"))).run(t, "remove", "tick-abc123")
		if exitCode != 1 {
			t.Errorf("tick remove tick-abc123 exit code = %d, want 1", exitCode)
		}
		if want := "Remove task tick-abc123 \"Empty enter\"? [y/N] Aborted.\n"; stderr != want {
			t.Errorf("tick remove tick-abc123 stderr = %q, want %q", stderr, want)
		}

		tasks := readPersistedTasks(t, tickDir)
		if len(tasks) != 1 {
			t.Errorf("len(tasks) = %d, want 1 task (no removal)", len(tasks))
		}
	})

	t.Run("it aborts when user enters n", func(t *testing.T) {
		taskA := tasktest.New("tick-abc123", tasktest.Titled("No test"))
		dir, tickDir := setupTickProjectWithTasks(t, []task.Task{taskA})

		_, stderr, exitCode := newTestApp(t, inDir(dir), withStdin(strings.NewReader("n\n"))).run(t, "remove", "tick-abc123")
		if exitCode != 1 {
			t.Errorf("tick remove tick-abc123 exit code = %d, want 1", exitCode)
		}
		if want := "Remove task tick-abc123 \"No test\"? [y/N] Aborted.\n"; stderr != want {
			t.Errorf("tick remove tick-abc123 stderr = %q, want %q", stderr, want)
		}

		tasks := readPersistedTasks(t, tickDir)
		if len(tasks) != 1 {
			t.Errorf("len(tasks) = %d, want 1 task (no removal)", len(tasks))
		}
	})

	t.Run("it aborts when user enters arbitrary text", func(t *testing.T) {
		taskA := tasktest.New("tick-abc123", tasktest.Titled("Arbitrary test"))
		dir, _ := setupTickProjectWithTasks(t, []task.Task{taskA})

		_, stderr, exitCode := newTestApp(t, inDir(dir), withStdin(strings.NewReader("maybe\n"))).run(t, "remove", "tick-abc123")
		if exitCode != 1 {
			t.Errorf("tick remove tick-abc123 exit code = %d, want 1", exitCode)
		}
		if want := "Remove task tick-abc123 \"Arbitrary test\"? [y/N] Aborted.\n"; stderr != want {
			t.Errorf("tick remove tick-abc123 stderr = %q, want %q", stderr, want)
		}
	})

	t.Run("it trims whitespace from user input before comparing", func(t *testing.T) {
		taskA := tasktest.New("tick-abc123", tasktest.Titled("Trim test"))
		dir, tickDir := setupTickProjectWithTasks(t, []task.Task{taskA})

		_, _, exitCode := newTestApp(t, inDir(dir), withStdin(strings.NewReader("  y  \n"))).run(t, "remove", "tick-abc123")
		if exitCode != 0 {
			t.Fatalf("tick remove tick-abc123 exit code = %d, want 0", exitCode)
		}

		tasks := readPersistedTasks(t, tickDir)
		if len(tasks) != 0 {
			t.Errorf("len(tasks) = %d, want 0 tasks after confirmed remove", len(tasks))
		}
	})

	t.Run("it writes Aborted message to stderr on decline", func(t *testing.T) {
		taskA := tasktest.New("tick-abc123", tasktest.Titled("Abort stderr test"))
		dir, _ := setupTickProjectWithTasks(t, []task.Task{taskA})

		_, stderr, exitCode := newTestApp(t, inDir(dir), withStdin(strings.NewReader("n\n"))).run(t, "remove", "tick-abc123")
		if exitCode != 1 {
			t.Errorf("tick remove tick-abc123 exit code = %d, want 1", exitCode)
		}
		if want := "Remove task tick-abc123 \"Abort stderr test\"? [y/N] Aborted.\n"; stderr != want {
			t.Errorf("tick remove tick-abc123 stderr = %q, want %q", stderr, want)
		}
	})

	t.Run("it does not write to stdout on abort", func(t *testing.T) {
		taskA := tasktest.New("tick-abc123", tasktest.Titled("No stdout test"))
		dir, _ := setupTickProjectWithTasks(t, []task.Task{taskA})

		stdout, _, exitCode := newTestApp(t, inDir(dir), withStdin(strings.NewReader("n\n"))).run(t, "--pretty", "remove", "tick-abc123")
		if exitCode != 1 {
			t.Errorf("tick --pretty remove tick-abc123 exit code = %d, want 1", exitCode)
		}
		if stdout != "" {
			t.Errorf("tick --pretty remove tick-abc123 stdout = %q, want it to be empty on abort", stdout)
		}
	})

	t.Run("it skips prompt entirely when --force is provided", func(t *testing.T) {
		taskA := tasktest.New("tick-abc123", tasktest.Titled("Force test"))
		dir, tickDir := setupTickProjectWithTasks(t, []task.Task{taskA})

		_, stderr, exitCode := runTick(t, dir, "remove", "tick-abc123", "--force")
		if exitCode != 0 {
			t.Fatalf("tick remove tick-abc123 --force exit code = %d, want 0", exitCode)
		}

		// stderr should not contain the confirmation prompt.
		if want := ""; stderr != want {
			t.Errorf("tick remove tick-abc123 --force stderr = %q, want %q", stderr, want)
		}

		tasks := readPersistedTasks(t, tickDir)
		if len(tasks) != 0 {
			t.Errorf("len(tasks) = %d, want 0 tasks after forced remove", len(tasks))
		}
	})

	t.Run("it returns exit code 1 on abort without Error prefix via App.Run", func(t *testing.T) {
		taskA := tasktest.New("tick-abc123", tasktest.Titled("Exit code test"))
		dir, _ := setupTickProjectWithTasks(t, []task.Task{taskA})

		_, stderr, exitCode := newTestApp(t, inDir(dir), withStdin(strings.NewReader("n\n"))).run(t, "remove", "tick-abc123")
		if exitCode != 1 {
			t.Errorf("tick remove tick-abc123 exit code = %d, want 1", exitCode)
		}
		if want := "Remove task tick-abc123 \"Exit code test\"? [y/N] Aborted.\n"; stderr != want {
			t.Errorf("tick remove tick-abc123 stderr = %q, want %q", stderr, want)
		}
	})

	t.Run("it removes multiple tasks when all IDs are valid", func(t *testing.T) {
		taskA := tasktest.New("tick-aaa111", tasktest.Titled("First task"))
		taskB := tasktest.New("tick-bbb222", tasktest.Titled("Second task"))
		taskC := tasktest.New("tick-ccc333", tasktest.Titled("Survivor"))
		dir, tickDir := setupTickProjectWithTasks(t, []task.Task{taskA, taskB, taskC})

		stdout, _, exitCode := runTick(t, dir, "--pretty", "remove", "tick-aaa111", "tick-bbb222", "--force")
		if exitCode != 0 {
			t.Fatalf("tick --pretty remove tick-aaa111 tick-bbb222 --force exit code = %d, want 0", exitCode)
		}

		tasks := readPersistedTasks(t, tickDir)
		if len(tasks) != 1 {
			t.Fatalf("len(tasks) = %d, want 1 task", len(tasks))
		}
		if tasks[0].ID != "tick-ccc333" {
			t.Errorf("remaining task ID = %q, want %q", tasks[0].ID, "tick-ccc333")
		}

		// Output should mention both removed tasks.
		if !strings.Contains(stdout, "tick-aaa111") {
			t.Errorf("tick --pretty remove tick-aaa111 tick-bbb222 --force stdout = %q, want it to mention tick-aaa111", stdout)
		}
		if !strings.Contains(stdout, "tick-bbb222") {
			t.Errorf("tick --pretty remove tick-aaa111 tick-bbb222 --force stdout = %q, want it to mention tick-bbb222", stdout)
		}
	})

	t.Run("it fails with not-found error when first ID is valid but second is invalid", func(t *testing.T) {
		taskA := tasktest.New("tick-aaa111", tasktest.Titled("Valid task"))
		dir, tickDir := setupTickProjectWithTasks(t, []task.Task{taskA})

		_, stderr, exitCode := runTick(t, dir, "remove", "tick-aaa111", "tick-nonexist", "--force")
		if exitCode != 1 {
			t.Errorf("tick remove tick-aaa111 tick-nonexist --force exit code = %d, want 1", exitCode)
		}
		if want := "Error: task \"tick-nonexist\" not found\n"; stderr != want {
			t.Errorf("tick remove tick-aaa111 tick-nonexist --force stderr = %q, want %q", stderr, want)
		}

		// All-or-nothing: valid task must still exist.
		tasks := readPersistedTasks(t, tickDir)
		if len(tasks) != 1 {
			t.Fatalf("len(tasks) = %d, want 1 task (no removal)", len(tasks))
		}
		if tasks[0].ID != "tick-aaa111" {
			t.Errorf("task ID = %q, want %q", tasks[0].ID, "tick-aaa111")
		}
	})

	t.Run("it fails with not-found error when all IDs are invalid", func(t *testing.T) {
		taskA := tasktest.New("tick-aaa111", tasktest.Titled("Existing task"))
		dir, tickDir := setupTickProjectWithTasks(t, []task.Task{taskA})

		_, stderr, exitCode := runTick(t, dir, "remove", "tick-nonexist", "tick-alsofake", "--force")
		if exitCode != 1 {
			t.Errorf("tick remove tick-nonexist tick-alsofake --force exit code = %d, want 1", exitCode)
		}
		if want := "Error: task \"tick-nonexist\" not found\n"; stderr != want {
			t.Errorf("tick remove tick-nonexist tick-alsofake --force stderr = %q, want %q", stderr, want)
		}

		// No tasks should be removed.
		tasks := readPersistedTasks(t, tickDir)
		if len(tasks) != 1 {
			t.Fatalf("len(tasks) = %d, want 1 task (no removal)", len(tasks))
		}
	})

	t.Run("it removes zero tasks when any ID is invalid (all-or-nothing)", func(t *testing.T) {
		taskA := tasktest.New("tick-aaa111", tasktest.Titled("Keep me A"))
		taskB := tasktest.New("tick-bbb222", tasktest.Titled("Keep me B"))
		dir, tickDir := setupTickProjectWithTasks(t, []task.Task{taskA, taskB})

		_, _, exitCode := runTick(t, dir, "remove", "tick-aaa111", "tick-bbb222", "tick-fake99", "--force")
		if exitCode != 1 {
			t.Errorf("tick remove tick-aaa111 tick-bbb222 tick-fake99 --force exit code = %d, want 1", exitCode)
		}

		tasks := readPersistedTasks(t, tickDir)
		if len(tasks) != 2 {
			t.Fatalf("len(tasks) = %d, want 2 tasks (no removal)", len(tasks))
		}
	})

	t.Run("it reports the first invalid ID in the error message", func(t *testing.T) {
		taskA := tasktest.New("tick-aaa111", tasktest.Titled("Valid"))
		dir, _ := setupTickProjectWithTasks(t, []task.Task{taskA})

		_, stderr, exitCode := runTick(t, dir, "remove", "tick-aaa111", "tick-bad111", "tick-bad222", "--force")
		if exitCode != 1 {
			t.Errorf("tick remove tick-aaa111 tick-bad111 tick-bad222 --force exit code = %d, want 1", exitCode)
		}
		wantErr := "Error: task \"tick-bad111\" not found\n"
		if stderr != wantErr {
			t.Errorf("stderr = %q, want %q", stderr, wantErr)
		}
	})

	t.Run("it cleans up BlockedBy references for all removed task IDs", func(t *testing.T) {
		taskA := tasktest.New("tick-aaa111", tasktest.Titled("Blocker A"))
		taskB := tasktest.New("tick-bbb222", tasktest.Titled("Blocker B"))
		taskC := tasktest.New(
			"tick-ccc333",
			tasktest.Titled("Survivor blocked by both"),
			tasktest.BlockedBy("tick-aaa111", "tick-bbb222", "tick-ddd444"),
		)
		taskD := tasktest.New("tick-ddd444", tasktest.Titled("Another survivor"), tasktest.BlockedBy("tick-aaa111"))
		dir, tickDir := setupTickProjectWithTasks(t, []task.Task{taskA, taskB, taskC, taskD})

		_, _, exitCode := runTick(t, dir, "remove", "tick-aaa111", "tick-bbb222", "--force")
		if exitCode != 0 {
			t.Fatalf("tick remove tick-aaa111 tick-bbb222 --force exit code = %d, want 0", exitCode)
		}

		tasks := readPersistedTasks(t, tickDir)
		if len(tasks) != 2 {
			t.Fatalf("len(tasks) = %d, want 2 tasks", len(tasks))
		}

		for _, tk := range tasks {
			for _, dep := range tk.BlockedBy {
				if dep == "tick-aaa111" || dep == "tick-bbb222" {
					t.Errorf("task %s still has removed ID %s in BlockedBy", tk.ID, dep)
				}
			}
		}

		// taskC should retain only tick-ddd444.
		if c := findTask(t, tasks, "tick-ccc333"); len(c.BlockedBy) != 1 || c.BlockedBy[0] != "tick-ddd444" {
			t.Errorf("task tick-ccc333 BlockedBy = %v, want [tick-ddd444]", c.BlockedBy)
		}

		// taskD should have empty BlockedBy.
		if d := findTask(t, tasks, "tick-ddd444"); len(d.BlockedBy) != 0 {
			t.Errorf("task tick-ddd444 BlockedBy = %v, want []", d.BlockedBy)
		}
	})

	t.Run("it preserves single-ID removal behavior", func(t *testing.T) {
		taskA := tasktest.New("tick-aaa111", tasktest.Titled("Single remove"))
		taskB := tasktest.New("tick-bbb222", tasktest.Titled("Unrelated"))
		dir, tickDir := setupTickProjectWithTasks(t, []task.Task{taskA, taskB})

		stdout, _, exitCode := runTick(t, dir, "--pretty", "remove", "tick-aaa111", "--force")
		if exitCode != 0 {
			t.Fatalf("tick --pretty remove tick-aaa111 --force exit code = %d, want 0", exitCode)
		}

		tasks := readPersistedTasks(t, tickDir)
		if len(tasks) != 1 {
			t.Fatalf("len(tasks) = %d, want 1 task", len(tasks))
		}
		if tasks[0].ID != "tick-bbb222" {
			t.Errorf("remaining task ID = %q, want %q", tasks[0].ID, "tick-bbb222")
		}
		if !strings.Contains(stdout, "Removed tick-aaa111") {
			t.Errorf("tick --pretty remove tick-aaa111 --force stdout = %q, want it to contain 'Removed tick-aaa111'", stdout)
		}
	})

	// === Cascade integration tests (task 3-4) ===

	t.Run("it removes parent and all descendants when removing a parent with --force", func(t *testing.T) {
		parent := tasktest.New("tick-parent", tasktest.Titled("Parent task"))
		child1 := tasktest.New("tick-child1", tasktest.Titled("Child one"), tasktest.ChildOf("tick-parent"))
		child2 := tasktest.New("tick-child2", tasktest.Titled("Child two"), tasktest.ChildOf("tick-parent"))
		survivor := tasktest.New("tick-surviv", tasktest.Titled("Survivor"))
		dir, tickDir := setupTickProjectWithTasks(t, []task.Task{parent, child1, child2, survivor})

		_, _, exitCode := runTick(t, dir, "remove", "tick-parent", "--force")
		if exitCode != 0 {
			t.Fatalf("tick remove tick-parent --force exit code = %d, want 0", exitCode)
		}

		tasks := readPersistedTasks(t, tickDir)
		if len(tasks) != 1 {
			t.Fatalf("len(tasks) = %d, want 1 task", len(tasks))
		}
		if tasks[0].ID != "tick-surviv" {
			t.Errorf("remaining task ID = %q, want %q", tasks[0].ID, "tick-surviv")
		}
	})

	t.Run("it removes 3-level hierarchy (parent -> child -> grandchild) with --force", func(t *testing.T) {
		parent := tasktest.New("tick-parent", tasktest.Titled("Parent"))
		child := tasktest.New("tick-child0", tasktest.Titled("Child"), tasktest.ChildOf("tick-parent"))
		grandchild := tasktest.New("tick-grndch", tasktest.Titled("Grandchild"), tasktest.ChildOf("tick-child0"))
		survivor := tasktest.New("tick-surviv", tasktest.Titled("Survivor"))
		dir, tickDir := setupTickProjectWithTasks(t, []task.Task{parent, child, grandchild, survivor})

		_, _, exitCode := runTick(t, dir, "remove", "tick-parent", "--force")
		if exitCode != 0 {
			t.Fatalf("tick remove tick-parent --force exit code = %d, want 0", exitCode)
		}

		tasks := readPersistedTasks(t, tickDir)
		if len(tasks) != 1 {
			t.Fatalf("len(tasks) = %d, want 1 task", len(tasks))
		}
		if tasks[0].ID != "tick-surviv" {
			t.Errorf("remaining task ID = %q, want %q", tasks[0].ID, "tick-surviv")
		}
	})

	t.Run("it does not remove parent when removing a child with --force", func(t *testing.T) {
		parent := tasktest.New("tick-parent", tasktest.Titled("Parent"))
		child := tasktest.New("tick-child0", tasktest.Titled("Child"), tasktest.ChildOf("tick-parent"))
		dir, tickDir := setupTickProjectWithTasks(t, []task.Task{parent, child})

		_, _, exitCode := runTick(t, dir, "remove", "tick-child0", "--force")
		if exitCode != 0 {
			t.Fatalf("tick remove tick-child0 --force exit code = %d, want 0", exitCode)
		}

		tasks := readPersistedTasks(t, tickDir)
		if len(tasks) != 1 {
			t.Fatalf("len(tasks) = %d, want 1 task", len(tasks))
		}
		if tasks[0].ID != "tick-parent" {
			t.Errorf("remaining task ID = %q, want %q", tasks[0].ID, "tick-parent")
		}
	})

	t.Run("it does not remove siblings when removing a child with --force", func(t *testing.T) {
		parent := tasktest.New("tick-parent", tasktest.Titled("Parent"))
		child1 := tasktest.New("tick-child1", tasktest.Titled("Child one"), tasktest.ChildOf("tick-parent"))
		child2 := tasktest.New("tick-child2", tasktest.Titled("Child two"), tasktest.ChildOf("tick-parent"))
		dir, tickDir := setupTickProjectWithTasks(t, []task.Task{parent, child1, child2})

		_, _, exitCode := runTick(t, dir, "remove", "tick-child1", "--force")
		if exitCode != 0 {
			t.Fatalf("tick remove tick-child1 --force exit code = %d, want 0", exitCode)
		}

		tasks := readPersistedTasks(t, tickDir)
		if len(tasks) != 2 {
			t.Fatalf("len(tasks) = %d, want 2 tasks", len(tasks))
		}
		// Should have parent and child2 remaining.
		remaining := make(map[string]bool)
		for _, tk := range tasks {
			remaining[string(tk.ID)] = true
		}
		if !remaining["tick-parent"] {
			t.Errorf("expected tick-parent to remain")
		}
		if !remaining["tick-child2"] {
			t.Errorf("expected tick-child2 to remain")
		}
	})

	t.Run("it shows descendants in confirmation prompt when removing parent without --force", func(t *testing.T) {
		parent := tasktest.New("tick-parent", tasktest.Titled("Parent task"))
		child1 := tasktest.New("tick-child1", tasktest.Titled("Child one"), tasktest.ChildOf("tick-parent"))
		child2 := tasktest.New("tick-child2", tasktest.Titled("Child two"), tasktest.ChildOf("tick-parent"))
		dir, _ := setupTickProjectWithTasks(t, []task.Task{parent, child1, child2})

		_, stderr, _ := newTestApp(t, inDir(dir), withStdin(strings.NewReader("n\n"))).run(t, "remove", "tick-parent")

		// Prompt should mention target.
		if want := "Remove task tick-parent \"Parent task\"?\nWill also remove descendants:\n  tick-child1 \"Child one\"\n  tick-child2 \"Child two\"\nProceed? [y/N] Aborted.\n"; stderr != want {
			t.Errorf("tick remove tick-parent stderr = %q, want %q", stderr, want)
		}
	})

	t.Run("it leaves a descendant blocked by another descendant out of the dependencies it will update", func(t *testing.T) {
		parent := tasktest.New("tick-parent", tasktest.Titled("Parent task"))
		child1 := tasktest.New("tick-child1", tasktest.Titled("Child one"), tasktest.ChildOf("tick-parent"))
		child2 := tasktest.New(
			"tick-child2",
			tasktest.Titled("Child two"),
			tasktest.ChildOf("tick-parent"),
			tasktest.BlockedBy("tick-child1"),
		)
		dir, _ := setupTickProjectWithTasks(t, []task.Task{parent, child1, child2})

		_, stderr, _ := newTestApp(t, inDir(dir), withStdin(strings.NewReader("n\n"))).run(t, "remove", "tick-parent")

		want := "Remove task tick-parent \"Parent task\"?\n" +
			"Will also remove descendants:\n" +
			"  tick-child1 \"Child one\"\n" +
			"  tick-child2 \"Child two\"\n" +
			"Proceed? [y/N] Aborted.\n"
		if stderr != want {
			t.Errorf("tick remove tick-parent stderr = %q, want %q", stderr, want)
		}
	})

	t.Run("it shows affected dependency tasks in confirmation prompt", func(t *testing.T) {
		blocker := tasktest.New("tick-blockr", tasktest.Titled("Blocker"))
		blocked := tasktest.New("tick-blkd01", tasktest.Titled("Blocked task"), tasktest.BlockedBy("tick-blockr"))
		dir, _ := setupTickProjectWithTasks(t, []task.Task{blocker, blocked})

		_, stderr, _ := newTestApp(t, inDir(dir), withStdin(strings.NewReader("n\n"))).run(t, "remove", "tick-blockr")

		// Prompt should mention the affected dependency.
		if want := "Remove task tick-blockr \"Blocker\"?\nWill update dependencies on:\n  tick-blkd01 \"Blocked task\"\nProceed? [y/N] Aborted.\n"; stderr != want {
			t.Errorf("tick remove tick-blockr stderr = %q, want %q", stderr, want)
		}
	})

	t.Run("it proceeds with cascade removal when user confirms with y", func(t *testing.T) {
		parent := tasktest.New("tick-parent", tasktest.Titled("Parent"))
		child := tasktest.New("tick-child0", tasktest.Titled("Child"), tasktest.ChildOf("tick-parent"))
		survivor := tasktest.New("tick-surviv", tasktest.Titled("Survivor"))
		dir, tickDir := setupTickProjectWithTasks(t, []task.Task{parent, child, survivor})

		stdout, _, exitCode := newTestApp(t, inDir(dir), withStdin(strings.NewReader("y\n"))).run(t, "--pretty", "remove", "tick-parent")
		if exitCode != 0 {
			t.Fatalf("tick --pretty remove tick-parent exit code = %d, want 0", exitCode)
		}

		tasks := readPersistedTasks(t, tickDir)
		if len(tasks) != 1 {
			t.Fatalf("len(tasks) = %d, want 1 task", len(tasks))
		}
		if tasks[0].ID != "tick-surviv" {
			t.Errorf("remaining task ID = %q, want %q", tasks[0].ID, "tick-surviv")
		}
		// Output should mention both removed tasks.
		if !strings.Contains(stdout, "tick-parent") {
			t.Errorf("tick --pretty remove tick-parent stdout = %q, want it to mention tick-parent", stdout)
		}
		if !strings.Contains(stdout, "tick-child0") {
			t.Errorf("tick --pretty remove tick-parent stdout = %q, want it to mention tick-child0", stdout)
		}
	})

	t.Run("it aborts cascade removal when user declines", func(t *testing.T) {
		parent := tasktest.New("tick-parent", tasktest.Titled("Parent"))
		child := tasktest.New("tick-child0", tasktest.Titled("Child"), tasktest.ChildOf("tick-parent"))
		dir, tickDir := setupTickProjectWithTasks(t, []task.Task{parent, child})

		_, stderr, exitCode := newTestApp(t, inDir(dir), withStdin(strings.NewReader("n\n"))).run(t, "remove", "tick-parent")
		if exitCode != 1 {
			t.Errorf("tick remove tick-parent exit code = %d, want 1", exitCode)
		}
		if want := "Remove task tick-parent \"Parent\"?\nWill also remove descendants:\n  tick-child0 \"Child\"\nProceed? [y/N] Aborted.\n"; stderr != want {
			t.Errorf("tick remove tick-parent stderr = %q, want %q", stderr, want)
		}

		// All tasks should remain.
		tasks := readPersistedTasks(t, tickDir)
		if len(tasks) != 2 {
			t.Fatalf("len(tasks) = %d, want 2 tasks (no removal)", len(tasks))
		}
	})

	t.Run("it skips prompt entirely with --force for cascade removal", func(t *testing.T) {
		parent := tasktest.New("tick-parent", tasktest.Titled("Parent"))
		child := tasktest.New("tick-child0", tasktest.Titled("Child"), tasktest.ChildOf("tick-parent"))
		dir, tickDir := setupTickProjectWithTasks(t, []task.Task{parent, child})

		_, stderr, exitCode := runTick(t, dir, "remove", "tick-parent", "--force")
		if exitCode != 0 {
			t.Fatalf("tick remove tick-parent --force exit code = %d, want 0", exitCode)
		}

		// stderr should not contain any prompt.
		if want := ""; stderr != want {
			t.Errorf("tick remove tick-parent --force stderr = %q, want %q", stderr, want)
		}

		tasks := readPersistedTasks(t, tickDir)
		if len(tasks) != 0 {
			t.Errorf("len(tasks) = %d, want 0 tasks after forced cascade remove", len(tasks))
		}
	})

	t.Run("it cleans BlockedBy references for all cascaded descendant IDs on surviving tasks", func(t *testing.T) {
		parent := tasktest.New("tick-parent", tasktest.Titled("Parent"))
		child := tasktest.New("tick-child0", tasktest.Titled("Child"), tasktest.ChildOf("tick-parent"))
		survivor := tasktest.New(
			"tick-surviv",
			tasktest.Titled("Survivor"),
			tasktest.BlockedBy("tick-parent", "tick-child0", "tick-other0"),
		)
		other := tasktest.New("tick-other0", tasktest.Titled("Other blocker"))
		dir, tickDir := setupTickProjectWithTasks(t, []task.Task{parent, child, survivor, other})

		_, _, exitCode := runTick(t, dir, "remove", "tick-parent", "--force")
		if exitCode != 0 {
			t.Fatalf("tick remove tick-parent --force exit code = %d, want 0", exitCode)
		}

		tasks := readPersistedTasks(t, tickDir)
		// Should have survivor and other remaining.
		if len(tasks) != 2 {
			t.Fatalf("len(tasks) = %d, want 2 tasks", len(tasks))
		}

		tk := findTask(t, tasks, "tick-surviv")
		// Should only have tick-other0 remaining in BlockedBy.
		if len(tk.BlockedBy) != 1 || tk.BlockedBy[0] != "tick-other0" {
			t.Errorf("survivor BlockedBy = %v, want [tick-other0]", tk.BlockedBy)
		}
	})

	t.Run("it reports all cascade-removed tasks in RemovalResult.Removed", func(t *testing.T) {
		parent := tasktest.New("tick-parent", tasktest.Titled("Parent"))
		child := tasktest.New("tick-child0", tasktest.Titled("Child"), tasktest.ChildOf("tick-parent"))
		dir, _ := setupTickProjectWithTasks(t, []task.Task{parent, child})

		stdout, _, exitCode := runTick(t, dir, "--pretty", "remove", "tick-parent", "--force")
		if exitCode != 0 {
			t.Fatalf("tick --pretty remove tick-parent --force exit code = %d, want 0", exitCode)
		}

		// Output should mention both parent and child as removed.
		if !strings.Contains(stdout, "Removed tick-parent") {
			t.Errorf("tick --pretty remove tick-parent --force stdout = %q, want it to contain 'Removed tick-parent'", stdout)
		}
		if !strings.Contains(stdout, "Removed tick-child0") {
			t.Errorf("tick --pretty remove tick-parent --force stdout = %q, want it to contain 'Removed tick-child0'", stdout)
		}
	})

	t.Run("it reports dep-updated tasks in RemovalResult.DepsUpdated for cascade-removed IDs", func(t *testing.T) {
		parent := tasktest.New("tick-parent", tasktest.Titled("Parent"))
		child := tasktest.New("tick-child0", tasktest.Titled("Child"), tasktest.ChildOf("tick-parent"))
		survivor := tasktest.New("tick-surviv", tasktest.Titled("Survivor"), tasktest.BlockedBy("tick-child0"))
		dir, _ := setupTickProjectWithTasks(t, []task.Task{parent, child, survivor})

		stdout, _, exitCode := runTick(t, dir, "--pretty", "remove", "tick-parent", "--force")
		if exitCode != 0 {
			t.Fatalf("tick --pretty remove tick-parent --force exit code = %d, want 0", exitCode)
		}

		// Output should report dependency update on survivor.
		if !strings.Contains(stdout, "Updated dependencies") {
			t.Errorf("tick --pretty remove tick-parent --force stdout = %q, want it to contain 'Updated dependencies'", stdout)
		}
		if !strings.Contains(stdout, "tick-surviv") {
			t.Errorf("tick --pretty remove tick-parent --force stdout = %q, want it to mention tick-surviv in dep update", stdout)
		}
	})

	t.Run("it retains simple prompt format for single target with no children and no dep impact", func(t *testing.T) {
		taskA := tasktest.New("tick-abc123", tasktest.Titled("Solo task"))
		dir, _ := setupTickProjectWithTasks(t, []task.Task{taskA})

		_, stderr, _ := newTestApp(t, inDir(dir), withStdin(strings.NewReader("n\n"))).run(t, "remove", "tick-abc123")
		if want := "Remove task tick-abc123 \"Solo task\"? [y/N] Aborted.\n"; stderr != want {
			t.Errorf("tick remove tick-abc123 stderr = %q, want %q", stderr, want)
		}
	})

	t.Run("it writes cascade prompt to stderr not stdout", func(t *testing.T) {
		parent := tasktest.New("tick-parent", tasktest.Titled("Parent"))
		child := tasktest.New("tick-child0", tasktest.Titled("Child"), tasktest.ChildOf("tick-parent"))
		dir, _ := setupTickProjectWithTasks(t, []task.Task{parent, child})

		stdout, stderr, exitCode := newTestApp(t, inDir(dir), withStdin(strings.NewReader("n\n"))).run(t, "--pretty", "remove", "tick-parent")
		if exitCode != 1 {
			t.Errorf("tick --pretty remove tick-parent exit code = %d, want 1", exitCode)
		}

		// Prompt text should be on stderr.
		if want := "Remove task tick-parent \"Parent\"?\nWill also remove descendants:\n  tick-child0 \"Child\"\nProceed? [y/N] Aborted.\n"; stderr != want {
			t.Errorf("tick --pretty remove tick-parent stderr = %q, want %q", stderr, want)
		}
		// stdout should be empty on abort.
		if stdout != "" {
			t.Errorf("tick --pretty remove tick-parent stdout = %q, want it to be empty on abort", stdout)
		}
	})

	t.Run("it does not modify JSONL when validation fails", func(t *testing.T) {
		taskA := tasktest.New("tick-aaa111", tasktest.Titled("Protected"))
		dir, tickDir := setupTickProjectWithTasks(t, []task.Task{taskA})

		// Read JSONL content before the failed remove attempt.
		jsonlBefore := readFileBytes(t, filepath.Join(tickDir, "tasks.jsonl"))

		_, _, exitCode := runTick(t, dir, "remove", "tick-aaa111", "tick-nonexist", "--force")
		if exitCode != 1 {
			t.Errorf("tick remove tick-aaa111 tick-nonexist --force exit code = %d, want 1", exitCode)
		}

		// JSONL content should be byte-identical.
		jsonlAfter := readFileBytes(t, filepath.Join(tickDir, "tasks.jsonl"))
		if !bytes.Equal(jsonlBefore, jsonlAfter) {
			t.Errorf("JSONL was modified when validation failed\nbefore: %q\nafter:  %q", jsonlBefore, jsonlAfter)
		}
	})
}

func TestBulkCascadeInteraction(t *testing.T) {

	t.Run("explicit arg that is also a cascaded descendant is removed once", func(t *testing.T) {
		// A -> B -> C, plus unrelated D.
		// Remove [A, B, --force]. Expect: A, B, C removed; D survives.
		taskA := tasktest.New("tick-aaa111", tasktest.Titled("Root A"))
		taskB := tasktest.New("tick-bbb222", tasktest.Titled("Child B"), tasktest.ChildOf("tick-aaa111"))
		taskC := tasktest.New("tick-ccc333", tasktest.Titled("Grandchild C"), tasktest.ChildOf("tick-bbb222"))
		taskD := tasktest.New("tick-ddd444", tasktest.Titled("Unrelated D"))
		dir, tickDir := setupTickProjectWithTasks(t, []task.Task{taskA, taskB, taskC, taskD})

		stdout, _, exitCode := runTick(t, dir, "--pretty", "remove", "tick-aaa111", "tick-bbb222", "--force")
		if exitCode != 0 {
			t.Fatalf("tick --pretty remove tick-aaa111 tick-bbb222 --force exit code = %d, want 0", exitCode)
		}

		tasks := readPersistedTasks(t, tickDir)
		if len(tasks) != 1 {
			t.Fatalf("len(tasks) = %d, want 1 task", len(tasks))
		}
		if tasks[0].ID != "tick-ddd444" {
			t.Errorf("remaining task ID = %q, want %q", tasks[0].ID, "tick-ddd444")
		}

		// Verify output mentions exactly 3 removed tasks, no duplicates.
		removedCount := strings.Count(stdout, "Removed")
		if removedCount != 3 {
			t.Errorf("removedCount = %d, want 3 'Removed' entries in output; stdout = %q", removedCount, stdout)
		}
	})

	t.Run("two targets where one is ancestor of the other", func(t *testing.T) {
		// A -> B -> C. Remove [A, C, --force]. All three removed once.
		taskA := tasktest.New("tick-aaa111", tasktest.Titled("Root A"))
		taskB := tasktest.New("tick-bbb222", tasktest.Titled("Child B"), tasktest.ChildOf("tick-aaa111"))
		taskC := tasktest.New("tick-ccc333", tasktest.Titled("Grandchild C"), tasktest.ChildOf("tick-bbb222"))
		dir, tickDir := setupTickProjectWithTasks(t, []task.Task{taskA, taskB, taskC})

		stdout, _, exitCode := runTick(t, dir, "--pretty", "remove", "tick-aaa111", "tick-ccc333", "--force")
		if exitCode != 0 {
			t.Fatalf("tick --pretty remove tick-aaa111 tick-ccc333 --force exit code = %d, want 0", exitCode)
		}

		tasks := readPersistedTasks(t, tickDir)
		if len(tasks) != 0 {
			t.Fatalf("len(tasks) = %d, want 0 tasks", len(tasks))
		}

		// Verify output mentions exactly 3 removed tasks.
		removedCount := strings.Count(stdout, "Removed")
		if removedCount != 3 {
			t.Errorf("removedCount = %d, want 3 'Removed' entries in output; stdout = %q", removedCount, stdout)
		}
	})

	t.Run("bulk removal of unrelated leaf tasks", func(t *testing.T) {
		// A, B, C, D (all leaves). Remove [A, C, --force]. A and C removed; B and D survive.
		taskA := tasktest.New("tick-aaa111", tasktest.Titled("Leaf A"))
		taskB := tasktest.New("tick-bbb222", tasktest.Titled("Leaf B"))
		taskC := tasktest.New("tick-ccc333", tasktest.Titled("Leaf C"))
		taskD := tasktest.New("tick-ddd444", tasktest.Titled("Leaf D"))
		dir, tickDir := setupTickProjectWithTasks(t, []task.Task{taskA, taskB, taskC, taskD})

		stdout, _, exitCode := runTick(t, dir, "--pretty", "remove", "tick-aaa111", "tick-ccc333", "--force")
		if exitCode != 0 {
			t.Fatalf("tick --pretty remove tick-aaa111 tick-ccc333 --force exit code = %d, want 0", exitCode)
		}

		tasks := readPersistedTasks(t, tickDir)
		if len(tasks) != 2 {
			t.Fatalf("len(tasks) = %d, want 2 tasks", len(tasks))
		}

		remaining := make(map[string]bool)
		for _, tk := range tasks {
			remaining[string(tk.ID)] = true
		}
		if !remaining["tick-bbb222"] {
			t.Errorf("expected tick-bbb222 to survive")
		}
		if !remaining["tick-ddd444"] {
			t.Errorf("expected tick-ddd444 to survive")
		}

		// Verify output mentions exactly 2 removed tasks (no cascade side effects).
		removedCount := strings.Count(stdout, "Removed")
		if removedCount != 2 {
			t.Errorf("removedCount = %d, want 2 'Removed' entries in output; stdout = %q", removedCount, stdout)
		}
	})

	t.Run("dependency cleanup covers all expanded cascade IDs", func(t *testing.T) {
		// Parent -> Child1, Parent -> Child2. Survivor blocked by [Child1, Child2].
		// Remove [Parent, --force]. Parent, Child1, Child2 removed. Survivor.BlockedBy empty.
		parent := tasktest.New("tick-parent", tasktest.Titled("Parent"))
		child1 := tasktest.New("tick-chld01", tasktest.Titled("Child1"), tasktest.ChildOf("tick-parent"))
		child2 := tasktest.New("tick-chld02", tasktest.Titled("Child2"), tasktest.ChildOf("tick-parent"))
		survivor := tasktest.New("tick-surviv", tasktest.Titled("Survivor"), tasktest.BlockedBy("tick-chld01", "tick-chld02"))
		dir, tickDir := setupTickProjectWithTasks(t, []task.Task{parent, child1, child2, survivor})

		stdout, _, exitCode := runTick(t, dir, "--pretty", "remove", "tick-parent", "--force")
		if exitCode != 0 {
			t.Fatalf("tick --pretty remove tick-parent --force exit code = %d, want 0", exitCode)
		}

		tasks := readPersistedTasks(t, tickDir)
		if len(tasks) != 1 {
			t.Fatalf("len(tasks) = %d, want 1 task", len(tasks))
		}
		if tasks[0].ID != "tick-surviv" {
			t.Errorf("remaining task ID = %q, want %q", tasks[0].ID, "tick-surviv")
		}
		if len(tasks[0].BlockedBy) != 0 {
			t.Errorf("survivor BlockedBy = %v, want empty", tasks[0].BlockedBy)
		}

		// Output should report dependency update on survivor.
		if !strings.Contains(stdout, "Updated dependencies") {
			t.Errorf("tick --pretty remove tick-parent --force stdout = %q, want it to contain 'Updated dependencies'", stdout)
		}
		if !strings.Contains(stdout, "tick-surviv") {
			t.Errorf("tick --pretty remove tick-parent --force stdout = %q, want it to mention tick-surviv in dep update", stdout)
		}
	})

	t.Run("confirmation prompt shows deduplicated blast radius for bulk+cascade", func(t *testing.T) {
		// A -> B -> C, plus leaf D. Remove [A, B, D] (no --force), stdin "y\n".
		// Prompt should mention A, B, C, D. B not listed twice. All four removed.
		taskA := tasktest.New("tick-aaa111", tasktest.Titled("Root A"))
		taskB := tasktest.New("tick-bbb222", tasktest.Titled("Child B"), tasktest.ChildOf("tick-aaa111"))
		taskC := tasktest.New("tick-ccc333", tasktest.Titled("Grandchild C"), tasktest.ChildOf("tick-bbb222"))
		taskD := tasktest.New("tick-ddd444", tasktest.Titled("Leaf D"))
		dir, tickDir := setupTickProjectWithTasks(t, []task.Task{taskA, taskB, taskC, taskD})

		_, stderr, exitCode := newTestApp(t, inDir(dir), withStdin(strings.NewReader("y\n"))).run(t, "remove", "tick-aaa111", "tick-bbb222", "tick-ddd444")
		if exitCode != 0 {
			t.Fatalf("tick remove tick-aaa111 tick-bbb222 tick-ddd444 exit code = %d, want 0; stderr = %q", exitCode, stderr)
		}

		// All four tasks should be removed.
		tasks := readPersistedTasks(t, tickDir)
		if len(tasks) != 0 {
			t.Fatalf("len(tasks) = %d, want 0 tasks", len(tasks))
		}

		// Prompt (stderr) should mention all four task IDs.
		if want := "Remove 3 tasks?\n  tick-aaa111 \"Root A\"\n  tick-bbb222 \"Child B\"\n  tick-ddd444 \"Leaf D\"\nWill also remove descendants:\n  tick-ccc333 \"Grandchild C\"\nProceed? [y/N] "; stderr != want {
			t.Errorf("tick remove tick-aaa111 tick-bbb222 tick-ddd444 stderr = %q, want %q", stderr, want)
		}

		// B should not appear twice in stderr (once as target, once as cascaded).
		// Count occurrences of tick-bbb222 in stderr.
		bCount := strings.Count(stderr, "tick-bbb222")
		if bCount > 1 {
			t.Errorf("tick-bbb222 appears %d times in stderr (should appear once, deduplicated); stderr = %q", bCount, stderr)
		}
	})

	t.Run("confirmation prompt abort prevents any removal for bulk+cascade", func(t *testing.T) {
		// A -> B, C (leaf). Remove [A, C] (no --force), stdin "n\n".
		// All tasks survive. stderr contains "Aborted."
		taskA := tasktest.New("tick-aaa111", tasktest.Titled("Parent A"))
		taskB := tasktest.New("tick-bbb222", tasktest.Titled("Child B"), tasktest.ChildOf("tick-aaa111"))
		taskC := tasktest.New("tick-ccc333", tasktest.Titled("Leaf C"))
		dir, tickDir := setupTickProjectWithTasks(t, []task.Task{taskA, taskB, taskC})

		_, stderr, exitCode := newTestApp(t, inDir(dir), withStdin(strings.NewReader("n\n"))).run(t, "remove", "tick-aaa111", "tick-ccc333")
		if exitCode != 1 {
			t.Errorf("tick remove tick-aaa111 tick-ccc333 exit code = %d, want 1", exitCode)
		}
		if want := "Remove 2 tasks?\n  tick-aaa111 \"Parent A\"\n  tick-ccc333 \"Leaf C\"\nWill also remove descendants:\n  tick-bbb222 \"Child B\"\nProceed? [y/N] Aborted.\n"; stderr != want {
			t.Errorf("tick remove tick-aaa111 tick-ccc333 stderr = %q, want %q", stderr, want)
		}

		// All tasks should remain.
		tasks := readPersistedTasks(t, tickDir)
		if len(tasks) != 3 {
			t.Fatalf("len(tasks) = %d, want 3 tasks (no removal)", len(tasks))
		}
	})
}

func TestParseRemoveArgs(t *testing.T) {
	t.Run("single ID returns slice of length 1", func(t *testing.T) {
		ids, force := parseRemoveArgs([]string{"tick-abc123"}, nil)
		if len(ids) != 1 {
			t.Fatalf("len(ids) = %d, want 1", len(ids))
		}
		if ids[0] != "tick-abc123" {
			t.Errorf("ids[0] = %q, want %q", ids[0], "tick-abc123")
		}
		if force {
			t.Errorf("force = true, want false")
		}
	})

	t.Run("multiple IDs returned in order", func(t *testing.T) {
		ids, _ := parseRemoveArgs([]string{"tick-aaa111", "tick-bbb222", "tick-ccc333"}, nil)
		if len(ids) != 3 {
			t.Fatalf("len(ids) = %d, want 3", len(ids))
		}
		want := []string{"tick-aaa111", "tick-bbb222", "tick-ccc333"}
		for i, w := range want {
			if ids[i] != w {
				t.Errorf("ids[%d] = %q, want %q", i, ids[i], w)
			}
		}
	})

	t.Run("IDs preserved as raw input", func(t *testing.T) {
		ids, _ := parseRemoveArgs([]string{"TICK-AAA111", "Tick-Bbb222"}, nil)
		if len(ids) != 2 {
			t.Fatalf("len(ids) = %d, want 2", len(ids))
		}
		if ids[0] != "TICK-AAA111" {
			t.Errorf("ids[0] = %q, want %q", ids[0], "TICK-AAA111")
		}
		if ids[1] != "Tick-Bbb222" {
			t.Errorf("ids[1] = %q, want %q", ids[1], "Tick-Bbb222")
		}
	})

	t.Run("keeps repeats for resolution to drop", func(t *testing.T) {
		ids, _ := parseRemoveArgs([]string{"tick-bbb222", "TICK-AAA111"}, []string{"tick-bbb222"})
		want := []string{"tick-bbb222", "TICK-AAA111", "tick-bbb222"}
		if !slices.Equal(ids, want) {
			t.Errorf("parseRemoveArgs() ids = %v, want %v", ids, want)
		}
	})

	t.Run("extracts --force from between IDs", func(t *testing.T) {
		ids, force := parseRemoveArgs([]string{"tick-aaa111", "--force", "tick-bbb222"}, nil)
		if !force {
			t.Errorf("force = false, want true")
		}
		if len(ids) != 2 {
			t.Fatalf("len(ids) = %d, want 2", len(ids))
		}
		if ids[0] != "tick-aaa111" {
			t.Errorf("ids[0] = %q, want %q", ids[0], "tick-aaa111")
		}
		if ids[1] != "tick-bbb222" {
			t.Errorf("ids[1] = %q, want %q", ids[1], "tick-bbb222")
		}
	})

	t.Run("extracts -f shorthand flag", func(t *testing.T) {
		ids, force := parseRemoveArgs([]string{"tick-aaa111", "-f"}, nil)
		if !force {
			t.Errorf("force = false, want true")
		}
		if len(ids) != 1 {
			t.Fatalf("len(ids) = %d, want 1", len(ids))
		}
		if ids[0] != "tick-aaa111" {
			t.Errorf("ids[0] = %q, want %q", ids[0], "tick-aaa111")
		}
	})

	t.Run("handles --force before and after all IDs", func(t *testing.T) {
		ids, force := parseRemoveArgs([]string{"--force", "tick-aaa111", "tick-bbb222"}, nil)
		if !force {
			t.Errorf("force = false, want true (before)")
		}
		if len(ids) != 2 {
			t.Fatalf("len(ids) = %d, want 2", len(ids))
		}

		ids2, force2 := parseRemoveArgs([]string{"tick-aaa111", "tick-bbb222", "--force"}, nil)
		if !force2 {
			t.Errorf("force = false, want true (after)")
		}
		if len(ids2) != 2 {
			t.Fatalf("len(ids2) = %d, want 2", len(ids2))
		}
	})

	t.Run("treats all non-force args as positional IDs", func(t *testing.T) {
		ids, force := parseRemoveArgs([]string{"tick-aaa111", "tick-bbb222"}, nil)
		if force {
			t.Errorf("force = true, want false")
		}
		if len(ids) != 2 {
			t.Fatalf("len(ids) = %d, want 2", len(ids))
		}
		if ids[0] != "tick-aaa111" {
			t.Errorf("ids[0] = %q, want %q", ids[0], "tick-aaa111")
		}
		if ids[1] != "tick-bbb222" {
			t.Errorf("ids[1] = %q, want %q", ids[1], "tick-bbb222")
		}
	})

	t.Run("returns empty slice when only --force or no args provided", func(t *testing.T) {
		ids, _ := parseRemoveArgs([]string{"--force"}, nil)
		if len(ids) != 0 {
			t.Errorf("len(ids) = %d, want 0", len(ids))
		}

		ids2, _ := parseRemoveArgs([]string{}, nil)
		if len(ids2) != 0 {
			t.Errorf("len(ids2) = %d, want 0", len(ids2))
		}

		ids3, _ := parseRemoveArgs(nil, nil)
		if len(ids3) != 0 {
			t.Errorf("len(ids3) = %d, want 0", len(ids3))
		}
	})
}

// changingStdin answers the confirmation prompt "y", after first changing the store
// as another process would while the prompt waits. afterChange holds tasks.jsonl as
// the change left it.
type changingStdin struct {
	t           *testing.T
	tickDir     string
	change      func(tasks []task.Task) ([]task.Task, error)
	read        bool
	afterChange []byte
}

func (r *changingStdin) Read(p []byte) (int, error) {
	if r.read {
		return 0, io.EOF
	}
	r.read = true
	mutateStore(r.t, r.tickDir, r.change)
	r.afterChange = readFileBytes(r.t, filepath.Join(r.tickDir, "tasks.jsonl"))
	return copy(p, "y\n"), nil
}

// TestRunRemoveConfirmedSet verifies the write changes only what the prompt showed.
func TestRunRemoveConfirmedSet(t *testing.T) {
	now := tasktest.Built
	parent := tasktest.New("tick-abc123", tasktest.Titled("Parent"))
	child := tasktest.New("tick-def456", tasktest.Titled("Child"), tasktest.ChildOf("tick-abc123"))
	lateChild := tasktest.New("tick-fed987", tasktest.Titled("Added after the prompt"), tasktest.ChildOf("tick-abc123"))
	lateDependent := tasktest.New("tick-aaa111", tasktest.Titled("Blocked after the prompt"), tasktest.BlockedBy("tick-abc123"))
	otherBlocker := tasktest.New("tick-bbb222", tasktest.Titled("Other blocker"))
	dependent := tasktest.New("tick-ccc333", tasktest.Titled("Dependent"), tasktest.BlockedBy("tick-abc123", "tick-bbb222"))
	assertDependentCleaned := func(t *testing.T, tickDir string) {
		t.Helper()
		tasks := readPersistedTasks(t, tickDir)
		gotIDs := make([]string, len(tasks))
		for i := range tasks {
			gotIDs[i] = string(tasks[i].ID)
		}
		if want := []string{string(otherBlocker.ID), string(dependent.ID)}; !slices.Equal(gotIDs, want) {
			t.Fatalf("tasks after removal = %v, want %v", gotIDs, want)
		}
		if got, want := tasks[1].BlockedBy, []task.ID{otherBlocker.ID}; !slices.Equal(got, want) {
			t.Errorf("%s blocked_by after removal = %v, want %v", dependent.ID, got, want)
		}
		if got := tasks[1].Updated; !got.Equal(testStamp) {
			t.Errorf("%s updated after removal = %v, want %v", dependent.ID, got, testStamp)
		}
		if got := tasks[0].Updated; !got.Equal(now) {
			t.Errorf("%s updated after removal = %v, want %v, as it was", otherBlocker.ID, got, now)
		}
	}
	ids := []task.PartialID{"tick-abc123"}
	wantErr := "the tasks to remove or update changed after confirmation"
	wantFix := "Run tick remove again."
	addTask := func(added task.Task) func(tasks []task.Task) ([]task.Task, error) {
		return func(tasks []task.Task) ([]task.Task, error) {
			return append(tasks, added), nil
		}
	}

	confirmedSet := func(t *testing.T, tickDir string) *task.RemovalScope {
		t.Helper()
		plan, err := task.PlanRemoval(readPersistedTasks(t, tickDir), ids)
		if err != nil {
			t.Fatalf("PlanRemoval returned error: %v", err)
		}
		return new(plan.Scope())
	}
	runRemoveConfirmed := func(t *testing.T, tickDir string, confirmed *task.RemovalScope) (string, error) {
		t.Helper()
		store, err := storage.NewStore(tickDir)
		if err != nil {
			t.Fatalf("NewStore returned error: %v", err)
		}
		defer store.Close()
		var buf bytes.Buffer
		err = removeTasks(t.Context(), store, RemoveInput{
			Input:     Input{Format: FormatConfig{Format: FormatPretty}, Formatter: NewFormatter(FormatPretty), Stdout: &buf, Clock: testClock},
			IDs:       ids,
			Confirmed: confirmed,
		})
		return buf.String(), err
	}

	t.Run("it refuses and changes nothing when a child is added after confirmation", func(t *testing.T) {
		_, tickDir := setupTickProjectWithTasks(t, []task.Task{parent, child})
		confirmed := confirmedSet(t, tickDir)
		mutateStore(t, tickDir, addTask(lateChild))
		before := readFileBytes(t, filepath.Join(tickDir, "tasks.jsonl"))

		_, err := runRemoveConfirmed(t, tickDir, confirmed)

		if !errors.Is(err, task.ErrRemovalChanged) {
			t.Fatalf("removeTasks error = %v, want %v", err, task.ErrRemovalChanged)
		}
		assertFix(t, classify(err), wantErr, wantFix)
		if after := readFileBytes(t, filepath.Join(tickDir, "tasks.jsonl")); !bytes.Equal(after, before) {
			t.Errorf("tasks.jsonl changed after refusal:\ngot  %s\nwant %s", after, before)
		}
	})

	t.Run("it refuses and changes nothing when a descendant goes after confirmation", func(t *testing.T) {
		_, tickDir := setupTickProjectWithTasks(t, []task.Task{parent, child})
		confirmed := confirmedSet(t, tickDir)
		mutateStore(t, tickDir, func(tasks []task.Task) ([]task.Task, error) {
			return slices.DeleteFunc(tasks, func(tk task.Task) bool { return tk.ID == child.ID }), nil
		})
		before := readFileBytes(t, filepath.Join(tickDir, "tasks.jsonl"))

		_, err := runRemoveConfirmed(t, tickDir, confirmed)

		if !errors.Is(err, task.ErrRemovalChanged) {
			t.Fatalf("removeTasks error = %v, want %v", err, task.ErrRemovalChanged)
		}
		if after := readFileBytes(t, filepath.Join(tickDir, "tasks.jsonl")); !bytes.Equal(after, before) {
			t.Errorf("tasks.jsonl changed after refusal:\ngot  %s\nwant %s", after, before)
		}
	})

	t.Run("it refuses and changes nothing when a dependent is added after confirmation", func(t *testing.T) {
		_, tickDir := setupTickProjectWithTasks(t, []task.Task{parent, child})
		confirmed := confirmedSet(t, tickDir)
		mutateStore(t, tickDir, addTask(lateDependent))
		before := readFileBytes(t, filepath.Join(tickDir, "tasks.jsonl"))

		_, err := runRemoveConfirmed(t, tickDir, confirmed)

		if !errors.Is(err, task.ErrRemovalChanged) {
			t.Fatalf("removeTasks error = %v, want %v", err, task.ErrRemovalChanged)
		}
		if after := readFileBytes(t, filepath.Join(tickDir, "tasks.jsonl")); !bytes.Equal(after, before) {
			t.Errorf("tasks.jsonl changed after refusal:\ngot  %s\nwant %s", after, before)
		}
	})

	t.Run("it refuses and changes nothing when a dependency goes after confirmation", func(t *testing.T) {
		_, tickDir := setupTickProjectWithTasks(t, []task.Task{parent, child, lateDependent})
		confirmed := confirmedSet(t, tickDir)
		mutateStore(t, tickDir, func(tasks []task.Task) ([]task.Task, error) {
			for i := range tasks {
				tasks[i].BlockedBy = nil
			}
			return tasks, nil
		})
		before := readFileBytes(t, filepath.Join(tickDir, "tasks.jsonl"))

		_, err := runRemoveConfirmed(t, tickDir, confirmed)

		if !errors.Is(err, task.ErrRemovalChanged) {
			t.Fatalf("removeTasks error = %v, want %v", err, task.ErrRemovalChanged)
		}
		if after := readFileBytes(t, filepath.Join(tickDir, "tasks.jsonl")); !bytes.Equal(after, before) {
			t.Errorf("tasks.jsonl changed after refusal:\ngot  %s\nwant %s", after, before)
		}
	})

	t.Run("it removes the confirmed set when it still matches", func(t *testing.T) {
		_, tickDir := setupTickProjectWithTasks(t, []task.Task{parent, child})

		out, err := runRemoveConfirmed(t, tickDir, confirmedSet(t, tickDir))

		if err != nil {
			t.Fatalf("removeTasks returned error: %v", err)
		}
		if tasks := readPersistedTasks(t, tickDir); len(tasks) != 0 {
			t.Errorf("tasks after RunRemove = %v, want none", tasks)
		}
		if !strings.Contains(out, "Removed tick-abc123") {
			t.Errorf("removeTasks stdout = %q, want it to contain %q", out, "Removed tick-abc123")
		}
	})

	t.Run("it removes the confirmed set and updates the confirmed dependents when they still match", func(t *testing.T) {
		_, tickDir := setupTickProjectWithTasks(t, []task.Task{parent, child, otherBlocker, dependent})

		_, err := runRemoveConfirmed(t, tickDir, confirmedSet(t, tickDir))

		if err != nil {
			t.Fatalf("removeTasks returned error: %v", err)
		}
		assertDependentCleaned(t, tickDir)
	})

	t.Run("it removes and updates dependents when the prompt is answered y and nothing changed", func(t *testing.T) {
		dir, tickDir := setupTickProjectWithTasks(t, []task.Task{parent, child, otherBlocker, dependent})

		_, stderr, exitCode := newTestApp(t, inDir(dir), withStdin(strings.NewReader("y\n"))).run(t, "remove", "tick-abc123")

		if exitCode != 0 {
			t.Fatalf("tick remove tick-abc123 exit code = %d, want 0; stderr = %q", exitCode, stderr)
		}
		if want := "Remove task tick-abc123 \"Parent\"?\nWill also remove descendants:\n  tick-def456 \"Child\"\nWill update dependencies on:\n  tick-ccc333 \"Dependent\"\nProceed? [y/N] "; stderr != want {
			t.Errorf("tick remove tick-abc123 stderr = %q, want %q", stderr, want)
		}
		assertDependentCleaned(t, tickDir)
	})

	t.Run("it removes what it finds with no confirmed set (--force)", func(t *testing.T) {
		_, tickDir := setupTickProjectWithTasks(t, []task.Task{parent, child, lateChild})

		_, err := runRemoveConfirmed(t, tickDir, nil)

		if err != nil {
			t.Fatalf("removeTasks returned error: %v", err)
		}
		if tasks := readPersistedTasks(t, tickDir); len(tasks) != 0 {
			t.Errorf("tasks after RunRemove = %v, want none", tasks)
		}
	})

	for _, tt := range []struct {
		name  string
		added task.Task
	}{
		{"it refuses at the prompt and changes nothing when a child is added while it waits", lateChild},
		{"it refuses at the prompt and changes nothing when a dependent is added while it waits", lateDependent},
	} {
		t.Run(tt.name, func(t *testing.T) {
			dir, tickDir := setupTickProjectWithTasks(t, []task.Task{parent, child})
			stdin := &changingStdin{t: t, tickDir: tickDir, change: addTask(tt.added)}

			_, stderr, exitCode := newTestApp(t, inDir(dir), withStdin(stdin)).run(t, "remove", "tick-abc123")

			if exitCode != 1 {
				t.Errorf("tick remove tick-abc123 exit code = %d, want 1", exitCode)
			}
			if want := "Error: " + wantErr + "\n" + wantFix + "\n"; !strings.HasSuffix(stderr, want) {
				t.Errorf("tick remove stderr = %q, want it to end with %q", stderr, want)
			}
			if after := readFileBytes(t, filepath.Join(tickDir, "tasks.jsonl")); !bytes.Equal(after, stdin.afterChange) {
				t.Errorf("tasks.jsonl changed after refusal:\ngot  %s\nwant %s", after, stdin.afterChange)
			}
		})
	}
}

// TestRunRemoveRemovesTheConfirmedTargets verifies the write works from the
// tasks the prompt showed, by their full IDs, not from the IDs as typed.
func TestRunRemoveRemovesTheConfirmedTargets(t *testing.T) {
	confirmed := tasktest.New("tick-hhh111", tasktest.Titled("Confirmed"))
	newcomer := tasktest.New("tick-hhh222", tasktest.Titled("Added while the prompt waits"))

	t.Run("it removes the confirmed task when its typed ID names another too by the answer", func(t *testing.T) {
		dir, tickDir := setupTickProjectWithTasks(t, []task.Task{confirmed})
		stdin := &changingStdin{t: t, tickDir: tickDir, change: func(tasks []task.Task) ([]task.Task, error) {
			return append(tasks, newcomer), nil
		}}

		_, stderr, exitCode := newTestApp(t, inDir(dir), withStdin(stdin)).run(t, "remove", "hhh")

		if exitCode != 0 {
			t.Fatalf("tick remove hhh exit code = %d, want 0; stderr = %q", exitCode, stderr)
		}
		tasks := readPersistedTasks(t, tickDir)
		if len(tasks) != 1 || tasks[0].ID != newcomer.ID {
			t.Errorf("tasks after removal = %v, want %s alone", tasks, newcomer.ID)
		}
	})

	t.Run("it refuses and changes nothing when the confirmed task goes and its typed ID names another", func(t *testing.T) {
		dir, tickDir := setupTickProjectWithTasks(t, []task.Task{confirmed})
		stdin := &changingStdin{t: t, tickDir: tickDir, change: func([]task.Task) ([]task.Task, error) {
			return []task.Task{newcomer}, nil
		}}

		_, stderr, exitCode := newTestApp(t, inDir(dir), withStdin(stdin)).run(t, "remove", "hhh")

		if exitCode != 1 {
			t.Errorf("tick remove hhh exit code = %d, want 1", exitCode)
		}
		if want := "Remove task tick-hhh111 \"Confirmed\"? [y/N] Error: the tasks to remove or update changed after confirmation\nRun tick remove again.\n"; stderr != want {
			t.Errorf("tick remove hhh stderr = %q, want %q", stderr, want)
		}
		if after := readFileBytes(t, filepath.Join(tickDir, "tasks.jsonl")); !bytes.Equal(after, stdin.afterChange) {
			t.Errorf("tasks.jsonl changed after refusal:\ngot  %s\nwant %s", after, stdin.afterChange)
		}
	})
}

// childrenOutOfIDOrder is a parent whose three children are stored in an order
// their IDs don't sort to, so a listing in either ID or map order shows up.
func childrenOutOfIDOrder() []task.Task {
	child := func(id, title string) task.Task {
		return tasktest.New(task.ID(id), tasktest.Titled(title), tasktest.ChildOf("tick-parent"))
	}
	return []task.Task{
		tasktest.New("tick-parent", tasktest.Titled("Parent")),
		child("tick-ccc333", "Third by ID"),
		child("tick-aaa111", "First by ID"),
		child("tick-bbb222", "Second by ID"),
	}
}

func TestRemoveListsDescendantsInStoreOrder(t *testing.T) {
	t.Run("it prompts with and reports the descendants in the store's order", func(t *testing.T) {
		dir, _ := setupTickProjectWithTasks(t, childrenOutOfIDOrder())

		stdout, stderr, exitCode := newTestApp(t, inDir(dir), withStdin(strings.NewReader("y\n"))).run(t, "--pretty", "remove", "tick-parent")

		if exitCode != 0 {
			t.Fatalf("tick --pretty remove tick-parent exit code = %d, want 0; stderr %q", exitCode, stderr)
		}
		wantPrompt := "Remove task tick-parent \"Parent\"?\n" +
			"Will also remove descendants:\n" +
			"  tick-ccc333 \"Third by ID\"\n" +
			"  tick-aaa111 \"First by ID\"\n" +
			"  tick-bbb222 \"Second by ID\"\n" +
			"Proceed? [y/N] "
		if stderr != wantPrompt {
			t.Errorf("stderr = %q, want %q", stderr, wantPrompt)
		}
		wantResult := "Removed tick-parent \"Parent\"\n" +
			"Removed tick-ccc333 \"Third by ID\"\n" +
			"Removed tick-aaa111 \"First by ID\"\n" +
			"Removed tick-bbb222 \"Second by ID\"\n"
		if stdout != wantResult {
			t.Errorf("stdout = %q, want %q", stdout, wantResult)
		}
	})

	t.Run("it reports the descendants in the store's order in JSON", func(t *testing.T) {
		dir, _ := setupTickProjectWithTasks(t, childrenOutOfIDOrder())

		stdout, stderr, exitCode := runTick(t, dir, "remove", "tick-parent", "--force", "--json")

		if exitCode != 0 {
			t.Fatalf("tick remove tick-parent --force --json exit code = %d, want 0; stderr %q", exitCode, stderr)
		}
		want := []string{"tick-parent", "tick-ccc333", "tick-aaa111", "tick-bbb222"}
		if got := removedIDs(t, stdout); !slices.Equal(got, want) {
			t.Errorf("removed = %v, want %v", got, want)
		}
	})
}

// removedIDs decodes a remove --json document's removed IDs in order.
func removedIDs(t *testing.T, stdout string) []string {
	t.Helper()
	var got struct {
		Removed []struct {
			ID string `json:"id"`
		} `json:"removed"`
	}
	if err := json.Unmarshal([]byte(stdout), &got); err != nil {
		t.Fatalf("decode %q: %v", stdout, err)
	}
	var ids []string
	for _, r := range got.Removed {
		ids = append(ids, r.ID)
	}
	return ids
}

func TestRemoveNamesEachTaskOnce(t *testing.T) {
	tasks := []task.Task{
		tasktest.New("tick-531e6e", tasktest.Titled("Doomed")),
		tasktest.New("tick-aaa111", tasktest.Titled("Kept")),
	}
	tests := [][]string{
		{"tick-531e", "tick-531e6e"},
		{"TICK-531E6E", "tick-531e6e"},
		{"531e6e", "tick-531", "tick-531e6e"},
	}
	for _, given := range tests {
		t.Run("it prompts for and removes "+strings.Join(given, " ")+" once", func(t *testing.T) {
			dir, _ := setupTickProjectWithTasks(t, tasks)

			_, stderr, exitCode := newTestApp(t, inDir(dir), withStdin(strings.NewReader("y\n"))).run(t, append([]string{"remove"}, given...)...)

			if exitCode != 0 {
				t.Fatalf("tick %s exit code = %d, want 0; stderr %q", strings.Join(append([]string{"remove"}, given...), " "), exitCode, stderr)
			}
			if want := "Remove task tick-531e6e \"Doomed\"? [y/N] "; stderr != want {
				t.Errorf("tick remove %s stderr = %q, want %q", strings.Join(given, " "), stderr, want)
			}
		})
		t.Run("it reports "+strings.Join(given, " ")+" once in JSON", func(t *testing.T) {
			dir, _ := setupTickProjectWithTasks(t, tasks)

			stdout, stderr, exitCode := runTick(t, dir, append([]string{"remove", "--force", "--json"}, given...)...)

			if exitCode != 0 {
				t.Fatalf("tick %s exit code = %d, want 0; stderr %q", strings.Join(append([]string{"remove", "--force", "--json"}, given...), " "), exitCode, stderr)
			}
			if got, want := removedIDs(t, stdout), []string{"tick-531e6e"}; !slices.Equal(got, want) {
				t.Errorf("removed = %v, want %v", got, want)
			}
		})
	}
}

func TestRemoveListsTargetsInTheOrderGiven(t *testing.T) {
	tasks := []task.Task{
		tasktest.New("tick-aaa111", tasktest.Titled("A")),
		tasktest.New("tick-bbb222", tasktest.Titled("B")),
		tasktest.New("tick-ccc333", tasktest.Titled("C")),
		tasktest.New("tick-ddd444", tasktest.Titled("Child of A"), tasktest.ChildOf("tick-aaa111")),
	}

	t.Run("it prompts with the targets as given, then the descendants", func(t *testing.T) {
		dir, _ := setupTickProjectWithTasks(t, tasks)

		_, stderr, _ := newTestApp(t, inDir(dir), withStdin(strings.NewReader("n\n"))).run(t, "remove", "tick-ccc333", "tick-aaa111")

		want := "Remove 2 tasks?\n" +
			"  tick-ccc333 \"C\"\n" +
			"  tick-aaa111 \"A\"\n" +
			"Will also remove descendants:\n" +
			"  tick-ddd444 \"Child of A\"\n" +
			"Proceed? [y/N] Aborted.\n"
		if stderr != want {
			t.Errorf("tick remove tick-ccc333 tick-aaa111 stderr = %q, want %q", stderr, want)
		}
	})

	t.Run("it reports the targets as given, then the descendants, in JSON", func(t *testing.T) {
		dir, _ := setupTickProjectWithTasks(t, tasks)

		stdout, stderr, exitCode := runTick(t, dir, "remove", "--force", "--json", "tick-ccc333", "tick-aaa111")

		if exitCode != 0 {
			t.Fatalf("tick remove --force --json tick-ccc333 tick-aaa111 exit code = %d, want 0; stderr %q", exitCode, stderr)
		}
		want := []string{"tick-ccc333", "tick-aaa111", "tick-ddd444"}
		if got := removedIDs(t, stdout); !slices.Equal(got, want) {
			t.Errorf("removed = %v, want %v", got, want)
		}
	})
}
