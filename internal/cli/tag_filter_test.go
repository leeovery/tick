package cli

import (
	"strings"
	"testing"
	"time"

	"github.com/leeovery/tick/internal/task"
	"github.com/leeovery/tick/internal/task/tasktest"
)

func TestTagFilter(t *testing.T) {
	now := tasktest.Built

	t.Run("it filters list by single tag", func(t *testing.T) {
		tasks := []task.Task{
			tasktest.New("tick-ui1111", tasktest.Titled("UI task"), tasktest.Tagged("ui")),
			tasktest.New(
				"tick-api111",
				tasktest.Titled("API task"),
				tasktest.Tagged("api"),
				tasktest.CreatedAt(now.Add(time.Second)),
			),
			tasktest.New("tick-notag1", tasktest.Titled("No tag task"), tasktest.CreatedAt(now.Add(2*time.Second))),
		}
		dir, _ := setupTickProjectWithTasks(t, tasks)

		stdout, stderr, exitCode := runTick(t, dir, "--pretty", "list", "--tag", "ui")
		if exitCode != 0 {
			t.Fatalf("exit code = %d, want 0; stderr = %q", exitCode, stderr)
		}

		if !strings.Contains(stdout, "tick-ui1111") {
			t.Error("task tagged ui should appear with --tag ui")
		}
		if strings.Contains(stdout, "tick-api111") {
			t.Error("task tagged api should not appear with --tag ui")
		}
		if strings.Contains(stdout, "tick-notag1") {
			t.Error("untagged task should not appear with --tag ui")
		}
	})

	t.Run("it filters list by AND (comma-separated tags)", func(t *testing.T) {
		tasks := []task.Task{
			tasktest.New(
				"tick-both11",
				tasktest.Titled("Both tags"),
				tasktest.Tagged("ui", "backend"),
			),
			tasktest.New(
				"tick-uionly",
				tasktest.Titled("UI only"),
				tasktest.Tagged("ui"),
				tasktest.CreatedAt(now.Add(time.Second)),
			),
			tasktest.New(
				"tick-beonly",
				tasktest.Titled("Backend only"),
				tasktest.Tagged("backend"),
				tasktest.CreatedAt(now.Add(2*time.Second)),
			),
		}
		dir, _ := setupTickProjectWithTasks(t, tasks)

		stdout, stderr, exitCode := runTick(t, dir, "--pretty", "list", "--tag", "ui,backend")
		if exitCode != 0 {
			t.Fatalf("exit code = %d, want 0; stderr = %q", exitCode, stderr)
		}

		if !strings.Contains(stdout, "tick-both11") {
			t.Error("task with both tags should appear with --tag ui,backend")
		}
		if strings.Contains(stdout, "tick-uionly") {
			t.Error("task with only ui should not appear with --tag ui,backend (AND)")
		}
		if strings.Contains(stdout, "tick-beonly") {
			t.Error("task with only backend should not appear with --tag ui,backend (AND)")
		}
	})

	t.Run("it filters list by OR (multiple --tag flags)", func(t *testing.T) {
		tasks := []task.Task{
			tasktest.New("tick-ui1111", tasktest.Titled("UI task"), tasktest.Tagged("ui")),
			tasktest.New(
				"tick-api111",
				tasktest.Titled("API task"),
				tasktest.Tagged("api"),
				tasktest.CreatedAt(now.Add(time.Second)),
			),
			tasktest.New(
				"tick-other1",
				tasktest.Titled("Other task"),
				tasktest.Tagged("docs"),
				tasktest.CreatedAt(now.Add(2*time.Second)),
			),
		}
		dir, _ := setupTickProjectWithTasks(t, tasks)

		stdout, stderr, exitCode := runTick(t, dir, "--pretty", "list", "--tag", "ui", "--tag", "api")
		if exitCode != 0 {
			t.Fatalf("exit code = %d, want 0; stderr = %q", exitCode, stderr)
		}

		if !strings.Contains(stdout, "tick-ui1111") {
			t.Error("task tagged ui should appear with --tag ui --tag api (OR)")
		}
		if !strings.Contains(stdout, "tick-api111") {
			t.Error("task tagged api should appear with --tag ui --tag api (OR)")
		}
		if strings.Contains(stdout, "tick-other1") {
			t.Error("task tagged docs should not appear with --tag ui --tag api")
		}
	})

	t.Run("it filters list by AND/OR composition (--tag ui,backend --tag api)", func(t *testing.T) {
		tasks := []task.Task{
			tasktest.New(
				"tick-both11",
				tasktest.Titled("Both ui+backend"),
				tasktest.Tagged("ui", "backend"),
			),
			tasktest.New(
				"tick-uionly",
				tasktest.Titled("UI only"),
				tasktest.Tagged("ui"),
				tasktest.CreatedAt(now.Add(time.Second)),
			),
			tasktest.New(
				"tick-api111",
				tasktest.Titled("API task"),
				tasktest.Tagged("api"),
				tasktest.CreatedAt(now.Add(2*time.Second)),
			),
			tasktest.New(
				"tick-docs11",
				tasktest.Titled("Docs task"),
				tasktest.Tagged("docs"),
				tasktest.CreatedAt(now.Add(3*time.Second)),
			),
		}
		dir, _ := setupTickProjectWithTasks(t, tasks)

		stdout, stderr, exitCode := runTick(t, dir, "--pretty", "list", "--tag", "ui,backend", "--tag", "api")
		if exitCode != 0 {
			t.Fatalf("exit code = %d, want 0; stderr = %q", exitCode, stderr)
		}

		if !strings.Contains(stdout, "tick-both11") {
			t.Error("task with both ui+backend should appear (matches AND group)")
		}
		if strings.Contains(stdout, "tick-uionly") {
			t.Error("task with only ui should not appear (does not satisfy AND group)")
		}
		if !strings.Contains(stdout, "tick-api111") {
			t.Error("task with api should appear (matches OR group)")
		}
		if strings.Contains(stdout, "tick-docs11") {
			t.Error("task with docs should not appear (matches neither group)")
		}
	})

	t.Run("it returns empty list when no tasks match tag filter", func(t *testing.T) {
		tasks := []task.Task{
			tasktest.New("tick-ui1111", tasktest.Titled("UI task"), tasktest.Tagged("ui")),
		}
		dir, _ := setupTickProjectWithTasks(t, tasks)

		stdout, stderr, exitCode := runTick(t, dir, "--pretty", "list", "--tag", "api")
		if exitCode != 0 {
			t.Fatalf("exit code = %d, want 0; stderr = %q", exitCode, stderr)
		}

		expected := "No tasks found.\n"
		if stdout != expected {
			t.Errorf("stdout = %q, want %q", stdout, expected)
		}
	})

	t.Run("it rejects invalid kebab-case tag in filter", func(t *testing.T) {
		dir, _ := setupTickProject(t)

		_, stderr, exitCode := runTick(t, dir, "list", "--tag", "not valid")
		if exitCode != 2 {
			t.Fatalf("exit code = %d, want 2", exitCode)
		}

		if !strings.Contains(stderr, "kebab-case") {
			t.Errorf("stderr = %q, want to contain 'kebab-case'", stderr)
		}
	})

	t.Run("it normalizes tag filter input to lowercase", func(t *testing.T) {
		tasks := []task.Task{
			tasktest.New("tick-ui1111", tasktest.Titled("UI task"), tasktest.Tagged("ui")),
			tasktest.New(
				"tick-api111",
				tasktest.Titled("API task"),
				tasktest.Tagged("api"),
				tasktest.CreatedAt(now.Add(time.Second)),
			),
		}
		dir, _ := setupTickProjectWithTasks(t, tasks)

		stdout, stderr, exitCode := runTick(t, dir, "--pretty", "list", "--tag", "UI")
		if exitCode != 0 {
			t.Fatalf("exit code = %d, want 0; stderr = %q", exitCode, stderr)
		}

		if !strings.Contains(stdout, "tick-ui1111") {
			t.Error("task tagged ui should appear with --tag UI (normalized)")
		}
		if strings.Contains(stdout, "tick-api111") {
			t.Error("task tagged api should not appear with --tag UI")
		}
	})

	t.Run("it filters ready tasks by tag", func(t *testing.T) {
		tasks := []task.Task{
			tasktest.New("tick-ui1111", tasktest.Titled("UI ready"), tasktest.Tagged("ui")),
			tasktest.New(
				"tick-api111",
				tasktest.Titled("API ready"),
				tasktest.Tagged("api"),
				tasktest.CreatedAt(now.Add(time.Second)),
			),
		}
		dir, _ := setupTickProjectWithTasks(t, tasks)

		stdout, stderr, exitCode := runTick(t, dir, "--pretty", "ready", "--tag", "ui")
		if exitCode != 0 {
			t.Fatalf("exit code = %d, want 0; stderr = %q", exitCode, stderr)
		}

		if !strings.Contains(stdout, "tick-ui1111") {
			t.Error("ready task tagged ui should appear with --tag ui")
		}
		if strings.Contains(stdout, "tick-api111") {
			t.Error("ready task tagged api should not appear with --tag ui")
		}
	})

	t.Run("it filters blocked tasks by tag", func(t *testing.T) {
		tasks := []task.Task{
			tasktest.New("tick-blk000", tasktest.Titled("Blocker")),
			tasktest.New(
				"tick-ui1111",
				tasktest.Titled("UI blocked"),
				tasktest.BlockedBy("tick-blk000"),
				tasktest.Tagged("ui"),
				tasktest.CreatedAt(now.Add(time.Second)),
			),
			tasktest.New(
				"tick-api111",
				tasktest.Titled("API blocked"),
				tasktest.BlockedBy("tick-blk000"),
				tasktest.Tagged("api"),
				tasktest.CreatedAt(now.Add(2*time.Second)),
			),
		}
		dir, _ := setupTickProjectWithTasks(t, tasks)

		stdout, stderr, exitCode := runTick(t, dir, "--pretty", "blocked", "--tag", "ui")
		if exitCode != 0 {
			t.Fatalf("exit code = %d, want 0; stderr = %q", exitCode, stderr)
		}

		if !strings.Contains(stdout, "tick-ui1111") {
			t.Error("blocked task tagged ui should appear with --tag ui")
		}
		if strings.Contains(stdout, "tick-api111") {
			t.Error("blocked task tagged api should not appear with --tag ui")
		}
	})

	t.Run("it combines --tag with --status filter", func(t *testing.T) {
		tasks := []task.Task{
			tasktest.New("tick-ui1111", tasktest.Titled("UI open"), tasktest.Tagged("ui")),
			tasktest.New(
				"tick-ui2222",
				tasktest.Titled("UI in progress"),
				tasktest.InProgress(),
				tasktest.Tagged("ui"),
				tasktest.CreatedAt(now.Add(time.Second)),
			),
			tasktest.New(
				"tick-api111",
				tasktest.Titled("API open"),
				tasktest.Tagged("api"),
				tasktest.CreatedAt(now.Add(2*time.Second)),
			),
		}
		dir, _ := setupTickProjectWithTasks(t, tasks)

		stdout, stderr, exitCode := runTick(t, dir, "--pretty", "list", "--tag", "ui", "--status", "open")
		if exitCode != 0 {
			t.Fatalf("exit code = %d, want 0; stderr = %q", exitCode, stderr)
		}

		if !strings.Contains(stdout, "tick-ui1111") {
			t.Error("open ui task should appear with --tag ui --status open")
		}
		if strings.Contains(stdout, "tick-ui2222") {
			t.Error("in_progress ui task should not appear with --status open")
		}
		if strings.Contains(stdout, "tick-api111") {
			t.Error("api task should not appear with --tag ui")
		}
	})

	t.Run("it combines --tag with --priority filter", func(t *testing.T) {
		tasks := []task.Task{
			tasktest.New(
				"tick-ui1111",
				tasktest.Titled("UI p1"),
				tasktest.Prioritised(1),
				tasktest.Tagged("ui"),
			),
			tasktest.New(
				"tick-ui2222",
				tasktest.Titled("UI p2"),
				tasktest.Tagged("ui"),
				tasktest.CreatedAt(now.Add(time.Second)),
			),
			tasktest.New(
				"tick-api111",
				tasktest.Titled("API p1"),
				tasktest.Prioritised(1),
				tasktest.Tagged("api"),
				tasktest.CreatedAt(now.Add(2*time.Second)),
			),
		}
		dir, _ := setupTickProjectWithTasks(t, tasks)

		stdout, stderr, exitCode := runTick(t, dir, "--pretty", "list", "--tag", "ui", "--priority", "1")
		if exitCode != 0 {
			t.Fatalf("exit code = %d, want 0; stderr = %q", exitCode, stderr)
		}

		if !strings.Contains(stdout, "tick-ui1111") {
			t.Error("ui priority 1 task should appear with --tag ui --priority 1")
		}
		if strings.Contains(stdout, "tick-ui2222") {
			t.Error("ui priority 2 task should not appear with --priority 1")
		}
		if strings.Contains(stdout, "tick-api111") {
			t.Error("api task should not appear with --tag ui")
		}
	})

	t.Run("it combines --tag with --parent filter", func(t *testing.T) {
		tasks := []task.Task{
			tasktest.New("tick-parent", tasktest.Titled("Parent task")),
			tasktest.New(
				"tick-ui1111",
				tasktest.Titled("UI child"),
				tasktest.ChildOf("tick-parent"),
				tasktest.Tagged("ui"),
				tasktest.CreatedAt(now.Add(time.Second)),
			),
			tasktest.New(
				"tick-api111",
				tasktest.Titled("API child"),
				tasktest.ChildOf("tick-parent"),
				tasktest.Tagged("api"),
				tasktest.CreatedAt(now.Add(2*time.Second)),
			),
			tasktest.New(
				"tick-ui2222",
				tasktest.Titled("UI non-child"),
				tasktest.Tagged("ui"),
				tasktest.CreatedAt(now.Add(3*time.Second)),
			),
		}
		dir, _ := setupTickProjectWithTasks(t, tasks)

		stdout, stderr, exitCode := runTick(t, dir, "--pretty", "list", "--tag", "ui", "--parent", "tick-parent")
		if exitCode != 0 {
			t.Fatalf("exit code = %d, want 0; stderr = %q", exitCode, stderr)
		}

		if !strings.Contains(stdout, "tick-ui1111") {
			t.Error("ui child should appear with --tag ui --parent tick-parent")
		}
		if strings.Contains(stdout, "tick-api111") {
			t.Error("api child should not appear with --tag ui")
		}
		if strings.Contains(stdout, "tick-ui2222") {
			t.Error("ui non-child should not appear with --parent tick-parent")
		}
	})

	t.Run("it combines --tag with --count flag", func(t *testing.T) {
		tasks := []task.Task{
			tasktest.New(
				"tick-ui1111",
				tasktest.Titled("UI 1"),
				tasktest.Prioritised(1),
				tasktest.Tagged("ui"),
			),
			tasktest.New(
				"tick-ui2222",
				tasktest.Titled("UI 2"),
				tasktest.Tagged("ui"),
				tasktest.CreatedAt(now.Add(time.Second)),
			),
			tasktest.New(
				"tick-ui3333",
				tasktest.Titled("UI 3"),
				tasktest.Prioritised(3),
				tasktest.Tagged("ui"),
				tasktest.CreatedAt(now.Add(2*time.Second)),
			),
			tasktest.New(
				"tick-api111",
				tasktest.Titled("API task"),
				tasktest.Prioritised(1),
				tasktest.Tagged("api"),
				tasktest.CreatedAt(now.Add(3*time.Second)),
			),
		}
		dir, _ := setupTickProjectWithTasks(t, tasks)

		stdout, stderr, exitCode := runTick(t, dir, "--pretty", "list", "--tag", "ui", "--count", "2")
		if exitCode != 0 {
			t.Fatalf("exit code = %d, want 0; stderr = %q", exitCode, stderr)
		}

		lines := strings.Split(strings.TrimRight(stdout, "\n"), "\n")
		// header + 2 data rows
		if len(lines) != 3 {
			t.Fatalf("expected 3 lines (header + 2 tasks), got %d: %q", len(lines), stdout)
		}
		if !strings.HasPrefix(lines[1], "tick-ui1111") {
			t.Errorf("row 1 should start with tick-ui1111, got %q", lines[1])
		}
		if !strings.HasPrefix(lines[2], "tick-ui2222") {
			t.Errorf("row 2 should start with tick-ui2222, got %q", lines[2])
		}
		if strings.Contains(stdout, "tick-api111") {
			t.Error("api task should not appear with --tag ui")
		}
	})

	t.Run("it returns all tasks when --tag not specified", func(t *testing.T) {
		tasks := []task.Task{
			tasktest.New("tick-ui1111", tasktest.Titled("UI task"), tasktest.Tagged("ui")),
			tasktest.New(
				"tick-api111",
				tasktest.Titled("API task"),
				tasktest.Tagged("api"),
				tasktest.CreatedAt(now.Add(time.Second)),
			),
			tasktest.New("tick-notag1", tasktest.Titled("No tag task"), tasktest.CreatedAt(now.Add(2*time.Second))),
		}
		dir, _ := setupTickProjectWithTasks(t, tasks)

		stdout, stderr, exitCode := runTick(t, dir, "--pretty", "list")
		if exitCode != 0 {
			t.Fatalf("exit code = %d, want 0; stderr = %q", exitCode, stderr)
		}

		if !strings.Contains(stdout, "tick-ui1111") {
			t.Error("ui task should appear with no --tag filter")
		}
		if !strings.Contains(stdout, "tick-api111") {
			t.Error("api task should appear with no --tag filter")
		}
		if !strings.Contains(stdout, "tick-notag1") {
			t.Error("untagged task should appear with no --tag filter")
		}
	})
}
