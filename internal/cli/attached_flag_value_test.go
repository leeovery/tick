package cli

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/leeovery/tick/internal/task"
	"github.com/leeovery/tick/internal/task/tasktest"
)

func TestAttachedFlagValue(t *testing.T) {
	existingTask := tasktest.New("tick-aaa111", tasktest.Titled("Task A"))

	t.Run("it stores a title of exactly two dashes given in the attached form", func(t *testing.T) {
		dir, tickDir := setupTickProjectWithTasks(t, []task.Task{existingTask})

		_, stderr, exitCode := runTick(t, dir, "update", string(existingTask.ID), "--title=--")
		if exitCode != 0 {
			t.Fatalf("tick update %s --title=-- exit code = %d, want 0; stderr = %q", string(existingTask.ID), exitCode, stderr)
		}

		if got := readPersistedTasks(t, tickDir)[0].Title; got != "--" {
			t.Errorf("stored title = %q, want %q", got, "--")
		}
	})

	t.Run("it stores a description of exactly two dashes on create", func(t *testing.T) {
		dir, tickDir := setupTickProject(t)

		_, stderr, exitCode := runTick(t, dir, "create", "--description=--", "--", "title")
		if exitCode != 0 {
			t.Fatalf("tick create --description=-- -- title exit code = %d, want 0; stderr = %q", exitCode, stderr)
		}

		stored := readPersistedTasks(t, tickDir)[0]
		if stored.Description != "--" {
			t.Errorf("stored description = %q, want %q", stored.Description, "--")
		}
		if stored.Title != "title" {
			t.Errorf("stored title = %q, want %q", stored.Title, "title")
		}
	})

	t.Run("it stores a value that spells a global flag", func(t *testing.T) {
		dir, tickDir := setupTickProject(t)

		stdout, stderr, exitCode := runTick(t, dir, "--pretty", "create", "--description=--json", "--", "title")
		if exitCode != 0 {
			t.Fatalf("tick --pretty create --description=--json -- title exit code = %d, want 0; stderr = %q", exitCode, stderr)
		}

		created := readPersistedTasks(t, tickDir)[0]
		if created.Description != "--json" {
			t.Errorf("stored description = %q, want %q", created.Description, "--json")
		}
		assertNotJSON(t, "create", stdout)

		stdout, stderr, exitCode = runTick(t, dir, "--pretty", "update", string(created.ID), "--title=--json", "--description=--json")
		if exitCode != 0 {
			t.Fatalf("update exit code = %d, want 0; stderr = %q", exitCode, stderr)
		}

		updated := readPersistedTasks(t, tickDir)[0]
		if updated.Title != "--json" {
			t.Errorf("stored title = %q, want %q", updated.Title, "--json")
		}
		if updated.Description != "--json" {
			t.Errorf("stored description = %q, want %q", updated.Description, "--json")
		}
		assertNotJSON(t, "update", stdout)
	})

	t.Run("it still reports a missing value for a trailing separated flag", func(t *testing.T) {
		dir, _ := setupTickProjectWithTasks(t, []task.Task{existingTask})

		_, stderr, exitCode := runTick(t, dir, "update", string(existingTask.ID), "--title")
		if exitCode != 2 {
			t.Fatalf("tick update %s --title exit code = %d, want 2; stderr = %q", string(existingTask.ID), exitCode, stderr)
		}
		if want := "Error: --title requires a value\nRun tick help update for usage.\n"; stderr != want {
			t.Errorf("tick update %s --title stderr = %q, want %q", string(existingTask.ID), stderr, want)
		}
	})

	t.Run("it keeps a positional containing an equals sign whole", func(t *testing.T) {
		dir, tickDir := setupTickProject(t)

		_, stderr, exitCode := runTick(t, dir, "create", "--", "a=b")
		if exitCode != 0 {
			t.Fatalf("tick create -- a=b exit code = %d, want 0; stderr = %q", exitCode, stderr)
		}
		if got := readPersistedTasks(t, tickDir)[0].Title; got != "a=b" {
			t.Errorf("stored title = %q, want %q", got, "a=b")
		}

		_, stderr, exitCode = runTick(t, dir, "show", "a=b")
		if exitCode != 1 {
			t.Fatalf("show exit code = %d, want 1; stderr = %q", exitCode, stderr)
		}
		if stderr != "Error: task \"a=b\" not found\n" {
			t.Errorf("stderr = %q, want %q", stderr, "Error: task \"a=b\" not found\n")
		}
	})

	t.Run("it rejects an unknown flag given in the attached form", func(t *testing.T) {
		dir, _ := setupTickProject(t)

		_, stderr, exitCode := runTick(t, dir, "list", "--stauts=open")
		if exitCode != 2 {
			t.Fatalf("tick list --stauts=open exit code = %d, want 2; stderr = %q", exitCode, stderr)
		}
		want := "Error: unknown flag \"--stauts=open\" for \"list\"\nRun tick help list for usage.\n"
		if stderr != want {
			t.Errorf("tick list --stauts=open stderr = %q, want %q", stderr, want)
		}
	})

	t.Run("it still rejects an unknown flag following an attached one", func(t *testing.T) {
		dir, _ := setupTickProject(t)

		_, stderr, exitCode := runTick(t, dir, "list", "--status=open", "--stauts=x")
		if exitCode != 2 {
			t.Fatalf("tick list --status=open --stauts=x exit code = %d, want 2; stderr = %q", exitCode, stderr)
		}
		want := "Error: unknown flag \"--stauts=x\" for \"list\"\nRun tick help list for usage.\n"
		if stderr != want {
			t.Errorf("tick list --status=open --stauts=x stderr = %q, want %q", stderr, want)
		}
	})

	t.Run("it rejects the attached form on a flag that takes no value", func(t *testing.T) {
		dir, _ := setupTickProjectWithTasks(t, []task.Task{existingTask})

		_, stderr, exitCode := runTick(t, dir, "update", string(existingTask.ID), "--clear-tags=x")
		if exitCode != 2 {
			t.Fatalf("tick update %s --clear-tags=x exit code = %d, want 2; stderr = %q", string(existingTask.ID), exitCode, stderr)
		}
		want := "Error: unknown flag \"--clear-tags=x\" for \"update\"\nRun tick help update for usage.\n"
		if stderr != want {
			t.Errorf("tick update %s --clear-tags=x stderr = %q, want %q", existingTask.ID, stderr, want)
		}
	})

	t.Run("it rejects an attached value on a global flag", func(t *testing.T) {
		dir, _ := setupTickProject(t)

		_, stderr, exitCode := runTick(t, dir, "list", "--json=x")
		if exitCode != 2 {
			t.Fatalf("tick list --json=x exit code = %d, want 2; stderr = %q", exitCode, stderr)
		}
		want := "Error: unknown flag \"--json=x\" for \"list\"\nRun tick help list for usage.\n"
		if stderr != want {
			t.Errorf("tick list --json=x stderr = %q, want %q", stderr, want)
		}
	})

	t.Run("it accepts the attached form on create and update", func(t *testing.T) {
		dir, tickDir := setupTickProject(t)

		stdout, stderr, exitCode := runTick(t, dir, "create", "--quiet", "--priority=0", "title")
		if exitCode != 0 {
			t.Fatalf("create exit code = %d, want 0; stderr = %q", exitCode, stderr)
		}
		id := strings.TrimSuffix(stdout, "\n")
		if got := readPersistedTasks(t, tickDir)[0].Priority; got != 0 {
			t.Errorf("stored priority = %d, want 0", got)
		}

		_, stderr, exitCode = runTick(t, dir, "update", id, "--tags=a,b")
		if exitCode != 0 {
			t.Fatalf("update exit code = %d, want 0; stderr = %q", exitCode, stderr)
		}
		if got := readPersistedTasks(t, tickDir)[0].Tags; len(got) != 2 || got[0] != "a" || got[1] != "b" {
			t.Errorf("stored tags = %#v, want [a b]", got)
		}
	})

	t.Run("it accepts the attached form on list and show", func(t *testing.T) {
		dir, _ := setupTickProjectWithTasks(t, []task.Task{existingTask})

		stdout, stderr, exitCode := runTick(t, dir, "--pretty", "list", "--status=open")
		if exitCode != 0 {
			t.Fatalf("list exit code = %d, want 0; stderr = %q", exitCode, stderr)
		}
		if !strings.Contains(stdout, string(existingTask.ID)) {
			t.Errorf("list stdout = %q, want it to contain %q", stdout, existingTask.ID)
		}

		stdout, stderr, exitCode = runTick(t, dir, "--pretty", "show", string(existingTask.ID), "--field=title")
		if exitCode != 0 {
			t.Fatalf("show exit code = %d, want 0; stderr = %q", exitCode, stderr)
		}
		if stdout != existingTask.Title+"\n" {
			t.Errorf("show stdout = %q, want %q", stdout, existingTask.Title+"\n")
		}
	})
}

