package doctor

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/leeovery/tick/internal/jsonl"
	"github.com/leeovery/tick/internal/storage"
	"github.com/leeovery/tick/internal/task"
	"github.com/leeovery/tick/internal/testutil"
)

func TestScanJSONLines(t *testing.T) {
	t.Run("it returns error for missing file", func(t *testing.T) {
		tickDir := setupTickDir(t)

		err := ScanJSONLines(tickDir, nil).Err

		if err == nil {
			t.Fatal("ScanJSONLines(tickDir, nil).Err = nil, want an error for a missing file")
		}
	})

	t.Run("it returns empty slice for empty file", func(t *testing.T) {
		tickDir := setupTickDir(t)
		writeJSONL(t, tickDir, []byte{})

		scan := ScanJSONLines(tickDir, nil)
		lines, err := scan.Lines, scan.Err

		if err != nil {
			t.Fatalf("ScanJSONLines(tickDir, nil) error = %v", err)
		}
		if len(lines) != 0 {
			t.Errorf("len(lines) = %d, want 0 lines", len(lines))
		}
	})

	t.Run("it skips blank lines and maintains correct line numbers", func(t *testing.T) {
		tickDir := setupTickDir(t)
		// Line 1: valid JSON, Line 2: blank, Line 3: blank, Line 4: valid JSON
		writeJSONL(t, tickDir, []byte("{\"id\":\"abc\"}\n\n\n{\"id\":\"def\"}\n"))

		scan := ScanJSONLines(tickDir, nil)
		lines, err := scan.Lines, scan.Err

		if err != nil {
			t.Fatalf("ScanJSONLines(tickDir, nil) error = %v", err)
		}
		if len(lines) != 2 {
			t.Fatalf("len(lines) = %d, want 2 lines", len(lines))
		}
		if lines[0].LineNum != 1 {
			t.Errorf("lines[0].LineNum = %d, want 1", lines[0].LineNum)
		}
		if lines[1].LineNum != 4 {
			t.Errorf("lines[1].LineNum = %d, want 4", lines[1].LineNum)
		}
	})

	t.Run("it decodes a line as the store loads it, whatever spelling of a key carries a field", func(t *testing.T) {
		tickDir := setupTickDir(t)
		raw := `{"ID":"tick-aaa111","title":"T","Status":"done","priority":2,"created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z"}`
		writeJSONL(t, tickDir, []byte(raw+"\n"))

		scan := ScanJSONLines(tickDir, nil)
		lines, err := scan.Lines, scan.Err

		if err != nil {
			t.Fatalf("ScanJSONLines error = %v", err)
		}
		want, err := storage.DecodeTaskLine([]byte(raw))
		if err != nil {
			t.Fatalf("DecodeTaskLine(%q) error = %v", raw, err)
		}
		if len(lines) != 1 || lines[0].LoadErr != nil || !reflect.DeepEqual(lines[0].Task, want) {
			t.Fatalf("ScanJSONLines = %+v, want one line loading as %+v", lines, want)
		}
		if lines[0].Task.ID != "tick-aaa111" || lines[0].Task.Status != task.StatusDone {
			t.Errorf("Task ID, Status = %q, %q, want %q, %q", lines[0].Task.ID, lines[0].Task.Status, "tick-aaa111", task.StatusDone)
		}
	})

	t.Run("it records the loader's reason for a line that does not load, with Raw still populated", func(t *testing.T) {
		tickDir := setupTickDir(t)
		writeJSONL(t, tickDir, []byte("not json\n"))

		scan := ScanJSONLines(tickDir, nil)
		lines, err := scan.Lines, scan.Err

		if err != nil {
			t.Fatalf("ScanJSONLines(tickDir, nil) error = %v", err)
		}
		if len(lines) != 1 {
			t.Fatalf("len(lines) = %d, want 1 line", len(lines))
		}
		_, wantErr := storage.DecodeTaskLine([]byte("not json"))
		if lines[0].LoadErr == nil || lines[0].LoadErr.Error() != wantErr.Error() {
			t.Errorf("LoadErr = %v, want %v", lines[0].LoadErr, wantErr)
		}
		if !reflect.DeepEqual(lines[0].Task, task.Task{}) {
			t.Errorf("Task = %+v, want the zero Task", lines[0].Task)
		}
		if lines[0].Raw != "not json" {
			t.Errorf("Raw = %q, want %q", lines[0].Raw, "not json")
		}
		if lines[0].LineNum != 1 {
			t.Errorf("lines[0].LineNum = %d, want 1", lines[0].LineNum)
		}
	})

	t.Run("it populates Raw for valid JSON lines too", func(t *testing.T) {
		tickDir := setupTickDir(t)
		writeJSONL(t, tickDir, []byte("{\"id\":\"abc\"}\n"))

		scan := ScanJSONLines(tickDir, nil)
		lines, err := scan.Lines, scan.Err

		if err != nil {
			t.Fatalf("ScanJSONLines(tickDir, nil) error = %v", err)
		}
		if len(lines) != 1 {
			t.Fatalf("len(lines) = %d, want 1 line", len(lines))
		}
		if lines[0].Raw != "{\"id\":\"abc\"}" {
			t.Errorf("Raw = %q, want %q", lines[0].Raw, "{\"id\":\"abc\"}")
		}
	})

	t.Run("it keeps whitespace-only lines, numbered, as lines that do not load", func(t *testing.T) {
		tickDir := setupTickDir(t)
		writeJSONL(t, tickDir, []byte("   \n\t\n"+loadableLine("tick-aaa111")+"\n"))

		scan := ScanJSONLines(tickDir, nil)
		lines, err := scan.Lines, scan.Err

		if err != nil {
			t.Fatalf("ScanJSONLines(tickDir, nil) error = %v", err)
		}
		want := []testutil.NumberedLine{{Num: 1, Text: "   "}, {Num: 2, Text: "\t"}, {Num: 3, Text: loadableLine("tick-aaa111")}}
		assertNumberedLines(t, lines, want)
		if loads := []bool{lines[0].LoadErr == nil, lines[1].LoadErr == nil, lines[2].LoadErr == nil}; !slices.Equal(loads, []bool{false, false, true}) {
			t.Errorf("lines load = %v, want [false false true]", loads)
		}
	})

	t.Run("it reads a line over 64 KiB and the lines after it", func(t *testing.T) {
		tickDir := setupTickDir(t)
		description := strings.Repeat("d", 70000)
		long := `{"id":"tick-aaa111","title":"T","status":"open","priority":2,"description":"` + description + `","created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z"}`
		writeJSONL(t, tickDir, []byte(long+"\n{\"id\":\"def\"}\n"))

		scan := ScanJSONLines(tickDir, nil)
		lines, err := scan.Lines, scan.Err

		if err != nil {
			t.Fatalf("ScanJSONLines(tickDir, nil) error = %v", err)
		}
		if len(lines) != 2 {
			t.Fatalf("len(lines) = %d, want 2 lines", len(lines))
		}
		if lines[0].Raw != long || lines[0].Task.Description != description {
			t.Errorf("long line not read whole: len(Raw) = %d, len(Description) = %d, LoadErr = %v", len(lines[0].Raw), len(lines[0].Task.Description), lines[0].LoadErr)
		}
		if lines[1].LineNum != 2 || lines[1].Raw != `{"id":"def"}` {
			t.Errorf("second line = %d %q, want 2 %q", lines[1].LineNum, lines[1].Raw, `{"id":"def"}`)
		}
	})

	t.Run("it strips CRLF terminators and skips a final lone carriage return", func(t *testing.T) {
		tickDir := setupTickDir(t)
		writeJSONL(t, tickDir, []byte("{\"id\":\"abc\"}\r\n\r\n{\"id\":\"def\"}\n\r"))

		scan := ScanJSONLines(tickDir, nil)
		lines, err := scan.Lines, scan.Err

		if err != nil {
			t.Fatalf("ScanJSONLines(tickDir, nil) error = %v", err)
		}
		want := []testutil.NumberedLine{{Num: 1, Text: `{"id":"abc"}`}, {Num: 3, Text: `{"id":"def"}`}}
		assertNumberedLines(t, lines, want)
	})

	t.Run("it reads the same lines with the same numbers as the store's line reader", func(t *testing.T) {
		tickDir := setupTickDir(t)
		content := []byte("\r\n{\"id\":\"abc\"}\r\n\n  \n{\"id\":\"def\"}\n\r\n\t\r\nnot json")
		writeJSONL(t, tickDir, content)

		scan := ScanJSONLines(tickDir, nil)
		lines, err := scan.Lines, scan.Err

		if err != nil {
			t.Fatalf("ScanJSONLines(tickDir, nil) error = %v", err)
		}
		var want []JSONLine
		for line, err := range jsonl.Lines(bytes.NewReader(content)) {
			if err != nil {
				t.Fatalf("store reader: %v", err)
			}
			want = append(want, JSONLine{LineNum: line.Num, Raw: string(line.Text)})
		}
		if len(lines) != len(want) {
			t.Fatalf("doctor read %d lines, store read %d", len(lines), len(want))
		}
		for i := range want {
			if lines[i].LineNum != want[i].LineNum || lines[i].Raw != want[i].Raw {
				t.Errorf("line %d: doctor = %d %q, store = %d %q", i, lines[i].LineNum, lines[i].Raw, want[i].LineNum, want[i].Raw)
			}
		}
	})

	t.Run("it hashes every byte it read, blank lines and terminators included", func(t *testing.T) {
		content := []byte("\r\n{\"id\":\"abc\"}\r\n\n  \n{\"id\":\"def\"}\n\r\n")

		scan := ScanJSONLines("tick", func(string) (io.ReadCloser, error) {
			return io.NopCloser(bytes.NewReader(content)), nil
		})

		if scan.Err != nil {
			t.Fatalf("ScanJSONLines error = %v", scan.Err)
		}
		if want := computeTestHash(content); scan.Hash != want {
			t.Errorf("Hash = %q, want %q", scan.Hash, want)
		}
	})

	t.Run("it opens tasks.jsonl in tickDir with the opener it is given", func(t *testing.T) {
		var opened []string
		open := func(path string) (io.ReadCloser, error) {
			opened = append(opened, path)
			return io.NopCloser(strings.NewReader(loadableLine("tick-aaa111") + "\n")), nil
		}

		scan := ScanJSONLines("tick", open)
		lines, err := scan.Lines, scan.Err

		if err != nil {
			t.Fatalf("ScanJSONLines error = %v", err)
		}
		if want := []string{filepath.Join("tick", "tasks.jsonl")}; !slices.Equal(opened, want) {
			t.Errorf("opened %q, want %q", opened, want)
		}
		if len(lines) != 1 || lines[0].Task.ID != "tick-aaa111" {
			t.Errorf("lines = %+v, want the opener's one line", lines)
		}
	})
}

