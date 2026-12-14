package cli

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"
)

func TestHelp(t *testing.T) {
	t.Run("tick help shows all commands", func(t *testing.T) {
		stdout, _, code := runTick(t, t.TempDir(), "help")
		if code != 0 {
			t.Fatalf("tick help exit code = %d, want 0", code)
		}
		for _, name := range []string{
			"setup", "init", "agent", "create", "list", "show", "update",
			"start", "done", "cancel", "reopen", "remove",
			"dep", "ready", "blocked", "stats", "rebuild",
			"doctor", "help",
		} {
			if !strings.Contains(stdout, name) {
				t.Errorf("stdout missing command %q", name)
			}
		}
	})

	t.Run("tick help shows global flags", func(t *testing.T) {
		stdout, _, code := runTick(t, t.TempDir(), "help")
		if code != 0 {
			t.Fatalf("tick help exit code = %d, want 0", code)
		}
		for _, flag := range []string{"--help", "--quiet", "--verbose", "--toon", "--pretty", "--json", "--version"} {
			if !strings.Contains(stdout, flag) {
				t.Errorf("stdout missing global flag %q", flag)
			}
		}
	})

	t.Run("tick --help lists --help and --version global flags", func(t *testing.T) {
		stdout, _, code := runTick(t, t.TempDir(), "--help")
		if code != 0 {
			t.Fatalf("tick --help exit code = %d, want 0", code)
		}
		for _, flag := range []string{"--help", "--version"} {
			if !strings.Contains(stdout, flag) {
				t.Errorf("--help output missing global flag %q", flag)
			}
		}
	})

	t.Run("tick --help matches tick help", func(t *testing.T) {
		helpOut, _, helpCode := runTick(t, t.TempDir(), "help")
		flagOut, _, flagCode := runTick(t, t.TempDir(), "--help")
		if helpCode != flagCode {
			t.Errorf("exit codes differ: help=%d, --help=%d", helpCode, flagCode)
		}
		if helpOut != flagOut {
			t.Errorf("--help output differs from help output")
		}
	})

	t.Run("tick -h matches tick help", func(t *testing.T) {
		helpOut, _, helpCode := runTick(t, t.TempDir(), "help")
		flagOut, _, flagCode := runTick(t, t.TempDir(), "-h")
		if helpCode != flagCode {
			t.Errorf("exit codes differ: help=%d, -h=%d", helpCode, flagCode)
		}
		if helpOut != flagOut {
			t.Errorf("-h output differs from help output")
		}
	})

	t.Run("tick with no args shows help", func(t *testing.T) {
		stdout, _, code := runTick(t, t.TempDir())
		if code != 0 {
			t.Fatalf("tick with no arguments exit code = %d, want 0", code)
		}
		if !strings.Contains(stdout, "Commands:") {
			t.Error("no-args output missing 'Commands:'")
		}
	})

	t.Run("tick help create shows flags", func(t *testing.T) {
		stdout, _, code := runTick(t, t.TempDir(), "help", "create")
		if code != 0 {
			t.Fatalf("tick help create exit code = %d, want 0", code)
		}
		for _, flag := range []string{"--priority", "--description", "--parent", "--blocked-by", "--blocks"} {
			if !strings.Contains(stdout, flag) {
				t.Errorf("stdout missing flag %q", flag)
			}
		}
	})

	t.Run("tick help list shows flags", func(t *testing.T) {
		stdout, _, code := runTick(t, t.TempDir(), "help", "list")
		if code != 0 {
			t.Fatalf("tick help list exit code = %d, want 0", code)
		}
		for _, flag := range []string{"--status", "--priority", "--ready", "--blocked", "--parent"} {
			if !strings.Contains(stdout, flag) {
				t.Errorf("stdout missing flag %q", flag)
			}
		}
	})

	t.Run("tick help create spells the priority range, default and type set", func(t *testing.T) {
		stdout, _, code := runTick(t, t.TempDir(), "help", "create")
		want := `Usage: tick create <title> [flags]

Creates a new task with the given title. A unique ID is generated
automatically. Priority defaults to 2 (medium).
If the parent task is done, it is automatically reopened.
Put -- before a title that begins with a dash; everything after
-- is text.

Flags:
  --priority <0-4>                 Task priority (default: 2)
  --description <text>             Task description
  --type <bug|feature|task|chore>  Task type
  --tags <tag,...>                 Comma-separated tags (kebab-case)
  --refs <ref,...>                 Comma-separated external references
  --parent <id>                    Parent task ID (creates a subtask)
  --blocked-by <id,...>            Task IDs this is blocked by
  --blocks <id,...>                Task IDs this blocks
`
		if code != 0 || stdout != want {
			t.Errorf("tick help create = %d, %q; want 0, %q", code, stdout, want)
		}
	})

	t.Run("tick help list spells the status set, priority range and type set", func(t *testing.T) {
		stdout, _, code := runTick(t, t.TempDir(), "help", "list")
		want := `Usage: tick list [flags]

Lists tasks with optional filtering by status, priority, parent,
or dependency state. --ready and --blocked are mutually exclusive.

Flags:
  --status <open|in_progress|done|cancelled>  Filter by status
  --priority <0-4>                            Filter by priority
  --type <bug|feature|task|chore>             Filter by type
  --tag <tag,...>                             Filter by tag (AND within flag, OR across flags)
  --parent <id>                               Filter by parent task
  --ready                                     Show only ready tasks (no blockers, children, or blocked ancestor)
  --blocked                                   Show only blocked tasks
  --count <n>                                 Limit results to N tasks
`
		if code != 0 || stdout != want {
			t.Errorf("tick help list = %d, %q; want 0, %q", code, stdout, want)
		}
	})

	t.Run("tick help dep shows subcommands", func(t *testing.T) {
		stdout, _, code := runTick(t, t.TempDir(), "help", "dep")
		if code != 0 {
			t.Fatalf("tick help dep exit code = %d, want 0", code)
		}
		if !strings.Contains(stdout, "add") {
			t.Error("stdout missing 'add'")
		}
		if !strings.Contains(stdout, "remove") {
			t.Error("stdout missing 'remove'")
		}
	})

	t.Run("it gives each sub-command of dep and note a usage line of its own", func(t *testing.T) {
		for command, want := range map[string]string{
			"dep": "Usage: tick dep add <id> <blocked-by-id>\n" +
				"       tick dep remove <id> <blocked-by-id>\n" +
				"       tick dep tree [<id>]\n\n",
			"note": "Usage: tick note add <id> <text>\n" +
				"       tick note remove <id> <index>\n\n",
		} {
			t.Run(command, func(t *testing.T) {
				stdout, _, code := runTick(t, t.TempDir(), "help", command)
				if code != 0 {
					t.Fatalf("tick help %s exit code = %d, want 0", command, code)
				}
				if !strings.HasPrefix(stdout, want) {
					t.Errorf("tick help %s stdout = %q, want it to begin %q", command, stdout, want)
				}
			})
		}
	})

	t.Run("it gives a usage error the usage help gives", func(t *testing.T) {
		depAdd, depRemove, depTree := "tick dep add <id> <blocked-by-id>", "tick dep remove <id> <blocked-by-id>", "tick dep tree [<id>]"
		noteAdd, noteRemove := "tick note add <id> <text>", "tick note remove <id> <index>"
		for _, tc := range []struct {
			args []string
			help string
			want []string
		}{
			{[]string{"dep"}, "dep", []string{depAdd, depRemove, depTree}},
			{[]string{"dep", "add"}, "dep", []string{depAdd}},
			{[]string{"dep", "remove", "tick-aaa111"}, "dep", []string{depRemove}},
			{[]string{"note"}, "note", []string{noteAdd, noteRemove}},
			{[]string{"note", "add"}, "note", []string{noteAdd}},
			{[]string{"note", "remove", "tick-aaa111"}, "note", []string{noteRemove}},
			{[]string{"create"}, "create", []string{"tick create <title> [flags]"}},
			{[]string{"show"}, "show", []string{"tick show <id> [flags]"}},
			{[]string{"update"}, "update", []string{"tick update <id> [flags]"}},
			{[]string{"note", "remove"}, "note", []string{noteRemove}},
			{[]string{"dep", "bogus"}, "dep", []string{depAdd, depRemove, depTree}},
			{[]string{"note", "bogus"}, "note", []string{noteAdd, noteRemove}},
			{[]string{"start"}, "start", []string{"tick start <id>"}},
			{[]string{"done"}, "done", []string{"tick done <id>"}},
			{[]string{"cancel"}, "cancel", []string{"tick cancel <id>"}},
			{[]string{"reopen"}, "reopen", []string{"tick reopen <id>"}},
			{[]string{"remove"}, "remove", []string{"tick remove <id> [<id>...] [flags]"}},
		} {
			t.Run(strings.Join(tc.args, " "), func(t *testing.T) {
				_, stderr, _ := runTick(t, t.TempDir(), tc.args...)
				if wantFix := "Usage: " + strings.Join(tc.want, "\n       ") + "\n"; !strings.HasSuffix(stderr, wantFix) {
					t.Errorf("tick %v stderr = %q, want it to end with %q", tc.args, stderr, wantFix)
				}
				helpOut := runTickOK(t, t.TempDir(), "help", tc.help)
				for _, line := range tc.want {
					if !strings.Contains(helpOut, line+"\n") {
						t.Errorf("tick help %s = %q, want it to give the usage line %q", tc.help, helpOut, line)
					}
				}
			})
		}
	})

	t.Run("it runs exactly the sub-commands help lists for dep and note", func(t *testing.T) {
		for parent, runners := range map[string]map[string]func(context.Context, Input) error{"dep": depRunners, "note": noteRunners} {
			var listed []string
			for _, sub := range subcommands[parent] {
				listed = append(listed, sub.name)
			}
			if run := slices.Sorted(maps.Keys(runners)); !slices.Equal(run, slices.Sorted(slices.Values(listed))) {
				t.Errorf("%s runs %v, want the sub-commands help lists, %v", parent, run, listed)
			}
		}
	})

	t.Run("it points at help for a command help has no usage of", func(t *testing.T) {
		for _, command := range []string{"bogus", "dep bogus"} {
			if got, want := usageFix(command), helpFix(command); got != want {
				t.Errorf("usageFix(%q) = %q, want %q", command, got, want)
			}
		}
	})

	t.Run("tick help names no migrate command", func(t *testing.T) {
		for _, args := range [][]string{{"help"}, {"help", "--all"}} {
			t.Run(strings.Join(args, " "), func(t *testing.T) {
				stdout, _, code := runTick(t, t.TempDir(), args...)
				if code != 0 {
					t.Fatalf("tick %v exit code = %d, want 0", args, code)
				}
				if strings.Contains(stdout, "migrate") {
					t.Errorf("tick %v names migrate:\n%s", args, stdout)
				}
			})
		}

		_, stderr, code := runTick(t, t.TempDir(), "help", "migrate")
		if want := "Error: unknown command \"migrate\"\nRun tick help for usage.\n"; code != 2 || stderr != want {
			t.Errorf("tick help migrate = %d, stderr %q; want 2 and %q", code, stderr, want)
		}
	})

	t.Run("tick help unknown errors", func(t *testing.T) {
		_, stderr, code := runTick(t, t.TempDir(), "help", "bogus")
		if code != 2 {
			t.Fatalf("tick help bogus exit code = %d, want 2", code)
		}
		if want := "Error: unknown command \"bogus\"\nRun tick help for usage.\n"; stderr != want {
			t.Errorf("tick help bogus stderr = %q, want %q", stderr, want)
		}
	})

	t.Run("tick create --help shows create help", func(t *testing.T) {
		helpOut, _, _ := runTick(t, t.TempDir(), "help", "create")
		flagOut, _, code := runTick(t, t.TempDir(), "create", "--help")
		if code != 0 {
			t.Fatalf("tick create --help exit code = %d, want 0", code)
		}
		if helpOut != flagOut {
			t.Error("create --help output differs from help create output")
		}
	})

	t.Run("tick create -h shows create help", func(t *testing.T) {
		helpOut, _, _ := runTick(t, t.TempDir(), "help", "create")
		flagOut, _, code := runTick(t, t.TempDir(), "create", "-h")
		if code != 0 {
			t.Fatalf("tick create -h exit code = %d, want 0", code)
		}
		if helpOut != flagOut {
			t.Error("create -h output differs from help create output")
		}
	})

	t.Run("help exists for every registered command", func(t *testing.T) {
		for _, cmd := range commands {
			t.Run(cmd.Name, func(t *testing.T) {
				stdout, _, code := runTick(t, t.TempDir(), "help", cmd.Name)
				if code != 0 {
					t.Fatalf("tick help %s exit code = %d, want 0", cmd.Name, code)
				}
				if stdout == "" {
					t.Error("stdout is empty")
				}
			})
		}
	})

	t.Run("tick help --all shows all commands with flags", func(t *testing.T) {
		stdout, _, code := runTick(t, t.TempDir(), "help", "--all")
		if code != 0 {
			t.Fatalf("tick help --all exit code = %d, want 0", code)
		}
		// Every command's usage line should appear.
		for _, cmd := range commands {
			if !strings.Contains(stdout, cmd.Usage) {
				t.Errorf("--all output missing usage for %q", cmd.Name)
			}
		}
		// Spot-check flags from different commands appear.
		for _, flag := range []string{"--priority", "--status", "--force", "--field"} {
			if !strings.Contains(stdout, flag) {
				t.Errorf("--all output missing flag %q", flag)
			}
		}
	})

	t.Run("tick help --all includes global flags", func(t *testing.T) {
		stdout, _, code := runTick(t, t.TempDir(), "help", "--all")
		if code != 0 {
			t.Fatalf("tick help --all exit code = %d, want 0", code)
		}
		for _, flag := range []string{"--quiet", "--verbose", "--toon", "--pretty", "--json", "--help", "--version"} {
			if !strings.Contains(stdout, flag) {
				t.Errorf("--all output missing global flag %q", flag)
			}
		}
	})

	t.Run("tick help --all is more compact than concatenated per-command help", func(t *testing.T) {
		allOut, _, _ := runTick(t, t.TempDir(), "help", "--all")
		// --all should not contain the verbose "Usage:" prefix per command
		// that commandHelp uses, instead it uses the bare usage line.
		if strings.Contains(allOut, "Usage: tick") {
			// The top-level "Usage:" header should not appear in --all output.
			t.Errorf("allOut = %q, want --all to use compact format without 'Usage:' prefix", allOut)
		}
	})

	t.Run("help output goes to stdout not stderr", func(t *testing.T) {
		_, stderr, code := runTick(t, t.TempDir(), "help")
		if code != 0 {
			t.Fatalf("tick help exit code = %d, want 0", code)
		}
		if stderr != "" {
			t.Errorf("tick help stderr = %q, want it to be empty", stderr)
		}
	})

	t.Run("tick help remove shows flags", func(t *testing.T) {
		stdout, _, code := runTick(t, t.TempDir(), "help", "remove")
		if code != 0 {
			t.Fatalf("tick help remove exit code = %d, want 0", code)
		}
		if !strings.Contains(stdout, "--force") {
			t.Error("stdout missing --force flag")
		}
		if !strings.Contains(stdout, "-f") {
			t.Error("stdout missing -f short flag")
		}
	})

	t.Run("tick help remove mentions cascade", func(t *testing.T) {
		stdout, _, code := runTick(t, t.TempDir(), "help", "remove")
		if code != 0 {
			t.Fatalf("tick help remove exit code = %d, want 0", code)
		}
		if !strings.Contains(stdout, "descendant") {
			t.Error("stdout missing cascade/descendants mention")
		}
	})

	t.Run("tick help remove mentions git recovery", func(t *testing.T) {
		stdout, _, code := runTick(t, t.TempDir(), "help", "remove")
		if code != 0 {
			t.Fatalf("tick help remove exit code = %d, want 0", code)
		}
		if !strings.Contains(stdout, "Git") {
			t.Error("stdout missing Git recovery mention")
		}
	})
}

