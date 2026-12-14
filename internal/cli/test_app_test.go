package cli

import (
	"bytes"
	"context"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/leeovery/tick/internal/testutil"
)

// testClock is the clock every test App reads. Its instant lies off UTC and
// off the second, so a stamped timestamp shows both the conversion and the
// truncation, and after every seeded timestamp, as a real stamp would be.
func testClock() time.Time {
	return time.Date(2030, 6, 15, 11, 30, 45, 987654321, time.FixedZone("UTC+2", 2*60*60))
}

// testStamp is the timestamp a command stamps under testClock.
var testStamp = testutil.Stamp

// testApp is an App run the way a test runs it, holding the buffers that
// record what its standard output and error received.
type testApp struct {
	*App
	stdout, stderr *bytes.Buffer
}

// testAppOption sets one of a test App's fields away from its default.
type testAppOption func(*testApp)

// inDir runs the App in dir, as if tick were started there.
func inDir(dir string) testAppOption {
	return withGetwd(func() (string, error) { return dir, nil })
}

// withGetwd gives the App getwd to find its working directory with.
func withGetwd(getwd func() (string, error)) testAppOption {
	return func(ta *testApp) { ta.Getwd = getwd }
}

// onTTY runs the App with its output on a terminal.
func onTTY(ta *testApp) { ta.IsTTY = true }

// withStdin gives the App r as its standard input.
func withStdin(r io.Reader) testAppOption {
	return func(ta *testApp) { ta.Stdin = r }
}

// withStdout sends the App's standard output to w; the run still returns what
// w accepted.
func withStdout(w io.Writer) testAppOption {
	return func(ta *testApp) { ta.Stdout = io.MultiWriter(w, ta.stdout) }
}

// withStderr sends the App's standard error to w; the run still returns what
// w accepted.
func withStderr(w io.Writer) testAppOption {
	return func(ta *testApp) { ta.Stderr = io.MultiWriter(w, ta.stderr) }
}

// newTestApp returns an App with the tests' defaults: the clock testClock,
// standard output and error into buffers, an empty standard input, a working
// directory of its own and output off a terminal, so a document is TOON
// unless a flag names another format. Options set what a test cares about.
func newTestApp(t *testing.T, opts ...testAppOption) *testApp {
	t.Helper()
	ta := &testApp{stdout: &bytes.Buffer{}, stderr: &bytes.Buffer{}}
	ta.App = &App{
		Stdout: ta.stdout,
		Stderr: ta.stderr,
		Stdin:  strings.NewReader(""),
		Clock:  testClock,
	}
	for _, opt := range opts {
		opt(ta)
	}
	if ta.Getwd == nil {
		dir := t.TempDir()
		ta.Getwd = func() (string, error) { return dir, nil }
	}
	return ta
}

// run runs `tick args...` and returns what it printed and its exit code.
func (ta *testApp) run(t *testing.T, args ...string) (stdout, stderr string, exitCode int) {
	t.Helper()
	return ta.runIn(t.Context(), args...)
}

// runIn runs `tick args...` under ctx, as a run an interrupt can end, and
// returns what it printed and its exit code.
func (ta *testApp) runIn(ctx context.Context, args ...string) (stdout, stderr string, exitCode int) {
	code := ta.Run(ctx, append([]string{"tick"}, args...))
	return ta.stdout.String(), ta.stderr.String(), code
}

// runTick runs `tick args...` against the project in dir and returns what it
// printed and its exit code.
func runTick(t *testing.T, dir string, args ...string) (stdout, stderr string, exitCode int) {
	t.Helper()
	return newTestApp(t, inDir(dir)).run(t, args...)
}

// runTickOK runs `tick args...` against the project in dir, fails the test
// unless it exits 0, and returns its standard output.
func runTickOK(t *testing.T, dir string, args ...string) string {
	t.Helper()
	stdout, stderr, exitCode := runTick(t, dir, args...)
	if exitCode != 0 {
		t.Fatalf("tick %s in %s exit code = %d, want 0; stderr = %q", strings.Join(args, " "), dir, exitCode, stderr)
	}
	return stdout
}
