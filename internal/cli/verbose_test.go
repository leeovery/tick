package cli

import (
	"bytes"
	"strings"
	"testing"
	"time"

	"github.com/leeovery/tick/internal/task"
	"github.com/leeovery/tick/internal/task/tasktest"
)

func TestVerboseLogger(t *testing.T) {
	t.Run("it writes cache/lock/hash/format verbose to stderr", func(t *testing.T) {
		var stderr bytes.Buffer
		vl := NewVerboseLogger(&stderr)

		vl.Log("cache is fresh")
		vl.Log("acquiring exclusive lock")
		vl.Log("lock acquired")
		vl.Log("hash match: yes")
		vl.Log("format resolved: toon")

		output := stderr.String()
		lines := strings.Split(strings.TrimSpace(output), "\n")
		if len(lines) != 5 {
			t.Fatalf("len(lines) = %d, want 5 verbose lines: %q", len(lines), output)
		}

		expected := []string{
			"verbose: cache is fresh",
			"verbose: acquiring exclusive lock",
			"verbose: lock acquired",
			"verbose: hash match: yes",
			"verbose: format resolved: toon",
		}
		for i, want := range expected {
			if lines[i] != want {
				t.Errorf("line %d = %q, want %q", i, lines[i], want)
			}
		}
	})

	t.Run("it writes nothing to stderr when verbose off", func(t *testing.T) {
		// A nil VerboseLogger represents verbose off.
		var vl *VerboseLogger
		// Should be a no-op, no panic.
		vl.Log("should not appear")
		// No stderr to check — nil logger produces no output.
	})

	t.Run("it does not write verbose to stdout", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		vl := NewVerboseLogger(&stderr)
		vl.Log("debug message")

		if stdout.String() != "" {
			t.Errorf("stdout = %q, want it to be empty", stdout.String())
		}
		if stderr.String() == "" {
			t.Error("stderr should have verbose output")
		}
	})

	t.Run("it allows quiet + verbose simultaneously", func(t *testing.T) {
		// quiet affects stdout, verbose affects stderr — they are orthogonal.
		tasks := []task.Task{
			tasktest.New("tick-aaa111", tasktest.Titled("Task"), tasktest.Prioritised(1)),
		}
		dir, _ := setupTickProjectWithTasks(t, tasks)

		// --quiet + --verbose: quiet silences stdout, verbose writes debug to stderr.
		stdout, stderr, exitCode := runTick(t, dir, "--quiet", "--verbose", "list")
		if exitCode != 0 {
			t.Fatalf("tick --quiet --verbose list exit code = %d, want 0; stderr = %q", exitCode, stderr)
		}

		// Quiet: stdout should only have task IDs (quiet list behavior).
		if stdout != "tick-aaa111\n" {
			t.Errorf("stdout = %q, want %q", stdout, "tick-aaa111\n")
		}

		// Verbose: stderr should contain verbose-prefixed lines.
		if stderr == "" {
			t.Errorf("tick --quiet --verbose list stderr = %q, want stderr to contain verbose output when --verbose is set", stderr)
		}
		for line := range strings.SplitSeq(strings.TrimSpace(stderr), "\n") {
			if !strings.HasPrefix(line, "verbose: ") {
				t.Errorf("verbose line %q does not have 'verbose: ' prefix", line)
			}
		}
	})

	t.Run("it works with each format flag without contamination", func(t *testing.T) {
		tasks := []task.Task{
			tasktest.New("tick-aaa111", tasktest.Titled("Task"), tasktest.Prioritised(1)),
		}

		tests := []string{"--toon", "--pretty", "--json"}
		for _, flag := range tests {
			t.Run(flag, func(t *testing.T) {
				dir, _ := setupTickProjectWithTasks(t, tasks)
				stdout, stderr, exitCode := runTick(t, dir, "--verbose", flag, "list")
				if exitCode != 0 {
					t.Fatalf("tick --verbose %s list exit code = %d, want 0; stderr = %q", flag, exitCode, stderr)
				}

				// Stdout should contain only formatted output, no "verbose:" lines.
				if strings.Contains(stdout, "verbose:") {
					t.Errorf("tick --verbose %s list stdout = %q, want it to not contain verbose lines", flag, stdout)
				}

				// Stderr should have verbose lines.
				if stderr == "" {
					t.Errorf("stderr should contain verbose output with %s flag", flag)
				}
				for line := range strings.SplitSeq(strings.TrimSpace(stderr), "\n") {
					if !strings.HasPrefix(line, "verbose: ") {
						t.Errorf("verbose line %q does not have 'verbose: ' prefix", line)
					}
				}
			})
		}
	})

	t.Run("it produces clean piped output with verbose enabled", func(t *testing.T) {
		now := tasktest.Built
		tasks := []task.Task{
			tasktest.New("tick-aaa111", tasktest.Titled("First"), tasktest.Prioritised(1)),
			tasktest.New("tick-bbb222", tasktest.Titled("Second"), tasktest.CreatedAt(now.Add(time.Second))),
		}
		dir, _ := setupTickProjectWithTasks(t, tasks)

		stdout, stderr, exitCode := runTick(t, dir, "--verbose", "list")
		if exitCode != 0 {
			t.Fatalf("tick --verbose list exit code = %d, want 0; stderr = %q", exitCode, stderr)
		}

		// Piped stdout should be pure TOON format — no verbose contamination.
		if strings.Contains(stdout, "verbose:") {
			t.Errorf("piped stdout = %q, want it to not contain verbose lines", stdout)
		}

		// Count non-empty lines in stdout — these are the task lines only.
		stdoutLines := strings.Split(strings.TrimSpace(stdout), "\n")
		// TOON list format: header line + 2 data lines = 3 lines.
		if len(stdoutLines) < 2 {
			t.Errorf("len(stdoutLines) = %d, want at least 2 stdout lines (header + tasks): %q", len(stdoutLines), stdout)
		}

		// Verbose goes to stderr.
		if stderr == "" {
			t.Errorf("tick --verbose list stderr = %q, want stderr to contain verbose output", stderr)
		}
	})

	t.Run("it writes nothing to stderr when verbose off", func(t *testing.T) {
		tasks := []task.Task{
			tasktest.New("tick-aaa111", tasktest.Titled("Task"), tasktest.Prioritised(1)),
		}
		dir, _ := setupTickProjectWithTasks(t, tasks)

		// No --verbose flag.
		_, stderr, exitCode := runTick(t, dir, "list")
		if exitCode != 0 {
			t.Fatalf("tick list exit code = %d, want 0; stderr = %q", exitCode, stderr)
		}

		// Stderr should be completely empty when verbose is off.
		if stderr != "" {
			t.Errorf("tick list stderr = %q, want it to be empty when verbose off", stderr)
		}
	})

	t.Run("it prefixes all lines with verbose:", func(t *testing.T) {
		var stderr bytes.Buffer
		vl := NewVerboseLogger(&stderr)
		vl.Log("test message 1")
		vl.Log("test message 2")
		vl.Log("test message 3")

		for line := range strings.SplitSeq(strings.TrimSpace(stderr.String()), "\n") {
			if !strings.HasPrefix(line, "verbose: ") {
				t.Errorf("line %q missing 'verbose: ' prefix", line)
			}
		}
	})
}