// helpFlagBlock returns the flag lines of a per-command help output.
func helpFlagBlock(t *testing.T, out string) string {
	t.Helper()
	_, block, found := strings.Cut(out, "Flags:\n")
	if !found {
		t.Fatalf("help output has no Flags section:\n%s", out)
	}
	return block
}

// flagLabels returns the rendered label for each flag, in registry order.
func flagLabels(flags []flagInfo) []string {
	labels := make([]string, len(flags))
	for i, f := range flags {
		labels[i] = f.Name
		if f.Arg != "" {
			labels[i] += " " + f.Arg
		}
	}
	return labels
}

func TestHelpFlagColumn(t *testing.T) {
	t.Run("it separates every flag label from its description", func(t *testing.T) {
		for _, cmd := range commands {
			if len(cmd.Flags) == 0 {
				continue
			}
			stdout, _, code := runTick(t, t.TempDir(), "help", cmd.Name)
			if code != 0 {
				t.Fatalf("%s: exit code = %d, want 0", cmd.Name, code)
			}
			lines := strings.Split(strings.TrimSuffix(helpFlagBlock(t, stdout), "\n"), "\n")
			if len(lines) != len(cmd.Flags) {
				t.Fatalf("%s: got %d flag lines, want %d", cmd.Name, len(lines), len(cmd.Flags))
			}
			for i, label := range flagLabels(cmd.Flags) {
				rest, ok := strings.CutPrefix(lines[i], "  "+label)
				if !ok {
					t.Errorf("%s: flag line %q does not start with label %q", cmd.Name, lines[i], label)
					continue
				}
				if !strings.HasPrefix(rest, "  ") {
					t.Errorf("%s: flag %q has no two-space gap before its description: %q", cmd.Name, label, lines[i])
				}
				if strings.TrimLeft(rest, " ") != cmd.Flags[i].Desc {
					t.Errorf("%s: flag %q description = %q, want %q", cmd.Name, label, strings.TrimLeft(rest, " "), cmd.Flags[i].Desc)
				}
			}
		}
	})

	t.Run("it prints the show field flag with its description in its own column", func(t *testing.T) {
		want := "  --field, --fields <name,...>  Select fields by name; a section may be narrowed with .N (e.g. notes.2)\n"
		stdout, _, code := runTick(t, t.TempDir(), "help", "show")
		if code != 0 {
			t.Fatalf("tick help show exit code = %d, want 0", code)
		}
		if !strings.Contains(stdout, want) {
			t.Errorf("tick help show missing line %q, got:\n%s", want, stdout)
		}
		allOut, _, allCode := runTick(t, t.TempDir(), "help", "--all")
		if allCode != 0 {
			t.Fatalf("--all exit code = %d, want 0", allCode)
		}
		if !strings.Contains(allOut, want) {
			t.Errorf("tick help --all missing line %q", want)
		}
	})

	t.Run("it renders the same flag block in --all as in per-command help", func(t *testing.T) {
		allOut, _, code := runTick(t, t.TempDir(), "help", "--all")
		if code != 0 {
			t.Fatalf("--all exit code = %d, want 0", code)
		}
		for _, cmd := range commands {
			if len(cmd.Flags) == 0 {
				continue
			}
			stdout, _, cmdCode := runTick(t, t.TempDir(), "help", cmd.Name)
			if cmdCode != 0 {
				t.Fatalf("%s: exit code = %d, want 0", cmd.Name, cmdCode)
			}
			block := helpFlagBlock(t, stdout)
			if !strings.Contains(allOut, block) {
				t.Errorf("%s: --all flag block differs from per-command block:\n%s", cmd.Name, block)
			}
		}
	})

	t.Run("it sizes the column to the widest label in the command's flag set", func(t *testing.T) {
		for _, tc := range []struct {
			command string
			width   int
		}{
			{"create", 33},
			{"remove", 13},
		} {
			t.Run(tc.command, func(t *testing.T) {
				stdout, _, code := runTick(t, t.TempDir(), "help", tc.command)
				if code != 0 {
					t.Fatalf("%s: exit code = %d, want 0", tc.command, code)
				}
				cmd := findCommand(tc.command)
				labels := flagLabels(cmd.Flags)
				for i, f := range cmd.Flags {
					want := fmt.Sprintf("  %-*s%s\n", tc.width, labels[i], f.Desc)
					if !strings.Contains(stdout, want) {
						t.Errorf("%s: missing line %q, got:\n%s", tc.command, want, stdout)
					}
				}
			})
		}
	})

	t.Run("it prints no flags section for a command with no flags", func(t *testing.T) {
		stdout, _, code := runTick(t, t.TempDir(), "help", "init")
		if code != 0 {
			t.Fatalf("tick help init exit code = %d, want 0", code)
		}
		if strings.Contains(stdout, "Flags:") {
			t.Errorf("tick help init =\n%s\nwant it to print no Flags section", stdout)
		}
	})
}

