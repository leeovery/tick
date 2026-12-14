package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/leeovery/tick/internal/storage"
	"github.com/leeovery/tick/internal/task"
	"github.com/leeovery/tick/internal/task/tasktest"
)

// setupTickProject creates a .tick/ directory with an empty tasks.jsonl file
// and returns the temp directory path and the .tick/ path.
func setupTickProject(t *testing.T) (string, string) {
	t.Helper()
	dir := t.TempDir()
	tickDir := filepath.Join(dir, ".tick")
	if err := os.Mkdir(tickDir, 0755); err != nil {
		t.Fatalf("failed to create .tick/: %v", err)
	}
	writeTasksFile(t, tickDir, "")
	return dir, tickDir
}

// setupTickProjectWithTasks creates a .tick/ project with pre-existing tasks.
func setupTickProjectWithTasks(t *testing.T, tasks []task.Task) (string, string) {
	t.Helper()
	data, err := storage.MarshalJSONL(tasks)
	if err != nil {
		t.Fatalf("failed to marshal tasks: %v", err)
	}
	return setupRawProject(t, string(data))
}

// setupRawProject creates a .tick/ project whose tasks.jsonl holds content
// byte for byte.
func setupRawProject(t *testing.T, content string) (string, string) {
	t.Helper()
	dir, tickDir := setupTickProject(t)
	writeTasksFile(t, tickDir, content)
	return dir, tickDir
}

// writeTasksFile writes content to tasks.jsonl in tickDir byte for byte.
func writeTasksFile(t *testing.T, tickDir, content string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(tickDir, "tasks.jsonl"), []byte(content), 0644); err != nil {
		t.Fatalf("failed to write tasks.jsonl: %v", err)
	}
}

// jsonlOf is lines as tasks.jsonl holds them, each ending in a newline.
func jsonlOf(lines ...string) string {
	return strings.Join(lines, "\n") + "\n"
}

// readPersistedTasks reads tasks from the .tick/tasks.jsonl file.
func readPersistedTasks(t *testing.T, tickDir string) []task.Task {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(tickDir, "tasks.jsonl"))
	if err != nil {
		t.Fatalf("failed to read persisted tasks: %v", err)
	}
	tasks, err := storage.ParseJSONL(data)
	if err != nil {
		t.Fatalf("failed to parse persisted tasks: %v", err)
	}
	return tasks
}

// findTask returns the task id names in tasks, failing the test when none does.
func findTask(t *testing.T, tasks []task.Task, id task.ID) task.Task {
	t.Helper()
	i, found := task.Find(tasks, id)
	if !found {
		t.Fatalf("no task %s in %v", id, tasks)
	}
	return tasks[i]
}

