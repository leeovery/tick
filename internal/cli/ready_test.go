package cli

import (
	"strings"
	"testing"
	"time"

	"github.com/leeovery/tick/internal/task"
	"github.com/leeovery/tick/internal/task/tasktest"
)

func TestReady(t *testing.T) {
	now := tasktest.Built

	t.Run("it returns open task with no blockers and no children", func(t *testing.T) {
		tasks := []task.Task{
			tasktest.New("tick-aaa111", tasktest.Titled("Simple task")),
		}
		dir, _ := setupTickProjectWithTasks(t, tasks)

		stdout, stderr, exitCode := runTick(t, dir, "--pretty", "ready")
		if exitCode != 0 {
			t.Fatalf("exit code = %d, want 0; stderr = %q", exitCode, stderr)
		}

		lines := strings.Split(strings.TrimRight(stdout, "\n"), "\n")
		if len(lines) != 2 {
			t.Fatalf("expected 2 lines (header + 1 task), got %d: %q", len(lines), stdout)
		}
		if !strings.HasPrefix(lines[1], "tick-aaa111") {
			t.Errorf("row 1 should start with tick-aaa111, got %q", lines[1])
		}
	})

	t.Run("it excludes task with open blocker", func(t *testing.T) {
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

		stdout, _, exitCode := runTick(t, dir, "--pretty", "ready")
		if exitCode != 0 {
			t.Fatalf("exit code = %d, want 0", exitCode)
		}

		lines := strings.Split(strings.TrimRight(stdout, "\n"), "\n")
		// Only the blocker task should be ready, not the dependent
		for _, line := range lines {
			if strings.HasPrefix(line, "tick-dep111") {
				t.Error("dependent task with open blocker should not appear in ready")
			}
		}
		// The blocker itself should be ready (open, no blockers, no children)
		found := false
		for _, line := range lines {
			if strings.HasPrefix(line, "tick-blk111") {
				found = true
			}
		}
		if !found {
			t.Error("blocker task (open, no deps) should appear in ready")
		}
	})

	t.Run("it excludes task with in_progress blocker", func(t *testing.T) {
		tasks := []task.Task{
			tasktest.New(
				"tick-blk111",
				tasktest.Titled("Blocker in progress"),
				tasktest.InProgress(),
			),
			tasktest.New(
				"tick-dep111",
				tasktest.Titled("Depends on in_progress"),
				tasktest.BlockedBy("tick-blk111"),
				tasktest.CreatedAt(now.Add(time.Second)),
			),
		}
		dir, _ := setupTickProjectWithTasks(t, tasks)

		stdout, _, exitCode := runTick(t, dir, "--pretty", "ready")
		if exitCode != 0 {
			t.Fatalf("exit code = %d, want 0", exitCode)
		}

		// The dependent should not be ready (blocker is in_progress)
		if strings.Contains(stdout, "tick-dep111") {
			t.Error("dependent task with in_progress blocker should not appear in ready")
		}
	})

	t.Run("it includes task when all blockers done", func(t *testing.T) {
		closedTime := now.Add(time.Hour)
		tasks := []task.Task{
			tasktest.New(
				"tick-blk111",
				tasktest.Titled("Blocker done"),
				tasktest.Done(),
				tasktest.ClosedAt(closedTime),
			),
			tasktest.New(
				"tick-dep111",
				tasktest.Titled("Unblocked"),
				tasktest.BlockedBy("tick-blk111"),
				tasktest.CreatedAt(now.Add(time.Second)),
			),
		}
		dir, _ := setupTickProjectWithTasks(t, tasks)

		stdout, _, exitCode := runTick(t, dir, "--pretty", "ready")
		if exitCode != 0 {
			t.Fatalf("exit code = %d, want 0", exitCode)
		}

		if !strings.Contains(stdout, "tick-dep111") {
			t.Error("task with all blockers done should appear in ready")
		}
	})

	t.Run("it includes task when all blockers cancelled", func(t *testing.T) {
		closedTime := now.Add(time.Hour)
		tasks := []task.Task{
			tasktest.New(
				"tick-blk111",
				tasktest.Titled("Blocker cancelled"),
				tasktest.Cancelled(),
				tasktest.ClosedAt(closedTime),
			),
			tasktest.New(
				"tick-dep111",
				tasktest.Titled("Unblocked by cancel"),
				tasktest.BlockedBy("tick-blk111"),
				tasktest.CreatedAt(now.Add(time.Second)),
			),
		}
		dir, _ := setupTickProjectWithTasks(t, tasks)

		stdout, _, exitCode := runTick(t, dir, "--pretty", "ready")
		if exitCode != 0 {
			t.Fatalf("exit code = %d, want 0", exitCode)
		}

		if !strings.Contains(stdout, "tick-dep111") {
			t.Error("task with all blockers cancelled should appear in ready")
		}
	})

	t.Run("it excludes parent with open children", func(t *testing.T) {
		tasks := []task.Task{
			tasktest.New("tick-parent", tasktest.Titled("Parent task")),
			tasktest.New(
				"tick-child1",
				tasktest.Titled("Open child"),
				tasktest.ChildOf("tick-parent"),
				tasktest.CreatedAt(now.Add(time.Second)),
			),
		}
		dir, _ := setupTickProjectWithTasks(t, tasks)

		stdout, _, exitCode := runTick(t, dir, "--pretty", "ready")
		if exitCode != 0 {
			t.Fatalf("exit code = %d, want 0", exitCode)
		}

		// Parent should not be ready (has open children)
		lines := strings.Split(strings.TrimRight(stdout, "\n"), "\n")
		for _, line := range lines {
			if strings.HasPrefix(line, "tick-parent") {
				t.Error("parent with open children should not appear in ready")
			}
		}
		// The child should be ready
		found := false
		for _, line := range lines {
			if strings.HasPrefix(line, "tick-child1") {
				found = true
			}
		}
		if !found {
			t.Error("open child (leaf) should appear in ready")
		}
	})

	t.Run("it excludes parent with in_progress children", func(t *testing.T) {
		tasks := []task.Task{
			tasktest.New("tick-parent", tasktest.Titled("Parent task")),
			tasktest.New(
				"tick-child1",
				tasktest.Titled("In progress child"),
				tasktest.InProgress(),
				tasktest.ChildOf("tick-parent"),
				tasktest.CreatedAt(now.Add(time.Second)),
			),
		}
		dir, _ := setupTickProjectWithTasks(t, tasks)

		stdout, _, exitCode := runTick(t, dir, "--pretty", "ready")
		if exitCode != 0 {
			t.Fatalf("exit code = %d, want 0", exitCode)
		}

		// Parent should not be ready (has in_progress children)
		if strings.Contains(stdout, "tick-parent") {
			t.Error("parent with in_progress children should not appear in ready")
		}
	})

	t.Run("it includes parent when all children closed", func(t *testing.T) {
		closedTime := now.Add(time.Hour)
		tasks := []task.Task{
			tasktest.New("tick-parent", tasktest.Titled("Parent task")),
			tasktest.New(
				"tick-child1",
				tasktest.Titled("Done child"),
				tasktest.Done(),
				tasktest.ChildOf("tick-parent"),
				tasktest.CreatedAt(now.Add(time.Second)),
				tasktest.ClosedAt(closedTime),
			),
			tasktest.New(
				"tick-child2",
				tasktest.Titled("Cancelled child"),
				tasktest.Cancelled(),
				tasktest.ChildOf("tick-parent"),
				tasktest.CreatedAt(now.Add(2*time.Second)),
				tasktest.ClosedAt(closedTime),
			),
		}
		dir, _ := setupTickProjectWithTasks(t, tasks)

		stdout, _, exitCode := runTick(t, dir, "--pretty", "ready")
		if exitCode != 0 {
			t.Fatalf("exit code = %d, want 0", exitCode)
		}

		if !strings.Contains(stdout, "tick-parent") {
			t.Error("parent with all children closed should appear in ready")
		}
	})

	t.Run("it includes unblocked in_progress leaf", func(t *testing.T) {
		// An unblocked in_progress leaf is the most-ready thing there is:
		// resuming interrupted work is the natural default (Spec AC #1).
		tasks := []task.Task{
			tasktest.New("tick-aaa111", tasktest.Titled("In progress"), tasktest.InProgress()),
		}
		dir, _ := setupTickProjectWithTasks(t, tasks)

		stdout, _, exitCode := runTick(t, dir, "--pretty", "ready")
		if exitCode != 0 {
			t.Fatalf("exit code = %d, want 0", exitCode)
		}

		if !strings.Contains(stdout, "tick-aaa111") {
			t.Error("unblocked in_progress leaf should appear in ready")
		}
	})

	t.Run("it excludes done tasks", func(t *testing.T) {
		closedTime := now.Add(time.Hour)
		tasks := []task.Task{
			tasktest.New(
				"tick-aaa111",
				tasktest.Titled("Done task"),
				tasktest.Done(),
				tasktest.ClosedAt(closedTime),
			),
		}
		dir, _ := setupTickProjectWithTasks(t, tasks)

		stdout, _, exitCode := runTick(t, dir, "--pretty", "ready")
		if exitCode != 0 {
			t.Fatalf("exit code = %d, want 0", exitCode)
		}

		if strings.Contains(stdout, "tick-aaa111") {
			t.Error("done task should not appear in ready")
		}
	})

	t.Run("it excludes cancelled tasks", func(t *testing.T) {
		closedTime := now.Add(time.Hour)
		tasks := []task.Task{
			tasktest.New(
				"tick-aaa111",
				tasktest.Titled("Cancelled task"),
				tasktest.Cancelled(),
				tasktest.ClosedAt(closedTime),
			),
		}
		dir, _ := setupTickProjectWithTasks(t, tasks)

		stdout, _, exitCode := runTick(t, dir, "--pretty", "ready")
		if exitCode != 0 {
			t.Fatalf("exit code = %d, want 0", exitCode)
		}

		if strings.Contains(stdout, "tick-aaa111") {
			t.Error("cancelled task should not appear in ready")
		}
	})

	t.Run("it handles deep nesting - only deepest incomplete ready", func(t *testing.T) {
		// Grandparent -> Parent -> Child (leaf)
		// Only the deepest leaf should be ready
		tasks := []task.Task{
			tasktest.New("tick-gp0001", tasktest.Titled("Grandparent")),
			tasktest.New(
				"tick-par001",
				tasktest.Titled("Parent"),
				tasktest.ChildOf("tick-gp0001"),
				tasktest.CreatedAt(now.Add(time.Second)),
			),
			tasktest.New(
				"tick-child1",
				tasktest.Titled("Leaf child"),
				tasktest.ChildOf("tick-par001"),
				tasktest.CreatedAt(now.Add(2*time.Second)),
			),
		}
		dir, _ := setupTickProjectWithTasks(t, tasks)

		stdout, _, exitCode := runTick(t, dir, "--pretty", "ready")
		if exitCode != 0 {
			t.Fatalf("exit code = %d, want 0", exitCode)
		}

		lines := strings.Split(strings.TrimRight(stdout, "\n"), "\n")
		// Only the leaf should appear
		if !strings.Contains(stdout, "tick-child1") {
			t.Error("deepest leaf child should appear in ready")
		}
		// Grandparent and parent should NOT appear (they have open children)
		for _, line := range lines {
			if strings.HasPrefix(line, "tick-gp0001") {
				t.Error("grandparent with open children should not appear in ready")
			}
			if strings.HasPrefix(line, "tick-par001") {
				t.Error("parent with open children should not appear in ready")
			}
		}
	})

	t.Run("it returns empty list when no tasks ready", func(t *testing.T) {
		// All tasks are done, none are open
		closedTime := now.Add(time.Hour)
		tasks := []task.Task{
			tasktest.New(
				"tick-aaa111",
				tasktest.Titled("Done task"),
				tasktest.Done(),
				tasktest.ClosedAt(closedTime),
			),
		}
		dir, _ := setupTickProjectWithTasks(t, tasks)

		stdout, _, exitCode := runTick(t, dir, "--pretty", "ready")
		if exitCode != 0 {
			t.Fatalf("exit code = %d, want 0", exitCode)
		}

		expected := "No tasks found.\n"
		if stdout != expected {
			t.Errorf("stdout = %q, want %q", stdout, expected)
		}
	})

	t.Run("it orders by priority ASC then created ASC", func(t *testing.T) {
		tasks := []task.Task{
			tasktest.New(
				"tick-low111",
				tasktest.Titled("Low priority old"),
				tasktest.Prioritised(3),
			),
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
			tasktest.New(
				"tick-hi1111",
				tasktest.Titled("High priority old"),
				tasktest.Prioritised(1),
			),
		}
		dir, _ := setupTickProjectWithTasks(t, tasks)

		stdout, _, exitCode := runTick(t, dir, "--pretty", "ready")
		if exitCode != 0 {
			t.Fatalf("exit code = %d, want 0", exitCode)
		}

		lines := strings.Split(strings.TrimRight(stdout, "\n"), "\n")
		if len(lines) != 5 {
			t.Fatalf("expected 5 lines (header + 4 tasks), got %d: %q", len(lines), stdout)
		}

		// Priority 1 tasks first, ordered by created ASC
		if !strings.HasPrefix(lines[1], "tick-hi1111") {
			t.Errorf("row 1 should start with tick-hi1111, got %q", lines[1])
		}
		if !strings.HasPrefix(lines[2], "tick-hi2222") {
			t.Errorf("row 2 should start with tick-hi2222, got %q", lines[2])
		}
		// Priority 3 tasks next, ordered by created ASC
		if !strings.HasPrefix(lines[3], "tick-low111") {
			t.Errorf("row 3 should start with tick-low111, got %q", lines[3])
		}
		if !strings.HasPrefix(lines[4], "tick-low222") {
			t.Errorf("row 4 should start with tick-low222, got %q", lines[4])
		}
	})

	t.Run("it floats unblocked in_progress to the top of ready", func(t *testing.T) {
		// Resume-first: in_progress floats to the top of ready as a band; within
		// each band priority ASC, created ASC holds. The in_progress task is given
		// a WORSE priority (3) than an open task (0) so the test proves the band
		// term sorts it first, not the priority term passing incidentally (Spec AC #5).
		tasks := []task.Task{
			tasktest.New(
				"tick-prog01",
				tasktest.Titled("In progress worse priority"),
				tasktest.InProgress(),
				tasktest.Prioritised(3),
			),
			tasktest.New(
				"tick-prog02",
				tasktest.Titled("In progress better priority"),
				tasktest.InProgress(),
				tasktest.Prioritised(1),
				tasktest.CreatedAt(now.Add(time.Second)),
			),
			tasktest.New(
				"tick-open01",
				tasktest.Titled("Open best priority"),
				tasktest.Prioritised(0),
				tasktest.CreatedAt(now.Add(2*time.Second)),
			),
			tasktest.New(
				"tick-open02",
				tasktest.Titled("Open worse priority"),
				tasktest.CreatedAt(now.Add(3*time.Second)),
			),
		}
		dir, _ := setupTickProjectWithTasks(t, tasks)

		stdout, _, exitCode := runTick(t, dir, "--pretty", "ready")
		if exitCode != 0 {
			t.Fatalf("exit code = %d, want 0", exitCode)
		}

		lines := strings.Split(strings.TrimRight(stdout, "\n"), "\n")
		if len(lines) != 5 {
			t.Fatalf("expected 5 lines (header + 4 tasks), got %d: %q", len(lines), stdout)
		}

		// in_progress band first, ordered priority ASC within band: prog02 (1) before prog01 (3).
		if !strings.HasPrefix(lines[1], "tick-prog02") {
			t.Errorf("row 1 should start with tick-prog02 (in_progress, priority 1), got %q", lines[1])
		}
		if !strings.HasPrefix(lines[2], "tick-prog01") {
			t.Errorf("row 2 should start with tick-prog01 (in_progress, priority 3), got %q", lines[2])
		}
		// open band beneath, ordered priority ASC: open01 (0) before open02 (2),
		// even though open01's priority (0) beats every in_progress task.
		if !strings.HasPrefix(lines[3], "tick-open01") {
			t.Errorf("row 3 should start with tick-open01 (open, priority 0), got %q", lines[3])
		}
		if !strings.HasPrefix(lines[4], "tick-open02") {
			t.Errorf("row 4 should start with tick-open02 (open, priority 2), got %q", lines[4])
		}
	})

	t.Run("it floats in_progress identically for list --ready", func(t *testing.T) {
		// tick list --ready sets f.Ready identically to tick ready, so it floats
		// in_progress the same way. Locks the f.Ready scope decision (Spec AC #5, scope).
		tasks := []task.Task{
			tasktest.New(
				"tick-prog01",
				tasktest.Titled("In progress worse priority"),
				tasktest.InProgress(),
				tasktest.Prioritised(3),
			),
			tasktest.New(
				"tick-open01",
				tasktest.Titled("Open best priority"),
				tasktest.Prioritised(0),
				tasktest.CreatedAt(now.Add(time.Second)),
			),
		}
		dir, _ := setupTickProjectWithTasks(t, tasks)

		stdout, _, exitCode := runTick(t, dir, "--pretty", "list", "--ready")
		if exitCode != 0 {
			t.Fatalf("exit code = %d, want 0", exitCode)
		}

		lines := strings.Split(strings.TrimRight(stdout, "\n"), "\n")
		if len(lines) != 3 {
			t.Fatalf("expected 3 lines (header + 2 tasks), got %d: %q", len(lines), stdout)
		}
		// in_progress floats to top despite worse priority, same as tick ready.
		if !strings.HasPrefix(lines[1], "tick-prog01") {
			t.Errorf("row 1 should start with tick-prog01 (in_progress floated), got %q", lines[1])
		}
		if !strings.HasPrefix(lines[2], "tick-open01") {
			t.Errorf("row 2 should start with tick-open01, got %q", lines[2])
		}
	})

	t.Run("it returns the top unblocked in-flight task with --count 1", func(t *testing.T) {
		// LIMIT applies after the resume-first ORDER BY, so --count 1 returns the
		// top unblocked in-flight task when one exists (Spec AC #7).
		tasks := []task.Task{
			tasktest.New(
				"tick-prog01",
				tasktest.Titled("In progress worse priority"),
				tasktest.InProgress(),
				tasktest.Prioritised(3),
			),
			tasktest.New(
				"tick-open01",
				tasktest.Titled("Open best priority"),
				tasktest.Prioritised(0),
				tasktest.CreatedAt(now.Add(time.Second)),
			),
		}
		dir, _ := setupTickProjectWithTasks(t, tasks)

		stdout, _, exitCode := runTick(t, dir, "ready", "--count", "1", "--quiet")
		if exitCode != 0 {
			t.Fatalf("exit code = %d, want 0", exitCode)
		}
		ids := parseQuietIDs(stdout)
		if len(ids) != 1 || ids[0] != "tick-prog01" {
			t.Errorf("--count 1 should return only tick-prog01 (top in-flight), got %v", ids)
		}
	})

	t.Run("it returns the top unblocked open task with --count 1 when no in_progress", func(t *testing.T) {
		// With zero in_progress rows the band term is uniformly false; --count 1
		// returns the top unblocked open task by priority ASC, created ASC (Spec AC #7).
		tasks := []task.Task{
			tasktest.New(
				"tick-open01",
				tasktest.Titled("Open best priority"),
				tasktest.Prioritised(0),
			),
			tasktest.New("tick-open02", tasktest.Titled("Open worse priority"), tasktest.CreatedAt(now.Add(time.Second))),
		}
		dir, _ := setupTickProjectWithTasks(t, tasks)

		stdout, _, exitCode := runTick(t, dir, "ready", "--count", "1", "--quiet")
		if exitCode != 0 {
			t.Fatalf("exit code = %d, want 0", exitCode)
		}
		ids := parseQuietIDs(stdout)
		if len(ids) != 1 || ids[0] != "tick-open01" {
			t.Errorf("--count 1 should return only tick-open01 (top open), got %v", ids)
		}
	})

	t.Run("it outputs aligned columns via tick ready", func(t *testing.T) {
		tasks := []task.Task{
			tasktest.New(
				"tick-aaa111",
				tasktest.Titled("Setup Sanctum"),
				tasktest.Prioritised(1),
			),
			tasktest.New("tick-bbb222", tasktest.Titled("Login endpoint"), tasktest.CreatedAt(now.Add(time.Second))),
		}
		dir, _ := setupTickProjectWithTasks(t, tasks)

		stdout, _, exitCode := runTick(t, dir, "--pretty", "ready")
		if exitCode != 0 {
			t.Fatalf("exit code = %d, want 0", exitCode)
		}

		lines := strings.Split(strings.TrimRight(stdout, "\n"), "\n")
		if len(lines) != 3 {
			t.Fatalf("expected 3 lines (header + 2 tasks), got %d: %q", len(lines), stdout)
		}

		// Check header (dynamic column widths: ID=14, STATUS=8, PRI=5)
		header := lines[0]
		if header != "ID            STATUS  PRI  TYPE  TITLE" {
			t.Errorf("header = %q, want %q", header, "ID            STATUS  PRI  TYPE  TITLE")
		}

		// Check aligned rows
		if lines[1] != "tick-aaa111   open    1    -     Setup Sanctum" {
			t.Errorf("row 1 = %q, want %q", lines[1], "tick-aaa111   open    1    -     Setup Sanctum")
		}
		if lines[2] != "tick-bbb222   open    2    -     Login endpoint" {
			t.Errorf("row 2 = %q, want %q", lines[2], "tick-bbb222   open    2    -     Login endpoint")
		}
	})

	t.Run("it prints 'No tasks found.' when empty", func(t *testing.T) {
		dir, _ := setupTickProject(t)

		stdout, _, exitCode := runTick(t, dir, "--pretty", "ready")
		if exitCode != 0 {
			t.Fatalf("exit code = %d, want 0", exitCode)
		}

		expected := "No tasks found.\n"
		if stdout != expected {
			t.Errorf("stdout = %q, want %q", stdout, expected)
		}
	})

	t.Run("it outputs IDs only with --quiet", func(t *testing.T) {
		tasks := []task.Task{
			tasktest.New("tick-aaa111", tasktest.Titled("First"), tasktest.Prioritised(1)),
			tasktest.New("tick-bbb222", tasktest.Titled("Second"), tasktest.CreatedAt(now.Add(time.Second))),
		}
		dir, _ := setupTickProjectWithTasks(t, tasks)

		stdout, _, exitCode := runTick(t, dir, "ready", "--quiet")
		if exitCode != 0 {
			t.Fatalf("exit code = %d, want 0", exitCode)
		}

		expected := "tick-aaa111\ntick-bbb222\n"
		if stdout != expected {
			t.Errorf("stdout = %q, want %q", stdout, expected)
		}
	})

	t.Run("it excludes child of dependency-blocked parent from ready", func(t *testing.T) {
		// Phase 1 (open) -- blocker
		// Phase 2 (open, blocked_by: Phase 1)
		//   └─ subtask-A (open) -- should NOT be ready
		tasks := []task.Task{
			tasktest.New("tick-phase1", tasktest.Titled("Phase 1")),
			tasktest.New(
				"tick-phase2",
				tasktest.Titled("Phase 2"),
				tasktest.BlockedBy("tick-phase1"),
				tasktest.CreatedAt(now.Add(time.Second)),
			),
			tasktest.New(
				"tick-sub00a",
				tasktest.Titled("Subtask A"),
				tasktest.ChildOf("tick-phase2"),
				tasktest.CreatedAt(now.Add(2*time.Second)),
			),
		}
		dir, _ := setupTickProjectWithTasks(t, tasks)

		stdout, _, exitCode := runTick(t, dir, "--pretty", "ready")
		if exitCode != 0 {
			t.Fatalf("exit code = %d, want 0", exitCode)
		}

		if strings.Contains(stdout, "tick-sub00a") {
			t.Error("child of dependency-blocked parent should not appear in ready")
		}
		// Phase 1 should be ready (open, no blockers, no children)
		if !strings.Contains(stdout, "tick-phase1") {
			t.Error("phase 1 (open, no blockers, no children) should appear in ready")
		}
	})

	t.Run("it excludes grandchild of dependency-blocked grandparent from ready", func(t *testing.T) {
		// Blocker (open)
		// Grandparent (open, blocked_by: Blocker)
		//   └─ Parent (open, no own blockers)
		//       └─ Grandchild (open) -- should NOT be ready
		tasks := []task.Task{
			tasktest.New("tick-blkr01", tasktest.Titled("Blocker")),
			tasktest.New(
				"tick-gp0001",
				tasktest.Titled("Grandparent"),
				tasktest.BlockedBy("tick-blkr01"),
				tasktest.CreatedAt(now.Add(time.Second)),
			),
			tasktest.New(
				"tick-par001",
				tasktest.Titled("Parent"),
				tasktest.ChildOf("tick-gp0001"),
				tasktest.CreatedAt(now.Add(2*time.Second)),
			),
			tasktest.New(
				"tick-gc0001",
				tasktest.Titled("Grandchild"),
				tasktest.ChildOf("tick-par001"),
				tasktest.CreatedAt(now.Add(3*time.Second)),
			),
		}
		dir, _ := setupTickProjectWithTasks(t, tasks)

		stdout, _, exitCode := runTick(t, dir, "--pretty", "ready")
		if exitCode != 0 {
			t.Fatalf("exit code = %d, want 0", exitCode)
		}

		if strings.Contains(stdout, "tick-gc0001") {
			t.Error("grandchild of dependency-blocked grandparent should not appear in ready")
		}
		if strings.Contains(stdout, "tick-par001") {
			t.Error("parent under dependency-blocked grandparent should not appear in ready")
		}
	})

	t.Run("it excludes descendant behind intermediate grouping task under blocked ancestor", func(t *testing.T) {
		// Phase 1 (open)
		// Phase 2 (open, blocked_by: Phase 1)
		//   └─ Group A (open, no own blockers)
		//       └─ subtask-X (open) -- should NOT be ready
		tasks := []task.Task{
			tasktest.New("tick-phase1", tasktest.Titled("Phase 1")),
			tasktest.New(
				"tick-phase2",
				tasktest.Titled("Phase 2"),
				tasktest.BlockedBy("tick-phase1"),
				tasktest.CreatedAt(now.Add(time.Second)),
			),
			tasktest.New(
				"tick-grp00a",
				tasktest.Titled("Group A"),
				tasktest.ChildOf("tick-phase2"),
				tasktest.CreatedAt(now.Add(2*time.Second)),
			),
			tasktest.New(
				"tick-sub00x",
				tasktest.Titled("Subtask X"),
				tasktest.ChildOf("tick-grp00a"),
				tasktest.CreatedAt(now.Add(3*time.Second)),
			),
		}
		dir, _ := setupTickProjectWithTasks(t, tasks)

		stdout, _, exitCode := runTick(t, dir, "--pretty", "ready")
		if exitCode != 0 {
			t.Fatalf("exit code = %d, want 0", exitCode)
		}

		if strings.Contains(stdout, "tick-sub00x") {
			t.Error("subtask behind intermediate grouping task under blocked ancestor should not appear in ready")
		}
		if strings.Contains(stdout, "tick-grp00a") {
			t.Error("grouping task under blocked ancestor should not appear in ready")
		}
	})

	t.Run("it includes descendant when ancestor blocker is resolved", func(t *testing.T) {
		// Phase 1 (done) -- blocker is resolved
		// Phase 2 (open, blocked_by: Phase 1) -- blocker is done, so Phase 2 is unblocked
		//   └─ subtask-A (open) -- should be ready (ancestor unblocked)
		closedTime := now.Add(time.Hour)
		tasks := []task.Task{
			tasktest.New(
				"tick-phase1",
				tasktest.Titled("Phase 1"),
				tasktest.Done(),
				tasktest.ClosedAt(closedTime),
			),
			tasktest.New(
				"tick-phase2",
				tasktest.Titled("Phase 2"),
				tasktest.BlockedBy("tick-phase1"),
				tasktest.CreatedAt(now.Add(time.Second)),
			),
			tasktest.New(
				"tick-sub00a",
				tasktest.Titled("Subtask A"),
				tasktest.ChildOf("tick-phase2"),
				tasktest.CreatedAt(now.Add(2*time.Second)),
			),
		}
		dir, _ := setupTickProjectWithTasks(t, tasks)

		stdout, _, exitCode := runTick(t, dir, "--pretty", "ready")
		if exitCode != 0 {
			t.Fatalf("exit code = %d, want 0", exitCode)
		}

		if !strings.Contains(stdout, "tick-sub00a") {
			t.Error("descendant should be ready when ancestor blocker is resolved")
		}
	})

	t.Run("it does not affect root task with no parent", func(t *testing.T) {
		// Root task (open, no parent, no blockers, no children) -- should be ready
		tasks := []task.Task{
			tasktest.New("tick-root01", tasktest.Titled("Root task")),
		}
		dir, _ := setupTickProjectWithTasks(t, tasks)

		stdout, _, exitCode := runTick(t, dir, "--pretty", "ready")
		if exitCode != 0 {
			t.Fatalf("exit code = %d, want 0", exitCode)
		}

		if !strings.Contains(stdout, "tick-root01") {
			t.Error("root task with no parent should appear in ready")
		}
	})

	t.Run("it partitions an in_progress task into exactly one of ready/blocked", func(t *testing.T) {
		// An unblocked in_progress leaf is ready (not blocked); a blocked
		// in_progress task (unclosed blocker) is blocked (not ready). Together
		// they prove the partition invariant: ready ⊎ blocked over live tasks
		// (Spec AC #3, #4).
		tasks := []task.Task{
			// Unblocked in_progress leaf → ready, absent from blocked.
			tasktest.New(
				"tick-free01",
				tasktest.Titled("Free in progress"),
				tasktest.InProgress(),
			),
			// Blocker (open) and a blocked in_progress dependent → blocked, absent from ready.
			tasktest.New("tick-blk111", tasktest.Titled("Blocker"), tasktest.CreatedAt(now.Add(time.Second))),
			tasktest.New(
				"tick-stuk01",
				tasktest.Titled("Stuck in progress"),
				tasktest.InProgress(),
				tasktest.BlockedBy("tick-blk111"),
				tasktest.CreatedAt(now.Add(2*time.Second)),
			),
		}
		dir, _ := setupTickProjectWithTasks(t, tasks)

		readyOut, _, exitCode := runTick(t, dir, "--pretty", "ready")
		if exitCode != 0 {
			t.Fatalf("ready exit code = %d, want 0", exitCode)
		}
		blockedOut, _, exitCode := runTick(t, dir, "--pretty", "blocked")
		if exitCode != 0 {
			t.Fatalf("blocked exit code = %d, want 0", exitCode)
		}

		if !strings.Contains(readyOut, "tick-free01") {
			t.Error("unblocked in_progress leaf should appear in ready")
		}
		if strings.Contains(blockedOut, "tick-free01") {
			t.Error("unblocked in_progress leaf should not appear in blocked")
		}
		if !strings.Contains(blockedOut, "tick-stuk01") {
			t.Error("blocked in_progress task should appear in blocked")
		}
		if strings.Contains(readyOut, "tick-stuk01") {
			t.Error("blocked in_progress task should not appear in ready")
		}
	})

	t.Run("it returns only unstarted work for ready --status open", func(t *testing.T) {
		// tick ready --status open intersects the widened gate down to open:
		// unstarted ready work only, excluding the in_progress leaf (Spec AC #8).
		tasks := []task.Task{
			tasktest.New("tick-open01", tasktest.Titled("Open leaf")),
			tasktest.New(
				"tick-prog01",
				tasktest.Titled("In progress leaf"),
				tasktest.InProgress(),
				tasktest.CreatedAt(now.Add(time.Second)),
			),
		}
		dir, _ := setupTickProjectWithTasks(t, tasks)

		stdout, _, exitCode := runTick(t, dir, "--pretty", "ready", "--status", "open")
		if exitCode != 0 {
			t.Fatalf("exit code = %d, want 0", exitCode)
		}

		if !strings.Contains(stdout, "tick-open01") {
			t.Error("open leaf should appear in ready --status open")
		}
		if strings.Contains(stdout, "tick-prog01") {
			t.Error("in_progress leaf should not appear in ready --status open")
		}
	})

	t.Run("it returns only resumptions for ready --status in_progress", func(t *testing.T) {
		// tick ready --status in_progress intersects the widened gate down to
		// in_progress: resumptions only, excluding the open leaf (Spec AC #8).
		tasks := []task.Task{
			tasktest.New("tick-open01", tasktest.Titled("Open leaf")),
			tasktest.New(
				"tick-prog01",
				tasktest.Titled("In progress leaf"),
				tasktest.InProgress(),
				tasktest.CreatedAt(now.Add(time.Second)),
			),
		}
		dir, _ := setupTickProjectWithTasks(t, tasks)

		stdout, _, exitCode := runTick(t, dir, "--pretty", "ready", "--status", "in_progress")
		if exitCode != 0 {
			t.Fatalf("exit code = %d, want 0", exitCode)
		}

		if !strings.Contains(stdout, "tick-prog01") {
			t.Error("in_progress leaf should appear in ready --status in_progress")
		}
		if strings.Contains(stdout, "tick-open01") {
			t.Error("open leaf should not appear in ready --status in_progress")
		}
	})
}
