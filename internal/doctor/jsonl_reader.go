package doctor

import (
	"crypto/sha256"
	"encoding/hex"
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

	// rawID and namesRawID are the ID the raw line names, read whether or not
	// it loads; see storage.LineID.
	rawID      string
	namesRawID bool
}

// id returns the ID the line names and whether it names one. A line that
// loads names the ID it loads with; loading reads an absent or null id as
// empty, so the raw line tells those from an empty string. A line that does not
// load is still in the file, so its ID is the one the raw line names, read as
// loading reads an ID.
func (l JSONLine) id() (task.ID, bool) {
	if l.LoadErr != nil {
		return task.ParseID(l.rawID), l.namesRawID
	}
	return l.Task.ID, l.namesRawID || l.Task.ID != ""
}

// Scan is the one read of tasks.jsonl every check shares: the lines read and
// the hash of the bytes they were read from, or the error that stopped the
// read.
type Scan struct {
	Lines []JSONLine
	// Hash is the hex SHA-256 of the bytes read, as the cache records the
	// tasks.jsonl it was built from.
	Hash string
	Err  error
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
func (s Scan) knownIDs() map[task.ID]struct{} {
	known := make(map[task.ID]struct{}, len(s.Lines))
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
// not, and the hash of the bytes read; or the error when the file cannot be
// opened or read in full.
func ScanJSONLines(tickDir string, open func(path string) (io.ReadCloser, error)) Scan {
	if open == nil {
		open = func(path string) (io.ReadCloser, error) { return os.Open(path) }
	}

	f, err := open(filepath.Join(tickDir, "tasks.jsonl"))
	if err != nil {
		return Scan{Err: err} // the opener names the file, as os.Open does
	}
	defer func() { _ = f.Close() }()

	h := sha256.New()
	lines, err := scanLines(io.TeeReader(f, h))
	if err != nil {
		return Scan{Err: err}
	}
	return Scan{Lines: lines, Hash: hex.EncodeToString(h.Sum(nil))}
}

// scanLines reads every line r holds as the store reads it, to the end of r.
func scanLines(r io.Reader) ([]JSONLine, error) {
	lines := []JSONLine{}
	for l, err := range jsonl.Lines(r) {
		if err != nil {
			return nil, fmt.Errorf("%w: %w", errIncompleteRead, err)
		}

		line := JSONLine{LineNum: l.Num, Raw: string(l.Text)}
		line.rawID, line.namesRawID = storage.LineID(l.Text)
		if t, err := storage.DecodeTaskLine(l.Text); err != nil {
			line.LoadErr = err
		} else {
			line.Task = t
		}
		lines = append(lines, line)
	}
	return lines, nil
}
