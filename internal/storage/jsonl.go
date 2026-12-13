// Package storage provides JSONL persistence and SQLite cache management for Tick tasks.
package storage

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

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
			return nil, fmt.Errorf("failed to marshal task %s: %w", t.ID, err)
		}
		buf.Write(data)
		buf.WriteByte('\n')
	}
	return buf.Bytes(), nil
}

// WriteJSONL writes tasks to a JSONL file using the atomic temp file + fsync + rename pattern.
func WriteJSONL(path string, tasks []task.Task) error {
	data, err := MarshalJSONL(tasks)
	if err != nil {
		return err
	}

	return writeAtomic(path, data)
}

// WriteJSONLRaw writes pre-marshaled JSONL bytes to a file using atomic write.
func WriteJSONLRaw(path string, data []byte) error {
	return writeAtomic(path, data)
}

// writeAtomic writes data to a file using the temp file + fsync + rename pattern.
func writeAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".tasks-*.jsonl.tmp")
	if err != nil {
		return fmt.Errorf("failed to create temp file: %w", err)
	}
	tmpPath := tmp.Name()

	// Clean up temp file on error.
	success := false
	defer func() {
		if !success {
			_ = tmp.Close()
			_ = os.Remove(tmpPath)
		}
	}()

	if data != nil {
		if _, err := tmp.Write(data); err != nil {
			return fmt.Errorf("failed to write data: %w", err)
		}
	}

	if err := tmp.Sync(); err != nil {
		return fmt.Errorf("failed to fsync temp file: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("failed to close temp file: %w", err)
	}

	if err := os.Rename(tmpPath, path); err != nil {
		return fmt.Errorf("failed to rename temp file to %s: %w", path, err)
	}

	success = true
	return nil
}

// ParseJSONL parses tasks from raw JSONL-formatted bytes, returning one Task per line.
// Tasks stored without a sequence are assigned one. Empty input returns an empty task list.
func ParseJSONL(data []byte) ([]task.Task, error) {
	if len(data) == 0 {
		return nil, nil
	}

	var tasks []task.Task
	for line, err := range jsonl.Lines(bytes.NewReader(data)) {
		if err != nil {
			return nil, fmt.Errorf("error reading JSONL data: %w", err)
		}

		t, err := DecodeTaskLine(line.Text)
		if err != nil {
			return nil, lineError(line, err)
		}

		tasks = append(tasks, t)
	}

	backfillSeqs(tasks)
	return tasks, nil
}

// DecodeTaskLine loads one tasks.jsonl line as a task, the way the store reads
// it. A value repeated within the task's own tags, refs or blocked_by list is
// dropped, the first kept, since the cache holds each list's values unique; the
// next write saves the line without it. The error is the loader's reason alone;
// it does not name the line.
func DecodeTaskLine(text []byte) (task.Task, error) {
	var t task.Task
	if err := json.Unmarshal(text, &t); err != nil {
		return t, err
	}
	t.Tags = dropRepeats(t.Tags)
	t.Refs = dropRepeats(t.Refs)
	t.BlockedBy = dropRepeats(t.BlockedBy)
	return t, nil
}

// dropRepeats returns values without any value seen earlier in the list,
// matching exactly and keeping the order of first appearance. A list holding
// no repeat is returned as it is.
func dropRepeats(values []string) []string {
	seen := make(map[string]struct{}, len(values))
	kept := make([]string, 0, len(values))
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

// backfillSeqs numbers tasks without a sequence above the highest any task
// carries, not the highest seen so far: that would duplicate sequences carried
// further down.
func backfillSeqs(tasks []task.Task) {
	next := task.NextSeq(tasks)
	for i := range tasks {
		if tasks[i].Seq == 0 {
			tasks[i].Seq = next
			next++
		}
	}
}

// ReadJSONL reads tasks from a JSONL file, returning one Task per line.
// Empty files return an empty task list. Missing files return an error.
func ReadJSONL(path string) ([]task.Task, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("failed to open %s: %w", path, err)
	}
	return ParseJSONL(data)
}