// assertNotJSON asserts that the named command's output is not a JSON document.
func assertNotJSON(t *testing.T, command, stdout string) {
	t.Helper()
	var doc map[string]any
	if err := json.Unmarshal([]byte(stdout), &doc); err == nil {
		t.Errorf("%s output parsed as JSON: %q", command, stdout)
	}
}

func TestCutFlagValue(t *testing.T) {
	tests := []struct {
		name, arg           string
		wantName, wantValue string
		wantAttached        bool
	}{
		{"it cuts a long flag at its =", "--priority=1", "--priority", "1", true},
		{"it cuts a long flag at its first =", "--title=a=b", "--title", "a=b", true},
		{"it cuts an empty attached value as attached", "--description=", "--description", "", true},
		{"it cuts a short flag at its =", "-f=yes", "-f", "yes", true},
		{"it leaves a flag with no = uncut", "--force", "--force", "", false},
		{"it leaves an argument not starting with a dash whole", "a=b", "a=b", "", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			name, value, attached := cutFlagValue(tt.arg)

			if name != tt.wantName || value != tt.wantValue || attached != tt.wantAttached {
				t.Errorf("cutFlagValue(%q) = %q, %q, %t; want %q, %q, %t", tt.arg, name, value, attached, tt.wantName, tt.wantValue, tt.wantAttached)
			}
		})
	}
}

func TestAttachedFlagValueTakesAnEmptyValueAsGiven(t *testing.T) {
	dir, tickDir := setupTickProject(t)

	_, stderr, exitCode := runTick(t, dir, "create", "Title", "--description=")

	if exitCode != 0 {
		t.Fatalf("tick create Title --description= exit code = %d, want 0; stderr = %q", exitCode, stderr)
	}
	if got := readPersistedTasks(t, tickDir)[0].Description; got != "" {
		t.Errorf("tick create Title --description= stored description %q, want none", got)
	}
}
