// Package storage provides JSONL persistence and SQLite cache management for Tick tasks.
package storage

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"

	"github.com/leeovery/tick/internal/jsonl"
	"github.com/leeovery/tick/internal/task"
)

// MarshalJSONL serializes tasks to JSONL-formatted bytes (one JSON object per line).
func MarshalJSONL(tasks []task.Task) ([]byte, error) {
	if len(tasks) == 0 {
		return nil, nil
	}

	var buf bytes.Buffer
	for _, t := range tasks {
		data, err := json.Marshal(t)
		if err != nil {
			return nil, fmt.Errorf("marshal task %s: %w", t.ID, err)
		}
		buf.Write(data)
		buf.WriteByte('\n')
	}
	return buf.Bytes(), nil
}

// WriteJSONLRaw writes pre-marshaled JSONL bytes to a file using atomic write.
func WriteJSONLRaw(path string, data []byte) error {
	return writeAtomic(path, data)
}

// writeAtomic writes data to a file using the temp file + fsync + rename pattern.
// Its errors are the os package's, each naming the file it worked on.
func writeAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".tasks-*.jsonl.tmp")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()

	success := false
	defer func() {
		if !success {
			_ = tmp.Close()
			_ = os.Remove(tmpPath)
		}
	}()

	if data != nil {
		if _, err := tmp.Write(data); err != nil {
			return err
		}
	}

	if err := tmp.Sync(); err != nil {
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}

	if err := os.Rename(tmpPath, path); err != nil {
		return err
	}

	success = true
	return nil
}

// ParseJSONL parses tasks from raw JSONL-formatted bytes, returning one Task per line.
// Tasks stored without a sequence are assigned one. An ID held by more than one
// line, or more than one line with no ID, is refused with a *SharedIDError,
// since the cache holds one task per ID. Empty input returns an empty task
// list.
func ParseJSONL(data []byte) ([]task.Task, error) {
	if len(data) == 0 {
		return nil, nil
	}

	var tasks []task.Task
	var ids IDLines
	for line, err := range jsonl.Lines(bytes.NewReader(data)) {
		if err != nil {
			return nil, err
		}

		t, err := DecodeTaskLine(line.Text)
		if err != nil {
			return nil, LineError(line, err)
		}

		tasks = append(tasks, t)
		ids.Add(t.ID, line.Num)
	}

	if err := ids.Shared(); err != nil {
		return nil, err
	}
	if err := task.BackfillSeqs(tasks); err != nil {
		return nil, err
	}
	return tasks, nil
}

// DecodeTaskLine loads one tasks.jsonl line as a task, the way the store reads
// it. A value repeated within the task's own tags, refs or blocked_by list is
// dropped, the first kept, since the cache holds each list's values unique; the
// next write saves the line without it. A seq at the largest int is refused, as
// the next sequence after it would overflow. The error is the loader's reason
// alone, in Tick's words; it does not name the line.
func DecodeTaskLine(text []byte) (task.Task, error) {
	var t task.Task
	if err := json.Unmarshal(text, &t); err != nil {
		if _, ok := errors.AsType[*json.SyntaxError](err); ok {
			return t, errNotJSON
		}
		return t, err
	}
	if t.Seq == math.MaxInt {
		return t, fmt.Errorf("seq %d leaves no sequence for the next task", t.Seq)
	}
	t.Tags = dropRepeats(t.Tags)
	t.Refs = dropRepeats(t.Refs)
	t.BlockedBy = dropRepeats(t.BlockedBy)
	return t, nil
}

// errNotJSON is the loader's reason for a line that isn't JSON at all.
var errNotJSON = errors.New("not valid JSON")

// dropRepeats returns values without any value seen earlier in the list,
// matching exactly and keeping the order of first appearance. A list holding
// no repeat is returned as it is.
func dropRepeats[T comparable](values []T) []T {
	seen := make(map[T]struct{}, len(values))
	kept := make([]T, 0, len(values))
	for _, v := range values {
		if _, repeated := seen[v]; !repeated {
			seen[v] = struct{}{}
			kept = append(kept, v)
		}
	}
	if len(kept) == len(values) {
		return values
	}
	return kept
}

// SharedIDError refuses tasks.jsonl lines that load with one ID, or with none:
// the cache holds one task per ID.
type SharedIDError struct {
	// ID is the ID the lines share, empty when they hold none.
	ID task.ID
	// Lines are the line numbers holding it, in order.
	Lines []int
}

func (e *SharedIDError) Error() string {
	nums := make([]string, len(e.Lines))
	for i, n := range e.Lines {
		nums[i] = strconv.Itoa(n)
	}
	lines := task.JoinValues(nums, ", ", " and ")
	if e.ID == "" {
		return "no ID on lines " + lines
	}
	return fmt.Sprintf("duplicate ID %s on lines %s", e.ID, lines)
}

// IDLines records the lines holding each ID the loaded tasks carry, an empty
// one included. Its zero value is ready to use.
type IDLines struct {
	order []task.ID
	lines map[task.ID][]int
}

// Add records that the line numbered lineNum loads with id.
func (l *IDLines) Add(id task.ID, lineNum int) {
	if l.lines == nil {
		l.lines = make(map[task.ID][]int)
	}
	if _, seen := l.lines[id]; !seen {
		l.order = append(l.order, id)
	}
	l.lines[id] = append(l.lines[id], lineNum)
}

// Shared returns a *SharedIDError for the first ID, in the order IDs were
// first added, that more than one line holds, or nil when no two lines share
// one.
func (l *IDLines) Shared() error {
	for _, id := range l.order {
		if lines := l.lines[id]; len(lines) > 1 {
			return &SharedIDError{ID: id, Lines: lines}
		}
	}
	return nil
}

// LineError names a line that failed to load with err by number and, when the
// line names an ID, by that task ID, as every reader of tasks.jsonl reports it.
func LineError(line jsonl.Line, err error) error {
	id, _ := LineID(line.Text)
	return fmt.Errorf("%s: %w", LineLabel(line.Num, id), err)
}

// LineLabel names the tasks.jsonl line numbered num, and the task ID it names
// when it names one, as every message about a line names it: "line 2
// (tick-a1b2c3)", or "line 2" alone.
func LineLabel(num int, id string) string {
	if id == "" {
		return fmt.Sprintf("line %d", num)
	}
	return fmt.Sprintf("line %d (%s)", num, id)
}

// LineID returns the ID a tasks.jsonl line names, and whether it names one:
// whether the line is a JSON object whose id is a string. It reads the line
// whether or not it loads as a task, matching the key as loading does,
// case-insensitively with the last match winning. An absent or null id names
// none.
func LineID(text []byte) (string, bool) {
	var probe struct {
		ID *string `json:"id"`
	}
	if json.Unmarshal(text, &probe) != nil || probe.ID == nil {
		return "", false
	}
	return *probe.ID, true
}
