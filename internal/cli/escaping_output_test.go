package cli

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/leeovery/tick/internal/task"
)

var errStdoutFull = errors.New("no space left on device")

// failingWriter refuses every write, as stdout does on a full disk.
type failingWriter struct{}

func (failingWriter) Write([]byte) (int, error) { return 0, errStdoutFull }

func escapingOutputProject(t *testing.T) (dir, tickDir string) {
	t.Helper()
	now := time.Date(2026, 12, 13, 10, 0, 0, 0, time.UTC)
	return setupTickProjectWithTasks(t, []task.Task{
		{ID: "tick-aaa111", Title: "Task", Status: task.StatusOpen, Priority: 2, Created: now, Updated: now},
		{ID: "tick-bbb222", Title: "Other", Status: task.StatusOpen, Priority: 2, Created: now, Updated: now},
	})
}

func seededProjectDir(t *testing.T) string {
	dir, _ := escapingOutputProject(t)
	return dir
}

func TestPrintDocumentReturnsAFailedWrite(t *testing.T) {
	err := printDocument(failingWriter{}, "document", nil)

	if !errors.Is(err, errStdoutFull) {
		t.Errorf("printDocument(failingWriter) = %v, want %v", err, errStdoutFull)
	}
}

func TestAppExitsOneWhenStdoutFails(t *testing.T) {
	tests := []struct {
		name    string
		project func(t *testing.T) string
		args    []string
	}{
		{"list", seededProjectDir, []string{"list"}},
		{"list --quiet", seededProjectDir, []string{"--quiet", "list"}},
		{"show", seededProjectDir, []string{"show", "tick-aaa111"}},
		{"show --field", seededProjectDir, []string{"show", "tick-aaa111", "--field", "title"}},
		{"show --quiet", seededProjectDir, []string{"--quiet", "show", "tick-aaa111"}},
		{"create", seededProjectDir, []string{"create", "New"}},
		{"create --quiet", seededProjectDir, []string{"--quiet", "create", "New"}},
		{"start", seededProjectDir, []string{"start", "tick-aaa111"}},
		{"dep add", seededProjectDir, []string{"dep", "add", "tick-aaa111", "tick-bbb222"}},
		{"remove --force", seededProjectDir, []string{"remove", "tick-aaa111", "--force"}},
		{"rebuild", seededProjectDir, []string{"rebuild"}},
		{"init", func(t *testing.T) string { return t.TempDir() }, []string{"init"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := tt.project(t)
			var stderr bytes.Buffer
			app := &App{Stdout: failingWriter{}, Stderr: &stderr, Getwd: func() (string, error) { return dir, nil }}

			code := app.Run(append([]string{"tick"}, tt.args...))

			if code != 1 {
				t.Errorf("tick %s into a failing stdout exited %d, want 1", tt.name, code)
			}
			if want := "Error: " + errStdoutFull.Error() + "\n"; stderr.String() != want {
				t.Errorf("tick %s stderr = %q, want %q", tt.name, stderr.String(), want)
			}
		})
	}
}

func TestStoreWarningsReachAppStderr(t *testing.T) {
	dir, tickDir := escapingOutputProject(t)
	if err := os.WriteFile(filepath.Join(tickDir, "cache.db"), []byte("this is not a sqlite database"), 0644); err != nil {
		t.Fatalf("corrupt cache.db: %v", err)
	}
	var stdout, stderr bytes.Buffer
	app := &App{Stdout: &stdout, Stderr: &stderr, Getwd: func() (string, error) { return dir, nil }}

	code := app.Run([]string{"tick", "list"})

	if code != 0 {
		t.Fatalf("tick list with a corrupt cache exited %d, want 0; stderr %q", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "tick-aaa111") {
		t.Errorf("stdout = %q, want the task listed", stdout.String())
	}
	const want = "warning: cache open failed, recreating: "
	lines := strings.Split(strings.TrimSuffix(stderr.String(), "\n"), "\n")
	if len(lines) != 1 || !strings.HasPrefix(lines[0], want) {
		t.Errorf("stderr = %q, want one line starting %q", stderr.String(), want)
	}
}
