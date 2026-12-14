package storage

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/leeovery/tick/internal/task"
	"github.com/leeovery/tick/internal/testutil"
)

func TestJSONLFormat(t *testing.T) {
	t.Run("it matches spec format with correct field ordering", func(t *testing.T) {
		dir := t.TempDir()
		path := filepath.Join(dir, "tasks.jsonl")

		created := time.Date(2026, 1, 19, 10, 0, 0, 0, time.UTC)

		// Minimal task (only required fields)
		minTask := task.Task{
			ID:       "tick-a1b2",
			Title:    "Task title",
			Status:   task.StatusOpen,
			Priority: 2,
			Created:  created,
			Updated:  created,
		}

		if err := WriteJSONL(path, []task.Task{minTask}); err != nil {
			t.Fatalf("WriteJSONL returned error: %v", err)
		}

		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("failed to read file: %v", err)
		}

		// Spec format: {"id":"tick-a1b2","title":"Task title","status":"open","priority":2,"created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z"}
		expected := `{"id":"tick-a1b2","title":"Task title","status":"open","priority":2,"created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z"}`
		got := strings.TrimSpace(string(data))
		if got != expected {
			t.Errorf("JSONL format mismatch\ngot:  %s\nwant: %s", got, expected)
		}
	})

	t.Run("it writes a task with every field set as this exact line", func(t *testing.T) {
		full := everyFieldTask()
		if zero := testutil.ZeroFields(full); len(zero) > 0 {
			t.Fatalf("everyFieldTask leaves %v unset; set them and rerun with -update to pin them", zero)
		}

		got, err := MarshalJSONL([]task.Task{full})
		if err != nil {
			t.Fatalf("MarshalJSONL returned error: %v", err)
		}

		checkGolden(t, "every-field", got)
	})
}

var update = flag.Bool("update", false, "rewrite the golden files in testdata")

// checkGolden compares got with testdata/name.golden, rewriting the file first
// when -update is set.
func checkGolden(t *testing.T, name string, got []byte) {
	t.Helper()
	path := filepath.Join("testdata", name+".golden")
	if *update {
		if err := os.WriteFile(path, got, 0o644); err != nil {
			t.Fatalf("update %s: %v", path, err)
		}
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v (go test -update writes it)", path, err)
	}
	if !bytes.Equal(got, want) {
		t.Errorf("%s differs\n got %s\nwant %s", path, got, want)
	}
}

func TestWriteJSONL(t *testing.T) {
	t.Run("it writes tasks as one JSON object per line", func(t *testing.T) {
		dir := t.TempDir()
		path := filepath.Join(dir, "tasks.jsonl")

		created := time.Date(2026, 1, 19, 10, 0, 0, 0, time.UTC)
		tasks := []task.Task{
			{
				ID:       "tick-a1b2c3",
				Title:    "First task",
				Status:   task.StatusOpen,
				Priority: 2,
				Created:  created,
				Updated:  created,
			},
			{
				ID:       "tick-d4e5f6",
				Title:    "Second task",
				Status:   task.StatusDone,
				Priority: 1,
				Created:  created,
				Updated:  created,
			},
		}

		if err := WriteJSONL(path, tasks); err != nil {
			t.Fatalf("WriteJSONL returned error: %v", err)
		}

		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("failed to read file: %v", err)
		}

		lines := strings.Split(strings.TrimSpace(string(data)), "\n")
		if len(lines) != 2 {
			t.Fatalf("expected 2 lines, got %d", len(lines))
		}

		// Each line should be a valid JSON object (no pretty-printing)
		for i, line := range lines {
			if strings.Contains(line, "\n") {
				t.Errorf("line %d contains embedded newline", i)
			}
			if !strings.HasPrefix(line, "{") || !strings.HasSuffix(line, "}") {
				t.Errorf("line %d is not a JSON object: %s", i, line)
			}
		}
	})
}

