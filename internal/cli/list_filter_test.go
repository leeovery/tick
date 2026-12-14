package cli

import (
	"strings"
	"testing"
	"time"

	"github.com/leeovery/tick/internal/task"
	"github.com/leeovery/tick/internal/task/tasktest"
)

func TestListFilter(t *testing.T) {
	now := tasktest.Built

	t.Run("it filters to ready tasks with --ready", func(t *testing.T) {
		// tick-blk111 is open, no deps => ready
		// tick-dep111 is open, blocked by open tick-blk111 => NOT ready
		tasks := []task.Task{
			tasktest.New("tick-blk111", tasktest.Titled("Blocker open")),
			tasktest.New(
				"tick-dep111",
				tasktest.Titled("Depends on open"),
				tasktest.BlockedBy("tick-blk111"),
				tasktest.CreatedAt(now.Add(time.Second)),
			),
		}
		dir, _ := setupTickProjectWithTasks(t, tasks)

		stdout, stderr, exitCode := runTick(t, dir, "--pretty", "list", "--ready")
		if exitCode != 0 {
			t.Fatalf("tick --pretty list --ready exit code = %d, want 0; stderr = %q", exitCode, stderr)
		}

		if !strings.Contains(stdout, "tick-blk111") {
			t.Errorf("tick --pretty list --ready stdout = %q, want ready task to appear with --ready flag", stdout)
		}
		if strings.Contains(stdout, "tick-dep111") {
			t.Errorf("tick --pretty list --ready stdout = %q, want blocked task to not appear with --ready flag", stdout)
		}
	})

	t.Run("it filters to blocked tasks with --blocked", func(t *testing.T) {
		tasks := []task.Task{
			tasktest.New("tick-blk111", tasktest.Titled("Blocker open")),
			tasktest.New(
				"tick-dep111",
				tasktest.Titled("Depends on open"),
				tasktest.BlockedBy("tick-blk111"),
				tasktest.CreatedAt(now.Add(time.Second)),
			),
		}
		dir, _ := setupTickProjectWithTasks(t, tasks)

		stdout, stderr, exitCode := runTick(t, dir, "--pretty", "list", "--blocked")
		if exitCode != 0 {
			t.Fatalf("tick --pretty list --blocked exit code = %d, want 0; stderr = %q", exitCode, stderr)
		}

		if !strings.Contains(stdout, "tick-dep111") {
			t.Errorf("tick --pretty list --blocked stdout = %q, want blocked task to appear with --blocked flag", stdout)
		}
		// The blocker itself is NOT blocked
		lines := strings.SplitSeq(strings.TrimRight(stdout, "\n"), "\n")
		for line := range lines {
			if strings.HasPrefix(line, "tick-blk111") {
				t.Errorf("line = %q, want unblocked task to not appear with --blocked flag", line)
			}
		}
	})

	t.Run("it filters by --status open", func(t *testing.T) {
		tasks := []task.Task{
			tasktest.New("tick-open11", tasktest.Titled("Open task")),
			tasktest.New(
				"tick-done11",
				tasktest.Titled("Done task"),
				tasktest.Done(),
				tasktest.CreatedAt(now.Add(time.Second)),
			),
			tasktest.New(
				"tick-ip1111",
				tasktest.Titled("In progress"),
				tasktest.InProgress(),
				tasktest.CreatedAt(now.Add(2*time.Second)),
			),
		}
		dir, _ := setupTickProjectWithTasks(t, tasks)

		stdout, stderr, exitCode := runTick(t, dir, "--pretty", "list", "--status", "open")
		if exitCode != 0 {
			t.Fatalf("tick --pretty list --status open exit code = %d, want 0; stderr = %q", exitCode, stderr)
		}

		if !strings.Contains(stdout, "tick-open11") {
			t.Errorf("tick --pretty list --status open stdout = %q, want open task to appear with --status open", stdout)
		}
		if strings.Contains(stdout, "tick-done11") {
			t.Errorf("tick --pretty list --status open stdout = %q, want done task to not appear with --status open", stdout)
		}
		if strings.Contains(stdout, "tick-ip1111") {
			t.Errorf("tick --pretty list --status open stdout = %q, want in_progress task to not appear with --status open", stdout)
		}
	})

	t.Run("it filters by --status in_progress", func(t *testing.T) {
		tasks := []task.Task{
			tasktest.New("tick-open11", tasktest.Titled("Open task")),
			tasktest.New(
				"tick-ip1111",
				tasktest.Titled("In progress"),
				tasktest.InProgress(),
				tasktest.CreatedAt(now.Add(time.Second)),
			),
		}
		dir, _ := setupTickProjectWithTasks(t, tasks)

		stdout, stderr, exitCode := runTick(t, dir, "--pretty", "list", "--status", "in_progress")
		if exitCode != 0 {
			t.Fatalf("tick --pretty list --status in_progress exit code = %d, want 0; stderr = %q", exitCode, stderr)
		}

		if !strings.Contains(stdout, "tick-ip1111") {
			t.Errorf("tick --pretty list --status in_progress stdout = %q, want in_progress task to appear with --status in_progress", stdout)
		}
		if strings.Contains(stdout, "tick-open11") {
			t.Errorf("tick --pretty list --status in_progress stdout = %q, want open task to not appear with --status in_progress", stdout)
		}
	})

	t.Run("it filters by --status done", func(t *testing.T) {
		tasks := []task.Task{
			tasktest.New("tick-open11", tasktest.Titled("Open task")),
			tasktest.New(
				"tick-done11",
				tasktest.Titled("Done task"),
				tasktest.Done(),
				tasktest.CreatedAt(now.Add(time.Second)),
			),
		}
		dir, _ := setupTickProjectWithTasks(t, tasks)

		stdout, stderr, exitCode := runTick(t, dir, "--pretty", "list", "--status", "done")
		if exitCode != 0 {
			t.Fatalf("tick --pretty list --status done exit code = %d, want 0; stderr = %q", exitCode, stderr)
		}

		if !strings.Contains(stdout, "tick-done11") {
			t.Errorf("tick --pretty list --status done stdout = %q, want done task to appear with --status done", stdout)
		}
		if strings.Contains(stdout, "tick-open11") {
			t.Errorf("tick --pretty list --status done stdout = %q, want open task to not appear with --status done", stdout)
		}
	})

	t.Run("it filters by --status cancelled", func(t *testing.T) {
		tasks := []task.Task{
			tasktest.New("tick-open11", tasktest.Titled("Open task")),
			tasktest.New(
				"tick-canc11",
				tasktest.Titled("Cancelled task"),
				tasktest.Cancelled(),
				tasktest.CreatedAt(now.Add(time.Second)),
			),
		}
		dir, _ := setupTickProjectWithTasks(t, tasks)

		stdout, stderr, exitCode := runTick(t, dir, "--pretty", "list", "--status", "cancelled")
		if exitCode != 0 {
			t.Fatalf("tick --pretty list --status cancelled exit code = %d, want 0; stderr = %q", exitCode, stderr)
		}

		if !strings.Contains(stdout, "tick-canc11") {
			t.Errorf("tick --pretty list --status cancelled stdout = %q, want cancelled task to appear with --status cancelled", stdout)
		}
		if strings.Contains(stdout, "tick-open11") {
			t.Errorf("tick --pretty list --status cancelled stdout = %q, want open task to not appear with --status cancelled", stdout)
		}
	})

	t.Run("it filters by --priority", func(t *testing.T) {
		tasks := []task.Task{
			tasktest.New("tick-pri111", tasktest.Titled("Priority 1"), tasktest.Prioritised(1)),
			tasktest.New("tick-pri222", tasktest.Titled("Priority 2"), tasktest.CreatedAt(now.Add(time.Second))),
			tasktest.New(
				"tick-pri333",
				tasktest.Titled("Priority 3"),
				tasktest.Prioritised(3),
				tasktest.CreatedAt(now.Add(2*time.Second)),
			),
		}
		dir, _ := setupTickProjectWithTasks(t, tasks)

		stdout, stderr, exitCode := runTick(t, dir, "--pretty", "list", "--priority", "2")
		if exitCode != 0 {
			t.Fatalf("tick --pretty list --priority 2 exit code = %d, want 0; stderr = %q", exitCode, stderr)
		}

		if !strings.Contains(stdout, "tick-pri222") {
			t.Errorf("tick --pretty list --priority 2 stdout = %q, want priority 2 task to appear with --priority 2", stdout)
		}
		if strings.Contains(stdout, "tick-pri111") {
			t.Errorf("tick --pretty list --priority 2 stdout = %q, want priority 1 task to not appear with --priority 2", stdout)
		}
		if strings.Contains(stdout, "tick-pri333") {
			t.Errorf("tick --pretty list --priority 2 stdout = %q, want priority 3 task to not appear with --priority 2", stdout)
		}
	})

	t.Run("it filters by --priority 0 rather than leaving the list unfiltered", func(t *testing.T) {
		tasks := []task.Task{
			tasktest.New("tick-pri000", tasktest.Titled("Priority 0"), tasktest.Prioritised(0)),
			tasktest.New("tick-pri222", tasktest.Titled("Priority 2"), tasktest.CreatedAt(now.Add(time.Second))),
		}
		dir, _ := setupTickProjectWithTasks(t, tasks)

		stdout, stderr, exitCode := runTick(t, dir, "--pretty", "list", "--priority", "0")
		if exitCode != 0 {
			t.Fatalf("tick --pretty list --priority 0 exit code = %d, want 0; stderr = %q", exitCode, stderr)
		}

		if !strings.Contains(stdout, "tick-pri000") {
			t.Errorf("tick --pretty list --priority 0 stdout = %q, want priority 0 task to appear with --priority 0", stdout)
		}
		if strings.Contains(stdout, "tick-pri222") {
			t.Errorf("tick --pretty list --priority 0 stdout = %q, want priority 2 task to not appear with --priority 0", stdout)
		}
	})

	t.Run("it combines --ready with --priority", func(t *testing.T) {
		tasks := []task.Task{
			tasktest.New("tick-rp1111", tasktest.Titled("Ready p1"), tasktest.Prioritised(1)),
			tasktest.New("tick-rp2222", tasktest.Titled("Ready p2"), tasktest.CreatedAt(now.Add(time.Second))),
			tasktest.New(
				"tick-blk111",
				tasktest.Titled("Blocker"),
				tasktest.Prioritised(1),
				tasktest.CreatedAt(now.Add(2*time.Second)),
			),
			tasktest.New(
				"tick-dep111",
				tasktest.Titled("Blocked p1"),
				tasktest.Prioritised(1),
				tasktest.BlockedBy("tick-blk111"),
				tasktest.CreatedAt(now.Add(3*time.Second)),
			),
		}
		dir, _ := setupTickProjectWithTasks(t, tasks)

		stdout, stderr, exitCode := runTick(t, dir, "--pretty", "list", "--ready", "--priority", "1")
		if exitCode != 0 {
			t.Fatalf("tick --pretty list --ready --priority 1 exit code = %d, want 0; stderr = %q", exitCode, stderr)
		}

		// tick-rp1111 is ready, priority 1 => shown
		if !strings.Contains(stdout, "tick-rp1111") {
			t.Errorf("tick --pretty list --ready --priority 1 stdout = %q, want ready priority 1 task to appear", stdout)
		}
		// tick-rp2222 is ready, but priority 2 => excluded
		if strings.Contains(stdout, "tick-rp2222") {
			t.Errorf("tick --pretty list --ready --priority 1 stdout = %q, want ready priority 2 task to not appear with --priority 1", stdout)
		}
		// tick-blk111 is ready (no deps, open), priority 1 => shown
		if !strings.Contains(stdout, "tick-blk111") {
			t.Errorf("tick --pretty list --ready --priority 1 stdout = %q, want blocker (ready, priority 1) to appear", stdout)
		}
		// tick-dep111 is blocked, priority 1 => excluded by --ready
		if strings.Contains(stdout, "tick-dep111") {
			t.Errorf("tick --pretty list --ready --priority 1 stdout = %q, want blocked task to not appear with --ready", stdout)
		}
	})

	t.Run("it combines --status with --priority", func(t *testing.T) {
		tasks := []task.Task{
			tasktest.New("tick-op1111", tasktest.Titled("Open p1"), tasktest.Prioritised(1)),
			tasktest.New("tick-op2222", tasktest.Titled("Open p2"), tasktest.CreatedAt(now.Add(time.Second))),
			tasktest.New(
				"tick-dn1111",
				tasktest.Titled("Done p1"),
				tasktest.Done(),
				tasktest.Prioritised(1),
				tasktest.CreatedAt(now.Add(2*time.Second)),
			),
		}
		dir, _ := setupTickProjectWithTasks(t, tasks)

		stdout, stderr, exitCode := runTick(t, dir, "--pretty", "list", "--status", "open", "--priority", "1")
		if exitCode != 0 {
			t.Fatalf("tick --pretty list --status open --priority 1 exit code = %d, want 0; stderr = %q", exitCode, stderr)
		}

		if !strings.Contains(stdout, "tick-op1111") {
			t.Errorf("tick --pretty list --status open --priority 1 stdout = %q, want open priority 1 task to appear", stdout)
		}
		if strings.Contains(stdout, "tick-op2222") {
			t.Errorf("tick --pretty list --status open --priority 1 stdout = %q, want open priority 2 task to not appear with --priority 1", stdout)
		}
		if strings.Contains(stdout, "tick-dn1111") {
			t.Errorf("tick --pretty list --status open --priority 1 stdout = %q, want done task to not appear with --status open", stdout)
		}
	})

	t.Run("it errors when --ready and --blocked both set", func(t *testing.T) {
		dir, _ := setupTickProject(t)

		_, stderr, exitCode := runTick(t, dir, "list", "--ready", "--blocked")
		if exitCode != 2 {
			t.Fatalf("tick list --ready --blocked exit code = %d, want 2", exitCode)
		}

		if want := "Error: --ready and --blocked are mutually exclusive\n"; stderr != want {
			t.Errorf("tick list --ready --blocked stderr = %q, want %q", stderr, want)
		}
	})

	t.Run("it errors for invalid status value, naming the four", func(t *testing.T) {
		dir, _ := setupTickProject(t)

		_, stderr, exitCode := runTick(t, dir, "list", "--status", "invalid")
		if exitCode != 2 {
			t.Fatalf("tick list --status invalid exit code = %d, want 2", exitCode)
		}

		want := "Error: invalid status \"invalid\": must be one of open, in_progress, done, cancelled\n"
		if stderr != want {
			t.Errorf("tick list --status invalid stderr = %q, want %q", stderr, want)
		}
	})

	t.Run("it errors for a priority outside 0-4 or not an integer, in one wording", func(t *testing.T) {
		for _, value := range []string{"5", "-1", "abc"} {
			t.Run(value, func(t *testing.T) {
				dir, _ := setupTickProject(t)

				_, stderr, exitCode := runTick(t, dir, "list", "--priority", value)
				if exitCode != 2 {
					t.Fatalf("list --priority %s exit code = %d, want 2", value, exitCode)
				}

				want := "Error: invalid priority \"" + value + "\": must be an integer from 0 to 4\n"
				if stderr != want {
					t.Errorf("list --priority %s stderr = %q, want %q", value, stderr, want)
				}
			})
		}
	})

	t.Run("it returns 'No tasks found.' when no matches", func(t *testing.T) {
		tasks := []task.Task{
			tasktest.New("tick-done11", tasktest.Titled("Done task"), tasktest.Done()),
		}
		dir, _ := setupTickProjectWithTasks(t, tasks)

		stdout, stderr, exitCode := runTick(t, dir, "--pretty", "list", "--status", "open")
		if exitCode != 0 {
			t.Fatalf("tick --pretty list --status open exit code = %d, want 0; stderr = %q", exitCode, stderr)
		}

		expected := "No tasks found.\n"
		if stdout != expected {
			t.Errorf("stdout = %q, want %q", stdout, expected)
		}
	})

	t.Run("it outputs IDs only with --quiet after filtering", func(t *testing.T) {
		tasks := []task.Task{
			tasktest.New("tick-open11", tasktest.Titled("Open p1"), tasktest.Prioritised(1)),
			tasktest.New("tick-open22", tasktest.Titled("Open p2"), tasktest.CreatedAt(now.Add(time.Second))),
			tasktest.New(
				"tick-ip1111",
				tasktest.Titled("In progress"),
				tasktest.InProgress(),
				tasktest.Prioritised(1),
				tasktest.CreatedAt(now.Add(2*time.Second)),
			),
		}
		dir, _ := setupTickProjectWithTasks(t, tasks)

		stdout, stderr, exitCode := runTick(t, dir, "list", "--quiet", "--status", "open")
		if exitCode != 0 {
			t.Fatalf("tick list --quiet --status open exit code = %d, want 0; stderr = %q", exitCode, stderr)
		}

		expected := "tick-open11\ntick-open22\n"
		if stdout != expected {
			t.Errorf("stdout = %q, want %q", stdout, expected)
		}
	})

	t.Run("it returns all tasks with no filters", func(t *testing.T) {
		tasks := []task.Task{
			tasktest.New("tick-open11", tasktest.Titled("Open task"), tasktest.Prioritised(1)),
			tasktest.New(
				"tick-done11",
				tasktest.Titled("Done task"),
				tasktest.Done(),
				tasktest.CreatedAt(now.Add(time.Second)),
			),
			tasktest.New(
				"tick-ip1111",
				tasktest.Titled("In progress"),
				tasktest.InProgress(),
				tasktest.Prioritised(3),
				tasktest.CreatedAt(now.Add(2*time.Second)),
			),
		}
		dir, _ := setupTickProjectWithTasks(t, tasks)

		stdout, stderr, exitCode := runTick(t, dir, "--pretty", "list")
		if exitCode != 0 {
			t.Fatalf("tick --pretty list exit code = %d, want 0; stderr = %q", exitCode, stderr)
		}

		if !strings.Contains(stdout, "tick-open11") {
			t.Errorf("tick --pretty list stdout = %q, want open task to appear with no filters", stdout)
		}
		if !strings.Contains(stdout, "tick-done11") {
			t.Errorf("tick --pretty list stdout = %q, want done task to appear with no filters", stdout)
		}
		if !strings.Contains(stdout, "tick-ip1111") {
			t.Errorf("tick --pretty list stdout = %q, want in_progress task to appear with no filters", stdout)
		}
	})

	t.Run("it maintains deterministic ordering", func(t *testing.T) {
		tasks := []task.Task{
			tasktest.New("tick-low111", tasktest.Titled("Low priority old"), tasktest.Prioritised(3)),
			tasktest.New(
				"tick-hi2222",
				tasktest.Titled("High priority new"),
				tasktest.Prioritised(1),
				tasktest.CreatedAt(now.Add(time.Second)),
			),
			tasktest.New(
				"tick-low222",
				tasktest.Titled("Low priority new"),
				tasktest.Prioritised(3),
				tasktest.CreatedAt(now.Add(2*time.Second)),
			),
			tasktest.New("tick-hi1111", tasktest.Titled("High priority old"), tasktest.Prioritised(1)),
		}
		dir, _ := setupTickProjectWithTasks(t, tasks)

		stdout, stderr, exitCode := runTick(t, dir, "--pretty", "list", "--status", "open")
		if exitCode != 0 {
			t.Fatalf("tick --pretty list --status open exit code = %d, want 0; stderr = %q", exitCode, stderr)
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

	t.Run("contradictory filters return empty result no error", func(t *testing.T) {
		// --status done + --ready is an empty intersection: the ready gate is
		// status IN ('open','in_progress'), and AND-ing it with status = done is
		// always false, so no live task can satisfy both — silent empty result.
		tasks := []task.Task{
			tasktest.New("tick-open11", tasktest.Titled("Open ready")),
			tasktest.New(
				"tick-done11",
				tasktest.Titled("Done task"),
				tasktest.Done(),
				tasktest.CreatedAt(now.Add(time.Second)),
			),
		}
		dir, _ := setupTickProjectWithTasks(t, tasks)

		stdout, stderr, exitCode := runTick(t, dir, "--pretty", "list", "--status", "done", "--ready")
		if exitCode != 0 {
			t.Fatalf("tick --pretty list --status done --ready exit code = %d, want 0; stderr = %q", exitCode, stderr)
		}

		expected := "No tasks found.\n"
		if stdout != expected {
			t.Errorf("stdout = %q, want %q", stdout, expected)
		}
	})

	t.Run("it filters list by --type bug", func(t *testing.T) {
		tasks := []task.Task{
			tasktest.New(
				"tick-bug111",
				tasktest.Titled("Fix crash"),
				tasktest.Prioritised(1),
				tasktest.OfType("bug"),
			),
			tasktest.New(
				"tick-feat11",
				tasktest.Titled("Add feature"),
				tasktest.OfType("feature"),
				tasktest.CreatedAt(now.Add(time.Second)),
			),
			tasktest.New("tick-notype", tasktest.Titled("No type"), tasktest.CreatedAt(now.Add(2*time.Second))),
		}
		dir, _ := setupTickProjectWithTasks(t, tasks)

		stdout, stderr, exitCode := runTick(t, dir, "--pretty", "list", "--type", "bug")
		if exitCode != 0 {
			t.Fatalf("tick --pretty list --type bug exit code = %d, want 0; stderr = %q", exitCode, stderr)
		}

		if !strings.Contains(stdout, "tick-bug111") {
			t.Errorf("tick --pretty list --type bug stdout = %q, want bug task to appear with --type bug", stdout)
		}
		if strings.Contains(stdout, "tick-feat11") {
			t.Errorf("tick --pretty list --type bug stdout = %q, want feature task to not appear with --type bug", stdout)
		}
		if strings.Contains(stdout, "tick-notype") {
			t.Errorf("tick --pretty list --type bug stdout = %q, want untyped task to not appear with --type bug", stdout)
		}
	})

	t.Run("it normalizes --type filter input to lowercase", func(t *testing.T) {
		tasks := []task.Task{
			tasktest.New(
				"tick-bug111",
				tasktest.Titled("Fix crash"),
				tasktest.Prioritised(1),
				tasktest.OfType("bug"),
			),
			tasktest.New(
				"tick-feat11",
				tasktest.Titled("Add feature"),
				tasktest.OfType("feature"),
				tasktest.CreatedAt(now.Add(time.Second)),
			),
		}
		dir, _ := setupTickProjectWithTasks(t, tasks)

		stdout, stderr, exitCode := runTick(t, dir, "--pretty", "list", "--type", "BUG")
		if exitCode != 0 {
			t.Fatalf("tick --pretty list --type BUG exit code = %d, want 0; stderr = %q", exitCode, stderr)
		}

		if !strings.Contains(stdout, "tick-bug111") {
			t.Errorf("tick --pretty list --type BUG stdout = %q, want bug task to appear with --type BUG (normalized)", stdout)
		}
		if strings.Contains(stdout, "tick-feat11") {
			t.Errorf("tick --pretty list --type BUG stdout = %q, want feature task to not appear with --type BUG", stdout)
		}
	})

	t.Run("it errors on invalid --type filter value", func(t *testing.T) {
		dir, _ := setupTickProject(t)

		_, stderr, exitCode := runTick(t, dir, "list", "--type", "epic")
		if exitCode != 2 {
			t.Fatalf("tick list --type epic exit code = %d, want 2", exitCode)
		}

		if want := "Error: invalid type \"epic\": must be one of bug, feature, task, chore\n"; stderr != want {
			t.Errorf("tick list --type epic stderr = %q, want %q", stderr, want)
		}
	})

	t.Run("it returns empty list when no tasks match --type filter", func(t *testing.T) {
		tasks := []task.Task{
			tasktest.New(
				"tick-bug111",
				tasktest.Titled("Fix crash"),
				tasktest.Prioritised(1),
				tasktest.OfType("bug"),
			),
		}
		dir, _ := setupTickProjectWithTasks(t, tasks)

		stdout, stderr, exitCode := runTick(t, dir, "--pretty", "list", "--type", "chore")
		if exitCode != 0 {
			t.Fatalf("tick --pretty list --type chore exit code = %d, want 0; stderr = %q", exitCode, stderr)
		}

		expected := "No tasks found.\n"
		if stdout != expected {
			t.Errorf("stdout = %q, want %q", stdout, expected)
		}
	})

	t.Run("it filters ready tasks by --type", func(t *testing.T) {
		tasks := []task.Task{
			tasktest.New("tick-feat11", tasktest.Titled("Feature ready"), tasktest.OfType("feature")),
			tasktest.New(
				"tick-bug111",
				tasktest.Titled("Bug ready"),
				tasktest.OfType("bug"),
				tasktest.CreatedAt(now.Add(time.Second)),
			),
		}
		dir, _ := setupTickProjectWithTasks(t, tasks)

		stdout, stderr, exitCode := runTick(t, dir, "--pretty", "ready", "--type", "feature")
		if exitCode != 0 {
			t.Fatalf("tick --pretty ready --type feature exit code = %d, want 0; stderr = %q", exitCode, stderr)
		}

		if !strings.Contains(stdout, "tick-feat11") {
			t.Errorf("tick --pretty ready --type feature stdout = %q, want feature task to appear in ready with --type feature", stdout)
		}
		if strings.Contains(stdout, "tick-bug111") {
			t.Errorf("tick --pretty ready --type feature stdout = %q, want bug task to not appear in ready with --type feature", stdout)
		}
	})

	t.Run("it filters blocked tasks by --type", func(t *testing.T) {
		tasks := []task.Task{
			tasktest.New("tick-blk000", tasktest.Titled("Blocker")),
			tasktest.New(
				"tick-chore1",
				tasktest.Titled("Chore blocked"),
				tasktest.OfType("chore"),
				tasktest.BlockedBy("tick-blk000"),
				tasktest.CreatedAt(now.Add(time.Second)),
			),
			tasktest.New(
				"tick-feat11",
				tasktest.Titled("Feature blocked"),
				tasktest.OfType("feature"),
				tasktest.BlockedBy("tick-blk000"),
				tasktest.CreatedAt(now.Add(2*time.Second)),
			),
		}
		dir, _ := setupTickProjectWithTasks(t, tasks)

		stdout, stderr, exitCode := runTick(t, dir, "--pretty", "blocked", "--type", "chore")
		if exitCode != 0 {
			t.Fatalf("tick --pretty blocked --type chore exit code = %d, want 0; stderr = %q", exitCode, stderr)
		}

		if !strings.Contains(stdout, "tick-chore1") {
			t.Errorf("tick --pretty blocked --type chore stdout = %q, want chore task to appear in blocked with --type chore", stdout)
		}
		if strings.Contains(stdout, "tick-feat11") {
			t.Errorf("tick --pretty blocked --type chore stdout = %q, want feature task to not appear in blocked with --type chore", stdout)
		}
	})

	t.Run("it combines --type with --status filter", func(t *testing.T) {
		tasks := []task.Task{
			tasktest.New("tick-bug111", tasktest.Titled("Bug open"), tasktest.OfType("bug")),
			tasktest.New(
				"tick-bug222",
				tasktest.Titled("Bug in progress"),
				tasktest.InProgress(),
				tasktest.OfType("bug"),
				tasktest.CreatedAt(now.Add(time.Second)),
			),
			tasktest.New(
				"tick-feat11",
				tasktest.Titled("Feature open"),
				tasktest.OfType("feature"),
				tasktest.CreatedAt(now.Add(2*time.Second)),
			),
		}
		dir, _ := setupTickProjectWithTasks(t, tasks)

		stdout, stderr, exitCode := runTick(t, dir, "--pretty", "list", "--type", "bug", "--status", "open")
		if exitCode != 0 {
			t.Fatalf("tick --pretty list --type bug --status open exit code = %d, want 0; stderr = %q", exitCode, stderr)
		}

		if !strings.Contains(stdout, "tick-bug111") {
			t.Errorf("tick --pretty list --type bug --status open stdout = %q, want open bug task to appear with --type bug --status open", stdout)
		}
		if strings.Contains(stdout, "tick-bug222") {
			t.Errorf("tick --pretty list --type bug --status open stdout = %q, want in_progress bug to not appear with --status open", stdout)
		}
		if strings.Contains(stdout, "tick-feat11") {
			t.Errorf("tick --pretty list --type bug --status open stdout = %q, want feature task to not appear with --type bug", stdout)
		}
	})

	t.Run("it combines --type with --priority filter", func(t *testing.T) {
		tasks := []task.Task{
			tasktest.New("tick-bug111", tasktest.Titled("Bug p1"), tasktest.Prioritised(1), tasktest.OfType("bug")),
			tasktest.New(
				"tick-bug222",
				tasktest.Titled("Bug p2"),
				tasktest.OfType("bug"),
				tasktest.CreatedAt(now.Add(time.Second)),
			),
			tasktest.New(
				"tick-feat11",
				tasktest.Titled("Feature p1"),
				tasktest.Prioritised(1),
				tasktest.OfType("feature"),
				tasktest.CreatedAt(now.Add(2*time.Second)),
			),
		}
		dir, _ := setupTickProjectWithTasks(t, tasks)

		stdout, stderr, exitCode := runTick(t, dir, "--pretty", "list", "--type", "bug", "--priority", "1")
		if exitCode != 0 {
			t.Fatalf("tick --pretty list --type bug --priority 1 exit code = %d, want 0; stderr = %q", exitCode, stderr)
		}

		if !strings.Contains(stdout, "tick-bug111") {
			t.Errorf("tick --pretty list --type bug --priority 1 stdout = %q, want bug priority 1 task to appear with --type bug --priority 1", stdout)
		}
		if strings.Contains(stdout, "tick-bug222") {
			t.Errorf("tick --pretty list --type bug --priority 1 stdout = %q, want bug priority 2 task to not appear with --priority 1", stdout)
		}
		if strings.Contains(stdout, "tick-feat11") {
			t.Errorf("tick --pretty list --type bug --priority 1 stdout = %q, want feature task to not appear with --type bug", stdout)
		}
	})

	t.Run("it returns all tasks when --type not specified", func(t *testing.T) {
		tasks := []task.Task{
			tasktest.New("tick-bug111", tasktest.Titled("Bug task"), tasktest.Prioritised(1), tasktest.OfType("bug")),
			tasktest.New(
				"tick-feat11",
				tasktest.Titled("Feature task"),
				tasktest.OfType("feature"),
				tasktest.CreatedAt(now.Add(time.Second)),
			),
			tasktest.New(
				"tick-notype",
				tasktest.Titled("No type task"),
				tasktest.Prioritised(3),
				tasktest.CreatedAt(now.Add(2*time.Second)),
			),
		}
		dir, _ := setupTickProjectWithTasks(t, tasks)

		stdout, stderr, exitCode := runTick(t, dir, "--pretty", "list")
		if exitCode != 0 {
			t.Fatalf("tick --pretty list exit code = %d, want 0; stderr = %q", exitCode, stderr)
		}

		if !strings.Contains(stdout, "tick-bug111") {
			t.Errorf("tick --pretty list stdout = %q, want bug task to appear with no --type filter", stdout)
		}
		if !strings.Contains(stdout, "tick-feat11") {
			t.Errorf("tick --pretty list stdout = %q, want feature task to appear with no --type filter", stdout)
		}
		if !strings.Contains(stdout, "tick-notype") {
			t.Errorf("tick --pretty list stdout = %q, want untyped task to appear with no --type filter", stdout)
		}
	})

	t.Run("it errors when --type flag has no value", func(t *testing.T) {
		dir, _ := setupTickProject(t)

		_, stderr, exitCode := runTick(t, dir, "list", "--type")
		if exitCode != 2 {
			t.Fatalf("tick list --type exit code = %d, want 2", exitCode)
		}

		if want := "Error: --type requires a value\nRun tick help list for usage.\n"; stderr != want {
			t.Errorf("tick list --type stderr = %q, want %q", stderr, want)
		}
	})

	t.Run("it limits list results with --count", func(t *testing.T) {
		tasks := []task.Task{
			tasktest.New("tick-aaa111", tasktest.Titled("Task 1"), tasktest.Prioritised(1)),
			tasktest.New("tick-bbb222", tasktest.Titled("Task 2"), tasktest.CreatedAt(now.Add(time.Second))),
			tasktest.New(
				"tick-ccc333",
				tasktest.Titled("Task 3"),
				tasktest.Prioritised(3),
				tasktest.CreatedAt(now.Add(2*time.Second)),
			),
		}
		dir, _ := setupTickProjectWithTasks(t, tasks)

		stdout, stderr, exitCode := runTick(t, dir, "--pretty", "list", "--count", "2")
		if exitCode != 0 {
			t.Fatalf("tick --pretty list --count 2 exit code = %d, want 0; stderr = %q", exitCode, stderr)
		}

		lines := strings.Split(strings.TrimRight(stdout, "\n"), "\n")
		// header + 2 data rows
		if len(lines) != 3 {
			t.Fatalf("len(lines) = %d, want 3 lines (header + 2 tasks): %q", len(lines), stdout)
		}
		if !strings.HasPrefix(lines[1], "tick-aaa111") {
			t.Errorf("row 1 = %q, want it to start with tick-aaa111", lines[1])
		}
		if !strings.HasPrefix(lines[2], "tick-bbb222") {
			t.Errorf("row 2 = %q, want it to start with tick-bbb222", lines[2])
		}
	})

	t.Run("it returns all tasks when --count exceeds result set size", func(t *testing.T) {
		tasks := []task.Task{
			tasktest.New("tick-aaa111", tasktest.Titled("Task 1"), tasktest.Prioritised(1)),
			tasktest.New("tick-bbb222", tasktest.Titled("Task 2"), tasktest.CreatedAt(now.Add(time.Second))),
			tasktest.New(
				"tick-ccc333",
				tasktest.Titled("Task 3"),
				tasktest.Prioritised(3),
				tasktest.CreatedAt(now.Add(2*time.Second)),
			),
		}
		dir, _ := setupTickProjectWithTasks(t, tasks)

		stdout, stderr, exitCode := runTick(t, dir, "--pretty", "list", "--count", "100")
		if exitCode != 0 {
			t.Fatalf("tick --pretty list --count 100 exit code = %d, want 0; stderr = %q", exitCode, stderr)
		}

		lines := strings.Split(strings.TrimRight(stdout, "\n"), "\n")
		// header + 3 data rows
		if len(lines) != 4 {
			t.Fatalf("len(lines) = %d, want 4 lines (header + 3 tasks): %q", len(lines), stdout)
		}
	})

	t.Run("it errors on --count 0", func(t *testing.T) {
		dir, _ := setupTickProject(t)

		_, stderr, exitCode := runTick(t, dir, "list", "--count", "0")
		if exitCode != 2 {
			t.Fatalf("tick list --count 0 exit code = %d, want 2", exitCode)
		}

		if want := "Error: invalid count \"0\": must be an integer of 1 or more\n"; stderr != want {
			t.Errorf("tick list --count 0 stderr = %q, want %q", stderr, want)
		}
	})

	t.Run("it errors on --count negative", func(t *testing.T) {
		dir, _ := setupTickProject(t)

		_, stderr, exitCode := runTick(t, dir, "list", "--count", "-1")
		if exitCode != 2 {
			t.Fatalf("tick list --count -1 exit code = %d, want 2", exitCode)
		}

		if want := "Error: invalid count \"-1\": must be an integer of 1 or more\n"; stderr != want {
			t.Errorf("tick list --count -1 stderr = %q, want %q", stderr, want)
		}
	})

	t.Run("it errors on --count non-integer", func(t *testing.T) {
		dir, _ := setupTickProject(t)

		_, stderr, exitCode := runTick(t, dir, "list", "--count", "abc")
		if exitCode != 2 {
			t.Fatalf("tick list --count abc exit code = %d, want 2", exitCode)
		}

		if want := "Error: invalid count \"abc\": must be an integer of 1 or more\n"; stderr != want {
			t.Errorf("tick list --count abc stderr = %q, want %q", stderr, want)
		}
	})

	t.Run("it errors on --count without value", func(t *testing.T) {
		dir, _ := setupTickProject(t)

		_, stderr, exitCode := runTick(t, dir, "list", "--count")
		if exitCode != 2 {
			t.Fatalf("tick list --count exit code = %d, want 2", exitCode)
		}

		if want := "Error: --count requires a value\nRun tick help list for usage.\n"; stderr != want {
			t.Errorf("tick list --count stderr = %q, want %q", stderr, want)
		}
	})

	t.Run("it limits ready results with --count", func(t *testing.T) {
		tasks := []task.Task{
			tasktest.New("tick-aaa111", tasktest.Titled("Ready 1"), tasktest.Prioritised(1)),
			tasktest.New("tick-bbb222", tasktest.Titled("Ready 2"), tasktest.CreatedAt(now.Add(time.Second))),
			tasktest.New(
				"tick-ccc333",
				tasktest.Titled("Ready 3"),
				tasktest.Prioritised(3),
				tasktest.CreatedAt(now.Add(2*time.Second)),
			),
		}
		dir, _ := setupTickProjectWithTasks(t, tasks)

		stdout, stderr, exitCode := runTick(t, dir, "--pretty", "ready", "--count", "2")
		if exitCode != 0 {
			t.Fatalf("tick --pretty ready --count 2 exit code = %d, want 0; stderr = %q", exitCode, stderr)
		}

		lines := strings.Split(strings.TrimRight(stdout, "\n"), "\n")
		if len(lines) != 3 {
			t.Fatalf("len(lines) = %d, want 3 lines (header + 2 tasks): %q", len(lines), stdout)
		}
	})

	t.Run("it limits blocked results with --count", func(t *testing.T) {
		tasks := []task.Task{
			tasktest.New("tick-blk000", tasktest.Titled("Blocker")),
			tasktest.New(
				"tick-aaa111",
				tasktest.Titled("Blocked 1"),
				tasktest.Prioritised(1),
				tasktest.BlockedBy("tick-blk000"),
				tasktest.CreatedAt(now.Add(time.Second)),
			),
			tasktest.New(
				"tick-bbb222",
				tasktest.Titled("Blocked 2"),
				tasktest.BlockedBy("tick-blk000"),
				tasktest.CreatedAt(now.Add(2*time.Second)),
			),
			tasktest.New(
				"tick-ccc333",
				tasktest.Titled("Blocked 3"),
				tasktest.Prioritised(3),
				tasktest.BlockedBy("tick-blk000"),
				tasktest.CreatedAt(now.Add(3*time.Second)),
			),
		}
		dir, _ := setupTickProjectWithTasks(t, tasks)

		stdout, stderr, exitCode := runTick(t, dir, "--pretty", "blocked", "--count", "2")
		if exitCode != 0 {
			t.Fatalf("tick --pretty blocked --count 2 exit code = %d, want 0; stderr = %q", exitCode, stderr)
		}

		lines := strings.Split(strings.TrimRight(stdout, "\n"), "\n")
		if len(lines) != 3 {
			t.Fatalf("len(lines) = %d, want 3 lines (header + 2 tasks): %q", len(lines), stdout)
		}
	})

	t.Run("it combines --count with --type filter", func(t *testing.T) {
		tasks := []task.Task{
			tasktest.New("tick-bug111", tasktest.Titled("Bug 1"), tasktest.Prioritised(1), tasktest.OfType("bug")),
			tasktest.New(
				"tick-bug222",
				tasktest.Titled("Bug 2"),
				tasktest.OfType("bug"),
				tasktest.CreatedAt(now.Add(time.Second)),
			),
			tasktest.New(
				"tick-bug333",
				tasktest.Titled("Bug 3"),
				tasktest.Prioritised(3),
				tasktest.OfType("bug"),
				tasktest.CreatedAt(now.Add(2*time.Second)),
			),
			tasktest.New(
				"tick-feat11",
				tasktest.Titled("Feature 1"),
				tasktest.Prioritised(1),
				tasktest.OfType("feature"),
				tasktest.CreatedAt(now.Add(3*time.Second)),
			),
		}
		dir, _ := setupTickProjectWithTasks(t, tasks)

		stdout, stderr, exitCode := runTick(t, dir, "--pretty", "list", "--type", "bug", "--count", "2")
		if exitCode != 0 {
			t.Fatalf("tick --pretty list --type bug --count 2 exit code = %d, want 0; stderr = %q", exitCode, stderr)
		}

		lines := strings.Split(strings.TrimRight(stdout, "\n"), "\n")
		// header + 2 bug tasks
		if len(lines) != 3 {
			t.Fatalf("len(lines) = %d, want 3 lines (header + 2 bug tasks): %q", len(lines), stdout)
		}
		if !strings.HasPrefix(lines[1], "tick-bug111") {
			t.Errorf("row 1 = %q, want it to start with tick-bug111", lines[1])
		}
		if !strings.HasPrefix(lines[2], "tick-bug222") {
			t.Errorf("row 2 = %q, want it to start with tick-bug222", lines[2])
		}
		if strings.Contains(stdout, "tick-feat11") {
			t.Errorf("tick --pretty list --type bug --count 2 stdout = %q, want feature task to not appear with --type bug", stdout)
		}
	})

	t.Run("it returns all results when --count not specified", func(t *testing.T) {
		tasks := []task.Task{
			tasktest.New("tick-aaa111", tasktest.Titled("Task 1"), tasktest.Prioritised(1)),
			tasktest.New("tick-bbb222", tasktest.Titled("Task 2"), tasktest.CreatedAt(now.Add(time.Second))),
			tasktest.New(
				"tick-ccc333",
				tasktest.Titled("Task 3"),
				tasktest.Prioritised(3),
				tasktest.CreatedAt(now.Add(2*time.Second)),
			),
		}
		dir, _ := setupTickProjectWithTasks(t, tasks)

		stdout, stderr, exitCode := runTick(t, dir, "--pretty", "list")
		if exitCode != 0 {
			t.Fatalf("tick --pretty list exit code = %d, want 0; stderr = %q", exitCode, stderr)
		}

		lines := strings.Split(strings.TrimRight(stdout, "\n"), "\n")
		// header + 3 data rows
		if len(lines) != 4 {
			t.Fatalf("len(lines) = %d, want 4 lines (header + 3 tasks): %q", len(lines), stdout)
		}
	})
}
