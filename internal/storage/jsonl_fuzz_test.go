package storage

import (
	"bytes"
	"reflect"
	"strings"
	"testing"

	"github.com/leeovery/tick/internal/task"
)

// everyFieldLine is a task line carrying every stored field.
const everyFieldLine = `{"id":"tick-ddd444","title":"Every field","status":"done","priority":0,"type":"bug","tags":["ui"],"refs":["gh-1"],"description":"Line one\nline two","notes":[{"text":"A note","created":"2026-01-19T11:00:00Z"}],"transitions":[{"from":"open","to":"in_progress","at":"2026-01-19T11:00:00Z","auto":false},{"from":"in_progress","to":"done","at":"2026-01-19T12:00:00Z","auto":true}],"blocked_by":["tick-aaa111"],"parent":"tick-bbb222","seq":7,"created":"2026-01-19T10:00:00Z","updated":"2026-01-19T12:00:00Z","closed":"2026-01-19T12:00:00Z"}`

// fractionalSecondsLine carries a fractional second in every timestamp, which
// loads truncated to the second.
const fractionalSecondsLine = `{"id":"tick-eee555","title":"Fractions","status":"done","priority":2,"notes":[{"text":"N","created":"2026-01-19T11:00:00.25Z"}],"transitions":[{"from":"open","to":"done","at":"2026-01-19T12:00:00,999999999Z","auto":false}],"created":"2026-01-19T10:00:00.5Z","updated":"2026-01-19T12:00:00,5Z","closed":"2026-01-19T12:00:00.000000001Z"}`

// fuzzTaskLines are the task lines the package's tests load, plus
// everyFieldLine, fractionalSecondsLine and lines the loader refuses.
func fuzzTaskLines() []string {
	return []string{
		simpleTaskLine("tick-a1b2c3"),
		`{"id":"tick-c3d4","title":"With all fields","status":"in_progress","priority":1,"description":"Details here","blocked_by":["tick-a1b2"],"parent":"tick-e5f6","created":"2026-01-19T10:00:00Z","updated":"2026-01-19T14:00:00Z","closed":"2026-01-19T16:00:00Z"}`,
		`{"id":"tick-ccc333","title":"T","status":"open","priority":2,"tags":["ui","api","ui","db","api"],"refs":["gh-1","gh-2","gh-1"],"blocked_by":["tick-aaa111","tick-bbb222","tick-aaa111"],"created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z"}`,
		`{"id":"tick-aaa111","title":"T","status":"open","priority":2,"tags":["",""],"created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z"}`,
		everyFieldLine,
		fractionalSecondsLine,
		`{"id":"tick-bbb222` + sizedLinePrefix + strings.Repeat("d", 70000) + sizedLineSuffix,
		`{"id":"tick-a1b2c3","title":"T","status":"open","priority":"high","created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z"}`,
		`{"id":"tick-a1b2c3","title":"T","status":"open","priority":2,"created":"yesterday","updated":"2026-01-19T10:00:00Z"}`,
		`{"id":42,"title":"T"}`,
		`null`,
		`[]`,
		`not valid json`,
	}
}

func FuzzDecodeTaskLine(f *testing.F) {
	for _, line := range fuzzTaskLines() {
		f.Add([]byte(line))
	}
	f.Fuzz(func(t *testing.T, line []byte) {
		decoded, err := DecodeTaskLine(line)
		if err != nil {
			return
		}
		written, err := MarshalJSONL([]task.Task{decoded})
		if err != nil {
			t.Fatalf("DecodeTaskLine(%q) = %+v, which fails to write: %v", line, decoded, err)
		}
		again, err := DecodeTaskLine(bytes.TrimSuffix(written, []byte("\n")))
		if err != nil {
			t.Fatalf("DecodeTaskLine(%q) writes as %q, which fails to load: %v", line, written, err)
		}
		if !sameTasks([]task.Task{again}, []task.Task{decoded}) {
			t.Errorf("DecodeTaskLine(%q) = %+v, which writes as %q and loads back as %+v", line, decoded, written, again)
		}
	})
}

func FuzzParseJSONL(f *testing.F) {
	for _, line := range fuzzTaskLines() {
		f.Add([]byte(line + "\n"))
	}
	f.Add([]byte(nil))
	f.Add([]byte(simpleTaskLine("tick-aaa111") + "\n\n" + simpleTaskLine("tick-bbb222") + "\n"))
	f.Add([]byte(simpleTaskLine("tick-aaa111") + "\r\n" + everyFieldLine + "\r\n"))
	f.Add([]byte(simpleTaskLine("tick-aaa111") + "\n" + simpleTaskLine("tick-bbb222") + "\r"))
	f.Add([]byte(simpleTaskLine("tick-aaa111") + "\n" + simpleTaskLine("tick-bbb222") + "\n\r"))
	f.Add([]byte(simpleTaskLine("tick-aaa111") + "\n\n   \n" + simpleTaskLine("tick-bbb222") + "\n"))
	f.Add([]byte(everyFieldLine + "\n" + simpleTaskLine("tick-aaa111") + "\n" + strings.Replace(simpleTaskLine("tick-bbb222"), `"priority":2,`, `"priority":2,"seq":0,`, 1) + "\n"))
	f.Fuzz(func(t *testing.T, data []byte) {
		parsed, err := ParseJSONL(data)
		if err != nil {
			return
		}
		if want := countNonEmptyLines(data); len(parsed) != want {
			t.Fatalf("ParseJSONL(%q) = %d tasks, want one for each of its %d non-empty lines", data, len(parsed), want)
		}
		written, err := MarshalJSONL(parsed)
		if err != nil {
			t.Fatalf("ParseJSONL(%q) = %+v, which fails to write: %v", data, parsed, err)
		}
		again, err := ParseJSONL(written)
		if err != nil {
			t.Fatalf("ParseJSONL(%q) writes as %q, which fails to load: %v", data, written, err)
		}
		if !sameTasks(again, parsed) {
			t.Errorf("ParseJSONL(%q) = %+v, which writes as %q and loads back as %+v", data, parsed, written, again)
		}
	})
}

// countNonEmptyLines counts the lines of data, split at each "\n", that are
// not empty once one "\r" is dropped from their end.
func countNonEmptyLines(data []byte) int {
	count := 0
	for line := range bytes.SplitSeq(data, []byte("\n")) {
		if len(bytes.TrimSuffix(line, []byte("\r"))) > 0 {
			count++
		}
	}
	return count
}

// sameTasks reports whether a and b hold the same tasks field for field. An
// empty list and an absent one are the same, since a write omits both.
func sameTasks(a, b []task.Task) bool {
	return reflect.DeepEqual(withoutEmptyLists(a), withoutEmptyLists(b))
}

func withoutEmptyLists(tasks []task.Task) []task.Task {
	out := make([]task.Task, len(tasks))
	for i, tk := range tasks {
		tk.Tags = nilIfEmpty(tk.Tags)
		tk.Refs = nilIfEmpty(tk.Refs)
		tk.BlockedBy = nilIfEmpty(tk.BlockedBy)
		tk.Notes = nilIfEmpty(tk.Notes)
		tk.Transitions = nilIfEmpty(tk.Transitions)
		out[i] = tk
	}
	return out
}

func nilIfEmpty[T any](values []T) []T {
	if len(values) == 0 {
		return nil
	}
	return values
}
