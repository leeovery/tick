package cli

import (
	"strings"
	"testing"
	"time"

	"github.com/leeovery/tick/internal/task"
	"github.com/leeovery/tick/internal/task/tasktest"
)

func TestParentScope(t *testing.T) {
	now := tasktest.Built

	t.Run("it returns all descendants of parent (direct children)", func(t *testing.T) {
		tasks := []task.Task{
			tasktest.New("tick-parent", tasktest.Titled("Parent task")),
			tasktest.New(
				"tick-ch1111",
				tasktest.Titled("Child one"),
				tasktest.ChildOf("tick-parent"),
				tasktest.CreatedAt(now.Add(time.Second)),
			),
			tasktest.New(
				"tick-ch2222",
				tasktest.Titled("Child two"),
				tasktest.ChildOf("tick-parent"),
				tasktest.CreatedAt(now.Add(2*time.Second)),
			),
			tasktest.New("tick-other1", tasktest.Titled("Unrelated"), tasktest.CreatedAt(now.Add(3*time.Second))),
		}
		dir, _ := setupTickProjectWithTasks(t, tasks)

		stdout, stderr, exitCode := runTick(t, dir, "--pretty", "list", "--parent", "tick-parent")
		if exitCode != 0 {
			t.Fatalf("tick --pretty list --parent tick-parent exit code = %d, want 0; stderr = %q", exitCode, stderr)
		}

		if !strings.Contains(stdout, "tick-ch1111") {
			t.Errorf("tick --pretty list --parent tick-parent stdout = %q, want child one to appear in parent-scoped list", stdout)
		}
		if !strings.Contains(stdout, "tick-ch2222") {
			t.Errorf("tick --pretty list --parent tick-parent stdout = %q, want child two to appear in parent-scoped list", stdout)
		}
		if strings.Contains(stdout, "tick-other1") {
			t.Errorf("tick --pretty list --parent tick-parent stdout = %q, want unrelated task to not appear in parent-scoped list", stdout)
		}
	})

	t.Run("it returns all descendants recursively (3+ levels deep)", func(t *testing.T) {
		tasks := []task.Task{
			tasktest.New("tick-root01", tasktest.Titled("Root")),
			tasktest.New(
				"tick-lvl1a1",
				tasktest.Titled("Level 1a"),
				tasktest.ChildOf("tick-root01"),
				tasktest.CreatedAt(now.Add(time.Second)),
			),
			tasktest.New(
				"tick-lvl2a1",
				tasktest.Titled("Level 2a"),
				tasktest.ChildOf("tick-lvl1a1"),
				tasktest.CreatedAt(now.Add(2*time.Second)),
			),
			tasktest.New(
				"tick-lvl3a1",
				tasktest.Titled("Level 3a"),
				tasktest.ChildOf("tick-lvl2a1"),
				tasktest.CreatedAt(now.Add(3*time.Second)),
			),
		}
		dir, _ := setupTickProjectWithTasks(t, tasks)

		stdout, stderr, exitCode := runTick(t, dir, "--pretty", "list", "--parent", "tick-root01")
		if exitCode != 0 {
			t.Fatalf("tick --pretty list --parent tick-root01 exit code = %d, want 0; stderr = %q", exitCode, stderr)
		}

		if !strings.Contains(stdout, "tick-lvl1a1") {
			t.Errorf("tick --pretty list --parent tick-root01 stdout = %q, want level 1 descendant to appear", stdout)
		}
		if !strings.Contains(stdout, "tick-lvl2a1") {
			t.Errorf("tick --pretty list --parent tick-root01 stdout = %q, want level 2 descendant to appear", stdout)
		}
		if !strings.Contains(stdout, "tick-lvl3a1") {
			t.Errorf("tick --pretty list --parent tick-root01 stdout = %q, want level 3 descendant to appear", stdout)
		}
	})

	t.Run("it excludes parent task itself from results", func(t *testing.T) {
		tasks := []task.Task{
			tasktest.New("tick-parent", tasktest.Titled("Parent task")),
			tasktest.New(
				"tick-ch1111",
				tasktest.Titled("Child one"),
				tasktest.ChildOf("tick-parent"),
				tasktest.CreatedAt(now.Add(time.Second)),
			),
		}
		dir, _ := setupTickProjectWithTasks(t, tasks)

		stdout, stderr, exitCode := runTick(t, dir, "--pretty", "list", "--parent", "tick-parent")
		if exitCode != 0 {
			t.Fatalf("tick --pretty list --parent tick-parent exit code = %d, want 0; stderr = %q", exitCode, stderr)
		}

		lines := strings.SplitSeq(strings.TrimRight(stdout, "\n"), "\n")
		for line := range lines {
			if strings.HasPrefix(line, "tick-parent") {
				t.Errorf("line = %q, want parent task itself to not appear in parent-scoped results", line)
			}
		}
	})

	t.Run("it returns empty result when parent has no descendants", func(t *testing.T) {
		tasks := []task.Task{
			tasktest.New("tick-lonely", tasktest.Titled("Lonely parent")),
		}
		dir, _ := setupTickProjectWithTasks(t, tasks)

		stdout, stderr, exitCode := runTick(t, dir, "--pretty", "list", "--parent", "tick-lonely")
		if exitCode != 0 {
			t.Fatalf("tick --pretty list --parent tick-lonely exit code = %d, want 0; stderr = %q", exitCode, stderr)
		}

		expected := "No tasks found.\n"
		if stdout != expected {
			t.Errorf("stdout = %q, want %q", stdout, expected)
		}
	})

	t.Run("it errors with task not found for non-existent parent ID", func(t *testing.T) {
		dir, _ := setupTickProject(t)

		_, stderr, exitCode := runTick(t, dir, "list", "--parent", "tick-nope01")
		if exitCode != 1 {
			t.Fatalf("tick list --parent tick-nope01 exit code = %d, want 1", exitCode)
		}

		if want := "Error: task \"tick-nope01\" not found\n"; stderr != want {
			t.Errorf("tick list --parent tick-nope01 stderr = %q, want %q", stderr, want)
		}
	})

	t.Run("it returns only ready tasks within parent scope with tick ready --parent", func(t *testing.T) {
		tasks := []task.Task{
			tasktest.New("tick-parent", tasktest.Titled("Parent")),
			// ch1 is open, no blockers, no children => ready
			tasktest.New(
				"tick-ch1111",
				tasktest.Titled("Ready child"),
				tasktest.ChildOf("tick-parent"),
				tasktest.CreatedAt(now.Add(time.Second)),
			),
			// ch2 is open, blocked by blk => NOT ready
			tasktest.New("tick-blk001", tasktest.Titled("Blocker"), tasktest.CreatedAt(now.Add(2*time.Second))),
			tasktest.New(
				"tick-ch2222",
				tasktest.Titled("Blocked child"),
				tasktest.ChildOf("tick-parent"),
				tasktest.BlockedBy("tick-blk001"),
				tasktest.CreatedAt(now.Add(3*time.Second)),
			),
			// An outside ready task that should not appear
			tasktest.New("tick-out001", tasktest.Titled("Outside ready"), tasktest.CreatedAt(now.Add(4*time.Second))),
		}
		dir, _ := setupTickProjectWithTasks(t, tasks)

		stdout, stderr, exitCode := runTick(t, dir, "--pretty", "ready", "--parent", "tick-parent")
		if exitCode != 0 {
			t.Fatalf("tick --pretty ready --parent tick-parent exit code = %d, want 0; stderr = %q", exitCode, stderr)
		}

		if !strings.Contains(stdout, "tick-ch1111") {
			t.Errorf("tick --pretty ready --parent tick-parent stdout = %q, want ready child within parent scope to appear", stdout)
		}
		if strings.Contains(stdout, "tick-ch2222") {
			t.Errorf("tick --pretty ready --parent tick-parent stdout = %q, want blocked child to not appear in ready", stdout)
		}
		if strings.Contains(stdout, "tick-out001") {
			t.Errorf("tick --pretty ready --parent tick-parent stdout = %q, want outside task to not appear in parent-scoped ready", stdout)
		}
	})

	t.Run("it returns only blocked tasks within parent scope with tick blocked --parent", func(t *testing.T) {
		tasks := []task.Task{
			tasktest.New("tick-parent", tasktest.Titled("Parent")),
			// ch1 is open, blocked => blocked
			tasktest.New("tick-blk001", tasktest.Titled("Blocker"), tasktest.CreatedAt(now.Add(time.Second))),
			tasktest.New(
				"tick-ch1111",
				tasktest.Titled("Blocked child"),
				tasktest.ChildOf("tick-parent"),
				tasktest.BlockedBy("tick-blk001"),
				tasktest.CreatedAt(now.Add(2*time.Second)),
			),
			// ch2 is open, ready
			tasktest.New(
				"tick-ch2222",
				tasktest.Titled("Ready child"),
				tasktest.ChildOf("tick-parent"),
				tasktest.CreatedAt(now.Add(3*time.Second)),
			),
			// An outside blocked task that should not appear
			tasktest.New(
				"tick-out001",
				tasktest.Titled("Outside blocked"),
				tasktest.BlockedBy("tick-blk001"),
				tasktest.CreatedAt(now.Add(4*time.Second)),
			),
		}
		dir, _ := setupTickProjectWithTasks(t, tasks)

		stdout, stderr, exitCode := runTick(t, dir, "--pretty", "blocked", "--parent", "tick-parent")
		if exitCode != 0 {
			t.Fatalf("tick --pretty blocked --parent tick-parent exit code = %d, want 0; stderr = %q", exitCode, stderr)
		}

		if !strings.Contains(stdout, "tick-ch1111") {
			t.Errorf("tick --pretty blocked --parent tick-parent stdout = %q, want blocked child within parent scope to appear", stdout)
		}
		if strings.Contains(stdout, "tick-ch2222") {
			t.Errorf("tick --pretty blocked --parent tick-parent stdout = %q, want ready child to not appear in blocked", stdout)
		}
		if strings.Contains(stdout, "tick-out001") {
			t.Errorf("tick --pretty blocked --parent tick-parent stdout = %q, want outside task to not appear in parent-scoped blocked", stdout)
		}
	})

	t.Run("it combines --parent with --status filter", func(t *testing.T) {
		tasks := []task.Task{
			tasktest.New("tick-parent", tasktest.Titled("Parent")),
			tasktest.New(
				"tick-ch1111",
				tasktest.Titled("Open child"),
				tasktest.ChildOf("tick-parent"),
				tasktest.CreatedAt(now.Add(time.Second)),
			),
			tasktest.New(
				"tick-ch2222",
				tasktest.Titled("Done child"),
				tasktest.Done(),
				tasktest.ChildOf("tick-parent"),
				tasktest.CreatedAt(now.Add(2*time.Second)),
			),
		}
		dir, _ := setupTickProjectWithTasks(t, tasks)

		stdout, stderr, exitCode := runTick(t, dir, "--pretty", "list", "--parent", "tick-parent", "--status", "done")
		if exitCode != 0 {
			t.Fatalf("tick --pretty list --parent tick-parent --status done exit code = %d, want 0; stderr = %q", exitCode, stderr)
		}

		if !strings.Contains(stdout, "tick-ch2222") {
			t.Errorf("tick --pretty list --parent tick-parent --status done stdout = %q, want done child to appear with --parent + --status done", stdout)
		}
		if strings.Contains(stdout, "tick-ch1111") {
			t.Errorf("tick --pretty list --parent tick-parent --status done stdout = %q, want open child to not appear with --status done", stdout)
		}
	})

	t.Run("it combines --parent with --priority filter", func(t *testing.T) {
		tasks := []task.Task{
			tasktest.New("tick-parent", tasktest.Titled("Parent")),
			tasktest.New(
				"tick-ch1111",
				tasktest.Titled("P1 child"),
				tasktest.Prioritised(1),
				tasktest.ChildOf("tick-parent"),
				tasktest.CreatedAt(now.Add(time.Second)),
			),
			tasktest.New(
				"tick-ch2222",
				tasktest.Titled("P3 child"),
				tasktest.Prioritised(3),
				tasktest.ChildOf("tick-parent"),
				tasktest.CreatedAt(now.Add(2*time.Second)),
			),
		}
		dir, _ := setupTickProjectWithTasks(t, tasks)

		stdout, stderr, exitCode := runTick(t, dir, "--pretty", "list", "--parent", "tick-parent", "--priority", "1")
		if exitCode != 0 {
			t.Fatalf("tick --pretty list --parent tick-parent --priority 1 exit code = %d, want 0; stderr = %q", exitCode, stderr)
		}

		if !strings.Contains(stdout, "tick-ch1111") {
			t.Errorf("tick --pretty list --parent tick-parent --priority 1 stdout = %q, want p1 child to appear with --parent + --priority 1", stdout)
		}
		if strings.Contains(stdout, "tick-ch2222") {
			t.Errorf("tick --pretty list --parent tick-parent --priority 1 stdout = %q, want p3 child to not appear with --priority 1", stdout)
		}
	})

	t.Run("it combines --parent with --ready and --priority", func(t *testing.T) {
		tasks := []task.Task{
			tasktest.New("tick-parent", tasktest.Titled("Parent")),
			tasktest.New(
				"tick-ch1111",
				tasktest.Titled("Ready p1 child"),
				tasktest.Prioritised(1),
				tasktest.ChildOf("tick-parent"),
				tasktest.CreatedAt(now.Add(time.Second)),
			),
			tasktest.New(
				"tick-ch2222",
				tasktest.Titled("Ready p3 child"),
				tasktest.Prioritised(3),
				tasktest.ChildOf("tick-parent"),
				tasktest.CreatedAt(now.Add(2*time.Second)),
			),
			tasktest.New("tick-blk001", tasktest.Titled("Blocker"), tasktest.CreatedAt(now.Add(3*time.Second))),
			tasktest.New(
				"tick-ch3333",
				tasktest.Titled("Blocked p1 child"),
				tasktest.Prioritised(1),
				tasktest.ChildOf("tick-parent"),
				tasktest.BlockedBy("tick-blk001"),
				tasktest.CreatedAt(now.Add(4*time.Second)),
			),
		}
		dir, _ := setupTickProjectWithTasks(t, tasks)

		stdout, stderr, exitCode := runTick(t, dir, "--pretty", "list", "--parent", "tick-parent", "--ready", "--priority", "1")
		if exitCode != 0 {
			t.Fatalf("tick --pretty list --parent tick-parent --ready --priority 1 exit code = %d, want 0; stderr = %q", exitCode, stderr)
		}

		if !strings.Contains(stdout, "tick-ch1111") {
			t.Errorf("tick --pretty list --parent tick-parent --ready --priority 1 stdout = %q, want ready p1 child to appear", stdout)
		}
		if strings.Contains(stdout, "tick-ch2222") {
			t.Errorf("tick --pretty list --parent tick-parent --ready --priority 1 stdout = %q, want ready p3 child to not appear (wrong priority)", stdout)
		}
		if strings.Contains(stdout, "tick-ch3333") {
			t.Errorf("tick --pretty list --parent tick-parent --ready --priority 1 stdout = %q, want blocked p1 child to not appear (not ready)", stdout)
		}
	})

	t.Run("it combines --parent with --blocked and --status", func(t *testing.T) {
		// This is a bit unusual (blocked implies open status), so --blocked + --status open
		// should work. --blocked + --status done is contradictory => empty.
		tasks := []task.Task{
			tasktest.New("tick-parent", tasktest.Titled("Parent")),
			tasktest.New("tick-blk001", tasktest.Titled("Blocker"), tasktest.CreatedAt(now.Add(time.Second))),
			tasktest.New(
				"tick-ch1111",
				tasktest.Titled("Blocked child"),
				tasktest.ChildOf("tick-parent"),
				tasktest.BlockedBy("tick-blk001"),
				tasktest.CreatedAt(now.Add(2*time.Second)),
			),
		}
		dir, _ := setupTickProjectWithTasks(t, tasks)

		// --parent + --blocked + --status open should find blocked descendants
		stdout, stderr, exitCode := runTick(t, dir, "--pretty", "list", "--parent", "tick-parent", "--blocked", "--status", "open")
		if exitCode != 0 {
			t.Fatalf("tick --pretty list --parent tick-parent --blocked --status open exit code = %d, want 0; stderr = %q", exitCode, stderr)
		}

		if !strings.Contains(stdout, "tick-ch1111") {
			t.Errorf("tick --pretty list --parent tick-parent --blocked --status open stdout = %q, want blocked open child in parent scope to appear", stdout)
		}
	})

	t.Run("it handles case-insensitive parent ID", func(t *testing.T) {
		tasks := []task.Task{
			tasktest.New("tick-parent", tasktest.Titled("Parent")),
			tasktest.New(
				"tick-ch1111",
				tasktest.Titled("Child one"),
				tasktest.ChildOf("tick-parent"),
				tasktest.CreatedAt(now.Add(time.Second)),
			),
		}
		dir, _ := setupTickProjectWithTasks(t, tasks)

		stdout, stderr, exitCode := runTick(t, dir, "--pretty", "list", "--parent", "TICK-PARENT")
		if exitCode != 0 {
			t.Fatalf("tick --pretty list --parent TICK-PARENT exit code = %d, want 0; stderr = %q", exitCode, stderr)
		}

		if !strings.Contains(stdout, "tick-ch1111") {
			t.Errorf("tick --pretty list --parent TICK-PARENT stdout = %q, want child to appear with case-insensitive parent ID", stdout)
		}
	})

	t.Run("it excludes tasks outside the parent subtree", func(t *testing.T) {
		tasks := []task.Task{
			tasktest.New("tick-par001", tasktest.Titled("Parent A")),
			tasktest.New("tick-par002", tasktest.Titled("Parent B"), tasktest.CreatedAt(now.Add(time.Second))),
			tasktest.New(
				"tick-ch1111",
				tasktest.Titled("Child of A"),
				tasktest.ChildOf("tick-par001"),
				tasktest.CreatedAt(now.Add(2*time.Second)),
			),
			tasktest.New(
				"tick-ch2222",
				tasktest.Titled("Child of B"),
				tasktest.ChildOf("tick-par002"),
				tasktest.CreatedAt(now.Add(3*time.Second)),
			),
			tasktest.New("tick-orphan", tasktest.Titled("No parent"), tasktest.CreatedAt(now.Add(4*time.Second))),
		}
		dir, _ := setupTickProjectWithTasks(t, tasks)

		stdout, stderr, exitCode := runTick(t, dir, "--pretty", "list", "--parent", "tick-par001")
		if exitCode != 0 {
			t.Fatalf("tick --pretty list --parent tick-par001 exit code = %d, want 0; stderr = %q", exitCode, stderr)
		}

		if !strings.Contains(stdout, "tick-ch1111") {
			t.Errorf("tick --pretty list --parent tick-par001 stdout = %q, want child of A to appear", stdout)
		}
		if strings.Contains(stdout, "tick-ch2222") {
			t.Errorf("tick --pretty list --parent tick-par001 stdout = %q, want child of B to not appear in A's scope", stdout)
		}
		if strings.Contains(stdout, "tick-orphan") {
			t.Errorf("tick --pretty list --parent tick-par001 stdout = %q, want orphan task to not appear in A's scope", stdout)
		}
	})

	t.Run("it outputs IDs only with --quiet within scoped set", func(t *testing.T) {
		tasks := []task.Task{
			tasktest.New("tick-parent", tasktest.Titled("Parent")),
			tasktest.New(
				"tick-ch1111",
				tasktest.Titled("Child one"),
				tasktest.Prioritised(1),
				tasktest.ChildOf("tick-parent"),
				tasktest.CreatedAt(now.Add(time.Second)),
			),
			tasktest.New(
				"tick-ch2222",
				tasktest.Titled("Child two"),
				tasktest.ChildOf("tick-parent"),
				tasktest.CreatedAt(now.Add(2*time.Second)),
			),
			tasktest.New("tick-other1", tasktest.Titled("Outside"), tasktest.CreatedAt(now.Add(3*time.Second))),
		}
		dir, _ := setupTickProjectWithTasks(t, tasks)

		stdout, stderr, exitCode := runTick(t, dir, "list", "--quiet", "--parent", "tick-parent")
		if exitCode != 0 {
			t.Fatalf("tick list --quiet --parent tick-parent exit code = %d, want 0; stderr = %q", exitCode, stderr)
		}

		expected := "tick-ch1111\ntick-ch2222\n"
		if stdout != expected {
			t.Errorf("stdout = %q, want %q", stdout, expected)
		}
	})

	t.Run("it resolves partial parent ID and returns children", func(t *testing.T) {
		tasks := []task.Task{
			tasktest.New("tick-a3f1b2", tasktest.Titled("Parent task")),
			tasktest.New(
				"tick-ch1111",
				tasktest.Titled("Child one"),
				tasktest.ChildOf("tick-a3f1b2"),
				tasktest.CreatedAt(now.Add(time.Second)),
			),
			tasktest.New(
				"tick-ch2222",
				tasktest.Titled("Child two"),
				tasktest.ChildOf("tick-a3f1b2"),
				tasktest.CreatedAt(now.Add(2*time.Second)),
			),
			tasktest.New("tick-other1", tasktest.Titled("Unrelated"), tasktest.CreatedAt(now.Add(3*time.Second))),
		}
		dir, _ := setupTickProjectWithTasks(t, tasks)

		stdout, stderr, exitCode := runTick(t, dir, "--pretty", "list", "--parent", "a3f")
		if exitCode != 0 {
			t.Fatalf("tick --pretty list --parent a3f exit code = %d, want 0; stderr = %q", exitCode, stderr)
		}

		if !strings.Contains(stdout, "tick-ch1111") {
			t.Errorf("tick --pretty list --parent a3f stdout = %q, want child one to appear in parent-scoped list with partial ID", stdout)
		}
		if !strings.Contains(stdout, "tick-ch2222") {
			t.Errorf("tick --pretty list --parent a3f stdout = %q, want child two to appear in parent-scoped list with partial ID", stdout)
		}
		if strings.Contains(stdout, "tick-other1") {
			t.Errorf("tick --pretty list --parent a3f stdout = %q, want unrelated task to not appear in parent-scoped list", stdout)
		}
	})

	t.Run("it errors with ambiguous partial parent ID", func(t *testing.T) {
		tasks := []task.Task{
			tasktest.New("tick-a3f1b2", tasktest.Titled("Parent A")),
			tasktest.New("tick-a3f1b3", tasktest.Titled("Parent B"), tasktest.CreatedAt(now.Add(time.Second))),
			tasktest.New(
				"tick-ch1111",
				tasktest.Titled("Child of A"),
				tasktest.ChildOf("tick-a3f1b2"),
				tasktest.CreatedAt(now.Add(2*time.Second)),
			),
		}
		dir, _ := setupTickProjectWithTasks(t, tasks)

		_, stderr, exitCode := runTick(t, dir, "list", "--parent", "a3f")
		if exitCode != 1 {
			t.Fatalf("tick list --parent a3f exit code = %d, want 1", exitCode)
		}

		if want := "Error: ambiguous ID \"a3f\" matches: tick-a3f1b2, tick-a3f1b3\n"; stderr != want {
			t.Errorf("tick list --parent a3f stderr = %q, want %q", stderr, want)
		}
	})

	t.Run("it errors with not found for non-matching partial parent ID", func(t *testing.T) {
		tasks := []task.Task{
			tasktest.New("tick-a3f1b2", tasktest.Titled("Some task")),
		}
		dir, _ := setupTickProjectWithTasks(t, tasks)

		_, stderr, exitCode := runTick(t, dir, "list", "--parent", "zzz")
		if exitCode != 1 {
			t.Fatalf("tick list --parent zzz exit code = %d, want 1", exitCode)
		}

		if want := "Error: task \"zzz\" not found\n"; stderr != want {
			t.Errorf("tick list --parent zzz stderr = %q, want %q", stderr, want)
		}
	})

	t.Run("it returns No tasks found when descendants exist but none match filters", func(t *testing.T) {
		tasks := []task.Task{
			tasktest.New("tick-parent", tasktest.Titled("Parent")),
			tasktest.New(
				"tick-ch1111",
				tasktest.Titled("Open child"),
				tasktest.ChildOf("tick-parent"),
				tasktest.CreatedAt(now.Add(time.Second)),
			),
			tasktest.New(
				"tick-ch2222",
				tasktest.Titled("Done child"),
				tasktest.Done(),
				tasktest.ChildOf("tick-parent"),
				tasktest.CreatedAt(now.Add(2*time.Second)),
			),
		}
		dir, _ := setupTickProjectWithTasks(t, tasks)

		// All descendants are open or done, none are cancelled
		stdout, stderr, exitCode := runTick(t, dir, "--pretty", "list", "--parent", "tick-parent", "--status", "cancelled")
		if exitCode != 0 {
			t.Fatalf("tick --pretty list --parent tick-parent --status cancelled exit code = %d, want 0; stderr = %q", exitCode, stderr)
		}

		expected := "No tasks found.\n"
		if stdout != expected {
			t.Errorf("stdout = %q, want %q", stdout, expected)
		}
	})
}