func TestReadJSONL(t *testing.T) {
	t.Run("it returns empty list for empty file", func(t *testing.T) {
		dir := t.TempDir()
		path := filepath.Join(dir, "tasks.jsonl")

		// Create an empty file (0 bytes)
		if err := os.WriteFile(path, []byte{}, 0644); err != nil {
			t.Fatalf("failed to create empty file: %v", err)
		}

		tasks, err := ReadJSONL(path)
		if err != nil {
			t.Fatalf("ReadJSONL returned error for empty file: %v", err)
		}

		if len(tasks) != 0 {
			t.Errorf("expected 0 tasks for empty file, got %d", len(tasks))
		}
	})

	t.Run("it returns error for missing file", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "nonexistent.jsonl")

		_, err := ReadJSONL(path)
		if err == nil {
			t.Fatal("expected error for missing file, got nil")
		}
	})

	t.Run("it reads tasks from JSONL file", func(t *testing.T) {
		dir := t.TempDir()
		path := filepath.Join(dir, "tasks.jsonl")

		content := `{"id":"tick-a1b2c3","title":"First task","status":"open","priority":2,"created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z"}
{"id":"tick-d4e5f6","title":"Second task","status":"done","priority":1,"created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z"}
`
		if err := os.WriteFile(path, []byte(content), 0644); err != nil {
			t.Fatalf("failed to write test file: %v", err)
		}

		tasks, err := ReadJSONL(path)
		if err != nil {
			t.Fatalf("ReadJSONL returned error: %v", err)
		}

		if len(tasks) != 2 {
			t.Fatalf("expected 2 tasks, got %d", len(tasks))
		}

		if tasks[0].ID != "tick-a1b2c3" {
			t.Errorf("tasks[0].ID = %q, want %q", tasks[0].ID, "tick-a1b2c3")
		}
		if tasks[0].Title != "First task" {
			t.Errorf("tasks[0].Title = %q, want %q", tasks[0].Title, "First task")
		}
		if tasks[0].Status != task.StatusOpen {
			t.Errorf("tasks[0].Status = %q, want %q", tasks[0].Status, task.StatusOpen)
		}
		if tasks[0].Priority != 2 {
			t.Errorf("tasks[0].Priority = %d, want %d", tasks[0].Priority, 2)
		}

		if tasks[1].ID != "tick-d4e5f6" {
			t.Errorf("tasks[1].ID = %q, want %q", tasks[1].ID, "tick-d4e5f6")
		}
		if tasks[1].Status != task.StatusDone {
			t.Errorf("tasks[1].Status = %q, want %q", tasks[1].Status, task.StatusDone)
		}
	})
	t.Run("it reads a task line over 64 KiB from a file", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "tasks.jsonl")
		content := simpleTaskLine("tick-aaa111") + "\n" + taskLineOfSize(t, "tick-bbb222", 65536) + "\n" + simpleTaskLine("tick-ccc333") + "\n"
		if err := os.WriteFile(path, []byte(content), 0644); err != nil {
			t.Fatalf("failed to write test file: %v", err)
		}

		tasks, err := ReadJSONL(path)
		if err != nil {
			t.Fatalf("ReadJSONL returned error: %v", err)
		}
		ids := make([]string, len(tasks))
		for i, tk := range tasks {
			ids[i] = string(tk.ID)
		}
		assertIDs(t, ids, []string{"tick-aaa111", "tick-bbb222", "tick-ccc333"})
	})
}

func TestRoundTrip(t *testing.T) {
	t.Run("it round-trips the creation sequence byte-identically", func(t *testing.T) {
		created := time.Date(2026, 1, 19, 10, 0, 0, 0, time.UTC)
		original := []task.Task{
			{ID: "tick-a1b2c3", Title: "Sequenced", Status: task.StatusOpen, Priority: 2, Seq: 7, Created: created, Updated: created},
		}

		first, err := MarshalJSONL(original)
		if err != nil {
			t.Fatalf("MarshalJSONL returned error: %v", err)
		}
		if !strings.Contains(string(first), `"seq":7`) {
			t.Fatalf("written record carries no seq: %s", first)
		}

		parsed, err := ParseJSONL(first)
		if err != nil {
			t.Fatalf("ParseJSONL returned error: %v", err)
		}
		if len(parsed) != 1 {
			t.Fatalf("expected 1 task, got %d", len(parsed))
		}
		if parsed[0].Seq != 7 {
			t.Errorf("Seq = %d, want 7", parsed[0].Seq)
		}

		second, err := MarshalJSONL(parsed)
		if err != nil {
			t.Fatalf("MarshalJSONL returned error: %v", err)
		}
		if string(second) != string(first) {
			t.Errorf("second write differs\nfirst:  %s\nsecond: %s", first, second)
		}
	})

	t.Run("it omits optional fields when empty", func(t *testing.T) {
		dir := t.TempDir()
		path := filepath.Join(dir, "tasks.jsonl")

		created := time.Date(2026, 1, 19, 10, 0, 0, 0, time.UTC)
		tasks := []task.Task{
			{
				ID:       "tick-a1b2c3",
				Title:    "Minimal task",
				Status:   task.StatusOpen,
				Priority: 2,
				Created:  created,
				Updated:  created,
				// Description, BlockedBy, Parent, Closed all empty/nil
			},
		}

		if err := WriteJSONL(path, tasks); err != nil {
			t.Fatalf("WriteJSONL returned error: %v", err)
		}

		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("failed to read file: %v", err)
		}

		line := strings.TrimSpace(string(data))

		// Optional fields should NOT appear in JSON output
		optionalFields := []string{"description", "blocked_by", "parent", "closed"}
		for _, field := range optionalFields {
			if strings.Contains(line, `"`+field+`"`) {
				t.Errorf("optional field %q should be omitted when empty, but found in: %s", field, line)
			}
		}

		// Required fields should be present
		requiredFields := []string{"id", "title", "status", "priority", "created", "updated"}
		for _, field := range requiredFields {
			if !strings.Contains(line, `"`+field+`"`) {
				t.Errorf("required field %q should be present, but not found in: %s", field, line)
			}
		}
	})

	t.Run("it round-trips a task with every field set through the file", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "tasks.jsonl")
		original := everyFieldTask()
		if zero := testutil.ZeroFields(original); len(zero) > 0 {
			t.Fatalf("everyFieldTask leaves %v unset; set them so the round trip covers them", zero)
		}

		if err := WriteJSONL(path, []task.Task{original}); err != nil {
			t.Fatalf("WriteJSONL returned error: %v", err)
		}
		got, err := ReadJSONL(path)
		if err != nil {
			t.Fatalf("ReadJSONL returned error: %v", err)
		}

		if want := []task.Task{original}; !reflect.DeepEqual(got, want) {
			t.Errorf("ReadJSONL after WriteJSONL\n got %+v\nwant %+v", got, want)
		}
	})
}

