package cli

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/leeovery/tick/internal/task"
	"github.com/leeovery/tick/internal/task/tasktest"
)

func TestList(t *testing.T) {
	t.Run("it lists all tasks with aligned columns", func(t *testing.T) {
		now := tasktest.Built
		tasks := []task.Task{
			tasktest.New("tick-aaa111", tasktest.Titled("Setup Sanctum"), tasktest.Done(), tasktest.Prioritised(1)),
			tasktest.New(
				"tick-bbb222",
				tasktest.Titled("Login endpoint"),
				tasktest.InProgress(),
				tasktest.Prioritised(1),
				tasktest.CreatedAt(now.Add(time.Second)),
			),
		}
		dir, _ := setupTickProjectWithTasks(t, tasks)

		stdout, stderr, exitCode := runTick(t, dir, "--pretty", "list")
		if exitCode != 0 {
			t.Fatalf("tick --pretty list exit code = %d, want 0; stderr = %q", exitCode, stderr)
		}

		lines := strings.Split(strings.TrimRight(stdout, "\n"), "\n")
		if len(lines) != 3 {
			t.Fatalf("len(lines) = %d, want 3 lines (header + 2 tasks): %q", len(lines), stdout)
		}

		// Check header (dynamic column widths based on data: ID=14, STATUS=13, PRI=5)
		header := lines[0]
		if header != "ID            STATUS       PRI  TYPE  TITLE" {
			t.Errorf("header = %q, want %q", header, "ID            STATUS       PRI  TYPE  TITLE")
		}

		// Check first data row
		if lines[1] != "tick-aaa111   done         1    -     Setup Sanctum" {
			t.Errorf("row 1 = %q, want %q", lines[1], "tick-aaa111   done         1    -     Setup Sanctum")
		}

		// Check second data row
		if lines[2] != "tick-bbb222   in_progress  1    -     Login endpoint" {
			t.Errorf("row 2 = %q, want %q", lines[2], "tick-bbb222   in_progress  1    -     Login endpoint")
		}
	})

	t.Run("it lists tasks ordered by priority then created date", func(t *testing.T) {
		now := tasktest.Built
		tasks := []task.Task{
			tasktest.New("tick-low111", tasktest.Titled("Low priority old"), tasktest.Prioritised(3)),
			tasktest.New(
				"tick-hi2222",
				tasktest.Titled("High priority"),
				tasktest.Prioritised(1),
				tasktest.CreatedAt(now.Add(time.Second)),
			),
			tasktest.New(
				"tick-low222",
				tasktest.Titled("Low priority new"),
				tasktest.Prioritised(3),
				tasktest.CreatedAt(now.Add(2*time.Second)),
			),
			tasktest.New("tick-hi1111", tasktest.Titled("High priority first"), tasktest.Prioritised(1)),
		}
		dir, _ := setupTickProjectWithTasks(t, tasks)

		stdout, _, exitCode := runTick(t, dir, "--pretty", "list")
		if exitCode != 0 {
			t.Fatalf("tick --pretty list exit code = %d, want 0", exitCode)
		}

		lines := strings.Split(strings.TrimRight(stdout, "\n"), "\n")
		if len(lines) != 5 {
			t.Fatalf("len(lines) = %d, want 5 lines (header + 4 tasks): %q", len(lines), stdout)
		}

		// Priority 1 tasks first, ordered by created ASC
		if !strings.HasPrefix(lines[1], "tick-hi1111") {
			t.Errorf("row 1 = %q, want it to start with tick-hi1111", lines[1])
		}
		if !strings.HasPrefix(lines[2], "tick-hi2222") {
			t.Errorf("row 2 = %q, want it to start with tick-hi2222", lines[2])
		}
		// Priority 3 tasks next, ordered by created ASC
		if !strings.HasPrefix(lines[3], "tick-low111") {
			t.Errorf("row 3 = %q, want it to start with tick-low111", lines[3])
		}
		if !strings.HasPrefix(lines[4], "tick-low222") {
			t.Errorf("row 4 = %q, want it to start with tick-low222", lines[4])
		}
	})

	t.Run("it prints 'No tasks found.' when no tasks exist", func(t *testing.T) {
		dir, _ := setupTickProject(t)

		stdout, _, exitCode := runTick(t, dir, "--pretty", "list")
		if exitCode != 0 {
			t.Fatalf("tick --pretty list exit code = %d, want 0", exitCode)
		}

		expected := "No tasks found.\n"
		if stdout != expected {
			t.Errorf("stdout = %q, want %q", stdout, expected)
		}
	})

	t.Run("it prints only task IDs with --quiet flag on list", func(t *testing.T) {
		now := tasktest.Built
		tasks := []task.Task{
			tasktest.New("tick-aaa111", tasktest.Titled("First"), tasktest.Prioritised(1)),
			tasktest.New("tick-bbb222", tasktest.Titled("Second"), tasktest.CreatedAt(now.Add(time.Second))),
		}
		dir, _ := setupTickProjectWithTasks(t, tasks)

		stdout, _, exitCode := runTick(t, dir, "list", "--quiet")
		if exitCode != 0 {
			t.Fatalf("tick list --quiet exit code = %d, want 0", exitCode)
		}

		// IDs should be ordered by priority ASC then created ASC
		expected := "tick-aaa111\ntick-bbb222\n"
		if stdout != expected {
			t.Errorf("stdout = %q, want %q", stdout, expected)
		}
	})

	t.Run("it executes through storage engine read flow (shared lock, freshness check)", func(t *testing.T) {
		tasks := []task.Task{
			tasktest.New("tick-aaa111", tasktest.Titled("Task one")),
		}
		dir, _ := setupTickProjectWithTasks(t, tasks)

		// Run list twice — second call should still work (cache built on first, fresh on second)
		stdout1, _, exitCode1 := runTick(t, dir, "--pretty", "list")
		if exitCode1 != 0 {
			t.Fatalf("first list: exit code = %d, want 0", exitCode1)
		}
		stdout2, _, exitCode2 := runTick(t, dir, "--pretty", "list")
		if exitCode2 != 0 {
			t.Fatalf("second list: exit code = %d, want 0", exitCode2)
		}
		if stdout1 != stdout2 {
			t.Errorf("outputs differ: first = %q, second = %q", stdout1, stdout2)
		}
	})

	t.Run("it does not show refs in list output", func(t *testing.T) {
		tasks := []task.Task{
			tasktest.New("tick-aaa111", tasktest.Titled("Task with refs"), tasktest.Referencing("gh-123", "JIRA-456")),
		}
		dir, _ := setupTickProjectWithTasks(t, tasks)

		stdout, stderr, exitCode := runTick(t, dir, "--pretty", "list")
		if exitCode != 0 {
			t.Fatalf("tick --pretty list exit code = %d, want 0; stderr = %q", exitCode, stderr)
		}
		for _, absent := range []string{"gh-123", "JIRA-456", "Refs"} {
			if strings.Contains(stdout, absent) {
				t.Errorf("list output =\n%s\nwant it to not contain %q", absent, stdout)
			}
		}
	})
}

