package cli

import (
	"sort"
	"strings"
	"testing"
)

func TestFlagValidationAllCommands(t *testing.T) {
	type commandTestCase struct {
		command   string
		validArgs []string // args containing all valid flags with values
		flagCount int      // expected number of flag entries in commandFlags
	}

	commandsWithFlags := []commandTestCase{
		{
			command: "create",
			validArgs: []string{
				"My Task",
				"--priority", "1",
				"--description", "desc",
				"--blocked-by", "tick-aaa111",
				"--blocks", "tick-bbb222",
				"--parent", "tick-ccc333",
				"--type", "bug",
				"--tags", "frontend,backend",
				"--refs", "https://example.com",
			},
			flagCount: 8,
		},
		{
			command: "update",
			validArgs: []string{
				"tick-abc123",
				"--title", "New Title",
				"--description", "new desc",
				"--priority", "3",
				"--parent", "tick-aaa111",
				"--clear-description",
				"--type", "feature",
				"--clear-type",
				"--tags", "api",
				"--clear-tags",
				"--refs", "https://example.com",
				"--clear-refs",
				"--blocks", "tick-bbb222",
			},
			flagCount: 12,
		},
		{
			command: "list",
			validArgs: []string{
				"--ready",
				"--blocked",
				"--status", "open",
				"--priority", "1",
				"--parent", "tick-aaa111",
				"--type", "bug",
				"--tag", "frontend",
				"--count", "10",
			},
			flagCount: 8,
		},
		{
			command: "ready",
			validArgs: []string{
				"--status", "open",
				"--priority", "1",
				"--parent", "tick-aaa111",
				"--type", "bug",
				"--tag", "frontend",
				"--count", "10",
			},
			flagCount: 6,
		},
		{
			command: "blocked",
			validArgs: []string{
				"--status", "open",
				"--priority", "1",
				"--parent", "tick-aaa111",
				"--type", "bug",
				"--tag", "frontend",
				"--count", "10",
			},
			flagCount: 6,
		},
		{
			command: "remove",
			validArgs: []string{
				"--force",
				"tick-abc123",
			},
			flagCount: 2,
		},
		{
			command: "show",
			validArgs: []string{
				"--field", "title",
				"--fields", "notes.2",
			},
			flagCount: 2,
		},
	}

	for _, tc := range commandsWithFlags {
		t.Run("it accepts all valid flags for "+tc.command, func(t *testing.T) {
			err := ValidateFlags(tc.command, tc.validArgs, commandFlags)
			if err != nil {
				t.Errorf("ValidateFlags(tc.command, tc.validArgs, commandFlags) error = %v, want nil for all valid flags on %s", err, tc.command)
			}
		})

		t.Run("it has correct flag count for "+tc.command, func(t *testing.T) {
			got := len(commandFlags[tc.command])
			if got != tc.flagCount {
				t.Errorf("commandFlags[%q] has %d flags, want %d", tc.command, got, tc.flagCount)
			}
		})

		t.Run("it rejects unknown flag for "+tc.command, func(t *testing.T) {
			err := ValidateFlags(tc.command, []string{"--unknown-flag"}, commandFlags)
			if err == nil {
				t.Fatalf(`ValidateFlags(tc.command, []string{"--unknown-flag"}, commandFlags) error = nil, want an error for --unknown-flag on %s`, tc.command)
			}
			want := `unknown flag "--unknown-flag" for "` + tc.command + `"`
			if err.Error() != want {
				t.Errorf(`ValidateFlags(tc.command, []string{"--unknown-flag"}, commandFlags) error = %q, want %q`, err.Error(), want)
			}
		})
	}

	// Commands with no flags — every unknown flag must be rejected.
	noFlagCommands := []string{
		"setup", "init", "agent", "start", "done", "cancel", "reopen",
		"dep add", "dep remove", "dep tree", "note add", "note remove",
		"stats", "doctor", "rebuild",
	}

	for _, cmd := range noFlagCommands {
		t.Run("it rejects unknown flag for "+cmd, func(t *testing.T) {
			err := ValidateFlags(cmd, []string{"--unknown"}, commandFlags)
			if err == nil {
				t.Fatalf(`ValidateFlags(cmd, []string{"--unknown"}, commandFlags) error = nil, want an error for --unknown on %s`, cmd)
			}
			want := `unknown flag "--unknown" for "` + cmd + `"`
			if err.Error() != want {
				t.Errorf(`ValidateFlags(cmd, []string{"--unknown"}, commandFlags) error = %q, want %q`, err.Error(), want)
			}
		})

		t.Run("it has zero flags for "+cmd, func(t *testing.T) {
			got := len(commandFlags[cmd])
			if got != 0 {
				t.Errorf("commandFlags[%q] has %d flags, want 0", cmd, got)
			}
		})
	}
}