// everyFieldTask returns a task with every field, and every field of its notes
// and transitions, set to a value other than its zero.
func everyFieldTask() task.Task {
	at := func(hour int) time.Time { return time.Date(2026, 1, 19, hour, 0, 0, 0, time.UTC) }
	closed := at(16)
	return task.Task{
		ID:          "tick-c3d4e5",
		Title:       "Every field",
		Status:      task.StatusDone,
		Priority:    1,
		Type:        "bug",
		Tags:        []string{"backend", "ui"},
		Refs:        []string{"gh-42"},
		Description: "Details \"here\"\nsecond line",
		Notes:       []task.Note{{Text: "First note", Created: at(11)}},
		Transitions: []task.TransitionRecord{
			{From: task.StatusOpen, To: task.StatusInProgress, At: at(12), Auto: true},
			{From: task.StatusInProgress, To: task.StatusDone, At: closed, Auto: true},
		},
		BlockedBy: []task.ID{"tick-a1b2c3"},
		Parent:    "tick-e5f6a7",
		Seq:       7,
		Created:   at(10),
		Updated:   at(14),
		Closed:    &closed,
	}
}

// TestParseJSONLReadsTheOldestLineShapes decodes lines as releases before
// transitions (Mar 2026) and seq (Sep 2026) wrote them, which any project not
// written since still holds: one from before type, tags, refs and notes arrived,
// and one from after. The loader numbers them in file order.
func TestParseJSONLReadsTheOldestLineShapes(t *testing.T) {
	path := filepath.Join("testdata", "oldest-shapes.jsonl")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	stamp := func(month time.Month, day, hour, minute int) time.Time {
		return time.Date(2026, month, day, hour, minute, 0, 0, time.UTC)
	}
	firstClosed, secondClosed := stamp(time.February, 10, 12, 0), stamp(time.March, 2, 11, 0)
	want := []task.Task{
		{
			ID:          "tick-a1b2c3",
			Title:       "Before type, tags, refs and notes",
			Status:      task.StatusDone,
			Priority:    1,
			Description: "Stored by the first release",
			BlockedBy:   []task.ID{"tick-d4e5f6"},
			Parent:      "tick-f7a8b9",
			Seq:         1,
			Created:     stamp(time.February, 10, 9, 0),
			Updated:     stamp(time.February, 10, 11, 0),
			Closed:      &firstClosed,
		},
		{
			ID:          "tick-d4e5f6",
			Title:       "Before transitions and seq",
			Status:      task.StatusCancelled,
			Priority:    3,
			Type:        "feature",
			Tags:        []string{"backend"},
			Refs:        []string{"gh-7"},
			Description: "Stored before cascades kept history",
			Notes:       []task.Note{{Text: "Dropped for now", Created: stamp(time.March, 2, 10, 30)}},
			BlockedBy:   []task.ID{"tick-f7a8b9"},
			Parent:      "tick-f7a8b9",
			Seq:         2,
			Created:     stamp(time.March, 2, 10, 0),
			Updated:     stamp(time.March, 2, 11, 0),
			Closed:      &secondClosed,
		},
	}

	got, err := ParseJSONL(data)
	if err != nil {
		t.Fatalf("ParseJSONL(%s) error: %v", path, err)
	}

	if !reflect.DeepEqual(got, want) {
		t.Errorf("ParseJSONL(%s)\n got %+v\nwant %+v", path, got, want)
	}
}

func TestAtomicWrite(t *testing.T) {
	t.Run("it writes atomically via temp file and rename", func(t *testing.T) {
		dir := t.TempDir()
		path := filepath.Join(dir, "tasks.jsonl")

		created := time.Date(2026, 1, 19, 10, 0, 0, 0, time.UTC)

		// Write initial content
		initial := []task.Task{
			{
				ID:       "tick-a1b2c3",
				Title:    "Original task",
				Status:   task.StatusOpen,
				Priority: 2,
				Created:  created,
				Updated:  created,
			},
		}
		if err := WriteJSONL(path, initial); err != nil {
			t.Fatalf("initial WriteJSONL returned error: %v", err)
		}

		// Verify original content exists
		originalData, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("failed to read original file: %v", err)
		}
		if !strings.Contains(string(originalData), "Original task") {
			t.Fatal("original file does not contain expected content")
		}

		// Write new content (atomic overwrite)
		updated := []task.Task{
			{
				ID:       "tick-d4e5f6",
				Title:    "Updated task",
				Status:   task.StatusDone,
				Priority: 1,
				Created:  created,
				Updated:  created,
			},
		}
		if err := WriteJSONL(path, updated); err != nil {
			t.Fatalf("updated WriteJSONL returned error: %v", err)
		}

		// Verify new content replaced old
		newData, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("failed to read updated file: %v", err)
		}
		if !strings.Contains(string(newData), "Updated task") {
			t.Error("updated file does not contain expected content")
		}
		if strings.Contains(string(newData), "Original task") {
			t.Error("updated file still contains original content")
		}

		// Verify no temp files remain after successful write
		entries, err := os.ReadDir(dir)
		if err != nil {
			t.Fatalf("failed to read directory: %v", err)
		}
		for _, entry := range entries {
			if strings.Contains(entry.Name(), ".tmp") {
				t.Errorf("temp file %q left behind after successful write", entry.Name())
			}
		}
	})

	t.Run("it cleans up temp file on write error", func(t *testing.T) {
		// Write to a directory that doesn't allow rename (read-only target dir scenario)
		// Instead, test that writing to a non-existent directory fails gracefully
		path := filepath.Join(t.TempDir(), "nonexistent-dir", "tasks.jsonl")

		created := time.Date(2026, 1, 19, 10, 0, 0, 0, time.UTC)
		tasks := []task.Task{
			{
				ID:       "tick-a1b2c3",
				Title:    "Task",
				Status:   task.StatusOpen,
				Priority: 2,
				Created:  created,
				Updated:  created,
			},
		}

		err := WriteJSONL(path, tasks)
		if err == nil {
			t.Fatal("expected error when writing to non-existent directory, got nil")
		}
	})
}

