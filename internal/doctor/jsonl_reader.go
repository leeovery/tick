package doctor

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"iter"
	"os"
	"path/filepath"

	"github.com/leeovery/tick/internal/jsonl"
	"github.com/leeovery/tick/internal/storage"
	"github.com/leeovery/tick/internal/task"
)

// JSONLine represents a single line from tasks.jsonl.
type JSONLine struct {
	// LineNum is the 1-based line number in the file.
	LineNum int
	// Raw is the original line text.
	Raw string
	// Task is the line decoded as the store decodes it. It is the zero Task
	// when LoadErr is set.
	Task task.Task
	// LoadErr is why the line does not load as a task, or nil when it does.
	LoadErr error
}

// id returns the ID the line names and whether it names one. A line that
// loads names the ID it loads with; loading reads an absent or null id as
// empty, so the raw line tells those from an empty string. A line that does not
// load is still in the file, so its ID is read from the raw line, as the
// store's own load error names it. encoding/json matches the key as loading
// does, case-insensitively with the last match winning.
func (l JSONLine) id() (string, bool) {
	var probe struct {
		ID *string `json:"id"`
	}
	raw := json.Unmarshal([]byte(l.Raw), &probe) == nil && probe.ID != nil
	if l.LoadErr != nil {
		if !raw {
			return "", false
		}
		return *probe.ID, true
	}
	return l.Task.ID, raw || l.Task.ID != ""
}

// Scan is the one read of tasks.jsonl every check shares: the lines read, or
// the error that stopped the read.
type Scan struct {
	Lines []JSONLine
	Err   error
}

// loaded yields each scanned line that loads as a task, in line order.
func (s Scan) loaded() iter.Seq[JSONLine] {
	return func(yield func(JSONLine) bool) {
		for _, line := range s.Lines {
			if line.LoadErr == nil && !yield(line) {
				return
			}
		}
	}
}

// knownIDs returns the set of IDs the scanned lines name, those of lines that
// do not load included.
func (s Scan) knownIDs() map[string]struct{} {
	known := make(map[string]struct{}, len(s.Lines))
	for _, line := range s.Lines {
		if id, ok := line.id(); ok {
			known[id] = struct{}{}
		}
	}
	return known
}

// relationships returns the relationship data of each task the scan loaded,
// or the scan's error.
func (s Scan) relationships() ([]TaskRelationshipData, error) {
	if s.Err != nil {
		return nil, s.Err
	}
	return taskRelationshipsFromLines(s.Lines), nil
}

var errIncompleteRead = errors.New("tasks.jsonl could not be read in full")

// ScanJSONLines reads tasks.jsonl from the given tick directory, opening it
// with open, or os.Open when open is nil. It returns each line the store
// reads, with its line number and the task it loads as or the reason it does
// not. Returns an error if the file cannot be opened or read in full.
func ScanJSONLines(tickDir string, open func(path string) (io.ReadCloser, error)) ([]JSONLine, error) {
	if open == nil {
		open = func(path string) (io.ReadCloser, error) { return os.Open(path) }
	}

	f, err := open(filepath.Join(tickDir, "tasks.jsonl"))
	if err != nil {
		return nil, fmt.Errorf("open tasks.jsonl: %w", err)
	}
	defer f.Close()

	lines := []JSONLine{}
	for l, err := range jsonl.Lines(f) {
		if err != nil {
			return nil, fmt.Errorf("%w: %w", errIncompleteRead, err)
		}

		line := JSONLine{LineNum: l.Num, Raw: string(l.Text)}
		if t, err := storage.DecodeTaskLine(l.Text); err != nil {
			line.LoadErr = err
		} else {
			line.Task = t
		}
		lines = append(lines, line)
	}

	return lines, nil
}