func TestKnownCommand(t *testing.T) {
	flags := CommandFlags{"list": {}, "dep add": {}}
	for name, want := range map[string]bool{
		"list":    true,
		"dep":     true,
		"dep add": false,
		"de":      false,
		"lis":     false,
		"migrate": false,
	} {
		t.Run(name, func(t *testing.T) {
			if got := knownCommand(flags, name); got != want {
				t.Errorf("knownCommand(%q) = %v, want %v", name, got, want)
			}
		})
	}
}

func TestReadyRejectsReady(t *testing.T) {
	t.Run("ready rejects --ready", func(t *testing.T) {
		err := ValidateFlags("ready", []string{"--ready"}, commandFlags)
		if err == nil {
			t.Fatal(`ValidateFlags("ready", []string{"--ready"}, commandFlags) error = nil, want an error for --ready on ready command`)
		}
		want := `unknown flag "--ready" for "ready"`
		if err.Error() != want {
			t.Errorf(`ValidateFlags("ready", []string{"--ready"}, commandFlags) error = %q, want %q`, err.Error(), want)
		}
	})
}

func TestBlockedRejectsBlocked(t *testing.T) {
	t.Run("blocked rejects --blocked", func(t *testing.T) {
		err := ValidateFlags("blocked", []string{"--blocked"}, commandFlags)
		if err == nil {
			t.Fatal(`ValidateFlags("blocked", []string{"--blocked"}, commandFlags) error = nil, want an error for --blocked on blocked command`)
		}
		want := `unknown flag "--blocked" for "blocked"`
		if err.Error() != want {
			t.Errorf(`ValidateFlags("blocked", []string{"--blocked"}, commandFlags) error = %q, want %q`, err.Error(), want)
		}
	})
}

func TestGlobalFlagsAcceptedOnAnyCommand(t *testing.T) {
	globalFlags := []string{"--quiet", "-q", "--verbose", "-v", "--toon", "--pretty", "--json", "--help", "-h", "--version", "-V"}
	commands := []string{"create", "list", "show", "dep add", "dep remove", "dep tree", "update", "remove", "ready", "blocked", "start", "done", "cancel", "reopen", "init", "stats", "doctor", "rebuild", "note add", "note remove"}

	for _, cmd := range commands {
		for _, gf := range globalFlags {
			t.Run("global flag "+gf+" accepted on "+cmd, func(t *testing.T) {
				err := ValidateFlags(cmd, []string{gf}, commandFlags)
				if err != nil {
					t.Errorf("ValidateFlags(%s, [%s]) error = %v, want the global flag accepted", cmd, gf, err)
				}
			})
		}
	}
}