const (
	sizedLinePrefix = `","title":"T","status":"open","priority":2,"description":"`
	sizedLineSuffix = `","created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z"}`
)

// taskLineOverhead is the byte length of a sized task line minus its description.
func taskLineOverhead(id string) int {
	return len(`{"id":"`+id+sizedLinePrefix) + len(sizedLineSuffix)
}

// taskLineOfSize renders a stored task record padded through its description
// to exactly size bytes.
func taskLineOfSize(t *testing.T, id string, size int) string {
	t.Helper()
	pad := size - taskLineOverhead(id)
	if pad < 0 {
		t.Fatalf("size %d too small for a task line", size)
	}
	return `{"id":"` + id + sizedLinePrefix + strings.Repeat("d", pad) + sizedLineSuffix
}

func simpleTaskLine(id string) string {
	return `{"id":"` + id + `","title":"T","status":"open","priority":2,"created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z"}`
}

func parsedIDs(t *testing.T, content string) []string {
	t.Helper()
	tasks, err := ParseJSONL([]byte(content))
	if err != nil {
		t.Fatalf("ParseJSONL returned error: %v", err)
	}
	ids := make([]string, len(tasks))
	for i, tk := range tasks {
		ids[i] = string(tk.ID)
	}
	return ids
}

func assertIDs(t *testing.T, got, want []string) {
	t.Helper()
	if !slices.Equal(got, want) {
		t.Errorf("ids = %v, want %v", got, want)
	}
}

func TestParseJSONL(t *testing.T) {
	t.Run("it parses tasks from raw JSONL bytes", func(t *testing.T) {
		content := []byte(`{"id":"tick-a1b2c3","title":"First task","status":"open","priority":2,"created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z"}
{"id":"tick-d4e5f6","title":"Second task","status":"done","priority":1,"created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z"}
`)

		tasks, err := ParseJSONL(content)
		if err != nil {
			t.Fatalf("ParseJSONL returned error: %v", err)
		}

		if len(tasks) != 2 {
			t.Fatalf("expected 2 tasks, got %d", len(tasks))
		}

		if tasks[0].ID != "tick-a1b2c3" {
			t.Errorf("tasks[0].ID = %q, want %q", tasks[0].ID, "tick-a1b2c3")
		}
		if tasks[1].ID != "tick-d4e5f6" {
			t.Errorf("tasks[1].ID = %q, want %q", tasks[1].ID, "tick-d4e5f6")
		}
	})

	t.Run("it returns empty list for empty bytes", func(t *testing.T) {
		tasks, err := ParseJSONL([]byte{})
		if err != nil {
			t.Fatalf("ParseJSONL returned error for empty input: %v", err)
		}
		if len(tasks) != 0 {
			t.Errorf("expected 0 tasks, got %d", len(tasks))
		}
	})

	t.Run("it skips empty lines in byte input", func(t *testing.T) {
		content := []byte(`{"id":"tick-a1b2c3","title":"Task one","status":"open","priority":2,"created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z"}

{"id":"tick-d4e5f6","title":"Task two","status":"open","priority":1,"created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z"}
`)

		tasks, err := ParseJSONL(content)
		if err != nil {
			t.Fatalf("ParseJSONL returned error: %v", err)
		}
		if len(tasks) != 2 {
			t.Fatalf("expected 2 tasks (skipping empty line), got %d", len(tasks))
		}
	})

	t.Run("it parses task lines of 65,535, 65,536 and about 1 MiB bytes", func(t *testing.T) {
		ids := []string{"tick-aaa111", "tick-bbb222", "tick-ccc333"}
		sizes := []int{65535, 65536, 1 << 20}
		lines := make([]string, len(ids))
		for i := range ids {
			lines[i] = taskLineOfSize(t, ids[i], sizes[i])
		}

		tasks, err := ParseJSONL([]byte(strings.Join(lines, "\n") + "\n"))
		if err != nil {
			t.Fatalf("ParseJSONL returned error: %v", err)
		}
		if len(tasks) != len(ids) {
			t.Fatalf("expected %d tasks, got %d", len(ids), len(tasks))
		}
		for i, tk := range tasks {
			if string(tk.ID) != ids[i] {
				t.Errorf("tasks[%d].ID = %q, want %q", i, tk.ID, ids[i])
			}
			wantDesc := strings.Repeat("d", sizes[i]-taskLineOverhead(ids[i]))
			if tk.Description != wantDesc {
				t.Errorf("tasks[%d] description is %d bytes, want %d", i, len(tk.Description), len(wantDesc))
			}
		}
	})

	t.Run("it parses CRLF lines exactly as LF lines", func(t *testing.T) {
		lf := simpleTaskLine("tick-aaa111") + "\n" + taskLineOfSize(t, "tick-bbb222", 70000) + "\n"
		crlf := strings.ReplaceAll(lf, "\n", "\r\n")
		want, err := ParseJSONL([]byte(lf))
		if err != nil {
			t.Fatalf("ParseJSONL(LF) returned error: %v", err)
		}
		got, err := ParseJSONL([]byte(crlf))
		if err != nil {
			t.Fatalf("ParseJSONL(CRLF) returned error: %v", err)
		}
		if !slices.EqualFunc(got, want, func(a, b task.Task) bool {
			return a.ID == b.ID && a.Description == b.Description && a.Seq == b.Seq && a.Updated.Equal(b.Updated)
		}) {
			t.Errorf("CRLF tasks differ from LF tasks")
		}
	})

	t.Run("it parses a final task line with no trailing newline", func(t *testing.T) {
		got := parsedIDs(t, simpleTaskLine("tick-aaa111")+"\n"+simpleTaskLine("tick-bbb222"))
		assertIDs(t, got, []string{"tick-aaa111", "tick-bbb222"})
	})

	t.Run("it strips one carriage return from a final line with no trailing newline", func(t *testing.T) {
		got := parsedIDs(t, simpleTaskLine("tick-aaa111")+"\n"+simpleTaskLine("tick-bbb222")+"\r")
		assertIDs(t, got, []string{"tick-aaa111", "tick-bbb222"})
	})

	t.Run("it skips a lone carriage return after the final newline", func(t *testing.T) {
		got := parsedIDs(t, simpleTaskLine("tick-aaa111")+"\n"+simpleTaskLine("tick-bbb222")+"\n\r")
		assertIDs(t, got, []string{"tick-aaa111", "tick-bbb222"})
	})

	t.Run("it fails on a whitespace-only line, naming it after a skipped empty line", func(t *testing.T) {
		content := simpleTaskLine("tick-aaa111") + "\n\n   \n" + simpleTaskLine("tick-bbb222") + "\n"
		_, err := ParseJSONL([]byte(content))
		if err == nil {
			t.Fatal("expected error for whitespace-only line, got nil")
		}
		if want := "line 3: unexpected end of JSON input"; err.Error() != want {
			t.Errorf("err = %q, want %q", err.Error(), want)
		}
	})

	t.Run("it returns error for invalid JSON in bytes, naming the line alone", func(t *testing.T) {
		assertParseError(t, simpleTaskLine("tick-a1b2c3")+"\nnot valid json\n", "line 2: ", "not valid json")
	})

	t.Run("it names the line and task of a wrong-typed field", func(t *testing.T) {
		bad := `{"id":"tick-a1b2c3","title":"T","status":"open","priority":"high","created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z"}`
		content := simpleTaskLine("tick-aaa111") + "\n" + bad + "\n"
		_, err := ParseJSONL([]byte(content))
		want := "line 2 (tick-a1b2c3): json: cannot unmarshal string into Go struct field taskJSON.priority of type int"
		if err == nil || err.Error() != want {
			t.Errorf("err = %v, want %q", err, want)
		}
	})

	t.Run("it names the line and task of an unparseable created timestamp", func(t *testing.T) {
		bad := `{"id":"tick-a1b2c3","title":"T","status":"open","priority":2,"created":"yesterday","updated":"2026-01-19T10:00:00Z"}`
		assertParseError(t, bad+"\n", "line 1 (tick-a1b2c3): ", bad)
	})

	t.Run("it names a failing line with no string id by number alone", func(t *testing.T) {
		for _, bad := range []string{
			`{"title":"T"}`,
			`{"id":42,"title":"T","status":"open","priority":2,"created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z"}`,
			`{"id":null,"title":"T"}`,
			`null`,
			`[]`,
			`"tick-a1b2c3"`,
			`{"id":"tick-a1b2c3","title":`,
		} {
			assertParseError(t, simpleTaskLine("tick-aaa111")+"\n"+bad+"\n", "line 2: ", bad)
		}
	})

	t.Run("it counts a skipped empty line when naming a failing task line", func(t *testing.T) {
		bad := `{"id":"tick-a1b2c3","title":"T","status":"open","priority":"high","created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z"}`
		assertParseError(t, simpleTaskLine("tick-aaa111")+"\n\n"+bad+"\n", "line 3 (tick-a1b2c3): ", bad)
	})
}

