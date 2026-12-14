package cli

import (
	"bytes"
	"encoding/json"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/leeovery/tick/internal/task"
	"github.com/leeovery/tick/internal/task/tasktest"
)

func TestUpdate(t *testing.T) {
	t.Run("it updates title with --title flag", func(t *testing.T) {
		tasks := []task.Task{
			tasktest.New("tick-aaa111", tasktest.Titled("Old title")),
		}
		dir, tickDir := setupTickProjectWithTasks(t, tasks)

		_, stderr, exitCode := runTick(t, dir, "update", "tick-aaa111", "--title", "New title")
		if exitCode != 0 {
			t.Fatalf(`tick update tick-aaa111 --title "New title" exit code = %d, want 0; stderr = %q`, exitCode, stderr)
		}

		persisted := readPersistedTasks(t, tickDir)
		if len(persisted) != 1 {
			t.Fatalf("len(persisted) = %d, want 1 task", len(persisted))
		}
		if persisted[0].Title != "New title" {
			t.Errorf("title = %q, want %q", persisted[0].Title, "New title")
		}
	})

	t.Run("it updates description with --description flag", func(t *testing.T) {
		tasks := []task.Task{
			tasktest.New("tick-aaa111", tasktest.Titled("Task")),
		}
		dir, tickDir := setupTickProjectWithTasks(t, tasks)

		_, stderr, exitCode := runTick(t, dir, "update", "tick-aaa111", "--description", "New description")
		if exitCode != 0 {
			t.Fatalf(`tick update tick-aaa111 --description "New description" exit code = %d, want 0; stderr = %q`, exitCode, stderr)
		}

		persisted := readPersistedTasks(t, tickDir)
		if persisted[0].Description != "New description" {
			t.Errorf("description = %q, want %q", persisted[0].Description, "New description")
		}
	})

	t.Run("it rejects empty --description on update", func(t *testing.T) {
		tasks := []task.Task{
			tasktest.New("tick-aaa111", tasktest.Titled("Task"), tasktest.Described("Existing desc")),
		}
		dir, tickDir := setupTickProjectWithTasks(t, tasks)

		_, stderr, exitCode := runTick(t, dir, "update", "tick-aaa111", "--description", "")
		if exitCode != 2 {
			t.Fatalf(`tick update tick-aaa111 --description "" exit code = %d, want 2`, exitCode)
		}
		if want := "Error: --description cannot be empty\nUse --clear-description to remove the description.\n"; stderr != want {
			t.Errorf(`tick update tick-aaa111 --description "" stderr = %q, want %q`, stderr, want)
		}

		// Description should be unchanged
		persisted := readPersistedTasks(t, tickDir)
		if persisted[0].Description != "Existing desc" {
			t.Errorf("description = %q, want %q (unchanged)", persisted[0].Description, "Existing desc")
		}
	})

	t.Run("it rejects whitespace-only --description on update", func(t *testing.T) {
		tasks := []task.Task{
			tasktest.New("tick-aaa111", tasktest.Titled("Task"), tasktest.Described("Existing desc")),
		}
		dir, tickDir := setupTickProjectWithTasks(t, tasks)

		_, stderr, exitCode := runTick(t, dir, "update", "tick-aaa111", "--description", "   ")
		if exitCode != 2 {
			t.Fatalf(`tick update tick-aaa111 --description "   " exit code = %d, want 2`, exitCode)
		}
		if want := "Error: --description cannot be empty\nUse --clear-description to remove the description.\n"; stderr != want {
			t.Errorf(`tick update tick-aaa111 --description "   " stderr = %q, want %q`, stderr, want)
		}

		persisted := readPersistedTasks(t, tickDir)
		if persisted[0].Description != "Existing desc" {
			t.Errorf("description = %q, want %q (unchanged)", persisted[0].Description, "Existing desc")
		}
	})

	t.Run("it clears description with --clear-description", func(t *testing.T) {
		tasks := []task.Task{
			tasktest.New("tick-aaa111", tasktest.Titled("Task"), tasktest.Described("Existing desc")),
		}
		dir, tickDir := setupTickProjectWithTasks(t, tasks)

		_, stderr, exitCode := runTick(t, dir, "update", "tick-aaa111", "--clear-description")
		if exitCode != 0 {
			t.Fatalf("tick update tick-aaa111 --clear-description exit code = %d, want 0; stderr = %q", exitCode, stderr)
		}

		persisted := readPersistedTasks(t, tickDir)
		if persisted[0].Description != "" {
			t.Errorf("description = %q, want empty", persisted[0].Description)
		}
	})

	t.Run("it rejects --description and --clear-description together", func(t *testing.T) {
		tasks := []task.Task{
			tasktest.New("tick-aaa111", tasktest.Titled("Task")),
		}
		dir, _ := setupTickProjectWithTasks(t, tasks)

		_, stderr, exitCode := runTick(t, dir, "update", "tick-aaa111", "--description", "New desc", "--clear-description")
		if exitCode != 2 {
			t.Fatalf(`tick update tick-aaa111 --description "New desc" --clear-description exit code = %d, want 2`, exitCode)
		}
		if want := "Error: --description and --clear-description are mutually exclusive\n"; stderr != want {
			t.Errorf(`tick update tick-aaa111 --description "New desc" --clear-description stderr = %q, want %q`, stderr, want)
		}
	})

	t.Run("it trims description on update", func(t *testing.T) {
		tasks := []task.Task{
			tasktest.New("tick-aaa111", tasktest.Titled("Task")),
		}
		dir, tickDir := setupTickProjectWithTasks(t, tasks)

		_, stderr, exitCode := runTick(t, dir, "update", "tick-aaa111", "--description", "  Trimmed desc  ")
		if exitCode != 0 {
			t.Fatalf(`tick update tick-aaa111 --description "  Trimmed desc  " exit code = %d, want 0; stderr = %q`, exitCode, stderr)
		}

		persisted := readPersistedTasks(t, tickDir)
		if persisted[0].Description != "Trimmed desc" {
			t.Errorf("description = %q, want %q", persisted[0].Description, "Trimmed desc")
		}
	})

	t.Run("it updates priority with --priority flag", func(t *testing.T) {
		tasks := []task.Task{
			tasktest.New("tick-aaa111", tasktest.Titled("Task")),
		}
		dir, tickDir := setupTickProjectWithTasks(t, tasks)

		_, stderr, exitCode := runTick(t, dir, "update", "tick-aaa111", "--priority", "0")
		if exitCode != 0 {
			t.Fatalf("tick update tick-aaa111 --priority 0 exit code = %d, want 0; stderr = %q", exitCode, stderr)
		}

		persisted := readPersistedTasks(t, tickDir)
		if persisted[0].Priority != 0 {
			t.Errorf("priority = %d, want 0", persisted[0].Priority)
		}
	})

	t.Run("it updates parent with --parent flag", func(t *testing.T) {
		tasks := []task.Task{
			tasktest.New("tick-aaa111", tasktest.Titled("Parent")),
			tasktest.New("tick-bbb222", tasktest.Titled("Child")),
		}
		dir, tickDir := setupTickProjectWithTasks(t, tasks)

		_, stderr, exitCode := runTick(t, dir, "update", "tick-bbb222", "--parent", "tick-aaa111")
		if exitCode != 0 {
			t.Fatalf("tick update tick-bbb222 --parent tick-aaa111 exit code = %d, want 0; stderr = %q", exitCode, stderr)
		}

		persisted := readPersistedTasks(t, tickDir)
		child := findTask(t, persisted, "tick-bbb222")
		if child.Parent != "tick-aaa111" {
			t.Errorf("parent = %q, want %q", child.Parent, "tick-aaa111")
		}
	})

	t.Run("it clears parent with --parent empty string", func(t *testing.T) {
		tasks := []task.Task{
			tasktest.New("tick-aaa111", tasktest.Titled("Parent")),
			tasktest.New("tick-bbb222", tasktest.Titled("Child"), tasktest.ChildOf("tick-aaa111")),
		}
		dir, tickDir := setupTickProjectWithTasks(t, tasks)

		_, stderr, exitCode := runTick(t, dir, "update", "tick-bbb222", "--parent", "")
		if exitCode != 0 {
			t.Fatalf(`tick update tick-bbb222 --parent "" exit code = %d, want 0; stderr = %q`, exitCode, stderr)
		}

		persisted := readPersistedTasks(t, tickDir)
		child := findTask(t, persisted, "tick-bbb222")
		if child.Parent != "" {
			t.Errorf("parent = %q, want empty", child.Parent)
		}
	})

	t.Run("it blocks reparenting to cancelled parent", func(t *testing.T) {
		tasks := []task.Task{
			tasktest.New("tick-aaa111", tasktest.Titled("Cancelled parent"), tasktest.Cancelled()),
			tasktest.New("tick-bbb222", tasktest.Titled("Task")),
		}
		dir, _ := setupTickProjectWithTasks(t, tasks)

		_, stderr, exitCode := runTick(t, dir, "update", "tick-bbb222", "--parent", "tick-aaa111")
		if exitCode != 1 {
			t.Errorf("tick update tick-bbb222 --parent tick-aaa111 exit code = %d, want 1", exitCode)
		}
		want := "Error: cannot add child to cancelled task\nReopen tick-aaa111 first.\n"
		if stderr != want {
			t.Errorf("tick update tick-bbb222 --parent tick-aaa111 stderr = %q, want %q", stderr, want)
		}
	})

	t.Run("it updates blocks with --blocks flag", func(t *testing.T) {
		tasks := []task.Task{
			tasktest.New("tick-aaa111", tasktest.Titled("Blocker")),
			tasktest.New("tick-bbb222", tasktest.Titled("Target")),
		}
		dir, tickDir := setupTickProjectWithTasks(t, tasks)

		_, stderr, exitCode := runTick(t, dir, "update", "tick-aaa111", "--blocks", "tick-bbb222", "--title", "Blocker updated")
		if exitCode != 0 {
			t.Fatalf(`tick update tick-aaa111 --blocks tick-bbb222 --title "Blocker updated" exit code = %d, want 0; stderr = %q`, exitCode, stderr)
		}

		persisted := readPersistedTasks(t, tickDir)
		target := findTask(t, persisted, "tick-bbb222")
		if len(target.BlockedBy) != 1 || target.BlockedBy[0] != "tick-aaa111" {
			t.Errorf("target blocked_by = %v, want [tick-aaa111]", target.BlockedBy)
		}
		// Target's updated timestamp should be refreshed
		if !target.Updated.Equal(testStamp) {
			t.Errorf("target updated = %v, want %v", target.Updated, testStamp)
		}
	})

	t.Run("it updates multiple fields in a single command", func(t *testing.T) {
		tasks := []task.Task{
			tasktest.New("tick-ppp111", tasktest.Titled("Parent")),
			tasktest.New("tick-aaa111", tasktest.Titled("Old title")),
		}
		dir, tickDir := setupTickProjectWithTasks(t, tasks)

		_, stderr, exitCode := runTick(t, dir, "update", "tick-aaa111",
			"--title", "New title",
			"--description", "New desc",
			"--priority", "1",
			"--parent", "tick-ppp111",
		)
		if exitCode != 0 {
			t.Fatalf(`tick update tick-aaa111 --title "New title" --description "New desc" --priority 1 --parent tick-ppp111 exit code = %d, want 0; stderr = %q`, exitCode, stderr)
		}

		persisted := readPersistedTasks(t, tickDir)
		updated := findTask(t, persisted, "tick-aaa111")
		if updated.Title != "New title" {
			t.Errorf("title = %q, want %q", updated.Title, "New title")
		}
		if updated.Description != "New desc" {
			t.Errorf("description = %q, want %q", updated.Description, "New desc")
		}
		if updated.Priority != 1 {
			t.Errorf("priority = %d, want 1", updated.Priority)
		}
		if updated.Parent != "tick-ppp111" {
			t.Errorf("parent = %q, want %q", updated.Parent, "tick-ppp111")
		}
	})

	t.Run("it refreshes updated timestamp on any change", func(t *testing.T) {
		now := tasktest.Built
		tasks := []task.Task{
			tasktest.New("tick-aaa111", tasktest.Titled("Task")),
		}
		dir, tickDir := setupTickProjectWithTasks(t, tasks)

		_, _, exitCode := runTick(t, dir, "update", "tick-aaa111", "--title", "Updated task")
		if exitCode != 0 {
			t.Fatalf(`tick update tick-aaa111 --title "Updated task" exit code = %d, want 0`, exitCode)
		}

		persisted := readPersistedTasks(t, tickDir)
		if !persisted[0].Updated.Equal(testStamp) {
			t.Errorf("updated = %v, want %v", persisted[0].Updated, testStamp)
		}
		// Created should not change
		if !persisted[0].Created.Equal(now) {
			t.Errorf("created = %v, want it unchanged, %v", persisted[0].Created, now)
		}
	})

	t.Run("it outputs full task details on success", func(t *testing.T) {
		tasks := []task.Task{
			tasktest.New("tick-aaa111", tasktest.Titled("Task")),
		}
		dir, _ := setupTickProjectWithTasks(t, tasks)

		stdout, _, exitCode := runTick(t, dir, "--pretty", "update", "tick-aaa111", "--title", "Updated task")
		if exitCode != 0 {
			t.Fatalf(`tick --pretty update tick-aaa111 --title "Updated task" exit code = %d, want 0`, exitCode)
		}

		// Output should contain key fields like show format
		if !strings.Contains(stdout, "ID:") {
			t.Errorf(`tick --pretty update tick-aaa111 --title "Updated task" stdout = %q, want it to contain 'ID:' field`, stdout)
		}
		if !strings.Contains(stdout, "tick-aaa111") {
			t.Errorf(`tick --pretty update tick-aaa111 --title "Updated task" stdout = %q, want it to contain task ID`, stdout)
		}
		if !strings.Contains(stdout, "Updated task") {
			t.Errorf(`tick --pretty update tick-aaa111 --title "Updated task" stdout = %q, want it to contain updated title`, stdout)
		}
		if !strings.Contains(stdout, "Status:") {
			t.Errorf(`tick --pretty update tick-aaa111 --title "Updated task" stdout = %q, want it to contain 'Status:' field`, stdout)
		}
		if !strings.Contains(stdout, "Priority:") {
			t.Errorf(`tick --pretty update tick-aaa111 --title "Updated task" stdout = %q, want it to contain 'Priority:' field`, stdout)
		}
	})

	t.Run("it outputs only task ID with --quiet flag", func(t *testing.T) {
		tasks := []task.Task{
			tasktest.New("tick-aaa111", tasktest.Titled("Task")),
		}
		dir, _ := setupTickProjectWithTasks(t, tasks)

		stdout, _, exitCode := runTick(t, dir, "update", "--quiet", "tick-aaa111", "--title", "Quiet update")
		if exitCode != 0 {
			t.Fatalf(`tick update --quiet tick-aaa111 --title "Quiet update" exit code = %d, want 0`, exitCode)
		}

		expected := "tick-aaa111\n"
		if stdout != expected {
			t.Errorf("stdout = %q, want %q", stdout, expected)
		}
	})

	t.Run("it errors when no flags are provided", func(t *testing.T) {
		tasks := []task.Task{
			tasktest.New("tick-aaa111", tasktest.Titled("Task")),
		}
		dir, _ := setupTickProjectWithTasks(t, tasks)

		_, stderr, exitCode := runTick(t, dir, "update", "tick-aaa111")
		if exitCode != 2 {
			t.Errorf("tick update tick-aaa111 exit code = %d, want 2", exitCode)
		}
		if want := "Error: at least one flag is required: --title, --description, --clear-description, --priority, --type, --clear-type, --tags, --clear-tags, --refs, --clear-refs, --parent, --blocks\n"; stderr != want {
			t.Errorf("tick update tick-aaa111 stderr = %q, want %q", stderr, want)
		}
	})

	t.Run("it errors when task ID is missing", func(t *testing.T) {
		dir, _ := setupTickProject(t)

		_, stderr, exitCode := runTick(t, dir, "update")
		if exitCode != 2 {
			t.Errorf("tick update exit code = %d, want 2", exitCode)
		}
		if want := "Error: task ID is required\nUsage: tick update <id> [flags]\n"; stderr != want {
			t.Errorf("tick update stderr = %q, want %q", stderr, want)
		}
	})

	t.Run("it errors when task ID is not found", func(t *testing.T) {
		dir, _ := setupTickProject(t)

		_, stderr, exitCode := runTick(t, dir, "update", "tick-nonexist", "--title", "New title")
		if exitCode != 1 {
			t.Errorf(`tick update tick-nonexist --title "New title" exit code = %d, want 1`, exitCode)
		}
		if want := "Error: task \"tick-nonexist\" not found\n"; stderr != want {
			t.Errorf(`tick update tick-nonexist --title "New title" stderr = %q, want %q`, stderr, want)
		}
	})

	t.Run("it errors on invalid title (empty/500/newlines)", func(t *testing.T) {
		tasks := []task.Task{
			tasktest.New("tick-aaa111", tasktest.Titled("Task")),
		}

		tests := []struct {
			name   string
			title  string
			stderr string
		}{
			{"empty", "", "Error: title is required\nOmit the flag to keep the title.\n"},
			{"whitespace only", "   ", "Error: title is required\nOmit the flag to keep the title.\n"},
			{"exceeds 500 chars", strings.Repeat("x", 501), "Error: title is 501 characters, over the 500-character limit; nothing was saved\n"},
			{"contains newline", "line1\nline2", "Error: title must be a single line (no newlines)\n"},
		}

		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				dir, _ := setupTickProjectWithTasks(t, tasks)
				_, stderr, exitCode := runTick(t, dir, "update", "tick-aaa111", "--title", tt.title)
				if exitCode != 2 {
					t.Errorf("tick update tick-aaa111 --title %s exit code = %d, want 2", tt.title, exitCode)
				}
				if stderr != tt.stderr {
					t.Errorf("tick update tick-aaa111 --title %q stderr = %q, want %q", tt.title, stderr, tt.stderr)
				}
			})
		}
	})

	t.Run("it errors on invalid priority (outside 0-4 or not an integer), in one wording", func(t *testing.T) {
		tasks := []task.Task{
			tasktest.New("tick-aaa111", tasktest.Titled("Task")),
		}

		tests := []struct {
			name     string
			priority string
		}{
			{"negative", "-1"},
			{"above max", "5"},
			{"way above", "100"},
			{"not an integer", "high"},
		}

		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				dir, _ := setupTickProjectWithTasks(t, tasks)
				_, stderr, exitCode := runTick(t, dir, "update", "tick-aaa111", "--priority", tt.priority)
				if exitCode != 2 {
					t.Errorf("tick update tick-aaa111 --priority %s exit code = %d, want 2", tt.priority, exitCode)
				}
				want := "Error: invalid priority \"" + tt.priority + "\": must be an integer from 0 to 4\n"
				if stderr != want {
					t.Errorf("tick update tick-aaa111 --priority %s stderr = %q, want %q", tt.priority, stderr, want)
				}
			})
		}
	})

	t.Run("it errors on non-existent parent/blocks IDs", func(t *testing.T) {
		tasks := []task.Task{
			tasktest.New("tick-aaa111", tasktest.Titled("Task")),
		}

		tests := []struct {
			name string
			args []string
		}{
			{"non-existent parent", []string{"tick-aaa111", "--parent", "tick-nonexist"}},
			{"non-existent blocks", []string{"tick-aaa111", "--blocks", "tick-nonexist", "--title", "Updated"}},
		}

		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				dir, _ := setupTickProjectWithTasks(t, tasks)
				_, stderr, exitCode := runTick(t, dir, append([]string{"update"}, tt.args...)...)
				if exitCode != 1 {
					t.Errorf("tick %s exit code = %d, want 1", strings.Join(append([]string{"update"}, tt.args...), " "), exitCode)
				}
				if want := "Error: task \"tick-nonexist\" not found\n"; stderr != want {
					t.Errorf("tick update %s stderr = %q, want %q", strings.Join(tt.args, " "), stderr, want)
				}
			})
		}
	})

	t.Run("it errors on self-referencing parent", func(t *testing.T) {
		tasks := []task.Task{
			tasktest.New("tick-aaa111", tasktest.Titled("Task")),
		}
		dir, _ := setupTickProjectWithTasks(t, tasks)

		_, stderr, exitCode := runTick(t, dir, "update", "tick-aaa111", "--parent", "tick-aaa111")
		if exitCode != 1 {
			t.Errorf("tick update tick-aaa111 --parent tick-aaa111 exit code = %d, want 1", exitCode)
		}
		if want := "Error: task tick-aaa111 cannot be its own parent\n"; stderr != want {
			t.Errorf("tick update tick-aaa111 --parent tick-aaa111 stderr = %q, want %q", stderr, want)
		}
	})

	t.Run("it normalizes input IDs to lowercase", func(t *testing.T) {
		tasks := []task.Task{
			tasktest.New("tick-aaa111", tasktest.Titled("Parent")),
			tasktest.New("tick-bbb222", tasktest.Titled("Task")),
		}
		dir, tickDir := setupTickProjectWithTasks(t, tasks)

		_, stderr, exitCode := runTick(t, dir, "update", "TICK-BBB222", "--parent", "TICK-AAA111")
		if exitCode != 0 {
			t.Fatalf("tick update TICK-BBB222 --parent TICK-AAA111 exit code = %d, want 0; stderr = %q", exitCode, stderr)
		}

		persisted := readPersistedTasks(t, tickDir)
		child := findTask(t, persisted, "tick-bbb222")
		if child.Parent != "tick-aaa111" {
			t.Errorf("parent = %q, want %q", child.Parent, "tick-aaa111")
		}
	})

	t.Run("it persists changes via atomic write", func(t *testing.T) {
		tasks := []task.Task{
			tasktest.New("tick-aaa111", tasktest.Titled("Old title")),
		}
		dir, tickDir := setupTickProjectWithTasks(t, tasks)

		_, _, exitCode := runTick(t, dir, "update", "tick-aaa111", "--title", "New title")
		if exitCode != 0 {
			t.Fatalf(`tick update tick-aaa111 --title "New title" exit code = %d, want 0`, exitCode)
		}

		// Read back from disk to verify persistence
		persisted := readPersistedTasks(t, tickDir)
		if len(persisted) != 1 {
			t.Fatalf("len(persisted) = %d, want 1 task", len(persisted))
		}
		if persisted[0].Title != "New title" {
			t.Errorf("persisted title = %q, want %q", persisted[0].Title, "New title")
		}
	})

	t.Run("it rejects --blocks that would create child-blocked-by-parent dependency", func(t *testing.T) {
		parentTask := tasktest.New("tick-ppp111", tasktest.Titled("Parent"))
		childTask := tasktest.New("tick-ccc111", tasktest.Titled("Child"), tasktest.ChildOf("tick-ppp111"))
		dir, tickDir := setupTickProjectWithTasks(t, []task.Task{parentTask, childTask})

		// Parent --blocks child => child.blocked_by += [parent_id] => child blocked by parent => rejected
		_, stderr, exitCode := runTick(t, dir, "update", "tick-ppp111", "--blocks", "tick-ccc111", "--title", "Updated parent")
		if exitCode != 1 {
			t.Errorf(`tick update tick-ppp111 --blocks tick-ccc111 --title "Updated parent" exit code = %d, want 1`, exitCode)
		}
		if want := "Error: cannot add dependency: tick-ppp111 is the parent of tick-ccc111, and a parent is ready only once its children are done, so neither could start\n"; stderr != want {
			t.Errorf(`tick update tick-ppp111 --blocks tick-ccc111 --title "Updated parent" stderr = %q, want %q`, stderr, want)
		}

		// Verify child's blocked_by was not modified
		persisted := readPersistedTasks(t, tickDir)
		child := findTask(t, persisted, "tick-ccc111")
		if len(child.BlockedBy) != 0 {
			t.Errorf("child blocked_by = %v, want empty (no changes persisted)", child.BlockedBy)
		}
	})

	t.Run("it does not duplicate blocked_by when --blocks with existing dependency", func(t *testing.T) {
		blocker := tasktest.New("tick-aaa111", tasktest.Titled("Blocker"))
		target := tasktest.New("tick-bbb222", tasktest.Titled("Target"), tasktest.BlockedBy("tick-aaa111"))
		dir, tickDir := setupTickProjectWithTasks(t, []task.Task{blocker, target})

		_, stderr, exitCode := runTick(t, dir, "update", "tick-aaa111", "--blocks", "tick-bbb222", "--title", "Blocker updated")
		if exitCode != 0 {
			t.Fatalf(`tick update tick-aaa111 --blocks tick-bbb222 --title "Blocker updated" exit code = %d, want 0; stderr = %q`, exitCode, stderr)
		}

		persisted := readPersistedTasks(t, tickDir)
		persistedTarget := findTask(t, persisted, "tick-bbb222")
		if len(persistedTarget.BlockedBy) != 1 {
			t.Errorf("target blocked_by = %v, want exactly [tick-aaa111] (no duplicate)", persistedTarget.BlockedBy)
		}
		if persistedTarget.BlockedBy[0] != "tick-aaa111" {
			t.Errorf("target blocked_by[0] = %q, want %q", persistedTarget.BlockedBy[0], "tick-aaa111")
		}
	})

	t.Run("it updates task type with --type chore", func(t *testing.T) {
		tasks := []task.Task{
			tasktest.New("tick-aaa111", tasktest.Titled("Task")),
		}
		dir, tickDir := setupTickProjectWithTasks(t, tasks)

		_, stderr, exitCode := runTick(t, dir, "update", "tick-aaa111", "--type", "chore")
		if exitCode != 0 {
			t.Fatalf("tick update tick-aaa111 --type chore exit code = %d, want 0; stderr = %q", exitCode, stderr)
		}

		persisted := readPersistedTasks(t, tickDir)
		if persisted[0].Type != "chore" {
			t.Errorf("type = %q, want %q", persisted[0].Type, "chore")
		}
	})

	t.Run("it clears task type with --clear-type", func(t *testing.T) {
		tasks := []task.Task{
			tasktest.New("tick-aaa111", tasktest.Titled("Task"), tasktest.OfType("bug")),
		}
		dir, tickDir := setupTickProjectWithTasks(t, tasks)

		_, stderr, exitCode := runTick(t, dir, "update", "tick-aaa111", "--clear-type")
		if exitCode != 0 {
			t.Fatalf("tick update tick-aaa111 --clear-type exit code = %d, want 0; stderr = %q", exitCode, stderr)
		}

		persisted := readPersistedTasks(t, tickDir)
		if persisted[0].Type != "" {
			t.Errorf("type = %q, want empty", persisted[0].Type)
		}
	})

	t.Run("it errors on update with --type and --clear-type together", func(t *testing.T) {
		tasks := []task.Task{
			tasktest.New("tick-aaa111", tasktest.Titled("Task")),
		}
		dir, _ := setupTickProjectWithTasks(t, tasks)

		_, stderr, exitCode := runTick(t, dir, "update", "tick-aaa111", "--type", "bug", "--clear-type")
		if exitCode != 2 {
			t.Fatalf("tick update tick-aaa111 --type bug --clear-type exit code = %d, want 2", exitCode)
		}
		if want := "Error: --type and --clear-type are mutually exclusive\n"; stderr != want {
			t.Errorf("tick update tick-aaa111 --type bug --clear-type stderr = %q, want %q", stderr, want)
		}
	})

	t.Run("it errors on update with empty --type value", func(t *testing.T) {
		tasks := []task.Task{
			tasktest.New("tick-aaa111", tasktest.Titled("Task"), tasktest.OfType("bug")),
		}
		dir, tickDir := setupTickProjectWithTasks(t, tasks)

		_, stderr, exitCode := runTick(t, dir, "update", "tick-aaa111", "--type", "")
		if exitCode != 2 {
			t.Fatalf(`tick update tick-aaa111 --type "" exit code = %d, want 2`, exitCode)
		}
		if want := "Error: --type cannot be empty\nUse --clear-type to remove the type.\n"; stderr != want {
			t.Errorf(`tick update tick-aaa111 --type "" stderr = %q, want %q`, stderr, want)
		}

		// Type should be unchanged
		persisted := readPersistedTasks(t, tickDir)
		if persisted[0].Type != "bug" {
			t.Errorf("type = %q, want %q (unchanged)", persisted[0].Type, "bug")
		}
	})

	t.Run("it errors on update with invalid --type value", func(t *testing.T) {
		tasks := []task.Task{
			tasktest.New("tick-aaa111", tasktest.Titled("Task"), tasktest.OfType("bug")),
		}
		dir, tickDir := setupTickProjectWithTasks(t, tasks)

		_, stderr, exitCode := runTick(t, dir, "update", "tick-aaa111", "--type", "epic")
		if exitCode != 2 {
			t.Fatalf("tick update tick-aaa111 --type epic exit code = %d, want 2", exitCode)
		}
		if want := "Error: invalid type \"epic\": must be one of bug, feature, task, chore\n"; stderr != want {
			t.Errorf("tick update tick-aaa111 --type epic stderr = %q, want %q", stderr, want)
		}

		// Type should be unchanged
		persisted := readPersistedTasks(t, tickDir)
		if persisted[0].Type != "bug" {
			t.Errorf("type = %q, want %q (unchanged)", persisted[0].Type, "bug")
		}
	})

	t.Run("it updates task tags with --tags api,frontend", func(t *testing.T) {
		tasks := []task.Task{
			tasktest.New("tick-aaa111", tasktest.Titled("Task"), tasktest.Tagged("old-tag")),
		}
		dir, tickDir := setupTickProjectWithTasks(t, tasks)

		_, stderr, exitCode := runTick(t, dir, "update", "tick-aaa111", "--tags", "api,frontend")
		if exitCode != 0 {
			t.Fatalf("tick update tick-aaa111 --tags api,frontend exit code = %d, want 0; stderr = %q", exitCode, stderr)
		}

		persisted := readPersistedTasks(t, tickDir)
		if len(persisted[0].Tags) != 2 {
			t.Fatalf("len(persisted[0].Tags) = %d, want 2 tags: %v", len(persisted[0].Tags), persisted[0].Tags)
		}
		if persisted[0].Tags[0] != "api" {
			t.Errorf("tags[0] = %q, want %q", persisted[0].Tags[0], "api")
		}
		if persisted[0].Tags[1] != "frontend" {
			t.Errorf("tags[1] = %q, want %q", persisted[0].Tags[1], "frontend")
		}
	})

	t.Run("it clears task tags with --clear-tags", func(t *testing.T) {
		tasks := []task.Task{
			tasktest.New("tick-aaa111", tasktest.Titled("Task"), tasktest.Tagged("backend", "ui")),
		}
		dir, tickDir := setupTickProjectWithTasks(t, tasks)

		_, stderr, exitCode := runTick(t, dir, "update", "tick-aaa111", "--clear-tags")
		if exitCode != 0 {
			t.Fatalf("tick update tick-aaa111 --clear-tags exit code = %d, want 0; stderr = %q", exitCode, stderr)
		}

		persisted := readPersistedTasks(t, tickDir)
		if len(persisted[0].Tags) != 0 {
			t.Errorf("tags = %v, want empty", persisted[0].Tags)
		}
	})

	t.Run("it errors on update with --tags and --clear-tags together", func(t *testing.T) {
		tasks := []task.Task{
			tasktest.New("tick-aaa111", tasktest.Titled("Task")),
		}
		dir, _ := setupTickProjectWithTasks(t, tasks)

		_, stderr, exitCode := runTick(t, dir, "update", "tick-aaa111", "--tags", "api", "--clear-tags")
		if exitCode != 2 {
			t.Fatalf("tick update tick-aaa111 --tags api --clear-tags exit code = %d, want 2", exitCode)
		}
		if want := "Error: --tags and --clear-tags are mutually exclusive\n"; stderr != want {
			t.Errorf("tick update tick-aaa111 --tags api --clear-tags stderr = %q, want %q", stderr, want)
		}
	})

	t.Run("it errors on update with empty --tags value", func(t *testing.T) {
		tasks := []task.Task{
			tasktest.New("tick-aaa111", tasktest.Titled("Task"), tasktest.Tagged("old")),
		}
		dir, tickDir := setupTickProjectWithTasks(t, tasks)

		_, stderr, exitCode := runTick(t, dir, "update", "tick-aaa111", "--tags", "")
		if exitCode != 2 {
			t.Fatalf(`tick update tick-aaa111 --tags "" exit code = %d, want 2`, exitCode)
		}
		if want := "Error: --tags cannot be empty\nUse --clear-tags to remove all tags.\n"; stderr != want {
			t.Errorf(`tick update tick-aaa111 --tags "" stderr = %q, want %q`, stderr, want)
		}

		// Tags should be unchanged
		persisted := readPersistedTasks(t, tickDir)
		if len(persisted[0].Tags) != 1 || persisted[0].Tags[0] != "old" {
			t.Errorf("tags = %v, want [old] (unchanged)", persisted[0].Tags)
		}
	})

	t.Run("it succeeds with --clear-tags on task with no tags (idempotent)", func(t *testing.T) {
		tasks := []task.Task{
			tasktest.New("tick-aaa111", tasktest.Titled("Task")),
		}
		dir, tickDir := setupTickProjectWithTasks(t, tasks)

		_, stderr, exitCode := runTick(t, dir, "update", "tick-aaa111", "--clear-tags")
		if exitCode != 0 {
			t.Fatalf("tick update tick-aaa111 --clear-tags exit code = %d, want 0; stderr = %q", exitCode, stderr)
		}

		persisted := readPersistedTasks(t, tickDir)
		if len(persisted[0].Tags) != 0 {
			t.Errorf("tags = %v, want empty", persisted[0].Tags)
		}
	})

	t.Run("it persists tags to JSONL and shows in output", func(t *testing.T) {
		dir, tickDir := setupTickProject(t)
		stdout, stderr, exitCode := runTick(t, dir, "--pretty", "create", "Tagged task", "--tags", "api,frontend")
		if exitCode != 0 {
			t.Fatalf(`tick --pretty create "Tagged task" --tags api,frontend exit code = %d, want 0; stderr = %q`, exitCode, stderr)
		}

		// Verify persisted
		tasks := readPersistedTasks(t, tickDir)
		if len(tasks[0].Tags) != 2 {
			t.Fatalf("len(tasks[0].Tags) = %d, want 2 tags in JSONL", len(tasks[0].Tags))
		}

		// Verify output contains tags
		if !strings.Contains(stdout, "api") {
			t.Errorf(`tick --pretty create "Tagged task" --tags api,frontend stdout = %q, want it to contain tag 'api'`, stdout)
		}
		if !strings.Contains(stdout, "frontend") {
			t.Errorf(`tick --pretty create "Tagged task" --tags api,frontend stdout = %q, want it to contain tag 'frontend'`, stdout)
		}
	})

	t.Run("it updates hasChanges correctly for --tags and --clear-tags", func(t *testing.T) {
		// Test that --tags alone triggers hasChanges
		tasks := []task.Task{
			tasktest.New("tick-aaa111", tasktest.Titled("Task")),
		}
		dir, tickDir := setupTickProjectWithTasks(t, tasks)

		// --tags alone should be a valid update (no "at least one flag" error)
		_, stderr, exitCode := runTick(t, dir, "update", "tick-aaa111", "--tags", "api")
		if exitCode != 0 {
			t.Fatalf("tick update tick-aaa111 --tags api exit code = %d, want 0; stderr = %q", exitCode, stderr)
		}
		persisted := readPersistedTasks(t, tickDir)
		if len(persisted[0].Tags) != 1 || persisted[0].Tags[0] != "api" {
			t.Errorf("tags = %v, want [api]", persisted[0].Tags)
		}

		// --clear-tags alone should also be a valid update
		_, stderr, exitCode = runTick(t, dir, "update", "tick-aaa111", "--clear-tags")
		if exitCode != 0 {
			t.Fatalf("tick update tick-aaa111 --clear-tags exit code = %d, want 0; stderr = %q", exitCode, stderr)
		}
		persisted = readPersistedTasks(t, tickDir)
		if len(persisted[0].Tags) != 0 {
			t.Errorf("tags = %v, want empty after --clear-tags", persisted[0].Tags)
		}
	})

	t.Run("it updates task refs with --refs new-ref", func(t *testing.T) {
		tasks := []task.Task{
			tasktest.New("tick-aaa111", tasktest.Titled("Task"), tasktest.Referencing("old-ref")),
		}
		dir, tickDir := setupTickProjectWithTasks(t, tasks)

		_, stderr, exitCode := runTick(t, dir, "update", "tick-aaa111", "--refs", "new-ref")
		if exitCode != 0 {
			t.Fatalf("tick update tick-aaa111 --refs new-ref exit code = %d, want 0; stderr = %q", exitCode, stderr)
		}

		persisted := readPersistedTasks(t, tickDir)
		if len(persisted[0].Refs) != 1 {
			t.Fatalf("len(persisted[0].Refs) = %d, want 1 ref: %v", len(persisted[0].Refs), persisted[0].Refs)
		}
		if persisted[0].Refs[0] != "new-ref" {
			t.Errorf("refs[0] = %q, want %q", persisted[0].Refs[0], "new-ref")
		}
	})

	t.Run("it clears task refs with --clear-refs", func(t *testing.T) {
		tasks := []task.Task{
			tasktest.New("tick-aaa111", tasktest.Titled("Task"), tasktest.Referencing("gh-123", "JIRA-456")),
		}
		dir, tickDir := setupTickProjectWithTasks(t, tasks)

		_, stderr, exitCode := runTick(t, dir, "update", "tick-aaa111", "--clear-refs")
		if exitCode != 0 {
			t.Fatalf("tick update tick-aaa111 --clear-refs exit code = %d, want 0; stderr = %q", exitCode, stderr)
		}

		persisted := readPersistedTasks(t, tickDir)
		if len(persisted[0].Refs) != 0 {
			t.Errorf("refs = %v, want empty", persisted[0].Refs)
		}
	})

	t.Run("it errors on update with --refs and --clear-refs together", func(t *testing.T) {
		tasks := []task.Task{
			tasktest.New("tick-aaa111", tasktest.Titled("Task")),
		}
		dir, _ := setupTickProjectWithTasks(t, tasks)

		_, stderr, exitCode := runTick(t, dir, "update", "tick-aaa111", "--refs", "gh-123", "--clear-refs")
		if exitCode != 2 {
			t.Fatalf("tick update tick-aaa111 --refs gh-123 --clear-refs exit code = %d, want 2", exitCode)
		}
		if want := "Error: --refs and --clear-refs are mutually exclusive\n"; stderr != want {
			t.Errorf("tick update tick-aaa111 --refs gh-123 --clear-refs stderr = %q, want %q", stderr, want)
		}
	})

	t.Run("it errors on update with empty --refs value", func(t *testing.T) {
		tasks := []task.Task{
			tasktest.New("tick-aaa111", tasktest.Titled("Task"), tasktest.Referencing("old-ref")),
		}
		dir, tickDir := setupTickProjectWithTasks(t, tasks)

		_, stderr, exitCode := runTick(t, dir, "update", "tick-aaa111", "--refs", "")
		if exitCode != 2 {
			t.Fatalf(`tick update tick-aaa111 --refs "" exit code = %d, want 2`, exitCode)
		}
		if want := "Error: --refs cannot be empty\nUse --clear-refs to remove all refs.\n"; stderr != want {
			t.Errorf(`tick update tick-aaa111 --refs "" stderr = %q, want %q`, stderr, want)
		}

		// Refs should be unchanged
		persisted := readPersistedTasks(t, tickDir)
		if len(persisted[0].Refs) != 1 || persisted[0].Refs[0] != "old-ref" {
			t.Errorf("refs = %v, want [old-ref] (unchanged)", persisted[0].Refs)
		}
	})

	t.Run("it succeeds with --clear-refs on task with no refs (idempotent)", func(t *testing.T) {
		tasks := []task.Task{
			tasktest.New("tick-aaa111", tasktest.Titled("Task")),
		}
		dir, tickDir := setupTickProjectWithTasks(t, tasks)

		_, stderr, exitCode := runTick(t, dir, "update", "tick-aaa111", "--clear-refs")
		if exitCode != 0 {
			t.Fatalf("tick update tick-aaa111 --clear-refs exit code = %d, want 0; stderr = %q", exitCode, stderr)
		}

		persisted := readPersistedTasks(t, tickDir)
		if len(persisted[0].Refs) != 0 {
			t.Errorf("refs = %v, want empty", persisted[0].Refs)
		}
	})

	t.Run("it reopens done parent when reparenting to it", func(t *testing.T) {
		tasks := []task.Task{
			tasktest.New("tick-aaa111", tasktest.Titled("Done parent"), tasktest.Done()),
			tasktest.New("tick-bbb222", tasktest.Titled("Child")),
		}
		dir, tickDir := setupTickProjectWithTasks(t, tasks)

		stdout, stderr, exitCode := runTick(t, dir, "--pretty", "update", "tick-bbb222", "--parent", "tick-aaa111")
		if exitCode != 0 {
			t.Fatalf("tick --pretty update tick-bbb222 --parent tick-aaa111 exit code = %d, want 0; stderr = %q", exitCode, stderr)
		}

		persisted := readPersistedTasks(t, tickDir)
		parent := findTask(t, persisted, "tick-aaa111")
		child := findTask(t, persisted, "tick-bbb222")
		if child.Parent != "tick-aaa111" {
			t.Errorf("child parent = %q, want %q", child.Parent, "tick-aaa111")
		}
		if parent.Status != task.StatusOpen {
			t.Errorf("parent status = %q, want open (should be reopened)", parent.Status)
		}
		// Output should show the parent's reopen transition
		if !strings.Contains(stdout, "tick-aaa111") {
			t.Errorf("tick --pretty update tick-bbb222 --parent tick-aaa111 stdout = %q, want it to contain parent ID", stdout)
		}
		if !strings.Contains(stdout, "done") || !strings.Contains(stdout, "open") {
			t.Errorf("tick --pretty update tick-bbb222 --parent tick-aaa111 stdout = %q, want it to contain transition from done to open", stdout)
		}
	})

	t.Run("it triggers Rule 3 on original parent when reparenting away", func(t *testing.T) {
		tasks := []task.Task{
			tasktest.New("tick-aaa111", tasktest.Titled("Original parent"), tasktest.InProgress()),
			tasktest.New(
				"tick-bbb222",
				tasktest.Titled("Child done"),
				tasktest.Done(),
				tasktest.ChildOf("tick-aaa111"),
			),
			tasktest.New("tick-ccc333", tasktest.Titled("Child moving"), tasktest.ChildOf("tick-aaa111")),
			tasktest.New("tick-ddd444", tasktest.Titled("New parent")),
		}
		dir, tickDir := setupTickProjectWithTasks(t, tasks)

		// Reparent ccc333 from aaa111 to ddd444. After this, aaa111 has only bbb222 (done) as child.
		// All children terminal with at least one done -> original parent auto-completes to done.
		stdout, stderr, exitCode := runTick(t, dir, "--pretty", "update", "tick-ccc333", "--parent", "tick-ddd444")
		if exitCode != 0 {
			t.Fatalf("tick --pretty update tick-ccc333 --parent tick-ddd444 exit code = %d, want 0; stderr = %q", exitCode, stderr)
		}

		persisted := readPersistedTasks(t, tickDir)
		origParent := findTask(t, persisted, "tick-aaa111")
		if origParent.Status != task.StatusDone {
			t.Errorf("original parent status = %q, want done (Rule 3)", origParent.Status)
		}
		// Output should contain the parent's transition
		if !strings.Contains(stdout, "tick-aaa111") {
			t.Errorf("tick --pretty update tick-ccc333 --parent tick-ddd444 stdout = %q, want it to contain original parent ID for Rule 3 cascade", stdout)
		}
		if !strings.Contains(stdout, "in_progress") || !strings.Contains(stdout, "done") {
			t.Errorf("tick --pretty update tick-ccc333 --parent tick-ddd444 stdout = %q, want it to contain transition from in_progress to done", stdout)
		}
	})

	t.Run("it triggers Rule 3 with cancelled result when all remaining children cancelled", func(t *testing.T) {
		tasks := []task.Task{
			tasktest.New("tick-aaa111", tasktest.Titled("Original parent"), tasktest.InProgress()),
			tasktest.New(
				"tick-bbb222",
				tasktest.Titled("Cancelled child"),
				tasktest.Cancelled(),
				tasktest.ChildOf("tick-aaa111"),
			),
			tasktest.New("tick-ccc333", tasktest.Titled("Child moving"), tasktest.ChildOf("tick-aaa111")),
			tasktest.New("tick-ddd444", tasktest.Titled("New parent")),
		}
		dir, tickDir := setupTickProjectWithTasks(t, tasks)

		// Reparent ccc333 away. Remaining child bbb222 is cancelled, none done -> parent auto-cancelled.
		stdout, stderr, exitCode := runTick(t, dir, "--pretty", "update", "tick-ccc333", "--parent", "tick-ddd444")
		if exitCode != 0 {
			t.Fatalf("tick --pretty update tick-ccc333 --parent tick-ddd444 exit code = %d, want 0; stderr = %q", exitCode, stderr)
		}

		persisted := readPersistedTasks(t, tickDir)
		origParent := findTask(t, persisted, "tick-aaa111")
		if origParent.Status != task.StatusCancelled {
			t.Errorf("original parent status = %q, want cancelled (Rule 3, all cancelled)", origParent.Status)
		}
		// Output should contain the parent's transition
		if !strings.Contains(stdout, "tick-aaa111") {
			t.Errorf("tick --pretty update tick-ccc333 --parent tick-ddd444 stdout = %q, want it to contain original parent ID for Rule 3 cascade", stdout)
		}
		if !strings.Contains(stdout, "in_progress") || !strings.Contains(stdout, "cancelled") {
			t.Errorf("tick --pretty update tick-ccc333 --parent tick-ddd444 stdout = %q, want it to contain transition from in_progress to cancelled", stdout)
		}
	})

	t.Run("it triggers Rule 3 with done result when remaining children are mix of done and cancelled", func(t *testing.T) {
		tasks := []task.Task{
			tasktest.New("tick-aaa111", tasktest.Titled("Original parent"), tasktest.InProgress()),
			tasktest.New(
				"tick-bbb222",
				tasktest.Titled("Done child"),
				tasktest.Done(),
				tasktest.ChildOf("tick-aaa111"),
			),
			tasktest.New(
				"tick-ccc333",
				tasktest.Titled("Cancelled child"),
				tasktest.Cancelled(),
				tasktest.ChildOf("tick-aaa111"),
			),
			tasktest.New("tick-ddd444", tasktest.Titled("Child moving"), tasktest.ChildOf("tick-aaa111")),
			tasktest.New("tick-eee555", tasktest.Titled("New parent")),
		}
		dir, tickDir := setupTickProjectWithTasks(t, tasks)

		// Reparent ddd444 away. Remaining: bbb222 (done), ccc333 (cancelled) -> done wins.
		stdout, stderr, exitCode := runTick(t, dir, "--pretty", "update", "tick-ddd444", "--parent", "tick-eee555")
		if exitCode != 0 {
			t.Fatalf("tick --pretty update tick-ddd444 --parent tick-eee555 exit code = %d, want 0; stderr = %q", exitCode, stderr)
		}

		persisted := readPersistedTasks(t, tickDir)
		origParent := findTask(t, persisted, "tick-aaa111")
		if origParent.Status != task.StatusDone {
			t.Errorf("original parent status = %q, want done (Rule 3, mix of done+cancelled)", origParent.Status)
		}
		// Output should contain the parent's transition
		if !strings.Contains(stdout, "tick-aaa111") {
			t.Errorf("tick --pretty update tick-ddd444 --parent tick-eee555 stdout = %q, want it to contain original parent ID for Rule 3 cascade", stdout)
		}
		if !strings.Contains(stdout, "in_progress") || !strings.Contains(stdout, "done") {
			t.Errorf("tick --pretty update tick-ddd444 --parent tick-eee555 stdout = %q, want it to contain transition from in_progress to done", stdout)
		}
	})

	t.Run("it does not trigger Rule 3 when original parent still has non-terminal children", func(t *testing.T) {
		tasks := []task.Task{
			tasktest.New("tick-aaa111", tasktest.Titled("Original parent"), tasktest.InProgress()),
			tasktest.New("tick-bbb222", tasktest.Titled("Open child"), tasktest.ChildOf("tick-aaa111")),
			tasktest.New("tick-ccc333", tasktest.Titled("Child moving"), tasktest.ChildOf("tick-aaa111")),
			tasktest.New("tick-ddd444", tasktest.Titled("New parent")),
		}
		dir, tickDir := setupTickProjectWithTasks(t, tasks)

		// Reparent ccc333 away. Remaining: bbb222 (open) -> not all terminal, no cascade.
		_, stderr, exitCode := runTick(t, dir, "update", "tick-ccc333", "--parent", "tick-ddd444")
		if exitCode != 0 {
			t.Fatalf("tick update tick-ccc333 --parent tick-ddd444 exit code = %d, want 0; stderr = %q", exitCode, stderr)
		}

		persisted := readPersistedTasks(t, tickDir)
		origParent := findTask(t, persisted, "tick-aaa111")
		if origParent.Status != task.StatusInProgress {
			t.Errorf("original parent status = %q, want in_progress (no Rule 3, non-terminal child remains)", origParent.Status)
		}
	})

	t.Run("it handles clearing parent with Rule 3 evaluation", func(t *testing.T) {
		tasks := []task.Task{
			tasktest.New("tick-aaa111", tasktest.Titled("Original parent"), tasktest.InProgress()),
			tasktest.New(
				"tick-bbb222",
				tasktest.Titled("Done child"),
				tasktest.Done(),
				tasktest.ChildOf("tick-aaa111"),
			),
			tasktest.New("tick-ccc333", tasktest.Titled("Child clearing parent"), tasktest.ChildOf("tick-aaa111")),
		}
		dir, tickDir := setupTickProjectWithTasks(t, tasks)

		// Clear parent on ccc333 (--parent ""). Remaining: bbb222 (done) -> auto-done.
		_, stderr, exitCode := runTick(t, dir, "update", "tick-ccc333", "--parent", "")
		if exitCode != 0 {
			t.Fatalf(`tick update tick-ccc333 --parent "" exit code = %d, want 0; stderr = %q`, exitCode, stderr)
		}

		persisted := readPersistedTasks(t, tickDir)
		origParent := findTask(t, persisted, "tick-aaa111")
		if origParent.Status != task.StatusDone {
			t.Errorf("original parent status = %q, want done (Rule 3 after clearing parent)", origParent.Status)
		}
	})

	t.Run("it handles reparent to done parent plus Rule 3 on original", func(t *testing.T) {
		tasks := []task.Task{
			tasktest.New("tick-aaa111", tasktest.Titled("Original parent"), tasktest.InProgress()),
			tasktest.New(
				"tick-bbb222",
				tasktest.Titled("Done child"),
				tasktest.Done(),
				tasktest.ChildOf("tick-aaa111"),
			),
			tasktest.New("tick-ccc333", tasktest.Titled("Child moving"), tasktest.ChildOf("tick-aaa111")),
			tasktest.New("tick-ddd444", tasktest.Titled("Done new parent"), tasktest.Done()),
		}
		dir, tickDir := setupTickProjectWithTasks(t, tasks)

		// Reparent ccc333 to done parent ddd444 -> ddd444 reopens (Rule 6).
		// Original parent aaa111 left with only bbb222 (done) -> auto-done (Rule 3).
		_, stderr, exitCode := runTick(t, dir, "update", "tick-ccc333", "--parent", "tick-ddd444")
		if exitCode != 0 {
			t.Fatalf("tick update tick-ccc333 --parent tick-ddd444 exit code = %d, want 0; stderr = %q", exitCode, stderr)
		}

		persisted := readPersistedTasks(t, tickDir)
		var origParent, newParent, child task.Task
		for _, tk := range persisted {
			switch tk.ID {
			case "tick-aaa111":
				origParent = tk
			case "tick-ddd444":
				newParent = tk
			case "tick-ccc333":
				child = tk
			}
		}
		if child.Parent != "tick-ddd444" {
			t.Errorf("child parent = %q, want tick-ddd444", child.Parent)
		}
		if newParent.Status != task.StatusOpen {
			t.Errorf("new parent status = %q, want open (reopened via Rule 6)", newParent.Status)
		}
		if origParent.Status != task.StatusDone {
			t.Errorf("original parent status = %q, want done (Rule 3)", origParent.Status)
		}
	})

	t.Run("it rejects --blocks that would create a cycle", func(t *testing.T) {
		// taskA is blocked by taskB. Updating taskB --blocks taskA would create:
		// taskA.blocked_by += [taskB] => but taskA already has taskB in blocked_by.
		// That's a duplicate, not a cycle.
		// Better: taskA blocked by taskB. Update taskA --blocks taskB.
		// => taskB.blocked_by += [taskA] => cycle: taskA -> taskB -> taskA
		taskA := tasktest.New("tick-aaa111", tasktest.Titled("Task A"), tasktest.BlockedBy("tick-bbb222"))
		taskB := tasktest.New("tick-bbb222", tasktest.Titled("Task B"))
		dir, tickDir := setupTickProjectWithTasks(t, []task.Task{taskA, taskB})

		_, stderr, exitCode := runTick(t, dir, "update", "tick-aaa111", "--blocks", "tick-bbb222", "--title", "Updated A")
		if exitCode != 1 {
			t.Errorf(`tick update tick-aaa111 --blocks tick-bbb222 --title "Updated A" exit code = %d, want 1`, exitCode)
		}
		if want := "Error: cannot add dependency: it would make the cycle tick-bbb222 → tick-aaa111 → tick-bbb222\n"; stderr != want {
			t.Errorf(`tick update tick-aaa111 --blocks tick-bbb222 --title "Updated A" stderr = %q, want %q`, stderr, want)
		}

		// Verify taskB's blocked_by was not modified
		persisted := readPersistedTasks(t, tickDir)
		targetB := findTask(t, persisted, "tick-bbb222")
		if len(targetB.BlockedBy) != 0 {
			t.Errorf("taskB blocked_by = %v, want empty (no changes persisted)", targetB.BlockedBy)
		}
	})

	t.Run("it records auto=true on original parent auto-completion when reparenting away", func(t *testing.T) {
		tasks := []task.Task{
			tasktest.New("tick-aaa111", tasktest.Titled("Original parent"), tasktest.InProgress()),
			tasktest.New(
				"tick-bbb222",
				tasktest.Titled("Child done"),
				tasktest.Done(),
				tasktest.ChildOf("tick-aaa111"),
			),
			tasktest.New("tick-ccc333", tasktest.Titled("Child moving"), tasktest.ChildOf("tick-aaa111")),
			tasktest.New("tick-ddd444", tasktest.Titled("New parent")),
		}
		dir, tickDir := setupTickProjectWithTasks(t, tasks)

		_, stderr, exitCode := runTick(t, dir, "update", "tick-ccc333", "--parent", "tick-ddd444")
		if exitCode != 0 {
			t.Fatalf("tick update tick-ccc333 --parent tick-ddd444 exit code = %d, want 0; stderr = %q", exitCode, stderr)
		}

		persisted := readPersistedTasks(t, tickDir)
		origParent := findTask(t, persisted, "tick-aaa111")
		if origParent.Status != task.StatusDone {
			t.Errorf("original parent status = %q, want %q (Rule 3)", origParent.Status, task.StatusDone)
		}
		if len(origParent.Transitions) != 1 {
			t.Fatalf("original parent transitions count = %d, want 1", len(origParent.Transitions))
		}
		if origParent.Transitions[0].From != task.StatusInProgress {
			t.Errorf("transition from = %q, want %q", origParent.Transitions[0].From, task.StatusInProgress)
		}
		if origParent.Transitions[0].To != task.StatusDone {
			t.Errorf("transition to = %q, want %q", origParent.Transitions[0].To, task.StatusDone)
		}
		if origParent.Transitions[0].Auto != true {
			t.Errorf("transition auto = %v, want true", origParent.Transitions[0].Auto)
		}
	})
}