func assertNumberedLines(t *testing.T, got []JSONLine, want []testutil.NumberedLine) {
	t.Helper()
	numbered := make([]testutil.NumberedLine, len(got))
	for i, line := range got {
		numbered[i] = testutil.NumberedLine{Num: line.LineNum, Text: line.Raw}
	}
	if !slices.Equal(numbered, want) {
		t.Errorf("lines = %+v, want %+v", numbered, want)
	}
}

// scanRecorder is a check that records the scan it was given.
type scanRecorder struct {
	scans []Scan
}

func (r *scanRecorder) Run(_ context.Context, _ string, scan Scan) []CheckResult {
	r.scans = append(r.scans, scan)
	return nil
}

func TestDiagnosticRunnerSharesOneScan(t *testing.T) {
	t.Run("it opens tasks.jsonl once with its opener and hands every check that scan", func(t *testing.T) {
		opens := 0
		runner := NewDiagnosticRunner()
		runner.OpenTasks = func(string) (io.ReadCloser, error) {
			opens++
			return io.NopCloser(strings.NewReader(loadableLine("tick-aaa111") + "\n")), nil
		}
		first, second := &scanRecorder{}, &scanRecorder{}
		runner.Register(first)
		runner.Register(second)

		runner.RunAll(t.Context(), "tick")

		if opens != 1 {
			t.Errorf("RunAll opened tasks.jsonl %d times, want 1", opens)
		}
		for i, r := range []*scanRecorder{first, second} {
			if len(r.scans) != 1 || r.scans[0].Err != nil || len(r.scans[0].Lines) != 1 || r.scans[0].Lines[0].Task.ID != "tick-aaa111" {
				t.Errorf("check %d scans = %+v, want one scan of the opener's line", i, r.scans)
			}
		}
	})

	t.Run("it hands every check the read error in place of lines", func(t *testing.T) {
		boom := errors.New("device went away")
		runner := NewDiagnosticRunner()
		runner.OpenTasks = func(string) (io.ReadCloser, error) { return nil, boom }
		check := &scanRecorder{}
		runner.Register(check)

		runner.RunAll(t.Context(), "tick")

		if len(check.scans) != 1 || !errors.Is(check.scans[0].Err, boom) || check.scans[0].Lines != nil {
			t.Errorf("check scans = %+v, want one scan carrying %v", check.scans, boom)
		}
	})
}

