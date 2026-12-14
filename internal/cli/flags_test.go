package cli

import (
	"bytes"
	"slices"
	"strings"
	"testing"
)

func TestValidateFlags(t *testing.T) {
	t.Run("it returns nil for args with no flags", func(t *testing.T) {
		err := ValidateFlags("create", []string{"My Task Title"}, commandFlags)
		if err != nil {
			t.Errorf("expected nil, got %v", err)
		}
	})

	t.Run("it returns nil for args with known command flags", func(t *testing.T) {
		err := ValidateFlags("create", []string{"My Task", "--priority", "3", "--description", "desc"}, commandFlags)
		if err != nil {
			t.Errorf("expected nil, got %v", err)
		}
	})

	t.Run("it returns error for unknown flag on dep add (bug repro)", func(t *testing.T) {
		err := ValidateFlags("dep add", []string{"tick-aaa", "--blocks", "tick-bbb"}, commandFlags)
		if err == nil {
			t.Fatal("expected error, got nil")
		}
		assertUsageError(t, err, `unknown flag "--blocks" for "dep add"`, "Run tick help dep for usage.")
	})

	t.Run("it accepts -f on remove", func(t *testing.T) {
		err := ValidateFlags("remove", []string{"-f", "tick-abc123"}, commandFlags)
		if err != nil {
			t.Errorf("expected nil for -f on remove, got %v", err)
		}
	})
}

func TestHelpCommand(t *testing.T) {
	t.Run("it returns command itself for single-word command", func(t *testing.T) {
		got := helpCommand("list")
		if got != "list" {
			t.Errorf("helpCommand(%q) = %q, want %q", "list", got, "list")
		}
	})

	t.Run("it returns parent for two-level command", func(t *testing.T) {
		got := helpCommand("dep add")
		if got != "dep" {
			t.Errorf("helpCommand(%q) = %q, want %q", "dep add", got, "dep")
		}
	})
}

func TestFlagValidationWiring(t *testing.T) {
	t.Run("it rejects unknown flag before subcommand", func(t *testing.T) {
		dir := t.TempDir()
		var stdout, stderr bytes.Buffer
		app := &App{
			Stdout: &stdout,
			Stderr: &stderr,
			Getwd:  func() (string, error) { return dir, nil },
			Clock:  testClock,
		}
		exitCode := app.Run(t.Context(), []string{"tick", "--bogus", "list"})
		if exitCode != 2 {
			t.Errorf("exit code = %d, want 2", exitCode)
		}
		want := `unknown flag "--bogus"` + "\nRun tick help for usage.\n"
		if !strings.Contains(stderr.String(), want) {
			t.Errorf("stderr = %q, want to contain %q", stderr.String(), want)
		}
	})
}

func TestFlagScanner(t *testing.T) {
	flags := map[string]FlagDef{"--title": {TakesValue: true}, "--force": {}}

	t.Run("it resolves a value from either spelling and passes positionals whole", func(t *testing.T) {
		s := newFlagScanner(flags, []string{"--title", "a", "--title=b=c", "pos", "--force"})
		var got []string
		for s.next() {
			got = append(got, s.name+":"+s.value)
		}
		want := []string{"--title:a", "--title:b=c", "pos:", "--force:"}
		if !slices.Equal(got, want) || s.err != nil {
			t.Errorf("walk = %q, err %v; want %q, nil", got, s.err, want)
		}
	})

	t.Run("it ends the walk on a separated value missing at the end, naming the flag", func(t *testing.T) {
		s := newFlagScanner(flags, []string{"pos", "--title"})
		for s.next() {
		}
		if s.err == nil || s.err.Error() != "--title requires a value" {
			t.Errorf("err = %v, want %q", s.err, "--title requires a value")
		}
	})
}

func TestValidateFlagsTakesNoValueFromPastTheScanLimit(t *testing.T) {
	flags := CommandFlags{"capped": {"--title": {TakesValue: true}}}
	flagScanLimit["capped"] = 1
	t.Cleanup(func() { delete(flagScanLimit, "capped") })

	positionals, err := scanFlags("capped", []string{"--title", "text"}, flags)

	if err == nil || err.Error() != "--title requires a value" {
		t.Errorf("scanFlags error = %v, want %q", err, "--title requires a value")
	}
	if positionals != nil {
		t.Errorf("scanFlags positionals = %q, want none", positionals)
	}
}