func TestUpdateChangedSection(t *testing.T) {

	// Moving tick-ccc333 from tick-aaa111 to tick-ddd444 fires Rule 6 on the new
	// parent and Rule 3 on the original one.
	bothRules := func() []task.Task {
		return []task.Task{
			tasktest.New("tick-aaa111", tasktest.Titled("Original parent"), tasktest.InProgress()),
			tasktest.New(
				"tick-bbb222",
				tasktest.Titled("Child done"),
				tasktest.Done(),
				tasktest.ChildOf("tick-aaa111"),
			),
			tasktest.New("tick-ccc333", tasktest.Titled("Child moving"), tasktest.ChildOf("tick-aaa111")),
			tasktest.New("tick-ddd444", tasktest.Titled("New parent"), tasktest.Done()),
		}
	}

	t.Run("it collapses update's rule 6 and rule 3 blocks into one table", func(t *testing.T) {
		dir, _ := setupTickProjectWithTasks(t, bothRules())

		stdout, stderr, exitCode := runTick(t, dir, "update", "tick-ccc333", "--parent", "tick-ddd444", "--description", "Some description", "--toon")
		if exitCode != 0 {
			t.Fatalf(`tick update tick-ccc333 --parent tick-ddd444 --description "Some description" --toon exit code = %d, want 0; stderr = %q`, exitCode, stderr)
		}

		keys := toonSectionKeys(t, stdout)
		wantKeys := []string{"id", "blocked_by", "children", "notes", "changed", "description"}
		if !slices.Equal(keys, wantKeys) {
			t.Fatalf("section keys = %#v, want %#v\n%s", keys, wantKeys, stdout)
		}
		rows := toonRows(t, decodeToonDoc(t, stdout), "changed")
		if len(rows) != 2 {
			t.Fatalf("changed has %d rows, want 2: %#v", len(rows), rows)
		}
		assertToonFields(t, rows[0], map[string]any{
			"id": "tick-ddd444", "title": "New parent", "from": "done", "to": "open", "auto": true,
		})
		assertToonFields(t, rows[1], map[string]any{
			"id": "tick-aaa111", "title": "Original parent", "from": "in_progress", "to": "done", "auto": true,
		})
	})

	t.Run("it drops a shared ancestor that ends where it started", func(t *testing.T) {
		tasks := []task.Task{
			tasktest.New("tick-ggg111", tasktest.Titled("Grandparent"), tasktest.Done()),
			tasktest.New(
				"tick-bbb222",
				tasktest.Titled("New parent"),
				tasktest.Done(),
				tasktest.ChildOf("tick-ggg111"),
			),
			tasktest.New(
				"tick-aaa111",
				tasktest.Titled("Original parent"),
				tasktest.InProgress(),
				tasktest.ChildOf("tick-bbb222"),
			),
			tasktest.New(
				"tick-ccc333",
				tasktest.Titled("Child moving"),
				tasktest.Done(),
				tasktest.ChildOf("tick-aaa111"),
			),
			tasktest.New(
				"tick-yyy555",
				tasktest.Titled("Child staying"),
				tasktest.Done(),
				tasktest.ChildOf("tick-aaa111"),
			),
		}
		dir, _ := setupTickProjectWithTasks(t, tasks)

		stdout, stderr, exitCode := runTick(t, dir, "update", "tick-ccc333", "--parent", "tick-bbb222", "--toon")
		if exitCode != 0 {
			t.Fatalf("tick update tick-ccc333 --parent tick-bbb222 --toon exit code = %d, want 0; stderr = %q", exitCode, stderr)
		}

		rows := toonRows(t, decodeToonDoc(t, stdout), "changed")
		for _, row := range rows {
			if row["id"] == "tick-ggg111" {
				t.Errorf("grandparent carries a row %#v, want none (it ends where it started)", row)
			}
		}
		if len(rows) != 1 {
			t.Fatalf("changed has %d rows, want 1: %#v", len(rows), rows)
		}
		assertToonFields(t, rows[0], map[string]any{
			"id": "tick-aaa111", "from": "in_progress", "to": "done", "auto": true,
		})
	})

	t.Run("it emits one JSON object", func(t *testing.T) {
		dir, _ := setupTickProjectWithTasks(t, bothRules())

		stdout, stderr, exitCode := runTick(t, dir, "update", "tick-ccc333", "--parent", "tick-ddd444", "--json")
		if exitCode != 0 {
			t.Fatalf("tick update tick-ccc333 --parent tick-ddd444 --json exit code = %d, want 0; stderr = %q", exitCode, stderr)
		}

		var parsed map[string]any
		if err := json.Unmarshal([]byte(stdout), &parsed); err != nil {
			t.Fatalf("stdout is not one JSON object: %v\n%s", err, stdout)
		}
		changed, ok := parsed["changed"].([]any)
		if !ok {
			t.Fatalf("changed = %#v, want a list", parsed["changed"])
		}
		if len(changed) != 2 {
			t.Fatalf("changed has %d entries, want 2", len(changed))
		}
	})

	t.Run("it emits changed[0] when no status moved", func(t *testing.T) {
		tasks := []task.Task{
			tasktest.New("tick-aaa111", tasktest.Titled("Task")),
		}
		dir, _ := setupTickProjectWithTasks(t, tasks)

		stdout, stderr, exitCode := runTick(t, dir, "update", "tick-aaa111", "--title", "Renamed", "--toon")
		if exitCode != 0 {
			t.Fatalf("tick update tick-aaa111 --title Renamed --toon exit code = %d, want 0; stderr = %q", exitCode, stderr)
		}

		assertCountZeroSection(t, stdout, "changed[0]{id,title,from,to,auto}:")
	})

	t.Run("it prints only the task ID under --quiet", func(t *testing.T) {
		dir, _ := setupTickProjectWithTasks(t, bothRules())

		stdout, stderr, exitCode := runTick(t, dir, "update", "tick-ccc333", "--parent", "tick-ddd444", "--quiet")
		if exitCode != 0 {
			t.Fatalf("tick update tick-ccc333 --parent tick-ddd444 --quiet exit code = %d, want 0; stderr = %q", exitCode, stderr)
		}

		if stdout != "tick-ccc333\n" {
			t.Errorf("stdout = %q, want %q", stdout, "tick-ccc333\n")
		}
	})

	t.Run("it leaves pretty update output unchanged with both blocks", func(t *testing.T) {
		dir, _ := setupTickProjectWithTasks(t, bothRules())

		stdout, stderr, exitCode := runTick(t, dir, "--pretty", "update", "tick-ccc333", "--parent", "tick-ddd444")
		if exitCode != 0 {
			t.Fatalf("tick --pretty update tick-ccc333 --parent tick-ddd444 exit code = %d, want 0; stderr = %q", exitCode, stderr)
		}

		want := "\ntick-ddd444: done \u2192 open\ntick-aaa111: in_progress \u2192 done\n"
		if !strings.HasSuffix(stdout, want) {
			t.Errorf("stdout does not end with %q:\n%s", want, stdout)
		}
	})
}

