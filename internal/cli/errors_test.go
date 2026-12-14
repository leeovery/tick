package cli

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/leeovery/tick/internal/task"
)

// assertFix fails t unless err reads wantMsg and carries wantFix as its fix.
func assertFix(t *testing.T, err error, wantMsg, wantFix string) {
	t.Helper()
	if err == nil {
		t.Fatalf("error = nil, want %q", wantMsg)
	}
	if err.Error() != wantMsg {
		t.Errorf("error = %q, want %q", err.Error(), wantMsg)
	}
	f, ok := errors.AsType[*fixedError](err)
	if !ok {
		t.Fatalf("error %q carries no fix, want %q", err, wantFix)
	}
	if f.Fix() != wantFix {
		t.Errorf("fix = %q, want %q", f.Fix(), wantFix)
	}
}

// assertUsageError fails t unless err is a usage error reading wantMsg with
// wantFix as its fix.
func assertUsageError(t *testing.T, err error, wantMsg, wantFix string) {
	t.Helper()
	assertFix(t, err, wantMsg, wantFix)
	if _, ok := errors.AsType[*usageError](err); !ok {
		t.Errorf("error %q is not a usage error", err)
	}
}

// errorKindsProject seeds a project holding an open task and a done one.
func errorKindsProject(t *testing.T) string {
	t.Helper()
	now := time.Date(2026, 12, 13, 10, 0, 0, 0, time.UTC)
	dir, _ := setupTickProjectWithTasks(t, []task.Task{
		{ID: "tick-aaa111", Title: "Open", Status: task.StatusOpen, Priority: 2, Created: now, Updated: now},
		{ID: "tick-bbb222", Title: "Done", Status: task.StatusDone, Priority: 2, Created: now, Updated: now, Closed: &now},
	})
	return dir
}

