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
	return setupTickProjectWithTasks(t, escapingOutputTasks(nil))
}

// escapingOutputTasks returns two open tasks, tick-aaa111 and tick-bbb222, with
// edit, when given, applied to tick-aaa111.
func escapingOutputTasks(edit func(*task.Task)) []task.Task {
	now := time.Date(2026, 12, 13, 10, 0, 0, 0, time.UTC)
	tasks := []task.Task{
		{ID: "tick-aaa111", Title: "Task", Status: task.StatusOpen, Priority: 2, Created: now, Updated: now},
		{ID: "tick-bbb222", Title: "Other", Status: task.StatusOpen, Priority: 2, Created: now, Updated: now},
	}
	if edit != nil {
		edit(&tasks[0])
	}
	return tasks
}

// projectWith returns the directory of a project holding
// escapingOutputTasks(edit).
func projectWith(t *testing.T, edit func(*task.Task)) string {
	t.Helper()
	dir, _ := setupTickProjectWithTasks(t, escapingOutputTasks(edit))
	return dir
}

func seededProjectDir(t *testing.T) string {
	t.Helper()
	return projectWith(t, nil)
}

func dependentProjectDir(t *testing.T) string {
	t.Helper()
	return projectWith(t, func(tk *task.Task) { tk.BlockedBy = []task.ID{"tick-bbb222"} })
}

func doneProjectDir(t *testing.T) string {
	t.Helper()
	return projectWith(t, func(tk *task.Task) { tk.Status = task.StatusDone })
}

func notedProjectDir(t *testing.T) string {
	t.Helper()
	return projectWith(t, func(tk *task.Task) { tk.Notes = []task.Note{{Text: "A note", Created: tk.Created}} })
}

func emptyDir(t *testing.T) string {
	t.Helper()
	return t.TempDir()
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
		{"dep remove", dependentProjectDir, []string{"dep", "remove", "tick-aaa111", "tick-bbb222"}},
		{"remove --force", seededProjectDir, []string{"remove", "tick-aaa111", "--force"}},
		{"ready", seededProjectDir, []string{"ready"}},
		{"blocked", dependentProjectDir, []string{"blocked"}},
		{"stats", seededProjectDir, []string{"stats"}},
		{"update", seededProjectDir, []string{"update", "tick-aaa111", "--title", "Renamed"}},
		{"done", seededProjectDir, []string{"done", "tick-aaa111"}},
		{"cancel", seededProjectDir, []string{"cancel", "tick-aaa111"}},
		{"reopen", doneProjectDir, []string{"reopen", "tick-aaa111"}},
		{"note add", seededProjectDir, []string{"note", "add", "tick-aaa111", "A note"}},
		{"note remove", notedProjectDir, []string{"note", "remove", "tick-aaa111", "1"}},
		{"dep tree", dependentProjectDir, []string{"dep", "tree"}},
		{"rebuild", seededProjectDir, []string{"rebuild"}},
		{"init", emptyDir, []string{"init"}},
		{"doctor", seededProjectDir, []string{"doctor"}},
		{"agent", emptyDir, []string{"agent"}},
		{"setup", emptyDir, []string{"setup"}},
		{"version", emptyDir, []string{"version"}},
		{"--version", emptyDir, []string{"--version"}},
		{"no command", emptyDir, nil},
		{"help", emptyDir, []string{"help"}},
		{"help --all", emptyDir, []string{"help", "--all"}},
		{"help list", emptyDir, []string{"help", "list"}},
		{"list --help", emptyDir, []string{"list", "--help"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := tt.project(t)
			var stderr bytes.Buffer
			app := &App{Stdout: failingWriter{}, Stderr: &stderr, Getwd: func() (string, error) { return dir, nil }, Clock: testClock}

			code := app.Run(t.Context(), append([]string{"tick"}, tt.args...))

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
	app := &App{Stdout: &stdout, Stderr: &stderr, Getwd: func() (string, error) { return dir, nil }, Clock: testClock}

	code := app.Run(t.Context(), []string{"tick", "list"})

	if code != 0 {
		t.Fatalf("tick list with a corrupt cache exited %d, want 0; stderr %q", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "tick-aaa111") {
		t.Errorf("stdout = %q, want the task listed", stdout.String())
	}
	const want = "warning: could not open cache.db, recreating it: "
	lines := strings.Split(strings.TrimSuffix(stderr.String(), "\n"), "\n")
	if len(lines) != 1 || !strings.HasPrefix(lines[0], want) {
		t.Errorf("stderr = %q, want one line starting %q", stderr.String(), want)
	}
}