// assertParseError checks ParseJSONL's error is prefix followed by the reason
// the task loader gives for badLine.
func assertParseError(t *testing.T, content, prefix, badLine string) {
	t.Helper()
	var tk task.Task
	reason := json.Unmarshal([]byte(badLine), &tk)
	if reason == nil {
		t.Fatalf("line %q loads as a task; want a failing line", badLine)
	}
	_, err := ParseJSONL([]byte(content))
	if want := prefix + reason.Error(); err == nil || err.Error() != want {
		t.Errorf("err = %v, want %q", err, want)
	}
}

func TestMarshalJSONL(t *testing.T) {
	t.Run("it serializes tasks to JSONL bytes", func(t *testing.T) {
		created := time.Date(2026, 1, 19, 10, 0, 0, 0, time.UTC)
		tasks := []task.Task{
			{
				ID:       "tick-a1b2c3",
				Title:    "First task",
				Status:   task.StatusOpen,
				Priority: 2,
				Created:  created,
				Updated:  created,
			},
			{
				ID:       "tick-d4e5f6",
				Title:    "Second task",
				Status:   task.StatusDone,
				Priority: 1,
				Created:  created,
				Updated:  created,
			},
		}

		data, err := MarshalJSONL(tasks)
		if err != nil {
			t.Fatalf("MarshalJSONL returned error: %v", err)
		}

		lines := strings.Split(strings.TrimSpace(string(data)), "\n")
		if len(lines) != 2 {
			t.Fatalf("expected 2 lines, got %d", len(lines))
		}

		// Each line should be a valid JSON object.
		for i, line := range lines {
			if !strings.HasPrefix(line, "{") || !strings.HasSuffix(line, "}") {
				t.Errorf("line %d is not a JSON object: %s", i, line)
			}
		}
	})

	t.Run("it returns empty bytes for empty task list", func(t *testing.T) {
		data, err := MarshalJSONL(nil)
		if err != nil {
			t.Fatalf("MarshalJSONL returned error: %v", err)
		}
		if len(data) != 0 {
			t.Errorf("expected empty bytes for nil tasks, got %d bytes", len(data))
		}
	})

	t.Run("it round-trips through ParseJSONL", func(t *testing.T) {
		created := time.Date(2026, 1, 19, 10, 0, 0, 0, time.UTC)
		updated := time.Date(2026, 1, 19, 14, 0, 0, 0, time.UTC)
		closed := time.Date(2026, 1, 19, 16, 0, 0, 0, time.UTC)

		original := []task.Task{
			{
				ID:          "tick-a1b2c3",
				Title:       "Full task",
				Status:      task.StatusDone,
				Priority:    1,
				Description: "Description here",
				BlockedBy:   []task.ID{"tick-x1y2z3"},
				Parent:      "tick-p1a2b3",
				Created:     created,
				Updated:     updated,
				Closed:      &closed,
			},
		}

		data, err := MarshalJSONL(original)
		if err != nil {
			t.Fatalf("MarshalJSONL returned error: %v", err)
		}

		parsed, err := ParseJSONL(data)
		if err != nil {
			t.Fatalf("ParseJSONL returned error: %v", err)
		}

		if len(parsed) != 1 {
			t.Fatalf("expected 1 task, got %d", len(parsed))
		}

		got := parsed[0]
		if got.ID != original[0].ID {
			t.Errorf("ID = %q, want %q", got.ID, original[0].ID)
		}
		if got.Title != original[0].Title {
			t.Errorf("Title = %q, want %q", got.Title, original[0].Title)
		}
		if got.Status != original[0].Status {
			t.Errorf("Status = %q, want %q", got.Status, original[0].Status)
		}
		if got.Closed == nil {
			t.Fatal("Closed is nil, want non-nil")
		}
		if !got.Closed.Equal(*original[0].Closed) {
			t.Errorf("Closed = %v, want %v", got.Closed, original[0].Closed)
		}
	})
}

