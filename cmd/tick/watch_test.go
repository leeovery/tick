//go:build unix

package main

import (
	"os"
	"os/exec"
	"os/signal"
	"strings"
	"testing"
)

// The test runs itself again in a process started ignoring the interrupt, as
// a non-interactive shell starts a command it runs in the background: an
// ignore set in this process could not be undone, since the runtime keeps one
// it finds under its own handler.
func TestWatchInterruptLeavesAnIgnoredInterruptIgnored(t *testing.T) {
	if signal.Ignored(os.Interrupt) {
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
	out, err := cmd.CombinedOutput()
	if err != nil || !strings.Contains(string(out), "--- PASS: TestWatchInterruptLeavesAnIgnoredInterruptIgnored") {
		t.Errorf("the test, run started ignoring the interrupt: %v\n%s", err, out)
	}
}