func TestErrorKinds(t *testing.T) {
	brokenProject := func(t *testing.T) string {
		t.Helper()
		dir, tickDir := setupTickProject(t)
		if err := os.WriteFile(filepath.Join(tickDir, "tasks.jsonl"), []byte("not json\n"), 0644); err != nil {
			t.Fatalf("write tasks.jsonl: %v", err)
		}
		return dir
	}

	tests := []struct {
		name       string
		project    func(*testing.T) string
		stdin      string
		args       []string
		wantCode   int
		wantStderr string
	}{
		{
			name:       "an unknown command is a usage error pointing at help",
			args:       []string{"bogus"},
			wantCode:   2,
			wantStderr: "Error: unknown command \"bogus\"\nRun tick help for usage.\n",
		},
		{
			name:       "an unknown command given a flag reports the command",
			args:       []string{"bogus", "--x"},
			wantCode:   2,
			wantStderr: "Error: unknown command \"bogus\"\nRun tick help for usage.\n",
		},
		{
			name:       "a two-word command given as one argument is an unknown command",
			args:       []string{"dep add", "--bogus"},
			wantCode:   2,
			wantStderr: "Error: unknown command \"dep add\"\nRun tick help for usage.\n",
		},
		{
			name:       "help for an unknown command is a usage error",
			args:       []string{"help", "bogus"},
			wantCode:   2,
			wantStderr: "Error: unknown command \"bogus\"\nRun tick help for usage.\n",
		},
		{
			name:       "an unknown flag before the command is a usage error",
			args:       []string{"--bogus", "list"},
			wantCode:   2,
			wantStderr: "Error: unknown flag \"--bogus\"\nRun tick help for usage.\n",
		},
		{
			name:       "an unknown flag on a command points at that command's help",
			args:       []string{"list", "--bogus"},
			wantCode:   2,
			wantStderr: "Error: unknown flag \"--bogus\" for \"list\"\nRun tick help list for usage.\n",
		},
		{
			name:       "an unknown flag on a plain-text command is a usage error",
			args:       []string{"doctor", "--bogus"},
			wantCode:   2,
			wantStderr: "Error: unknown flag \"--bogus\" for \"doctor\"\nRun tick help doctor for usage.\n",
		},
		{
			name:       "a missing argument prints the command's usage as its fix",
			args:       []string{"show"},
			wantCode:   2,
			wantStderr: "Error: task ID is required\nUsage: tick show <id>\n",
		},
		{
			name:       "a missing sub-command prints the parent's usage as its fix",
			args:       []string{"dep"},
			wantCode:   2,
			wantStderr: "Error: sub-command is required\nUsage: tick dep <add|remove|tree> <task_id> <blocked_by_id>\n",
		},
		{
			name:       "a malformed argument is a usage error",
			args:       []string{"note", "remove", "tick-aaa111", "x"},
			wantCode:   2,
			wantStderr: "Error: invalid index \"x\": must be an integer of 1 or more\n",
		},
		{
			name:       "a flag without its value is a usage error",
			args:       []string{"list", "--status"},
			wantCode:   2,
			wantStderr: "Error: --status requires a value\n",
		},
		{
			name:       "a flag value that doesn't parse is a usage error",
			args:       []string{"create", "Title", "--priority", "9"},
			wantCode:   2,
			wantStderr: "Error: invalid priority \"9\": must be an integer from 0 to 4\n",
		},
		{
			name:       "an empty flag value prints what to do instead as its fix",
			args:       []string{"update", "tick-aaa111", "--tags", ""},
			wantCode:   2,
			wantStderr: "Error: --tags cannot be empty\nUse --clear-tags to remove all tags.\n",
		},
		{
			name:       "flags that exclude each other are a usage error",
			args:       []string{"list", "--ready", "--blocked"},
			wantCode:   2,
			wantStderr: "Error: --ready and --blocked are mutually exclusive\n",
		},
		{
			name:       "two format flags are a usage error",
			args:       []string{"list", "--toon", "--json"},
			wantCode:   2,
			wantStderr: "Error: only one format flag (--toon, --pretty, --json) may be specified\n",
		},
		{
			name:       "an unknown show field points at show's help",
			args:       []string{"show", "tick-aaa111", "--field", "titel"},
			wantCode:   2,
			wantStderr: "Error: unknown field \"titel\" for \"show\"\nRun tick help show for usage.\n",
		},
		{
			name:       "an ID too short to name any task is a usage error",
			args:       []string{"show", "ti"},
			wantCode:   2,
			wantStderr: "Error: partial ID must be at least 3 hex characters\nGive at least 3 hex characters of the ID, as in tick-a3f.\n",
		},
		{
			name:       "a prefixed ID too short to name any task is a usage error",
			args:       []string{"show", "tick-zz"},
			wantCode:   2,
			wantStderr: "Error: partial ID must be at least 3 hex characters\nGive at least 3 hex characters of the ID, as in tick-a3f.\n",
		},
		{
			name:       "a show position below 1 is a usage error",
			args:       []string{"show", "tick-aaa111", "--field", "notes.0"},
			wantCode:   2,
			wantStderr: "Error: invalid notes position \"0\": must be an integer of 1 or more\nRun tick help show for usage.\n",
		},
		{
			name:       "an argument to a command that takes none is a usage error",
			args:       []string{"stats", "extra"},
			wantCode:   2,
			wantStderr: "Error: unexpected argument \"extra\" for \"stats\"\nRun tick help stats for usage.\n",
		},
		{
			name:       "an argument to init, which takes none, is a usage error",
			args:       []string{"init", "x"},
			wantCode:   2,
			wantStderr: "Error: unexpected argument \"x\" for \"init\"\nRun tick help init for usage.\n",
		},
		{
			name:       "an argument to a plain-text command that takes none is a usage error",
			args:       []string{"doctor", "x"},
			wantCode:   2,
			wantStderr: "Error: unexpected argument \"x\" for \"doctor\"\nRun tick help doctor for usage.\n",
		},
		{
			name:       "an argument to version, which takes none, is a usage error",
			args:       []string{"version", "x"},
			wantCode:   2,
			wantStderr: "Error: unexpected argument \"x\" for \"version\"\nRun tick help version for usage.\n",
		},
		{
			name:       "an argument after the marker to a command that takes none is a usage error",
			args:       []string{"rebuild", "--", "extra"},
			wantCode:   2,
			wantStderr: "Error: unexpected argument \"extra\" for \"rebuild\"\nRun tick help rebuild for usage.\n",
		},
		{
			name:       "a flag version doesn't take is a usage error",
			args:       []string{"version", "--bogus"},
			wantCode:   2,
			wantStderr: "Error: unknown flag \"--bogus\" for \"version\"\nRun tick help version for usage.\n",
		},
		{
			name:       "a flag help doesn't take is an unknown flag",
			args:       []string{"help", "--bogus"},
			wantCode:   2,
			wantStderr: "Error: unknown flag \"--bogus\" for \"help\"\nRun tick help help for usage.\n",
		},
		{
			name:       "text after the marker given to help is a command name, not a flag",
			args:       []string{"help", "--", "-x"},
			wantCode:   2,
			wantStderr: "Error: unknown command \"-x\"\nRun tick help for usage.\n",
		},
		{
			name:       "a well-formed ID no task has is a failure",
			args:       []string{"show", "tick-fff"},
			wantCode:   1,
			wantStderr: "Error: task \"tick-fff\" not found\n",
		},
		{
			name:       "a task that isn't there is a failure",
			args:       []string{"show", "tick-ccc333"},
			wantCode:   1,
			wantStderr: "Error: task \"tick-ccc333\" not found\n",
		},
		{
			name:       "a transition the status refuses is a failure",
			args:       []string{"start", "tick-bbb222"},
			wantCode:   1,
			wantStderr: "Error: cannot start task tick-bbb222 — status is 'done'\n",
		},
		{
			name:       "a done refused by the status reads as completing the task",
			args:       []string{"done", "tick-bbb222"},
			wantCode:   1,
			wantStderr: "Error: cannot complete task tick-bbb222 — status is 'done'\n",
		},
		{
			name:       "a position outside the task's section is a failure",
			args:       []string{"show", "tick-aaa111", "--field", "notes.1"},
			wantCode:   1,
			wantStderr: "Error: notes.1 out of range: task has 0 note(s)\n",
		},
		{
			name:       "a directory outside any project is a failure",
			project:    func(t *testing.T) string { return t.TempDir() },
			args:       []string{"list"},
			wantCode:   1,
			wantStderr: "Error: not a tick project (no .tick directory found)\n",
		},
		{
			name:       "doctor outside any project goes through the one renderer",
			project:    func(t *testing.T) string { return t.TempDir() },
			args:       []string{"doctor"},
			wantCode:   1,
			wantStderr: "Error: not a tick project (no .tick directory found)\n",
		},
		{
			name:       "a store that can't be read is a failure",
			project:    brokenProject,
			args:       []string{"list"},
			wantCode:   1,
			wantStderr: "Error: could not parse tasks.jsonl: line 1: invalid character 'o' in literal null (expecting 'u')\n",
		},
		{
			name:       "a declined removal fails having said so at the prompt",
			stdin:      "n\n",
			args:       []string{"remove", "tick-aaa111"},
			wantCode:   1,
			wantStderr: "Remove task tick-aaa111 \"Open\"? [y/N] Aborted.\n",
		},
		{
			name:       "a doctor report with errors fails having said so in its report",
			project:    brokenProject,
			args:       []string{"doctor"},
			wantCode:   1,
			wantStderr: "",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			project := tt.project
			if project == nil {
				project = errorKindsProject
			}
			dir := project(t)
			var stdout, stderr bytes.Buffer
			app := &App{
				Stdout: &stdout,
				Stderr: &stderr,
				Stdin:  strings.NewReader(tt.stdin),
				Getwd:  func() (string, error) { return dir, nil },
				Clock:  testClock,
				IsTTY:  true,
			}
			code := app.Run(append([]string{"tick"}, tt.args...))
			if code != tt.wantCode {
				t.Errorf("tick %s exit code = %d, want %d", strings.Join(tt.args, " "), code, tt.wantCode)
			}
			if stderr.String() != tt.wantStderr {
				t.Errorf("tick %s stderr = %q, want %q", strings.Join(tt.args, " "), stderr.String(), tt.wantStderr)
			}
		})
	}
}