// globalFlagLabels returns the labels listed in `tick help`'s Global flags
// block, each the text before its description column.
func globalFlagLabels(t *testing.T) []string {
	t.Helper()
	stdout, _, code := runTick(t, t.TempDir(), "help")
	if code != 0 {
		t.Fatalf("tick help exit code = %d, want 0", code)
	}
	_, after, ok := strings.Cut(stdout, "Global flags:\n")
	if !ok {
		t.Fatal("tick help prints no Global flags block")
	}
	block, _, _ := strings.Cut(after, "\n\n")

	var labels []string
	for line := range strings.SplitSeq(block, "\n") {
		label, _, ok := strings.Cut(strings.TrimSpace(line), "  ")
		if !ok {
			t.Fatalf("global flag line %q separates no label from its description", line)
		}
		labels = append(labels, label)
	}
	return labels
}

// allHelpGlobalFlagTokens returns the space-separated tokens of `tick help
// --all`'s Global flags line.
func allHelpGlobalFlagTokens(t *testing.T) []string {
	t.Helper()
	stdout, _, code := runTick(t, t.TempDir(), "help", "--all")
	if code != 0 {
		t.Fatalf("tick help --all exit code = %d, want 0", code)
	}
	line, _, _ := strings.Cut(stdout, "\n")
	rest, ok := strings.CutPrefix(line, "Global flags: ")
	if !ok {
		t.Fatalf("tick help --all starts with %q, want a Global flags line", line)
	}
	return strings.Fields(rest)
}

