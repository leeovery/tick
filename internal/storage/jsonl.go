// Package storage provides JSONL persistence and SQLite cache management for Tick tasks.
package storage

import (
	"bytes"
	"encoding/json"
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
// line is refused, since the cache holds one task per ID. Empty input returns
// an empty task list.
func ParseJSONL(data []byte) ([]task.Task, error) {
	if len(data) == 0 {
		return nil, nil
	}

	var tasks []task.Task
	var lineNums []int
	for line, err := range jsonl.Lines(bytes.NewReader(data)) {
		if err != nil {
			return nil, err
		}

		t, err := DecodeTaskLine(line.Text)
		if err != nil {
			return nil, lineError(line, err)
		}

		tasks = append(tasks, t)
		lineNums = append(lineNums, line.Num)
	}

	if err := duplicateID(tasks, lineNums); err != nil {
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
// alone; it does not name the line.
func DecodeTaskLine(text []byte) (task.Task, error) {
	var t task.Task
	if err := json.Unmarshal(text, &t); err != nil {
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

// duplicateID refuses the first ID, in line order, that more than one task
// holds, naming every line that holds it; lineNums holds each task's line
// number. Tasks with no ID are left to doctor's ID format check.
func duplicateID(tasks []task.Task, lineNums []int) error {
	held := make(map[task.ID][]string, len(tasks))
	for i, t := range tasks {
		if t.ID != "" {
			held[t.ID] = append(held[t.ID], strconv.Itoa(lineNums[i]))
		}
	}
	for _, t := range tasks {
		if nums := held[t.ID]; len(nums) > 1 {
			return fmt.Errorf("duplicate ID %s on lines %s", t.ID, task.JoinValues(nums, ", ", " and "))
		}
	}
	return nil
}

// lineError names a line that failed to load by number and, when the line
// names an ID, by that task ID.
func lineError(line jsonl.Line, err error) error {
	id, ok := LineID(line.Text)
	if !ok {
		return fmt.Errorf("line %d: %w", line.Num, err)
	}
	return fmt.Errorf("line %d (%s): %w", line.Num, id, err)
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