func TestEmptyFlagValueFixes(t *testing.T) {
	tests := []struct {
		args       []string
		wantStderr string
	}{
		{[]string{"create", "T", "--type", ""}, "Error: --type cannot be empty\nOmit the flag to leave the type unset.\n"},
		{[]string{"create", "T", "--tags", ""}, "Error: --tags cannot be empty\nOmit the flag to leave tags unset.\n"},
		{[]string{"create", "T", "--refs", ""}, "Error: --refs cannot be empty\nOmit the flag to leave refs unset.\n"},
		{[]string{"update", "tick-aaa111", "--title", "  "}, "Error: title is required\nOmit the flag to keep the title.\n"},
		{[]string{"update", "tick-aaa111", "--description", ""}, "Error: --description cannot be empty\nUse --clear-description to remove the description.\n"},
		{[]string{"update", "tick-aaa111", "--type", ""}, "Error: --type cannot be empty\nUse --clear-type to remove the type.\n"},
		{[]string{"update", "tick-aaa111", "--tags", ""}, "Error: --tags cannot be empty\nUse --clear-tags to remove all tags.\n"},
		{[]string{"update", "tick-aaa111", "--refs", ""}, "Error: --refs cannot be empty\nUse --clear-refs to remove all refs.\n"},
	}
	for _, tt := range tests {
		t.Run(strings.Join(tt.args[:1], "")+" "+tt.args[len(tt.args)-2], func(t *testing.T) {
			_, stderr, code := runTick(t, errorKindsProject(t), tt.args...)
			if code != 2 {
				t.Errorf("tick %q exit code = %d, want 2", tt.args, code)
			}
			if stderr != tt.wantStderr {
				t.Errorf("tick %q stderr = %q, want %q", tt.args, stderr, tt.wantStderr)
			}
		})
	}
}