// longFlagsIn returns the long flag names a help label or token spells,
// splitting the alternative spellings help writes as "--force, -f" or
// "--force/-f".
func longFlagsIn(spelling string) []string {
	var names []string
	for part := range strings.FieldsFuncSeq(spelling, func(r rune) bool { return r == ',' || r == '/' || r == ' ' }) {
		if strings.HasPrefix(part, "--") {
			names = append(names, part)
		}
	}
	return names
}

// commandHelpDescription returns the prose a command's help prints above its
// Flags block.
func commandHelpDescription(t *testing.T, command string) string {
	t.Helper()
	stdout, _, code := runTick(t, t.TempDir(), "help", command)
	if code != 0 {
		t.Fatalf("tick help %s exit code = %d, want 0", command, code)
	}
	description, _, _ := strings.Cut(stdout, "\nFlags:")
	return description
}

func TestHelpDocumentsEndOfFlagsMarker(t *testing.T) {
	t.Run("it names the end-of-flags marker in top level help", func(t *testing.T) {
		if labels := globalFlagLabels(t); !slices.Contains(labels, endOfFlagsMarker) {
			t.Errorf("tick help global flags are %v, want one labelled %q", labels, endOfFlagsMarker)
		}
	})

	t.Run("it names the end-of-flags marker in the all-commands help", func(t *testing.T) {
		if tokens := allHelpGlobalFlagTokens(t); !slices.Contains(tokens, endOfFlagsMarker) {
			t.Errorf("tick help --all global flags are %v, want one reading %q", tokens, endOfFlagsMarker)
		}
	})

	t.Run("it keeps the two global flag lists in agreement", func(t *testing.T) {
		listed := make(map[string]bool)
		for _, token := range allHelpGlobalFlagTokens(t) {
			for _, name := range longFlagsIn(token) {
				listed[name] = true
			}
		}
		for _, label := range globalFlagLabels(t) {
			for _, name := range longFlagsIn(label) {
				if !listed[name] {
					t.Errorf("tick help lists global flag %q, which tick help --all omits", name)
				}
			}
		}
	})

	for _, command := range []string{"create", "note"} {
		t.Run("it documents the marker in "+command+" help", func(t *testing.T) {
			description := commandHelpDescription(t, command)
			if !strings.Contains(description, endOfFlagsMarker+" ") {
				t.Errorf("tick help %s does not name %q as the end-of-flags marker:\n%s", command, endOfFlagsMarker, description)
			}
		})
	}

	t.Run("it registers no flag for the marker", func(t *testing.T) {
		for command, flags := range commandFlags {
			if _, ok := flags[endOfFlagsMarker]; ok {
				t.Errorf("commandFlags[%q] registers %q as a flag", command, endOfFlagsMarker)
			}
		}
		for _, cmd := range commands {
			for _, f := range cmd.Flags {
				if slices.Contains(longFlagsIn(f.Name), endOfFlagsMarker) {
					t.Errorf("help for %q lists %q in its Flags block", cmd.Name, endOfFlagsMarker)
				}
			}
		}
	})
}