func TestShow(t *testing.T) {
	t.Run("it shows full task details by ID", func(t *testing.T) {
		now := time.Date(2026, 1, 19, 10, 0, 0, 0, time.UTC)
		updated := time.Date(2026, 1, 19, 14, 30, 0, 0, time.UTC)
		tasks := []task.Task{
			tasktest.New(
				"tick-c3d4c3",
				tasktest.Titled("Login endpoint"),
				tasktest.InProgress(),
				tasktest.Prioritised(1),
				tasktest.CreatedAt(now),
				tasktest.UpdatedAt(updated),
			),
		}
		dir, _ := setupTickProjectWithTasks(t, tasks)

		stdout, _, exitCode := runTick(t, dir, "--pretty", "show", "tick-c3d4c3")
		if exitCode != 0 {
			t.Fatalf("tick --pretty show tick-c3d4c3 exit code = %d, want 0", exitCode)
		}

		expected := "ID:       tick-c3d4c3\n" +
			"Title:    Login endpoint\n" +
			"Status:   in_progress\n" +
			"Priority: 1\n" +
			"Type:     -\n" +
			"Created:  2026-01-19T10:00:00Z\n" +
			"Updated:  2026-01-19T14:30:00Z\n"

		if stdout != expected {
			t.Errorf("stdout = %q, want %q", stdout, expected)
		}
	})

	t.Run("it shows blocked_by section with ID, title, and status of each blocker", func(t *testing.T) {
		tasks := []task.Task{
			tasktest.New("tick-aaa111", tasktest.Titled("Setup Sanctum"), tasktest.Done(), tasktest.Prioritised(1)),
			tasktest.New(
				"tick-bbb222",
				tasktest.Titled("Login endpoint"),
				tasktest.Prioritised(1),
				tasktest.BlockedBy("tick-aaa111"),
			),
		}
		dir, _ := setupTickProjectWithTasks(t, tasks)

		stdout, _, exitCode := runTick(t, dir, "--pretty", "show", "tick-bbb222")
		if exitCode != 0 {
			t.Fatalf("tick --pretty show tick-bbb222 exit code = %d, want 0", exitCode)
		}

		if !strings.Contains(stdout, "\nBlocked by:\n") {
			t.Errorf("tick --pretty show tick-bbb222 stdout = %q, want it to contain 'Blocked by:' section", stdout)
		}
		if !strings.Contains(stdout, "  tick-aaa111  Setup Sanctum (done)\n") {
			t.Errorf("tick --pretty show tick-bbb222 stdout = %q, want it to contain blocker details", stdout)
		}
	})

	t.Run("it shows children section with ID, title, and status of each child", func(t *testing.T) {
		tasks := []task.Task{
			tasktest.New("tick-parent", tasktest.Titled("Auth System"), tasktest.Prioritised(1)),
			tasktest.New("tick-child1", tasktest.Titled("Sub-task one"), tasktest.ChildOf("tick-parent")),
		}
		dir, _ := setupTickProjectWithTasks(t, tasks)

		stdout, _, exitCode := runTick(t, dir, "--pretty", "show", "tick-parent")
		if exitCode != 0 {
			t.Fatalf("tick --pretty show tick-parent exit code = %d, want 0", exitCode)
		}

		if !strings.Contains(stdout, "\nChildren:\n") {
			t.Errorf("tick --pretty show tick-parent stdout = %q, want it to contain 'Children:' section", stdout)
		}
		if !strings.Contains(stdout, "  tick-child1  Sub-task one (open)\n") {
			t.Errorf("tick --pretty show tick-parent stdout = %q, want it to contain child details", stdout)
		}
	})

	t.Run("it shows description section when description is present", func(t *testing.T) {
		tasks := []task.Task{
			tasktest.New(
				"tick-aaa111",
				tasktest.Titled("Login endpoint"),
				tasktest.Prioritised(1),
				tasktest.Described("Implement the login endpoint..."),
			),
		}
		dir, _ := setupTickProjectWithTasks(t, tasks)

		stdout, _, exitCode := runTick(t, dir, "--pretty", "show", "tick-aaa111")
		if exitCode != 0 {
			t.Fatalf("tick --pretty show tick-aaa111 exit code = %d, want 0", exitCode)
		}

		if !strings.Contains(stdout, "\nDescription:\n") {
			t.Errorf("tick --pretty show tick-aaa111 stdout = %q, want it to contain 'Description:' section", stdout)
		}
		if !strings.Contains(stdout, "  Implement the login endpoint...\n") {
			t.Errorf("tick --pretty show tick-aaa111 stdout = %q, want it to contain description text", stdout)
		}
	})

	t.Run("it omits blocked_by section when task has no dependencies", func(t *testing.T) {
		tasks := []task.Task{
			tasktest.New("tick-aaa111", tasktest.Titled("No deps"), tasktest.Prioritised(1)),
		}
		dir, _ := setupTickProjectWithTasks(t, tasks)

		stdout, _, exitCode := runTick(t, dir, "--pretty", "show", "tick-aaa111")
		if exitCode != 0 {
			t.Fatalf("tick --pretty show tick-aaa111 exit code = %d, want 0", exitCode)
		}

		if strings.Contains(stdout, "Blocked by:") {
			t.Errorf("tick --pretty show tick-aaa111 stdout = %q, want it to not contain 'Blocked by:' section", stdout)
		}
	})

	t.Run("it omits children section when task has no children", func(t *testing.T) {
		tasks := []task.Task{
			tasktest.New("tick-aaa111", tasktest.Titled("No children"), tasktest.Prioritised(1)),
		}
		dir, _ := setupTickProjectWithTasks(t, tasks)

		stdout, _, exitCode := runTick(t, dir, "--pretty", "show", "tick-aaa111")
		if exitCode != 0 {
			t.Fatalf("tick --pretty show tick-aaa111 exit code = %d, want 0", exitCode)
		}

		if strings.Contains(stdout, "Children:") {
			t.Errorf("tick --pretty show tick-aaa111 stdout = %q, want it to not contain 'Children:' section", stdout)
		}
	})

	t.Run("it omits description section when description is empty", func(t *testing.T) {
		tasks := []task.Task{
			tasktest.New("tick-aaa111", tasktest.Titled("No desc"), tasktest.Prioritised(1)),
		}
		dir, _ := setupTickProjectWithTasks(t, tasks)

		stdout, _, exitCode := runTick(t, dir, "--pretty", "show", "tick-aaa111")
		if exitCode != 0 {
			t.Fatalf("tick --pretty show tick-aaa111 exit code = %d, want 0", exitCode)
		}

		if strings.Contains(stdout, "Description:") {
			t.Errorf("tick --pretty show tick-aaa111 stdout = %q, want it to not contain 'Description:' section", stdout)
		}
	})

	t.Run("it shows parent field with ID and title when parent is set", func(t *testing.T) {
		tasks := []task.Task{
			tasktest.New("tick-parent", tasktest.Titled("Auth System"), tasktest.Prioritised(1)),
			tasktest.New(
				"tick-child1",
				tasktest.Titled("Login endpoint"),
				tasktest.Prioritised(1),
				tasktest.ChildOf("tick-parent"),
			),
		}
		dir, _ := setupTickProjectWithTasks(t, tasks)

		stdout, _, exitCode := runTick(t, dir, "--pretty", "show", "tick-child1")
		if exitCode != 0 {
			t.Fatalf("tick --pretty show tick-child1 exit code = %d, want 0", exitCode)
		}

		if !strings.Contains(stdout, "Parent:   tick-parent (Auth System)\n") {
			t.Errorf("tick --pretty show tick-child1 stdout = %q, want it to contain parent field with ID and title", stdout)
		}
	})

	t.Run("it omits parent field when parent is null", func(t *testing.T) {
		tasks := []task.Task{
			tasktest.New("tick-aaa111", tasktest.Titled("No parent"), tasktest.Prioritised(1)),
		}
		dir, _ := setupTickProjectWithTasks(t, tasks)

		stdout, _, exitCode := runTick(t, dir, "--pretty", "show", "tick-aaa111")
		if exitCode != 0 {
			t.Fatalf("tick --pretty show tick-aaa111 exit code = %d, want 0", exitCode)
		}

		if strings.Contains(stdout, "Parent:") {
			t.Errorf("tick --pretty show tick-aaa111 stdout = %q, want it to not contain 'Parent:' field", stdout)
		}
	})

	t.Run("it shows closed timestamp when task is done or cancelled", func(t *testing.T) {
		created := time.Date(2026, 1, 19, 10, 0, 0, 0, time.UTC)
		closedTime := time.Date(2026, 1, 19, 16, 0, 0, 0, time.UTC)
		updated := time.Date(2026, 1, 19, 16, 30, 0, 0, time.UTC)
		tasks := []task.Task{
			tasktest.New(
				"tick-done11",
				tasktest.Titled("Done task"),
				tasktest.Done(),
				tasktest.Prioritised(1),
				tasktest.CreatedAt(created),
				tasktest.UpdatedAt(updated),
				tasktest.ClosedAt(closedTime),
			),
		}
		dir, _ := setupTickProjectWithTasks(t, tasks)

		stdout, _, exitCode := runTick(t, dir, "--pretty", "show", "tick-done11")
		if exitCode != 0 {
			t.Fatalf("tick --pretty show tick-done11 exit code = %d, want 0", exitCode)
		}

		if !strings.Contains(stdout, "Closed:   2026-01-19T16:00:00Z\n") {
			t.Errorf("tick --pretty show tick-done11 stdout = %q, want it to contain closed timestamp", stdout)
		}
	})

	t.Run("it omits closed field when task is open or in_progress", func(t *testing.T) {
		tasks := []task.Task{
			tasktest.New("tick-open11", tasktest.Titled("Open task"), tasktest.Prioritised(1)),
		}
		dir, _ := setupTickProjectWithTasks(t, tasks)

		stdout, _, exitCode := runTick(t, dir, "--pretty", "show", "tick-open11")
		if exitCode != 0 {
			t.Fatalf("tick --pretty show tick-open11 exit code = %d, want 0", exitCode)
		}

		if strings.Contains(stdout, "Closed:") {
			t.Errorf("tick --pretty show tick-open11 stdout = %q, want it to not contain 'Closed:' field", stdout)
		}
	})

	t.Run("it errors when task ID not found", func(t *testing.T) {
		dir, _ := setupTickProject(t)

		_, stderr, exitCode := runTick(t, dir, "show", "tick-xyz123")
		if exitCode != 1 {
			t.Errorf("tick show tick-xyz123 exit code = %d, want 1", exitCode)
		}
		if want := "Error: task \"tick-xyz123\" not found\n"; stderr != want {
			t.Errorf("tick show tick-xyz123 stderr = %q, want %q", stderr, want)
		}
	})

	t.Run("it errors when no ID argument provided to show", func(t *testing.T) {
		dir, _ := setupTickProject(t)

		_, stderr, exitCode := runTick(t, dir, "show")
		if exitCode != 2 {
			t.Errorf("tick show exit code = %d, want 2", exitCode)
		}
		if want := "Error: task ID is required\nUsage: tick show <id>\n"; stderr != want {
			t.Errorf("tick show stderr = %q, want %q", stderr, want)
		}
	})

	t.Run("it normalizes input ID to lowercase for show lookup", func(t *testing.T) {
		tasks := []task.Task{
			tasktest.New("tick-aaa111", tasktest.Titled("Found it"), tasktest.Prioritised(1)),
		}
		dir, _ := setupTickProjectWithTasks(t, tasks)

		stdout, _, exitCode := runTick(t, dir, "--pretty", "show", "TICK-AAA111")
		if exitCode != 0 {
			t.Fatalf("tick --pretty show TICK-AAA111 exit code = %d, want 0", exitCode)
		}

		if !strings.Contains(stdout, "ID:       tick-aaa111") {
			t.Errorf("tick --pretty show TICK-AAA111 stdout = %q, want it to contain the task ID", stdout)
		}
	})

	t.Run("it outputs only task ID with --quiet flag on show", func(t *testing.T) {
		tasks := []task.Task{
			tasktest.New("tick-aaa111", tasktest.Titled("Quiet show"), tasktest.Prioritised(1)),
		}
		dir, _ := setupTickProjectWithTasks(t, tasks)

		stdout, _, exitCode := runTick(t, dir, "show", "--quiet", "tick-aaa111")
		if exitCode != 0 {
			t.Fatalf("tick show --quiet tick-aaa111 exit code = %d, want 0", exitCode)
		}

		expected := "tick-aaa111\n"
		if stdout != expected {
			t.Errorf("stdout = %q, want %q", stdout, expected)
		}
	})

	t.Run("it executes through storage engine read flow (shared lock, freshness check)", func(t *testing.T) {
		tasks := []task.Task{
			tasktest.New("tick-aaa111", tasktest.Titled("Storage flow"), tasktest.Prioritised(1)),
		}
		dir, _ := setupTickProjectWithTasks(t, tasks)

		// Run show twice — second call should still work (cache built on first, fresh on second)
		stdout1, _, exitCode1 := runTick(t, dir, "--pretty", "show", "tick-aaa111")
		if exitCode1 != 0 {
			t.Fatalf("first show: exit code = %d, want 0", exitCode1)
		}
		stdout2, _, exitCode2 := runTick(t, dir, "--pretty", "show", "tick-aaa111")
		if exitCode2 != 0 {
			t.Fatalf("second show: exit code = %d, want 0", exitCode2)
		}
		if stdout1 != stdout2 {
			t.Errorf("outputs differ: first = %q, second = %q", stdout1, stdout2)
		}
	})

	t.Run("it displays tags in show output", func(t *testing.T) {
		tasks := []task.Task{
			tasktest.New("tick-aaa111", tasktest.Titled("Tagged task"), tasktest.Tagged("backend", "ui")),
		}
		dir, _ := setupTickProjectWithTasks(t, tasks)

		stdout, _, exitCode := runTick(t, dir, "--pretty", "show", "tick-aaa111")
		if exitCode != 0 {
			t.Fatalf("tick --pretty show tick-aaa111 exit code = %d, want 0", exitCode)
		}

		if !strings.Contains(stdout, "Tags:     backend, ui") {
			t.Errorf("tick --pretty show tick-aaa111 stdout =\n%s\nwant it to contain tags line", stdout)
		}
	})

	t.Run("it omits tags section in show output when task has no tags", func(t *testing.T) {
		tasks := []task.Task{
			tasktest.New("tick-aaa111", tasktest.Titled("No tags task")),
		}
		dir, _ := setupTickProjectWithTasks(t, tasks)

		stdout, _, exitCode := runTick(t, dir, "--pretty", "show", "tick-aaa111")
		if exitCode != 0 {
			t.Fatalf("tick --pretty show tick-aaa111 exit code = %d, want 0", exitCode)
		}

		if strings.Contains(stdout, "Tags:") {
			t.Errorf("tick --pretty show tick-aaa111 stdout =\n%s\nwant it to not contain Tags section", stdout)
		}
	})

	t.Run("it displays tags in alphabetical order", func(t *testing.T) {
		tasks := []task.Task{
			tasktest.New("tick-aaa111", tasktest.Titled("Sorted tags"), tasktest.Tagged("zebra", "alpha", "middle")),
		}
		dir, _ := setupTickProjectWithTasks(t, tasks)

		stdout, _, exitCode := runTick(t, dir, "--pretty", "show", "tick-aaa111")
		if exitCode != 0 {
			t.Fatalf("tick --pretty show tick-aaa111 exit code = %d, want 0", exitCode)
		}

		if !strings.Contains(stdout, "Tags:     alpha, middle, zebra") {
			t.Errorf("tags =\n%s\nwant it to be alphabetically sorted", stdout)
		}
	})

	t.Run("it displays all 10 tags when task has maximum tags", func(t *testing.T) {
		tags := []string{"alpha", "bravo", "charlie", "delta", "echo", "foxtrot", "golf", "hotel", "india", "juliet"}
		tasks := []task.Task{
			tasktest.New("tick-aaa111", tasktest.Titled("Max tags"), tasktest.Tagged(tags...)),
		}
		dir, _ := setupTickProjectWithTasks(t, tasks)

		stdout, _, exitCode := runTick(t, dir, "--pretty", "show", "tick-aaa111")
		if exitCode != 0 {
			t.Fatalf("tick --pretty show tick-aaa111 exit code = %d, want 0", exitCode)
		}

		for _, tag := range tags {
			if !strings.Contains(stdout, tag) {
				t.Errorf("tag =\n%s\nwant it to contain tag %q", tag, stdout)
			}
		}
	})

	t.Run("it displays refs in show output when task has refs", func(t *testing.T) {
		tasks := []task.Task{
			tasktest.New(
				"tick-aaa111",
				tasktest.Titled("Task with refs"),
				tasktest.Referencing("gh-123", "JIRA-456"),
			),
		}
		dir, _ := setupTickProjectWithTasks(t, tasks)

		stdout, _, exitCode := runTick(t, dir, "--pretty", "show", "tick-aaa111")
		if exitCode != 0 {
			t.Fatalf("tick --pretty show tick-aaa111 exit code = %d, want 0", exitCode)
		}

		if !strings.Contains(stdout, "\nRefs:\n") {
			t.Errorf("tick --pretty show tick-aaa111 stdout = %q, want it to contain 'Refs:' section", stdout)
		}
		if !strings.Contains(stdout, "  gh-123\n") {
			t.Errorf("tick --pretty show tick-aaa111 stdout = %q, want it to contain ref 'gh-123'", stdout)
		}
		if !strings.Contains(stdout, "  JIRA-456\n") {
			t.Errorf("tick --pretty show tick-aaa111 stdout = %q, want it to contain ref 'JIRA-456'", stdout)
		}
	})

	t.Run("it omits refs section in show when task has no refs", func(t *testing.T) {
		tasks := []task.Task{
			tasktest.New("tick-aaa111", tasktest.Titled("No refs task")),
		}
		dir, _ := setupTickProjectWithTasks(t, tasks)

		stdout, _, exitCode := runTick(t, dir, "--pretty", "show", "tick-aaa111")
		if exitCode != 0 {
			t.Fatalf("tick --pretty show tick-aaa111 exit code = %d, want 0", exitCode)
		}

		if strings.Contains(stdout, "Refs:") {
			t.Errorf("tick --pretty show tick-aaa111 stdout = %q, want it to not contain 'Refs:' section", stdout)
		}
	})

	t.Run("it displays notes in show output when task has notes", func(t *testing.T) {
		now := time.Date(2026, 2, 27, 10, 0, 0, 0, time.UTC)
		tasks := []task.Task{
			tasktest.New(
				"tick-aaa111",
				tasktest.Titled("Task with notes"),
				tasktest.InProgress(),
				tasktest.Prioritised(1),
				tasktest.Noted(
					task.Note{Text: "Started investigating", Created: now},
					task.Note{Text: "Root cause found", Created: time.Date(2026, 2, 27, 14, 30, 0, 0, time.UTC)},
				),
				tasktest.CreatedAt(now),
				tasktest.UpdatedAt(time.Date(2026, 2, 27, 14, 30, 0, 0, time.UTC)),
			),
		}
		dir, _ := setupTickProjectWithTasks(t, tasks)

		stdout, _, exitCode := runTick(t, dir, "--pretty", "show", "tick-aaa111")
		if exitCode != 0 {
			t.Fatalf("tick --pretty show tick-aaa111 exit code = %d, want 0", exitCode)
		}

		if !strings.Contains(stdout, "\nNotes:\n") {
			t.Errorf("tick --pretty show tick-aaa111 stdout = %q, want it to contain 'Notes:' section", stdout)
		}
		if !strings.Contains(stdout, "  2026-02-27 10:00  Started investigating\n") {
			t.Errorf("tick --pretty show tick-aaa111 stdout = %q, want it to contain first note", stdout)
		}
		if !strings.Contains(stdout, "  2026-02-27 14:30  Root cause found\n") {
			t.Errorf("tick --pretty show tick-aaa111 stdout = %q, want it to contain second note", stdout)
		}
	})

	t.Run("it omits notes section in show when task has no notes", func(t *testing.T) {
		tasks := []task.Task{
			tasktest.New("tick-aaa111", tasktest.Titled("No notes task")),
		}
		dir, _ := setupTickProjectWithTasks(t, tasks)

		stdout, _, exitCode := runTick(t, dir, "--pretty", "show", "tick-aaa111")
		if exitCode != 0 {
			t.Fatalf("tick --pretty show tick-aaa111 exit code = %d, want 0", exitCode)
		}

		if strings.Contains(stdout, "Notes:") {
			t.Errorf("tick --pretty show tick-aaa111 stdout = %q, want it to not contain 'Notes:' section", stdout)
		}
	})

	t.Run("it displays type in show output when task has a type", func(t *testing.T) {
		tasks := []task.Task{
			tasktest.New("tick-aaa111", tasktest.Titled("Bug task"), tasktest.OfType("bug")),
		}
		dir, _ := setupTickProjectWithTasks(t, tasks)

		stdout, _, exitCode := runTick(t, dir, "--pretty", "show", "tick-aaa111")
		if exitCode != 0 {
			t.Fatalf("tick --pretty show tick-aaa111 exit code = %d, want 0", exitCode)
		}

		if !strings.Contains(stdout, "Type:     bug\n") {
			t.Errorf("tick --pretty show tick-aaa111 stdout = %q, want it to contain 'Type:     bug'", stdout)
		}
	})

	t.Run("it displays dash for type in show output when task has no type", func(t *testing.T) {
		tasks := []task.Task{
			tasktest.New("tick-aaa111", tasktest.Titled("No type task")),
		}
		dir, _ := setupTickProjectWithTasks(t, tasks)

		stdout, _, exitCode := runTick(t, dir, "--pretty", "show", "tick-aaa111")
		if exitCode != 0 {
			t.Fatalf("tick --pretty show tick-aaa111 exit code = %d, want 0", exitCode)
		}

		if !strings.Contains(stdout, "Type:     -\n") {
			t.Errorf("tick --pretty show tick-aaa111 stdout = %q, want it to contain 'Type:     -'", stdout)
		}
	})

	t.Run("it displays type in post-mutation output after create with --type", func(t *testing.T) {
		dir, _ := setupTickProject(t)

		stdout, stderr, exitCode := runTick(t, dir, "--pretty", "create", "Feature task", "--type", "feature")
		if exitCode != 0 {
			t.Fatalf(`tick --pretty create "Feature task" --type feature exit code = %d, want 0; stderr = %q`, exitCode, stderr)
		}

		if !strings.Contains(stdout, "Type:     feature\n") {
			t.Errorf(`tick --pretty create "Feature task" --type feature stdout = %q, want it to contain 'Type:     feature'`, stdout)
		}
	})

	t.Run("it displays type in post-mutation output after update", func(t *testing.T) {
		tasks := []task.Task{
			tasktest.New("tick-aaa111", tasktest.Titled("Feature task"), tasktest.OfType("feature")),
		}
		dir, _ := setupTickProjectWithTasks(t, tasks)

		stdout, stderr, exitCode := runTick(t, dir, "--pretty", "update", "tick-aaa111", "--title", "Updated title")
		if exitCode != 0 {
			t.Fatalf(`tick --pretty update tick-aaa111 --title "Updated title" exit code = %d, want 0; stderr = %q`, exitCode, stderr)
		}

		if !strings.Contains(stdout, "Type:     feature\n") {
			t.Errorf(`tick --pretty update tick-aaa111 --title "Updated title" stdout = %q, want it to contain 'Type:     feature'`, stdout)
		}
	})
}