func TestCreateRefusesAnEmptyTitleOneWay(t *testing.T) {
	for _, title := range []string{"", "   "} {
		t.Run(fmt.Sprintf("title %q", title), func(t *testing.T) {
			_, stderr, code := runTick(t, errorKindsProject(t), "create", title)

			want := "Error: title is required\nUsage: tick create \"<title>\" [options]\n"
			if code != 2 {
				t.Errorf("tick create %q exit code = %d, want 2", title, code)
			}
			if stderr != want {
				t.Errorf("tick create %q stderr = %q, want %q", title, stderr, want)
			}
		})
	}
}

func TestEveryLookupReportsAMissingTaskOneWay(t *testing.T) {
	tests := []struct {
		name string
		args []string
		want string
	}{
		{"show", []string{"show", "tick-fff999"}, `task "tick-fff999" not found`},
		{"a transition", []string{"start", "tick-fff999"}, `task "tick-fff999" not found`},
		{"update", []string{"update", "tick-fff999", "--title", "z"}, `task "tick-fff999" not found`},
		{"update's --blocks", []string{"update", "tick-aaa111", "--blocks", "tick-fff999"}, `task "tick-fff999" not found`},
		{"dep add", []string{"dep", "add", "tick-aaa111", "tick-fff999"}, `task "tick-fff999" not found`},
		{"dep remove", []string{"dep", "remove", "tick-fff999", "tick-aaa111"}, `task "tick-fff999" not found`},
		{"dep tree", []string{"dep", "tree", "tick-fff999"}, `task "tick-fff999" not found`},
		{"note add", []string{"note", "add", "tick-fff999", "text"}, `task "tick-fff999" not found`},
		{"note remove", []string{"note", "remove", "tick-fff999", "1"}, `task "tick-fff999" not found`},
		{"remove", []string{"remove", "tick-fff999", "--force"}, `task "tick-fff999" not found`},
		{"create's --parent, resolved before the write", []string{"create", "T", "--parent", "tick-fff999"}, `task "tick-fff999" not found`},
		{"a partial ID", []string{"show", "fff"}, `task "fff" not found`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, stderr, code := runTick(t, errorKindsProject(t), tt.args...)

			if code != 1 {
				t.Errorf("tick %s exit code = %d, want 1", strings.Join(tt.args, " "), code)
			}
			if want := "Error: " + tt.want + "\n"; stderr != want {
				t.Errorf("tick %s stderr = %q, want %q", strings.Join(tt.args, " "), stderr, want)
			}
		})
	}
}