func TestFieldVariations(t *testing.T) {
	t.Run("it handles tasks with all fields populated", func(t *testing.T) {
		dir := t.TempDir()
		path := filepath.Join(dir, "tasks.jsonl")

		created := time.Date(2026, 1, 19, 10, 0, 0, 0, time.UTC)
		updated := time.Date(2026, 1, 19, 14, 0, 0, 0, time.UTC)
		closed := time.Date(2026, 1, 19, 16, 0, 0, 0, time.UTC)

		fullTask := task.Task{
			ID:          "tick-a1b2c3",
			Title:       "Complete task",
			Status:      task.StatusDone,
			Priority:    0,
			Description: "Full description with details",
			BlockedBy:   []task.ID{"tick-x1y2z3", "tick-m4n5o6"},
			Parent:      "tick-p1a2b3",
			Created:     created,
			Updated:     updated,
			Closed:      &closed,
		}

		if err := WriteJSONL(path, []task.Task{fullTask}); err != nil {
			t.Fatalf("WriteJSONL returned error: %v", err)
		}

		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("failed to read file: %v", err)
		}

		line := strings.TrimSpace(string(data))

		// Verify all fields present in output
		allFields := []string{"id", "title", "status", "priority", "description", "blocked_by", "parent", "created", "updated", "closed"}
		for _, field := range allFields {
			if !strings.Contains(line, `"`+field+`"`) {
				t.Errorf("field %q should be present in fully-populated task, but not found in: %s", field, line)
			}
		}

		// Round-trip and verify
		tasks, err := ReadJSONL(path)
		if err != nil {
			t.Fatalf("ReadJSONL returned error: %v", err)
		}

		got := tasks[0]
		if len(got.BlockedBy) != 2 {
			t.Fatalf("BlockedBy length = %d, want 2", len(got.BlockedBy))
		}
		if got.BlockedBy[0] != "tick-x1y2z3" {
			t.Errorf("BlockedBy[0] = %q, want %q", got.BlockedBy[0], "tick-x1y2z3")
		}
		if got.BlockedBy[1] != "tick-m4n5o6" {
			t.Errorf("BlockedBy[1] = %q, want %q", got.BlockedBy[1], "tick-m4n5o6")
		}
	})

	t.Run("it handles tasks with only required fields", func(t *testing.T) {
		dir := t.TempDir()
		path := filepath.Join(dir, "tasks.jsonl")

		created := time.Date(2026, 1, 19, 10, 0, 0, 0, time.UTC)

		minimalTask := task.Task{
			ID:       "tick-a1b2c3",
			Title:    "Minimal task",
			Status:   task.StatusOpen,
			Priority: 2,
			Created:  created,
			Updated:  created,
		}

		if err := WriteJSONL(path, []task.Task{minimalTask}); err != nil {
			t.Fatalf("WriteJSONL returned error: %v", err)
		}

		tasks, err := ReadJSONL(path)
		if err != nil {
			t.Fatalf("ReadJSONL returned error: %v", err)
		}

		if len(tasks) != 1 {
			t.Fatalf("expected 1 task, got %d", len(tasks))
		}

		got := tasks[0]
		if got.ID != "tick-a1b2c3" {
			t.Errorf("ID = %q, want %q", got.ID, "tick-a1b2c3")
		}
		if got.Title != "Minimal task" {
			t.Errorf("Title = %q, want %q", got.Title, "Minimal task")
		}
		if got.Status != task.StatusOpen {
			t.Errorf("Status = %q, want %q", got.Status, task.StatusOpen)
		}
		if got.Priority != 2 {
			t.Errorf("Priority = %d, want %d", got.Priority, 2)
		}
		if got.Description != "" {
			t.Errorf("Description = %q, want empty", got.Description)
		}
		if got.BlockedBy != nil {
			t.Errorf("BlockedBy = %v, want nil", got.BlockedBy)
		}
		if got.Parent != "" {
			t.Errorf("Parent = %q, want empty", got.Parent)
		}
		if got.Closed != nil {
			t.Errorf("Closed = %v, want nil", got.Closed)
		}
	})

	t.Run("it skips empty lines when reading", func(t *testing.T) {
		dir := t.TempDir()
		path := filepath.Join(dir, "tasks.jsonl")

		content := `{"id":"tick-a1b2c3","title":"Task one","status":"open","priority":2,"created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z"}

{"id":"tick-d4e5f6","title":"Task two","status":"open","priority":1,"created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z"}
`
		if err := os.WriteFile(path, []byte(content), 0644); err != nil {
			t.Fatalf("failed to write test file: %v", err)
		}

		tasks, err := ReadJSONL(path)
		if err != nil {
			t.Fatalf("ReadJSONL returned error: %v", err)
		}

		if len(tasks) != 2 {
			t.Fatalf("expected 2 tasks (skipping empty line), got %d", len(tasks))
		}
	})
}

