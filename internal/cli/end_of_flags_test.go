package cli

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/leeovery/tick/internal/task"
	"github.com/leeovery/tick/internal/task/tasktest"
)

func TestEndOfFlagsMarker(t *testing.T) {
	existingTask := tasktest.New("tick-aaa111", tasktest.Titled("Task A"))

	t.Run("it accepts a dash-leading title after the marker", func(t *testing.T) {
		dir, tickDir := setupTickProject(t)

		_, stderr, exitCode := runTick(t, dir, "create", "--", "- title")
		if exitCode != 0 {
			t.Fatalf(`tick create -- "- title" exit code = %d, want 0; stderr = %q`, exitCode, stderr)
		}

		tasks := readPersistedTasks(t, tickDir)
		if len(tasks) != 1 {
			t.Fatalf("len(tasks) = %d, want 1 task", len(tasks))
		}
		if tasks[0].Title != "- title" {
			t.Errorf("title = %q, want %q", tasks[0].Title, "- title")
		}
	})

	t.Run("it accepts dash-leading note text after the marker", func(t *testing.T) {
		dir, tickDir := setupTickProjectWithTasks(t, []task.Task{existingTask})

		_, stderr, exitCode := runTick(t, dir, "note", "add", string(existingTask.ID), "--", "- text")
		if exitCode != 0 {
			t.Fatalf(`tick note add %s -- "- text" exit code = %d, want 0; stderr = %q`, string(existingTask.ID), exitCode, stderr)
		}

		tasks := readPersistedTasks(t, tickDir)
		if len(tasks[0].Notes) != 1 {
			t.Fatalf("len(tasks[0].Notes) = %d, want 1 note", len(tasks[0].Notes))
		}
		if tasks[0].Notes[0].Text != "- text" {
			t.Errorf("note text = %q, want %q", tasks[0].Notes[0].Text, "- text")
		}
	})

	t.Run("it accepts the marker on a command with no flags", func(t *testing.T) {
		dir, _ := setupTickProjectWithTasks(t, []task.Task{existingTask})

		want, _, wantCode := runTick(t, dir, "--pretty", "show", string(existingTask.ID))
		got, stderr, exitCode := runTick(t, dir, "--pretty", "show", string(existingTask.ID), "--")
		if exitCode != wantCode {
			t.Fatalf("tick --pretty show %s -- exit code = %d, want %d; stderr = %q", string(existingTask.ID), exitCode, wantCode, stderr)
		}
		if got != want {
			t.Errorf("output with marker = %q, want %q", got, want)
		}
	})

	t.Run("it accepts the marker on doctor", func(t *testing.T) {
		dir, _ := setupDoctorProject(t)

		wantOut, _, wantCode := runTick(t, dir, "doctor")
		gotOut, stderr, exitCode := runTick(t, dir, "doctor", "--")
		if exitCode != wantCode {
			t.Fatalf("tick doctor -- exit code = %d, want %d; stderr = %q", exitCode, wantCode, stderr)
		}
		if gotOut != wantOut {
			t.Errorf("output with marker = %q, want %q", gotOut, wantOut)
		}
	})

	t.Run("it refuses text after the marker on doctor as an argument, not a flag", func(t *testing.T) {
		dir, _ := setupDoctorProject(t)

		gotOut, stderr, exitCode := runTick(t, dir, "doctor", "--", "--bogus")
		if exitCode != 2 {
			t.Errorf("tick doctor -- --bogus exit code = %d, want 2", exitCode)
		}
		if gotOut != "" {
			t.Errorf("stdout = %q, want empty", gotOut)
		}
		if want := "Error: unexpected argument \"--bogus\" for \"doctor\"\nRun tick help doctor for usage.\n"; stderr != want {
			t.Errorf("tick doctor -- --bogus stderr = %q, want %q", stderr, want)
		}
	})

	t.Run("it keeps the marker working on a command with a sub-subcommand", func(t *testing.T) {
		blocker := tasktest.New("tick-bbb222", tasktest.Titled("Task B"))
		dir, tickDir := setupTickProjectWithTasks(t, []task.Task{existingTask, blocker})

		_, stderr, exitCode := runTick(t, dir, "note", "add", string(existingTask.ID), "--", "- text")
		if exitCode != 0 {
			t.Fatalf("note add exit code = %d, want 0; stderr = %q", exitCode, stderr)
		}
		_, stderr, exitCode = runTick(t, dir, "dep", "add", "--", string(existingTask.ID), string(blocker.ID))
		if exitCode != 0 {
			t.Fatalf("dep add exit code = %d, want 0; stderr = %q", exitCode, stderr)
		}

		tasks := readPersistedTasks(t, tickDir)
		if len(tasks[0].Notes) != 1 || tasks[0].Notes[0].Text != "- text" {
			t.Errorf("notes = %v, want a single %q note", tasks[0].Notes, "- text")
		}
		if !slices.Equal(tasks[0].BlockedBy, []task.ID{blocker.ID}) {
			t.Errorf("blocked_by = %v, want [%s]", tasks[0].BlockedBy, blocker.ID)
		}
	})

	t.Run("it treats a post-marker global flag as text", func(t *testing.T) {
		dir, tickDir := setupTickProject(t)

		_, stderr, exitCode := runTick(t, dir, "create", "--", "--json")
		if exitCode != 0 {
			t.Fatalf("tick create -- --json exit code = %d, want 0; stderr = %q", exitCode, stderr)
		}

		tasks := readPersistedTasks(t, tickDir)
		if len(tasks) != 1 {
			t.Fatalf("len(tasks) = %d, want 1 task", len(tasks))
		}
		if tasks[0].Title != "--json" {
			t.Errorf("title = %q, want %q", tasks[0].Title, "--json")
		}
	})

	t.Run("it applies a global flag placed before the marker", func(t *testing.T) {
		dir, _ := setupTickProject(t)

		stdout, stderr, exitCode := runTick(t, dir, "--json", "create", "--", "- title")
		if exitCode != 0 {
			t.Fatalf(`tick --json create -- "- title" exit code = %d, want 0; stderr = %q`, exitCode, stderr)
		}

		var doc map[string]any
		if err := json.Unmarshal([]byte(stdout), &doc); err != nil {
			t.Fatalf("stdout is not JSON: %v (stdout = %q)", err, stdout)
		}
		if doc["title"] != "- title" {
			t.Errorf("title field = %v, want %q", doc["title"], "- title")
		}
	})

	t.Run("it drops the marker from the arguments", func(t *testing.T) {
		dir, tickDir := setupTickProjectWithTasks(t, []task.Task{existingTask})

		_, stderr, exitCode := runTick(t, dir, "note", "add", string(existingTask.ID), "--", "text")
		if exitCode != 0 {
			t.Fatalf("tick note add %s -- text exit code = %d, want 0; stderr = %q", string(existingTask.ID), exitCode, stderr)
		}

		tasks := readPersistedTasks(t, tickDir)
		if len(tasks[0].Notes) != 1 {
			t.Fatalf("len(tasks[0].Notes) = %d, want 1 note", len(tasks[0].Notes))
		}
		if tasks[0].Notes[0].Text != "text" {
			t.Errorf("note text = %q, want %q", tasks[0].Notes[0].Text, "text")
		}
	})

	t.Run("it treats a second marker as text", func(t *testing.T) {
		dir, tickDir := setupTickProject(t)

		_, stderr, exitCode := runTick(t, dir, "create", "--", "--")
		if exitCode != 0 {
			t.Fatalf("tick create -- -- exit code = %d, want 0; stderr = %q", exitCode, stderr)
		}

		tasks := readPersistedTasks(t, tickDir)
		if len(tasks) != 1 {
			t.Fatalf("len(tasks) = %d, want 1 task", len(tasks))
		}
		if tasks[0].Title != "--" {
			t.Errorf("title = %q, want %q", tasks[0].Title, "--")
		}
	})

	t.Run("it accepts a marker with nothing after it", func(t *testing.T) {
		dir, _ := setupTickProjectWithTasks(t, []task.Task{existingTask})

		want, _, wantCode := runTick(t, dir, "--pretty", "list")
		got, stderr, exitCode := runTick(t, dir, "--pretty", "list", "--")
		if exitCode != wantCode {
			t.Fatalf("tick --pretty list -- exit code = %d, want %d; stderr = %q", exitCode, wantCode, stderr)
		}
		if got != want {
			t.Errorf("output with marker = %q, want %q", got, want)
		}
	})

	t.Run("it resolves the subcommand after a leading marker", func(t *testing.T) {
		dir, tickDir := setupTickProject(t)

		_, stderr, exitCode := runTick(t, dir, "--", "create", "x")
		if exitCode != 0 {
			t.Fatalf("tick -- create x exit code = %d, want 0; stderr = %q", exitCode, stderr)
		}

		tasks := readPersistedTasks(t, tickDir)
		if len(tasks) != 1 {
			t.Fatalf("len(tasks) = %d, want 1 task", len(tasks))
		}
		if tasks[0].Title != "x" {
			t.Errorf("title = %q, want %q", tasks[0].Title, "x")
		}
	})

	t.Run("it rejects an unknown flag before the marker", func(t *testing.T) {
		dir, _ := setupTickProjectWithTasks(t, []task.Task{existingTask})

		_, stderr, exitCode := runTick(t, dir, "list", "--stauts", "open", "--", "x")
		if exitCode != 2 {
			t.Fatalf("tick list --stauts open -- x exit code = %d, want 2; stderr = %q", exitCode, stderr)
		}
		if want := "Error: unknown flag \"--stauts\" for \"list\"\nRun tick help list for usage.\n"; stderr != want {
			t.Errorf("tick list --stauts open -- x stderr = %q, want %q", stderr, want)
		}
	})

	t.Run("it accepts the marker on every registered command", func(t *testing.T) {
		for command := range commandFlags {
			t.Run(command, func(t *testing.T) {
				dir, _ := setupTickProjectWithTasks(t, []task.Task{existingTask})

				_, stderr, _ := runTick(t, dir, append(strings.Split(command, " "), "--")...)
				if strings.Contains(stderr, `unknown flag "--"`) {
					t.Errorf("tick %s -- stderr = %q, want the marker taken as the end of flags", command, stderr)
				}
			})
		}
	})

	t.Run("it registers the marker as neither a command flag nor a global flag", func(t *testing.T) {
		for command, flags := range commandFlags {
			if _, ok := flags[endOfFlagsMarker]; ok {
				t.Errorf("commandFlags[%q] contains %q", command, endOfFlagsMarker)
			}
		}
		if globalFlagSet[endOfFlagsMarker] {
			t.Errorf("globalFlagSet contains %q", endOfFlagsMarker)
		}
		for _, cmd := range commands {
			for _, f := range cmd.Flags {
				if f.Name == endOfFlagsMarker {
					t.Errorf("help entry for %q lists %q as a flag", cmd.Name, endOfFlagsMarker)
				}
			}
		}
	})
}

