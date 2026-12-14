package cli

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/leeovery/tick/internal/task"
	"github.com/leeovery/tick/internal/task/tasktest"
)

func TestBlocked(t *testing.T) {
	now := tasktest.Built

	t.Run("it returns open task blocked by open dep", func(t *testing.T) {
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

		stdout, _, exitCode := runTick(t, dir, "--pretty", "blocked")
		if exitCode != 0 {
			t.Fatalf("tick --pretty blocked exit code = %d, want 0", exitCode)
		}

		if !strings.Contains(stdout, "tick-dep111") {
			t.Errorf("tick --pretty blocked stdout = %q, want task blocked by open dep to appear in blocked", stdout)
		}
		// The blocker itself is NOT blocked (it's ready), so it should not appear
		lines := strings.SplitSeq(strings.TrimRight(stdout, "\n"), "\n")
		for line := range lines {
			if strings.HasPrefix(line, "tick-blk111") {
				t.Errorf("line = %q, want unblocked task to not appear in blocked", line)
			}
		}
	})

	t.Run("it returns open task blocked by in_progress dep", func(t *testing.T) {
		tasks := []task.Task{
			tasktest.New("tick-blk111", tasktest.Titled("Blocker in progress"), tasktest.InProgress()),
			tasktest.New(
				"tick-dep111",
				tasktest.Titled("Depends on in_progress"),
				tasktest.BlockedBy("tick-blk111"),
				tasktest.CreatedAt(now.Add(time.Second)),
			),
		}
		dir, _ := setupTickProjectWithTasks(t, tasks)

		stdout, _, exitCode := runTick(t, dir, "--pretty", "blocked")
		if exitCode != 0 {
			t.Fatalf("tick --pretty blocked exit code = %d, want 0", exitCode)
		}

		if !strings.Contains(stdout, "tick-dep111") {
			t.Errorf("tick --pretty blocked stdout = %q, want task blocked by in_progress dep to appear in blocked", stdout)
		}
	})

	t.Run("it returns parent with open children", func(t *testing.T) {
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

		stdout, _, exitCode := runTick(t, dir, "--pretty", "blocked")
		if exitCode != 0 {
			t.Fatalf("tick --pretty blocked exit code = %d, want 0", exitCode)
		}

		if !strings.Contains(stdout, "tick-parent") {
			t.Errorf("tick --pretty blocked stdout = %q, want parent with open children to appear in blocked", stdout)
		}
	})

	t.Run("it returns parent with in_progress children", func(t *testing.T) {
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

		stdout, _, exitCode := runTick(t, dir, "--pretty", "blocked")
		if exitCode != 0 {
			t.Fatalf("tick --pretty blocked exit code = %d, want 0", exitCode)
		}

		if !strings.Contains(stdout, "tick-parent") {
			t.Errorf("tick --pretty blocked stdout = %q, want parent with in_progress children to appear in blocked", stdout)
		}
	})

	t.Run("it excludes task when all blockers done or cancelled", func(t *testing.T) {
		tasks := []task.Task{
			tasktest.New("tick-blk111", tasktest.Titled("Blocker done"), tasktest.Done()),
			tasktest.New("tick-blk222", tasktest.Titled("Blocker cancelled"), tasktest.Cancelled()),
			tasktest.New(
				"tick-dep111",
				tasktest.Titled("Unblocked"),
				tasktest.BlockedBy("tick-blk111", "tick-blk222"),
				tasktest.CreatedAt(now.Add(time.Second)),
			),
		}
		dir, _ := setupTickProjectWithTasks(t, tasks)

		stdout, _, exitCode := runTick(t, dir, "--pretty", "blocked")
		if exitCode != 0 {
			t.Fatalf("tick --pretty blocked exit code = %d, want 0", exitCode)
		}

		if strings.Contains(stdout, "tick-dep111") {
			t.Errorf("tick --pretty blocked stdout = %q, want task with all blockers done/cancelled to not appear in blocked", stdout)
		}
	})

	t.Run("it includes blocked in_progress task", func(t *testing.T) {
		// Starting is not gated by blockers (start constrains only from: open),
		// so an in_progress task can have an unclosed blocker. Blocked is blocked
		// regardless of status — it appears in blocked, never ready (Spec AC #3).
		tasks := []task.Task{
			tasktest.New("tick-blk111", tasktest.Titled("Blocker open")),
			tasktest.New(
				"tick-aaa111",
				tasktest.Titled("In progress blocked"),
				tasktest.InProgress(),
				tasktest.BlockedBy("tick-blk111"),
				tasktest.CreatedAt(now.Add(time.Second)),
			),
		}
		dir, _ := setupTickProjectWithTasks(t, tasks)

		stdout, _, exitCode := runTick(t, dir, "--pretty", "blocked")
		if exitCode != 0 {
			t.Fatalf("tick --pretty blocked exit code = %d, want 0", exitCode)
		}

		if !strings.Contains(stdout, "tick-aaa111") {
			t.Errorf("tick --pretty blocked stdout = %q, want in_progress task with unclosed blocker to appear in blocked", stdout)
		}
	})

	t.Run("it excludes done tasks from output", func(t *testing.T) {
		tasks := []task.Task{
			tasktest.New("tick-aaa111", tasktest.Titled("Done task"), tasktest.Done()),
		}
		dir, _ := setupTickProjectWithTasks(t, tasks)

		stdout, _, exitCode := runTick(t, dir, "--pretty", "blocked")
		if exitCode != 0 {
			t.Fatalf("tick --pretty blocked exit code = %d, want 0", exitCode)
		}

		if strings.Contains(stdout, "tick-aaa111") {
			t.Errorf("tick --pretty blocked stdout = %q, want done task to not appear in blocked", stdout)
		}
	})

	t.Run("it excludes cancelled tasks from output", func(t *testing.T) {
		tasks := []task.Task{
			tasktest.New("tick-aaa111", tasktest.Titled("Cancelled task"), tasktest.Cancelled()),
		}
		dir, _ := setupTickProjectWithTasks(t, tasks)

		stdout, _, exitCode := runTick(t, dir, "--pretty", "blocked")
		if exitCode != 0 {
			t.Fatalf("tick --pretty blocked exit code = %d, want 0", exitCode)
		}

		if strings.Contains(stdout, "tick-aaa111") {
			t.Errorf("tick --pretty blocked stdout = %q, want cancelled task to not appear in blocked", stdout)
		}
	})

	t.Run("it returns empty when no blocked tasks", func(t *testing.T) {
		// All tasks are ready (open, no blockers, no children)
		tasks := []task.Task{
			tasktest.New("tick-aaa111", tasktest.Titled("Ready task")),
		}
		dir, _ := setupTickProjectWithTasks(t, tasks)

		stdout, _, exitCode := runTick(t, dir, "--pretty", "blocked")
		if exitCode != 0 {
			t.Fatalf("tick --pretty blocked exit code = %d, want 0", exitCode)
		}

		expected := "No tasks found.\n"
		if stdout != expected {
			t.Errorf("stdout = %q, want %q", stdout, expected)
		}
	})

	t.Run("it returns empty when no tasks exist", func(t *testing.T) {
		dir, _ := setupTickProject(t)

		stdout, _, exitCode := runTick(t, dir, "--pretty", "blocked")
		if exitCode != 0 {
			t.Fatalf("tick --pretty blocked exit code = %d, want 0", exitCode)
		}

		expected := "No tasks found.\n"
		if stdout != expected {
			t.Errorf("stdout = %q, want %q", stdout, expected)
		}
	})

	t.Run("it orders by priority ASC then created ASC", func(t *testing.T) {
		// All tasks are blocked by a common open blocker
		tasks := []task.Task{
			tasktest.New("tick-blk000", tasktest.Titled("Common blocker")),
			tasktest.New(
				"tick-low111",
				tasktest.Titled("Low priority old"),
				tasktest.Prioritised(3),
				tasktest.BlockedBy("tick-blk000"),
				tasktest.CreatedAt(now.Add(time.Second)),
			),
			tasktest.New(
				"tick-hi2222",
				tasktest.Titled("High priority new"),
				tasktest.Prioritised(1),
				tasktest.BlockedBy("tick-blk000"),
				tasktest.CreatedAt(now.Add(2*time.Second)),
			),
			tasktest.New(
				"tick-low222",
				tasktest.Titled("Low priority new"),
				tasktest.Prioritised(3),
				tasktest.BlockedBy("tick-blk000"),
				tasktest.CreatedAt(now.Add(3*time.Second)),
			),
			tasktest.New(
				"tick-hi1111",
				tasktest.Titled("High priority old"),
				tasktest.Prioritised(1),
				tasktest.BlockedBy("tick-blk000"),
				tasktest.CreatedAt(now.Add(time.Second)),
			),
		}
		dir, _ := setupTickProjectWithTasks(t, tasks)

		stdout, _, exitCode := runTick(t, dir, "--pretty", "blocked")
		if exitCode != 0 {
			t.Fatalf("tick --pretty blocked exit code = %d, want 0", exitCode)
		}

		lines := strings.Split(strings.TrimRight(stdout, "\n"), "\n")
		if len(lines) != 5 {
			t.Fatalf("len(lines) = %d, want 5 lines (header + 4 blocked tasks): %q", len(lines), stdout)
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

	t.Run("it outputs aligned columns via tick blocked", func(t *testing.T) {
		tasks := []task.Task{
			tasktest.New("tick-blk000", tasktest.Titled("Blocker")),
			tasktest.New(
				"tick-aaa111",
				tasktest.Titled("Setup Sanctum"),
				tasktest.Prioritised(1),
				tasktest.BlockedBy("tick-blk000"),
				tasktest.CreatedAt(now.Add(time.Second)),
			),
			tasktest.New(
				"tick-bbb222",
				tasktest.Titled("Login endpoint"),
				tasktest.BlockedBy("tick-blk000"),
				tasktest.CreatedAt(now.Add(2*time.Second)),
			),
		}
		dir, _ := setupTickProjectWithTasks(t, tasks)

		stdout, _, exitCode := runTick(t, dir, "--pretty", "blocked")
		if exitCode != 0 {
			t.Fatalf("tick --pretty blocked exit code = %d, want 0", exitCode)
		}

		lines := strings.Split(strings.TrimRight(stdout, "\n"), "\n")
		if len(lines) != 3 {
			t.Fatalf("len(lines) = %d, want 3 lines (header + 2 blocked tasks): %q", len(lines), stdout)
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

		stdout, _, exitCode := runTick(t, dir, "--pretty", "blocked")
		if exitCode != 0 {
			t.Fatalf("tick --pretty blocked exit code = %d, want 0", exitCode)
		}

		expected := "No tasks found.\n"
		if stdout != expected {
			t.Errorf("stdout = %q, want %q", stdout, expected)
		}
	})

	t.Run("it outputs IDs only with --quiet", func(t *testing.T) {
		tasks := []task.Task{
			tasktest.New("tick-blk000", tasktest.Titled("Blocker")),
			tasktest.New(
				"tick-aaa111",
				tasktest.Titled("First"),
				tasktest.Prioritised(1),
				tasktest.BlockedBy("tick-blk000"),
				tasktest.CreatedAt(now.Add(time.Second)),
			),
			tasktest.New(
				"tick-bbb222",
				tasktest.Titled("Second"),
				tasktest.BlockedBy("tick-blk000"),
				tasktest.CreatedAt(now.Add(2*time.Second)),
			),
		}
		dir, _ := setupTickProjectWithTasks(t, tasks)

		stdout, _, exitCode := runTick(t, dir, "blocked", "--quiet")
		if exitCode != 0 {
			t.Fatalf("tick blocked --quiet exit code = %d, want 0", exitCode)
		}

		expected := "tick-aaa111\ntick-bbb222\n"
		if stdout != expected {
			t.Errorf("stdout = %q, want %q", stdout, expected)
		}
	})

	t.Run("it returns child of dependency-blocked parent in blocked", func(t *testing.T) {
		// Phase 1 (open) -- blocker
		// Phase 2 (open, blocked_by: Phase 1)
		//   └─ subtask-A (open) -- should be blocked due to ancestor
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

		stdout, _, exitCode := runTick(t, dir, "--pretty", "blocked")
		if exitCode != 0 {
			t.Fatalf("tick --pretty blocked exit code = %d, want 0", exitCode)
		}

		if !strings.Contains(stdout, "tick-sub00a") {
			t.Errorf("tick --pretty blocked stdout = %q, want child of dependency-blocked parent to appear in blocked", stdout)
		}
	})

	t.Run("it returns grandchild of dependency-blocked grandparent in blocked", func(t *testing.T) {
		// Blocker (open)
		// Grandparent (open, blocked_by: Blocker)
		//   └─ Parent (open, no own blockers)
		//       └─ Grandchild (open) -- should be blocked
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

		stdout, _, exitCode := runTick(t, dir, "--pretty", "blocked")
		if exitCode != 0 {
			t.Fatalf("tick --pretty blocked exit code = %d, want 0", exitCode)
		}

		if !strings.Contains(stdout, "tick-gc0001") {
			t.Errorf("tick --pretty blocked stdout = %q, want grandchild of dependency-blocked grandparent to appear in blocked", stdout)
		}
	})

	t.Run("it returns descendant behind intermediate grouping task under blocked ancestor in blocked", func(t *testing.T) {
		// Phase 1 (open)
		// Phase 2 (open, blocked_by: Phase 1)
		//   └─ Group A (open, no own blockers)
		//       └─ subtask-X (open) -- should be blocked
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

		stdout, _, exitCode := runTick(t, dir, "--pretty", "blocked")
		if exitCode != 0 {
			t.Fatalf("tick --pretty blocked exit code = %d, want 0", exitCode)
		}

		if !strings.Contains(stdout, "tick-sub00x") {
			t.Errorf("tick --pretty blocked stdout = %q, want subtask behind intermediate grouping task under blocked ancestor to appear in blocked", stdout)
		}
	})

	t.Run("it excludes descendant from blocked when ancestor blocker resolved", func(t *testing.T) {
		// Phase 1 (done) -- blocker is resolved
		// Phase 2 (open, blocked_by: Phase 1) -- blocker is done, so Phase 2 is unblocked
		//   └─ subtask-A (open) -- should NOT be blocked (ancestor unblocked)
		tasks := []task.Task{
			tasktest.New("tick-phase1", tasktest.Titled("Phase 1"), tasktest.Done()),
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

		stdout, _, exitCode := runTick(t, dir, "--pretty", "blocked")
		if exitCode != 0 {
			t.Fatalf("tick --pretty blocked exit code = %d, want 0", exitCode)
		}

		if strings.Contains(stdout, "tick-sub00a") {
			t.Errorf("tick --pretty blocked stdout = %q, want descendant to not appear in blocked when ancestor blocker is resolved", stdout)
		}
	})

	t.Run("it maintains stats count consistency with blocked ancestors", func(t *testing.T) {
		// Mixed scenario with ancestor-blocked tasks:
		// Phase 1 (open) -- blocker, should be ready
		// Phase 2 (open, blocked_by: Phase 1) -- blocked (own dep)
		//   └─ subtask-A (open) -- blocked (ancestor)
		// Independent (open) -- ready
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
			tasktest.New("tick-indep1", tasktest.Titled("Independent"), tasktest.CreatedAt(now.Add(3*time.Second))),
		}
		dir, _ := setupTickProjectWithTasks(t, tasks)

		// Count ready tasks from list --ready
		readyStdout, _, exitCode := runTick(t, dir, "ready", "--quiet")
		if exitCode != 0 {
			t.Fatalf("ready exit code = %d, want 0", exitCode)
		}
		readyIDs := strings.Split(strings.TrimRight(readyStdout, "\n"), "\n")
		readyCount := len(readyIDs)
		if readyIDs[0] == "" {
			readyCount = 0
		}

		// Get stats
		statsStdout, _, exitCode := runTick(t, dir, "stats", "--json")
		if exitCode != 0 {
			t.Fatalf("stats exit code = %d, want 0", exitCode)
		}

		var parsed map[string]any
		if err := json.Unmarshal([]byte(strings.TrimSpace(statsStdout)), &parsed); err != nil {
			t.Fatalf("invalid JSON: %v\nstdout: %s", err, statsStdout)
		}

		workflow := parsed["workflow"].(map[string]any)
		statsReady := int(workflow["ready"].(float64))
		statsBlocked := int(workflow["blocked"].(float64))

		if statsReady != readyCount {
			t.Errorf("stats ready = %d, list --ready count = %d; should match", statsReady, readyCount)
		}

		// Verify ready + blocked = open count
		byStatus := parsed["by_status"].(map[string]any)
		openCount := int(byStatus["open"].(float64))
		if statsReady+statsBlocked != openCount {
			t.Errorf("ready(%d) + blocked(%d) = %d, but open = %d; should match",
				statsReady, statsBlocked, statsReady+statsBlocked, openCount)
		}
	})

	t.Run("partial unblock: two blockers one cancelled still blocked", func(t *testing.T) {
		tasks := []task.Task{
			tasktest.New("tick-blk111", tasktest.Titled("Blocker cancelled"), tasktest.Cancelled()),
			tasktest.New("tick-blk222", tasktest.Titled("Blocker still open")),
			tasktest.New(
				"tick-dep111",
				tasktest.Titled("Partially unblocked"),
				tasktest.BlockedBy("tick-blk111", "tick-blk222"),
				tasktest.CreatedAt(now.Add(time.Second)),
			),
		}
		dir, _ := setupTickProjectWithTasks(t, tasks)

		stdout, _, exitCode := runTick(t, dir, "--pretty", "blocked")
		if exitCode != 0 {
			t.Fatalf("tick --pretty blocked exit code = %d, want 0", exitCode)
		}

		if !strings.Contains(stdout, "tick-dep111") {
			t.Errorf("tick --pretty blocked stdout = %q, want task with one open blocker remaining to appear in blocked", stdout)
		}
	})
}

func TestCancelUnblocksDependents(t *testing.T) {
	now := tasktest.Built

	t.Run("cancel unblocks single dependent moves to ready", func(t *testing.T) {
		tasks := []task.Task{
			tasktest.New("tick-blk111", tasktest.Titled("Blocker")),
			tasktest.New(
				"tick-dep111",
				tasktest.Titled("Dependent"),
				tasktest.BlockedBy("tick-blk111"),
				tasktest.CreatedAt(now.Add(time.Second)),
			),
		}
		dir, _ := setupTickProjectWithTasks(t, tasks)

		// Before cancel: dependent should be in blocked
		stdout, _, exitCode := runTick(t, dir, "--pretty", "blocked")
		if exitCode != 0 {
			t.Fatalf("tick --pretty blocked exit code = %d, want 0", exitCode)
		}
		if !strings.Contains(stdout, "tick-dep111") {
			t.Fatalf("tick --pretty blocked stdout = %q, want dependent to be blocked before cancel", stdout)
		}

		// Cancel the blocker
		if _, stderr, exitCode := runTick(t, dir, "cancel", "tick-blk111"); exitCode != 0 {
			t.Fatalf("cancel exit code = %d, want 0; stderr = %q", exitCode, stderr)
		}

		// After cancel: dependent should NOT be in blocked
		stdout, _, exitCode = runTick(t, dir, "--pretty", "blocked")
		if exitCode != 0 {
			t.Fatalf("tick --pretty blocked exit code = %d, want 0", exitCode)
		}
		if strings.Contains(stdout, "tick-dep111") {
			t.Errorf("tick --pretty blocked stdout = %q, want dependent to not appear in blocked after blocker cancelled", stdout)
		}

		// After cancel: dependent should be in ready
		stdout, _, exitCode = runTick(t, dir, "--pretty", "ready")
		if exitCode != 0 {
			t.Fatalf("tick --pretty ready exit code = %d, want 0", exitCode)
		}
		if !strings.Contains(stdout, "tick-dep111") {
			t.Errorf("tick --pretty ready stdout = %q, want dependent to appear in ready after blocker cancelled", stdout)
		}
	})

	t.Run("cancel unblocks multiple dependents", func(t *testing.T) {
		tasks := []task.Task{
			tasktest.New("tick-blk111", tasktest.Titled("Blocker")),
			tasktest.New(
				"tick-dep111",
				tasktest.Titled("Dependent 1"),
				tasktest.BlockedBy("tick-blk111"),
				tasktest.CreatedAt(now.Add(time.Second)),
			),
			tasktest.New(
				"tick-dep222",
				tasktest.Titled("Dependent 2"),
				tasktest.BlockedBy("tick-blk111"),
				tasktest.CreatedAt(now.Add(2*time.Second)),
			),
		}
		dir, _ := setupTickProjectWithTasks(t, tasks)

		// Cancel the blocker
		_, stderr, exitCode := runTick(t, dir, "cancel", "tick-blk111")
		if exitCode != 0 {
			t.Fatalf("cancel exit code = %d, want 0; stderr = %q", exitCode, stderr)
		}

		// Both dependents should appear in ready
		stdout, _, exitCode := runTick(t, dir, "--pretty", "ready")
		if exitCode != 0 {
			t.Fatalf("tick --pretty ready exit code = %d, want 0", exitCode)
		}
		if !strings.Contains(stdout, "tick-dep111") {
			t.Errorf("tick --pretty ready stdout = %q, want dependent 1 to appear in ready after blocker cancelled", stdout)
		}
		if !strings.Contains(stdout, "tick-dep222") {
			t.Errorf("tick --pretty ready stdout = %q, want dependent 2 to appear in ready after blocker cancelled", stdout)
		}

		// Neither should be in blocked
		stdout, _, exitCode = runTick(t, dir, "--pretty", "blocked")
		if exitCode != 0 {
			t.Fatalf("tick --pretty blocked exit code = %d, want 0", exitCode)
		}
		if strings.Contains(stdout, "tick-dep111") {
			t.Errorf("tick --pretty blocked stdout = %q, want dependent 1 to not appear in blocked after blocker cancelled", stdout)
		}
		if strings.Contains(stdout, "tick-dep222") {
			t.Errorf("tick --pretty blocked stdout = %q, want dependent 2 to not appear in blocked after blocker cancelled", stdout)
		}
	})

	t.Run("cancel does not unblock dependent still blocked by another", func(t *testing.T) {
		tasks := []task.Task{
			tasktest.New("tick-blk111", tasktest.Titled("Blocker 1")),
			tasktest.New("tick-blk222", tasktest.Titled("Blocker 2")),
			tasktest.New(
				"tick-dep111",
				tasktest.Titled("Dependent"),
				tasktest.BlockedBy("tick-blk111", "tick-blk222"),
				tasktest.CreatedAt(now.Add(time.Second)),
			),
		}
		dir, _ := setupTickProjectWithTasks(t, tasks)

		// Cancel only blocker 1
		_, stderr, exitCode := runTick(t, dir, "cancel", "tick-blk111")
		if exitCode != 0 {
			t.Fatalf("cancel exit code = %d, want 0; stderr = %q", exitCode, stderr)
		}

		// Dependent should still be in blocked (blocker 2 still open)
		stdout, _, exitCode := runTick(t, dir, "--pretty", "blocked")
		if exitCode != 0 {
			t.Fatalf("tick --pretty blocked exit code = %d, want 0", exitCode)
		}
		if !strings.Contains(stdout, "tick-dep111") {
			t.Errorf("tick --pretty blocked stdout = %q, want dependent to still appear in blocked (blocker 2 still open)", stdout)
		}

		// Dependent should NOT be in ready
		stdout, _, exitCode = runTick(t, dir, "--pretty", "ready")
		if exitCode != 0 {
			t.Fatalf("tick --pretty ready exit code = %d, want 0", exitCode)
		}
		if strings.Contains(stdout, "tick-dep111") {
			t.Errorf("tick --pretty ready stdout = %q, want dependent to not appear in ready (blocker 2 still open)", stdout)
		}
	})
}
