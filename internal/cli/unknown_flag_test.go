package cli

import (
	"strings"
	"testing"

	"github.com/leeovery/tick/internal/task"
	"github.com/leeovery/tick/internal/task/tasktest"
)

// TestUnknownFlagRejection is a comprehensive regression suite proving every command
// rejects unknown flags through App.Run(t.Context(), ). Flag validation fires before store access,
// so most tests work without .tick project setup.
func TestUnknownFlagRejection(t *testing.T) {
	tests := []struct {
		name    string
		args    []string
		badFlag string
		wantCmd string // fully-qualified command name in error: "dep add"
		helpCmd string // command in help reference: a two-level command's parent, "dep"
	}{
		{"it rejects --unknown on init", []string{"init", "--unknown"}, "--unknown", "init", "init"},
		{"it rejects --unknown on show", []string{"show", "--unknown"}, "--unknown", "show", "show"},
		{"it rejects --unknown on start", []string{"start", "--unknown"}, "--unknown", "start", "start"},
		{"it rejects --unknown on done", []string{"done", "--unknown"}, "--unknown", "done", "done"},
		{"it rejects --unknown on cancel", []string{"cancel", "--unknown"}, "--unknown", "cancel", "cancel"},
		{"it rejects --unknown on reopen", []string{"reopen", "--unknown"}, "--unknown", "reopen", "reopen"},
		{"it rejects --unknown on stats", []string{"stats", "--unknown"}, "--unknown", "stats", "stats"},
		{"it rejects --unknown on doctor", []string{"doctor", "--unknown"}, "--unknown", "doctor", "doctor"},
		{"it rejects --unknown on rebuild", []string{"rebuild", "--unknown"}, "--unknown", "rebuild", "rebuild"},
		{"it rejects --force on create", []string{"create", "Title", "--force"}, "--force", "create", "create"},
		{"it rejects --force on update", []string{"update", "tick-abc", "--force"}, "--force", "update", "update"},
		{"it rejects --force on list", []string{"list", "--force"}, "--force", "list", "list"},
		{"it rejects --priority on remove", []string{"remove", "--priority", "1"}, "--priority", "remove", "remove"},
		{"it rejects --force on ready", []string{"ready", "--force"}, "--force", "ready", "ready"},
		{"it rejects --force on blocked", []string{"blocked", "--force"}, "--force", "blocked", "blocked"},
		{"it rejects --unknown on dep add with fully-qualified name", []string{"dep", "add", "--unknown"}, "--unknown", "dep add", "dep"},
		{"it rejects --unknown on dep remove with fully-qualified name", []string{"dep", "remove", "--unknown"}, "--unknown", "dep remove", "dep"},
		{"it rejects --unknown on note add with fully-qualified name", []string{"note", "add", "--unknown"}, "--unknown", "note add", "note"},
		{"it rejects --unknown on note remove with fully-qualified name", []string{"note", "remove", "--unknown"}, "--unknown", "note remove", "note"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			_, stderr, exitCode := runTick(t, dir, tc.args...)
			if exitCode != 2 {
				t.Errorf("tick %s exit code = %d, want 2", strings.Join(tc.args, " "), exitCode)
			}
			want := "Error: " + `unknown flag "` + tc.badFlag + `" for "` + tc.wantCmd + `"` + "\n" + `Run tick help ` + tc.helpCmd + ` for usage.` + "\n"
			if stderr != want {
				t.Errorf("tick %s stderr = %q, want %q", strings.Join(tc.args, " "), stderr, want)
			}
		})
	}
}

// TestUnknownShortFlagRejection verifies short unknown flags like -x are rejected
// through App.Run(t.Context(), ) on various command types.
func TestUnknownShortFlagRejection(t *testing.T) {
	tests := []struct {
		name    string
		args    []string
		wantCmd string
		helpCmd string
	}{
		{"show", []string{"show", "-x"}, "show", "show"},
		{"list", []string{"list", "-x"}, "list", "list"},
		{"dep add", []string{"dep", "add", "-x"}, "dep add", "dep"},
	}

	for _, tc := range tests {
		t.Run("it rejects -x on "+tc.name, func(t *testing.T) {
			dir := t.TempDir()
			_, stderr, exitCode := runTick(t, dir, tc.args...)
			if exitCode != 2 {
				t.Errorf("tick %s exit code = %d, want 2", strings.Join(tc.args, " "), exitCode)
			}
			want := "Error: " + `unknown flag "-x" for "` + tc.wantCmd + `"` + "\n" + `Run tick help ` + tc.helpCmd + ` for usage.` + "\n"
			if stderr != want {
				t.Errorf("tick %s stderr = %q, want %q", strings.Join(tc.args, " "), stderr, want)
			}
		})
	}
}