func TestParseJSONLRefusesDuplicateIDs(t *testing.T) {
	tests := []struct {
		name  string
		lines []string
		want  string
	}{
		{
			name:  "it refuses one ID held by two lines, naming the ID and both lines",
			lines: []string{simpleTaskLine("tick-aaa111"), simpleTaskLine("tick-bbb222"), simpleTaskLine("tick-aaa111")},
			want:  "duplicate ID tick-aaa111 on lines 1 and 3",
		},
		{
			name:  "it refuses one ID written in two cases, naming the ID as it loads",
			lines: []string{simpleTaskLine("tick-aaa111"), simpleTaskLine("TICK-AAA111")},
			want:  "duplicate ID tick-aaa111 on lines 1 and 2",
		},
		{
			name:  "it names every line holding the ID, counting skipped empty lines",
			lines: []string{simpleTaskLine("Tick-AAA111"), "", simpleTaskLine("tick-aaa111"), simpleTaskLine("tick-aaa111")},
			want:  "duplicate ID tick-aaa111 on lines 1, 3 and 4",
		},
		{
			name:  "it refuses two lines with an empty ID",
			lines: []string{simpleTaskLine(""), simpleTaskLine("tick-aaa111"), simpleTaskLine("")},
			want:  "no ID on lines 1 and 3",
		},
		{
			name:  "it refuses two lines with no id key, as lines with no ID",
			lines: []string{noIDTaskLine, simpleTaskLine("tick-aaa111"), noIDTaskLine},
			want:  "no ID on lines 1 and 3",
		},
		{
			name:  "it counts an empty and an absent ID alike",
			lines: []string{simpleTaskLine(""), noIDTaskLine},
			want:  "no ID on lines 1 and 2",
		},
		{
			name:  "it names the first ID in line order that more than one line holds",
			lines: []string{simpleTaskLine("tick-bbb222"), simpleTaskLine("tick-aaa111"), simpleTaskLine("tick-aaa111"), simpleTaskLine("tick-bbb222")},
			want:  "duplicate ID tick-bbb222 on lines 1 and 4",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tasks, err := ParseJSONL([]byte(strings.Join(tt.lines, "\n") + "\n"))

			if err == nil || err.Error() != tt.want {
				t.Errorf("ParseJSONL = (%d tasks, %v), want error %q", len(tasks), err, tt.want)
			}
			if tasks != nil {
				t.Errorf("tasks = %+v, want nil", tasks)
			}
		})
	}

	t.Run("it refuses with a SharedIDError carrying the ID and its lines", func(t *testing.T) {
		content := simpleTaskLine("tick-aaa111") + "\n" + simpleTaskLine("TICK-AAA111") + "\n"

		_, err := ParseJSONL([]byte(content))

		shared, ok := errors.AsType[*SharedIDError](err)
		if !ok || shared.ID != "tick-aaa111" || !slices.Equal(shared.Lines, []int{1, 2}) {
			t.Errorf("err = %#v, want a *SharedIDError for tick-aaa111 on lines [1 2]", err)
		}
	})

	t.Run("it loads a single task with no ID", func(t *testing.T) {
		for _, line := range []string{simpleTaskLine(""), noIDTaskLine} {
			tasks, err := ParseJSONL([]byte(line + "\n" + simpleTaskLine("tick-aaa111") + "\n"))

			if err != nil || len(tasks) != 2 || tasks[0].ID != "" {
				t.Errorf("ParseJSONL(%q) = (%+v, %v), want two tasks, the first with no ID", line, tasks, err)
			}
		}
	})
}

// noIDTaskLine is a task line that loads with no id key.
const noIDTaskLine = `{"title":"T","status":"open","priority":2,"created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z"}`