func TestParseArgsLiterals(t *testing.T) {
	t.Run("it counts only post-marker arguments", func(t *testing.T) {
		flags, subcmd, rest, err := parseArgs([]string{"--quiet", "create", "a", "--", "b", "c"})
		if err != nil {
			t.Fatalf(`parseArgs([]string{"--quiet", "create", "a", "--", "b", "c"}) error = %v`, err)
		}
		if subcmd != "create" {
			t.Errorf("subcmd = %q, want %q", subcmd, "create")
		}
		want := []string{"a", "b", "c"}
		if !slices.Equal(rest, want) {
			t.Errorf("rest = %v, want %v", rest, want)
		}
		if flags.literals != 2 {
			t.Errorf("literals = %d, want 2", flags.literals)
		}
	})

	t.Run("it reports no literals without a marker", func(t *testing.T) {
		flags, subcmd, rest, err := parseArgs([]string{"--quiet", "create", "a", "b"})
		if err != nil {
			t.Fatalf(`parseArgs([]string{"--quiet", "create", "a", "b"}) error = %v`, err)
		}
		if subcmd != "create" {
			t.Errorf("subcmd = %q, want %q", subcmd, "create")
		}
		want := []string{"a", "b"}
		if !slices.Equal(rest, want) {
			t.Errorf("rest = %v, want %v", rest, want)
		}
		if flags.literals != 0 {
			t.Errorf("literals = %d, want 0", flags.literals)
		}
	})

	t.Run("it does not count the subcommand after a leading marker", func(t *testing.T) {
		flags, subcmd, rest, err := parseArgs([]string{"--", "create", "a"})
		if err != nil {
			t.Fatalf(`parseArgs([]string{"--", "create", "a"}) error = %v`, err)
		}
		if subcmd != "create" {
			t.Errorf("subcmd = %q, want %q", subcmd, "create")
		}
		if !slices.Equal(rest, []string{"a"}) {
			t.Errorf("rest = %v, want [a]", rest)
		}
		if flags.literals != 1 {
			t.Errorf("literals = %d, want 1", flags.literals)
		}
	})

	t.Run("it rejects a flag-shaped subcommand after the marker", func(t *testing.T) {
		_, _, _, err := parseArgs([]string{"--", "--bogus"})
		if err == nil {
			t.Fatal(`parseArgs([]string{"--", "--bogus"}) error = nil, want a refusal of the flag-shaped subcommand`)
		}
		if want := "unknown flag \"--bogus\""; err.Error() != want {
			t.Errorf(`parseArgs([]string{"--", "--bogus"}) error = %q, want %q`, err, want)
		}
	})
}

