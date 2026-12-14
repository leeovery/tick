//go:build unix

package main_test

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

// interruptBound is how long a test here waits on a process after
// interrupting it before killing it, so an interrupt not heeded fails the test
// in seconds rather than at the suite's timeout. It bounds only what follows
// the interrupt: what comes before it, such as reading a big project, runs
// under runBound, so a busy machine slows a test without failing it.
const interruptBound = 10 * time.Second

// runBound is how long a test here waits on a process it hasn't interrupted
// yet before killing it.
const runBound = 2 * time.Minute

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

// boundedCmd is a command a test interrupts, killed with its process group
// once runBound has passed, or interruptBound after it is interrupted.
type boundedCmd struct {
	*exec.Cmd
	bound *time.Timer
}

// boundedCommand is name run in dir with args, in a process group of its own
// as a terminal's foreground job is.
func boundedCommand(t *testing.T, name, dir string, args ...string) *boundedCmd {
	t.Helper()
	ctx, cancel := context.WithCancel(t.Context())
	bound := time.AfterFunc(runBound, cancel)
	t.Cleanup(func() {
		bound.Stop()
		cancel()
	})
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Dir = dir
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
	cmd.WaitDelay = time.Second
	return &boundedCmd{Cmd: cmd, bound: bound}
}

// interrupt sends SIGINT to the process alone, as kill -INT does, and gives
// it interruptBound to end.
func (c *boundedCmd) interrupt(t *testing.T) {
	t.Helper()
	if err := c.Process.Signal(os.Interrupt); err != nil {
		t.Fatalf("interrupt %s: %v", c, err)
	}
	c.bound.Reset(interruptBound)
}

// interruptGroup sends SIGINT to the process's whole group, as a terminal's
// Ctrl-C interrupts its foreground job, and gives it interruptBound to end.
func (c *boundedCmd) interruptGroup(t *testing.T) {
	t.Helper()
	if err := syscall.Kill(-c.Process.Pid, syscall.SIGINT); err != nil {
		t.Fatalf("interrupt the group of %s: %v", c, err)
	}
	c.bound.Reset(interruptBound)
}