func TestCreate(t *testing.T) {
	t.Run("it creates a task with only a title (defaults applied)", func(t *testing.T) {
		dir, tickDir := setupTickProject(t)
		stdout, stderr, exitCode := runTick(t, dir, "--pretty", "create", "My first task")
		if exitCode != 0 {
			t.Fatalf(`tick --pretty create "My first task" exit code = %d, want 0; stderr = %q`, exitCode, stderr)
		}
		if stderr != "" {
			t.Errorf(`tick --pretty create "My first task" stderr = %q, want it to be empty`, stderr)
		}

		tasks := readPersistedTasks(t, tickDir)
		if len(tasks) != 1 {
			t.Fatalf("len(tasks) = %d, want 1 task", len(tasks))
		}
		tk := tasks[0]
		if tk.Title != "My first task" {
			t.Errorf("title = %q, want %q", tk.Title, "My first task")
		}
		if tk.Status != task.StatusOpen {
			t.Errorf("status = %q, want %q", tk.Status, task.StatusOpen)
		}
		if tk.Priority != 2 {
			t.Errorf("priority = %d, want 2", tk.Priority)
		}
		if tk.Description != "" {
			t.Errorf("description = %q, want empty", tk.Description)
		}
		if len(tk.BlockedBy) != 0 {
			t.Errorf("blocked_by = %v, want empty", tk.BlockedBy)
		}
		if tk.Parent != "" {
			t.Errorf("parent = %q, want empty", tk.Parent)
		}

		// Verify output contains the task ID
		if !strings.Contains(stdout, string(tk.ID)) {
			t.Errorf(`tick --pretty create "My first task" stdout = %q, want it to contain task ID %q`, tk.ID, stdout)
		}
	})

	t.Run("it stamps created and updated with the clock's time", func(t *testing.T) {
		dir, tickDir := setupTickProject(t)
		if _, stderr, exitCode := runTick(t, dir, "create", "Stamped task"); exitCode != 0 {
			t.Fatalf(`tick create "Stamped task" exit code = %d, want 0; stderr = %q`, exitCode, stderr)
		}

		tk := readPersistedTasks(t, tickDir)[0]
		if !tk.Created.Equal(testStamp) {
			t.Errorf("created = %v, want %v", tk.Created, testStamp)
		}
		if !tk.Updated.Equal(testStamp) {
			t.Errorf("updated = %v, want %v", tk.Updated, testStamp)
		}
	})

	t.Run("it creates a task with all optional fields specified", func(t *testing.T) {
		existingTask := tasktest.New("tick-aaa111", tasktest.Titled("Blocker task"))
		parentTask := tasktest.New("tick-bbb222", tasktest.Titled("Parent task"))
		dir, tickDir := setupTickProjectWithTasks(t, []task.Task{existingTask, parentTask})

		stdout, stderr, exitCode := runTick(t, dir, "--pretty", "create",
			"Full task",
			"--priority", "1",
			"--description", "A detailed description",
			"--blocked-by", "tick-aaa111",
			"--parent", "tick-bbb222",
		)
		if exitCode != 0 {
			t.Fatalf(`tick --pretty create "Full task" --priority 1 --description "A detailed description" --blocked-by tick-aaa111 --parent tick-bbb222 exit code = %d, want 0; stderr = %q`, exitCode, stderr)
		}

		tasks := readPersistedTasks(t, tickDir)
		if len(tasks) != 3 {
			t.Fatalf("len(tasks) = %d, want 3 tasks", len(tasks))
		}
		// New task should be the last one appended
		tk := tasks[2]
		if tk.Title != "Full task" {
			t.Errorf("title = %q, want %q", tk.Title, "Full task")
		}
		if tk.Priority != 1 {
			t.Errorf("priority = %d, want 1", tk.Priority)
		}
		if tk.Description != "A detailed description" {
			t.Errorf("description = %q, want %q", tk.Description, "A detailed description")
		}
		if len(tk.BlockedBy) != 1 || tk.BlockedBy[0] != "tick-aaa111" {
			t.Errorf("blocked_by = %v, want [tick-aaa111]", tk.BlockedBy)
		}
		if tk.Parent != "tick-bbb222" {
			t.Errorf("parent = %q, want %q", tk.Parent, "tick-bbb222")
		}

		if !strings.Contains(stdout, string(tk.ID)) {
			t.Errorf("stdout = %q, want it to contain task ID %q", tk.ID, stdout)
		}
	})

	t.Run("it generates a unique ID for the created task", func(t *testing.T) {
		dir, tickDir := setupTickProject(t)
		runTickOK(t, dir, "create", "Task one")
		runTickOK(t, dir, "create", "Task two")

		tasks := readPersistedTasks(t, tickDir)
		if len(tasks) != 2 {
			t.Fatalf("len(tasks) = %d, want 2 tasks", len(tasks))
		}
		if tasks[0].ID == tasks[1].ID {
			t.Errorf("IDs should be unique, both are %q", tasks[0].ID)
		}
		for _, tk := range tasks {
			if !strings.HasPrefix(string(tk.ID), "tick-") {
				t.Errorf("ID %q does not have tick- prefix", tk.ID)
			}
			if len(tk.ID) != 11 {
				t.Errorf("ID %q should be 11 chars (tick- + 6 hex), got %d", tk.ID, len(tk.ID))
			}
		}
	})

	t.Run("it sets status to open on creation", func(t *testing.T) {
		dir, tickDir := setupTickProject(t)
		_, _, exitCode := runTick(t, dir, "create", "Status check")
		if exitCode != 0 {
			t.Fatalf(`tick create "Status check" exit code = %d, want 0`, exitCode)
		}
		tasks := readPersistedTasks(t, tickDir)
		if len(tasks) != 1 {
			t.Fatalf("len(tasks) = %d, want 1 task", len(tasks))
		}
		if tasks[0].Status != task.StatusOpen {
			t.Errorf("status = %q, want %q", tasks[0].Status, task.StatusOpen)
		}
	})

	t.Run("it sets default priority to 2 when not specified", func(t *testing.T) {
		dir, tickDir := setupTickProject(t)
		_, _, exitCode := runTick(t, dir, "create", "Priority check")
		if exitCode != 0 {
			t.Fatalf(`tick create "Priority check" exit code = %d, want 0`, exitCode)
		}
		tasks := readPersistedTasks(t, tickDir)
		if len(tasks) != 1 {
			t.Fatalf("len(tasks) = %d, want 1 task", len(tasks))
		}
		if tasks[0].Priority != 2 {
			t.Errorf("priority = %d, want 2", tasks[0].Priority)
		}
	})

	t.Run("it sets priority from --priority flag", func(t *testing.T) {
		dir, tickDir := setupTickProject(t)
		_, _, exitCode := runTick(t, dir, "create", "High priority", "--priority", "0")
		if exitCode != 0 {
			t.Fatalf(`tick create "High priority" --priority 0 exit code = %d, want 0`, exitCode)
		}
		tasks := readPersistedTasks(t, tickDir)
		if len(tasks) != 1 {
			t.Fatalf("len(tasks) = %d, want 1 task", len(tasks))
		}
		if tasks[0].Priority != 0 {
			t.Errorf("priority = %d, want 0", tasks[0].Priority)
		}
	})

	t.Run("it rejects priority outside 0-4 range or not an integer, in one wording", func(t *testing.T) {
		dir, _ := setupTickProject(t)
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
				_, stderr, exitCode := runTick(t, dir, "create", "Bad priority", "--priority", tt.priority)
				if exitCode != 2 {
					t.Errorf(`tick create "Bad priority" --priority %s exit code = %d, want 2`, tt.priority, exitCode)
				}
				want := "Error: invalid priority \"" + tt.priority + "\": must be an integer from 0 to 4\n"
				if stderr != want {
					t.Errorf(`tick create "Bad priority" --priority tt.priority stderr = %q, want %q`, stderr, want)
				}
			})
		}
	})

	t.Run("it sets description from --description flag", func(t *testing.T) {
		dir, tickDir := setupTickProject(t)
		_, _, exitCode := runTick(t, dir, "create", "With desc", "--description", "My detailed description")
		if exitCode != 0 {
			t.Fatalf(`tick create "With desc" --description "My detailed description" exit code = %d, want 0`, exitCode)
		}
		tasks := readPersistedTasks(t, tickDir)
		if len(tasks) != 1 {
			t.Fatalf("len(tasks) = %d, want 1 task", len(tasks))
		}
		if tasks[0].Description != "My detailed description" {
			t.Errorf("description = %q, want %q", tasks[0].Description, "My detailed description")
		}
	})

	t.Run("it trims description on create", func(t *testing.T) {
		dir, tickDir := setupTickProject(t)
		_, _, exitCode := runTick(t, dir, "create", "With desc", "--description", "  Trimmed desc  ")
		if exitCode != 0 {
			t.Fatalf(`tick create "With desc" --description "  Trimmed desc  " exit code = %d, want 0`, exitCode)
		}
		tasks := readPersistedTasks(t, tickDir)
		if tasks[0].Description != "Trimmed desc" {
			t.Errorf("description = %q, want %q", tasks[0].Description, "Trimmed desc")
		}
	})

	t.Run("it allows empty --description on create", func(t *testing.T) {
		dir, tickDir := setupTickProject(t)
		_, _, exitCode := runTick(t, dir, "create", "No desc", "--description", "")
		if exitCode != 0 {
			t.Fatalf(`tick create "No desc" --description "" exit code = %d, want 0`, exitCode)
		}
		tasks := readPersistedTasks(t, tickDir)
		if tasks[0].Description != "" {
			t.Errorf("description = %q, want empty", tasks[0].Description)
		}
	})

	t.Run("it sets blocked_by from --blocked-by flag (single ID)", func(t *testing.T) {
		existingTask := tasktest.New("tick-aaa111", tasktest.Titled("Blocker"))
		dir, tickDir := setupTickProjectWithTasks(t, []task.Task{existingTask})

		_, _, exitCode := runTick(t, dir, "create", "Blocked task", "--blocked-by", "tick-aaa111")
		if exitCode != 0 {
			t.Fatalf(`tick create "Blocked task" --blocked-by tick-aaa111 exit code = %d, want 0`, exitCode)
		}
		tasks := readPersistedTasks(t, tickDir)
		newTask := tasks[len(tasks)-1]
		if len(newTask.BlockedBy) != 1 || newTask.BlockedBy[0] != "tick-aaa111" {
			t.Errorf("blocked_by = %v, want [tick-aaa111]", newTask.BlockedBy)
		}
	})

	t.Run("it sets blocked_by from --blocked-by flag (multiple comma-separated IDs)", func(t *testing.T) {
		tasks := []task.Task{
			tasktest.New("tick-aaa111", tasktest.Titled("Blocker 1")),
			tasktest.New("tick-bbb222", tasktest.Titled("Blocker 2")),
		}
		dir, tickDir := setupTickProjectWithTasks(t, tasks)

		_, _, exitCode := runTick(t, dir, "create", "Multi blocked", "--blocked-by", "tick-aaa111,tick-bbb222")
		if exitCode != 0 {
			t.Fatalf(`tick create "Multi blocked" --blocked-by tick-aaa111,tick-bbb222 exit code = %d, want 0`, exitCode)
		}
		persisted := readPersistedTasks(t, tickDir)
		newTask := persisted[len(persisted)-1]
		if len(newTask.BlockedBy) != 2 {
			t.Fatalf("blocked_by length = %d, want 2", len(newTask.BlockedBy))
		}
		if newTask.BlockedBy[0] != "tick-aaa111" || newTask.BlockedBy[1] != "tick-bbb222" {
			t.Errorf("blocked_by = %v, want [tick-aaa111 tick-bbb222]", newTask.BlockedBy)
		}
	})

	t.Run("it updates target tasks' blocked_by when --blocks is used", func(t *testing.T) {
		existingTask := tasktest.New("tick-aaa111", tasktest.Titled("Target task"))
		dir, tickDir := setupTickProjectWithTasks(t, []task.Task{existingTask})

		_, _, exitCode := runTick(t, dir, "create", "Blocking task", "--blocks", "tick-aaa111")
		if exitCode != 0 {
			t.Fatalf(`tick create "Blocking task" --blocks tick-aaa111 exit code = %d, want 0`, exitCode)
		}
		persisted := readPersistedTasks(t, tickDir)
		// Find the target task
		var target task.Task
		var newTask task.Task
		for _, tk := range persisted {
			if tk.ID == "tick-aaa111" {
				target = tk
			} else {
				newTask = tk
			}
		}
		// The target's blocked_by should now contain the new task's ID
		if len(target.BlockedBy) != 1 || target.BlockedBy[0] != newTask.ID {
			t.Errorf("target blocked_by = %v, want [%s]", target.BlockedBy, newTask.ID)
		}
		// Target's updated timestamp should be refreshed
		if !target.Updated.Equal(testStamp) {
			t.Errorf("target updated = %v, want %v", target.Updated, testStamp)
		}
	})

	t.Run("it sets parent from --parent flag", func(t *testing.T) {
		parentTask := tasktest.New("tick-ppp111", tasktest.Titled("Parent"))
		dir, tickDir := setupTickProjectWithTasks(t, []task.Task{parentTask})

		_, _, exitCode := runTick(t, dir, "create", "Child task", "--parent", "tick-ppp111")
		if exitCode != 0 {
			t.Fatalf(`tick create "Child task" --parent tick-ppp111 exit code = %d, want 0`, exitCode)
		}
		persisted := readPersistedTasks(t, tickDir)
		newTask := persisted[len(persisted)-1]
		if newTask.Parent != "tick-ppp111" {
			t.Errorf("parent = %q, want %q", newTask.Parent, "tick-ppp111")
		}
	})

	t.Run("it errors when title is missing", func(t *testing.T) {
		dir, _ := setupTickProject(t)
		_, stderr, exitCode := runTick(t, dir, "create")
		if exitCode != 2 {
			t.Errorf("tick create exit code = %d, want 2", exitCode)
		}
		if want := "Error: title is required\nUsage: tick create <title> [flags]\n"; stderr != want {
			t.Errorf("tick create stderr = %q, want %q", stderr, want)
		}
	})

	t.Run("it errors when title is empty string", func(t *testing.T) {
		dir, _ := setupTickProject(t)
		_, stderr, exitCode := runTick(t, dir, "create", "")
		if exitCode != 2 {
			t.Errorf(`tick create "" exit code = %d, want 2`, exitCode)
		}
		if want := "Error: title is required\nUsage: tick create <title> [flags]\n"; stderr != want {
			t.Errorf(`tick create "" stderr = %q, want %q`, stderr, want)
		}
	})

	t.Run("it errors when title is whitespace only", func(t *testing.T) {
		dir, _ := setupTickProject(t)
		_, stderr, exitCode := runTick(t, dir, "create", "   ")
		if exitCode != 2 {
			t.Errorf(`tick create "   " exit code = %d, want 2`, exitCode)
		}
		if want := "Error: title is required\nUsage: tick create <title> [flags]\n"; stderr != want {
			t.Errorf(`tick create "   " stderr = %q, want %q`, stderr, want)
		}
	})

	t.Run("it errors when --blocked-by references non-existent task", func(t *testing.T) {
		dir, _ := setupTickProject(t)
		_, stderr, exitCode := runTick(t, dir, "create", "Task", "--blocked-by", "tick-nonexist")
		if exitCode != 1 {
			t.Errorf("tick create Task --blocked-by tick-nonexist exit code = %d, want 1", exitCode)
		}
		if want := "Error: task \"tick-nonexist\" not found\n"; stderr != want {
			t.Errorf("tick create Task --blocked-by tick-nonexist stderr = %q, want %q", stderr, want)
		}
	})

	t.Run("it errors when --blocks references non-existent task", func(t *testing.T) {
		dir, _ := setupTickProject(t)
		_, stderr, exitCode := runTick(t, dir, "create", "Task", "--blocks", "tick-nonexist")
		if exitCode != 1 {
			t.Errorf("tick create Task --blocks tick-nonexist exit code = %d, want 1", exitCode)
		}
		if want := "Error: task \"tick-nonexist\" not found\n"; stderr != want {
			t.Errorf("tick create Task --blocks tick-nonexist stderr = %q, want %q", stderr, want)
		}
	})

	t.Run("it errors when --parent references non-existent task", func(t *testing.T) {
		dir, _ := setupTickProject(t)
		_, stderr, exitCode := runTick(t, dir, "create", "Task", "--parent", "tick-nonexist")
		if exitCode != 1 {
			t.Errorf("tick create Task --parent tick-nonexist exit code = %d, want 1", exitCode)
		}
		if want := "Error: task \"tick-nonexist\" not found\n"; stderr != want {
			t.Errorf("tick create Task --parent tick-nonexist stderr = %q, want %q", stderr, want)
		}
	})

	t.Run("it blocks creating a task with cancelled parent", func(t *testing.T) {
		parentTask := tasktest.New("tick-ppp111", tasktest.Titled("Cancelled parent"), tasktest.Cancelled())
		dir, _ := setupTickProjectWithTasks(t, []task.Task{parentTask})

		_, stderr, exitCode := runTick(t, dir, "create", "Child task", "--parent", "tick-ppp111")
		if exitCode != 1 {
			t.Errorf(`tick create "Child task" --parent tick-ppp111 exit code = %d, want 1`, exitCode)
		}
		want := "Error: cannot add child to cancelled task\nReopen tick-ppp111 first.\n"
		if stderr != want {
			t.Errorf(`tick create "Child task" --parent tick-ppp111 stderr = %q, want %q`, stderr, want)
		}
	})

	t.Run("it persists the task to tasks.jsonl via atomic write", func(t *testing.T) {
		dir, tickDir := setupTickProject(t)
		_, _, exitCode := runTick(t, dir, "create", "Persisted task")
		if exitCode != 0 {
			t.Fatalf(`tick create "Persisted task" exit code = %d, want 0`, exitCode)
		}

		// Read the raw file to verify it was written
		jsonlPath := filepath.Join(tickDir, "tasks.jsonl")
		data, err := os.ReadFile(jsonlPath)
		if err != nil {
			t.Fatalf("failed to read tasks.jsonl: %v", err)
		}
		if len(data) == 0 {
			t.Fatal("tasks.jsonl should not be empty after create")
		}

		// Verify it's valid JSONL
		var raw map[string]any
		lines := strings.TrimSpace(string(data))
		if err := json.Unmarshal([]byte(lines), &raw); err != nil {
			t.Errorf("tasks.jsonl content is not valid JSON: %v", err)
		}
		if raw["title"] != "Persisted task" {
			t.Errorf("persisted title = %v, want %q", raw["title"], "Persisted task")
		}
	})

	t.Run("it outputs full task details on success", func(t *testing.T) {
		dir, tickDir := setupTickProject(t)
		stdout, _, exitCode := runTick(t, dir, "--pretty", "create", "Output check")
		if exitCode != 0 {
			t.Fatalf(`tick --pretty create "Output check" exit code = %d, want 0`, exitCode)
		}

		tasks := readPersistedTasks(t, tickDir)
		tk := tasks[0]

		// Output should contain key fields
		if !strings.Contains(stdout, string(tk.ID)) {
			t.Errorf(`tick --pretty create "Output check" stdout = %q, want it to contain ID %q`, tk.ID, stdout)
		}
		if !strings.Contains(stdout, "Output check") {
			t.Errorf(`tick --pretty create "Output check" stdout = %q, want it to contain title`, stdout)
		}
		if !strings.Contains(stdout, "open") {
			t.Errorf(`tick --pretty create "Output check" stdout = %q, want it to contain status 'open'`, stdout)
		}
	})

	t.Run("it outputs only task ID with --quiet flag", func(t *testing.T) {
		dir, tickDir := setupTickProject(t)
		stdout, _, exitCode := runTick(t, dir, "create", "--quiet", "Quiet task")
		if exitCode != 0 {
			t.Fatalf(`tick create --quiet "Quiet task" exit code = %d, want 0`, exitCode)
		}

		tasks := readPersistedTasks(t, tickDir)
		tk := tasks[0]

		expected := string(tk.ID) + "\n"
		if stdout != expected {
			t.Errorf("stdout = %q, want %q", stdout, expected)
		}
	})

	t.Run("it normalizes input IDs to lowercase", func(t *testing.T) {
		existingTask := tasktest.New("tick-aaa111", tasktest.Titled("Blocker"))
		dir, tickDir := setupTickProjectWithTasks(t, []task.Task{existingTask})

		_, _, exitCode := runTick(t, dir, "create", "Normalized", "--blocked-by", "TICK-AAA111")
		if exitCode != 0 {
			t.Fatalf("tick create Normalized --blocked-by TICK-AAA111 exit code = %d, want 0", exitCode)
		}
		persisted := readPersistedTasks(t, tickDir)
		newTask := persisted[len(persisted)-1]
		if len(newTask.BlockedBy) != 1 || newTask.BlockedBy[0] != "tick-aaa111" {
			t.Errorf("blocked_by = %v, want [tick-aaa111]", newTask.BlockedBy)
		}
	})

	t.Run("it trims whitespace from title", func(t *testing.T) {
		dir, tickDir := setupTickProject(t)
		_, _, exitCode := runTick(t, dir, "create", "  Trimmed title  ")
		if exitCode != 0 {
			t.Fatalf(`tick create "  Trimmed title  " exit code = %d, want 0`, exitCode)
		}
		tasks := readPersistedTasks(t, tickDir)
		if len(tasks) != 1 {
			t.Fatalf("len(tasks) = %d, want 1 task", len(tasks))
		}
		if tasks[0].Title != "Trimmed title" {
			t.Errorf("title = %q, want %q", tasks[0].Title, "Trimmed title")
		}
	})

	t.Run("it rejects --blocked-by that would create child-blocked-by-parent dependency", func(t *testing.T) {
		parentTask := tasktest.New("tick-ppp111", tasktest.Titled("Parent"))
		dir, tickDir := setupTickProjectWithTasks(t, []task.Task{parentTask})

		_, stderr, exitCode := runTick(t, dir, "create", "Child task", "--parent", "tick-ppp111", "--blocked-by", "tick-ppp111")
		if exitCode != 1 {
			t.Errorf(`tick create "Child task" --parent tick-ppp111 --blocked-by tick-ppp111 exit code = %d, want 1`, exitCode)
		}
		id := refusedNewID(t, stderr, []task.Task{parentTask})
		if want := "Error: cannot add dependency: tick-ppp111 is the parent of " + id + ", and a parent is ready only once its children are done, so neither could start\n"; stderr != want {
			t.Errorf(`tick create "Child task" --parent tick-ppp111 --blocked-by tick-ppp111 stderr = %q, want %q`, stderr, want)
		}
		// Verify no new task was persisted
		persisted := readPersistedTasks(t, tickDir)
		if len(persisted) != 1 {
			t.Errorf("len(persisted) = %d, want 1 task (only pre-existing)", len(persisted))
		}
	})

	t.Run("it rejects --blocked-by that would create a cycle", func(t *testing.T) {
		// taskA is blocked by taskB. If we create taskC blocked-by taskA,
		// then taskC -> taskA is not itself a cycle.
		// We need: taskA blocked by taskB. Create new task with --blocked-by taskB,
		// and new task --blocks taskA => taskA would be blocked by both taskB and new task.
		// Actually, for a direct cycle test via --blocked-by:
		// taskA exists, blocked by nothing. Create taskB --blocked-by taskA.
		// That is valid. We need a scenario where the new task's blocked_by creates a cycle.
		//
		// Cycle scenario: taskA is already blocked by taskB (which doesn't exist yet).
		// But we can't reference non-existent tasks...
		//
		// For create --blocked-by to create a cycle, the new task must appear in some
		// existing task's blocked_by chain that leads back to one of the new task's blocked_by.
		// But the new task doesn't exist yet, so no existing task can reference it.
		// The only way is via --blocks simultaneously:
		// Create taskC --blocked-by taskA --blocks taskA
		// => taskC.blocked_by = [taskA], taskA.blocked_by += [taskC]
		// => cycle: taskC -> taskA -> taskC
		taskA := tasktest.New("tick-aaa111", tasktest.Titled("Task A"))
		dir, tickDir := setupTickProjectWithTasks(t, []task.Task{taskA})

		_, stderr, exitCode := runTick(t, dir, "create", "Task C", "--blocked-by", "tick-aaa111", "--blocks", "tick-aaa111")
		if exitCode != 1 {
			t.Errorf(`tick create "Task C" --blocked-by tick-aaa111 --blocks tick-aaa111 exit code = %d, want 1`, exitCode)
		}
		id := refusedNewID(t, stderr, []task.Task{taskA})
		if want := "Error: cannot add dependency: it would make the cycle " + id + " → tick-aaa111 → " + id + "\n"; stderr != want {
			t.Errorf(`tick create "Task C" --blocked-by tick-aaa111 --blocks tick-aaa111 stderr = %q, want %q`, stderr, want)
		}
		// Verify no new task was persisted
		persisted := readPersistedTasks(t, tickDir)
		if len(persisted) != 1 {
			t.Errorf("len(persisted) = %d, want 1 task (only pre-existing)", len(persisted))
		}
	})

	t.Run("it rejects --blocks that would create child-blocked-by-parent dependency", func(t *testing.T) {
		// For create --blocks, the new task gets a random ID that no existing child
		// references as parent. So child-blocked-by-parent via create --blocks is
		// architecturally impossible in current design. The validation code is still
		// called for defense-in-depth but cannot be triggered through the CLI.
		t.Skip("child-blocked-by-parent via create --blocks is architecturally impossible: " +
			"new task gets random ID that no existing child references as parent")
	})

	t.Run("it rejects --blocks that would create a cycle", func(t *testing.T) {
		// taskA blocked by taskB. Create taskC --blocks taskB.
		// => taskB.blocked_by += [taskC_id]
		// => chain: taskA -> taskB -> taskC (no cycle, fine)
		//
		// For cycle: taskA blocked by taskB. Create taskC --blocked-by taskA --blocks taskB.
		// => taskC.blocked_by = [taskA], taskB.blocked_by += [taskC]
		// => chain: taskC -> taskA -> taskB -> taskC => CYCLE
		taskA := tasktest.New("tick-aaa111", tasktest.Titled("Task A"), tasktest.BlockedBy("tick-bbb222"))
		taskB := tasktest.New("tick-bbb222", tasktest.Titled("Task B"))
		dir, tickDir := setupTickProjectWithTasks(t, []task.Task{taskA, taskB})

		_, stderr, exitCode := runTick(t, dir, "create", "Task C", "--blocked-by", "tick-aaa111", "--blocks", "tick-bbb222")
		if exitCode != 1 {
			t.Errorf(`tick create "Task C" --blocked-by tick-aaa111 --blocks tick-bbb222 exit code = %d, want 1`, exitCode)
		}
		id := refusedNewID(t, stderr, []task.Task{taskA, taskB})
		if want := "Error: cannot add dependency: it would make the cycle " + id + " → tick-aaa111 → tick-bbb222 → " + id + "\n"; stderr != want {
			t.Errorf(`tick create "Task C" --blocked-by tick-aaa111 --blocks tick-bbb222 stderr = %q, want %q`, stderr, want)
		}
		// Verify no new task was persisted
		persisted := readPersistedTasks(t, tickDir)
		if len(persisted) != 2 {
			t.Errorf("len(persisted) = %d, want 2 tasks (only pre-existing)", len(persisted))
		}
	})

	t.Run("it shows blocker title and status in output when created with --blocked-by", func(t *testing.T) {
		blocker := tasktest.New("tick-aaa111", tasktest.Titled("Blocker task"))
		dir, _ := setupTickProjectWithTasks(t, []task.Task{blocker})

		stdout, stderr, exitCode := runTick(t, dir, "--pretty", "create", "Blocked task", "--blocked-by", "tick-aaa111")
		if exitCode != 0 {
			t.Fatalf(`tick --pretty create "Blocked task" --blocked-by tick-aaa111 exit code = %d, want 0; stderr = %q`, exitCode, stderr)
		}

		// Output should show the blocker's title and status in the blocked_by section
		if !strings.Contains(stdout, "Blocked by:") {
			t.Errorf(`tick --pretty create "Blocked task" --blocked-by tick-aaa111 stdout = %q, want it to contain 'Blocked by:' section`, stdout)
		}
		if !strings.Contains(stdout, "Blocker task") {
			t.Errorf(`tick --pretty create "Blocked task" --blocked-by tick-aaa111 stdout = %q, want it to contain blocker title 'Blocker task'`, stdout)
		}
		if !strings.Contains(stdout, "tick-aaa111") {
			t.Errorf(`tick --pretty create "Blocked task" --blocked-by tick-aaa111 stdout = %q, want it to contain blocker ID 'tick-aaa111'`, stdout)
		}
		if !strings.Contains(stdout, "open") {
			t.Errorf(`tick --pretty create "Blocked task" --blocked-by tick-aaa111 stdout = %q, want it to contain blocker status 'open'`, stdout)
		}
	})

	t.Run("it shows parent title in output when created with --parent", func(t *testing.T) {
		parent := tasktest.New("tick-ppp111", tasktest.Titled("Parent task"))
		dir, _ := setupTickProjectWithTasks(t, []task.Task{parent})

		stdout, stderr, exitCode := runTick(t, dir, "--pretty", "create", "Child task", "--parent", "tick-ppp111")
		if exitCode != 0 {
			t.Fatalf(`tick --pretty create "Child task" --parent tick-ppp111 exit code = %d, want 0; stderr = %q`, exitCode, stderr)
		}

		// Output should show the parent ID and title
		if !strings.Contains(stdout, "Parent:") {
			t.Errorf(`tick --pretty create "Child task" --parent tick-ppp111 stdout = %q, want it to contain 'Parent:' field`, stdout)
		}
		if !strings.Contains(stdout, "tick-ppp111") {
			t.Errorf(`tick --pretty create "Child task" --parent tick-ppp111 stdout = %q, want it to contain parent ID 'tick-ppp111'`, stdout)
		}
		if !strings.Contains(stdout, "Parent task") {
			t.Errorf(`tick --pretty create "Child task" --parent tick-ppp111 stdout = %q, want it to contain parent title 'Parent task'`, stdout)
		}
	})

	t.Run("it shows relationship context when created with --blocks", func(t *testing.T) {
		target := tasktest.New("tick-aaa111", tasktest.Titled("Target task"))
		dir, tickDir := setupTickProjectWithTasks(t, []task.Task{target})

		stdout, stderr, exitCode := runTick(t, dir, "--pretty", "create", "Blocking task", "--blocks", "tick-aaa111")
		if exitCode != 0 {
			t.Fatalf(`tick --pretty create "Blocking task" --blocks tick-aaa111 exit code = %d, want 0; stderr = %q`, exitCode, stderr)
		}

		// The new task should appear in output (verify it was created)
		persisted := readPersistedTasks(t, tickDir)
		var newTask task.Task
		for _, tk := range persisted {
			if tk.ID != "tick-aaa111" {
				newTask = tk
			}
		}
		if !strings.Contains(stdout, string(newTask.ID)) {
			t.Errorf(`tick --pretty create "Blocking task" --blocks tick-aaa111 stdout = %q, want it to contain new task ID %q`, newTask.ID, stdout)
		}
		if !strings.Contains(stdout, "Blocking task") {
			t.Errorf(`tick --pretty create "Blocking task" --blocks tick-aaa111 stdout = %q, want it to contain task title 'Blocking task'`, stdout)
		}
	})

	t.Run("it outputs only task ID with --quiet flag after create with relationships", func(t *testing.T) {
		blocker := tasktest.New("tick-aaa111", tasktest.Titled("Blocker"))
		dir, tickDir := setupTickProjectWithTasks(t, []task.Task{blocker})

		stdout, stderr, exitCode := runTick(t, dir, "create", "--quiet", "Quiet blocked", "--blocked-by", "tick-aaa111")
		if exitCode != 0 {
			t.Fatalf(`tick create --quiet "Quiet blocked" --blocked-by tick-aaa111 exit code = %d, want 0; stderr = %q`, exitCode, stderr)
		}

		persisted := readPersistedTasks(t, tickDir)
		var newTask task.Task
		for _, tk := range persisted {
			if tk.ID != "tick-aaa111" {
				newTask = tk
			}
		}

		expected := string(newTask.ID) + "\n"
		if stdout != expected {
			t.Errorf("stdout = %q, want %q", stdout, expected)
		}
	})

	t.Run("it produces correct output without relationships (empty blocked_by/children)", func(t *testing.T) {
		dir, _ := setupTickProject(t)
		stdout, stderr, exitCode := runTick(t, dir, "--pretty", "create", "Simple task")
		if exitCode != 0 {
			t.Fatalf(`tick --pretty create "Simple task" exit code = %d, want 0; stderr = %q`, exitCode, stderr)
		}

		// Output should contain standard fields
		if !strings.Contains(stdout, "ID:") {
			t.Errorf(`tick --pretty create "Simple task" stdout = %q, want it to contain 'ID:' field`, stdout)
		}
		if !strings.Contains(stdout, "Simple task") {
			t.Errorf(`tick --pretty create "Simple task" stdout = %q, want it to contain title 'Simple task'`, stdout)
		}
		if !strings.Contains(stdout, "Status:") {
			t.Errorf(`tick --pretty create "Simple task" stdout = %q, want it to contain 'Status:' field`, stdout)
		}
		if !strings.Contains(stdout, "Priority:") {
			t.Errorf(`tick --pretty create "Simple task" stdout = %q, want it to contain 'Priority:' field`, stdout)
		}
		// Should NOT contain relationship sections when none exist
		if strings.Contains(stdout, "Blocked by:") {
			t.Errorf(`tick --pretty create "Simple task" stdout = %q, want it to not contain 'Blocked by:' section when no blockers`, stdout)
		}
		if strings.Contains(stdout, "Children:") {
			t.Errorf(`tick --pretty create "Simple task" stdout = %q, want it to not contain 'Children:' section when no children`, stdout)
		}
	})

	t.Run("it creates a task with --type bug", func(t *testing.T) {
		dir, tickDir := setupTickProject(t)
		_, stderr, exitCode := runTick(t, dir, "create", "Fix login", "--type", "bug")
		if exitCode != 0 {
			t.Fatalf(`tick create "Fix login" --type bug exit code = %d, want 0; stderr = %q`, exitCode, stderr)
		}
		tasks := readPersistedTasks(t, tickDir)
		if len(tasks) != 1 {
			t.Fatalf("len(tasks) = %d, want 1 task", len(tasks))
		}
		if tasks[0].Type != "bug" {
			t.Errorf("type = %q, want %q", tasks[0].Type, "bug")
		}
	})

	t.Run("it creates a task with --type normalized from uppercase", func(t *testing.T) {
		dir, tickDir := setupTickProject(t)
		_, stderr, exitCode := runTick(t, dir, "create", "Add feature", "--type", "FEATURE")
		if exitCode != 0 {
			t.Fatalf(`tick create "Add feature" --type FEATURE exit code = %d, want 0; stderr = %q`, exitCode, stderr)
		}
		tasks := readPersistedTasks(t, tickDir)
		if len(tasks) != 1 {
			t.Fatalf("len(tasks) = %d, want 1 task", len(tasks))
		}
		if tasks[0].Type != "feature" {
			t.Errorf("type = %q, want %q", tasks[0].Type, "feature")
		}
	})

	t.Run("it creates a task without --type (optional)", func(t *testing.T) {
		dir, tickDir := setupTickProject(t)
		_, stderr, exitCode := runTick(t, dir, "create", "No type task")
		if exitCode != 0 {
			t.Fatalf(`tick create "No type task" exit code = %d, want 0; stderr = %q`, exitCode, stderr)
		}
		tasks := readPersistedTasks(t, tickDir)
		if len(tasks) != 1 {
			t.Fatalf("len(tasks) = %d, want 1 task", len(tasks))
		}
		if tasks[0].Type != "" {
			t.Errorf("type = %q, want empty", tasks[0].Type)
		}
	})

	t.Run("it errors on create with empty --type value", func(t *testing.T) {
		dir, _ := setupTickProject(t)
		_, stderr, exitCode := runTick(t, dir, "create", "Bad type", "--type", "")
		if exitCode != 2 {
			t.Errorf(`tick create "Bad type" --type "" exit code = %d, want 2`, exitCode)
		}
		if want := "Error: --type cannot be empty\nOmit the flag to leave the type unset.\n"; stderr != want {
			t.Errorf(`tick create "Bad type" --type "" stderr = %q, want %q`, stderr, want)
		}
	})

	t.Run("it errors on create with invalid --type value", func(t *testing.T) {
		dir, _ := setupTickProject(t)
		_, stderr, exitCode := runTick(t, dir, "create", "Bad type", "--type", "epic")
		if exitCode != 2 {
			t.Errorf(`tick create "Bad type" --type epic exit code = %d, want 2`, exitCode)
		}
		if want := "Error: invalid type \"epic\": must be one of bug, feature, task, chore\n"; stderr != want {
			t.Errorf(`tick create "Bad type" --type epic stderr = %q, want %q`, stderr, want)
		}
	})

	t.Run("it errors on create with whitespace-only --type", func(t *testing.T) {
		dir, _ := setupTickProject(t)
		_, stderr, exitCode := runTick(t, dir, "create", "Bad type", "--type", "   ")
		if exitCode != 2 {
			t.Errorf(`tick create "Bad type" --type "   " exit code = %d, want 2`, exitCode)
		}
		if want := "Error: --type cannot be empty\nOmit the flag to leave the type unset.\n"; stderr != want {
			t.Errorf(`tick create "Bad type" --type "   " stderr = %q, want %q`, stderr, want)
		}
	})

	t.Run("it creates a task with --tags ui,backend", func(t *testing.T) {
		dir, tickDir := setupTickProject(t)
		_, stderr, exitCode := runTick(t, dir, "create", "Tagged task", "--tags", "ui,backend")
		if exitCode != 0 {
			t.Fatalf(`tick create "Tagged task" --tags ui,backend exit code = %d, want 0; stderr = %q`, exitCode, stderr)
		}
		tasks := readPersistedTasks(t, tickDir)
		if len(tasks) != 1 {
			t.Fatalf("len(tasks) = %d, want 1 task", len(tasks))
		}
		if len(tasks[0].Tags) != 2 {
			t.Fatalf("len(tasks[0].Tags) = %d, want 2 tags: %v", len(tasks[0].Tags), tasks[0].Tags)
		}
		if tasks[0].Tags[0] != "ui" {
			t.Errorf("tags[0] = %q, want %q", tasks[0].Tags[0], "ui")
		}
		if tasks[0].Tags[1] != "backend" {
			t.Errorf("tags[1] = %q, want %q", tasks[0].Tags[1], "backend")
		}
	})

	t.Run("it creates a task without --tags (optional)", func(t *testing.T) {
		dir, tickDir := setupTickProject(t)
		_, stderr, exitCode := runTick(t, dir, "create", "No tags task")
		if exitCode != 0 {
			t.Fatalf(`tick create "No tags task" exit code = %d, want 0; stderr = %q`, exitCode, stderr)
		}
		tasks := readPersistedTasks(t, tickDir)
		if len(tasks) != 1 {
			t.Fatalf("len(tasks) = %d, want 1 task", len(tasks))
		}
		if len(tasks[0].Tags) != 0 {
			t.Errorf("tags = %v, want empty", tasks[0].Tags)
		}
	})

	t.Run("it errors on create with empty --tags value", func(t *testing.T) {
		dir, _ := setupTickProject(t)
		_, stderr, exitCode := runTick(t, dir, "create", "Bad tags", "--tags", "")
		if exitCode != 2 {
			t.Errorf(`tick create "Bad tags" --tags "" exit code = %d, want 2`, exitCode)
		}
		if want := "Error: --tags cannot be empty\nOmit the flag to leave tags unset.\n"; stderr != want {
			t.Errorf(`tick create "Bad tags" --tags "" stderr = %q, want %q`, stderr, want)
		}
	})

	t.Run("it deduplicates tags on create", func(t *testing.T) {
		dir, tickDir := setupTickProject(t)
		_, stderr, exitCode := runTick(t, dir, "create", "Dedup task", "--tags", "ui,backend,ui")
		if exitCode != 0 {
			t.Fatalf(`tick create "Dedup task" --tags ui,backend,ui exit code = %d, want 0; stderr = %q`, exitCode, stderr)
		}
		tasks := readPersistedTasks(t, tickDir)
		if len(tasks[0].Tags) != 2 {
			t.Fatalf("len(tasks[0].Tags) = %d, want 2 tags after dedup: %v", len(tasks[0].Tags), tasks[0].Tags)
		}
	})

	t.Run("it normalizes tag input to lowercase on create", func(t *testing.T) {
		dir, tickDir := setupTickProject(t)
		_, stderr, exitCode := runTick(t, dir, "create", "Normalized tags", "--tags", "UI,BACKEND")
		if exitCode != 0 {
			t.Fatalf(`tick create "Normalized tags" --tags UI,BACKEND exit code = %d, want 0; stderr = %q`, exitCode, stderr)
		}
		tasks := readPersistedTasks(t, tickDir)
		if len(tasks[0].Tags) != 2 {
			t.Fatalf("len(tasks[0].Tags) = %d, want 2 tags", len(tasks[0].Tags))
		}
		if tasks[0].Tags[0] != "ui" {
			t.Errorf("tags[0] = %q, want %q", tasks[0].Tags[0], "ui")
		}
		if tasks[0].Tags[1] != "backend" {
			t.Errorf("tags[1] = %q, want %q", tasks[0].Tags[1], "backend")
		}
	})

	t.Run("it rejects invalid kebab-case tag on create", func(t *testing.T) {
		dir, _ := setupTickProject(t)
		_, stderr, exitCode := runTick(t, dir, "create", "Bad tag", "--tags", "my tag")
		if exitCode != 2 {
			t.Errorf(`tick create "Bad tag" --tags "my tag" exit code = %d, want 2`, exitCode)
		}
		if want := "Error: tag \"my tag\" must be kebab-case (lowercase alphanumeric segments separated by single hyphens)\n"; stderr != want {
			t.Errorf(`tick create "Bad tag" --tags "my tag" stderr = %q, want %q`, stderr, want)
		}
	})

	t.Run("it rejects more than 10 unique tags on create", func(t *testing.T) {
		dir, _ := setupTickProject(t)
		tags := "t1,t2,t3,t4,t5,t6,t7,t8,t9,t10,t11"
		_, stderr, exitCode := runTick(t, dir, "create", "Too many tags", "--tags", tags)
		if exitCode != 2 {
			t.Errorf(`tick create "Too many tags" --tags %s exit code = %d, want 2`, tags, exitCode)
		}
		if want := "Error: too many tags: 11 exceeds maximum of 10 per task\n"; stderr != want {
			t.Errorf(`tick create "Too many tags" --tags tags stderr = %q, want %q`, stderr, want)
		}
	})

	t.Run("it creates a task with --refs gh-123,JIRA-456", func(t *testing.T) {
		dir, tickDir := setupTickProject(t)
		_, stderr, exitCode := runTick(t, dir, "create", "Ref task", "--refs", "gh-123,JIRA-456")
		if exitCode != 0 {
			t.Fatalf(`tick create "Ref task" --refs gh-123,JIRA-456 exit code = %d, want 0; stderr = %q`, exitCode, stderr)
		}
		tasks := readPersistedTasks(t, tickDir)
		if len(tasks) != 1 {
			t.Fatalf("len(tasks) = %d, want 1 task", len(tasks))
		}
		if len(tasks[0].Refs) != 2 {
			t.Fatalf("len(tasks[0].Refs) = %d, want 2 refs: %v", len(tasks[0].Refs), tasks[0].Refs)
		}
		if tasks[0].Refs[0] != "gh-123" {
			t.Errorf("refs[0] = %q, want %q", tasks[0].Refs[0], "gh-123")
		}
		if tasks[0].Refs[1] != "JIRA-456" {
			t.Errorf("refs[1] = %q, want %q", tasks[0].Refs[1], "JIRA-456")
		}
	})

	t.Run("it creates a task without --refs (optional)", func(t *testing.T) {
		dir, tickDir := setupTickProject(t)
		_, stderr, exitCode := runTick(t, dir, "create", "No refs task")
		if exitCode != 0 {
			t.Fatalf(`tick create "No refs task" exit code = %d, want 0; stderr = %q`, exitCode, stderr)
		}
		tasks := readPersistedTasks(t, tickDir)
		if len(tasks) != 1 {
			t.Fatalf("len(tasks) = %d, want 1 task", len(tasks))
		}
		if len(tasks[0].Refs) != 0 {
			t.Errorf("refs = %v, want empty", tasks[0].Refs)
		}
	})

	t.Run("it errors on create with empty --refs value", func(t *testing.T) {
		dir, _ := setupTickProject(t)
		_, stderr, exitCode := runTick(t, dir, "create", "Bad refs", "--refs", "")
		if exitCode != 2 {
			t.Errorf(`tick create "Bad refs" --refs "" exit code = %d, want 2`, exitCode)
		}
		if want := "Error: --refs cannot be empty\nOmit the flag to leave refs unset.\n"; stderr != want {
			t.Errorf(`tick create "Bad refs" --refs "" stderr = %q, want %q`, stderr, want)
		}
	})

	t.Run("it deduplicates refs on create", func(t *testing.T) {
		dir, tickDir := setupTickProject(t)
		_, stderr, exitCode := runTick(t, dir, "create", "Dedup refs", "--refs", "gh-123,JIRA-456,gh-123")
		if exitCode != 0 {
			t.Fatalf(`tick create "Dedup refs" --refs gh-123,JIRA-456,gh-123 exit code = %d, want 0; stderr = %q`, exitCode, stderr)
		}
		tasks := readPersistedTasks(t, tickDir)
		if len(tasks[0].Refs) != 2 {
			t.Fatalf("len(tasks[0].Refs) = %d, want 2 refs after dedup: %v", len(tasks[0].Refs), tasks[0].Refs)
		}
	})

	t.Run("it rejects invalid ref (contains whitespace) on create", func(t *testing.T) {
		dir, _ := setupTickProject(t)
		_, stderr, exitCode := runTick(t, dir, "create", "Bad ref", "--refs", "gh 123")
		if exitCode != 2 {
			t.Errorf(`tick create "Bad ref" --refs "gh 123" exit code = %d, want 2`, exitCode)
		}
		if want := "Error: ref \"gh 123\" must not contain whitespace\n"; stderr != want {
			t.Errorf(`tick create "Bad ref" --refs "gh 123" stderr = %q, want %q`, stderr, want)
		}
	})

	t.Run("it reopens done parent when adding child", func(t *testing.T) {
		parentTask := tasktest.New("tick-ppp111", tasktest.Titled("Done parent"), tasktest.Done())
		dir, tickDir := setupTickProjectWithTasks(t, []task.Task{parentTask})

		stdout, stderr, exitCode := runTick(t, dir, "--pretty", "create", "Child task", "--parent", "tick-ppp111")
		if exitCode != 0 {
			t.Fatalf(`tick --pretty create "Child task" --parent tick-ppp111 exit code = %d, want 0; stderr = %q`, exitCode, stderr)
		}

		persisted := readPersistedTasks(t, tickDir)
		// Should have 2 tasks: the parent + new child
		if len(persisted) != 2 {
			t.Fatalf("len(persisted) = %d, want 2 tasks", len(persisted))
		}

		// Parent should now be open (reopened)
		parent := findTask(t, persisted, "tick-ppp111")
		if parent.Status != task.StatusOpen {
			t.Errorf("parent status = %q, want %q", parent.Status, task.StatusOpen)
		}
		if parent.Closed != nil {
			t.Errorf("parent.Closed = %q, want parent Closed to be nil after reopen", parent.Closed)
		}

		// New child should be open
		newTask := persisted[len(persisted)-1]
		if newTask.Status != task.StatusOpen {
			t.Errorf("new task status = %q, want %q", newTask.Status, task.StatusOpen)
		}
		if newTask.Parent != "tick-ppp111" {
			t.Errorf("new task parent = %q, want %q", newTask.Parent, "tick-ppp111")
		}

		// Output should contain the new task ID
		if !strings.Contains(stdout, string(newTask.ID)) {
			t.Errorf(`tick --pretty create "Child task" --parent tick-ppp111 stdout = %q, want it to contain new task ID %q`, newTask.ID, stdout)
		}
	})

	t.Run("it cascades reopen to done grandparent", func(t *testing.T) {
		grandparent := tasktest.New("tick-ggg111", tasktest.Titled("Done grandparent"), tasktest.Done())
		parent := tasktest.New("tick-ppp111", tasktest.Titled("Done parent"), tasktest.Done(), tasktest.ChildOf("tick-ggg111"))
		dir, tickDir := setupTickProjectWithTasks(t, []task.Task{grandparent, parent})

		_, stderr, exitCode := runTick(t, dir, "create", "Child task", "--parent", "tick-ppp111")
		if exitCode != 0 {
			t.Fatalf(`tick create "Child task" --parent tick-ppp111 exit code = %d, want 0; stderr = %q`, exitCode, stderr)
		}

		persisted := readPersistedTasks(t, tickDir)
		if len(persisted) != 3 {
			t.Fatalf("len(persisted) = %d, want 3 tasks", len(persisted))
		}

		// Both parent and grandparent should be reopened
		for _, tk := range persisted {
			switch tk.ID {
			case "tick-ppp111":
				if tk.Status != task.StatusOpen {
					t.Errorf("parent status = %q, want %q", tk.Status, task.StatusOpen)
				}
			case "tick-ggg111":
				if tk.Status != task.StatusOpen {
					t.Errorf("grandparent status = %q, want %q", tk.Status, task.StatusOpen)
				}
			}
		}
	})

	t.Run("it does not cascade when parent is open", func(t *testing.T) {
		parentTask := tasktest.New("tick-ppp111", tasktest.Titled("Open parent"))
		dir, tickDir := setupTickProjectWithTasks(t, []task.Task{parentTask})

		stdout, stderr, exitCode := runTick(t, dir, "--pretty", "create", "Child task", "--parent", "tick-ppp111")
		if exitCode != 0 {
			t.Fatalf(`tick --pretty create "Child task" --parent tick-ppp111 exit code = %d, want 0; stderr = %q`, exitCode, stderr)
		}

		persisted := readPersistedTasks(t, tickDir)
		tk := findTask(t, persisted, "tick-ppp111")
		if tk.Status != task.StatusOpen {
			t.Errorf("parent status = %q, want %q", tk.Status, task.StatusOpen)
		}

		// Should not contain cascade output (no "Cascaded:" or "(auto)")
		if strings.Contains(stdout, "Cascaded:") {
			t.Errorf(`tick --pretty create "Child task" --parent tick-ppp111 stdout = %q, want it to not contain cascade output for open parent`, stdout)
		}
	})

	t.Run("it does not cascade when parent is in_progress", func(t *testing.T) {
		parentTask := tasktest.New("tick-ppp111", tasktest.Titled("In progress parent"), tasktest.InProgress())
		dir, tickDir := setupTickProjectWithTasks(t, []task.Task{parentTask})

		stdout, stderr, exitCode := runTick(t, dir, "--pretty", "create", "Child task", "--parent", "tick-ppp111")
		if exitCode != 0 {
			t.Fatalf(`tick --pretty create "Child task" --parent tick-ppp111 exit code = %d, want 0; stderr = %q`, exitCode, stderr)
		}

		persisted := readPersistedTasks(t, tickDir)
		tk := findTask(t, persisted, "tick-ppp111")
		if tk.Status != task.StatusInProgress {
			t.Errorf("parent status = %q, want %q", tk.Status, task.StatusInProgress)
		}

		// Should not contain cascade output
		if strings.Contains(stdout, "Cascaded:") {
			t.Errorf(`tick --pretty create "Child task" --parent tick-ppp111 stdout = %q, want it to not contain cascade output for in_progress parent`, stdout)
		}
	})

	t.Run("it persists new task and reopened parent atomically", func(t *testing.T) {
		parentTask := tasktest.New("tick-ppp111", tasktest.Titled("Done parent"), tasktest.Done())
		dir, tickDir := setupTickProjectWithTasks(t, []task.Task{parentTask})

		_, stderr, exitCode := runTick(t, dir, "create", "Child task", "--parent", "tick-ppp111")
		if exitCode != 0 {
			t.Fatalf(`tick create "Child task" --parent tick-ppp111 exit code = %d, want 0; stderr = %q`, exitCode, stderr)
		}

		// Read persisted tasks — both changes should be there (atomic)
		persisted := readPersistedTasks(t, tickDir)
		if len(persisted) != 2 {
			t.Fatalf("len(persisted) = %d, want 2 tasks", len(persisted))
		}

		var parent task.Task
		var child task.Task
		for _, tk := range persisted {
			if tk.ID == "tick-ppp111" {
				parent = tk
			} else {
				child = tk
			}
		}

		if parent.Status != task.StatusOpen {
			t.Errorf("parent status = %q, want %q", parent.Status, task.StatusOpen)
		}
		if child.Status != task.StatusOpen {
			t.Errorf("child status = %q, want %q", child.Status, task.StatusOpen)
		}
		if child.Parent != "tick-ppp111" {
			t.Errorf("child parent = %q, want %q", child.Parent, "tick-ppp111")
		}
	})

	t.Run("it displays cascade output after created task detail", func(t *testing.T) {
		parentTask := tasktest.New("tick-ppp111", tasktest.Titled("Done parent"), tasktest.Done())
		dir, _ := setupTickProjectWithTasks(t, []task.Task{parentTask})

		stdout, stderr, exitCode := runTick(t, dir, "--pretty", "create", "Child task", "--parent", "tick-ppp111")
		if exitCode != 0 {
			t.Fatalf(`tick --pretty create "Child task" --parent tick-ppp111 exit code = %d, want 0; stderr = %q`, exitCode, stderr)
		}

		// Output should contain task detail first (ID: line), then cascade info
		idIdx := strings.Index(stdout, "ID:")
		cascadeIdx := strings.Index(stdout, "done \u2192 open")
		if idIdx == -1 {
			t.Fatalf(`tick --pretty create "Child task" --parent tick-ppp111 stdout = %q, want it to contain 'ID:' for task detail`, stdout)
		}
		if cascadeIdx == -1 {
			t.Fatalf("tick --pretty create \"Child task\" --parent tick-ppp111 stdout = %q, want it to contain cascade transition 'done \u2192 open'", stdout)
		}
		if idIdx >= cascadeIdx {
			t.Errorf("task detail (at %d) should appear before cascade output (at %d) in stdout:\n%s", idIdx, cascadeIdx, stdout)
		}
	})

	t.Run("it allows valid dependencies through create --blocked-by and --blocks", func(t *testing.T) {
		taskA := tasktest.New("tick-aaa111", tasktest.Titled("Task A"))
		taskB := tasktest.New("tick-bbb222", tasktest.Titled("Task B"))
		dir, tickDir := setupTickProjectWithTasks(t, []task.Task{taskA, taskB})

		_, stderr, exitCode := runTick(t, dir, "create", "Task C", "--blocked-by", "tick-aaa111", "--blocks", "tick-bbb222")
		if exitCode != 0 {
			t.Fatalf(`tick create "Task C" --blocked-by tick-aaa111 --blocks tick-bbb222 exit code = %d, want 0; stderr = %q`, exitCode, stderr)
		}

		persisted := readPersistedTasks(t, tickDir)
		if len(persisted) != 3 {
			t.Fatalf("len(persisted) = %d, want 3 tasks", len(persisted))
		}

		// Find the new task (the one that is neither taskA nor taskB)
		var newTask task.Task
		for _, tk := range persisted {
			if tk.ID != "tick-aaa111" && tk.ID != "tick-bbb222" {
				newTask = tk
				break
			}
		}

		// New task should be blocked by taskA
		if len(newTask.BlockedBy) != 1 || newTask.BlockedBy[0] != "tick-aaa111" {
			t.Errorf("new task blocked_by = %v, want [tick-aaa111]", newTask.BlockedBy)
		}

		// taskB should be blocked by the new task
		targetB := findTask(t, persisted, "tick-bbb222")
		if len(targetB.BlockedBy) != 1 || targetB.BlockedBy[0] != newTask.ID {
			t.Errorf("taskB blocked_by = %v, want [%s]", targetB.BlockedBy, newTask.ID)
		}
	})

	t.Run("it records auto=true on parent reopen when creating child under done parent", func(t *testing.T) {
		parentTask := tasktest.New("tick-ppp111", tasktest.Titled("Done parent"), tasktest.Done())
		dir, tickDir := setupTickProjectWithTasks(t, []task.Task{parentTask})

		_, stderr, exitCode := runTick(t, dir, "create", "New child", "--parent", "tick-ppp111")
		if exitCode != 0 {
			t.Fatalf(`tick create "New child" --parent tick-ppp111 exit code = %d, want 0; stderr = %q`, exitCode, stderr)
		}

		persisted := readPersistedTasks(t, tickDir)
		parent := findTask(t, persisted, "tick-ppp111")
		if parent.Status != task.StatusOpen {
			t.Errorf("parent status = %q, want %q", parent.Status, task.StatusOpen)
		}
		if len(parent.Transitions) != 1 {
			t.Fatalf("parent transitions count = %d, want 1", len(parent.Transitions))
		}
		if parent.Transitions[0].From != task.StatusDone {
			t.Errorf("transition from = %q, want %q", parent.Transitions[0].From, task.StatusDone)
		}
		if parent.Transitions[0].To != task.StatusOpen {
			t.Errorf("transition to = %q, want %q", parent.Transitions[0].To, task.StatusOpen)
		}
		if parent.Transitions[0].Auto != true {
			t.Errorf("transition auto = %v, want true", parent.Transitions[0].Auto)
		}
	})
}

