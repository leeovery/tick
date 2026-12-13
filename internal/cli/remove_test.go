package cli

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/leeovery/tick/internal/task"
)

// runRemoveWithStdin runs a tick remove command with custom stdin and returns stdout, stderr, and exit code.
// Uses IsTTY=true to default to PrettyFormatter for consistent test output.
func runRemoveWithStdin(t *testing.T, dir string, stdin string, args ...string) (stdout string, stderr string, exitCode int) {
	t.Helper()
	return runRemoveWithReader(t, dir, strings.NewReader(stdin), args...)
}

// runRemoveWithReader runs a tick remove command reading stdin from the given reader.
func runRemoveWithReader(t *testing.T, dir string, stdin io.Reader, args ...string) (stdout string, stderr string, exitCode int) {
	t.Helper()
	var stdoutBuf, stderrBuf bytes.Buffer
	app := &App{
		Stdout: &stdoutBuf,
		Stderr: &stderrBuf,
		Stdin:  stdin,
		Getwd:  func() (string, error) { return dir, nil },
		Clock:  testClock,
		IsTTY:  true,
	}
	fullArgs := append([]string{"tick", "remove"}, args...)
	code := app.Run(fullArgs)
	return stdoutBuf.String(), stderrBuf.String(), code
}

// runRemove runs a tick remove command and returns stdout, stderr, and exit code.
// Uses IsTTY=true to default to PrettyFormatter for consistent test output.
// Provides empty stdin — for tests that need custom stdin, use runRemoveWithStdin.
func runRemove(t *testing.T, dir string, args ...string) (stdout string, stderr string, exitCode int) {
	t.Helper()
	return runRemoveWithStdin(t, dir, "", args...)
}

// readJSONLBytes reads the raw bytes of the tasks.jsonl file.
func readJSONLBytes(t *testing.T, tickDir string) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(tickDir, "tasks.jsonl"))
	if err != nil {
		t.Fatalf("failed to read tasks.jsonl: %v", err)
	}
	return data
}