func TestShowBareField(t *testing.T) {
	created := time.Date(2026, 2, 10, 12, 0, 0, 0, time.UTC)
	description := "Fix the parser.\n\nSteps:\n  - read the header\n  - validate"

	newProject := func(t *testing.T) string {
		t.Helper()
		dir, _ := setupTickProjectWithTasks(t, []task.Task{
			tasktest.New(
				"tick-a1b2c3",
				tasktest.Titled("Add login"),
				tasktest.Described(description),
				tasktest.Tagged("api"),
				tasktest.Referencing("https://example.com"),
				tasktest.Noted(task.Note{Text: "looked at it", Created: created}),
				tasktest.CreatedAt(created),
			),
		})
		return dir
	}

	bare := func(t *testing.T, dir string, args ...string) string {
		t.Helper()
		stdout, stderr, code := newTestApp(t, inDir(dir), onTTY).run(t, append([]string{"show"}, args...)...)
		if code != 0 {
			t.Fatalf("tick %s exit code = %d, want 0; stderr = %q", strings.Join(append([]string{"show"}, args...), " "), code, stderr)
		}
		return stdout
	}

	t.Run("it prints a single field's value bare", func(t *testing.T) {
		got := bare(t, newProject(t), "tick-a1b2c3", "--field", "title")
		if got != "Add login\n" {
			t.Errorf("stdout = %q, want %q", got, "Add login\n")
		}
	})

	t.Run("it prints a multi-line description raw", func(t *testing.T) {
		got := bare(t, newProject(t), "tick-a1b2c3", "--field", "description")
		if got != description+"\n" {
			t.Errorf("stdout = %q, want %q", got, description+"\n")
		}
	})

	t.Run("it prints a dash-leading value unescaped", func(t *testing.T) {
		dir, _ := setupTickProjectWithTasks(t, []task.Task{
			tasktest.New("tick-a1b2c3", tasktest.Titled("- read the header"), tasktest.CreatedAt(created)),
		})

		got := bare(t, dir, "tick-a1b2c3", "--field", "title")
		if got != "- read the header\n" {
			t.Errorf("stdout = %q, want %q", got, "- read the header\n")
		}
	})

	t.Run("it prints a header-shaped value unescaped", func(t *testing.T) {
		dir, _ := setupTickProjectWithTasks(t, []task.Task{
			tasktest.New(
				"tick-a1b2c3",
				tasktest.Titled("Add login"),
				tasktest.Described("Steps:\nDescription: nested"),
				tasktest.CreatedAt(created),
			),
		})

		got := bare(t, dir, "tick-a1b2c3", "--field", "description")
		if got != "Steps:\nDescription: nested\n" {
			t.Errorf("stdout = %q, want %q", got, "Steps:\nDescription: nested\n")
		}
	})

	for _, format := range []string{"--json", "--pretty", "--toon"} {
		t.Run("it ignores "+format+" for a bare value", func(t *testing.T) {
			dir := newProject(t)

			plain := bare(t, dir, "tick-a1b2c3", "--field", "description")
			formatted := bare(t, dir, "tick-a1b2c3", format, "--field", "description")
			if formatted != plain {
				t.Errorf("stdout with %s = %q, want %q", format, formatted, plain)
			}
		})
	}

	t.Run("it prints nothing for an absent value", func(t *testing.T) {
		got := bare(t, newProject(t), "tick-a1b2c3", "--field", "closed")
		if got != "" {
			t.Errorf("stdout = %q, want empty", got)
		}
	})

	t.Run("it prints nothing for an absent type", func(t *testing.T) {
		got := bare(t, newProject(t), "tick-a1b2c3", "--field", "type")
		if got != "" {
			t.Errorf("stdout = %q, want empty", got)
		}
	})

	t.Run("it prints nothing for an empty description", func(t *testing.T) {
		dir, _ := setupTickProjectWithTasks(t, []task.Task{
			tasktest.New("tick-a1b2c3", tasktest.Titled("Add login"), tasktest.CreatedAt(created)),
		})

		got := bare(t, dir, "tick-a1b2c3", "--field", "description")
		if got != "" {
			t.Errorf("stdout = %q, want empty", got)
		}
	})

	t.Run("it prints the resolved id for a partial id request", func(t *testing.T) {
		got := bare(t, newProject(t), "a1b2", "--field", "id")
		if got != "tick-a1b2c3\n" {
			t.Errorf("stdout = %q, want %q", got, "tick-a1b2c3\n")
		}
	})

	t.Run("it prints the priority as a number", func(t *testing.T) {
		got := bare(t, newProject(t), "tick-a1b2c3", "--field", "priority")
		if got != "2\n" {
			t.Errorf("stdout = %q, want %q", got, "2\n")
		}
	})

	t.Run("it treats a repeated name as one field", func(t *testing.T) {
		got := bare(t, newProject(t), "tick-a1b2c3", "--field", "title,title")
		if got != "Add login\n" {
			t.Errorf("stdout = %q, want %q", got, "Add login\n")
		}
	})

	for _, tc := range []struct{ field, want string }{
		{"notes", "Notes:\n  2026-02-10 12:00  looked at it\n"},
		{"tags", "Tags:     api\n"},
		{"refs", "Refs:\n  https://example.com\n"},
		{"title,status", "Title:    Add login\nStatus:   open\n"},
	} {
		t.Run("it renders "+tc.field+" as a document not a bare value", func(t *testing.T) {
			got := bare(t, newProject(t), "tick-a1b2c3", "--field", tc.field)
			if got != tc.want {
				t.Errorf("stdout with --field %s = %q, want %q", tc.field, got, tc.want)
			}
		})
	}
}

