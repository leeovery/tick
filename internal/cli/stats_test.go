package cli

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/leeovery/tick/internal/task"
)

// runStats runs the tick stats command with the given args and returns stdout, stderr, and exit code.
func runStats(t *testing.T, dir string, args ...string) (stdout string, stderr string, exitCode int) {
	t.Helper()
	var stdoutBuf, stderrBuf bytes.Buffer
	app := &App{
		Stdout: &stdoutBuf,
		Stderr: &stderrBuf,
		Getwd:  func() (string, error) { return dir, nil },
		Clock:  testClock,
		IsTTY:  false, // default to TOON format
	}
	fullArgs := append([]string{"tick", "stats"}, args...)
	code := app.Run(t.Context(), fullArgs)
	return stdoutBuf.String(), stderrBuf.String(), code
}

func TestStats(t *testing.T) {
	now := time.Date(2026, 1, 19, 10, 0, 0, 0, time.UTC)
	closedTime := now.Add(time.Hour)

	t.Run("it counts tasks by status correctly", func(t *testing.T) {
		tasks := []task.Task{
			{ID: "tick-aaa111", Title: "Open task 1", Status: task.StatusOpen, Priority: 2, Created: now, Updated: now},
			{ID: "tick-aaa222", Title: "Open task 2", Status: task.StatusOpen, Priority: 2, Created: now.Add(time.Second), Updated: now.Add(time.Second)},
			{ID: "tick-bbb111", Title: "In progress", Status: task.StatusInProgress, Priority: 1, Created: now.Add(2 * time.Second), Updated: now.Add(2 * time.Second)},
			{ID: "tick-ccc111", Title: "Done task 1", Status: task.StatusDone, Priority: 2, Created: now.Add(3 * time.Second), Updated: now.Add(3 * time.Second), Closed: &closedTime},
			{ID: "tick-ccc222", Title: "Done task 2", Status: task.StatusDone, Priority: 3, Created: now.Add(4 * time.Second), Updated: now.Add(4 * time.Second), Closed: &closedTime},
			{ID: "tick-ccc333", Title: "Done task 3", Status: task.StatusDone, Priority: 0, Created: now.Add(5 * time.Second), Updated: now.Add(5 * time.Second), Closed: &closedTime},
			{ID: "tick-ddd111", Title: "Cancelled", Status: task.StatusCancelled, Priority: 4, Created: now.Add(6 * time.Second), Updated: now.Add(6 * time.Second), Closed: &closedTime},
		}
		dir, _ := setupTickProjectWithTasks(t, tasks)

		// Use --json for structured parsing.
		stdout, stderr, exitCode := runStats(t, dir, "--json")
		if exitCode != 0 {
			t.Fatalf("exit code = %d, want 0; stderr = %q", exitCode, stderr)
		}

		var parsed map[string]any
		if err := json.Unmarshal([]byte(strings.TrimSpace(stdout)), &parsed); err != nil {
			t.Fatalf("invalid JSON: %v\nstdout: %s", err, stdout)
		}

		if parsed["total"] != float64(7) {
			t.Errorf("total = %v, want 7", parsed["total"])
		}

		byStatus := parsed["by_status"].(map[string]any)
		if byStatus["open"] != float64(2) {
			t.Errorf("open = %v, want 2", byStatus["open"])
		}
		if byStatus["in_progress"] != float64(1) {
			t.Errorf("in_progress = %v, want 1", byStatus["in_progress"])
		}
		if byStatus["done"] != float64(3) {
			t.Errorf("done = %v, want 3", byStatus["done"])
		}
		if byStatus["cancelled"] != float64(1) {
			t.Errorf("cancelled = %v, want 1", byStatus["cancelled"])
		}
	})

	t.Run("it counts ready and blocked tasks correctly", func(t *testing.T) {
		// Setup (live = open or in_progress):
		// tick-aaa111: open, no blockers, no children => READY
		// tick-aaa222: open, blocked by tick-bbb111 (in_progress, unclosed) => BLOCKED
		// tick-bbb111: in_progress, no blockers, no children => READY leaf (widened gate)
		// tick-ccc111: open, has open child tick-ccc222 => BLOCKED (has open children)
		// tick-ccc222: open, child of tick-ccc111, no blockers => READY
		// tick-ddd111: done => neither
		tasks := []task.Task{
			{ID: "tick-aaa111", Title: "Ready leaf", Status: task.StatusOpen, Priority: 2, Created: now, Updated: now},
			{ID: "tick-aaa222", Title: "Blocked by dep", Status: task.StatusOpen, Priority: 2, BlockedBy: []task.ID{"tick-bbb111"}, Created: now.Add(time.Second), Updated: now.Add(time.Second)},
			{ID: "tick-bbb111", Title: "In progress blocker", Status: task.StatusInProgress, Priority: 1, Created: now.Add(2 * time.Second), Updated: now.Add(2 * time.Second)},
			{ID: "tick-ccc111", Title: "Parent with open child", Status: task.StatusOpen, Priority: 2, Created: now.Add(3 * time.Second), Updated: now.Add(3 * time.Second)},
			{ID: "tick-ccc222", Title: "Open child leaf", Status: task.StatusOpen, Priority: 2, Parent: "tick-ccc111", Created: now.Add(4 * time.Second), Updated: now.Add(4 * time.Second)},
			{ID: "tick-ddd111", Title: "Done task", Status: task.StatusDone, Priority: 2, Created: now.Add(5 * time.Second), Updated: now.Add(5 * time.Second), Closed: &closedTime},
		}
		dir, _ := setupTickProjectWithTasks(t, tasks)

		stdout, stderr, exitCode := runStats(t, dir, "--json")
		if exitCode != 0 {
			t.Fatalf("exit code = %d, want 0; stderr = %q", exitCode, stderr)
		}

		var parsed map[string]any
		if err := json.Unmarshal([]byte(strings.TrimSpace(stdout)), &parsed); err != nil {
			t.Fatalf("invalid JSON: %v\nstdout: %s", err, stdout)
		}

		workflow := parsed["workflow"].(map[string]any)
		// Ready: tick-aaa111 (open ready leaf) + tick-ccc222 (open ready child leaf)
		//   + tick-bbb111 (in_progress ready leaf) = 3
		if workflow["ready"] != float64(3) {
			t.Errorf("ready = %v, want 3", workflow["ready"])
		}
		// Blocked: tick-aaa222 (blocked by its in_progress, still-unclosed blocker tick-bbb111)
		//   + tick-ccc111 (has open child) = 2, derived as (Open 4 + InProgress 1) - Ready 3 = 2.
		if workflow["blocked"] != float64(2) {
			t.Errorf("blocked = %v, want 2", workflow["blocked"])
		}
	})

	t.Run("it derives a non-negative blocked count when ready exceeds open", func(t *testing.T) {
		// Several unblocked in_progress leaves (no blockers, no children) are all READY,
		// so Ready can exceed Open. Fixture:
		// tick-open01: open, unblocked leaf => READY (Open = 1)
		// tick-prog01/02/03: in_progress, unblocked leaves => READY (InProgress = 3)
		// Ready = 4 > Open = 1. Blocked = (Open 1 + InProgress 3) - Ready 4 = 0.
		// The old Open - Ready route would have gone negative (1 - 4 = -3).
		tasks := []task.Task{
			{ID: "tick-open01", Title: "Open ready leaf", Status: task.StatusOpen, Priority: 2, Created: now, Updated: now},
			{ID: "tick-prog01", Title: "In progress ready leaf 1", Status: task.StatusInProgress, Priority: 2, Created: now.Add(time.Second), Updated: now.Add(time.Second)},
			{ID: "tick-prog02", Title: "In progress ready leaf 2", Status: task.StatusInProgress, Priority: 2, Created: now.Add(2 * time.Second), Updated: now.Add(2 * time.Second)},
			{ID: "tick-prog03", Title: "In progress ready leaf 3", Status: task.StatusInProgress, Priority: 2, Created: now.Add(3 * time.Second), Updated: now.Add(3 * time.Second)},
		}
		dir, _ := setupTickProjectWithTasks(t, tasks)

		stdout, stderr, exitCode := runStats(t, dir, "--json")
		if exitCode != 0 {
			t.Fatalf("exit code = %d, want 0; stderr = %q", exitCode, stderr)
		}

		var parsed map[string]any
		if err := json.Unmarshal([]byte(strings.TrimSpace(stdout)), &parsed); err != nil {
			t.Fatalf("invalid JSON: %v\nstdout: %s", err, stdout)
		}

		byStatus := parsed["by_status"].(map[string]any)
		openCount := int(byStatus["open"].(float64))
		inProgressCount := int(byStatus["in_progress"].(float64))

		workflow := parsed["workflow"].(map[string]any)
		ready := int(workflow["ready"].(float64))
		blocked := int(workflow["blocked"].(float64))

		if openCount != 1 {
			t.Errorf("open = %d, want 1", openCount)
		}
		if inProgressCount != 3 {
			t.Errorf("in_progress = %d, want 3", inProgressCount)
		}
		if ready != 4 {
			t.Errorf("ready = %d, want 4 (Ready must exceed Open=1)", ready)
		}
		if ready <= openCount {
			t.Errorf("ready(%d) should exceed open(%d) to exercise the regression", ready, openCount)
		}
		// Blocked = (Open + InProgress) - Ready, and never negative.
		wantBlocked := (openCount + inProgressCount) - ready
		if blocked != wantBlocked {
			t.Errorf("blocked = %d, want %d ((Open %d + InProgress %d) - Ready %d)",
				blocked, wantBlocked, openCount, inProgressCount, ready)
		}
		if blocked < 0 {
			t.Errorf("blocked = %d, must never be negative", blocked)
		}
	})

	t.Run("it includes all 5 priority levels even at zero", func(t *testing.T) {
		// Only priority 2 tasks, others should be 0.
		tasks := []task.Task{
			{ID: "tick-aaa111", Title: "Task 1", Status: task.StatusOpen, Priority: 2, Created: now, Updated: now},
			{ID: "tick-aaa222", Title: "Task 2", Status: task.StatusOpen, Priority: 2, Created: now.Add(time.Second), Updated: now.Add(time.Second)},
		}
		dir, _ := setupTickProjectWithTasks(t, tasks)

		stdout, stderr, exitCode := runStats(t, dir, "--json")
		if exitCode != 0 {
			t.Fatalf("exit code = %d, want 0; stderr = %q", exitCode, stderr)
		}

		var parsed map[string]any
		if err := json.Unmarshal([]byte(strings.TrimSpace(stdout)), &parsed); err != nil {
			t.Fatalf("invalid JSON: %v\nstdout: %s", err, stdout)
		}

		byPriority := parsed["by_priority"].([]any)
		if len(byPriority) != 5 {
			t.Fatalf("by_priority length = %d, want 5", len(byPriority))
		}

		expectedCounts := []float64{0, 0, 2, 0, 0}
		for i, expected := range expectedCounts {
			entry := byPriority[i].(map[string]any)
			if entry["priority"] != float64(i) {
				t.Errorf("by_priority[%d].priority = %v, want %v", i, entry["priority"], i)
			}
			if entry["count"] != expected {
				t.Errorf("by_priority[%d].count = %v, want %v", i, entry["count"], expected)
			}
		}
	})

	t.Run("it returns all zeros for empty project", func(t *testing.T) {
		dir, _ := setupTickProject(t)

		stdout, stderr, exitCode := runStats(t, dir, "--json")
		if exitCode != 0 {
			t.Fatalf("exit code = %d, want 0; stderr = %q", exitCode, stderr)
		}

		var parsed map[string]any
		if err := json.Unmarshal([]byte(strings.TrimSpace(stdout)), &parsed); err != nil {
			t.Fatalf("invalid JSON: %v\nstdout: %s", err, stdout)
		}

		if parsed["total"] != float64(0) {
			t.Errorf("total = %v, want 0", parsed["total"])
		}

		byStatus := parsed["by_status"].(map[string]any)
		for _, key := range []string{"open", "in_progress", "done", "cancelled"} {
			if byStatus[key] != float64(0) {
				t.Errorf("by_status.%s = %v, want 0", key, byStatus[key])
			}
		}

		workflow := parsed["workflow"].(map[string]any)
		if workflow["ready"] != float64(0) {
			t.Errorf("workflow.ready = %v, want 0", workflow["ready"])
		}
		if workflow["blocked"] != float64(0) {
			t.Errorf("workflow.blocked = %v, want 0", workflow["blocked"])
		}

		byPriority := parsed["by_priority"].([]any)
		if len(byPriority) != 5 {
			t.Fatalf("by_priority length = %d, want 5", len(byPriority))
		}
		for i := range 5 {
			entry := byPriority[i].(map[string]any)
			if entry["count"] != float64(0) {
				t.Errorf("by_priority[%d].count = %v, want 0", i, entry["count"])
			}
		}
	})

	t.Run("it formats stats in TOON format", func(t *testing.T) {
		tasks := []task.Task{
			{ID: "tick-aaa111", Title: "Open task", Status: task.StatusOpen, Priority: 1, Created: now, Updated: now},
			{ID: "tick-bbb111", Title: "Done task", Status: task.StatusDone, Priority: 2, Created: now.Add(time.Second), Updated: now.Add(time.Second), Closed: &closedTime},
		}
		dir, _ := setupTickProjectWithTasks(t, tasks)

		// IsTTY=false defaults to TOON
		stdout, stderr, exitCode := runStats(t, dir)
		if exitCode != 0 {
			t.Fatalf("exit code = %d, want 0; stderr = %q", exitCode, stderr)
		}

		doc := decodeToonDoc(t, stdout)
		assertToonFields(t, doc, map[string]any{
			"total":       float64(2),
			"open":        float64(1),
			"in_progress": float64(0),
			"done":        float64(1),
			"cancelled":   float64(0),
			"ready":       float64(1),
			"blocked":     float64(0),
		})
		assertToonKeysAbsent(t, doc, "stats")

		rows := toonRows(t, doc, "by_priority")
		wantCounts := []float64{0, 1, 1, 0, 0}
		if len(rows) != len(wantCounts) {
			t.Fatalf("by_priority has %d rows, want %d", len(rows), len(wantCounts))
		}
		for i, row := range rows {
			if row["priority"] != float64(i) {
				t.Errorf("by_priority[%d].priority = %#v, want %d", i, row["priority"], i)
			}
			if row["count"] != wantCounts[i] {
				t.Errorf("by_priority[%d].count = %#v, want %v", i, row["count"], wantCounts[i])
			}
		}
	})

	t.Run("it decodes stats for a project with no tasks", func(t *testing.T) {
		dir, _ := setupTickProject(t)

		stdout, stderr, exitCode := runStats(t, dir)
		if exitCode != 0 {
			t.Fatalf("exit code = %d, want 0; stderr = %q", exitCode, stderr)
		}

		doc := decodeToonDoc(t, stdout)
		for _, key := range []string{"total", "open", "in_progress", "done", "cancelled", "ready", "blocked"} {
			if doc[key] != float64(0) {
				t.Errorf("%s = %#v, want 0", key, doc[key])
			}
		}

		rows := toonRows(t, doc, "by_priority")
		if len(rows) != 5 {
			t.Fatalf("by_priority has %d rows, want 5", len(rows))
		}
		for i, row := range rows {
			if row["priority"] != float64(i) || row["count"] != float64(0) {
				t.Errorf("by_priority[%d] = %#v, want priority %d and count 0", i, row, i)
			}
		}
	})

	t.Run("it formats stats in Pretty format with right-aligned numbers", func(t *testing.T) {
		tasks := []task.Task{
			{ID: "tick-aaa111", Title: "Open task", Status: task.StatusOpen, Priority: 1, Created: now, Updated: now},
			{ID: "tick-bbb111", Title: "Done task", Status: task.StatusDone, Priority: 2, Created: now.Add(time.Second), Updated: now.Add(time.Second), Closed: &closedTime},
		}
		dir, _ := setupTickProjectWithTasks(t, tasks)

		stdout, stderr, exitCode := runStats(t, dir, "--pretty")
		if exitCode != 0 {
			t.Fatalf("exit code = %d, want 0; stderr = %q", exitCode, stderr)
		}

		output := strings.TrimRight(stdout, "\n")
		// Should contain all groups
		if !strings.Contains(output, "Total:") {
			t.Error("missing Total: section")
		}
		if !strings.Contains(output, "Status:") {
			t.Error("missing Status: section")
		}
		if !strings.Contains(output, "Workflow:") {
			t.Error("missing Workflow: section")
		}
		if !strings.Contains(output, "Priority:") {
			t.Error("missing Priority: section")
		}
		// Numbers should be right-aligned (check exact format for known values)
		if !strings.Contains(output, "Total:        2") {
			t.Errorf("Total line not right-aligned as expected in:\n%s", output)
		}
		if !strings.Contains(output, "P0 (critical):  0") {
			t.Errorf("P0 line not present as expected in:\n%s", output)
		}
		if !strings.Contains(output, "P4 (backlog):   0") {
			t.Errorf("P4 line not present as expected in:\n%s", output)
		}
	})

	t.Run("it formats stats in JSON format with nested structure", func(t *testing.T) {
		tasks := []task.Task{
			{ID: "tick-aaa111", Title: "Open task", Status: task.StatusOpen, Priority: 1, Created: now, Updated: now},
			{ID: "tick-bbb111", Title: "Done task", Status: task.StatusDone, Priority: 2, Created: now.Add(time.Second), Updated: now.Add(time.Second), Closed: &closedTime},
		}
		dir, _ := setupTickProjectWithTasks(t, tasks)

		stdout, stderr, exitCode := runStats(t, dir, "--json")
		if exitCode != 0 {
			t.Fatalf("exit code = %d, want 0; stderr = %q", exitCode, stderr)
		}

		var parsed map[string]any
		if err := json.Unmarshal([]byte(strings.TrimSpace(stdout)), &parsed); err != nil {
			t.Fatalf("invalid JSON: %v\nstdout: %s", err, stdout)
		}

		// Verify nested structure has correct keys.
		if _, ok := parsed["total"]; !ok {
			t.Error("missing 'total' key")
		}
		if _, ok := parsed["by_status"]; !ok {
			t.Error("missing 'by_status' key")
		}
		if _, ok := parsed["workflow"]; !ok {
			t.Error("missing 'workflow' key")
		}
		if _, ok := parsed["by_priority"]; !ok {
			t.Error("missing 'by_priority' key")
		}

		// Verify values
		if parsed["total"] != float64(2) {
			t.Errorf("total = %v, want 2", parsed["total"])
		}

		byStatus := parsed["by_status"].(map[string]any)
		if byStatus["open"] != float64(1) {
			t.Errorf("by_status.open = %v, want 1", byStatus["open"])
		}
		if byStatus["done"] != float64(1) {
			t.Errorf("by_status.done = %v, want 1", byStatus["done"])
		}

		workflow := parsed["workflow"].(map[string]any)
		if workflow["ready"] != float64(1) {
			t.Errorf("workflow.ready = %v, want 1", workflow["ready"])
		}
	})

	t.Run("it suppresses output with --quiet", func(t *testing.T) {
		tasks := []task.Task{
			{ID: "tick-aaa111", Title: "Open task", Status: task.StatusOpen, Priority: 2, Created: now, Updated: now},
		}
		dir, _ := setupTickProjectWithTasks(t, tasks)

		stdout, stderr, exitCode := runStats(t, dir, "--quiet")
		if exitCode != 0 {
			t.Fatalf("exit code = %d, want 0; stderr = %q", exitCode, stderr)
		}

		if stdout != "" {
			t.Errorf("stdout should be empty with --quiet, got %q", stdout)
		}
	})
}