func TestSplitLiteralArgs(t *testing.T) {
	t.Run("it splits the trailing arguments off", func(t *testing.T) {
		flagArgs, literals := splitLiteralArgs([]string{"a", "b", "c"}, 2)
		if !slices.Equal(flagArgs, []string{"a"}) {
			t.Errorf("flagArgs = %v, want [a]", flagArgs)
		}
		if !slices.Equal(literals, []string{"b", "c"}) {
			t.Errorf("literals = %v, want [b c]", literals)
		}
	})

	t.Run("it returns all arguments as flags when the count is zero", func(t *testing.T) {
		flagArgs, literals := splitLiteralArgs([]string{"a", "b"}, 0)
		if !slices.Equal(flagArgs, []string{"a", "b"}) {
			t.Errorf("flagArgs = %v, want [a b]", flagArgs)
		}
		if len(literals) != 0 {
			t.Errorf("literals = %v, want empty", literals)
		}
	})

	t.Run("it clamps a literal count larger than the slice", func(t *testing.T) {
		flagArgs, literals := splitLiteralArgs([]string{"x"}, 3)
		if len(flagArgs) != 0 {
			t.Errorf("flagArgs = %v, want empty", flagArgs)
		}
		if !slices.Equal(literals, []string{"x"}) {
			t.Errorf("literals = %v, want [x]", literals)
		}
	})
}

