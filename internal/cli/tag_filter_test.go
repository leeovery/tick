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
			t.Fatalf("tick --pretty list --tag ui exit code = %d, want 0; stderr = %q", exitCode, stderr)
		}

		if !strings.Contains(stdout, "tick-ui1111") {
			t.Errorf("tick --pretty list --tag ui stdout = %q, want task tagged ui to appear with --tag ui", stdout)
		}
		if strings.Contains(stdout, "tick-api111") {
			t.Errorf("tick --pretty list --tag ui stdout = %q, want task tagged api to not appear with --tag ui", stdout)
		}
		if strings.Contains(stdout, "tick-notag1") {
			t.Errorf("tick --pretty list --tag ui stdout = %q, want untagged task to not appear with --tag ui", stdout)
		}
	})

	t.Run("it filters list by AND (comma-separated tags)", func(t *testing.T) {
		tasks := []task.Task{
			tasktest.New("tick-both11", tasktest.Titled("Both tags"), tasktest.Tagged("ui", "backend")),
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
			t.Fatalf("tick --pretty list --tag ui,backend exit code = %d, want 0; stderr = %q", exitCode, stderr)
		}

		if !strings.Contains(stdout, "tick-both11") {
			t.Errorf("tick --pretty list --tag ui,backend stdout = %q, want task with both tags to appear with --tag ui,backend", stdout)
		}
		if strings.Contains(stdout, "tick-uionly") {
			t.Errorf("tick --pretty list --tag ui,backend stdout = %q, want task with only ui to not appear with --tag ui,backend (AND)", stdout)
		}
		if strings.Contains(stdout, "tick-beonly") {
			t.Errorf("tick --pretty list --tag ui,backend stdout = %q, want task with only backend to not appear with --tag ui,backend (AND)", stdout)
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
			t.Fatalf("tick --pretty list --tag ui --tag api exit code = %d, want 0; stderr = %q", exitCode, stderr)
		}

		if !strings.Contains(stdout, "tick-ui1111") {
			t.Errorf("tick --pretty list --tag ui --tag api stdout = %q, want task tagged ui to appear with --tag ui --tag api (OR)", stdout)
		}
		if !strings.Contains(stdout, "tick-api111") {
			t.Errorf("tick --pretty list --tag ui --tag api stdout = %q, want task tagged api to appear with --tag ui --tag api (OR)", stdout)
		}
		if strings.Contains(stdout, "tick-other1") {
			t.Errorf("tick --pretty list --tag ui --tag api stdout = %q, want task tagged docs to not appear with --tag ui --tag api", stdout)
		}
	})

	t.Run("it filters list by AND/OR composition (--tag ui,backend --tag api)", func(t *testing.T) {
		tasks := []task.Task{
			tasktest.New("tick-both11", tasktest.Titled("Both ui+backend"), tasktest.Tagged("ui", "backend")),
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
			t.Fatalf("tick --pretty list --tag ui,backend --tag api exit code = %d, want 0; stderr = %q", exitCode, stderr)
		}

		if !strings.Contains(stdout, "tick-both11") {
			t.Errorf("tick --pretty list --tag ui,backend --tag api stdout = %q, want task with both ui+backend to appear (matches AND group)", stdout)
		}
		if strings.Contains(stdout, "tick-uionly") {
			t.Errorf("tick --pretty list --tag ui,backend --tag api stdout = %q, want task with only ui to not appear (does not satisfy AND group)", stdout)
		}
		if !strings.Contains(stdout, "tick-api111") {
			t.Errorf("tick --pretty list --tag ui,backend --tag api stdout = %q, want task with api to appear (matches OR group)", stdout)
		}
		if strings.Contains(stdout, "tick-docs11") {
			t.Errorf("tick --pretty list --tag ui,backend --tag api stdout = %q, want task with docs to not appear (matches neither group)", stdout)
		}
	})

	t.Run("it returns empty list when no tasks match tag filter", func(t *testing.T) {
		tasks := []task.Task{
			tasktest.New("tick-ui1111", tasktest.Titled("UI task"), tasktest.Tagged("ui")),
		}
		dir, _ := setupTickProjectWithTasks(t, tasks)

		stdout, stderr, exitCode := runTick(t, dir, "--pretty", "list", "--tag", "api")
		if exitCode != 0 {
			t.Fatalf("tick --pretty list --tag api exit code = %d, want 0; stderr = %q", exitCode, stderr)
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
			t.Fatalf(`tick list --tag "not valid" exit code = %d, want 2`, exitCode)
		}

		if want := "Error: tag \"not valid\" must be kebab-case (lowercase alphanumeric segments separated by single hyphens)\n"; stderr != want {
			t.Errorf(`tick list --tag "not valid" stderr = %q, want %q`, stderr, want)
		}
	})

	t.Run("it refuses a filter tag past the length limit without speaking of saving", func(t *testing.T) {
		dir, _ := setupTickProject(t)
		tag := strings.Repeat("a", 40)

		for _, command := range []string{"list", "ready", "blocked"} {
			_, stderr, exitCode := runTick(t, dir, command, "--tag", tag)
			if exitCode != 2 {
				t.Fatalf("tick %s exit code = %d, want 2", command, exitCode)
			}
			if want := "Error: tag \"" + tag + "\" is 40 characters, over the 30-character limit\n"; stderr != want {
				t.Errorf("tick %s --tag <40 characters> stderr = %q, want %q", command, stderr, want)
			}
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
			t.Fatalf("tick --pretty list --tag UI exit code = %d, want 0; stderr = %q", exitCode, stderr)
		}

		if !strings.Contains(stdout, "tick-ui1111") {
			t.Errorf("tick --pretty list --tag UI stdout = %q, want task tagged ui to appear with --tag UI (normalized)", stdout)
		}
		if strings.Contains(stdout, "tick-api111") {
			t.Errorf("tick --pretty list --tag UI stdout = %q, want task tagged api to not appear with --tag UI", stdout)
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
			t.Fatalf("tick --pretty ready --tag ui exit code = %d, want 0; stderr = %q", exitCode, stderr)
		}

		if !strings.Contains(stdout, "tick-ui1111") {
			t.Errorf("tick --pretty ready --tag ui stdout = %q, want ready task tagged ui to appear with --tag ui", stdout)
		}
		if strings.Contains(stdout, "tick-api111") {
			t.Errorf("tick --pretty ready --tag ui stdout = %q, want ready task tagged api to not appear with --tag ui", stdout)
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
			t.Fatalf("tick --pretty blocked --tag ui exit code = %d, want 0; stderr = %q", exitCode, stderr)
		}

		if !strings.Contains(stdout, "tick-ui1111") {
			t.Errorf("tick --pretty blocked --tag ui stdout = %q, want blocked task tagged ui to appear with --tag ui", stdout)
		}
		if strings.Contains(stdout, "tick-api111") {
			t.Errorf("tick --pretty blocked --tag ui stdout = %q, want blocked task tagged api to not appear with --tag ui", stdout)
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
			t.Fatalf("tick --pretty list --tag ui --status open exit code = %d, want 0; stderr = %q", exitCode, stderr)
		}

		if !strings.Contains(stdout, "tick-ui1111") {
			t.Errorf("tick --pretty list --tag ui --status open stdout = %q, want open ui task to appear with --tag ui --status open", stdout)
		}
		if strings.Contains(stdout, "tick-ui2222") {
			t.Errorf("tick --pretty list --tag ui --status open stdout = %q, want in_progress ui task to not appear with --status open", stdout)
		}
		if strings.Contains(stdout, "tick-api111") {
			t.Errorf("tick --pretty list --tag ui --status open stdout = %q, want api task to not appear with --tag ui", stdout)
		}
	})

	t.Run("it combines --tag with --priority filter", func(t *testing.T) {
		tasks := []task.Task{
			tasktest.New("tick-ui1111", tasktest.Titled("UI p1"), tasktest.Prioritised(1), tasktest.Tagged("ui")),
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
			t.Fatalf("tick --pretty list --tag ui --priority 1 exit code = %d, want 0; stderr = %q", exitCode, stderr)
		}

		if !strings.Contains(stdout, "tick-ui1111") {
			t.Errorf("tick --pretty list --tag ui --priority 1 stdout = %q, want ui priority 1 task to appear with --tag ui --priority 1", stdout)
		}
		if strings.Contains(stdout, "tick-ui2222") {
			t.Errorf("tick --pretty list --tag ui --priority 1 stdout = %q, want ui priority 2 task to not appear with --priority 1", stdout)
		}
		if strings.Contains(stdout, "tick-api111") {
			t.Errorf("tick --pretty list --tag ui --priority 1 stdout = %q, want api task to not appear with --tag ui", stdout)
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
			t.Fatalf("tick --pretty list --tag ui --parent tick-parent exit code = %d, want 0; stderr = %q", exitCode, stderr)
		}

		if !strings.Contains(stdout, "tick-ui1111") {
			t.Errorf("tick --pretty list --tag ui --parent tick-parent stdout = %q, want ui child to appear with --tag ui --parent tick-parent", stdout)
		}
		if strings.Contains(stdout, "tick-api111") {
			t.Errorf("tick --pretty list --tag ui --parent tick-parent stdout = %q, want api child to not appear with --tag ui", stdout)
		}
		if strings.Contains(stdout, "tick-ui2222") {
			t.Errorf("tick --pretty list --tag ui --parent tick-parent stdout = %q, want ui non-child to not appear with --parent tick-parent", stdout)
		}
	})

	t.Run("it combines --tag with --count flag", func(t *testing.T) {
		tasks := []task.Task{
			tasktest.New("tick-ui1111", tasktest.Titled("UI 1"), tasktest.Prioritised(1), tasktest.Tagged("ui")),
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
			t.Fatalf("tick --pretty list --tag ui --count 2 exit code = %d, want 0; stderr = %q", exitCode, stderr)
		}

		lines := strings.Split(strings.TrimRight(stdout, "\n"), "\n")
		// header + 2 data rows
		if len(lines) != 3 {
			t.Fatalf("len(lines) = %d, want 3 lines (header + 2 tasks): %q", len(lines), stdout)
		}
		if !strings.HasPrefix(lines[1], "tick-ui1111") {
			t.Errorf("row 1 = %q, want it to start with tick-ui1111", lines[1])
		}
		if !strings.HasPrefix(lines[2], "tick-ui2222") {
			t.Errorf("row 2 = %q, want it to start with tick-ui2222", lines[2])
		}
		if strings.Contains(stdout, "tick-api111") {
			t.Errorf("tick --pretty list --tag ui --count 2 stdout = %q, want api task to not appear with --tag ui", stdout)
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
			t.Fatalf("tick --pretty list exit code = %d, want 0; stderr = %q", exitCode, stderr)
		}

		if !strings.Contains(stdout, "tick-ui1111") {
			t.Errorf("tick --pretty list stdout = %q, want ui task to appear with no --tag filter", stdout)
		}
		if !strings.Contains(stdout, "tick-api111") {
			t.Errorf("tick --pretty list stdout = %q, want api task to appear with no --tag filter", stdout)
		}
		if !strings.Contains(stdout, "tick-notag1") {
			t.Errorf("tick --pretty list stdout = %q, want untagged task to appear with no --tag filter", stdout)
		}
	})
}
