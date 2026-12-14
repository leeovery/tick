package cli

import (
	"bytes"
	"strings"
	"testing"
	"time"

	"github.com/leeovery/tick/internal/task"
)

// runReady runs the tick ready command with the given args and returns stdout, stderr, and exit code.
// Uses IsTTY=true to default to PrettyFormatter for consistent test output.
func runReady(t *testing.T, dir string, args ...string) (stdout string, stderr string, exitCode int) {
	t.Helper()
	var stdoutBuf, stderrBuf bytes.Buffer
	app := &App{
		Stdout: &stdoutBuf,
		Stderr: &stderrBuf,
		Getwd:  func() (string, error) { return dir, nil },
		Clock:  testClock,
		IsTTY:  true,
	}
	fullArgs := append([]string{"tick", "ready"}, args...)
	code := app.Run(t.Context(), fullArgs)
	return stdoutBuf.String(), stderrBuf.String(), code
}

func TestReady(t *testing.T) {
	now := time.Date(2026, 1, 19, 10, 0, 0, 0, time.UTC)

	t.Run("it returns open task with no blockers and no children", func(t *testing.T) {
		tasks := []task.Task{
			{ID: "tick-aaa111", Title: "Simple task", Status: task.StatusOpen, Priority: 2, Created: now, Updated: now},
		}
		dir, _ := setupTickProjectWithTasks(t, tasks)

		stdout, stderr, exitCode := runReady(t, dir)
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
			{ID: "tick-blk111", Title: "Blocker open", Status: task.StatusOpen, Priority: 2, Created: now, Updated: now},
			{ID: "tick-dep111", Title: "Depends on open", Status: task.StatusOpen, Priority: 2, BlockedBy: []task.ID{"tick-blk111"}, Created: now.Add(time.Second), Updated: now.Add(time.Second)},
		}
		dir, _ := setupTickProjectWithTasks(t, tasks)

		stdout, _, exitCode := runReady(t, dir)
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
			{ID: "tick-blk111", Title: "Blocker in progress", Status: task.StatusInProgress, Priority: 2, Created: now, Updated: now},
			{ID: "tick-dep111", Title: "Depends on in_progress", Status: task.StatusOpen, Priority: 2, BlockedBy: []task.ID{"tick-blk111"}, Created: now.Add(time.Second), Updated: now.Add(time.Second)},
		}
		dir, _ := setupTickProjectWithTasks(t, tasks)

		stdout, _, exitCode := runReady(t, dir)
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
			{ID: "tick-blk111", Title: "Blocker done", Status: task.StatusDone, Priority: 2, Created: now, Updated: now, Closed: &closedTime},
			{ID: "tick-dep111", Title: "Unblocked", Status: task.StatusOpen, Priority: 2, BlockedBy: []task.ID{"tick-blk111"}, Created: now.Add(time.Second), Updated: now.Add(time.Second)},
		}
		dir, _ := setupTickProjectWithTasks(t, tasks)

		stdout, _, exitCode := runReady(t, dir)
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
			{ID: "tick-blk111", Title: "Blocker cancelled", Status: task.StatusCancelled, Priority: 2, Created: now, Updated: now, Closed: &closedTime},
			{ID: "tick-dep111", Title: "Unblocked by cancel", Status: task.StatusOpen, Priority: 2, BlockedBy: []task.ID{"tick-blk111"}, Created: now.Add(time.Second), Updated: now.Add(time.Second)},
		}
		dir, _ := setupTickProjectWithTasks(t, tasks)

		stdout, _, exitCode := runReady(t, dir)
		if exitCode != 0 {
			t.Fatalf("exit code = %d, want 0", exitCode)
		}

		if !strings.Contains(stdout, "tick-dep111") {
			t.Error("task with all blockers cancelled should appear in ready")
		}
	})

	t.Run("it excludes parent with open children", func(t *testing.T) {
		tasks := []task.Task{
			{ID: "tick-parent", Title: "Parent task", Status: task.StatusOpen, Priority: 2, Created: now, Updated: now},
			{ID: "tick-child1", Title: "Open child", Status: task.StatusOpen, Priority: 2, Parent: "tick-parent", Created: now.Add(time.Second), Updated: now.Add(time.Second)},
		}
		dir, _ := setupTickProjectWithTasks(t, tasks)

		stdout, _, exitCode := runReady(t, dir)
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
			{ID: "tick-parent", Title: "Parent task", Status: task.StatusOpen, Priority: 2, Created: now, Updated: now},
			{ID: "tick-child1", Title: "In progress child", Status: task.StatusInProgress, Priority: 2, Parent: "tick-parent", Created: now.Add(time.Second), Updated: now.Add(time.Second)},
		}
		dir, _ := setupTickProjectWithTasks(t, tasks)

		stdout, _, exitCode := runReady(t, dir)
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
			{ID: "tick-parent", Title: "Parent task", Status: task.StatusOpen, Priority: 2, Created: now, Updated: now},
			{ID: "tick-child1", Title: "Done child", Status: task.StatusDone, Priority: 2, Parent: "tick-parent", Created: now.Add(time.Second), Updated: now.Add(time.Second), Closed: &closedTime},
			{ID: "tick-child2", Title: "Cancelled child", Status: task.StatusCancelled, Priority: 2, Parent: "tick-parent", Created: now.Add(2 * time.Second), Updated: now.Add(2 * time.Second), Closed: &closedTime},
		}
		dir, _ := setupTickProjectWithTasks(t, tasks)

		stdout, _, exitCode := runReady(t, dir)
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
			{ID: "tick-aaa111", Title: "In progress", Status: task.StatusInProgress, Priority: 2, Created: now, Updated: now},
		}
		dir, _ := setupTickProjectWithTasks(t, tasks)

		stdout, _, exitCode := runReady(t, dir)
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
			{ID: "tick-aaa111", Title: "Done task", Status: task.StatusDone, Priority: 2, Created: now, Updated: now, Closed: &closedTime},
		}
		dir, _ := setupTickProjectWithTasks(t, tasks)

		stdout, _, exitCode := runReady(t, dir)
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
			{ID: "tick-aaa111", Title: "Cancelled task", Status: task.StatusCancelled, Priority: 2, Created: now, Updated: now, Closed: &closedTime},
		}
		dir, _ := setupTickProjectWithTasks(t, tasks)

		stdout, _, exitCode := runReady(t, dir)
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
			{ID: "tick-gp0001", Title: "Grandparent", Status: task.StatusOpen, Priority: 2, Created: now, Updated: now},
			{ID: "tick-par001", Title: "Parent", Status: task.StatusOpen, Priority: 2, Parent: "tick-gp0001", Created: now.Add(time.Second), Updated: now.Add(time.Second)},
			{ID: "tick-child1", Title: "Leaf child", Status: task.StatusOpen, Priority: 2, Parent: "tick-par001", Created: now.Add(2 * time.Second), Updated: now.Add(2 * time.Second)},
		}
		dir, _ := setupTickProjectWithTasks(t, tasks)

		stdout, _, exitCode := runReady(t, dir)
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
			{ID: "tick-aaa111", Title: "Done task", Status: task.StatusDone, Priority: 2, Created: now, Updated: now, Closed: &closedTime},
		}
		dir, _ := setupTickProjectWithTasks(t, tasks)

		stdout, _, exitCode := runReady(t, dir)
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
			{ID: "tick-low111", Title: "Low priority old", Status: task.StatusOpen, Priority: 3, Created: now, Updated: now},
			{ID: "tick-hi2222", Title: "High priority new", Status: task.StatusOpen, Priority: 1, Created: now.Add(time.Second), Updated: now.Add(time.Second)},
			{ID: "tick-low222", Title: "Low priority new", Status: task.StatusOpen, Priority: 3, Created: now.Add(2 * time.Second), Updated: now.Add(2 * time.Second)},
			{ID: "tick-hi1111", Title: "High priority old", Status: task.StatusOpen, Priority: 1, Created: now, Updated: now},
		}
		dir, _ := setupTickProjectWithTasks(t, tasks)

		stdout, _, exitCode := runReady(t, dir)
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
			{ID: "tick-prog01", Title: "In progress worse priority", Status: task.StatusInProgress, Priority: 3, Created: now, Updated: now},
			{ID: "tick-prog02", Title: "In progress better priority", Status: task.StatusInProgress, Priority: 1, Created: now.Add(time.Second), Updated: now.Add(time.Second)},
			{ID: "tick-open01", Title: "Open best priority", Status: task.StatusOpen, Priority: 0, Created: now.Add(2 * time.Second), Updated: now.Add(2 * time.Second)},
			{ID: "tick-open02", Title: "Open worse priority", Status: task.StatusOpen, Priority: 2, Created: now.Add(3 * time.Second), Updated: now.Add(3 * time.Second)},
		}
		dir, _ := setupTickProjectWithTasks(t, tasks)

		stdout, _, exitCode := runReady(t, dir)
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
			{ID: "tick-prog01", Title: "In progress worse priority", Status: task.StatusInProgress, Priority: 3, Created: now, Updated: now},
			{ID: "tick-open01", Title: "Open best priority", Status: task.StatusOpen, Priority: 0, Created: now.Add(time.Second), Updated: now.Add(time.Second)},
		}
		dir, _ := setupTickProjectWithTasks(t, tasks)

		stdout, _, exitCode := runList(t, dir, "--ready")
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
			{ID: "tick-prog01", Title: "In progress worse priority", Status: task.StatusInProgress, Priority: 3, Created: now, Updated: now},
			{ID: "tick-open01", Title: "Open best priority", Status: task.StatusOpen, Priority: 0, Created: now.Add(time.Second), Updated: now.Add(time.Second)},
		}
		dir, _ := setupTickProjectWithTasks(t, tasks)

		stdout, _, exitCode := runReady(t, dir, "--count", "1", "--quiet")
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
			{ID: "tick-open01", Title: "Open best priority", Status: task.StatusOpen, Priority: 0, Created: now, Updated: now},
			{ID: "tick-open02", Title: "Open worse priority", Status: task.StatusOpen, Priority: 2, Created: now.Add(time.Second), Updated: now.Add(time.Second)},
		}
		dir, _ := setupTickProjectWithTasks(t, tasks)

		stdout, _, exitCode := runReady(t, dir, "--count", "1", "--quiet")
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
			{ID: "tick-aaa111", Title: "Setup Sanctum", Status: task.StatusOpen, Priority: 1, Created: now, Updated: now},
			{ID: "tick-bbb222", Title: "Login endpoint", Status: task.StatusOpen, Priority: 2, Created: now.Add(time.Second), Updated: now.Add(time.Second)},
		}
		dir, _ := setupTickProjectWithTasks(t, tasks)

		stdout, _, exitCode := runReady(t, dir)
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

		stdout, _, exitCode := runReady(t, dir)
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
			{ID: "tick-aaa111", Title: "First", Status: task.StatusOpen, Priority: 1, Created: now, Updated: now},
			{ID: "tick-bbb222", Title: "Second", Status: task.StatusOpen, Priority: 2, Created: now.Add(time.Second), Updated: now.Add(time.Second)},
		}
		dir, _ := setupTickProjectWithTasks(t, tasks)

		stdout, _, exitCode := runReady(t, dir, "--quiet")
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
			{ID: "tick-phase1", Title: "Phase 1", Status: task.StatusOpen, Priority: 2, Created: now, Updated: now},
			{ID: "tick-phase2", Title: "Phase 2", Status: task.StatusOpen, Priority: 2, BlockedBy: []task.ID{"tick-phase1"}, Created: now.Add(time.Second), Updated: now.Add(time.Second)},
			{ID: "tick-sub00a", Title: "Subtask A", Status: task.StatusOpen, Priority: 2, Parent: "tick-phase2", Created: now.Add(2 * time.Second), Updated: now.Add(2 * time.Second)},
		}
		dir, _ := setupTickProjectWithTasks(t, tasks)

		stdout, _, exitCode := runReady(t, dir)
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
			{ID: "tick-blkr01", Title: "Blocker", Status: task.StatusOpen, Priority: 2, Created: now, Updated: now},
			{ID: "tick-gp0001", Title: "Grandparent", Status: task.StatusOpen, Priority: 2, BlockedBy: []task.ID{"tick-blkr01"}, Created: now.Add(time.Second), Updated: now.Add(time.Second)},
			{ID: "tick-par001", Title: "Parent", Status: task.StatusOpen, Priority: 2, Parent: "tick-gp0001", Created: now.Add(2 * time.Second), Updated: now.Add(2 * time.Second)},
			{ID: "tick-gc0001", Title: "Grandchild", Status: task.StatusOpen, Priority: 2, Parent: "tick-par001", Created: now.Add(3 * time.Second), Updated: now.Add(3 * time.Second)},
		}
		dir, _ := setupTickProjectWithTasks(t, tasks)

		stdout, _, exitCode := runReady(t, dir)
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
			{ID: "tick-phase1", Title: "Phase 1", Status: task.StatusOpen, Priority: 2, Created: now, Updated: now},
			{ID: "tick-phase2", Title: "Phase 2", Status: task.StatusOpen, Priority: 2, BlockedBy: []task.ID{"tick-phase1"}, Created: now.Add(time.Second), Updated: now.Add(time.Second)},
			{ID: "tick-grp00a", Title: "Group A", Status: task.StatusOpen, Priority: 2, Parent: "tick-phase2", Created: now.Add(2 * time.Second), Updated: now.Add(2 * time.Second)},
			{ID: "tick-sub00x", Title: "Subtask X", Status: task.StatusOpen, Priority: 2, Parent: "tick-grp00a", Created: now.Add(3 * time.Second), Updated: now.Add(3 * time.Second)},
		}
		dir, _ := setupTickProjectWithTasks(t, tasks)

		stdout, _, exitCode := runReady(t, dir)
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
			{ID: "tick-phase1", Title: "Phase 1", Status: task.StatusDone, Priority: 2, Created: now, Updated: now, Closed: &closedTime},
			{ID: "tick-phase2", Title: "Phase 2", Status: task.StatusOpen, Priority: 2, BlockedBy: []task.ID{"tick-phase1"}, Created: now.Add(time.Second), Updated: now.Add(time.Second)},
			{ID: "tick-sub00a", Title: "Subtask A", Status: task.StatusOpen, Priority: 2, Parent: "tick-phase2", Created: now.Add(2 * time.Second), Updated: now.Add(2 * time.Second)},
		}
		dir, _ := setupTickProjectWithTasks(t, tasks)

		stdout, _, exitCode := runReady(t, dir)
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
			{ID: "tick-root01", Title: "Root task", Status: task.StatusOpen, Priority: 2, Created: now, Updated: now},
		}
		dir, _ := setupTickProjectWithTasks(t, tasks)

		stdout, _, exitCode := runReady(t, dir)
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
			{ID: "tick-free01", Title: "Free in progress", Status: task.StatusInProgress, Priority: 2, Created: now, Updated: now},
			// Blocker (open) and a blocked in_progress dependent → blocked, absent from ready.
			{ID: "tick-blk111", Title: "Blocker", Status: task.StatusOpen, Priority: 2, Created: now.Add(time.Second), Updated: now.Add(time.Second)},
			{ID: "tick-stuk01", Title: "Stuck in progress", Status: task.StatusInProgress, Priority: 2, BlockedBy: []task.ID{"tick-blk111"}, Created: now.Add(2 * time.Second), Updated: now.Add(2 * time.Second)},
		}
		dir, _ := setupTickProjectWithTasks(t, tasks)

		readyOut, _, exitCode := runReady(t, dir)
		if exitCode != 0 {
			t.Fatalf("ready exit code = %d, want 0", exitCode)
		}
		blockedOut, _, exitCode := runBlocked(t, dir)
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
			{ID: "tick-open01", Title: "Open leaf", Status: task.StatusOpen, Priority: 2, Created: now, Updated: now},
			{ID: "tick-prog01", Title: "In progress leaf", Status: task.StatusInProgress, Priority: 2, Created: now.Add(time.Second), Updated: now.Add(time.Second)},
		}
		dir, _ := setupTickProjectWithTasks(t, tasks)

		stdout, _, exitCode := runReady(t, dir, "--status", "open")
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
			{ID: "tick-open01", Title: "Open leaf", Status: task.StatusOpen, Priority: 2, Created: now, Updated: now},
			{ID: "tick-prog01", Title: "In progress leaf", Status: task.StatusInProgress, Priority: 2, Created: now.Add(time.Second), Updated: now.Add(time.Second)},
		}
		dir, _ := setupTickProjectWithTasks(t, tasks)

		stdout, _, exitCode := runReady(t, dir, "--status", "in_progress")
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