func TestHelpSetupAndAgent(t *testing.T) {
	t.Run("it lists setup and agent in the root help with their summaries", func(t *testing.T) {
		stdout, _, code := runTick(t, t.TempDir(), "help")
		if code != 0 {
			t.Fatalf("tick help exit code = %d, want 0", code)
		}
		for _, name := range []string{"setup", "agent"} {
			t.Run(name, func(t *testing.T) {
				row := fmt.Sprintf("  %-14s%s\n", name, findCommand(name).Summary)
				if !strings.Contains(stdout, row) {
					t.Errorf("root help missing command row %q", row)
				}
			})
		}
	})

	t.Run("it points agents to tick agent near the top of the root help", func(t *testing.T) {
		for name, args := range map[string][]string{"tick help": {"help"}, "tick": nil} {
			t.Run(name, func(t *testing.T) {
				stdout, _, code := runTick(t, t.TempDir(), args...)
				if code != 0 {
					t.Fatalf("tick %s exit code = %d, want 0", strings.Join(args, " "), code)
				}
				lines := strings.Split(stdout, "\n")
				want := "Claude and other agents: run tick agent to learn how Tick works."
				if len(lines) < 3 || lines[2] != want {
					t.Errorf("root help's third line = %q, want %q", lines[min(2, len(lines)-1)], want)
				}
			})
		}
	})

	t.Run("it prints detailed help for setup and agent", func(t *testing.T) {
		for _, name := range []string{"setup", "agent"} {
			t.Run(name, func(t *testing.T) {
				stdout, stderr, code := runTick(t, t.TempDir(), "help", name)
				if code != 0 {
					t.Fatalf("tick help %s exit code = %d, want 0; stderr = %q", name, code, stderr)
				}
				cmd := findCommand(name)
				want := "Usage: tick " + name + "\n\n" + cmd.Description + "\n"
				if stdout != want {
					t.Errorf("tick help %s = %q, want %q", name, stdout, want)
				}
			})
		}
	})
}