func TestUpdateDescriptionCap(t *testing.T) {
	seedTask := func(description string) task.Task {
		return tasktest.New("tick-aaa111", tasktest.Titled("Original"), tasktest.Described(description))
	}
	persistedTask := func(t *testing.T, tickDir string) task.Task {
		t.Helper()
		tasks := readPersistedTasks(t, tickDir)
		if len(tasks) != 1 {
			t.Fatalf("len(tasks) = %d, want 1 task", len(tasks))
		}
		return tasks[0]
	}
	showDescription := func(t *testing.T, dir string) string {
		t.Helper()
		doc := decodeToonDoc(t, runTickOK(t, dir, "show", "tick-aaa111"))
		desc, ok := doc["description"].(string)
		if !ok {
			t.Fatalf("show document has no string description: %#v", doc["description"])
		}
		return desc
	}
	const refusal = "Error: description is 50001 characters, over the 50000-character limit; nothing was saved\n"

	tests := []struct {
		name        string
		description string
		want        string
	}{
		{
			name:        "it sets a description of exactly 50000 characters",
			description: strings.Repeat("a", 50000),
			want:        strings.Repeat("a", 50000),
		},
		{
			name:        "it sets a description of exactly 50000 multibyte characters",
			description: strings.Repeat("\U0001F600", 50000),
			want:        strings.Repeat("\U0001F600", 50000),
		},
		{
			name:        "it sets 50000 characters wrapped in whitespace and stores them trimmed",
			description: " \t\n" + strings.Repeat("b", 50000) + "\n\t ",
			want:        strings.Repeat("b", 50000),
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			dir, tickDir := setupTickProjectWithTasks(t, []task.Task{seedTask("short")})
			_, stderr, exitCode := runTick(t, dir, "update", "tick-aaa111", "--description", tc.description)
			if exitCode != 0 {
				t.Fatalf("tick update tick-aaa111 --description %s exit code = %d, want 0; stderr = %q", tc.description, exitCode, stderr)
			}
			if got := persistedTask(t, tickDir).Description; got != tc.want {
				t.Errorf("stored description differs: %d characters, want %d", len([]rune(got)), len([]rune(tc.want)))
			}
			if got := showDescription(t, dir); got != tc.want {
				t.Errorf("show description differs: %d characters, want %d", len([]rune(got)), len([]rune(tc.want)))
			}
		})
	}

	t.Run("it refuses 50001 characters and leaves a current store byte-for-byte unchanged", func(t *testing.T) {
		dir, tickDir := setupTickProjectWithTasks(t, []task.Task{seedTask("short")})
		if got := showDescription(t, dir); got != "short" {
			t.Fatalf("seed description = %q, want %q", got, "short")
		}
		jsonlPath := filepath.Join(tickDir, "tasks.jsonl")
		cachePath := filepath.Join(tickDir, "cache.db")
		jsonlBefore := readFileBytes(t, jsonlPath)
		cacheBefore := readFileBytes(t, cachePath)

		stdout, stderr, exitCode := runTick(t, dir, "--pretty", "update", "tick-aaa111", "--description", strings.Repeat("a", 50001))
		if exitCode != 2 {
			t.Fatalf("tick --pretty update tick-aaa111 --description %s exit code = %d, want 2", strings.Repeat("a", 50001), exitCode)
		}
		if stderr != refusal {
			t.Errorf("stderr = %q, want %q", stderr, refusal)
		}
		if stdout != "" {
			t.Errorf("stdout = %q, want empty", stdout)
		}
		if !bytes.Equal(readFileBytes(t, jsonlPath), jsonlBefore) {
			t.Error("tasks.jsonl changed after a refused update")
		}
		if !bytes.Equal(readFileBytes(t, cachePath), cacheBefore) {
			t.Error("cache.db changed after a refused update")
		}
		if got := persistedTask(t, tickDir).Description; got != "short" {
			t.Errorf("description = %q, want %q", got, "short")
		}
	})

	t.Run("it refuses a title change carried alongside an over-cap description", func(t *testing.T) {
		dir, tickDir := setupTickProjectWithTasks(t, []task.Task{seedTask("short")})
		_, stderr, exitCode := runTick(t, dir, "update", "tick-aaa111", "--title", "New", "--description", strings.Repeat("a", 50001))
		if exitCode != 2 {
			t.Fatalf("tick update tick-aaa111 --title New --description %s exit code = %d, want 2", strings.Repeat("a", 50001), exitCode)
		}
		if stderr != refusal {
			t.Errorf("stderr = %q, want %q", stderr, refusal)
		}
		got := persistedTask(t, tickDir)
		if got.Title != "Original" {
			t.Errorf("title = %q, want %q", got.Title, "Original")
		}
		if got.Description != "short" {
			t.Errorf("description = %q, want %q", got.Description, "short")
		}
	})

	t.Run("it reports the trimmed length of a padded over-cap description", func(t *testing.T) {
		dir, tickDir := setupTickProjectWithTasks(t, []task.Task{seedTask("short")})
		description := "  \n\t" + strings.Repeat("a", 50001) + "\t\n  "
		_, stderr, exitCode := runTick(t, dir, "update", "tick-aaa111", "--description", description)
		if exitCode != 2 {
			t.Fatalf("tick update tick-aaa111 --description %s exit code = %d, want 2", description, exitCode)
		}
		if stderr != refusal {
			t.Errorf("stderr = %q, want %q", stderr, refusal)
		}
		if got := persistedTask(t, tickDir).Description; got != "short" {
			t.Errorf("description = %q, want %q", got, "short")
		}
	})

	overCap := strings.Repeat("d", 60000)

	t.Run("it shows and retitles a task whose stored description is over the cap", func(t *testing.T) {
		dir, tickDir := setupTickProjectWithTasks(t, []task.Task{seedTask(overCap)})
		if got := showDescription(t, dir); got != overCap {
			t.Errorf("show description differs: %d characters, want %d", len([]rune(got)), len([]rune(overCap)))
		}
		_, stderr, exitCode := runTick(t, dir, "update", "tick-aaa111", "--title", "New")
		if exitCode != 0 {
			t.Fatalf("tick update tick-aaa111 --title New exit code = %d, want 0; stderr = %q", exitCode, stderr)
		}
		got := persistedTask(t, tickDir)
		if got.Title != "New" {
			t.Errorf("title = %q, want %q", got.Title, "New")
		}
		if got.Description != overCap {
			t.Errorf("description changed: %d characters, want %d", len([]rune(got.Description)), len([]rune(overCap)))
		}
	})

	t.Run("it starts and notes a task whose stored description is over the cap", func(t *testing.T) {
		dir, tickDir := setupTickProjectWithTasks(t, []task.Task{seedTask(overCap)})
		if _, stderr, exitCode := runTick(t, dir, "start", "tick-aaa111"); exitCode != 0 {
			t.Fatalf("start exit code = %d, want 0; stderr = %q", exitCode, stderr)
		}
		got := persistedTask(t, tickDir)
		if got.Status != task.StatusInProgress {
			t.Errorf("status = %q, want %q", got.Status, task.StatusInProgress)
		}
		if got.Description != overCap {
			t.Errorf("description changed after start: %d characters, want %d", len([]rune(got.Description)), len([]rune(overCap)))
		}

		if _, stderr, exitCode := runTick(t, dir, "note", "add", "tick-aaa111", "text"); exitCode != 0 {
			t.Fatalf("note add exit code = %d, want 0; stderr = %q", exitCode, stderr)
		}
		got = persistedTask(t, tickDir)
		if len(got.Notes) != 1 || got.Notes[0].Text != "text" {
			t.Errorf("notes = %#v, want one note with text %q", got.Notes, "text")
		}
		if got.Description != overCap {
			t.Errorf("description changed after note add: %d characters, want %d", len([]rune(got.Description)), len([]rune(overCap)))
		}
	})
}
