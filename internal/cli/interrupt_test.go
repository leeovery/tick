package cli

import (
	"bytes"
	"context"
	"errors"
	"io"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/leeovery/tick/internal/doctor"
	"github.com/leeovery/tick/internal/task"
	"github.com/leeovery/tick/internal/task/tasktest"
)

// interruptedContext is a context already ended, as an interrupt ends a run's.
func interruptedContext(t *testing.T) context.Context {
	t.Helper()
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	return ctx
}

// interruptingReader is a stdin whose read is interrupted: it ends the run's
// context, then blocks, as a person who never answers does, until the test
// ends.
type interruptingReader struct {
	interrupt context.CancelFunc
	released  chan struct{}
}

func newInterruptingReader(t *testing.T, interrupt context.CancelFunc) *interruptingReader {
	t.Helper()
	r := &interruptingReader{interrupt: interrupt, released: make(chan struct{})}
	t.Cleanup(func() { close(r.released) })
	return r
}

func (r *interruptingReader) Read([]byte) (int, error) {
	r.interrupt()
	<-r.released
	return 0, io.EOF
}

func TestInterruptExits130AndPrintsNothing(t *testing.T) {
	seeded := []task.Task{tasktest.New("tick-aaa111", tasktest.Titled("Kept"))}

	tests := []struct {
		name string
		args []string
	}{
		{"list", []string{"list"}},
		{"show", []string{"show", "tick-aaa111"}},
		{"create", []string{"create", "Not written"}},
		{"start", []string{"start", "tick-aaa111"}},
		{"remove --force", []string{"remove", "--force", "tick-aaa111"}},
		{"rebuild", []string{"rebuild"}},
		{"doctor", []string{"doctor"}},
	}
	for _, tt := range tests {
		t.Run("it exits 130 from an interrupted "+tt.name+", printing and writing nothing", func(t *testing.T) {
			dir, tickDir := setupTickProjectWithTasks(t, seeded)
			before := readFileBytes(t, filepath.Join(tickDir, "tasks.jsonl"))

			stdout, stderr, code := newTestApp(t, inDir(dir)).runIn(interruptedContext(t), tt.args...)

			if code != exitInterrupted {
				t.Errorf("tick %s, interrupted: exit code = %d, want %d", strings.Join(tt.args, " "), code, exitInterrupted)
			}
			if stdout != "" || stderr != "" {
				t.Errorf("tick %s, interrupted: printed stdout %q, stderr %q, want nothing", strings.Join(tt.args, " "), stdout, stderr)
			}
			if after := readFileBytes(t, filepath.Join(tickDir, "tasks.jsonl")); !bytes.Equal(after, before) {
				t.Errorf("tick %s, interrupted: tasks.jsonl = %q, want it unchanged, %q", strings.Join(tt.args, " "), after, before)
			}
		})
	}

	t.Run("it keeps the outcome of a command the interrupt cut nothing short of", func(t *testing.T) {
		stdout, stderr, code := newTestApp(t).runIn(interruptedContext(t), "version")

		if code != 0 || stdout != "tick version "+Version+"\n" || stderr != "" {
			t.Errorf("tick version, interrupted: exit %d, stdout %q, stderr %q; want 0, the version, nothing", code, stdout, stderr)
		}
	})

	t.Run("it exits 130 from an interrupt at the remove prompt, printing nothing past the prompt and removing nothing", func(t *testing.T) {
		dir, tickDir := setupTickProjectWithTasks(t, seeded)
		before := readFileBytes(t, filepath.Join(tickDir, "tasks.jsonl"))
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()

		app := newTestApp(t, inDir(dir), withStdin(newInterruptingReader(t, cancel)))
		type outcome struct {
			stdout, stderr string
			code           int
		}
		ran := make(chan outcome, 1)
		go func() {
			stdout, stderr, code := app.runIn(ctx, "remove", "tick-aaa111")
			ran <- outcome{stdout, stderr, code}
		}()
		var got outcome
		select {
		case got = <-ran:
		case <-time.After(5 * time.Second):
			t.Fatal("tick remove, interrupted at the prompt: still reading its answer after 5s, want it to give up the read")
		}
		stdout, stderr, code := got.stdout, got.stderr, got.code

		if code != exitInterrupted {
			t.Errorf("tick remove, interrupted at the prompt: exit code = %d, want %d", code, exitInterrupted)
		}
		if want := `Remove task tick-aaa111 "Kept"? [y/N] `; stderr != want || stdout != "" {
			t.Errorf("tick remove, interrupted at the prompt: stdout %q, stderr %q; want nothing, then the prompt alone, %q", stdout, stderr, want)
		}
		if after := readFileBytes(t, filepath.Join(tickDir, "tasks.jsonl")); !bytes.Equal(after, before) {
			t.Errorf("tick remove, interrupted at the prompt: tasks.jsonl = %q, want it unchanged, %q", after, before)
		}
	})
}