func TestShowFilteredDocument(t *testing.T) {
	created := time.Date(2026, 2, 10, 12, 0, 0, 0, time.UTC)
	description := "Fix the parser.\n\nSteps:\n  - read the header"

	richProject := func(t *testing.T) string {
		t.Helper()
		dir, _ := setupTickProjectWithTasks(t, []task.Task{
			tasktest.New(
				"tick-a1b2c3",
				tasktest.Titled("Add login"),
				tasktest.Described(description),
				tasktest.Tagged("api"),
				tasktest.Referencing("https://example.com"),
				tasktest.Noted(task.Note{Text: "looked at it", Created: created}),
				tasktest.CreatedAt(created),
			),
		})
		return dir
	}

	bareProject := func(t *testing.T) string {
		t.Helper()
		dir, _ := setupTickProjectWithTasks(t, []task.Task{
			tasktest.New("tick-a1b2c3", tasktest.Titled("Add login"), tasktest.CreatedAt(created)),
		})
		return dir
	}

	show := func(t *testing.T, dir string, args ...string) string {
		t.Helper()
		stdout, stderr, code := newTestApp(t, inDir(dir), onTTY).run(t, append([]string{"show"}, args...)...)
		if code != 0 {
			t.Fatalf("tick %s exit code = %d, want 0; stderr = %q", strings.Join(append([]string{"show"}, args...), " "), code, stderr)
		}
		return stdout
	}

	t.Run("it decodes a filtered document", func(t *testing.T) {
		stdout := show(t, richProject(t), "tick-a1b2c3", "--toon", "--field", "description,notes")

		doc := decodeToonDoc(t, stdout)
		assertToonKeySet(t, doc, "description", "notes")
		assertToonFields(t, doc, map[string]any{"description": description})
		if rows := toonRows(t, doc, "notes"); len(rows) != 1 {
			t.Fatalf("notes rows = %d, want 1", len(rows))
		}
	})

	t.Run("it renders a list section as a document not a bare value", func(t *testing.T) {
		stdout := show(t, richProject(t), "tick-a1b2c3", "--toon", "--field", "tags")

		assertToonStringList(t, decodeToonDoc(t, stdout), "tags", []string{"api"})
	})

	t.Run("it renders a count-zero header for an always-present section", func(t *testing.T) {
		stdout := show(t, bareProject(t), "tick-a1b2c3", "--toon", "--field", "notes")

		assertCountZeroSection(t, stdout, "notes[0]{index,text,created}:")
		assertToonKeySet(t, decodeToonDoc(t, stdout), "notes")
	})

	t.Run("it prints nothing when every selected name is empty", func(t *testing.T) {
		stdout := show(t, bareProject(t), "tick-a1b2c3", "--toon", "--field", "tags,refs")

		if stdout != "" {
			t.Errorf("stdout = %q, want empty", stdout)
		}
	})

	t.Run("it does not carry unselected keys", func(t *testing.T) {
		stdout := show(t, richProject(t), "tick-a1b2c3", "--toon", "--field", "title,status")

		assertToonKeySet(t, decodeToonDoc(t, stdout), "title", "status")
	})

	t.Run("it renders only the selected header lines in pretty", func(t *testing.T) {
		stdout := show(t, richProject(t), "tick-a1b2c3", "--field", "title,status")

		want := "Title:    Add login\nStatus:   open\n"
		if stdout != want {
			t.Errorf("stdout = %q, want %q", stdout, want)
		}
	})

	t.Run("it renders a pretty list section as a labelled document not a bare value", func(t *testing.T) {
		stdout := show(t, richProject(t), "tick-a1b2c3", "--field", "tags")

		want := "Tags:     api\n"
		if stdout != want {
			t.Errorf("stdout = %q, want %q", stdout, want)
		}
	})

	t.Run("it mixes a pretty header line and a block", func(t *testing.T) {
		stdout := show(t, richProject(t), "tick-a1b2c3", "--field", "title,notes")

		want := "Title:    Add login\n\nNotes:\n  2026-02-10 12:00  looked at it\n"
		if stdout != want {
			t.Errorf("stdout = %q, want %q", stdout, want)
		}
	})

	t.Run("it renders a dash for a selected empty type in pretty", func(t *testing.T) {
		stdout := show(t, bareProject(t), "tick-a1b2c3", "--field", "type,tags")

		if stdout != "Type:     -\n" {
			t.Errorf("stdout = %q, want %q", stdout, "Type:     -\n")
		}
	})

	t.Run("it prints nothing in pretty for a field the task does not carry", func(t *testing.T) {
		for _, field := range []string{"tags", "refs", "parent", "closed", "blocked_by", "children", "notes", "description"} {
			t.Run(field, func(t *testing.T) {
				if stdout := show(t, bareProject(t), "tick-a1b2c3", "--field", field); stdout != "" {
					t.Errorf("stdout for --field %s = %q, want empty", field, stdout)
				}
			})
		}
	})

	t.Run("it has no leading blank line in pretty when no header line survives", func(t *testing.T) {
		stdout := show(t, richProject(t), "tick-a1b2c3", "--field", "notes,description")

		want := "Notes:\n  2026-02-10 12:00  looked at it\n" +
			"\n" +
			"Description:\n" +
			"  Fix the parser.\n" +
			"  \n" +
			"  Steps:\n" +
			"    - read the header\n"
		if stdout != want {
			t.Errorf("stdout = %q, want %q", stdout, want)
		}
	})

	parseJSON := func(t *testing.T, stdout string) map[string]any {
		t.Helper()
		var parsed map[string]any
		if err := json.Unmarshal([]byte(stdout), &parsed); err != nil {
			t.Fatalf("invalid JSON: %v\nstdout: %s", err, stdout)
		}
		return parsed
	}

	t.Run("it renders the selected keys as one json object", func(t *testing.T) {
		stdout := show(t, richProject(t), "tick-a1b2c3", "--json", "--field", "title,status")

		doc := parseJSON(t, stdout)
		assertJSONKeySet(t, doc, "title", "status")
		if doc["title"] != "Add login" {
			t.Errorf("title = %v, want %q", doc["title"], "Add login")
		}
		if doc["status"] != "open" {
			t.Errorf("status = %v, want %q", doc["status"], "open")
		}
	})

	t.Run("it keeps the index on selected json notes", func(t *testing.T) {
		stdout := show(t, richProject(t), "tick-a1b2c3", "--json", "--field", "notes")

		doc := parseJSON(t, stdout)
		assertJSONKeySet(t, doc, "notes")
		notes, ok := doc["notes"].([]any)
		if !ok || len(notes) != 1 {
			t.Fatalf("notes = %v, want 1 entry", doc["notes"])
		}
		note, ok := notes[0].(map[string]any)
		if !ok {
			t.Fatalf("note = %v, want an object", notes[0])
		}
		if note["index"] != float64(1) {
			t.Errorf("note index = %v, want 1", note["index"])
		}
		if note["text"] != "looked at it" {
			t.Errorf("note text = %v, want %q", note["text"], "looked at it")
		}
	})

	t.Run("it renders selected empty json lists as empty arrays", func(t *testing.T) {
		stdout := show(t, bareProject(t), "tick-a1b2c3", "--json", "--field", "tags,refs")

		doc := parseJSON(t, stdout)
		assertJSONKeySet(t, doc, "tags", "refs")
		assertJSONEmptyArray(t, doc, "tags")
		assertJSONEmptyArray(t, doc, "refs")
	})

	t.Run("it prints nothing in json when no selected key survives", func(t *testing.T) {
		stdout := show(t, bareProject(t), "tick-a1b2c3", "--json", "--field", "parent,closed")

		if stdout != "" {
			t.Errorf("stdout = %q, want empty", stdout)
		}
	})

	t.Run("it keeps json key order in document order across runs", func(t *testing.T) {
		dir := richProject(t)

		want := []string{"title", "status", "notes"}
		for range 2 {
			stdout := show(t, dir, "tick-a1b2c3", "--json", "--field", "status,title,notes")
			if got := jsonKeyOrder(t, stdout); !slices.Equal(got, want) {
				t.Errorf("key order = %v, want %v", got, want)
			}
		}
	})
}