func TestRunRemove(t *testing.T) {
	now := time.Now().UTC().Truncate(time.Second)

	t.Run("it removes a single task from JSONL when --force is provided", func(t *testing.T) {
		taskA := task.Task{
			ID: "tick-abc123", Title: "Task to remove", Status: task.StatusOpen,
			Priority: 2, Created: now, Updated: now,
		}
		taskB := task.Task{
			ID: "tick-def456", Title: "Task to keep", Status: task.StatusOpen,
			Priority: 2, Created: now, Updated: now,
		}
		dir, tickDir := setupTickProjectWithTasks(t, []task.Task{taskA, taskB})

		_, _, exitCode := runRemove(t, dir, "tick-abc123", "--force")
		if exitCode != 0 {
			t.Fatalf("exit code = %d, want 0", exitCode)
		}

		tasks := readPersistedTasks(t, tickDir)
		if len(tasks) != 1 {
			t.Fatalf("expected 1 task, got %d", len(tasks))
		}
		if tasks[0].ID != "tick-def456" {
			t.Errorf("remaining task ID = %q, want %q", tasks[0].ID, "tick-def456")
		}
	})

	t.Run("it matches task ID case-insensitively", func(t *testing.T) {
		taskA := task.Task{
			ID: "tick-abc123", Title: "Task to remove", Status: task.StatusOpen,
			Priority: 2, Created: now, Updated: now,
		}
		dir, tickDir := setupTickProjectWithTasks(t, []task.Task{taskA})

		_, _, exitCode := runRemove(t, dir, "TICK-ABC123", "--force")
		if exitCode != 0 {
			t.Fatalf("exit code = %d, want 0", exitCode)
		}

		tasks := readPersistedTasks(t, tickDir)
		if len(tasks) != 0 {
			t.Fatalf("expected 0 tasks, got %d", len(tasks))
		}
	})

	t.Run("it cleans up BlockedBy references on surviving tasks", func(t *testing.T) {
		taskA := task.Task{
			ID: "tick-abc123", Title: "Blocker task", Status: task.StatusOpen,
			Priority: 2, Created: now, Updated: now,
		}
		taskB := task.Task{
			ID: "tick-def456", Title: "Blocked task", Status: task.StatusOpen,
			Priority: 2, Created: now, Updated: now,
			BlockedBy: []string{"tick-abc123"},
		}
		taskC := task.Task{
			ID: "tick-ghi789", Title: "Also blocked", Status: task.StatusOpen,
			Priority: 2, Created: now, Updated: now,
			BlockedBy: []string{"tick-abc123", "tick-def456"},
		}
		dir, tickDir := setupTickProjectWithTasks(t, []task.Task{taskA, taskB, taskC})

		_, _, exitCode := runRemove(t, dir, "tick-abc123", "--force")
		if exitCode != 0 {
			t.Fatalf("exit code = %d, want 0", exitCode)
		}

		tasks := readPersistedTasks(t, tickDir)
		if len(tasks) != 2 {
			t.Fatalf("expected 2 tasks, got %d", len(tasks))
		}

		for _, tk := range tasks {
			for _, dep := range tk.BlockedBy {
				if dep == "tick-abc123" {
					t.Errorf("task %s still has tick-abc123 in BlockedBy", tk.ID)
				}
			}
		}

		// taskC should still have tick-def456 in BlockedBy
		for _, tk := range tasks {
			if tk.ID == "tick-ghi789" {
				if len(tk.BlockedBy) != 1 || tk.BlockedBy[0] != "tick-def456" {
					t.Errorf("task tick-ghi789 BlockedBy = %v, want [tick-def456]", tk.BlockedBy)
				}
			}
		}
	})

	t.Run("it reports dependency-updated tasks in RemovalResult", func(t *testing.T) {
		taskA := task.Task{
			ID: "tick-abc123", Title: "Blocker", Status: task.StatusOpen,
			Priority: 2, Created: now, Updated: now,
		}
		taskB := task.Task{
			ID: "tick-def456", Title: "Blocked one", Status: task.StatusOpen,
			Priority: 2, Created: now, Updated: now,
			BlockedBy: []string{"tick-abc123"},
		}
		taskC := task.Task{
			ID: "tick-ghi789", Title: "Blocked two", Status: task.StatusOpen,
			Priority: 2, Created: now, Updated: now,
			BlockedBy: []string{"tick-abc123"},
		}
		dir, _ := setupTickProjectWithTasks(t, []task.Task{taskA, taskB, taskC})

		stdout, _, exitCode := runRemove(t, dir, "tick-abc123", "--force")
		if exitCode != 0 {
			t.Fatalf("exit code = %d, want 0", exitCode)
		}

		// Output should mention dependency updates for both tasks
		if !strings.Contains(stdout, "tick-def456") {
			t.Errorf("stdout should mention tick-def456 in dep update, got %q", stdout)
		}
		if !strings.Contains(stdout, "tick-ghi789") {
			t.Errorf("stdout should mention tick-ghi789 in dep update, got %q", stdout)
		}
		if !strings.Contains(stdout, "Updated dependencies") {
			t.Errorf("stdout should contain 'Updated dependencies', got %q", stdout)
		}
	})

	t.Run("it outputs removal through formatter when not quiet", func(t *testing.T) {
		taskA := task.Task{
			ID: "tick-abc123", Title: "My task", Status: task.StatusOpen,
			Priority: 2, Created: now, Updated: now,
		}
		dir, _ := setupTickProjectWithTasks(t, []task.Task{taskA})

		stdout, _, exitCode := runRemove(t, dir, "tick-abc123", "--force")
		if exitCode != 0 {
			t.Fatalf("exit code = %d, want 0", exitCode)
		}

		if !strings.Contains(stdout, "Removed tick-abc123") {
			t.Errorf("stdout should contain 'Removed tick-abc123', got %q", stdout)
		}
		if !strings.Contains(stdout, "My task") {
			t.Errorf("stdout should contain task title, got %q", stdout)
		}
	})

	t.Run("it suppresses output with --quiet flag", func(t *testing.T) {
		taskA := task.Task{
			ID: "tick-abc123", Title: "My task", Status: task.StatusOpen,
			Priority: 2, Created: now, Updated: now,
		}
		dir, _ := setupTickProjectWithTasks(t, []task.Task{taskA})

		stdout, stderr, exitCode := runRemove(t, dir, "--quiet", "tick-abc123", "--force")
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

	t.Run("it aborts when --force is omitted and stdin is empty (EOF)", func(t *testing.T) {
		taskA := task.Task{
			ID: "tick-abc123", Title: "My task", Status: task.StatusOpen,
			Priority: 2, Created: now, Updated: now,
		}
		dir, _ := setupTickProjectWithTasks(t, []task.Task{taskA})

		_, stderr, exitCode := runRemove(t, dir, "tick-abc123")
		if exitCode != 1 {
			t.Errorf("exit code = %d, want 1", exitCode)
		}
		if !strings.Contains(stderr, "Aborted.") {
			t.Errorf("stderr should contain 'Aborted.', got %q", stderr)
		}
	})

	t.Run("it errors when no task ID is provided", func(t *testing.T) {
		dir, _ := setupTickProject(t)

		_, stderr, exitCode := runRemove(t, dir, "--force")
		if exitCode != 2 {
			t.Errorf("exit code = %d, want 2", exitCode)
		}
		if !strings.Contains(stderr, "task ID is required") {
			t.Errorf("stderr should contain 'task ID is required', got %q", stderr)
		}
	})

	t.Run("it errors when task ID is not found", func(t *testing.T) {
		dir, _ := setupTickProject(t)

		_, stderr, exitCode := runRemove(t, dir, "tick-nonexist", "--force")
		if exitCode != 1 {
			t.Errorf("exit code = %d, want 1", exitCode)
		}
		if !strings.Contains(stderr, "task \"tick-nonexist\" not found") {
			t.Errorf("stderr = %q, want it to contain %q", stderr, "task \"tick-nonexist\" not found")
		}
	})

	t.Run("it dispatches remove command through App.Run", func(t *testing.T) {
		taskA := task.Task{
			ID: "tick-abc123", Title: "Dispatch test", Status: task.StatusOpen,
			Priority: 2, Created: now, Updated: now,
		}
		dir, tickDir := setupTickProjectWithTasks(t, []task.Task{taskA})

		var stdoutBuf, stderrBuf bytes.Buffer
		app := &App{
			Stdout: &stdoutBuf,
			Stderr: &stderrBuf,
			Stdin:  strings.NewReader(""),
			Getwd:  func() (string, error) { return dir, nil },
			Clock:  testClock,
			IsTTY:  true,
		}
		code := app.Run([]string{"tick", "remove", "tick-abc123", "--force"})
		if code != 0 {
			t.Fatalf("exit code = %d, want 0; stderr = %q", code, stderrBuf.String())
		}

		tasks := readPersistedTasks(t, tickDir)
		if len(tasks) != 0 {
			t.Errorf("expected 0 tasks after remove, got %d", len(tasks))
		}
	})

	t.Run("it returns exact spec-mandated message when no arguments provided", func(t *testing.T) {
		dir, _ := setupTickProject(t)

		_, stderr, exitCode := runRemove(t, dir)
		if exitCode != 2 {
			t.Errorf("exit code = %d, want 2", exitCode)
		}
		wantErr := "Error: task ID is required\nUsage: tick remove <id> [<id>...]\n"
		if stderr != wantErr {
			t.Errorf("stderr = %q, want %q", stderr, wantErr)
		}
	})

	t.Run("it returns not-found error for nonexistent task ID", func(t *testing.T) {
		dir, _ := setupTickProject(t)

		_, stderr, exitCode := runRemove(t, dir, "tick-nonexist", "--force")
		if exitCode != 1 {
			t.Errorf("exit code = %d, want 1", exitCode)
		}
		wantErr := "Error: task \"tick-nonexist\" not found\n"
		if stderr != wantErr {
			t.Errorf("stderr = %q, want %q", stderr, wantErr)
		}
	})

	t.Run("it includes Stdin field on App struct and threads to RunRemove", func(t *testing.T) {
		taskA := task.Task{
			ID: "tick-abc123", Title: "Stdin test", Status: task.StatusOpen,
			Priority: 2, Created: now, Updated: now,
		}
		dir, tickDir := setupTickProjectWithTasks(t, []task.Task{taskA})

		var stdoutBuf, stderrBuf bytes.Buffer
		stdinReader := strings.NewReader("")
		app := &App{
			Stdout: &stdoutBuf,
			Stderr: &stderrBuf,
			Stdin:  stdinReader,
			Getwd:  func() (string, error) { return dir, nil },
			Clock:  testClock,
			IsTTY:  true,
		}
		code := app.Run([]string{"tick", "remove", "tick-abc123", "--force"})
		if code != 0 {
			t.Fatalf("exit code = %d, want 0; stderr = %q", code, stderrBuf.String())
		}

		tasks := readPersistedTasks(t, tickDir)
		if len(tasks) != 0 {
			t.Errorf("expected 0 tasks after remove, got %d", len(tasks))
		}
	})

	t.Run("it passes nil stdin safely for non-remove commands", func(t *testing.T) {
		dir, _ := setupTickProject(t)

		var stdoutBuf, stderrBuf bytes.Buffer
		app := &App{
			Stdout: &stdoutBuf,
			Stderr: &stderrBuf,
			Getwd:  func() (string, error) { return dir, nil },
			Clock:  testClock,
			IsTTY:  true,
		}
		// Run a non-remove command (list) with nil Stdin — should not panic or error.
		code := app.Run([]string{"tick", "list"})
		if code != 0 {
			t.Errorf("exit code = %d, want 0; stderr = %q", code, stderrBuf.String())
		}
	})

	t.Run("it returns exact spec-mandated message when only --force provided without ID", func(t *testing.T) {
		dir, _ := setupTickProject(t)

		_, stderr, exitCode := runRemove(t, dir, "--force")
		if exitCode != 2 {
			t.Errorf("exit code = %d, want 2", exitCode)
		}
		wantErr := "Error: task ID is required\nUsage: tick remove <id> [<id>...]\n"
		if stderr != wantErr {
			t.Errorf("stderr = %q, want %q", stderr, wantErr)
		}
	})

	t.Run("it does not modify other tasks when removing one", func(t *testing.T) {
		taskA := task.Task{
			ID: "tick-abc123", Title: "Task to remove", Status: task.StatusOpen,
			Priority: 2, Created: now, Updated: now,
		}
		taskB := task.Task{
			ID: "tick-def456", Title: "Untouched task", Status: task.StatusInProgress,
			Priority: 3, Created: now, Updated: now,
			Description: "Keep me intact",
		}
		dir, tickDir := setupTickProjectWithTasks(t, []task.Task{taskA, taskB})

		_, _, exitCode := runRemove(t, dir, "tick-abc123", "--force")
		if exitCode != 0 {
			t.Fatalf("exit code = %d, want 0", exitCode)
		}

		tasks := readPersistedTasks(t, tickDir)
		if len(tasks) != 1 {
			t.Fatalf("expected 1 task, got %d", len(tasks))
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
		taskA := task.Task{
			ID: "tick-abc123", Title: "My task", Status: task.StatusOpen,
			Priority: 2, Created: now, Updated: now,
		}
		dir, _ := setupTickProjectWithTasks(t, []task.Task{taskA})

		_, stderr, _ := runRemoveWithStdin(t, dir, "n\n", "tick-abc123")
		wantPrompt := `Remove task tick-abc123 "My task"? [y/N] `
		if !strings.Contains(stderr, wantPrompt) {
			t.Errorf("stderr should contain prompt %q, got %q", wantPrompt, stderr)
		}
	})

	t.Run("it proceeds with removal when user enters y", func(t *testing.T) {
		taskA := task.Task{
			ID: "tick-abc123", Title: "Confirm me", Status: task.StatusOpen,
			Priority: 2, Created: now, Updated: now,
		}
		dir, tickDir := setupTickProjectWithTasks(t, []task.Task{taskA})

		stdout, _, exitCode := runRemoveWithStdin(t, dir, "y\n", "tick-abc123")
		if exitCode != 0 {
			t.Fatalf("exit code = %d, want 0", exitCode)
		}

		tasks := readPersistedTasks(t, tickDir)
		if len(tasks) != 0 {
			t.Errorf("expected 0 tasks after confirmed remove, got %d", len(tasks))
		}
		if !strings.Contains(stdout, "Removed tick-abc123") {
			t.Errorf("stdout should contain 'Removed tick-abc123', got %q", stdout)
		}
	})

	t.Run("it proceeds with removal when user enters Y (uppercase)", func(t *testing.T) {
		taskA := task.Task{
			ID: "tick-abc123", Title: "Upper Y", Status: task.StatusOpen,
			Priority: 2, Created: now, Updated: now,
		}
		dir, tickDir := setupTickProjectWithTasks(t, []task.Task{taskA})

		_, _, exitCode := runRemoveWithStdin(t, dir, "Y\n", "tick-abc123")
		if exitCode != 0 {
			t.Fatalf("exit code = %d, want 0", exitCode)
		}

		tasks := readPersistedTasks(t, tickDir)
		if len(tasks) != 0 {
			t.Errorf("expected 0 tasks after confirmed remove, got %d", len(tasks))
		}
	})

	t.Run("it proceeds with removal when user enters yes", func(t *testing.T) {
		taskA := task.Task{
			ID: "tick-abc123", Title: "Yes test", Status: task.StatusOpen,
			Priority: 2, Created: now, Updated: now,
		}
		dir, tickDir := setupTickProjectWithTasks(t, []task.Task{taskA})

		_, _, exitCode := runRemoveWithStdin(t, dir, "yes\n", "tick-abc123")
		if exitCode != 0 {
			t.Fatalf("exit code = %d, want 0", exitCode)
		}

		tasks := readPersistedTasks(t, tickDir)
		if len(tasks) != 0 {
			t.Errorf("expected 0 tasks after confirmed remove, got %d", len(tasks))
		}
	})

	t.Run("it proceeds with removal when user enters YES (case-insensitive)", func(t *testing.T) {
		taskA := task.Task{
			ID: "tick-abc123", Title: "YES test", Status: task.StatusOpen,
			Priority: 2, Created: now, Updated: now,
		}
		dir, tickDir := setupTickProjectWithTasks(t, []task.Task{taskA})

		_, _, exitCode := runRemoveWithStdin(t, dir, "YES\n", "tick-abc123")
		if exitCode != 0 {
			t.Fatalf("exit code = %d, want 0", exitCode)
		}

		tasks := readPersistedTasks(t, tickDir)
		if len(tasks) != 0 {
			t.Errorf("expected 0 tasks after confirmed remove, got %d", len(tasks))
		}
	})

	t.Run("it aborts when user presses Enter (empty input)", func(t *testing.T) {
		taskA := task.Task{
			ID: "tick-abc123", Title: "Empty enter", Status: task.StatusOpen,
			Priority: 2, Created: now, Updated: now,
		}
		dir, tickDir := setupTickProjectWithTasks(t, []task.Task{taskA})

		_, stderr, exitCode := runRemoveWithStdin(t, dir, "\n", "tick-abc123")
		if exitCode != 1 {
			t.Errorf("exit code = %d, want 1", exitCode)
		}
		if !strings.Contains(stderr, "Aborted.") {
			t.Errorf("stderr should contain 'Aborted.', got %q", stderr)
		}

		tasks := readPersistedTasks(t, tickDir)
		if len(tasks) != 1 {
			t.Errorf("expected 1 task (no removal), got %d", len(tasks))
		}
	})

	t.Run("it aborts when user enters n", func(t *testing.T) {
		taskA := task.Task{
			ID: "tick-abc123", Title: "No test", Status: task.StatusOpen,
			Priority: 2, Created: now, Updated: now,
		}
		dir, tickDir := setupTickProjectWithTasks(t, []task.Task{taskA})

		_, stderr, exitCode := runRemoveWithStdin(t, dir, "n\n", "tick-abc123")
		if exitCode != 1 {
			t.Errorf("exit code = %d, want 1", exitCode)
		}
		if !strings.Contains(stderr, "Aborted.") {
			t.Errorf("stderr should contain 'Aborted.', got %q", stderr)
		}

		tasks := readPersistedTasks(t, tickDir)
		if len(tasks) != 1 {
			t.Errorf("expected 1 task (no removal), got %d", len(tasks))
		}
	})

	t.Run("it aborts when user enters arbitrary text", func(t *testing.T) {
		taskA := task.Task{
			ID: "tick-abc123", Title: "Arbitrary test", Status: task.StatusOpen,
			Priority: 2, Created: now, Updated: now,
		}
		dir, _ := setupTickProjectWithTasks(t, []task.Task{taskA})

		_, stderr, exitCode := runRemoveWithStdin(t, dir, "maybe\n", "tick-abc123")
		if exitCode != 1 {
			t.Errorf("exit code = %d, want 1", exitCode)
		}
		if !strings.Contains(stderr, "Aborted.") {
			t.Errorf("stderr should contain 'Aborted.', got %q", stderr)
		}
	})

	t.Run("it trims whitespace from user input before comparing", func(t *testing.T) {
		taskA := task.Task{
			ID: "tick-abc123", Title: "Trim test", Status: task.StatusOpen,
			Priority: 2, Created: now, Updated: now,
		}
		dir, tickDir := setupTickProjectWithTasks(t, []task.Task{taskA})

		_, _, exitCode := runRemoveWithStdin(t, dir, "  y  \n", "tick-abc123")
		if exitCode != 0 {
			t.Fatalf("exit code = %d, want 0", exitCode)
		}

		tasks := readPersistedTasks(t, tickDir)
		if len(tasks) != 0 {
			t.Errorf("expected 0 tasks after confirmed remove, got %d", len(tasks))
		}
	})

	t.Run("it writes Aborted message to stderr on decline", func(t *testing.T) {
		taskA := task.Task{
			ID: "tick-abc123", Title: "Abort stderr test", Status: task.StatusOpen,
			Priority: 2, Created: now, Updated: now,
		}
		dir, _ := setupTickProjectWithTasks(t, []task.Task{taskA})

		_, stderr, exitCode := runRemoveWithStdin(t, dir, "n\n", "tick-abc123")
		if exitCode != 1 {
			t.Errorf("exit code = %d, want 1", exitCode)
		}
		if !strings.Contains(stderr, "Aborted.") {
			t.Errorf("stderr should contain 'Aborted.', got %q", stderr)
		}
	})

	t.Run("it does not write to stdout on abort", func(t *testing.T) {
		taskA := task.Task{
			ID: "tick-abc123", Title: "No stdout test", Status: task.StatusOpen,
			Priority: 2, Created: now, Updated: now,
		}
		dir, _ := setupTickProjectWithTasks(t, []task.Task{taskA})

		stdout, _, exitCode := runRemoveWithStdin(t, dir, "n\n", "tick-abc123")
		if exitCode != 1 {
			t.Errorf("exit code = %d, want 1", exitCode)
		}
		if stdout != "" {
			t.Errorf("stdout should be empty on abort, got %q", stdout)
		}
	})

	t.Run("it skips prompt entirely when --force is provided", func(t *testing.T) {
		taskA := task.Task{
			ID: "tick-abc123", Title: "Force test", Status: task.StatusOpen,
			Priority: 2, Created: now, Updated: now,
		}
		dir, tickDir := setupTickProjectWithTasks(t, []task.Task{taskA})

		_, stderr, exitCode := runRemove(t, dir, "tick-abc123", "--force")
		if exitCode != 0 {
			t.Fatalf("exit code = %d, want 0", exitCode)
		}

		// stderr should not contain the confirmation prompt.
		if strings.Contains(stderr, "[y/N]") {
			t.Errorf("stderr should not contain prompt with --force, got %q", stderr)
		}

		tasks := readPersistedTasks(t, tickDir)
		if len(tasks) != 0 {
			t.Errorf("expected 0 tasks after forced remove, got %d", len(tasks))
		}
	})

	t.Run("it returns exit code 1 on abort without Error prefix via App.Run", func(t *testing.T) {
		taskA := task.Task{
			ID: "tick-abc123", Title: "Exit code test", Status: task.StatusOpen,
			Priority: 2, Created: now, Updated: now,
		}
		dir, _ := setupTickProjectWithTasks(t, []task.Task{taskA})

		_, stderr, exitCode := runRemoveWithStdin(t, dir, "n\n", "tick-abc123")
		if exitCode != 1 {
			t.Errorf("exit code = %d, want 1", exitCode)
		}
		if strings.Contains(stderr, "Error:") {
			t.Errorf("stderr should not contain 'Error:' on abort, got %q", stderr)
		}
	})

	t.Run("it removes multiple tasks when all IDs are valid", func(t *testing.T) {
		taskA := task.Task{
			ID: "tick-aaa111", Title: "First task", Status: task.StatusOpen,
			Priority: 2, Created: now, Updated: now,
		}
		taskB := task.Task{
			ID: "tick-bbb222", Title: "Second task", Status: task.StatusOpen,
			Priority: 2, Created: now, Updated: now,
		}
		taskC := task.Task{
			ID: "tick-ccc333", Title: "Survivor", Status: task.StatusOpen,
			Priority: 2, Created: now, Updated: now,
		}
		dir, tickDir := setupTickProjectWithTasks(t, []task.Task{taskA, taskB, taskC})

		stdout, _, exitCode := runRemove(t, dir, "tick-aaa111", "tick-bbb222", "--force")
		if exitCode != 0 {
			t.Fatalf("exit code = %d, want 0", exitCode)
		}

		tasks := readPersistedTasks(t, tickDir)
		if len(tasks) != 1 {
			t.Fatalf("expected 1 task, got %d", len(tasks))
		}
		if tasks[0].ID != "tick-ccc333" {
			t.Errorf("remaining task ID = %q, want %q", tasks[0].ID, "tick-ccc333")
		}

		// Output should mention both removed tasks.
		if !strings.Contains(stdout, "tick-aaa111") {
			t.Errorf("stdout should mention tick-aaa111, got %q", stdout)
		}
		if !strings.Contains(stdout, "tick-bbb222") {
			t.Errorf("stdout should mention tick-bbb222, got %q", stdout)
		}
	})

	t.Run("it fails with not-found error when first ID is valid but second is invalid", func(t *testing.T) {
		taskA := task.Task{
			ID: "tick-aaa111", Title: "Valid task", Status: task.StatusOpen,
			Priority: 2, Created: now, Updated: now,
		}
		dir, tickDir := setupTickProjectWithTasks(t, []task.Task{taskA})

		_, stderr, exitCode := runRemove(t, dir, "tick-aaa111", "tick-nonexist", "--force")
		if exitCode != 1 {
			t.Errorf("exit code = %d, want 1", exitCode)
		}
		if !strings.Contains(stderr, "task \"tick-nonexist\" not found") {
			t.Errorf("stderr = %q, want it to contain %q", stderr, "task \"tick-nonexist\" not found")
		}

		// All-or-nothing: valid task must still exist.
		tasks := readPersistedTasks(t, tickDir)
		if len(tasks) != 1 {
			t.Fatalf("expected 1 task (no removal), got %d", len(tasks))
		}
		if tasks[0].ID != "tick-aaa111" {
			t.Errorf("task ID = %q, want %q", tasks[0].ID, "tick-aaa111")
		}
	})

	t.Run("it fails with not-found error when all IDs are invalid", func(t *testing.T) {
		taskA := task.Task{
			ID: "tick-aaa111", Title: "Existing task", Status: task.StatusOpen,
			Priority: 2, Created: now, Updated: now,
		}
		dir, tickDir := setupTickProjectWithTasks(t, []task.Task{taskA})

		_, stderr, exitCode := runRemove(t, dir, "tick-nonexist", "tick-alsofake", "--force")
		if exitCode != 1 {
			t.Errorf("exit code = %d, want 1", exitCode)
		}
		if !strings.Contains(stderr, "task \"tick-nonexist\" not found") {
			t.Errorf("stderr = %q, want it to contain %q", stderr, "task \"tick-nonexist\" not found")
		}

		// No tasks should be removed.
		tasks := readPersistedTasks(t, tickDir)
		if len(tasks) != 1 {
			t.Fatalf("expected 1 task (no removal), got %d", len(tasks))
		}
	})

	t.Run("it removes zero tasks when any ID is invalid (all-or-nothing)", func(t *testing.T) {
		taskA := task.Task{
			ID: "tick-aaa111", Title: "Keep me A", Status: task.StatusOpen,
			Priority: 2, Created: now, Updated: now,
		}
		taskB := task.Task{
			ID: "tick-bbb222", Title: "Keep me B", Status: task.StatusOpen,
			Priority: 2, Created: now, Updated: now,
		}
		dir, tickDir := setupTickProjectWithTasks(t, []task.Task{taskA, taskB})

		_, _, exitCode := runRemove(t, dir, "tick-aaa111", "tick-bbb222", "tick-fake99", "--force")
		if exitCode != 1 {
			t.Errorf("exit code = %d, want 1", exitCode)
		}

		tasks := readPersistedTasks(t, tickDir)
		if len(tasks) != 2 {
			t.Fatalf("expected 2 tasks (no removal), got %d", len(tasks))
		}
	})

	t.Run("it reports the first invalid ID in the error message", func(t *testing.T) {
		taskA := task.Task{
			ID: "tick-aaa111", Title: "Valid", Status: task.StatusOpen,
			Priority: 2, Created: now, Updated: now,
		}
		dir, _ := setupTickProjectWithTasks(t, []task.Task{taskA})

		_, stderr, exitCode := runRemove(t, dir, "tick-aaa111", "tick-bad111", "tick-bad222", "--force")
		if exitCode != 1 {
			t.Errorf("exit code = %d, want 1", exitCode)
		}
		wantErr := "Error: task \"tick-bad111\" not found\n"
		if stderr != wantErr {
			t.Errorf("stderr = %q, want %q", stderr, wantErr)
		}
	})

	t.Run("it cleans up BlockedBy references for all removed task IDs", func(t *testing.T) {
		taskA := task.Task{
			ID: "tick-aaa111", Title: "Blocker A", Status: task.StatusOpen,
			Priority: 2, Created: now, Updated: now,
		}
		taskB := task.Task{
			ID: "tick-bbb222", Title: "Blocker B", Status: task.StatusOpen,
			Priority: 2, Created: now, Updated: now,
		}
		taskC := task.Task{
			ID: "tick-ccc333", Title: "Survivor blocked by both", Status: task.StatusOpen,
			Priority: 2, Created: now, Updated: now,
			BlockedBy: []string{"tick-aaa111", "tick-bbb222", "tick-ddd444"},
		}
		taskD := task.Task{
			ID: "tick-ddd444", Title: "Another survivor", Status: task.StatusOpen,
			Priority: 2, Created: now, Updated: now,
			BlockedBy: []string{"tick-aaa111"},
		}
		dir, tickDir := setupTickProjectWithTasks(t, []task.Task{taskA, taskB, taskC, taskD})

		_, _, exitCode := runRemove(t, dir, "tick-aaa111", "tick-bbb222", "--force")
		if exitCode != 0 {
			t.Fatalf("exit code = %d, want 0", exitCode)
		}

		tasks := readPersistedTasks(t, tickDir)
		if len(tasks) != 2 {
			t.Fatalf("expected 2 tasks, got %d", len(tasks))
		}

		for _, tk := range tasks {
			for _, dep := range tk.BlockedBy {
				if dep == "tick-aaa111" || dep == "tick-bbb222" {
					t.Errorf("task %s still has removed ID %s in BlockedBy", tk.ID, dep)
				}
			}
		}

		// taskC should retain only tick-ddd444.
		for _, tk := range tasks {
			if tk.ID == "tick-ccc333" {
				if len(tk.BlockedBy) != 1 || tk.BlockedBy[0] != "tick-ddd444" {
					t.Errorf("task tick-ccc333 BlockedBy = %v, want [tick-ddd444]", tk.BlockedBy)
				}
			}
		}

		// taskD should have empty BlockedBy.
		for _, tk := range tasks {
			if tk.ID == "tick-ddd444" {
				if len(tk.BlockedBy) != 0 {
					t.Errorf("task tick-ddd444 BlockedBy = %v, want []", tk.BlockedBy)
				}
			}
		}
	})

	t.Run("it preserves single-ID removal behavior", func(t *testing.T) {
		taskA := task.Task{
			ID: "tick-aaa111", Title: "Single remove", Status: task.StatusOpen,
			Priority: 2, Created: now, Updated: now,
		}
		taskB := task.Task{
			ID: "tick-bbb222", Title: "Unrelated", Status: task.StatusOpen,
			Priority: 2, Created: now, Updated: now,
		}
		dir, tickDir := setupTickProjectWithTasks(t, []task.Task{taskA, taskB})

		stdout, _, exitCode := runRemove(t, dir, "tick-aaa111", "--force")
		if exitCode != 0 {
			t.Fatalf("exit code = %d, want 0", exitCode)
		}

		tasks := readPersistedTasks(t, tickDir)
		if len(tasks) != 1 {
			t.Fatalf("expected 1 task, got %d", len(tasks))
		}
		if tasks[0].ID != "tick-bbb222" {
			t.Errorf("remaining task ID = %q, want %q", tasks[0].ID, "tick-bbb222")
		}
		if !strings.Contains(stdout, "Removed tick-aaa111") {
			t.Errorf("stdout should contain 'Removed tick-aaa111', got %q", stdout)
		}
	})

	// === Cascade integration tests (task 3-4) ===

	t.Run("it removes parent and all descendants when removing a parent with --force", func(t *testing.T) {
		parent := task.Task{
			ID: "tick-parent", Title: "Parent task", Status: task.StatusOpen,
			Priority: 2, Created: now, Updated: now,
		}
		child1 := task.Task{
			ID: "tick-child1", Title: "Child one", Status: task.StatusOpen,
			Priority: 2, Created: now, Updated: now, Parent: "tick-parent",
		}
		child2 := task.Task{
			ID: "tick-child2", Title: "Child two", Status: task.StatusOpen,
			Priority: 2, Created: now, Updated: now, Parent: "tick-parent",
		}
		survivor := task.Task{
			ID: "tick-surviv", Title: "Survivor", Status: task.StatusOpen,
			Priority: 2, Created: now, Updated: now,
		}
		dir, tickDir := setupTickProjectWithTasks(t, []task.Task{parent, child1, child2, survivor})

		_, _, exitCode := runRemove(t, dir, "tick-parent", "--force")
		if exitCode != 0 {
			t.Fatalf("exit code = %d, want 0", exitCode)
		}

		tasks := readPersistedTasks(t, tickDir)
		if len(tasks) != 1 {
			t.Fatalf("expected 1 task, got %d", len(tasks))
		}
		if tasks[0].ID != "tick-surviv" {
			t.Errorf("remaining task ID = %q, want %q", tasks[0].ID, "tick-surviv")
		}
	})

	t.Run("it removes 3-level hierarchy (parent -> child -> grandchild) with --force", func(t *testing.T) {
		parent := task.Task{
			ID: "tick-parent", Title: "Parent", Status: task.StatusOpen,
			Priority: 2, Created: now, Updated: now,
		}
		child := task.Task{
			ID: "tick-child0", Title: "Child", Status: task.StatusOpen,
			Priority: 2, Created: now, Updated: now, Parent: "tick-parent",
		}
		grandchild := task.Task{
			ID: "tick-grndch", Title: "Grandchild", Status: task.StatusOpen,
			Priority: 2, Created: now, Updated: now, Parent: "tick-child0",
		}
		survivor := task.Task{
			ID: "tick-surviv", Title: "Survivor", Status: task.StatusOpen,
			Priority: 2, Created: now, Updated: now,
		}
		dir, tickDir := setupTickProjectWithTasks(t, []task.Task{parent, child, grandchild, survivor})

		_, _, exitCode := runRemove(t, dir, "tick-parent", "--force")
		if exitCode != 0 {
			t.Fatalf("exit code = %d, want 0", exitCode)
		}

		tasks := readPersistedTasks(t, tickDir)
		if len(tasks) != 1 {
			t.Fatalf("expected 1 task, got %d", len(tasks))
		}
		if tasks[0].ID != "tick-surviv" {
			t.Errorf("remaining task ID = %q, want %q", tasks[0].ID, "tick-surviv")
		}
	})

	t.Run("it does not remove parent when removing a child with --force", func(t *testing.T) {
		parent := task.Task{
			ID: "tick-parent", Title: "Parent", Status: task.StatusOpen,
			Priority: 2, Created: now, Updated: now,
		}
		child := task.Task{
			ID: "tick-child0", Title: "Child", Status: task.StatusOpen,
			Priority: 2, Created: now, Updated: now, Parent: "tick-parent",
		}
		dir, tickDir := setupTickProjectWithTasks(t, []task.Task{parent, child})

		_, _, exitCode := runRemove(t, dir, "tick-child0", "--force")
		if exitCode != 0 {
			t.Fatalf("exit code = %d, want 0", exitCode)
		}

		tasks := readPersistedTasks(t, tickDir)
		if len(tasks) != 1 {
			t.Fatalf("expected 1 task, got %d", len(tasks))
		}
		if tasks[0].ID != "tick-parent" {
			t.Errorf("remaining task ID = %q, want %q", tasks[0].ID, "tick-parent")
		}
	})

	t.Run("it does not remove siblings when removing a child with --force", func(t *testing.T) {
		parent := task.Task{
			ID: "tick-parent", Title: "Parent", Status: task.StatusOpen,
			Priority: 2, Created: now, Updated: now,
		}
		child1 := task.Task{
			ID: "tick-child1", Title: "Child one", Status: task.StatusOpen,
			Priority: 2, Created: now, Updated: now, Parent: "tick-parent",
		}
		child2 := task.Task{
			ID: "tick-child2", Title: "Child two", Status: task.StatusOpen,
			Priority: 2, Created: now, Updated: now, Parent: "tick-parent",
		}
		dir, tickDir := setupTickProjectWithTasks(t, []task.Task{parent, child1, child2})

		_, _, exitCode := runRemove(t, dir, "tick-child1", "--force")
		if exitCode != 0 {
			t.Fatalf("exit code = %d, want 0", exitCode)
		}

		tasks := readPersistedTasks(t, tickDir)
		if len(tasks) != 2 {
			t.Fatalf("expected 2 tasks, got %d", len(tasks))
		}
		// Should have parent and child2 remaining.
		remaining := make(map[string]bool)
		for _, tk := range tasks {
			remaining[tk.ID] = true
		}
		if !remaining["tick-parent"] {
			t.Errorf("expected tick-parent to remain")
		}
		if !remaining["tick-child2"] {
			t.Errorf("expected tick-child2 to remain")
		}
	})

	t.Run("it shows descendants in confirmation prompt when removing parent without --force", func(t *testing.T) {
		parent := task.Task{
			ID: "tick-parent", Title: "Parent task", Status: task.StatusOpen,
			Priority: 2, Created: now, Updated: now,
		}
		child1 := task.Task{
			ID: "tick-child1", Title: "Child one", Status: task.StatusOpen,
			Priority: 2, Created: now, Updated: now, Parent: "tick-parent",
		}
		child2 := task.Task{
			ID: "tick-child2", Title: "Child two", Status: task.StatusOpen,
			Priority: 2, Created: now, Updated: now, Parent: "tick-parent",
		}
		dir, _ := setupTickProjectWithTasks(t, []task.Task{parent, child1, child2})

		_, stderr, _ := runRemoveWithStdin(t, dir, "n\n", "tick-parent")

		// Prompt should mention target.
		if !strings.Contains(stderr, "tick-parent") {
			t.Errorf("stderr should mention target tick-parent, got %q", stderr)
		}
		if !strings.Contains(stderr, "Parent task") {
			t.Errorf("stderr should mention target title, got %q", stderr)
		}
		// Prompt should mention descendants.
		if !strings.Contains(stderr, "descendants") {
			t.Errorf("stderr should mention 'descendants', got %q", stderr)
		}
		if !strings.Contains(stderr, "tick-child1") {
			t.Errorf("stderr should mention cascaded child tick-child1, got %q", stderr)
		}
		if !strings.Contains(stderr, "tick-child2") {
			t.Errorf("stderr should mention cascaded child tick-child2, got %q", stderr)
		}
	})

	t.Run("it leaves a descendant blocked by another descendant out of the dependencies it will update", func(t *testing.T) {
		parent := task.Task{
			ID: "tick-parent", Title: "Parent task", Status: task.StatusOpen,
			Priority: 2, Created: now, Updated: now,
		}
		child1 := task.Task{
			ID: "tick-child1", Title: "Child one", Status: task.StatusOpen,
			Priority: 2, Created: now, Updated: now, Parent: "tick-parent",
		}
		child2 := task.Task{
			ID: "tick-child2", Title: "Child two", Status: task.StatusOpen,
			Priority: 2, Created: now, Updated: now, Parent: "tick-parent",
			BlockedBy: []string{"tick-child1"},
		}
		dir, _ := setupTickProjectWithTasks(t, []task.Task{parent, child1, child2})

		_, stderr, _ := runRemoveWithStdin(t, dir, "n\n", "tick-parent")

		want := "Remove task tick-parent \"Parent task\"?\n" +
			"Will also remove descendants:\n" +
			"  tick-child1 \"Child one\"\n" +
			"  tick-child2 \"Child two\"\n" +
			"Proceed? [y/N] Aborted.\n"
		if stderr != want {
			t.Errorf("stderr = %q, want %q", stderr, want)
		}
	})

	t.Run("it shows affected dependency tasks in confirmation prompt", func(t *testing.T) {
		blocker := task.Task{
			ID: "tick-blockr", Title: "Blocker", Status: task.StatusOpen,
			Priority: 2, Created: now, Updated: now,
		}
		blocked := task.Task{
			ID: "tick-blkd01", Title: "Blocked task", Status: task.StatusOpen,
			Priority: 2, Created: now, Updated: now,
			BlockedBy: []string{"tick-blockr"},
		}
		dir, _ := setupTickProjectWithTasks(t, []task.Task{blocker, blocked})

		_, stderr, _ := runRemoveWithStdin(t, dir, "n\n", "tick-blockr")

		// Prompt should mention the affected dependency.
		if !strings.Contains(stderr, "dependencies") {
			t.Errorf("stderr should mention 'dependencies', got %q", stderr)
		}
		if !strings.Contains(stderr, "tick-blkd01") {
			t.Errorf("stderr should mention affected task tick-blkd01, got %q", stderr)
		}
	})

	t.Run("it proceeds with cascade removal when user confirms with y", func(t *testing.T) {
		parent := task.Task{
			ID: "tick-parent", Title: "Parent", Status: task.StatusOpen,
			Priority: 2, Created: now, Updated: now,
		}
		child := task.Task{
			ID: "tick-child0", Title: "Child", Status: task.StatusOpen,
			Priority: 2, Created: now, Updated: now, Parent: "tick-parent",
		}
		survivor := task.Task{
			ID: "tick-surviv", Title: "Survivor", Status: task.StatusOpen,
			Priority: 2, Created: now, Updated: now,
		}
		dir, tickDir := setupTickProjectWithTasks(t, []task.Task{parent, child, survivor})

		stdout, _, exitCode := runRemoveWithStdin(t, dir, "y\n", "tick-parent")
		if exitCode != 0 {
			t.Fatalf("exit code = %d, want 0", exitCode)
		}

		tasks := readPersistedTasks(t, tickDir)
		if len(tasks) != 1 {
			t.Fatalf("expected 1 task, got %d", len(tasks))
		}
		if tasks[0].ID != "tick-surviv" {
			t.Errorf("remaining task ID = %q, want %q", tasks[0].ID, "tick-surviv")
		}
		// Output should mention both removed tasks.
		if !strings.Contains(stdout, "tick-parent") {
			t.Errorf("stdout should mention tick-parent, got %q", stdout)
		}
		if !strings.Contains(stdout, "tick-child0") {
			t.Errorf("stdout should mention tick-child0, got %q", stdout)
		}
	})

	t.Run("it aborts cascade removal when user declines", func(t *testing.T) {
		parent := task.Task{
			ID: "tick-parent", Title: "Parent", Status: task.StatusOpen,
			Priority: 2, Created: now, Updated: now,
		}
		child := task.Task{
			ID: "tick-child0", Title: "Child", Status: task.StatusOpen,
			Priority: 2, Created: now, Updated: now, Parent: "tick-parent",
		}
		dir, tickDir := setupTickProjectWithTasks(t, []task.Task{parent, child})

		_, stderr, exitCode := runRemoveWithStdin(t, dir, "n\n", "tick-parent")
		if exitCode != 1 {
			t.Errorf("exit code = %d, want 1", exitCode)
		}
		if !strings.Contains(stderr, "Aborted.") {
			t.Errorf("stderr should contain 'Aborted.', got %q", stderr)
		}

		// All tasks should remain.
		tasks := readPersistedTasks(t, tickDir)
		if len(tasks) != 2 {
			t.Fatalf("expected 2 tasks (no removal), got %d", len(tasks))
		}
	})

	t.Run("it skips prompt entirely with --force for cascade removal", func(t *testing.T) {
		parent := task.Task{
			ID: "tick-parent", Title: "Parent", Status: task.StatusOpen,
			Priority: 2, Created: now, Updated: now,
		}
		child := task.Task{
			ID: "tick-child0", Title: "Child", Status: task.StatusOpen,
			Priority: 2, Created: now, Updated: now, Parent: "tick-parent",
		}
		dir, tickDir := setupTickProjectWithTasks(t, []task.Task{parent, child})

		_, stderr, exitCode := runRemove(t, dir, "tick-parent", "--force")
		if exitCode != 0 {
			t.Fatalf("exit code = %d, want 0", exitCode)
		}

		// stderr should not contain any prompt.
		if strings.Contains(stderr, "[y/N]") {
			t.Errorf("stderr should not contain prompt with --force, got %q", stderr)
		}

		tasks := readPersistedTasks(t, tickDir)
		if len(tasks) != 0 {
			t.Errorf("expected 0 tasks after forced cascade remove, got %d", len(tasks))
		}
	})

	t.Run("it cleans BlockedBy references for all cascaded descendant IDs on surviving tasks", func(t *testing.T) {
		parent := task.Task{
			ID: "tick-parent", Title: "Parent", Status: task.StatusOpen,
			Priority: 2, Created: now, Updated: now,
		}
		child := task.Task{
			ID: "tick-child0", Title: "Child", Status: task.StatusOpen,
			Priority: 2, Created: now, Updated: now, Parent: "tick-parent",
		}
		survivor := task.Task{
			ID: "tick-surviv", Title: "Survivor", Status: task.StatusOpen,
			Priority: 2, Created: now, Updated: now,
			BlockedBy: []string{"tick-parent", "tick-child0", "tick-other0"},
		}
		other := task.Task{
			ID: "tick-other0", Title: "Other blocker", Status: task.StatusOpen,
			Priority: 2, Created: now, Updated: now,
		}
		dir, tickDir := setupTickProjectWithTasks(t, []task.Task{parent, child, survivor, other})

		_, _, exitCode := runRemove(t, dir, "tick-parent", "--force")
		if exitCode != 0 {
			t.Fatalf("exit code = %d, want 0", exitCode)
		}

		tasks := readPersistedTasks(t, tickDir)
		// Should have survivor and other remaining.
		if len(tasks) != 2 {
			t.Fatalf("expected 2 tasks, got %d", len(tasks))
		}

		for _, tk := range tasks {
			if tk.ID == "tick-surviv" {
				// Should only have tick-other0 remaining in BlockedBy.
				if len(tk.BlockedBy) != 1 || tk.BlockedBy[0] != "tick-other0" {
					t.Errorf("survivor BlockedBy = %v, want [tick-other0]", tk.BlockedBy)
				}
			}
		}
	})

	t.Run("it reports all cascade-removed tasks in RemovalResult.Removed", func(t *testing.T) {
		parent := task.Task{
			ID: "tick-parent", Title: "Parent", Status: task.StatusOpen,
			Priority: 2, Created: now, Updated: now,
		}
		child := task.Task{
			ID: "tick-child0", Title: "Child", Status: task.StatusOpen,
			Priority: 2, Created: now, Updated: now, Parent: "tick-parent",
		}
		dir, _ := setupTickProjectWithTasks(t, []task.Task{parent, child})

		stdout, _, exitCode := runRemove(t, dir, "tick-parent", "--force")
		if exitCode != 0 {
			t.Fatalf("exit code = %d, want 0", exitCode)
		}

		// Output should mention both parent and child as removed.
		if !strings.Contains(stdout, "Removed tick-parent") {
			t.Errorf("stdout should contain 'Removed tick-parent', got %q", stdout)
		}
		if !strings.Contains(stdout, "Removed tick-child0") {
			t.Errorf("stdout should contain 'Removed tick-child0', got %q", stdout)
		}
	})

	t.Run("it reports dep-updated tasks in RemovalResult.DepsUpdated for cascade-removed IDs", func(t *testing.T) {
		parent := task.Task{
			ID: "tick-parent", Title: "Parent", Status: task.StatusOpen,
			Priority: 2, Created: now, Updated: now,
		}
		child := task.Task{
			ID: "tick-child0", Title: "Child", Status: task.StatusOpen,
			Priority: 2, Created: now, Updated: now, Parent: "tick-parent",
		}
		survivor := task.Task{
			ID: "tick-surviv", Title: "Survivor", Status: task.StatusOpen,
			Priority: 2, Created: now, Updated: now,
			BlockedBy: []string{"tick-child0"},
		}
		dir, _ := setupTickProjectWithTasks(t, []task.Task{parent, child, survivor})

		stdout, _, exitCode := runRemove(t, dir, "tick-parent", "--force")
		if exitCode != 0 {
			t.Fatalf("exit code = %d, want 0", exitCode)
		}

		// Output should report dependency update on survivor.
		if !strings.Contains(stdout, "Updated dependencies") {
			t.Errorf("stdout should contain 'Updated dependencies', got %q", stdout)
		}
		if !strings.Contains(stdout, "tick-surviv") {
			t.Errorf("stdout should mention tick-surviv in dep update, got %q", stdout)
		}
	})

	t.Run("it retains simple prompt format for single target with no children and no dep impact", func(t *testing.T) {
		taskA := task.Task{
			ID: "tick-abc123", Title: "Solo task", Status: task.StatusOpen,
			Priority: 2, Created: now, Updated: now,
		}
		dir, _ := setupTickProjectWithTasks(t, []task.Task{taskA})

		_, stderr, _ := runRemoveWithStdin(t, dir, "n\n", "tick-abc123")
		wantPrompt := `Remove task tick-abc123 "Solo task"? [y/N] `
		if !strings.Contains(stderr, wantPrompt) {
			t.Errorf("stderr should contain simple prompt %q, got %q", wantPrompt, stderr)
		}
		// Should NOT contain cascade or dependency sections.
		if strings.Contains(stderr, "descendants") {
			t.Errorf("stderr should not mention descendants for leaf task, got %q", stderr)
		}
		if strings.Contains(stderr, "dependencies") {
			t.Errorf("stderr should not mention dependencies for no-dep-impact task, got %q", stderr)
		}
	})

	t.Run("it writes cascade prompt to stderr not stdout", func(t *testing.T) {
		parent := task.Task{
			ID: "tick-parent", Title: "Parent", Status: task.StatusOpen,
			Priority: 2, Created: now, Updated: now,
		}
		child := task.Task{
			ID: "tick-child0", Title: "Child", Status: task.StatusOpen,
			Priority: 2, Created: now, Updated: now, Parent: "tick-parent",
		}
		dir, _ := setupTickProjectWithTasks(t, []task.Task{parent, child})

		stdout, stderr, exitCode := runRemoveWithStdin(t, dir, "n\n", "tick-parent")
		if exitCode != 1 {
			t.Errorf("exit code = %d, want 1", exitCode)
		}

		// Prompt text should be on stderr.
		if !strings.Contains(stderr, "tick-parent") {
			t.Errorf("stderr should contain prompt text, got %q", stderr)
		}
		if !strings.Contains(stderr, "descendants") {
			t.Errorf("stderr should contain 'descendants', got %q", stderr)
		}
		// stdout should be empty on abort.
		if stdout != "" {
			t.Errorf("stdout should be empty on abort, got %q", stdout)
		}
	})

	t.Run("it does not modify JSONL when validation fails", func(t *testing.T) {
		taskA := task.Task{
			ID: "tick-aaa111", Title: "Protected", Status: task.StatusOpen,
			Priority: 2, Created: now, Updated: now,
		}
		dir, tickDir := setupTickProjectWithTasks(t, []task.Task{taskA})

		// Read JSONL content before the failed remove attempt.
		jsonlBefore := readJSONLBytes(t, tickDir)

		_, _, exitCode := runRemove(t, dir, "tick-aaa111", "tick-nonexist", "--force")
		if exitCode != 1 {
			t.Errorf("exit code = %d, want 1", exitCode)
		}

		// JSONL content should be byte-identical.
		jsonlAfter := readJSONLBytes(t, tickDir)
		if !bytes.Equal(jsonlBefore, jsonlAfter) {
			t.Errorf("JSONL was modified when validation failed\nbefore: %q\nafter:  %q", jsonlBefore, jsonlAfter)
		}
	})
}

func TestBulkCascadeInteraction(t *testing.T) {
	now := time.Now().UTC().Truncate(time.Second)

	t.Run("explicit arg that is also a cascaded descendant is removed once", func(t *testing.T) {
		// A -> B -> C, plus unrelated D.
		// Remove [A, B, --force]. Expect: A, B, C removed; D survives.
		taskA := task.Task{
			ID: "tick-aaa111", Title: "Root A", Status: task.StatusOpen,
			Priority: 2, Created: now, Updated: now,
		}
		taskB := task.Task{
			ID: "tick-bbb222", Title: "Child B", Status: task.StatusOpen,
			Priority: 2, Created: now, Updated: now, Parent: "tick-aaa111",
		}
		taskC := task.Task{
			ID: "tick-ccc333", Title: "Grandchild C", Status: task.StatusOpen,
			Priority: 2, Created: now, Updated: now, Parent: "tick-bbb222",
		}
		taskD := task.Task{
			ID: "tick-ddd444", Title: "Unrelated D", Status: task.StatusOpen,
			Priority: 2, Created: now, Updated: now,
		}
		dir, tickDir := setupTickProjectWithTasks(t, []task.Task{taskA, taskB, taskC, taskD})

		stdout, _, exitCode := runRemove(t, dir, "tick-aaa111", "tick-bbb222", "--force")
		if exitCode != 0 {
			t.Fatalf("exit code = %d, want 0", exitCode)
		}

		tasks := readPersistedTasks(t, tickDir)
		if len(tasks) != 1 {
			t.Fatalf("expected 1 task, got %d", len(tasks))
		}
		if tasks[0].ID != "tick-ddd444" {
			t.Errorf("remaining task ID = %q, want %q", tasks[0].ID, "tick-ddd444")
		}

		// Verify output mentions exactly 3 removed tasks, no duplicates.
		removedCount := strings.Count(stdout, "Removed")
		if removedCount != 3 {
			t.Errorf("expected 3 'Removed' entries in output, got %d; stdout = %q", removedCount, stdout)
		}
	})

	t.Run("two targets where one is ancestor of the other", func(t *testing.T) {
		// A -> B -> C. Remove [A, C, --force]. All three removed once.
		taskA := task.Task{
			ID: "tick-aaa111", Title: "Root A", Status: task.StatusOpen,
			Priority: 2, Created: now, Updated: now,
		}
		taskB := task.Task{
			ID: "tick-bbb222", Title: "Child B", Status: task.StatusOpen,
			Priority: 2, Created: now, Updated: now, Parent: "tick-aaa111",
		}
		taskC := task.Task{
			ID: "tick-ccc333", Title: "Grandchild C", Status: task.StatusOpen,
			Priority: 2, Created: now, Updated: now, Parent: "tick-bbb222",
		}
		dir, tickDir := setupTickProjectWithTasks(t, []task.Task{taskA, taskB, taskC})

		stdout, _, exitCode := runRemove(t, dir, "tick-aaa111", "tick-ccc333", "--force")
		if exitCode != 0 {
			t.Fatalf("exit code = %d, want 0", exitCode)
		}

		tasks := readPersistedTasks(t, tickDir)
		if len(tasks) != 0 {
			t.Fatalf("expected 0 tasks, got %d", len(tasks))
		}

		// Verify output mentions exactly 3 removed tasks.
		removedCount := strings.Count(stdout, "Removed")
		if removedCount != 3 {
			t.Errorf("expected 3 'Removed' entries in output, got %d; stdout = %q", removedCount, stdout)
		}
	})

	t.Run("bulk removal of unrelated leaf tasks", func(t *testing.T) {
		// A, B, C, D (all leaves). Remove [A, C, --force]. A and C removed; B and D survive.
		taskA := task.Task{
			ID: "tick-aaa111", Title: "Leaf A", Status: task.StatusOpen,
			Priority: 2, Created: now, Updated: now,
		}
		taskB := task.Task{
			ID: "tick-bbb222", Title: "Leaf B", Status: task.StatusOpen,
			Priority: 2, Created: now, Updated: now,
		}
		taskC := task.Task{
			ID: "tick-ccc333", Title: "Leaf C", Status: task.StatusOpen,
			Priority: 2, Created: now, Updated: now,
		}
		taskD := task.Task{
			ID: "tick-ddd444", Title: "Leaf D", Status: task.StatusOpen,
			Priority: 2, Created: now, Updated: now,
		}
		dir, tickDir := setupTickProjectWithTasks(t, []task.Task{taskA, taskB, taskC, taskD})

		stdout, _, exitCode := runRemove(t, dir, "tick-aaa111", "tick-ccc333", "--force")
		if exitCode != 0 {
			t.Fatalf("exit code = %d, want 0", exitCode)
		}

		tasks := readPersistedTasks(t, tickDir)
		if len(tasks) != 2 {
			t.Fatalf("expected 2 tasks, got %d", len(tasks))
		}

		remaining := make(map[string]bool)
		for _, tk := range tasks {
			remaining[tk.ID] = true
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
			t.Errorf("expected 2 'Removed' entries in output, got %d; stdout = %q", removedCount, stdout)
		}
	})

	t.Run("dependency cleanup covers all expanded cascade IDs", func(t *testing.T) {
		// Parent -> Child1, Parent -> Child2. Survivor blocked by [Child1, Child2].
		// Remove [Parent, --force]. Parent, Child1, Child2 removed. Survivor.BlockedBy empty.
		parent := task.Task{
			ID: "tick-parent", Title: "Parent", Status: task.StatusOpen,
			Priority: 2, Created: now, Updated: now,
		}
		child1 := task.Task{
			ID: "tick-chld01", Title: "Child1", Status: task.StatusOpen,
			Priority: 2, Created: now, Updated: now, Parent: "tick-parent",
		}
		child2 := task.Task{
			ID: "tick-chld02", Title: "Child2", Status: task.StatusOpen,
			Priority: 2, Created: now, Updated: now, Parent: "tick-parent",
		}
		survivor := task.Task{
			ID: "tick-surviv", Title: "Survivor", Status: task.StatusOpen,
			Priority: 2, Created: now, Updated: now,
			BlockedBy: []string{"tick-chld01", "tick-chld02"},
		}
		dir, tickDir := setupTickProjectWithTasks(t, []task.Task{parent, child1, child2, survivor})

		stdout, _, exitCode := runRemove(t, dir, "tick-parent", "--force")
		if exitCode != 0 {
			t.Fatalf("exit code = %d, want 0", exitCode)
		}

		tasks := readPersistedTasks(t, tickDir)
		if len(tasks) != 1 {
			t.Fatalf("expected 1 task, got %d", len(tasks))
		}
		if tasks[0].ID != "tick-surviv" {
			t.Errorf("remaining task ID = %q, want %q", tasks[0].ID, "tick-surviv")
		}
		if len(tasks[0].BlockedBy) != 0 {
			t.Errorf("survivor BlockedBy = %v, want empty", tasks[0].BlockedBy)
		}

		// Output should report dependency update on survivor.
		if !strings.Contains(stdout, "Updated dependencies") {
			t.Errorf("stdout should contain 'Updated dependencies', got %q", stdout)
		}
		if !strings.Contains(stdout, "tick-surviv") {
			t.Errorf("stdout should mention tick-surviv in dep update, got %q", stdout)
		}
	})

	t.Run("confirmation prompt shows deduplicated blast radius for bulk+cascade", func(t *testing.T) {
		// A -> B -> C, plus leaf D. Remove [A, B, D] (no --force), stdin "y\n".
		// Prompt should mention A, B, C, D. B not listed twice. All four removed.
		taskA := task.Task{
			ID: "tick-aaa111", Title: "Root A", Status: task.StatusOpen,
			Priority: 2, Created: now, Updated: now,
		}
		taskB := task.Task{
			ID: "tick-bbb222", Title: "Child B", Status: task.StatusOpen,
			Priority: 2, Created: now, Updated: now, Parent: "tick-aaa111",
		}
		taskC := task.Task{
			ID: "tick-ccc333", Title: "Grandchild C", Status: task.StatusOpen,
			Priority: 2, Created: now, Updated: now, Parent: "tick-bbb222",
		}
		taskD := task.Task{
			ID: "tick-ddd444", Title: "Leaf D", Status: task.StatusOpen,
			Priority: 2, Created: now, Updated: now,
		}
		dir, tickDir := setupTickProjectWithTasks(t, []task.Task{taskA, taskB, taskC, taskD})

		_, stderr, exitCode := runRemoveWithStdin(t, dir, "y\n", "tick-aaa111", "tick-bbb222", "tick-ddd444")
		if exitCode != 0 {
			t.Fatalf("exit code = %d, want 0; stderr = %q", exitCode, stderr)
		}

		// All four tasks should be removed.
		tasks := readPersistedTasks(t, tickDir)
		if len(tasks) != 0 {
			t.Fatalf("expected 0 tasks, got %d", len(tasks))
		}

		// Prompt (stderr) should mention all four task IDs.
		for _, id := range []string{"tick-aaa111", "tick-bbb222", "tick-ccc333", "tick-ddd444"} {
			if !strings.Contains(stderr, id) {
				t.Errorf("stderr should mention %s, got %q", id, stderr)
			}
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
		taskA := task.Task{
			ID: "tick-aaa111", Title: "Parent A", Status: task.StatusOpen,
			Priority: 2, Created: now, Updated: now,
		}
		taskB := task.Task{
			ID: "tick-bbb222", Title: "Child B", Status: task.StatusOpen,
			Priority: 2, Created: now, Updated: now, Parent: "tick-aaa111",
		}
		taskC := task.Task{
			ID: "tick-ccc333", Title: "Leaf C", Status: task.StatusOpen,
			Priority: 2, Created: now, Updated: now,
		}
		dir, tickDir := setupTickProjectWithTasks(t, []task.Task{taskA, taskB, taskC})

		_, stderr, exitCode := runRemoveWithStdin(t, dir, "n\n", "tick-aaa111", "tick-ccc333")
		if exitCode != 1 {
			t.Errorf("exit code = %d, want 1", exitCode)
		}
		if !strings.Contains(stderr, "Aborted.") {
			t.Errorf("stderr should contain 'Aborted.', got %q", stderr)
		}

		// All tasks should remain.
		tasks := readPersistedTasks(t, tickDir)
		if len(tasks) != 3 {
			t.Fatalf("expected 3 tasks (no removal), got %d", len(tasks))
		}
	})
}

func TestComputeBlastRadius(t *testing.T) {
	now := time.Now().UTC().Truncate(time.Second)

	t.Run("it returns target tasks for valid IDs", func(t *testing.T) {
		tasks := []task.Task{
			{ID: "tick-abc123", Title: "Target", Status: task.StatusOpen, Priority: 2, Created: now, Updated: now},
			{ID: "tick-def456", Title: "Other", Status: task.StatusOpen, Priority: 2, Created: now, Updated: now},
		}

		br, err := computeBlastRadius(tasks, []string{"tick-abc123"})
		if err != nil {
			t.Fatalf("computeBlastRadius returned error: %v", err)
		}
		if len(br.targetTasks) != 1 {
			t.Fatalf("targetTasks length = %d, want 1", len(br.targetTasks))
		}
		if br.targetTasks[0].ID != "tick-abc123" {
			t.Errorf("targetTasks[0].ID = %q, want %q", br.targetTasks[0].ID, "tick-abc123")
		}
	})

	t.Run("it returns error for nonexistent ID", func(t *testing.T) {
		tasks := []task.Task{
			{ID: "tick-abc123", Title: "Exists", Status: task.StatusOpen, Priority: 2, Created: now, Updated: now},
		}

		_, err := computeBlastRadius(tasks, []string{"tick-nonexist"})
		if err == nil {
			t.Fatal("expected error for nonexistent ID")
		}
		if !strings.Contains(err.Error(), "task \"tick-nonexist\" not found") {
			t.Errorf("error = %q, want to contain %q", err.Error(), "task \"tick-nonexist\" not found")
		}
	})

	t.Run("it includes cascaded descendants", func(t *testing.T) {
		tasks := []task.Task{
			{ID: "tick-parent", Title: "Parent", Status: task.StatusOpen, Priority: 2, Created: now, Updated: now},
			{ID: "tick-child1", Title: "Child", Status: task.StatusOpen, Priority: 2, Created: now, Updated: now, Parent: "tick-parent"},
		}

		br, err := computeBlastRadius(tasks, []string{"tick-parent"})
		if err != nil {
			t.Fatalf("computeBlastRadius returned error: %v", err)
		}
		if len(br.cascadedTasks) != 1 {
			t.Fatalf("cascadedTasks length = %d, want 1", len(br.cascadedTasks))
		}
		if br.cascadedTasks[0].ID != "tick-child1" {
			t.Errorf("cascadedTasks[0].ID = %q, want %q", br.cascadedTasks[0].ID, "tick-child1")
		}
	})

	t.Run("it identifies affected dependency tasks", func(t *testing.T) {
		tasks := []task.Task{
			{ID: "tick-abc123", Title: "Blocker", Status: task.StatusOpen, Priority: 2, Created: now, Updated: now},
			{ID: "tick-def456", Title: "Blocked", Status: task.StatusOpen, Priority: 2, Created: now, Updated: now,
				BlockedBy: []string{"tick-abc123"}},
		}

		br, err := computeBlastRadius(tasks, []string{"tick-abc123"})
		if err != nil {
			t.Fatalf("computeBlastRadius returned error: %v", err)
		}
		if len(br.affectedDeps) != 1 {
			t.Fatalf("affectedDeps length = %d, want 1", len(br.affectedDeps))
		}
		if br.affectedDeps[0].ID != "tick-def456" {
			t.Errorf("affectedDeps[0].ID = %q, want %q", br.affectedDeps[0].ID, "tick-def456")
		}
	})

	t.Run("it does not modify the input task slice", func(t *testing.T) {
		tasks := []task.Task{
			{ID: "tick-abc123", Title: "Target", Status: task.StatusOpen, Priority: 2, Created: now, Updated: now},
		}
		origLen := len(tasks)

		_, err := computeBlastRadius(tasks, []string{"tick-abc123"})
		if err != nil {
			t.Fatalf("computeBlastRadius returned error: %v", err)
		}
		if len(tasks) != origLen {
			t.Errorf("tasks slice length changed from %d to %d", origLen, len(tasks))
		}
	})
}

func TestApplyRemoval(t *testing.T) {
	now := time.Now().UTC().Truncate(time.Second)

	t.Run("it removes target task and returns filtered slice", func(t *testing.T) {
		tasks := []task.Task{
			{ID: "tick-abc123", Title: "Remove me", Status: task.StatusOpen, Priority: 2, Created: now, Updated: now},
			{ID: "tick-def456", Title: "Keep me", Status: task.StatusOpen, Priority: 2, Created: now, Updated: now},
		}

		filtered, result, err := applyRemoval(tasks, []string{"tick-abc123"}, nil)
		if err != nil {
			t.Fatalf("applyRemoval returned error: %v", err)
		}
		if len(filtered) != 1 {
			t.Fatalf("filtered length = %d, want 1", len(filtered))
		}
		if filtered[0].ID != "tick-def456" {
			t.Errorf("filtered[0].ID = %q, want %q", filtered[0].ID, "tick-def456")
		}
		if len(result.Removed) != 1 {
			t.Fatalf("result.Removed length = %d, want 1", len(result.Removed))
		}
		if result.Removed[0].ID != "tick-abc123" {
			t.Errorf("result.Removed[0].ID = %q, want %q", result.Removed[0].ID, "tick-abc123")
		}
	})

	t.Run("it cleans BlockedBy references and reports DepsUpdated", func(t *testing.T) {
		tasks := []task.Task{
			{ID: "tick-abc123", Title: "Blocker", Status: task.StatusOpen, Priority: 2, Created: now, Updated: now},
			{ID: "tick-def456", Title: "Blocked", Status: task.StatusOpen, Priority: 2, Created: now, Updated: now,
				BlockedBy: []string{"tick-abc123"}},
		}

		filtered, result, err := applyRemoval(tasks, []string{"tick-abc123"}, nil)
		if err != nil {
			t.Fatalf("applyRemoval returned error: %v", err)
		}
		if len(filtered) != 1 {
			t.Fatalf("filtered length = %d, want 1", len(filtered))
		}
		if len(filtered[0].BlockedBy) != 0 {
			t.Errorf("filtered[0].BlockedBy = %v, want empty", filtered[0].BlockedBy)
		}
		if len(result.DepsUpdated) != 1 || result.DepsUpdated[0] != "tick-def456" {
			t.Errorf("result.DepsUpdated = %v, want [tick-def456]", result.DepsUpdated)
		}
	})

	t.Run("it returns error for nonexistent ID", func(t *testing.T) {
		tasks := []task.Task{
			{ID: "tick-abc123", Title: "Exists", Status: task.StatusOpen, Priority: 2, Created: now, Updated: now},
		}

		_, _, err := applyRemoval(tasks, []string{"tick-nonexist"}, nil)
		if err == nil {
			t.Fatal("expected error for nonexistent ID")
		}
	})

	t.Run("it cascades to descendants", func(t *testing.T) {
		tasks := []task.Task{
			{ID: "tick-parent", Title: "Parent", Status: task.StatusOpen, Priority: 2, Created: now, Updated: now},
			{ID: "tick-child1", Title: "Child", Status: task.StatusOpen, Priority: 2, Created: now, Updated: now, Parent: "tick-parent"},
			{ID: "tick-surviv", Title: "Survivor", Status: task.StatusOpen, Priority: 2, Created: now, Updated: now},
		}

		filtered, result, err := applyRemoval(tasks, []string{"tick-parent"}, nil)
		if err != nil {
			t.Fatalf("applyRemoval returned error: %v", err)
		}
		if len(filtered) != 1 {
			t.Fatalf("filtered length = %d, want 1", len(filtered))
		}
		if filtered[0].ID != "tick-surviv" {
			t.Errorf("filtered[0].ID = %q, want %q", filtered[0].ID, "tick-surviv")
		}
		if len(result.Removed) != 2 {
			t.Errorf("result.Removed length = %d, want 2", len(result.Removed))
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
	r.afterChange = readJSONLBytes(r.t, r.tickDir)
	return copy(p, "y\n"), nil
}

// TestRunRemoveConfirmedSet verifies the write changes only what the prompt showed.
func TestRunRemoveConfirmedSet(t *testing.T) {
	now := time.Now().UTC().Truncate(time.Second)
	parent := task.Task{
		ID: "tick-abc123", Title: "Parent", Status: task.StatusOpen,
		Priority: 2, Created: now, Updated: now,
	}
	child := task.Task{
		ID: "tick-def456", Title: "Child", Status: task.StatusOpen,
		Priority: 2, Parent: "tick-abc123", Created: now, Updated: now,
	}
	lateChild := task.Task{
		ID: "tick-fed987", Title: "Added after the prompt", Status: task.StatusOpen,
		Priority: 2, Parent: "tick-abc123", Created: now, Updated: now,
	}
	lateDependent := task.Task{
		ID: "tick-aaa111", Title: "Blocked after the prompt", Status: task.StatusOpen,
		Priority: 2, BlockedBy: []string{"tick-abc123"}, Created: now, Updated: now,
	}
	otherBlocker := task.Task{
		ID: "tick-bbb222", Title: "Other blocker", Status: task.StatusOpen,
		Priority: 2, Created: now, Updated: now,
	}
	dependent := task.Task{
		ID: "tick-ccc333", Title: "Dependent", Status: task.StatusOpen,
		Priority: 2, BlockedBy: []string{"tick-abc123", "tick-bbb222"}, Created: now, Updated: now,
	}
	assertDependentCleaned := func(t *testing.T, tickDir string) {
		t.Helper()
		tasks := readPersistedTasks(t, tickDir)
		gotIDs := make([]string, len(tasks))
		for i := range tasks {
			gotIDs[i] = tasks[i].ID
		}
		if want := []string{otherBlocker.ID, dependent.ID}; !slices.Equal(gotIDs, want) {
			t.Fatalf("tasks after removal = %v, want %v", gotIDs, want)
		}
		if got, want := tasks[1].BlockedBy, []string{otherBlocker.ID}; !slices.Equal(got, want) {
			t.Errorf("%s blocked_by after removal = %v, want %v", dependent.ID, got, want)
		}
	}
	ids := []string{"tick-abc123"}
	wantErr := "the tasks to remove or update changed after confirmation"
	wantFix := "Run tick remove again."
	addTask := func(added task.Task) func(tasks []task.Task) ([]task.Task, error) {
		return func(tasks []task.Task) ([]task.Task, error) {
			return append(tasks, added), nil
		}
	}

	confirmedSet := func(t *testing.T, tickDir string) *removalScope {
		t.Helper()
		br, err := computeBlastRadius(readPersistedTasks(t, tickDir), ids)
		if err != nil {
			t.Fatalf("computeBlastRadius returned error: %v", err)
		}
		return &br.scope
	}
	runRemoveConfirmed := func(dir string, confirmed *removalScope) (string, error) {
		var buf bytes.Buffer
		err := RunRemove(RemoveInput{
			Input:     Input{Dir: dir, Format: FormatConfig{Format: FormatPretty}, Formatter: NewFormatter(FormatPretty), Stdout: &buf},
			IDs:       ids,
			Confirmed: confirmed,
		})
		return buf.String(), err
	}

	t.Run("it refuses and changes nothing when a child is added after confirmation", func(t *testing.T) {
		dir, tickDir := setupTickProjectWithTasks(t, []task.Task{parent, child})
		confirmed := confirmedSet(t, tickDir)
		mutateStore(t, tickDir, addTask(lateChild))
		before := readJSONLBytes(t, tickDir)

		_, err := runRemoveConfirmed(dir, confirmed)

		if !errors.Is(err, errRemovalChanged) {
			t.Fatalf("RunRemove error = %v, want %v", err, errRemovalChanged)
		}
		assertFix(t, err, wantErr, wantFix)
		if after := readJSONLBytes(t, tickDir); !bytes.Equal(after, before) {
			t.Errorf("tasks.jsonl changed after refusal:\ngot  %s\nwant %s", after, before)
		}
	})

	t.Run("it refuses and changes nothing when a descendant goes after confirmation", func(t *testing.T) {
		dir, tickDir := setupTickProjectWithTasks(t, []task.Task{parent, child})
		confirmed := confirmedSet(t, tickDir)
		mutateStore(t, tickDir, func(tasks []task.Task) ([]task.Task, error) {
			return slices.DeleteFunc(tasks, func(tk task.Task) bool { return tk.ID == child.ID }), nil
		})
		before := readJSONLBytes(t, tickDir)

		_, err := runRemoveConfirmed(dir, confirmed)

		if !errors.Is(err, errRemovalChanged) {
			t.Fatalf("RunRemove error = %v, want %v", err, errRemovalChanged)
		}
		if after := readJSONLBytes(t, tickDir); !bytes.Equal(after, before) {
			t.Errorf("tasks.jsonl changed after refusal:\ngot  %s\nwant %s", after, before)
		}
	})

	t.Run("it refuses and changes nothing when a dependent is added after confirmation", func(t *testing.T) {
		dir, tickDir := setupTickProjectWithTasks(t, []task.Task{parent, child})
		confirmed := confirmedSet(t, tickDir)
		mutateStore(t, tickDir, addTask(lateDependent))
		before := readJSONLBytes(t, tickDir)

		_, err := runRemoveConfirmed(dir, confirmed)

		if !errors.Is(err, errRemovalChanged) {
			t.Fatalf("RunRemove error = %v, want %v", err, errRemovalChanged)
		}
		if after := readJSONLBytes(t, tickDir); !bytes.Equal(after, before) {
			t.Errorf("tasks.jsonl changed after refusal:\ngot  %s\nwant %s", after, before)
		}
	})

	t.Run("it refuses and changes nothing when a dependency goes after confirmation", func(t *testing.T) {
		dir, tickDir := setupTickProjectWithTasks(t, []task.Task{parent, child, lateDependent})
		confirmed := confirmedSet(t, tickDir)
		mutateStore(t, tickDir, func(tasks []task.Task) ([]task.Task, error) {
			for i := range tasks {
				tasks[i].BlockedBy = nil
			}
			return tasks, nil
		})
		before := readJSONLBytes(t, tickDir)

		_, err := runRemoveConfirmed(dir, confirmed)

		if !errors.Is(err, errRemovalChanged) {
			t.Fatalf("RunRemove error = %v, want %v", err, errRemovalChanged)
		}
		if after := readJSONLBytes(t, tickDir); !bytes.Equal(after, before) {
			t.Errorf("tasks.jsonl changed after refusal:\ngot  %s\nwant %s", after, before)
		}
	})

	t.Run("it removes the confirmed set when it still matches", func(t *testing.T) {
		dir, tickDir := setupTickProjectWithTasks(t, []task.Task{parent, child})

		out, err := runRemoveConfirmed(dir, confirmedSet(t, tickDir))

		if err != nil {
			t.Fatalf("RunRemove returned error: %v", err)
		}
		if tasks := readPersistedTasks(t, tickDir); len(tasks) != 0 {
			t.Errorf("tasks after RunRemove = %v, want none", tasks)
		}
		if !strings.Contains(out, "Removed tick-abc123") {
			t.Errorf("RunRemove stdout = %q, want it to contain %q", out, "Removed tick-abc123")
		}
	})

	t.Run("it removes the confirmed set and updates the confirmed dependents when they still match", func(t *testing.T) {
		dir, tickDir := setupTickProjectWithTasks(t, []task.Task{parent, child, otherBlocker, dependent})

		_, err := runRemoveConfirmed(dir, confirmedSet(t, tickDir))

		if err != nil {
			t.Fatalf("RunRemove returned error: %v", err)
		}
		assertDependentCleaned(t, tickDir)
	})

	t.Run("it removes and updates dependents when the prompt is answered y and nothing changed", func(t *testing.T) {
		dir, tickDir := setupTickProjectWithTasks(t, []task.Task{parent, child, otherBlocker, dependent})

		_, stderr, exitCode := runRemoveWithStdin(t, dir, "y\n", "tick-abc123")

		if exitCode != 0 {
			t.Fatalf("tick remove exit code = %d, want 0; stderr = %q", exitCode, stderr)
		}
		if !strings.Contains(stderr, "Will update dependencies on:") {
			t.Errorf("tick remove stderr = %q, want the dependencies section", stderr)
		}
		assertDependentCleaned(t, tickDir)
	})

	t.Run("it removes what it finds with no confirmed set (--force)", func(t *testing.T) {
		dir, tickDir := setupTickProjectWithTasks(t, []task.Task{parent, child, lateChild})

		_, err := runRemoveConfirmed(dir, nil)

		if err != nil {
			t.Fatalf("RunRemove returned error: %v", err)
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

			_, stderr, exitCode := runRemoveWithReader(t, dir, stdin, "tick-abc123")

			if exitCode != 1 {
				t.Errorf("tick remove exit code = %d, want 1", exitCode)
			}
			if want := "Error: " + wantErr + "\n" + wantFix + "\n"; !strings.HasSuffix(stderr, want) {
				t.Errorf("tick remove stderr = %q, want it to end with %q", stderr, want)
			}
			if after := readJSONLBytes(t, tickDir); !bytes.Equal(after, stdin.afterChange) {
				t.Errorf("tasks.jsonl changed after refusal:\ngot  %s\nwant %s", after, stdin.afterChange)
			}
		})
	}
}

func TestCollectDescendants(t *testing.T) {
	// Helper to build a task with just ID and Parent set (other fields irrelevant for this function).
	mkTask := func(id, parent string) task.Task {
		return task.Task{ID: id, Parent: parent}
	}

	t.Run("target with no children returns only target", func(t *testing.T) {
		tasks := []task.Task{
			mkTask("tick-aaa111", ""),
			mkTask("tick-bbb222", ""),
		}
		targets := map[string]bool{"tick-aaa111": true}

		got := collectDescendants(targets, tasks)

		if len(got) != 1 {
			t.Fatalf("len(got) = %d, want 1", len(got))
		}
		if !got["tick-aaa111"] {
			t.Errorf("expected tick-aaa111 in result, got %v", got)
		}
	})

	t.Run("target with direct children collects them", func(t *testing.T) {
		tasks := []task.Task{
			mkTask("tick-parent", ""),
			mkTask("tick-child1", "tick-parent"),
			mkTask("tick-child2", "tick-parent"),
			mkTask("tick-other", ""),
		}
		targets := map[string]bool{"tick-parent": true}

		got := collectDescendants(targets, tasks)

		if len(got) != 3 {
			t.Fatalf("len(got) = %d, want 3", len(got))
		}
		for _, id := range []string{"tick-parent", "tick-child1", "tick-child2"} {
			if !got[id] {
				t.Errorf("expected %s in result, got %v", id, got)
			}
		}
		if got["tick-other"] {
			t.Errorf("tick-other should not be in result, got %v", got)
		}
	})

	t.Run("deep hierarchy collects all levels", func(t *testing.T) {
		// A -> B -> C -> D
		tasks := []task.Task{
			mkTask("tick-a", ""),
			mkTask("tick-b", "tick-a"),
			mkTask("tick-c", "tick-b"),
			mkTask("tick-d", "tick-c"),
			mkTask("tick-unrelated", ""),
		}
		targets := map[string]bool{"tick-a": true}

		got := collectDescendants(targets, tasks)

		if len(got) != 4 {
			t.Fatalf("len(got) = %d, want 4", len(got))
		}
		for _, id := range []string{"tick-a", "tick-b", "tick-c", "tick-d"} {
			if !got[id] {
				t.Errorf("expected %s in result, got %v", id, got)
			}
		}
		if got["tick-unrelated"] {
			t.Errorf("tick-unrelated should not be in result")
		}
	})

	t.Run("child removal does not cascade upward", func(t *testing.T) {
		tasks := []task.Task{
			mkTask("tick-parent", ""),
			mkTask("tick-child1", "tick-parent"),
			mkTask("tick-child2", "tick-parent"),
		}
		targets := map[string]bool{"tick-child1": true}

		got := collectDescendants(targets, tasks)

		if len(got) != 1 {
			t.Fatalf("len(got) = %d, want 1", len(got))
		}
		if !got["tick-child1"] {
			t.Errorf("expected tick-child1 in result, got %v", got)
		}
		if got["tick-parent"] {
			t.Errorf("tick-parent should not be in result (no upward cascade)")
		}
		if got["tick-child2"] {
			t.Errorf("tick-child2 should not be in result (sibling)")
		}
	})

	t.Run("target already includes descendant deduplicates", func(t *testing.T) {
		tasks := []task.Task{
			mkTask("tick-parent", ""),
			mkTask("tick-child", "tick-parent"),
		}
		// Both parent and child explicitly targeted.
		targets := map[string]bool{"tick-parent": true, "tick-child": true}

		got := collectDescendants(targets, tasks)

		if len(got) != 2 {
			t.Fatalf("len(got) = %d, want 2", len(got))
		}
		if !got["tick-parent"] {
			t.Errorf("expected tick-parent in result")
		}
		if !got["tick-child"] {
			t.Errorf("expected tick-child in result")
		}
	})

	t.Run("multiple targets with overlapping descendants", func(t *testing.T) {
		// Tree: A -> B -> D, A -> C
		// Also target B explicitly (overlaps with A's descendants)
		tasks := []task.Task{
			mkTask("tick-a", ""),
			mkTask("tick-b", "tick-a"),
			mkTask("tick-c", "tick-a"),
			mkTask("tick-d", "tick-b"),
			mkTask("tick-other", ""),
		}
		targets := map[string]bool{"tick-a": true, "tick-b": true}

		got := collectDescendants(targets, tasks)

		if len(got) != 4 {
			t.Fatalf("len(got) = %d, want 4", len(got))
		}
		for _, id := range []string{"tick-a", "tick-b", "tick-c", "tick-d"} {
			if !got[id] {
				t.Errorf("expected %s in result, got %v", id, got)
			}
		}
		if got["tick-other"] {
			t.Errorf("tick-other should not be in result")
		}
	})

	t.Run("empty target set returns empty result", func(t *testing.T) {
		tasks := []task.Task{
			mkTask("tick-aaa111", ""),
			mkTask("tick-bbb222", "tick-aaa111"),
		}
		targets := map[string]bool{}

		got := collectDescendants(targets, tasks)

		if len(got) != 0 {
			t.Fatalf("len(got) = %d, want 0", len(got))
		}
	})

	t.Run("case-insensitive ID matching", func(t *testing.T) {
		tasks := []task.Task{
			mkTask("tick-parent", ""),
			mkTask("tick-child", "TICK-PARENT"), // Parent stored with uppercase
		}
		targets := map[string]bool{"tick-parent": true}

		got := collectDescendants(targets, tasks)

		if len(got) != 2 {
			t.Fatalf("len(got) = %d, want 2", len(got))
		}
		if !got["tick-parent"] {
			t.Errorf("expected tick-parent in result")
		}
		if !got["tick-child"] {
			t.Errorf("expected tick-child in result, got %v", got)
		}
	})
}

// childrenOutOfIDOrder is a parent whose three children are stored in an order
// their IDs don't sort to, so a listing in either ID or map order shows up.
func childrenOutOfIDOrder() []task.Task {
	now := time.Date(2026, 3, 7, 12, 0, 0, 0, time.UTC)
	child := func(id, title string) task.Task {
		return task.Task{ID: id, Title: title, Status: task.StatusOpen, Priority: 2, Created: now, Updated: now, Parent: "tick-parent"}
	}
	return []task.Task{
		{ID: "tick-parent", Title: "Parent", Status: task.StatusOpen, Priority: 2, Created: now, Updated: now},
		child("tick-ccc333", "Third by ID"),
		child("tick-aaa111", "First by ID"),
		child("tick-bbb222", "Second by ID"),
	}
}

func TestRemoveListsDescendantsInStoreOrder(t *testing.T) {
	t.Run("it prompts with and reports the descendants in the store's order", func(t *testing.T) {
		dir, _ := setupTickProjectWithTasks(t, childrenOutOfIDOrder())

		stdout, stderr, exitCode := runRemoveWithStdin(t, dir, "y\n", "tick-parent")

		if exitCode != 0 {
			t.Fatalf("exit code = %d, want 0; stderr %q", exitCode, stderr)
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

		stdout, stderr, exitCode := runRemove(t, dir, "tick-parent", "--force", "--json")

		if exitCode != 0 {
			t.Fatalf("exit code = %d, want 0; stderr %q", exitCode, stderr)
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
	now := time.Date(2026, 3, 7, 12, 0, 0, 0, time.UTC)
	tasks := []task.Task{
		{ID: "tick-531e6e", Title: "Doomed", Status: task.StatusOpen, Priority: 2, Created: now, Updated: now},
		{ID: "tick-aaa111", Title: "Kept", Status: task.StatusOpen, Priority: 2, Created: now, Updated: now},
	}
	args := [][]string{
		{"tick-531e", "tick-531e6e"},
		{"TICK-531E6E", "tick-531e6e"},
		{"531e6e", "tick-531", "tick-531e6e"},
	}
	for _, given := range args {
		t.Run("it prompts for and removes "+strings.Join(given, " ")+" once", func(t *testing.T) {
			dir, _ := setupTickProjectWithTasks(t, tasks)

			_, stderr, exitCode := runRemoveWithStdin(t, dir, "y\n", given...)

			if exitCode != 0 {
				t.Fatalf("exit code = %d, want 0; stderr %q", exitCode, stderr)
			}
			if want := "Remove task tick-531e6e \"Doomed\"? [y/N] "; stderr != want {
				t.Errorf("stderr = %q, want %q", stderr, want)
			}
		})
		t.Run("it reports "+strings.Join(given, " ")+" once in JSON", func(t *testing.T) {
			dir, _ := setupTickProjectWithTasks(t, tasks)

			stdout, stderr, exitCode := runRemove(t, dir, append([]string{"--force", "--json"}, given...)...)

			if exitCode != 0 {
				t.Fatalf("exit code = %d, want 0; stderr %q", exitCode, stderr)
			}
			if got, want := removedIDs(t, stdout), []string{"tick-531e6e"}; !slices.Equal(got, want) {
				t.Errorf("removed = %v, want %v", got, want)
			}
		})
	}
}

func TestRemoveListsTargetsInTheOrderGiven(t *testing.T) {
	now := time.Date(2026, 3, 7, 12, 0, 0, 0, time.UTC)
	tasks := []task.Task{
		{ID: "tick-aaa111", Title: "A", Status: task.StatusOpen, Priority: 2, Created: now, Updated: now},
		{ID: "tick-bbb222", Title: "B", Status: task.StatusOpen, Priority: 2, Created: now, Updated: now},
		{ID: "tick-ccc333", Title: "C", Status: task.StatusOpen, Priority: 2, Created: now, Updated: now},
		{ID: "tick-ddd444", Title: "Child of A", Status: task.StatusOpen, Priority: 2, Created: now, Updated: now, Parent: "tick-aaa111"},
	}

	t.Run("it prompts with the targets as given, then the descendants", func(t *testing.T) {
		dir, _ := setupTickProjectWithTasks(t, tasks)

		_, stderr, _ := runRemoveWithStdin(t, dir, "n\n", "tick-ccc333", "tick-aaa111")

		want := "Remove 2 tasks?\n" +
			"  tick-ccc333 \"C\"\n" +
			"  tick-aaa111 \"A\"\n" +
			"Will also remove descendants:\n" +
			"  tick-ddd444 \"Child of A\"\n" +
			"Proceed? [y/N] Aborted.\n"
		if stderr != want {
			t.Errorf("stderr = %q, want %q", stderr, want)
		}
	})

	t.Run("it reports the targets as given, then the descendants, in JSON", func(t *testing.T) {
		dir, _ := setupTickProjectWithTasks(t, tasks)

		stdout, stderr, exitCode := runRemove(t, dir, "--force", "--json", "tick-ccc333", "tick-aaa111")

		if exitCode != 0 {
			t.Fatalf("exit code = %d, want 0; stderr %q", exitCode, stderr)
		}
		want := []string{"tick-ccc333", "tick-aaa111", "tick-ddd444"}
		if got := removedIDs(t, stdout); !slices.Equal(got, want) {
			t.Errorf("removed = %v, want %v", got, want)
		}
	})
}