func TestPostMarkerArgumentsAreNeverFlags(t *testing.T) {
	now := tasktest.Built
	newTask := func(id, title string) task.Task {
		return tasktest.New(task.ID(id), tasktest.Titled(title))
	}
	existingTask := newTask("tick-aaa111", "Task A")

	t.Run("it treats a post-marker command flag as a title", func(t *testing.T) {
		dir, tickDir := setupTickProject(t)

		_, stderr, exitCode := runTick(t, dir, "create", "--", "--priority")
		if exitCode != 0 {
			t.Fatalf("tick create -- --priority exit code = %d, want 0; stderr = %q", exitCode, stderr)
		}

		tasks := readPersistedTasks(t, tickDir)
		if len(tasks) != 1 {
			t.Fatalf("len(tasks) = %d, want 1 task", len(tasks))
		}
		if tasks[0].Title != "--priority" {
			t.Errorf("title = %q, want %q", tasks[0].Title, "--priority")
		}
		if tasks[0].Priority != 2 {
			t.Errorf("priority = %d, want 2", tasks[0].Priority)
		}
	})

	t.Run("it does not let a post-marker value-taking flag swallow the next argument", func(t *testing.T) {
		dir, tickDir := setupTickProject(t)

		_, stderr, exitCode := runTick(t, dir, "create", "--", "--description", "foo")
		if exitCode != 2 {
			t.Fatalf("tick create -- --description foo exit code = %d, want 2; stderr = %q", exitCode, stderr)
		}
		if want := "Error: unexpected argument \"foo\" for \"create\"\nRun tick help create for usage.\n"; stderr != want {
			t.Errorf("tick create -- --description foo stderr = %q, want %q", stderr, want)
		}
		if tasks := readPersistedTasks(t, tickDir); len(tasks) != 0 {
			t.Errorf("tasks = %v, want none", tasks)
		}
	})

	t.Run("it parses flags placed before the marker", func(t *testing.T) {
		dir, tickDir := setupTickProject(t)

		_, stderr, exitCode := runTick(t, dir, "create", "--priority", "0", "--type", "bug", "--", "- title")
		if exitCode != 0 {
			t.Fatalf(`tick create --priority 0 --type bug -- "- title" exit code = %d, want 0; stderr = %q`, exitCode, stderr)
		}

		tasks := readPersistedTasks(t, tickDir)
		if len(tasks) != 1 {
			t.Fatalf("len(tasks) = %d, want 1 task", len(tasks))
		}
		if tasks[0].Title != "- title" {
			t.Errorf("title = %q, want %q", tasks[0].Title, "- title")
		}
		if tasks[0].Priority != 0 {
			t.Errorf("priority = %d, want 0", tasks[0].Priority)
		}
		if tasks[0].Type != "bug" {
			t.Errorf("type = %q, want %q", tasks[0].Type, "bug")
		}
	})

	t.Run("it refuses a second post-marker positional on create", func(t *testing.T) {
		dir, tickDir := setupTickProject(t)

		_, stderr, exitCode := runTick(t, dir, "create", "--", "- first", "second")
		if exitCode != 2 {
			t.Fatalf(`tick create -- "- first" second exit code = %d, want 2; stderr = %q`, exitCode, stderr)
		}
		if want := "Error: unexpected argument \"second\" for \"create\"\nRun tick help create for usage.\n"; stderr != want {
			t.Errorf(`tick create -- "- first" second stderr = %q, want %q`, stderr, want)
		}
		if tasks := readPersistedTasks(t, tickDir); len(tasks) != 0 {
			t.Errorf("tasks = %v, want none", tasks)
		}
	})

	t.Run("it treats a post-marker field flag as text on show", func(t *testing.T) {
		dir, _ := setupTickProjectWithTasks(t, []task.Task{existingTask})

		got, stderr, exitCode := runTick(t, dir, "--pretty", "show", string(existingTask.ID), "--", "--field", "title")
		if exitCode != 2 {
			t.Fatalf("tick --pretty show %s -- --field title exit code = %d, want 2; stderr = %q", string(existingTask.ID), exitCode, stderr)
		}
		if want := "Error: unexpected argument \"--field\" for \"show\"\nRun tick help show for usage.\n"; stderr != want {
			t.Errorf("tick --pretty show %s -- --field title stderr = %q, want %q", existingTask.ID, stderr, want)
		}
		if got != "" {
			t.Errorf("output = %q, want none", got)
		}
	})

	t.Run("it resolves a post-marker task id on show", func(t *testing.T) {
		dir, _ := setupTickProjectWithTasks(t, []task.Task{existingTask})

		want, _, wantCode := runTick(t, dir, "--pretty", "show", string(existingTask.ID))
		got, stderr, exitCode := runTick(t, dir, "--pretty", "show", "--", string(existingTask.ID))
		if exitCode != wantCode {
			t.Fatalf("tick --pretty show -- %s exit code = %d, want %d; stderr = %q", string(existingTask.ID), exitCode, wantCode, stderr)
		}
		if got != want {
			t.Errorf("output = %q, want %q", got, want)
		}
	})

	t.Run("it treats a post-marker global flag as text on update", func(t *testing.T) {
		dir, tickDir := setupTickProjectWithTasks(t, []task.Task{existingTask})

		_, stderr, exitCode := runTick(t, dir, "update", string(existingTask.ID), "--title", "x", "--", "--json")
		if exitCode != 2 {
			t.Fatalf("tick update %s --title x -- --json exit code = %d, want 2; stderr = %q", string(existingTask.ID), exitCode, stderr)
		}
		if want := "Error: unexpected argument \"--json\" for \"update\"\nRun tick help update for usage.\n"; stderr != want {
			t.Errorf("tick update %s --title x -- --json stderr = %q, want %q", existingTask.ID, stderr, want)
		}

		tasks := readPersistedTasks(t, tickDir)
		if tasks[0].Title != existingTask.Title {
			t.Errorf("title = %q, want %q unchanged", tasks[0].Title, existingTask.Title)
		}
	})

	t.Run("it treats a post-marker force flag as an id on remove", func(t *testing.T) {
		dir, tickDir := setupTickProjectWithTasks(t, []task.Task{existingTask})

		_, stderr, exitCode := runTick(t, dir, "remove", "--", "--force")
		if exitCode != 1 {
			t.Fatalf("tick remove -- --force exit code = %d, want 1; stderr = %q", exitCode, stderr)
		}
		if want := "Error: task \"--force\" not found\n"; stderr != want {
			t.Errorf("tick remove -- --force stderr = %q, want %q", stderr, want)
		}
		if len(readPersistedTasks(t, tickDir)) != 1 {
			t.Errorf("task was removed, want it kept")
		}
	})

	t.Run("it treats a post-marker flag name on list as an argument it refuses", func(t *testing.T) {
		dir, _ := setupTickProjectWithTasks(t, []task.Task{existingTask})

		_, stderr, exitCode := runTick(t, dir, "list", "--", "--status")
		if exitCode != 2 {
			t.Fatalf("tick list -- --status exit code = %d, want 2; stderr = %q", exitCode, stderr)
		}
		if want := "Error: unexpected argument \"--status\" for \"list\"\nRun tick help list for usage.\n"; stderr != want {
			t.Errorf("tick list -- --status stderr = %q, want %q", stderr, want)
		}
	})

	t.Run("it joins note text without the marker", func(t *testing.T) {
		dir, tickDir := setupTickProjectWithTasks(t, []task.Task{existingTask})

		_, stderr, exitCode := runTick(t, dir, "note", "add", string(existingTask.ID), "--", "- a", "b")
		if exitCode != 0 {
			t.Fatalf(`tick note add %s -- "- a" b exit code = %d, want 0; stderr = %q`, string(existingTask.ID), exitCode, stderr)
		}

		tasks := readPersistedTasks(t, tickDir)
		if len(tasks[0].Notes) != 1 {
			t.Fatalf("len(tasks[0].Notes) = %d, want 1 note", len(tasks[0].Notes))
		}
		if tasks[0].Notes[0].Text != "- a b" {
			t.Errorf("note text = %q, want %q", tasks[0].Notes[0].Text, "- a b")
		}
	})

	t.Run("it passes post-marker arguments to a command that scans no flags", func(t *testing.T) {
		dir, tickDir := setupTickProjectWithTasks(t, []task.Task{existingTask})

		_, stderr, exitCode := runTick(t, dir, "done", "--", string(existingTask.ID))
		if exitCode != 0 {
			t.Fatalf("tick done -- %s exit code = %d, want 0; stderr = %q", string(existingTask.ID), exitCode, stderr)
		}

		tasks := readPersistedTasks(t, tickDir)
		if tasks[0].Status != task.StatusDone {
			t.Errorf("status = %q, want %q", tasks[0].Status, task.StatusDone)
		}
	})

	t.Run("it passes post-marker arguments to dep add in order", func(t *testing.T) {
		blocker := newTask("tick-bbb222", "Task B")
		dir, tickDir := setupTickProjectWithTasks(t, []task.Task{existingTask, blocker})

		_, stderr, exitCode := runTick(t, dir, "dep", "add", "--", string(existingTask.ID), string(blocker.ID))
		if exitCode != 0 {
			t.Fatalf("tick dep add -- %s %s exit code = %d, want 0; stderr = %q", string(existingTask.ID), string(blocker.ID), exitCode, stderr)
		}

		tasks := readPersistedTasks(t, tickDir)
		if !slices.Equal(tasks[0].BlockedBy, []task.ID{blocker.ID}) {
			t.Errorf("blocked_by = %v, want [%s]", tasks[0].BlockedBy, blocker.ID)
		}
	})

	t.Run("it passes post-marker arguments to note remove in order", func(t *testing.T) {
		noted := existingTask
		noted.Notes = []task.Note{{Text: "first", Created: now}, {Text: "second", Created: now}}
		dir, tickDir := setupTickProjectWithTasks(t, []task.Task{noted})

		_, stderr, exitCode := runTick(t, dir, "note", "remove", "--", string(noted.ID), "1")
		if exitCode != 0 {
			t.Fatalf("tick note remove -- %s 1 exit code = %d, want 0; stderr = %q", string(noted.ID), exitCode, stderr)
		}

		tasks := readPersistedTasks(t, tickDir)
		if len(tasks[0].Notes) != 1 || tasks[0].Notes[0].Text != "second" {
			t.Errorf("notes = %v, want only the second note", tasks[0].Notes)
		}
	})

	t.Run("it still reports a missing flag value", func(t *testing.T) {
		dir, _ := setupTickProjectWithTasks(t, []task.Task{existingTask})

		_, stderr, exitCode := runTick(t, dir, "show", string(existingTask.ID), "--field", "--", "title")
		if exitCode != 2 {
			t.Fatalf("tick show %s --field -- title exit code = %d, want 2; stderr = %q", string(existingTask.ID), exitCode, stderr)
		}
		if want := "Error: --field requires a value\nRun tick help show for usage.\n"; stderr != want {
			t.Errorf("tick show %s --field -- title stderr = %q, want %q", existingTask.ID, stderr, want)
		}
	})
}
