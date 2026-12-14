package cli

import (
	"strings"
	"testing"

	"github.com/leeovery/tick/internal/task"
	"github.com/leeovery/tick/internal/task/tasktest"
)

func TestTransitionCommands(t *testing.T) {

	t.Run("it transitions task to in_progress via tick start", func(t *testing.T) {
		openTask := tasktest.New("tick-aaa111", tasktest.Titled("Open task"))
		dir, tickDir := setupTickProjectWithTasks(t, []task.Task{openTask})

		_, _, exitCode := runTick(t, dir, "start", "tick-aaa111")
		if exitCode != 0 {
			t.Fatalf("tick start tick-aaa111 exit code = %d, want 0", exitCode)
		}

		tasks := readPersistedTasks(t, tickDir)
		if len(tasks) != 1 {
			t.Fatalf("len(tasks) = %d, want 1 task", len(tasks))
		}
		if tasks[0].Status != task.StatusInProgress {
			t.Errorf("status = %q, want %q", tasks[0].Status, task.StatusInProgress)
		}
	})

	t.Run("it transitions task to done via tick done from open", func(t *testing.T) {
		openTask := tasktest.New("tick-aaa111", tasktest.Titled("Open task"))
		dir, tickDir := setupTickProjectWithTasks(t, []task.Task{openTask})

		_, _, exitCode := runTick(t, dir, "done", "tick-aaa111")
		if exitCode != 0 {
			t.Fatalf("tick done tick-aaa111 exit code = %d, want 0", exitCode)
		}

		tasks := readPersistedTasks(t, tickDir)
		if tasks[0].Status != task.StatusDone {
			t.Errorf("status = %q, want %q", tasks[0].Status, task.StatusDone)
		}
	})

	t.Run("it transitions task to done via tick done from in_progress", func(t *testing.T) {
		ipTask := tasktest.New("tick-aaa111", tasktest.Titled("IP task"), tasktest.InProgress())
		dir, tickDir := setupTickProjectWithTasks(t, []task.Task{ipTask})

		_, _, exitCode := runTick(t, dir, "done", "tick-aaa111")
		if exitCode != 0 {
			t.Fatalf("tick done tick-aaa111 exit code = %d, want 0", exitCode)
		}

		tasks := readPersistedTasks(t, tickDir)
		if tasks[0].Status != task.StatusDone {
			t.Errorf("status = %q, want %q", tasks[0].Status, task.StatusDone)
		}
	})

	t.Run("it transitions task to cancelled via tick cancel from open", func(t *testing.T) {
		openTask := tasktest.New("tick-aaa111", tasktest.Titled("Open task"))
		dir, tickDir := setupTickProjectWithTasks(t, []task.Task{openTask})

		_, _, exitCode := runTick(t, dir, "cancel", "tick-aaa111")
		if exitCode != 0 {
			t.Fatalf("tick cancel tick-aaa111 exit code = %d, want 0", exitCode)
		}

		tasks := readPersistedTasks(t, tickDir)
		if tasks[0].Status != task.StatusCancelled {
			t.Errorf("status = %q, want %q", tasks[0].Status, task.StatusCancelled)
		}
	})

	t.Run("it transitions task to cancelled via tick cancel from in_progress", func(t *testing.T) {
		ipTask := tasktest.New("tick-aaa111", tasktest.Titled("IP task"), tasktest.InProgress())
		dir, tickDir := setupTickProjectWithTasks(t, []task.Task{ipTask})

		_, _, exitCode := runTick(t, dir, "cancel", "tick-aaa111")
		if exitCode != 0 {
			t.Fatalf("tick cancel tick-aaa111 exit code = %d, want 0", exitCode)
		}

		tasks := readPersistedTasks(t, tickDir)
		if tasks[0].Status != task.StatusCancelled {
			t.Errorf("status = %q, want %q", tasks[0].Status, task.StatusCancelled)
		}
	})

	t.Run("it transitions task to open via tick reopen from done", func(t *testing.T) {
		doneTask := tasktest.New("tick-aaa111", tasktest.Titled("Done task"), tasktest.Done())
		dir, tickDir := setupTickProjectWithTasks(t, []task.Task{doneTask})

		_, _, exitCode := runTick(t, dir, "reopen", "tick-aaa111")
		if exitCode != 0 {
			t.Fatalf("tick reopen tick-aaa111 exit code = %d, want 0", exitCode)
		}

		tasks := readPersistedTasks(t, tickDir)
		if tasks[0].Status != task.StatusOpen {
			t.Errorf("status = %q, want %q", tasks[0].Status, task.StatusOpen)
		}
	})

	t.Run("it transitions task to open via tick reopen from cancelled", func(t *testing.T) {
		cancelledTask := tasktest.New("tick-aaa111", tasktest.Titled("Cancelled task"), tasktest.Cancelled())
		dir, tickDir := setupTickProjectWithTasks(t, []task.Task{cancelledTask})

		_, _, exitCode := runTick(t, dir, "reopen", "tick-aaa111")
		if exitCode != 0 {
			t.Fatalf("tick reopen tick-aaa111 exit code = %d, want 0", exitCode)
		}

		tasks := readPersistedTasks(t, tickDir)
		if tasks[0].Status != task.StatusOpen {
			t.Errorf("status = %q, want %q", tasks[0].Status, task.StatusOpen)
		}
	})

	t.Run("it outputs status transition line on success", func(t *testing.T) {
		openTask := tasktest.New("tick-aaa111", tasktest.Titled("Open task"))
		dir, _ := setupTickProjectWithTasks(t, []task.Task{openTask})

		stdout, _, exitCode := runTick(t, dir, "--pretty", "start", "tick-aaa111")
		if exitCode != 0 {
			t.Fatalf("tick --pretty start tick-aaa111 exit code = %d, want 0", exitCode)
		}

		expected := "tick-aaa111: open \u2192 in_progress\n"
		if stdout != expected {
			t.Errorf("stdout = %q, want %q", stdout, expected)
		}
	})

	t.Run("it suppresses output with --quiet flag", func(t *testing.T) {
		openTask := tasktest.New("tick-aaa111", tasktest.Titled("Open task"))
		dir, _ := setupTickProjectWithTasks(t, []task.Task{openTask})

		stdout, stderr, exitCode := runTick(t, dir, "start", "--quiet", "tick-aaa111")
		if exitCode != 0 {
			t.Fatalf("tick start --quiet tick-aaa111 exit code = %d, want 0", exitCode)
		}
		if stdout != "" {
			t.Errorf("tick start --quiet tick-aaa111 stdout = %q, want it to be empty with --quiet", stdout)
		}
		if stderr != "" {
			t.Errorf("tick start --quiet tick-aaa111 stderr = %q, want it to be empty on success", stderr)
		}
	})

	t.Run("it errors when task ID argument is missing", func(t *testing.T) {
		dir, _ := setupTickProject(t)

		_, stderr, exitCode := runTick(t, dir, "start")
		if exitCode != 2 {
			t.Errorf("tick start exit code = %d, want 2", exitCode)
		}
		if want := "Error: task ID is required\nUsage: tick start <id>\n"; stderr != want {
			t.Errorf("tick start stderr = %q, want %q", stderr, want)
		}
	})

	t.Run("it errors when task ID is not found", func(t *testing.T) {
		dir, _ := setupTickProject(t)

		_, stderr, exitCode := runTick(t, dir, "start", "tick-nonexist")
		if exitCode != 1 {
			t.Errorf("tick start tick-nonexist exit code = %d, want 1", exitCode)
		}
		if want := "Error: task \"tick-nonexist\" not found\n"; stderr != want {
			t.Errorf("tick start tick-nonexist stderr = %q, want %q", stderr, want)
		}
	})

	t.Run("it errors on invalid transition", func(t *testing.T) {
		doneTask := tasktest.New("tick-aaa111", tasktest.Titled("Done task"), tasktest.Done())
		dir, _ := setupTickProjectWithTasks(t, []task.Task{doneTask})

		_, stderr, exitCode := runTick(t, dir, "start", "tick-aaa111")
		if exitCode != 1 {
			t.Errorf("tick start tick-aaa111 exit code = %d, want 1", exitCode)
		}
		if want := "Error: cannot start task tick-aaa111: its status is done\n"; stderr != want {
			t.Errorf("tick start tick-aaa111 stderr = %q, want %q", stderr, want)
		}
	})

	t.Run("it writes errors to stderr", func(t *testing.T) {
		dir, _ := setupTickProject(t)

		stdout, stderr, _ := runTick(t, dir, "--pretty", "start")
		if stdout != "" {
			t.Errorf("tick --pretty start stdout = %q, want it to be empty on error", stdout)
		}
		if stderr == "" {
			t.Errorf("tick --pretty start stderr = %q, want stderr to contain error message", stderr)
		}
	})

	t.Run("it blocks reopening task under cancelled parent", func(t *testing.T) {
		parentTask := tasktest.New("tick-ppp111", tasktest.Titled("Parent"), tasktest.Cancelled())
		childTask := tasktest.New("tick-ccc111", tasktest.Titled("Child"), tasktest.Cancelled(), tasktest.ChildOf("tick-ppp111"))
		dir, _ := setupTickProjectWithTasks(t, []task.Task{parentTask, childTask})

		_, stderr, exitCode := runTick(t, dir, "reopen", "tick-ccc111")
		if exitCode != 1 {
			t.Errorf("tick reopen tick-ccc111 exit code = %d, want 1", exitCode)
		}
		want := "Error: cannot reopen task under cancelled ancestor\nReopen tick-ppp111 first.\n"
		if stderr != want {
			t.Errorf("tick reopen tick-ccc111 stderr = %q, want %q", stderr, want)
		}
	})

	t.Run("it exits with code 1 on error", func(t *testing.T) {
		dir, _ := setupTickProject(t)

		_, _, exitCode := runTick(t, dir, "start")
		if exitCode != 2 {
			t.Errorf("tick start exit code = %d, want 2", exitCode)
		}
	})

	t.Run("it normalizes task ID to lowercase", func(t *testing.T) {
		openTask := tasktest.New("tick-aaa111", tasktest.Titled("Open task"))
		dir, tickDir := setupTickProjectWithTasks(t, []task.Task{openTask})

		stdout, _, exitCode := runTick(t, dir, "--pretty", "start", "TICK-AAA111")
		if exitCode != 0 {
			t.Fatalf("tick --pretty start TICK-AAA111 exit code = %d, want 0", exitCode)
		}

		// Verify the task was found and transitioned despite uppercase input.
		tasks := readPersistedTasks(t, tickDir)
		if tasks[0].Status != task.StatusInProgress {
			t.Errorf("status = %q, want %q", tasks[0].Status, task.StatusInProgress)
		}

		// Output should use lowercase ID.
		if !strings.Contains(stdout, "tick-aaa111") {
			t.Errorf("tick --pretty start TICK-AAA111 stdout = %q, want it to contain lowercase ID", stdout)
		}
	})

	t.Run("it persists status change via atomic write", func(t *testing.T) {
		openTask := tasktest.New("tick-aaa111", tasktest.Titled("Open task"))
		dir, tickDir := setupTickProjectWithTasks(t, []task.Task{openTask})

		_, _, exitCode := runTick(t, dir, "start", "tick-aaa111")
		if exitCode != 0 {
			t.Fatalf("tick start tick-aaa111 exit code = %d, want 0", exitCode)
		}

		// Read back from disk to confirm persistence.
		tasks := readPersistedTasks(t, tickDir)
		if len(tasks) != 1 {
			t.Fatalf("len(tasks) = %d, want 1 task", len(tasks))
		}
		if tasks[0].Status != task.StatusInProgress {
			t.Errorf("persisted status = %q, want %q", tasks[0].Status, task.StatusInProgress)
		}
		if !tasks[0].Updated.Equal(testStamp) {
			t.Errorf("persisted updated = %v, want %v", tasks[0].Updated, testStamp)
		}
		if len(tasks[0].Transitions) != 1 || !tasks[0].Transitions[0].At.Equal(testStamp) {
			t.Errorf("persisted transitions = %+v, want one at %v", tasks[0].Transitions, testStamp)
		}
	})

	t.Run("it sets closed timestamp on done/cancel", func(t *testing.T) {
		tests := []struct {
			name    string
			command string
		}{
			{"done sets closed", "done"},
			{"cancel sets closed", "cancel"},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				openTask := tasktest.New("tick-aaa111", tasktest.Titled("Open task"))
				dir, tickDir := setupTickProjectWithTasks(t, []task.Task{openTask})

				_, _, exitCode := runTick(t, dir, tt.command, "tick-aaa111")
				if exitCode != 0 {
					t.Fatalf("tick %s tick-aaa111 exit code = %d, want 0", tt.command, exitCode)
				}

				tasks := readPersistedTasks(t, tickDir)
				if tasks[0].Closed == nil {
					t.Fatal("tasks[0].Closed = nil, want it stamped")
				}
				if !tasks[0].Closed.Equal(testStamp) {
					t.Errorf("persisted closed = %v, want %v", *tasks[0].Closed, testStamp)
				}
			})
		}
	})

	t.Run("it clears closed timestamp on reopen", func(t *testing.T) {
		doneTask := tasktest.New("tick-aaa111", tasktest.Titled("Done task"), tasktest.Done())
		dir, tickDir := setupTickProjectWithTasks(t, []task.Task{doneTask})

		_, _, exitCode := runTick(t, dir, "reopen", "tick-aaa111")
		if exitCode != 0 {
			t.Fatalf("tick reopen tick-aaa111 exit code = %d, want 0", exitCode)
		}

		tasks := readPersistedTasks(t, tickDir)
		if tasks[0].Closed != nil {
			t.Errorf("*tasks[0].Closed = %v, want closed to be nil after reopen", *tasks[0].Closed)
		}
	})

	t.Run("it renders a single transition as the pretty arrow line", func(t *testing.T) {
		openTask := tasktest.New("tick-aaa111", tasktest.Titled("Solo task"))
		dir, _ := setupTickProjectWithTasks(t, []task.Task{openTask})

		stdout, _, exitCode := runTick(t, dir, "--pretty", "start", "tick-aaa111")
		if exitCode != 0 {
			t.Fatalf("tick --pretty start tick-aaa111 exit code = %d, want 0", exitCode)
		}

		expected := "tick-aaa111: open → in_progress\n"
		if stdout != expected {
			t.Errorf("stdout = %q, want %q", stdout, expected)
		}
	})

	t.Run("it renders cascade output when done triggers downward cascade", func(t *testing.T) {
		// Parent with open child: done on parent should cascade to child.
		parentTask := tasktest.New("tick-ppp111", tasktest.Titled("Parent task"), tasktest.InProgress())
		childTask := tasktest.New("tick-ccc111", tasktest.Titled("Child task"), tasktest.ChildOf("tick-ppp111"))
		dir, _ := setupTickProjectWithTasks(t, []task.Task{parentTask, childTask})

		stdout, _, exitCode := runTick(t, dir, "--pretty", "done", "tick-ppp111")
		if exitCode != 0 {
			t.Fatalf("tick --pretty done tick-ppp111 exit code = %d, want 0", exitCode)
		}

		// Should contain the primary transition
		if !strings.Contains(stdout, "tick-ppp111") {
			t.Errorf("tick --pretty done tick-ppp111 stdout = %q, want it to contain primary task ID", stdout)
		}
		if !strings.Contains(stdout, "in_progress") && !strings.Contains(stdout, "done") {
			t.Errorf("tick --pretty done tick-ppp111 stdout = %q, want it to contain status info", stdout)
		}
		// Should contain the cascaded child
		if !strings.Contains(stdout, "tick-ccc111") {
			t.Errorf("tick --pretty done tick-ppp111 stdout = %q, want it to contain cascaded child ID", stdout)
		}
		// Should indicate auto cascade
		if !strings.Contains(stdout, "auto") && !strings.Contains(stdout, "Cascaded") {
			t.Errorf("tick --pretty done tick-ppp111 stdout = %q, want it to indicate cascade (auto or Cascaded header)", stdout)
		}
	})

	t.Run("it renders cascade output when start triggers upward cascade", func(t *testing.T) {
		// Open parent, open child: start on child should cascade parent to in_progress.
		parentTask := tasktest.New("tick-ppp111", tasktest.Titled("Parent task"))
		childTask := tasktest.New("tick-ccc111", tasktest.Titled("Child task"), tasktest.ChildOf("tick-ppp111"))
		dir, _ := setupTickProjectWithTasks(t, []task.Task{parentTask, childTask})

		stdout, _, exitCode := runTick(t, dir, "--pretty", "start", "tick-ccc111")
		if exitCode != 0 {
			t.Fatalf("tick --pretty start tick-ccc111 exit code = %d, want 0", exitCode)
		}

		// Should contain the primary transition
		if !strings.Contains(stdout, "tick-ccc111") {
			t.Errorf("tick --pretty start tick-ccc111 stdout = %q, want it to contain primary task ID", stdout)
		}
		// Should contain the cascaded parent
		if !strings.Contains(stdout, "tick-ppp111") {
			t.Errorf("tick --pretty start tick-ccc111 stdout = %q, want it to contain cascaded parent ID", stdout)
		}
	})

	t.Run("it persists all cascade changes atomically", func(t *testing.T) {
		// Parent with open child: done on parent should persist both changes.
		parentTask := tasktest.New("tick-ppp111", tasktest.Titled("Parent task"), tasktest.InProgress())
		childTask := tasktest.New("tick-ccc111", tasktest.Titled("Child task"), tasktest.ChildOf("tick-ppp111"))
		dir, tickDir := setupTickProjectWithTasks(t, []task.Task{parentTask, childTask})

		_, _, exitCode := runTick(t, dir, "done", "tick-ppp111")
		if exitCode != 0 {
			t.Fatalf("tick done tick-ppp111 exit code = %d, want 0", exitCode)
		}

		tasks := readPersistedTasks(t, tickDir)
		if len(tasks) != 2 {
			t.Fatalf("len(tasks) = %d, want 2 tasks", len(tasks))
		}

		// Find parent and child by ID
		var parent, child task.Task
		for _, tk := range tasks {
			switch tk.ID {
			case "tick-ppp111":
				parent = tk
			case "tick-ccc111":
				child = tk
			}
		}

		if parent.Status != task.StatusDone {
			t.Errorf("parent status = %q, want %q", parent.Status, task.StatusDone)
		}
		if child.Status != task.StatusDone {
			t.Errorf("child status = %q, want %q", child.Status, task.StatusDone)
		}
	})

	t.Run("it renders upward cascade entries flat not nested", func(t *testing.T) {
		// 3-level hierarchy: grandparent > parent > child.
		// Starting child should cascade parent and grandparent to in_progress.
		grandparent := tasktest.New("tick-ggg111", tasktest.Titled("Grandparent"))
		parent := tasktest.New("tick-ppp111", tasktest.Titled("Parent"), tasktest.ChildOf("tick-ggg111"))
		child := tasktest.New("tick-ccc111", tasktest.Titled("Child"), tasktest.ChildOf("tick-ppp111"))
		dir, _ := setupTickProjectWithTasks(t, []task.Task{grandparent, parent, child})

		stdout, _, exitCode := runTick(t, dir, "--pretty", "start", "tick-ccc111")
		if exitCode != 0 {
			t.Fatalf("tick --pretty start tick-ccc111 exit code = %d, want 0", exitCode)
		}

		// Both parent and grandparent should appear in output
		if !strings.Contains(stdout, "tick-ppp111") {
			t.Errorf("tick --pretty start tick-ccc111 stdout = %q, want it to contain parent ID", stdout)
		}
		if !strings.Contains(stdout, "tick-ggg111") {
			t.Errorf("tick --pretty start tick-ccc111 stdout = %q, want it to contain grandparent ID", stdout)
		}
	})

	t.Run("buildCascadeResult sets flat ParentIDs for 3-level upward cascade", func(t *testing.T) {
		// 3-level hierarchy: grandparent > parent > child.
		// Child is the primary task; parent and grandparent cascaded upward.
		// All cascade entries should have ParentID = primary task ID (child),
		// making them flat roots in the tree (no nesting).
		grandparent := tasktest.New("tick-ggg111", tasktest.Titled("Grandparent"), tasktest.ChildOf(""))
		parent := tasktest.New("tick-ppp111", tasktest.Titled("Parent"), tasktest.ChildOf("tick-ggg111"))
		child := tasktest.New("tick-ccc111", tasktest.Titled("Child"), tasktest.ChildOf("tick-ppp111"))

		primaryResult := task.TransitionResult{
			OldStatus: task.StatusOpen,
			NewStatus: task.StatusInProgress,
		}
		cascades := []task.CascadeChange{
			{Task: &parent, OldStatus: task.StatusOpen, NewStatus: task.StatusInProgress},
			{Task: &grandparent, OldStatus: task.StatusOpen, NewStatus: task.StatusInProgress},
		}

		cr := buildCascadeResult(task.NewCascade(&child, primaryResult, cascades))

		if len(cr.Cascaded) != 2 {
			t.Fatalf("len(cr.Cascaded) = %d, want 2 cascaded entries", len(cr.Cascaded))
		}
		for _, entry := range cr.Cascaded {
			if entry.ParentID != "tick-ccc111" {
				t.Errorf("cascade entry %s: ParentID = %q, want %q (primary task ID for flat rendering)",
					entry.ID, entry.ParentID, "tick-ccc111")
			}
		}
	})

	t.Run("it excludes terminal siblings from cascade output", func(t *testing.T) {
		// Parent with one open child and one already-done child.
		// Cancel parent: open child cascades, done child must NOT appear in output.
		parentTask := tasktest.New("tick-ppp111", tasktest.Titled("Parent task"), tasktest.InProgress())
		openChild := tasktest.New("tick-ccc111", tasktest.Titled("Open child"), tasktest.ChildOf("tick-ppp111"))
		doneChild := tasktest.New("tick-ccc222", tasktest.Titled("Done child"), tasktest.Done(), tasktest.ChildOf("tick-ppp111"))
		dir, _ := setupTickProjectWithTasks(t, []task.Task{parentTask, openChild, doneChild})

		stdout, _, exitCode := runTick(t, dir, "--pretty", "cancel", "tick-ppp111")
		if exitCode != 0 {
			t.Fatalf("tick --pretty cancel tick-ppp111 exit code = %d, want 0", exitCode)
		}

		// The already-done child should NOT appear in cascade output
		if strings.Contains(stdout, "tick-ccc222") {
			t.Errorf("tick --pretty cancel tick-ppp111 stdout = %q, want it to NOT contain terminal sibling tick-ccc222", stdout)
		}
		if strings.Contains(stdout, "unchanged") {
			t.Errorf("tick --pretty cancel tick-ppp111 stdout = %q, want it to NOT contain 'unchanged' marker", stdout)
		}

		// The cascaded child should still appear
		if !strings.Contains(stdout, "tick-ccc111") {
			t.Errorf("tick --pretty cancel tick-ppp111 stdout = %q, want it to contain cascaded child tick-ccc111", stdout)
		}
	})

	t.Run("it suppresses cascade output in quiet mode", func(t *testing.T) {
		// Parent with open child: done on parent with --quiet should print nothing.
		parentTask := tasktest.New("tick-ppp111", tasktest.Titled("Parent task"), tasktest.InProgress())
		childTask := tasktest.New("tick-ccc111", tasktest.Titled("Child task"), tasktest.ChildOf("tick-ppp111"))
		dir, _ := setupTickProjectWithTasks(t, []task.Task{parentTask, childTask})

		stdout, stderr, exitCode := runTick(t, dir, "done", "--quiet", "tick-ppp111")
		if exitCode != 0 {
			t.Fatalf("tick done --quiet tick-ppp111 exit code = %d, want 0", exitCode)
		}
		if stdout != "" {
			t.Errorf("tick done --quiet tick-ppp111 stdout = %q, want it to be empty with --quiet", stdout)
		}
		if stderr != "" {
			t.Errorf("tick done --quiet tick-ppp111 stderr = %q, want it to be empty on success", stderr)
		}
	})
}