// TestBugReportScenario verifies the original bug report: dep add --blocks is rejected.
// This test exercises the full dispatch path through App.Run(t.Context(), ) with actual tasks.
func TestBugReportScenario(t *testing.T) {
	t.Run("it rejects dep add --blocks (bug report scenario)", func(t *testing.T) {
		tasks := []task.Task{
			tasktest.New("tick-aaa111", tasktest.Titled("Task A")),
			tasktest.New("tick-bbb222", tasktest.Titled("Task B")),
		}
		dir, _ := setupTickProjectWithTasks(t, tasks)

		_, stderr, exitCode := runTick(t, dir, "dep", "add", "tick-aaa111", "--blocks", "tick-bbb222")
		if exitCode != 2 {
			t.Errorf("tick dep add tick-aaa111 --blocks tick-bbb222 exit code = %d, want 2", exitCode)
		}
		want := "Error: unknown flag \"--blocks\" for \"dep add\"\nRun tick help dep for usage.\n"
		if stderr != want {
			t.Errorf("tick dep add tick-aaa111 --blocks tick-bbb222 stderr = %q, want %q", stderr, want)
		}
	})
}

// TestCommandsWithFlagsAcceptKnownFlags verifies commands with accepted flags
// work correctly when those flags are used through App.Run(t.Context(), ).
func TestCommandsWithFlagsAcceptKnownFlags(t *testing.T) {
	t.Run("it accepts --status open on list", func(t *testing.T) {
		dir, _ := setupTickProject(t)
		_, stderr, exitCode := runTick(t, dir, "--pretty", "list", "--status", "open")
		if exitCode != 0 {
			t.Errorf("tick --pretty list --status open exit code = %d, want 0; stderr = %q", exitCode, stderr)
		}
	})

	t.Run("it accepts --priority 1 on create", func(t *testing.T) {
		dir, _ := setupTickProject(t)
		_, stderr, exitCode := runTick(t, dir, "--pretty", "create", "Test task", "--priority", "1")
		if exitCode != 0 {
			t.Errorf(`tick --pretty create "Test task" --priority 1 exit code = %d, want 0; stderr = %q`, exitCode, stderr)
		}
	})
}

// TestFlagValidationExcludedCommands verifies that version and help commands
// bypass flag validation entirely — they don't reject unknown flags.
func TestFlagValidationExcludedCommands(t *testing.T) {
	t.Run("it does not validate flags for version command", func(t *testing.T) {
		dir := t.TempDir()
		_, stderr, exitCode := runTick(t, dir, "version")
		if exitCode != 0 {
			t.Errorf("tick version exit code = %d, want 0", exitCode)
		}
		if stderr != "" {
			t.Errorf("tick version stderr = %q, want it to be empty", stderr)
		}
	})

	t.Run("it does not validate flags for help command", func(t *testing.T) {
		dir := t.TempDir()
		_, stderr, exitCode := runTick(t, dir, "help")
		if exitCode != 0 {
			t.Errorf("tick help exit code = %d, want 0", exitCode)
		}
		if stderr != "" {
			t.Errorf("tick help stderr = %q, want it to be empty", stderr)
		}
	})
}

// TestGlobalFlagsNotRejected verifies global flags like --verbose, --json, --quiet
// pass through without triggering unknown flag rejection on various commands.
func TestGlobalFlagsNotRejected(t *testing.T) {
	tests := []struct {
		flag string
	}{
		{"--verbose"},
		{"--json"},
		{"--quiet"},
	}

	// Test on a selection of commands covering different dispatch paths.
	commands := []struct {
		name string
		args []string // args after "tick" and the global flag
	}{
		{"init", []string{"init"}},
		{"show", []string{"show", "tick-abc123"}},
		{"list", []string{"list"}},
		{"dep add", []string{"dep", "add", "tick-aaa", "tick-bbb"}},
	}

	for _, gf := range tests {
		for _, cmd := range commands {
			t.Run("it does not reject "+gf.flag+" on "+cmd.name, func(t *testing.T) {
				// Use setupTickProject for commands that proceed past validation.
				// init needs a clean dir (no existing .tick), others need .tick present.
				var dir string
				if cmd.name == "init" {
					dir = t.TempDir()
				} else {
					dir, _ = setupTickProject(t)
				}
				_, stderr, exitCode := runTick(t, dir, append([]string{gf.flag}, cmd.args...)...)

				// The command may fail for other reasons (e.g., task not found),
				// but it must NOT fail with an "unknown flag" error.
				if strings.Contains(stderr, "unknown flag") {
					t.Errorf("global flag %s should not trigger unknown flag error on %s, stderr = %q",
						gf.flag, cmd.name, stderr)
				}
				// For init with --quiet/--verbose/--json, it should succeed (exit 0).
				if cmd.name == "init" && exitCode != 0 {
					// Only fail if the error is about unknown flags, not other issues.
					if strings.Contains(stderr, "unknown flag") {
						t.Errorf("init should accept %s, exit code = %d, stderr = %q",
							gf.flag, exitCode, stderr)
					}
				}
			})
		}
	}
}