func TestCreateChangedSection(t *testing.T) {
	doneParent := func() []task.Task {
		return []task.Task{
			tasktest.New("tick-ppp111", tasktest.Titled("Done parent"), tasktest.Done()),
		}
	}

	t.Run("it emits one document for create under a done parent", func(t *testing.T) {
		dir, _ := setupTickProjectWithTasks(t, doneParent())

		stdout, stderr, exitCode := runTick(t, dir, "create", "Child task", "--parent", "tick-ppp111", "--description", "Some description", "--toon")
		if exitCode != 0 {
			t.Fatalf(`tick create "Child task" --parent tick-ppp111 --description "Some description" --toon exit code = %d, want 0; stderr = %q`, exitCode, stderr)
		}

		keys := toonSectionKeys(t, stdout)
		wantKeys := []string{"id", "blocked_by", "children", "notes", "changed", "description"}
		if !slices.Equal(keys, wantKeys) {
			t.Fatalf("section keys = %#v, want %#v\n%s", keys, wantKeys, stdout)
		}
		doc := decodeToonDoc(t, stdout)
		assertToonFields(t, doc, map[string]any{"title": "Child task", "status": "open"})
		rows := toonRows(t, doc, "changed")
		if len(rows) != 1 {
			t.Fatalf("changed has %d rows, want 1: %#v", len(rows), rows)
		}
		assertToonFields(t, rows[0], map[string]any{
			"id": "tick-ppp111", "title": "Done parent", "from": "done", "to": "open", "auto": true,
		})
	})

	t.Run("it emits changed[0] for create with no parent", func(t *testing.T) {
		dir, _ := setupTickProject(t)

		stdout, stderr, exitCode := runTick(t, dir, "create", "Lone task", "--toon")
		if exitCode != 0 {
			t.Fatalf(`tick create "Lone task" --toon exit code = %d, want 0; stderr = %q`, exitCode, stderr)
		}

		assertCountZeroSection(t, stdout, "changed[0]{id,title,from,to,auto}:")
	})

	t.Run("it cascades a reopen to a done grandparent in one table", func(t *testing.T) {
		tasks := []task.Task{
			tasktest.New("tick-ggg111", tasktest.Titled("Done grandparent"), tasktest.Done()),
			tasktest.New(
				"tick-ppp111",
				tasktest.Titled("Done parent"),
				tasktest.Done(),
				tasktest.ChildOf("tick-ggg111"),
			),
		}
		dir, _ := setupTickProjectWithTasks(t, tasks)

		stdout, stderr, exitCode := runTick(t, dir, "create", "Child task", "--parent", "tick-ppp111", "--description", "Some description", "--toon")
		if exitCode != 0 {
			t.Fatalf(`tick create "Child task" --parent tick-ppp111 --description "Some description" --toon exit code = %d, want 0; stderr = %q`, exitCode, stderr)
		}

		if keys := toonSectionKeys(t, stdout); !slices.Equal(keys, []string{"id", "blocked_by", "children", "notes", "changed", "description"}) {
			t.Fatalf("section keys = %#v, want one document ending in description\n%s", keys, stdout)
		}
		rows := toonRows(t, decodeToonDoc(t, stdout), "changed")
		if len(rows) != 2 {
			t.Fatalf("changed has %d rows, want 2: %#v", len(rows), rows)
		}
		assertToonFields(t, rows[0], map[string]any{
			"id": "tick-ppp111", "from": "done", "to": "open", "auto": true,
		})
		assertToonFields(t, rows[1], map[string]any{
			"id": "tick-ggg111", "from": "done", "to": "open", "auto": true,
		})
	})

	t.Run("it emits one JSON object", func(t *testing.T) {
		dir, _ := setupTickProjectWithTasks(t, doneParent())

		stdout, stderr, exitCode := runTick(t, dir, "create", "Child task", "--parent", "tick-ppp111", "--json")
		if exitCode != 0 {
			t.Fatalf(`tick create "Child task" --parent tick-ppp111 --json exit code = %d, want 0; stderr = %q`, exitCode, stderr)
		}

		var parsed map[string]any
		if err := json.Unmarshal([]byte(stdout), &parsed); err != nil {
			t.Fatalf("stdout is not one JSON object: %v\n%s", err, stdout)
		}
		changed, ok := parsed["changed"].([]any)
		if !ok {
			t.Fatalf("changed = %#v, want a list", parsed["changed"])
		}
		if len(changed) != 1 {
			t.Fatalf("changed has %d entries, want 1", len(changed))
		}
		row, ok := changed[0].(map[string]any)
		if !ok {
			t.Fatalf("changed[0] = %#v, want an object", changed[0])
		}
		want := map[string]any{"id": "tick-ppp111", "title": "Done parent", "from": "done", "to": "open", "auto": true}
		for key, wantValue := range want {
			if row[key] != wantValue {
				t.Errorf("changed[0][%q] = %#v, want %#v", key, row[key], wantValue)
			}
		}
	})

	t.Run("it prints only the task ID under --quiet", func(t *testing.T) {
		dir, _ := setupTickProjectWithTasks(t, doneParent())

		stdout, stderr, exitCode := runTick(t, dir, "create", "Child task", "--parent", "tick-ppp111", "--quiet")
		if exitCode != 0 {
			t.Fatalf(`tick create "Child task" --parent tick-ppp111 --quiet exit code = %d, want 0; stderr = %q`, exitCode, stderr)
		}

		id := strings.TrimSuffix(stdout, "\n")
		if stdout != id+"\n" || !strings.HasPrefix(id, "tick-") || strings.Contains(id, "\n") {
			t.Errorf("stdout = %q, want a single task ID line", stdout)
		}
	})

	t.Run("it leaves pretty create output unchanged", func(t *testing.T) {
		dir, _ := setupTickProjectWithTasks(t, doneParent())

		stdout, stderr, exitCode := runTick(t, dir, "--pretty", "create", "Child task", "--parent", "tick-ppp111")
		if exitCode != 0 {
			t.Fatalf(`tick --pretty create "Child task" --parent tick-ppp111 exit code = %d, want 0; stderr = %q`, exitCode, stderr)
		}

		want := "\ntick-ppp111: done \u2192 open\n"
		if !strings.HasSuffix(stdout, want) {
			t.Errorf("stdout does not end with %q:\n%s", want, stdout)
		}
	})
}