func TestShowFieldPositions(t *testing.T) {
	created := time.Date(2026, 2, 10, 12, 0, 0, 0, time.UTC)
	notes := []task.Note{
		{Text: "first note", Created: created},
		{Text: "second note", Created: created.Add(time.Hour)},
		{Text: "third note", Created: created.Add(2 * time.Hour)},
	}
	tags := []string{"api", "ui"}
	refs := []string{"https://example.com", "https://example.org"}
	firstChild := task.Summary{ID: "tick-c1c1c1", Title: "Child one", Status: "open"}
	secondBlocker := task.Summary{ID: "tick-b2b2b2", Title: "Blocker two", Status: "open"}

	newProject := func(t *testing.T) string {
		t.Helper()
		dir, _ := setupTickProjectWithTasks(t, []task.Task{
			tasktest.New("tick-b1b1b1", tasktest.Titled("Blocker one"), tasktest.CreatedAt(created)),
			tasktest.New("tick-b2b2b2", tasktest.Titled("Blocker two"), tasktest.CreatedAt(created)),
			tasktest.New(
				"tick-a1b2c3",
				tasktest.Titled("Add login"),
				tasktest.BlockedBy("tick-b1b1b1", "tick-b2b2b2"),
				tasktest.Tagged(tags...),
				tasktest.Referencing(refs...),
				tasktest.Noted(notes...),
				tasktest.CreatedAt(created),
				tasktest.UpdatedAt(notes[2].Created),
			),
			tasktest.New(
				"tick-c1c1c1",
				tasktest.Titled("Child one"),
				tasktest.ChildOf("tick-a1b2c3"),
				tasktest.CreatedAt(created),
			),
			tasktest.New(
				"tick-c2c2c2",
				tasktest.Titled("Child two"),
				tasktest.ChildOf("tick-a1b2c3"),
				tasktest.CreatedAt(created),
			),
		})
		return dir
	}

	show := func(t *testing.T, dir string, args ...string) string {
		t.Helper()
		stdout, stderr, code := newTestApp(t, inDir(dir), onTTY).run(t, append([]string{"show"}, args...)...)
		if code != 0 {
			t.Fatalf("tick %s exit code = %d, want 0; stderr = %q", strings.Join(append([]string{"show"}, args...), " "), code, stderr)
		}
		return stdout
	}

	showToon := func(t *testing.T, field string) map[string]any {
		t.Helper()
		return decodeToonDoc(t, show(t, newProject(t), "tick-a1b2c3", "--toon", "--field", field))
	}

	assertNoteRows := func(t *testing.T, doc map[string]any, want []task.Note, wantPositions []int) {
		t.Helper()
		rows := toonRows(t, doc, "notes")
		if len(rows) != len(want) {
			t.Fatalf("notes rows = %d, want %d", len(rows), len(want))
		}
		for i, row := range rows {
			assertToonFields(t, row, map[string]any{
				"index":   float64(wantPositions[i]),
				"text":    want[i].Text,
				"created": task.FormatTimestamp(want[i].Created),
			})
		}
	}

	t.Run("it narrows the notes section to one position", func(t *testing.T) {
		doc := showToon(t, "title,notes.2")

		assertToonKeySet(t, doc, "title", "notes")
		if rows := toonRows(t, doc, "notes"); len(rows) != 1 {
			t.Fatalf("notes rows = %d, want 1", len(rows))
		}
	})

	t.Run("it keeps the real index on a narrowed note", func(t *testing.T) {
		assertNoteRows(t, showToon(t, "title,notes.2"), notes[1:2], []int{2})
	})

	t.Run("it narrows an inline list to one item", func(t *testing.T) {
		assertToonStringList(t, showToon(t, "title,tags.2"), "tags", []string{"ui"})
	})

	t.Run("it narrows a refs list to one item", func(t *testing.T) {
		assertToonStringList(t, showToon(t, "title,refs.2"), "refs", []string{"https://example.org"})
	})

	t.Run("it narrows a table to one row", func(t *testing.T) {
		assertToonRelatedRow(t, showToon(t, "children.1"), "children", firstChild)
	})

	t.Run("it narrows a blockers table to one row", func(t *testing.T) {
		assertToonRelatedRow(t, showToon(t, "blocked_by.2"), "blocked_by", secondBlocker)
	})

	t.Run("it narrows to several positions in output order", func(t *testing.T) {
		for _, field := range []string{"notes.1,notes.3", "notes.3,notes.1"} {
			t.Run(field, func(t *testing.T) {
				assertNoteRows(t, showToon(t, field), []task.Note{notes[0], notes[2]}, []int{1, 3})
			})
		}
	})

	t.Run("it collapses a repeated position", func(t *testing.T) {
		assertNoteRows(t, showToon(t, "title,notes.2,notes.2"), notes[1:2], []int{2})

		stdout := show(t, newProject(t), "tick-a1b2c3", "--field", "notes.2,notes.2")
		if stdout != "second note\n" {
			t.Errorf("stdout = %q, want %q", stdout, "second note\n")
		}
	})

	t.Run("it returns the whole section when named both whole and by position", func(t *testing.T) {
		assertNoteRows(t, showToon(t, "notes,notes.2"), notes, []int{1, 2, 3})
	})

	t.Run("it leaves other selected fields whole", func(t *testing.T) {
		doc := showToon(t, "notes.2,tags")

		assertNoteRows(t, doc, notes[1:2], []int{2})
		assertToonStringList(t, doc, "tags", tags)
	})

	t.Run("it prints a note's text bare for a lone position", func(t *testing.T) {
		stdout := show(t, newProject(t), "tick-a1b2c3", "--field", "notes.2")

		if stdout != "second note\n" {
			t.Errorf("stdout = %q, want %q", stdout, "second note\n")
		}
	})

	t.Run("it prints a tag bare for a lone position", func(t *testing.T) {
		stdout := show(t, newProject(t), "tick-a1b2c3", "--field", "tags.1")

		if stdout != "api\n" {
			t.Errorf("stdout = %q, want %q", stdout, "api\n")
		}
	})

	t.Run("it prints a ref bare for a lone position", func(t *testing.T) {
		stdout := show(t, newProject(t), "tick-a1b2c3", "--field", "refs.2")

		if stdout != "https://example.org\n" {
			t.Errorf("stdout = %q, want %q", stdout, "https://example.org\n")
		}
	})

	t.Run("it returns a one-row section for a lone children position", func(t *testing.T) {
		stdout := show(t, newProject(t), "tick-a1b2c3", "--field", "children.1")

		want := "Children:\n  tick-c1c1c1  Child one (open)\n"
		if stdout != want {
			t.Errorf("stdout = %q, want %q", stdout, want)
		}
	})

	t.Run("it narrows notes in json with the real index", func(t *testing.T) {
		stdout := show(t, newProject(t), "tick-a1b2c3", "--json", "--field", "notes.2,title")

		var doc map[string]any
		if err := json.Unmarshal([]byte(stdout), &doc); err != nil {
			t.Fatalf("invalid JSON: %v\nstdout: %s", err, stdout)
		}
		assertJSONKeySet(t, doc, "notes", "title")
		entries, ok := doc["notes"].([]any)
		if !ok || len(entries) != 1 {
			t.Fatalf("notes = %v, want 1 entry", doc["notes"])
		}
		note, ok := entries[0].(map[string]any)
		if !ok {
			t.Fatalf("note = %v, want an object", entries[0])
		}
		if note["index"] != float64(2) {
			t.Errorf("note index = %v, want 2", note["index"])
		}
		if note["text"] != "second note" {
			t.Errorf("note text = %v, want %q", note["text"], "second note")
		}
	})

	t.Run("it narrows notes in pretty", func(t *testing.T) {
		stdout := show(t, newProject(t), "tick-a1b2c3", "--pretty", "--field", "notes.2,title")

		want := "Title:    Add login\n\nNotes:\n  2026-02-10 13:00  second note\n"
		if stdout != want {
			t.Errorf("stdout = %q, want %q", stdout, want)
		}
	})

	t.Run("it narrows a pretty tags line", func(t *testing.T) {
		stdout := show(t, newProject(t), "tick-a1b2c3", "--pretty", "--field", "title,tags.2")

		want := "Title:    Add login\nTags:     ui\n"
		if stdout != want {
			t.Errorf("stdout = %q, want %q", stdout, want)
		}
	})

	t.Run("it narrows a pretty children block", func(t *testing.T) {
		stdout := show(t, newProject(t), "tick-a1b2c3", "--pretty", "--field", "title,children.2")

		want := "Title:    Add login\n\nChildren:\n  tick-c2c2c2  Child two (open)\n"
		if stdout != want {
			t.Errorf("stdout = %q, want %q", stdout, want)
		}
	})

	t.Run("it narrows a pretty blocked-by block", func(t *testing.T) {
		stdout := show(t, newProject(t), "tick-a1b2c3", "--pretty", "--field", "title,blocked_by.2")

		want := "Title:    Add login\n\nBlocked by:\n  tick-b2b2b2  Blocker two (open)\n"
		if stdout != want {
			t.Errorf("stdout = %q, want %q", stdout, want)
		}
	})

	t.Run("it renders every item without positions", func(t *testing.T) {
		doc := decodeToonDoc(t, show(t, newProject(t), "tick-a1b2c3", "--toon"))

		assertNoteRows(t, doc, notes, []int{1, 2, 3})
		assertToonStringList(t, doc, "tags", tags)
		if rows := toonRows(t, doc, "children"); len(rows) != 2 {
			t.Fatalf("children rows = %d, want 2", len(rows))
		}
	})
}