func TestGlobalFlagsMixedWithCommandFlags(t *testing.T) {
	t.Run("global flags mixed with command flags on create", func(t *testing.T) {
		args := []string{"--json", "title", "--priority", "1", "--verbose"}
		err := ValidateFlags("create", args, commandFlags)
		if err != nil {
			t.Errorf(`ValidateFlags("create", args, commandFlags) error = %v`, err)
		}
	})

	t.Run("global flags mixed with command flags on list", func(t *testing.T) {
		args := []string{"--pretty", "--status", "open", "--tag", "api", "-q"}
		err := ValidateFlags("list", args, commandFlags)
		if err != nil {
			t.Errorf(`ValidateFlags("list", args, commandFlags) error = %v`, err)
		}
	})

	t.Run("global flags mixed with command flags on update", func(t *testing.T) {
		args := []string{"--verbose", "tick-abc123", "--title", "New Title", "--json", "--clear-description"}
		err := ValidateFlags("update", args, commandFlags)
		if err != nil {
			t.Errorf(`ValidateFlags("update", args, commandFlags) error = %v`, err)
		}
	})
}

func TestValueTakingFlagSkipping(t *testing.T) {
	t.Run("value that looks like a flag is skipped", func(t *testing.T) {
		// --description takes a value; --not-a-flag should be treated as the value of --description
		err := ValidateFlags("create", []string{"--description", "--not-a-flag"}, commandFlags)
		if err != nil {
			t.Errorf("ValidateFlags(…) error = %v, want nil (--not-a-flag should be treated as value of --description)", err)
		}
	})

	t.Run("consecutive value-taking flags work correctly", func(t *testing.T) {
		args := []string{"--priority", "1", "--description", "desc", "--type", "bug"}
		err := ValidateFlags("create", args, commandFlags)
		if err != nil {
			t.Errorf(`ValidateFlags("create", args, commandFlags) error = %v, want nil for consecutive value-taking flags`, err)
		}
	})

	t.Run("value that looks like a known flag is skipped as value", func(t *testing.T) {
		// --description takes a value; even --priority (a known flag) in value position is consumed as value
		err := ValidateFlags("create", []string{"--description", "--priority"}, commandFlags)
		if err != nil {
			t.Errorf("ValidateFlags(…) error = %v, want nil (--priority consumed as value of --description)", err)
		}
	})

	t.Run("value that looks like a global flag is skipped as value", func(t *testing.T) {
		// --description takes a value; even --json (a global flag) in value position is consumed as value
		err := ValidateFlags("create", []string{"--description", "--json"}, commandFlags)
		if err != nil {
			t.Errorf("ValidateFlags(…) error = %v, want nil (--json consumed as value of --description)", err)
		}
	})

	t.Run("all value-taking flags on create skip their values", func(t *testing.T) {
		args := []string{
			"--priority", "--fake-value-1",
			"--description", "--fake-value-2",
			"--blocked-by", "--fake-value-3",
			"--blocks", "--fake-value-4",
			"--parent", "--fake-value-5",
			"--type", "--fake-value-6",
			"--tags", "--fake-value-7",
			"--refs", "--fake-value-8",
		}
		err := ValidateFlags("create", args, commandFlags)
		if err != nil {
			t.Errorf(`ValidateFlags("create", args, commandFlags) error = %v, want nil (all values should be skipped)`, err)
		}
	})

	t.Run("all value-taking flags on update skip their values", func(t *testing.T) {
		args := []string{
			"--title", "--fake-1",
			"--description", "--fake-2",
			"--priority", "--fake-3",
			"--parent", "--fake-4",
			"--type", "--fake-5",
			"--tags", "--fake-6",
			"--refs", "--fake-7",
			"--blocks", "--fake-8",
		}
		err := ValidateFlags("update", args, commandFlags)
		if err != nil {
			t.Errorf(`ValidateFlags("update", args, commandFlags) error = %v, want nil (all values should be skipped)`, err)
		}
	})

	t.Run("boolean flags on update do not consume next arg", func(t *testing.T) {
		// --clear-description is boolean; --unknown should be checked as a flag
		err := ValidateFlags("update", []string{"--clear-description", "--unknown"}, commandFlags)
		if err == nil {
			t.Fatal("ValidateFlags(…) error = nil, want an error for --unknown after boolean --clear-description")
		}
		if want := "unknown flag \"--unknown\" for \"update\""; err.Error() != want {
			t.Errorf(`ValidateFlags("update", []string{"--clear-description", "--unknown"}, commandFlags) error = %q, want %q`, err, want)
		}
	})
}

