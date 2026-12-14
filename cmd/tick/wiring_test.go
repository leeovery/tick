//go:build darwin || linux

package main_test

import (
	"bytes"
	"io"
	"os"
	"strings"
	"syscall"
	"testing"
	"time"
)

// onTerminal runs the binary in dir with args, its standard output a
// terminal, and returns what it wrote there with the terminal's line endings
// made plain. It skips the test where no pseudo-terminal can be opened, and
// kills the process with its group once runBound has passed.
func onTerminal(t *testing.T, binary, dir string, args ...string) string {
	t.Helper()
	ptm, ttyPath, err := openPTY()
	if err != nil {
		t.Skipf("no pseudo-terminal to run tick on: %v", err)
	}
	defer func() { _ = ptm.Close() }()
	tty, err := os.OpenFile(ttyPath, os.O_RDWR|syscall.O_NOCTTY, 0)
	if err != nil {
		t.Fatalf("open %s: %v", ttyPath, err)
	}
	cmd := boundedCommand(t, binary, dir, args...)
	cmd.Stdout = tty
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	err = cmd.Start()
	_ = tty.Close()
	if err != nil {
		t.Fatalf("start tick %s: %v", strings.Join(args, " "), err)
	}
	out, _ := io.ReadAll(ptm)
	if err := cmd.Wait(); err != nil {
		t.Fatalf("tick %s on a terminal: %v; stderr %q", strings.Join(args, " "), err, stderr.String())
	}
	return strings.ReplaceAll(string(out), "\r\n", "\n")
}

func TestMainWiring(t *testing.T) {
	binary := buildTick(t)

	t.Run("it renders pretty output on a terminal", func(t *testing.T) {
		dir := t.TempDir()
		tick(t, binary, dir, "init")

		got := onTerminal(t, binary, dir, "stats")

		if !strings.HasPrefix(got, "Total:") {
			t.Errorf("tick stats on a terminal = %q, want the pretty document, starting %q", got, "Total:")
		}
	})

	t.Run("it renders TOON off a terminal", func(t *testing.T) {
		dir := t.TempDir()
		tick(t, binary, dir, "init")

		got := tick(t, binary, dir, "stats")

		if !strings.HasPrefix(got, "total: ") {
			t.Errorf("tick stats into a pipe = %q, want the TOON document, starting %q", got, "total: ")
		}
	})

	t.Run("it stamps a task with the system clock's time", func(t *testing.T) {
		dir := t.TempDir()
		tick(t, binary, dir, "init")
		before := time.Now().UTC().Truncate(time.Second) //nolint:forbidigo // the system clock main must stamp by, read around the run

		id := strings.TrimSpace(tick(t, binary, dir, "create", "Stamped", "--quiet"))
		after := time.Now().UTC() //nolint:forbidigo // the system clock main must stamp by, read around the run

		field := strings.TrimSpace(tick(t, binary, dir, "show", id, "--field", "created"))
		created, err := time.Parse(time.RFC3339, field)
		if err != nil {
			t.Fatalf("tick show %s --field created = %q: %v", id, field, err)
		}
		if created.Before(before) || created.After(after) {
			t.Errorf("tick create stamped created %v, want the time it ran, from %v to %v", created, before, after)
		}
	})
}