func TestShowFieldPositionOutOfRange(t *testing.T) {
	created := time.Date(2026, 2, 10, 12, 0, 0, 0, time.UTC)
	notes := []task.Note{
		{Text: "first note", Created: created},
		{Text: "second note", Created: created.Add(time.Hour)},
	}

	richProject := func(t *testing.T) string {
		t.Helper()
		dir, _ := setupTickProjectWithTasks(t, []task.Task{
			tasktest.New("tick-b1b1b1", tasktest.Titled("Blocker"), tasktest.CreatedAt(created)),
			tasktest.New(
				"tick-a1b2c3",
				tasktest.Titled("Add login"),
				tasktest.BlockedBy("tick-b1b1b1"),
				tasktest.Tagged("api", "ui"),
				tasktest.Referencing("https://example.com"),
				tasktest.Noted(notes...),
				tasktest.CreatedAt(created),
				tasktest.UpdatedAt(notes[1].Created),
			),
			tasktest.New(
				"tick-c1c1c1",
				tasktest.Titled("Child one"),
				tasktest.ChildOf("tick-a1b2c3"),
				tasktest.CreatedAt(created),
			),
		})
		return dir
	}

	bareProject := func(t *testing.T) string {
		t.Helper()
		dir, _ := setupTickProjectWithTasks(t, []task.Task{
			tasktest.New("tick-a1b2c3", tasktest.Titled("Add login"), tasktest.CreatedAt(created)),
		})
		return dir
	}

	assertRejected := func(t *testing.T, dir string, field string, want string, wantCode int) {
		t.Helper()
		stdout, stderr, code := runTick(t, dir, "--pretty", "show", "tick-a1b2c3", "--field", field)
		if code != wantCode {
			t.Fatalf("tick --pretty show tick-a1b2c3 --field %s exit code = %d for --field %s, want %d; stdout = %q", field, code, field, wantCode, stdout)
		}
		if stdout != "" {
			t.Errorf("stdout = %q, want empty", stdout)
		}
		if stderr != "Error: "+want+"\n" {
			t.Errorf("stderr = %q, want %q", stderr, "Error: "+want+"\n")
		}
	}

	t.Run("it rejects a position past the end of the notes", func(t *testing.T) {
		assertRejected(t, richProject(t), "notes.4", "notes.4 out of range: task has 2 note(s)", 1)
	})

	t.Run("it rejects position zero as a wrong call", func(t *testing.T) {
		assertRejected(t, richProject(t), "notes.0", "invalid notes position \"0\": must be an integer of 1 or more\nRun tick help show for usage.", 2)
	})

	t.Run("it rejects a negative position as a wrong call", func(t *testing.T) {
		assertRejected(t, richProject(t), "notes.-1", "invalid notes position \"-1\": must be an integer of 1 or more\nRun tick help show for usage.", 2)
	})

	t.Run("it rejects a position on a section the task does not carry", func(t *testing.T) {
		assertRejected(t, bareProject(t), "tags.1", "tags.1 out of range: task has 0 tag(s)", 1)
	})

	t.Run("it rejects an out-of-range children position", func(t *testing.T) {
		assertRejected(t, richProject(t), "children.2", "children.2 out of range: task has 1 child(ren)", 1)
	})

	t.Run("it rejects an out-of-range blocked_by position", func(t *testing.T) {
		assertRejected(t, richProject(t), "blocked_by.2", "blocked_by.2 out of range: task has 1 blocker(s)", 1)
	})

	t.Run("it rejects an out-of-range refs position", func(t *testing.T) {
		assertRejected(t, richProject(t), "refs.3", "refs.3 out of range: task has 1 ref(s)", 1)
	})

	t.Run("it prints nothing on stdout when a position is out of range", func(t *testing.T) {
		assertRejected(t, richProject(t), "title,notes.4", "notes.4 out of range: task has 2 note(s)", 1)
	})

	t.Run("it reports the first failure deterministically", func(t *testing.T) {
		dir := richProject(t)
		for range 3 {
			assertRejected(t, dir, "refs.9,notes.9", "refs.9 out of range: task has 1 ref(s)", 1)
		}
	})

	t.Run("it keeps the unrecognised-name error for a non-numeric suffix", func(t *testing.T) {
		_, stderr, code := runTick(t, richProject(t), "show", "tick-a1b2c3", "--field", "notes.x")
		if code == 0 {
			t.Fatalf("exit code = 0, want non-zero")
		}
		want := "Error: unknown field \"notes.x\" for \"show\"\nRun tick help show for usage.\n"
		if stderr != want {
			t.Errorf("tick show tick-a1b2c3 --field notes.x stderr = %q, want %q", stderr, want)
		}
	})

	t.Run("it still succeeds for a whole section the task does not carry", func(t *testing.T) {
		stdout, stderr, code := runTick(t, bareProject(t), "--pretty", "show", "tick-a1b2c3", "--field", "tags")
		if code != 0 {
			t.Fatalf("tick --pretty show tick-a1b2c3 --field tags exit code = %d, want 0; stderr = %q", code, stderr)
		}
		if stdout != "" {
			t.Errorf("stdout = %q, want empty", stdout)
		}
	})

	t.Run("it still succeeds for a whole always-present section that is empty", func(t *testing.T) {
		stdout, stderr, code := runTick(t, bareProject(t), "show", "tick-a1b2c3", "--toon", "--field", "notes")
		if code != 0 {
			t.Fatalf("tick show tick-a1b2c3 --toon --field notes exit code = %d, want 0; stderr = %q", code, stderr)
		}
		assertCountZeroSection(t, stdout, "notes[0]{index,text,created}:")
		assertToonKeySet(t, decodeToonDoc(t, stdout), "notes")
	})

	t.Run("it renders an in-range position normally", func(t *testing.T) {
		dir := richProject(t)

		stdout, stderr, code := runTick(t, dir, "--pretty", "show", "tick-a1b2c3", "--field", "notes.2")
		if code != 0 {
			t.Fatalf("tick --pretty show tick-a1b2c3 --field notes.2 exit code = %d, want 0; stderr = %q", code, stderr)
		}
		if stdout != "second note\n" {
			t.Errorf("stdout = %q, want %q", stdout, "second note\n")
		}

		for _, format := range []string{"--toon", "--pretty", "--json"} {
			t.Run(format, func(t *testing.T) {
				_, stderr, code := runTick(t, dir, "show", "tick-a1b2c3", format, "--field", "title,notes.2")
				if code != 0 {
					t.Fatalf("tick show tick-a1b2c3 %s --field title,notes.2 exit code = %d for %s, want 0; stderr = %q", format, code, format, stderr)
				}
			})
		}
	})
}