// diedByInterrupt reports whether err is the exit of a process SIGINT ended,
// rather than one that exited.
func diedByInterrupt(err error) bool {
	exit, ok := errors.AsType[*exec.ExitError](err)
	if !ok {
		return false
	}
	status, ok := exit.Sys().(syscall.WaitStatus)
	return ok && status.Signaled() && status.Signal() == syscall.SIGINT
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

// readLine reads r a line at a time until it reads line.
func readLine(t *testing.T, r *bufio.Reader, line string) {
	t.Helper()
	for {
		got, err := r.ReadString('\n')
		if got == line+"\n" {
			return
		}
		if err != nil {
			t.Fatalf("read to %v waiting for the line %q", err, line)
		}
	}
}

// projectWithTask is a project in a new directory holding one task, and the
// task's ID and the path of its tasks.jsonl.
func projectWithTask(t *testing.T, binary string) (dir, id, jsonlPath string) {
	t.Helper()
	dir = t.TempDir()
	tick(t, binary, dir, "init")
	id = strings.TrimSpace(tick(t, binary, dir, "create", "Kept", "--quiet"))
	return dir, id, filepath.Join(dir, ".tick", "tasks.jsonl")
}

// readFile is the contents of path.
func readFile(t *testing.T, path string) []byte {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	return b
}

func TestInterrupt(t *testing.T) {
	binary := buildTick(t)

	t.Run("an interrupt at the remove prompt ends tick by SIGINT, printing nothing more and removing nothing", func(t *testing.T) {
		dir, id, jsonlPath := projectWithTask(t, binary)
		before := readFile(t, jsonlPath)

		cmd := boundedCommand(t, binary, dir, "remove", id)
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
		cmd.interrupt(t)
		rest, _ := io.ReadAll(stderr)
		err = cmd.Wait()

		if !diedByInterrupt(err) {
			t.Errorf("tick remove, interrupted at the prompt: exit %v, want death by SIGINT", err)
		}
		if len(rest) != 0 || stdout.Len() != 0 {
			t.Errorf("tick remove, interrupted at the prompt: printed stdout %q, then stderr %q after the prompt %q; want nothing", stdout.String(), rest, prompt)
		}
		if after := readFile(t, jsonlPath); !bytes.Equal(after, before) {
			t.Errorf("tasks.jsonl after an interrupted remove = %q, want it unchanged, %q", after, before)
		}
		if got := tick(t, binary, dir, "list", "--quiet"); strings.TrimSpace(got) != id {
			t.Errorf("tick list --quiet after an interrupted remove = %q, want %q", got, id)
		}
	})

	t.Run("an interrupt stops a bash loop that runs tick", func(t *testing.T) {
		bash, err := exec.LookPath("bash")
		if err != nil {
			t.Skip("no bash on PATH")
		}
		dir, id, _ := projectWithTask(t, binary)

		script := `for i in 1 2; do "$0" remove "$1"; echo "ran on past tick, which exited $?"; done`
		cmd := boundedCommand(t, bash, dir, "-c", script, binary, id)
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
			t.Fatalf("start bash: %v", err)
		}

		readUntil(t, stderr, "[y/N] ")
		cmd.interruptGroup(t)
		_, _ = io.ReadAll(stderr)
		err = cmd.Wait()

		if stdout.Len() != 0 || !diedByInterrupt(err) {
			t.Errorf("bash loop around tick, interrupted: exit %v, stdout %q; want death by SIGINT and nothing printed", err, stdout.String())
		}
	})

	t.Run("an interrupt tick started ignoring stays ignored", func(t *testing.T) {
		dir, id, _ := projectWithTask(t, binary)

		// As a non-interactive shell starts a command it runs in the background.
		cmd := boundedCommand(t, "/bin/sh", dir, "-c", `trap '' INT; exec "$0" remove "$1"`, binary, id)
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

		readUntil(t, stderr, "[y/N] ")
		cmd.interrupt(t)
		done := make(chan error, 1)
		go func() { done <- cmd.Wait() }()
		// An interrupt it heeded ends it within this; one ignored leaves it
		// waiting on the answer.
		select {
		case err := <-done:
			t.Fatalf("tick remove, started ignoring interrupts: ended by an interrupt (%v), want it still waiting on its answer", err)
		case <-time.After(500 * time.Millisecond):
		}
		if _, err := io.WriteString(stdin, "y\n"); err != nil {
			t.Fatalf("answer the prompt: %v", err)
		}

		if err := <-done; err != nil {
			t.Errorf("tick remove, answered after an ignored interrupt: exit %v, want success", err)
		}
		if got := tick(t, binary, dir, "list", "--quiet"); got != "" {
			t.Errorf("tick list --quiet after the remove = %q, want nothing", got)
		}
	})

	t.Run("an interrupt during a write lets it finish, prints its result, then ends tick by SIGINT", func(t *testing.T) {
		dir := bigProject(t, binary)

		cmd := boundedCommand(t, binary, dir, "--verbose", "create", "Landed")
		pipe, err := cmd.StderrPipe()
		if err != nil {
			t.Fatalf("stderr pipe: %v", err)
		}
		stderr := bufio.NewReader(pipe)
		var stdout bytes.Buffer
		cmd.Stdout = &stdout
		if err := cmd.Start(); err != nil {
			t.Fatalf("start tick create: %v", err)
		}

		readLine(t, stderr, "verbose: writing JSONL atomically")
		cmd.interrupt(t)
		_, _ = io.ReadAll(stderr)
		err = cmd.Wait()

		if !diedByInterrupt(err) || !strings.Contains(stdout.String(), "title: Landed\n") {
			t.Errorf("tick create, interrupted during its write: exit %v, stdout %q; want its document, then death by SIGINT", err, stdout.String())
		}
		if !bytes.Contains(readFile(t, filepath.Join(dir, ".tick", "tasks.jsonl")), []byte(`"title":"Landed"`)) {
			t.Error("tasks.jsonl after a create interrupted during its write lacks the task, want the write finished")
		}
	})

	t.Run("an interrupt at a write stops a bash loop of tick done", func(t *testing.T) {
		bash, err := exec.LookPath("bash")
		if err != nil {
			t.Skip("no bash on PATH")
		}
		dir := bigProject(t, binary)

		script := `for id in tick-000000 tick-000001; do "$0" --verbose done "$id"; echo "ran on past tick, which exited $?"; done`
		cmd := boundedCommand(t, bash, dir, "-c", script, binary)
		pipe, err := cmd.StderrPipe()
		if err != nil {
			t.Fatalf("stderr pipe: %v", err)
		}
		stderr := bufio.NewReader(pipe)
		var stdout bytes.Buffer
		cmd.Stdout = &stdout
		if err := cmd.Start(); err != nil {
			t.Fatalf("start bash: %v", err)
		}

		readLine(t, stderr, "verbose: writing JSONL atomically")
		cmd.interruptGroup(t)
		_, _ = io.ReadAll(stderr)
		err = cmd.Wait()

		if strings.Contains(stdout.String(), "ran on past tick") || !diedByInterrupt(err) {
			t.Errorf("bash loop of tick done, interrupted at a write: exit %v, stdout %q; want death by SIGINT before the loop runs on", err, stdout.String())
		}
		if got := tick(t, binary, dir, "show", "tick-000000", "--field", "status"); got != "done\n" {
			t.Errorf("tick-000000's status after its interrupted done = %q, want the write finished, done", got)
		}
	})

	t.Run("a second interrupt ends tick during the read that reports its write", func(t *testing.T) {
		dir := bigProject(t, binary)

		cmd := boundedCommand(t, binary, dir, "--verbose", "create", "Landed")
		pipe, err := cmd.StderrPipe()
		if err != nil {
			t.Fatalf("stderr pipe: %v", err)
		}
		stderr := bufio.NewReader(pipe)
		var stdout bytes.Buffer
		cmd.Stdout = &stdout
		if err := cmd.Start(); err != nil {
			t.Fatalf("start tick create: %v", err)
		}

		readLine(t, stderr, "verbose: writing JSONL atomically")
		cmd.interrupt(t)
		readLine(t, stderr, "verbose: cache update interrupted; cache.db is rebuilt on next use")
		readLine(t, stderr, "verbose: rebuilding cache from JSONL")
		cmd.interrupt(t)
		_, _ = io.ReadAll(stderr)
		err = cmd.Wait()

		if !diedByInterrupt(err) || stdout.Len() != 0 {
			t.Errorf("tick create, interrupted twice: exit %v, stdout %q; want death by SIGINT before its document", err, stdout.String())
		}
	})
}

// bigProject is a project in a new directory holding tasks enough that
// rebuilding its cache takes a while, with its cache fresh. A while is a
// tenth of a second on an idle machine: ample for a test to interrupt the
// rebuild, and room enough under interruptBound for a write that rebuilds
// after its interrupt on a busy one.
func bigProject(t *testing.T, binary string) string {
	t.Helper()
	dir := t.TempDir()
	tick(t, binary, dir, "init")
	writeTasks(t, filepath.Join(dir, ".tick", "tasks.jsonl"), 20000)
	tick(t, binary, dir, "rebuild")
	return dir
}

// writeTasks writes n open tasks to path, enough that rebuilding the cache
// from them takes a while.
func writeTasks(t *testing.T, path string, n int) {
	t.Helper()
	var b strings.Builder
	for i := range n {
		fmt.Fprintf(&b, `{"id":"tick-%06x","title":"Task %d","status":"open","priority":2,"created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z"}`+"\n", i, i)
	}
	if err := os.WriteFile(path, []byte(b.String()), 0o644); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}