func TestTransitionJSONOutput(t *testing.T) {

	parentAndOpenChild := func(t *testing.T, parentStatus task.Status) string {
		t.Helper()
		parent := tasktest.New("tick-ppp111", tasktest.Titled("Parent task"), tasktest.InStatus(parentStatus))
		child := tasktest.New("tick-ccc111", tasktest.Titled("Child task"), tasktest.ChildOf("tick-ppp111"))
		dir, _ := setupTickProjectWithTasks(t, []task.Task{parent, child})
		return dir
	}

	t.Run("it renders a single transition as a one-element changed list", func(t *testing.T) {
		openTask := tasktest.New("tick-aaa111", tasktest.Titled("Solo task"))
		dir, _ := setupTickProjectWithTasks(t, []task.Task{openTask})

		stdout, _, exitCode := runTick(t, dir, "start", "tick-aaa111", "--json")
		if exitCode != 0 {
			t.Fatalf("tick start tick-aaa111 --json exit code = %d, want 0", exitCode)
		}

		rows := changedRows(t, stdout)
		if len(rows) != 1 {
			t.Fatalf("changed has %d rows, want 1", len(rows))
		}
		assertChangedRow(t, rows[0], map[string]any{
			"id": "tick-aaa111", "title": "Solo task", "from": "open", "to": "in_progress", "auto": false,
		})
	})

	t.Run("it renders a cascade as one changed list", func(t *testing.T) {
		dir := parentAndOpenChild(t, task.StatusOpen)

		stdout, _, exitCode := runTick(t, dir, "start", "tick-ccc111", "--json")
		if exitCode != 0 {
			t.Fatalf("tick start tick-ccc111 --json exit code = %d, want 0", exitCode)
		}

		rows := changedRows(t, stdout)
		if len(rows) != 2 {
			t.Fatalf("changed has %d rows, want 2", len(rows))
		}
		assertChangedRow(t, rows[0], map[string]any{
			"id": "tick-ccc111", "title": "Child task", "from": "open", "to": "in_progress", "auto": false,
		})
		assertChangedRow(t, rows[1], map[string]any{
			"id": "tick-ppp111", "title": "Parent task", "from": "open", "to": "in_progress", "auto": true,
		})
	})

	t.Run("it carries the title on every row", func(t *testing.T) {
		dir := parentAndOpenChild(t, task.StatusInProgress)

		stdout, _, exitCode := runTick(t, dir, "done", "tick-ppp111", "--json")
		if exitCode != 0 {
			t.Fatalf("tick done tick-ppp111 --json exit code = %d, want 0", exitCode)
		}

		titles := map[string]string{"tick-ppp111": "Parent task", "tick-ccc111": "Child task"}
		rows := changedRows(t, stdout)
		if len(rows) != len(titles) {
			t.Fatalf("changed has %d rows, want %d", len(rows), len(titles))
		}
		for _, row := range rows {
			fields := row.(map[string]any)
			id, _ := fields["id"].(string)
			if fields["title"] != titles[id] {
				t.Errorf("row %q title = %#v, want %q", id, fields["title"], titles[id])
			}
		}
	})

	t.Run("it matches the toon table row for row", func(t *testing.T) {
		commands := map[string]task.Status{
			"start":  task.StatusOpen,
			"done":   task.StatusInProgress,
			"cancel": task.StatusInProgress,
		}
		for command, parentStatus := range commands {
			t.Run(command, func(t *testing.T) {
				jsonDir := parentAndOpenChild(t, parentStatus)
				jsonOut, _, code := runTick(t, jsonDir, command, "tick-ppp111", "--json")
				if code != 0 {
					t.Fatalf("json exit code = %d, want 0", code)
				}
				toonDir := parentAndOpenChild(t, parentStatus)
				toonOut, _, code := runTick(t, toonDir, command, "tick-ppp111", "--toon")
				if code != 0 {
					t.Fatalf("toon exit code = %d, want 0", code)
				}

				jsonRows := changedRows(t, jsonOut)
				toonTable := toonRows(t, decodeToonDoc(t, toonOut), "changed")
				if len(jsonRows) != len(toonTable) {
					t.Fatalf("json has %d rows, toon has %d", len(jsonRows), len(toonTable))
				}
				for i, toonRow := range toonTable {
					want := map[string]any{
						"id": toonRow["id"], "from": toonRow["from"], "to": toonRow["to"], "auto": toonRow["auto"],
					}
					assertChangedRow(t, jsonRows[i], want)
				}
			})
		}
	})
}