func TestCreateDescriptionCap(t *testing.T) {
	showDescription := func(t *testing.T, dir, id string) string {
		t.Helper()
		doc := decodeToonDoc(t, runTickOK(t, dir, "show", id))
		desc, ok := doc["description"].(string)
		if !ok {
			t.Fatalf("show document has no string description: %#v", doc["description"])
		}
		return desc
	}

	tests := []struct {
		name        string
		description string
		want        string
	}{
		{
			name:        "it accepts a description of exactly 50000 characters",
			description: strings.Repeat("a", 50000),
			want:        strings.Repeat("a", 50000),
		},
		{
			name:        "it accepts a description of exactly 50000 multibyte characters",
			description: strings.Repeat("\U0001F600", 50000),
			want:        strings.Repeat("\U0001F600", 50000),
		},
		{
			name:        "it accepts 50000 characters wrapped in whitespace and stores them trimmed",
			description: " \t\n" + strings.Repeat("b", 50000) + "\n\t ",
			want:        strings.Repeat("b", 50000),
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			dir, tickDir := setupTickProject(t)
			_, stderr, exitCode := runTick(t, dir, "create", "T", "--description", tc.description)
			if exitCode != 0 {
				t.Fatalf("tick create T --description %s exit code = %d, want 0; stderr = %q", tc.description, exitCode, stderr)
			}
			tasks := readPersistedTasks(t, tickDir)
			if len(tasks) != 1 {
				t.Fatalf("len(tasks) = %d, want 1 task", len(tasks))
			}
			if tasks[0].Description != tc.want {
				t.Errorf("stored description differs: %d characters, want %d", len([]rune(tasks[0].Description)), len([]rune(tc.want)))
			}
			if got := showDescription(t, dir, string(tasks[0].ID)); got != tc.want {
				t.Errorf("show description differs: %d characters, want %d", len([]rune(got)), len([]rune(tc.want)))
			}
		})
	}

	t.Run("it refuses 50001 characters and leaves a current store byte-for-byte unchanged", func(t *testing.T) {
		dir, tickDir := setupTickProject(t)
		if _, stderr, exitCode := runTick(t, dir, "create", "Existing"); exitCode != 0 {
			t.Fatalf("seed create exit code = %d, want 0; stderr = %q", exitCode, stderr)
		}
		jsonlPath := filepath.Join(tickDir, "tasks.jsonl")
		cachePath := filepath.Join(tickDir, "cache.db")
		jsonlBefore := readFileBytes(t, jsonlPath)
		cacheBefore := readFileBytes(t, cachePath)

		stdout, stderr, exitCode := runTick(t, dir, "--pretty", "create", "T", "--description", strings.Repeat("a", 50001))
		if exitCode != 2 {
			t.Fatalf("tick --pretty create T --description %s exit code = %d, want 2", strings.Repeat("a", 50001), exitCode)
		}
		want := "Error: description is 50001 characters, over the 50000-character limit; nothing was saved\n"
		if stderr != want {
			t.Errorf("tick --pretty create T --description <50001 characters> stderr = %q, want %q", stderr, want)
		}
		if stdout != "" {
			t.Errorf("stdout = %q, want empty", stdout)
		}
		if !bytes.Equal(readFileBytes(t, jsonlPath), jsonlBefore) {
			t.Error("tasks.jsonl changed after a refused create")
		}
		if !bytes.Equal(readFileBytes(t, cachePath), cacheBefore) {
			t.Error("cache.db changed after a refused create")
		}
	})

	t.Run("it reports the trimmed character count of a padded multibyte over-cap description", func(t *testing.T) {
		dir, tickDir := setupTickProject(t)
		description := "  \n\t" + strings.Repeat("世", 50001) + "\t\n  "
		_, stderr, exitCode := runTick(t, dir, "create", "T", "--description", description)
		if exitCode != 2 {
			t.Fatalf("tick create T --description %s exit code = %d, want 2", description, exitCode)
		}
		want := "Error: description is 50001 characters, over the 50000-character limit; nothing was saved\n"
		if stderr != want {
			t.Errorf("tick create T --description <50001 characters, padded> stderr = %q, want %q", stderr, want)
		}
		if tasks := readPersistedTasks(t, tickDir); len(tasks) != 0 {
			t.Errorf("len(tasks) = %d, want no persisted tasks", len(tasks))
		}
	})

	t.Run("it refuses a title over the limit, saying its length and that nothing was saved", func(t *testing.T) {
		dir, _ := setupTickProject(t)
		_, stderr, exitCode := runTick(t, dir, "create", strings.Repeat("a", 501))
		if exitCode != 2 {
			t.Fatalf("tick create %s exit code = %d, want 2", strings.Repeat("a", 501), exitCode)
		}
		want := "Error: title is 501 characters, over the 500-character limit; nothing was saved\n"
		if stderr != want {
			t.Errorf("tick create <501 characters> stderr = %q, want %q", stderr, want)
		}
	})

	t.Run("it refuses a note over the limit, saying its length and that nothing was saved", func(t *testing.T) {
		dir, _ := setupTickProjectWithTasks(t, []task.Task{
			tasktest.New("tick-aaa111", tasktest.Titled("Task")),
		})
		_, stderr, exitCode := runTick(t, dir, "note", "add", "tick-aaa111", strings.Repeat("a", 2001))
		if exitCode != 2 {
			t.Fatalf("tick note add tick-aaa111 %s exit code = %d, want 2", strings.Repeat("a", 2001), exitCode)
		}
		want := "Error: note text is 2001 characters, over the 2000-character limit; nothing was saved\n"
		if stderr != want {
			t.Errorf("tick note add tick-aaa111 <2001 characters> stderr = %q, want %q", stderr, want)
		}
	})
}

// readFileBytes is the contents of the file at path.
func readFileBytes(t *testing.T, path string) []byte {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("failed to read %s: %v", path, err)
	}
	return data
}

// refusedNewID returns the ID a refused create gave its new task: the ID is
// random, so a test reads it from the message and pins the rest whole. The
// first task ID the message names must be none of the stored tasks', so a
// message naming a stored task in the new task's place fails here.
func refusedNewID(t *testing.T, stderr string, stored []task.Task) string {
	t.Helper()
	id := regexp.MustCompile(`tick-[0-9a-f]{6}`).FindString(stderr)
	if id == "" {
		t.Fatalf("stderr = %q, want it to name the new task", stderr)
	}
	if _, found := task.Find(stored, task.ID(id)); found {
		t.Fatalf("stderr = %q names stored task %s where the new task belongs", stderr, id)
	}
	return id
}