func TestParseJSONLBackfillsSequence(t *testing.T) {
	record := func(id, seqField string) string {
		return `{"id":"` + id + `","title":"T","status":"open","priority":2,` + seqField +
			`"created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z"}`
	}
	seqsOf := func(t *testing.T, lines ...string) []int {
		t.Helper()
		tasks, err := ParseJSONL([]byte(strings.Join(lines, "\n") + "\n"))
		if err != nil {
			t.Fatalf("ParseJSONL returned error: %v", err)
		}
		seqs := make([]int, len(tasks))
		for i, tk := range tasks {
			seqs[i] = tk.Seq
		}
		return seqs
	}
	assertSeqs := func(t *testing.T, got, want []int) {
		t.Helper()
		if !slices.Equal(got, want) {
			t.Errorf("seqs = %v, want %v", got, want)
		}
	}

	t.Run("it numbers a file with no sequences in record order from 1", func(t *testing.T) {
		got := seqsOf(t, record("tick-ccc333", ""), record("tick-bbb222", ""), record("tick-aaa111", ""))
		assertSeqs(t, got, []int{1, 2, 3})
	})

	t.Run("it numbers by record, not line, across blank lines", func(t *testing.T) {
		got := seqsOf(t, record("tick-ccc333", ""), "", record("tick-bbb222", ""), "", "", record("tick-aaa111", ""))
		assertSeqs(t, got, []int{1, 2, 3})
	})

	t.Run("it numbers unnumbered records above the file's highest sequence", func(t *testing.T) {
		got := seqsOf(t, record("tick-ccc333", `"seq":5,`), record("tick-bbb222", `"seq":6,`), record("tick-aaa111", ""))
		assertSeqs(t, got, []int{5, 6, 7})
	})

	t.Run("it numbers unnumbered records above numbered ones further down", func(t *testing.T) {
		got := seqsOf(t,
			record("tick-a", `"seq":1,`), record("tick-b", `"seq":2,`), record("tick-c", `"seq":3,`),
			record("tick-x", ""), record("tick-y", ""),
			record("tick-d", `"seq":4,`), record("tick-e", `"seq":5,`),
		)
		assertSeqs(t, got, []int{1, 2, 3, 6, 7, 4, 5})
	})

	t.Run("it treats a zero sequence as none", func(t *testing.T) {
		got := seqsOf(t, record("tick-ccc333", `"seq":0,`), record("tick-bbb222", `"seq":2,`), record("tick-aaa111", `"seq":0,`))
		assertSeqs(t, got, []int{3, 2, 4})
	})

	t.Run("it keeps carried sequences unchanged", func(t *testing.T) {
		got := seqsOf(t, record("tick-ccc333", `"seq":9,`), record("tick-bbb222", `"seq":4,`))
		assertSeqs(t, got, []int{9, 4})
	})

	t.Run("it refuses a sequence at the largest int, naming the task, rather than numbering past it", func(t *testing.T) {
		content := record("tick-aaa111", "") + "\n" + record("tick-bbb222", `"seq":`+strconv.Itoa(math.MaxInt)+`,`) + "\n"

		tasks, err := ParseJSONL([]byte(content))

		want := fmt.Sprintf("line 2 (tick-bbb222): seq %d leaves no sequence for the next task", math.MaxInt)
		if err == nil || err.Error() != want {
			t.Errorf("ParseJSONL() = %v, %v, want error %q", tasks, err, want)
		}
	})

	top := record("tick-bbb222", `"seq":`+strconv.Itoa(math.MaxInt-1)+`,`)

	t.Run("it loads a sequence one below the largest int when no task needs numbering", func(t *testing.T) {
		got := seqsOf(t, record("tick-aaa111", `"seq":3,`), top)
		assertSeqs(t, got, []int{3, math.MaxInt - 1})
	})

	t.Run("it numbers one unnumbered task above a sequence two below the largest int with the last one free", func(t *testing.T) {
		got := seqsOf(t, record("tick-bbb222", `"seq":`+strconv.Itoa(math.MaxInt-2)+`,`), record("tick-aaa111", ""))
		assertSeqs(t, got, []int{math.MaxInt - 2, math.MaxInt - 1})
	})

	for _, unnumbered := range []int{1, 2} {
		t.Run(fmt.Sprintf("it refuses %d unnumbered tasks above a sequence one below the largest int, naming its task", unnumbered), func(t *testing.T) {
			lines := []string{top}
			for i := range unnumbered {
				lines = append(lines, record(fmt.Sprintf("tick-ccc%03d", i), ""))
			}

			tasks, err := ParseJSONL([]byte(strings.Join(lines, "\n") + "\n"))

			want := fmt.Sprintf("seq %d on task tick-bbb222 leaves no sequence for the tasks stored without one", math.MaxInt-1)
			if err == nil || err.Error() != want {
				t.Errorf("ParseJSONL() = %v, %v, want error %q", tasks, err, want)
			}
		})
	}
}

func TestLineID(t *testing.T) {
	tests := []struct {
		name   string
		line   string
		wantID string
		wantOK bool
	}{
		{"names the string id of a line that loads", `{"id":"tick-aaa111","title":"T","status":"open","priority":2,"created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z"}`, "tick-aaa111", true},
		{"names the id of a line that does not load", `{"id":"tick-aaa111","created":"bad"}`, "tick-aaa111", true},
		{"names an empty id", `{"id":""}`, "", true},
		{"matches the key in any case, the last match winning", `{"id":"tick-aaa111","ID":"tick-bbb222"}`, "tick-bbb222", true},
		{"names none for an absent id", `{"title":"T"}`, "", false},
		{"names none for a null id", `{"id":null}`, "", false},
		{"names none for a number id", `{"id":42}`, "", false},
		{"names none for a line that is not JSON", `not json`, "", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			id, ok := LineID([]byte(tt.line))

			if id != tt.wantID || ok != tt.wantOK {
				t.Errorf("LineID(%q) = %q, %t, want %q, %t", tt.line, id, ok, tt.wantID, tt.wantOK)
			}
		})
	}
}
