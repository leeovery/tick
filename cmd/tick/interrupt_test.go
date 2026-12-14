//go:build unix

package main_test

import (
	"bytes"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// tick runs the binary in dir with args and returns its stdout, failing the
// test if it fails.
func tick(t *testing.T, binary, dir string, args ...string) string {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), binary, args...)
	cmd.Dir = dir
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("tick %s: %v", strings.Join(args, " "), err)
	}
	return string(out)
}

// readUntil reads r until what it has read ends with suffix, and returns it.
func readUntil(t *testing.T, r io.Reader, suffix string) string {
	t.Helper()
	var got []byte
	buf := make([]byte, 256)
	for !bytes.HasSuffix(got, []byte(suffix)) {
		n, err := r.Read(buf)
		got = append(got, buf[:n]...)
		if err != nil {
			t.Fatalf("read %q waiting for %q: %v", got, suffix, err)
		}
	}
	return string(got)
}

func TestInterrupt(t *testing.T) {
	binary := buildTick(t)

	t.Run("an interrupt at the remove prompt exits 130, prints nothing more and removes nothing", func(t *testing.T) {
		dir := t.TempDir()
		tick(t, binary, dir, "init")
		id := strings.TrimSpace(tick(t, binary, dir, "create", "Kept", "--quiet"))
		jsonlPath := filepath.Join(dir, ".tick", "tasks.jsonl")
		before, err := os.ReadFile(jsonlPath)
		if err != nil {
			t.Fatalf("read tasks.jsonl: %v", err)
		}

		cmd := exec.CommandContext(t.Context(), binary, "remove", id)
		cmd.Dir = dir
		stdin, err := cmd.StdinPipe()
		if err != nil {
			t.Fatalf("stdin pipe: %v", err)
		}
		defer func() { _ = stdin.Close() }()
		stderr, err := cmd.StderrPipe()
		if err != nil {
			t.Fatalf("stderr pipe: %v", err)
		}
		var stdout bytes.Buffer
		cmd.Stdout = &stdout
		if err := cmd.Start(); err != nil {
			t.Fatalf("start tick remove: %v", err)
		}

		prompt := readUntil(t, stderr, "[y/N] ")
		if err := cmd.Process.Signal(os.Interrupt); err != nil {
			t.Fatalf("interrupt tick remove: %v", err)
		}
		rest, _ := io.ReadAll(stderr)
		err = cmd.Wait()

		if exit, ok := errors.AsType[*exec.ExitError](err); !ok || exit.ExitCode() != 130 {
			t.Errorf("tick remove, interrupted at the prompt: exit %v, want exit status 130", err)
		}
		if len(rest) != 0 || stdout.Len() != 0 {
			t.Errorf("tick remove, interrupted at the prompt: printed stdout %q, then stderr %q after the prompt %q; want nothing", stdout.String(), rest, prompt)
		}
		if after, _ := os.ReadFile(jsonlPath); !bytes.Equal(after, before) {
			t.Errorf("tasks.jsonl after an interrupted remove = %q, want it unchanged, %q", after, before)
		}
		if got := tick(t, binary, dir, "list", "--quiet"); strings.TrimSpace(got) != id {
			t.Errorf("tick list --quiet after an interrupted remove = %q, want %q", got, id)
		}
	})
}