func TestScanRelationships(t *testing.T) {
	t.Run("it derives the data from the scanned lines", func(t *testing.T) {
		raw := loadableLine("tick-aaa111")
		scan := ScanJSONLines("tick", func(string) (io.ReadCloser, error) {
			return io.NopCloser(strings.NewReader(raw + "\n")), nil
		})
		if scan.Err != nil {
			t.Fatalf("ScanJSONLines error = %v", scan.Err)
		}

		tasks, err := scan.relationships()

		if err != nil {
			t.Fatalf("relationships() error = %v", err)
		}
		want := []TaskRelationshipData{{ID: "tick-aaa111", BlockedBy: []task.ID{}, Status: "open", Line: 1}}
		if !reflect.DeepEqual(tasks, want) {
			t.Errorf("relationships() = %+v, want %+v", tasks, want)
		}
	})

	t.Run("it returns the scan's read error", func(t *testing.T) {
		stored := fmt.Errorf("%w: read line 3: device went away", errIncompleteRead)

		tasks, err := Scan{Err: stored}.relationships()

		if !errors.Is(err, stored) {
			t.Fatalf("relationships() error = %v, want %v", err, stored)
		}
		if tasks != nil {
			t.Errorf("relationships() = %#v, want nil", tasks)
		}
	})
}