func TestArgumentLimitsMatchHelp(t *testing.T) {
	takesNothing := func(cmd *commandInfo) bool {
		return strings.TrimSuffix(cmd.Usage, " [flags]") == "tick "+cmd.Name
	}

	t.Run("every help entry whose usage takes nothing but flags is limited to no argument", func(t *testing.T) {
		for _, cmd := range commands {
			limit, limited := argumentLimits[cmd.Name]
			if takesNothing(&cmd) && (!limited || limit != 0) {
				t.Errorf("%q has usage %q but argumentLimits allows it arguments", cmd.Name, cmd.Usage)
			}
		}
	})

	t.Run("every command limited to no argument has a help entry whose usage takes nothing but flags", func(t *testing.T) {
		for name, limit := range argumentLimits {
			if limit != 0 {
				continue
			}
			cmd := findCommand(name)
			if cmd == nil {
				t.Errorf("argumentLimits holds %q, which has no help entry", name)
				continue
			}
			if !takesNothing(cmd) {
				t.Errorf("argumentLimits refuses %q any argument, but its usage %q takes some", name, cmd.Usage)
			}
		}
	})

	t.Run("every command argumentLimits holds is one Tick has", func(t *testing.T) {
		for name := range argumentLimits {
			if _, ok := commandFlags[name]; !ok && name != "version" {
				t.Errorf("argumentLimits holds %q, which commandFlags does not register", name)
			}
		}
	})
}

func TestExitCode(t *testing.T) {
	render := func(err error) (int, string) {
		var stderr bytes.Buffer
		app := &App{Stderr: &stderr}
		return app.exitCode(err), stderr.String()
	}

	tests := []struct {
		name       string
		err        error
		wantCode   int
		wantStderr string
	}{
		{"nil is success and prints nothing", nil, 0, ""},
		{"a plain error exits 1 with its line alone", errors.New("boom"), 1, "Error: boom\n"},
		{"a usage error exits 2", usage(errors.New("bad call")), 2, "Error: bad call\n"},
		{
			"a fix prints on the line after the error",
			withFix(errors.New("boom"), "Run tick rebuild."),
			1,
			"Error: boom\nRun tick rebuild.\n",
		},
		{
			"a wrapped usage error with a fix keeps both",
			fmt.Errorf("context: %w", usageWithFix(errors.New("bad call"), "Usage: tick show <id>")),
			2,
			"Error: context: bad call\nUsage: tick show <id>\n",
		},
		{"a failure already reported exits 1 and prints nothing", errAborted, 1, ""},
		{
			"task's too-short ID is a usage error with its fix",
			task.ErrIDTooShort,
			2,
			"Error: partial ID must be at least 3 hex characters\n" + shortIDFix + "\n",
		},
		{
			"task's changed removal prints running remove again as its fix",
			fmt.Errorf("context: %w", task.ErrRemovalChanged),
			1,
			"Error: context: the tasks to remove or update changed after confirmation\nRun tick remove again.\n",
		},
		{
			"task's refusal over a cancelled task prints its reopen as its fix",
			task.ValidateAddChild(&task.Task{ID: "tick-aaa111", Status: task.StatusCancelled}),
			1,
			"Error: cannot add child to cancelled task\nReopen tick-aaa111 first.\n",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			code, stderr := render(tt.err)
			if code != tt.wantCode {
				t.Errorf("exitCode(%v) = %d, want %d", tt.err, code, tt.wantCode)
			}
			if stderr != tt.wantStderr {
				t.Errorf("exitCode(%v) stderr = %q, want %q", tt.err, stderr, tt.wantStderr)
			}
		})
	}

	t.Run("a working directory doctor can't read goes through the one renderer", func(t *testing.T) {
		var stderr bytes.Buffer
		app := &App{
			Stdout: &bytes.Buffer{},
			Stderr: &stderr,
			Getwd:  func() (string, error) { return "", errors.New("gone") },
			Clock:  testClock,
		}
		code := app.Run([]string{"tick", "doctor"})
		if code != 1 {
			t.Errorf("exit code = %d, want 1", code)
		}
		if want := "Error: could not determine working directory: gone\n"; stderr.String() != want {
			t.Errorf("stderr = %q, want %q", stderr.String(), want)
		}
	})
}