func TestCommandFlagsMatchHelp(t *testing.T) {
	for cmdName, cmdFlags := range commandFlags {
		// Skip two-level commands (e.g. "dep add") — help groups them under parent.
		if strings.Contains(cmdName, " ") {
			continue
		}

		info := findCommand(cmdName)
		if info == nil {
			// Some commandFlags entries (like "ready", "blocked") are aliases
			// derived from "list" and may not have their own help entry — skip
			// if findCommand returns nil only when the help registry legitimately
			// omits them. But ready/blocked DO have help entries, so flag this.
			t.Errorf("commandFlags has %q but findCommand returned nil", cmdName)
			continue
		}

		// Extract long flag names from commandFlags (skip short flags like "-f").
		flagsFromRegistry := make(map[string]bool)
		for flag := range cmdFlags {
			if strings.HasPrefix(flag, "--") {
				flagsFromRegistry[flag] = true
			}
		}

		// Extract long flag names from help's flagInfo entries.
		// Name field may be "--force, -f" — split on ", " and keep long forms.
		flagsFromHelp := make(map[string]bool)
		for _, fi := range info.Flags {
			parts := strings.SplitSeq(fi.Name, ", ")
			for p := range parts {
				if strings.HasPrefix(p, "--") {
					flagsFromHelp[p] = true
				}
			}
		}

		// Check: every long flag in commandFlags appears in help.
		t.Run("it has all commandFlags long flags in help for "+cmdName, func(t *testing.T) {
			var missing []string
			for flag := range flagsFromRegistry {
				if !flagsFromHelp[flag] {
					missing = append(missing, flag)
				}
			}
			if len(missing) > 0 {
				sort.Strings(missing)
				t.Errorf("flags in commandFlags[%q] but missing from help: %v", cmdName, missing)
			}
		})

		// Check reverse: every long flag in help appears in commandFlags.
		t.Run("it has all help flags in commandFlags for "+cmdName, func(t *testing.T) {
			var missing []string
			for flag := range flagsFromHelp {
				if !flagsFromRegistry[flag] {
					missing = append(missing, flag)
				}
			}
			if len(missing) > 0 {
				sort.Strings(missing)
				t.Errorf("flags in help for %q but missing from commandFlags: %v", cmdName, missing)
			}
		})
	}
}

func TestFlagScanLimit(t *testing.T) {
	t.Run("it stops inspecting note add after the task id", func(t *testing.T) {
		err := ValidateFlags("note add", []string{"tick-aaa111", "--bogus", "- text"}, commandFlags)
		if err != nil {
			t.Errorf("ValidateFlags(…) error = %v, want nil for flag-shaped note text", err)
		}
	})

	t.Run("it still inspects the first note add argument", func(t *testing.T) {
		err := ValidateFlags("note add", []string{"--bogus", "tick-aaa111"}, commandFlags)
		if err == nil {
			t.Fatal("ValidateFlags(…) error = nil, want an error for --bogus in first position on note add")
		}
	})

	t.Run("it applies the scan limit to note add alone", func(t *testing.T) {
		if len(flagScanLimit) != 1 {
			t.Fatalf("flagScanLimit has %d entries, want 1", len(flagScanLimit))
		}
		for command := range commandFlags {
			if command == "note add" {
				continue
			}
			err := ValidateFlags(command, []string{"positional", "--bogus"}, commandFlags)
			if err == nil {
				t.Errorf("ValidateFlags(…) error = nil, want an error for --bogus in second position on %q", command)
			}
		}
	})
}