// interruptingCheck is a doctor check the interrupt comes during.
type interruptingCheck struct{ interrupt context.CancelFunc }

func (c interruptingCheck) Run(context.Context, string, doctor.Scan) []doctor.CheckResult {
	c.interrupt()
	return []doctor.CheckResult{{Name: "Cut short", Passed: false, Severity: doctor.SeverityError, Details: "not judged"}}
}

func TestRunDoctorWithholdsAReportTheInterruptCameDuring(t *testing.T) {
	_, tickDir := setupTickProject(t)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	runner := doctor.NewDiagnosticRunner()
	runner.Register(interruptingCheck{interrupt: cancel})
	var stdout bytes.Buffer

	err := RunDoctor(ctx, DoctorInput{Input: Input{Stdout: &stdout}, Runner: runner, TickDir: tickDir})

	if !errors.Is(err, context.Canceled) {
		t.Errorf("RunDoctor(interrupted) error = %v, want context.Canceled", err)
	}
	if stdout.Len() != 0 {
		t.Errorf("RunDoctor(interrupted) wrote %q, want nothing", stdout.String())
	}
}

// interruptingStderr is a stderr that ends the run's context once the store's
// verbose log reaches the step at, so a run is interrupted at that step.
type interruptingStderr struct {
	interrupt context.CancelFunc
	at        string
}

func (w *interruptingStderr) Write(p []byte) (int, error) {
	if string(p) == "verbose: "+w.at+"\n" {
		w.interrupt()
	}
	return len(p), nil
}

// runInterruptedAt runs tick --verbose with args, interrupting it when the
// store logs the step at, and returns what it printed and its exit code.
func runInterruptedAt(t *testing.T, dir, at string, args ...string) (stdout, stderr string, code int) {
	t.Helper()
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	app := newTestApp(t, inDir(dir), withStderr(&interruptingStderr{interrupt: cancel, at: at}))
	return app.runIn(ctx, append([]string{"--verbose"}, args...)...)
}

// unlogged is the lines stderr carries beside the verbose log.
func unlogged(stderr string) []string {
	var lines []string
	for line := range strings.Lines(stderr) {
		if !strings.HasPrefix(line, "verbose: ") {
			lines = append(lines, line)
		}
	}
	return lines
}

func TestInterruptDuringTheWriteReportsTheWrite(t *testing.T) {
	seeded := []task.Task{tasktest.New("tick-aaa111", tasktest.Titled("Kept"))}

	tests := []struct {
		name      string
		args      []string
		wantTitle string
		wantTasks int
	}{
		{"create", []string{"create", "Landed"}, "Landed", 2},
		{"update", []string{"update", "tick-aaa111", "--title", "Retitled"}, "Retitled", 1},
		{"note add", []string{"note", "add", "tick-aaa111", "Noted"}, "Kept", 1},
	}
	for _, tt := range tests {
		t.Run("it exits 0 with its document when the interrupt comes during the write of "+tt.name, func(t *testing.T) {
			dir, tickDir := setupTickProjectWithTasks(t, seeded)

			stdout, stderr, code := runInterruptedAt(t, dir, "writing JSONL atomically", tt.args...)

			if code != 0 {
				t.Fatalf("tick %s, interrupted during the write: exit code = %d, want 0; stderr:\n%s", strings.Join(tt.args, " "), code, stderr)
			}
			assertToonFields(t, decodeToonDoc(t, stdout), map[string]any{"title": tt.wantTitle})
			if extra := unlogged(stderr); len(extra) != 0 {
				t.Errorf("tick %s, interrupted during the write: stderr carries %q beside its verbose log, want nothing", strings.Join(tt.args, " "), extra)
			}
			if got := readPersistedTasks(t, tickDir); len(got) != tt.wantTasks {
				t.Errorf("tick %s, interrupted during the write: %d tasks stored, want %d", strings.Join(tt.args, " "), len(got), tt.wantTasks)
			}
		})
	}

	t.Run("it shows no remove prompt the interrupt came before", func(t *testing.T) {
		dir, tickDir := setupTickProjectWithTasks(t, seeded)
		before := readFileBytes(t, filepath.Join(tickDir, "tasks.jsonl"))

		_, stderr, code := runInterruptedAt(t, dir, "reading JSONL (read-only)", "remove", "tick-aaa111")

		if code != exitInterrupted {
			t.Errorf("tick remove, interrupted before the prompt: exit code = %d, want %d", code, exitInterrupted)
		}
		if strings.Contains(stderr, "[y/N]") {
			t.Errorf("tick remove, interrupted before the prompt: stderr %q shows the prompt, want none", stderr)
		}
		if after := readFileBytes(t, filepath.Join(tickDir, "tasks.jsonl")); !bytes.Equal(after, before) {
			t.Errorf("tick remove, interrupted before the prompt: tasks.jsonl = %q, want it unchanged, %q", after, before)
		}
	})
}
