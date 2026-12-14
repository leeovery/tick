package cli

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/leeovery/tick/internal/task"
)

func TestEveryCommandRefusesAnArgumentItDoesNotTake(t *testing.T) {
	tests := []struct {
		name    string
		args    []string
		extra   string
		command string
		help    string
	}{
		{"setup takes none", []string{"setup", "x"}, "x", "setup", "setup"},
		{"init takes none", []string{"init", "x"}, "x", "init", "init"},
		{"agent takes none", []string{"agent", "x"}, "x", "agent", "agent"},
		{"stats takes none", []string{"stats", "x"}, "x", "stats", "stats"},
		{"doctor takes none", []string{"doctor", "x"}, "x", "doctor", "doctor"},
		{"rebuild takes none", []string{"rebuild", "x"}, "x", "rebuild", "rebuild"},
		{"version takes none", []string{"version", "x"}, "x", "version", "version"},
		{"list takes none", []string{"list", "--status", "open", "x"}, "x", "list", "list"},
		{"ready takes none", []string{"ready", "x"}, "x", "ready", "ready"},
		{"blocked takes none", []string{"blocked", "x"}, "x", "blocked", "blocked"},
		{"create takes one title", []string{"create", "Title", "--priority", "1", "extra"}, "extra", "create", "create"},
		{"show takes one ID", []string{"show", "tick-aaa111", "tick-bbb222"}, "tick-bbb222", "show", "show"},
		{"show counts an argument after the marker", []string{"show", "tick-aaa111", "--", "tick-bbb222"}, "tick-bbb222", "show", "show"},
		{"update takes one ID", []string{"update", "tick-aaa111", "tick-bbb222", "--title", "z"}, "tick-bbb222", "update", "update"},
		{"start takes one ID", []string{"start", "tick-aaa111", "tick-bbb222"}, "tick-bbb222", "start", "start"},
		{"done takes one ID", []string{"done", "tick-aaa111", "tick-bbb222"}, "tick-bbb222", "done", "done"},
		{"cancel takes one ID", []string{"cancel", "tick-aaa111", "tick-bbb222"}, "tick-bbb222", "cancel", "cancel"},
		{"reopen takes one ID", []string{"reopen", "tick-bbb222", "tick-aaa111"}, "tick-aaa111", "reopen", "reopen"},
		{"dep add takes two IDs", []string{"dep", "add", "tick-aaa111", "tick-bbb222", "tick-ccc333"}, "tick-ccc333", "dep add", "dep"},
		{"dep remove takes two IDs", []string{"dep", "remove", "tick-aaa111", "tick-bbb222", "tick-ccc333"}, "tick-ccc333", "dep remove", "dep"},
		{"dep tree takes one ID at most", []string{"dep", "tree", "tick-aaa111", "tick-bbb222"}, "tick-bbb222", "dep tree", "dep"},
		{"note remove takes an ID and an index", []string{"note", "remove", "tick-aaa111", "1", "2"}, "2", "note remove", "note"},
		{"help takes one command at most", []string{"help", "show", "x"}, "x", "help", "help"},
		{"help takes no sub-command after a command without them", []string{"help", "create", "extra"}, "extra", "help", "help"},
		{"help takes one sub-command at most", []string{"help", "dep", "tree", "x"}, "x", "help", "help"},
		{"help takes only a sub-command the command has", []string{"help", "note", "tree"}, "tree", "help", "help"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			stdout, stderr, code := runTick(t, errorKindsProject(t), tt.args...)

			want := fmt.Sprintf("Error: unexpected argument %q for %q\nRun tick help %s for usage.\n", tt.extra, tt.command, tt.help)
			if code != 2 {
				t.Errorf("tick %s exit code = %d, want 2", strings.Join(tt.args, " "), code)
			}
			if stderr != want {
				t.Errorf("tick %s stderr = %q, want %q", strings.Join(tt.args, " "), stderr, want)
			}
			if stdout != "" {
				t.Errorf("tick %s stdout = %q, want none", strings.Join(tt.args, " "), stdout)
			}
		})
	}
}

func TestHelpForASubCommandIsItsCommandsHelp(t *testing.T) {
	tests := []struct {
		args    []string
		command string
	}{
		{[]string{"help", "dep", "tree"}, "dep"},
		{[]string{"help", "dep", "add"}, "dep"},
		{[]string{"help", "dep", "remove"}, "dep"},
		{[]string{"help", "note", "add"}, "note"},
		{[]string{"help", "note", "remove"}, "note"},
	}
	for _, tt := range tests {
		t.Run(strings.Join(tt.args, " "), func(t *testing.T) {
			stdout, stderr, code := runTick(t, t.TempDir(), tt.args...)

			if code != 0 {
				t.Fatalf("tick %s exit code = %d, want 0; stderr = %q", strings.Join(tt.args, " "), code, stderr)
			}
			if want := commandHelp(findCommand(tt.command)); stdout != want {
				t.Errorf("tick %s stdout = %q, want %q", strings.Join(tt.args, " "), stdout, want)
			}
		})
	}
}

func TestARefusedArgumentLeavesTheStoreAsItWas(t *testing.T) {
	dir := errorKindsProject(t)
	tickDir := filepath.Join(dir, ".tick")
	before := readPersistedTasks(t, tickDir)

	for _, args := range [][]string{
		{"done", "tick-aaa111", "tick-bbb222"},
		{"update", "tick-aaa111", "tick-bbb222", "--title", "z"},
		{"create", "Title", "extra"},
	} {
		t.Run(strings.Join(args, " "), func(t *testing.T) {
			if _, _, code := runTick(t, dir, args...); code != 2 {
				t.Errorf("tick %s exit code = %d, want 2", strings.Join(args, " "), code)
			}
		})
	}

	if after := readPersistedTasks(t, tickDir); !slices.EqualFunc(after, before, sameTaskState) {
		t.Errorf("tasks after refused commands = %+v, want %+v", after, before)
	}
}

func sameTaskState(a, b task.Task) bool {
	return a.ID == b.ID && a.Title == b.Title && a.Status == b.Status
}

func TestCommandsTakingManyArgumentsKeepThem(t *testing.T) {
	t.Run("remove takes every ID given", func(t *testing.T) {
		dir := errorKindsProject(t)

		if _, stderr, code := runTick(t, dir, "remove", "tick-aaa111", "tick-bbb222", "--force"); code != 0 {
			t.Fatalf("tick remove tick-aaa111 tick-bbb222 --force exit code = %d, want 0; stderr = %q", code, stderr)
		}
		if tasks := readPersistedTasks(t, filepath.Join(dir, ".tick")); len(tasks) != 0 {
			t.Errorf("tasks after removing both = %+v, want none", tasks)
		}
	})

	t.Run("note add joins every word after the ID", func(t *testing.T) {
		dir := errorKindsProject(t)

		if _, stderr, code := runTick(t, dir, "note", "add", "tick-aaa111", "three", "word", "note"); code != 0 {
			t.Fatalf("tick note add tick-aaa111 three word note exit code = %d, want 0; stderr = %q", code, stderr)
		}
		tasks := readPersistedTasks(t, filepath.Join(dir, ".tick"))
		if len(tasks[0].Notes) != 1 || tasks[0].Notes[0].Text != "three word note" {
			t.Errorf("notes = %+v, want one reading %q", tasks[0].Notes, "three word note")
		}
	})
}
