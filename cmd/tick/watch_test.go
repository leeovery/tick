//go:build unix

package main

import (
	"os"
	"os/exec"
	"os/signal"
	"strings"
	"testing"
)

// ignoredChildEnv marks the process TestWatchInterruptLeavesAnIgnoredInterruptIgnored
// starts, so the child alone runs the check and never starts another.
const ignoredChildEnv = "TICK_TEST_IGNORED_INTERRUPT_CHILD"

// The test runs itself again in a process started ignoring the interrupt, as
// a non-interactive shell starts a command it runs in the background: an
// ignore set in this process could not be undone, since the runtime keeps one
// it finds under its own handler.
func TestWatchInterruptLeavesAnIgnoredInterruptIgnored(t *testing.T) {
	//nolint:forbidigo // the parent's mark on its child; a test reads its own process
	if _, child := os.LookupEnv(ignoredChildEnv); child {
		if !signal.Ignored(os.Interrupt) {
			t.Fatal("the child started with the interrupt watched, want it started ignoring it: the shell's trap didn't take")
		}
		_, stop := watchInterrupt(t.Context())
		defer stop()
		if !signal.Ignored(os.Interrupt) {
			t.Error("an interrupt the process started ignoring is watched after watchInterrupt, want it still ignored")
		}
		return
	}

	self, err := os.Executable()
	if err != nil {
		t.Fatalf("find the test binary: %v", err)
	}
	cmd := exec.CommandContext(t.Context(), "/bin/sh", "-c", `trap '' INT; exec "$0" -test.run='^TestWatchInterruptLeavesAnIgnoredInterruptIgnored$' -test.count=1 -test.v`, self)
	cmd.Env = append(cmd.Environ(), ignoredChildEnv+"=1")
	out, err := cmd.CombinedOutput()
	if err != nil || !strings.Contains(string(out), "--- PASS: TestWatchInterruptLeavesAnIgnoredInterruptIgnored") {
		t.Errorf("the test, run started ignoring the interrupt: %v\n%s", err, out)
	}
}
