package doctor

import "github.com/leeovery/tick/internal/task"

// TaskRelationshipData holds the fields extracted from a single task line
// that are needed by relationship and hierarchy checks.
type TaskRelationshipData struct {
	// ID is the task's unique identifier.
	ID string
	// Parent is the parent task ID, or empty string if null/absent.
	Parent string
	// BlockedBy is the list of blocking task IDs, or empty slice if null/absent.
	BlockedBy []string
	// Status is the task's status as written, or empty string if absent.
	Status task.Status
	// Line is the 1-based line number in tasks.jsonl.
	Line int
}

// taskRelationshipsFromLines converts a slice of JSONLine into
// TaskRelationshipData entries, from the task each line loads as, so a field
// is read whatever spelling of its key carried it. Lines that do not load, and
// lines that name no ID, are skipped; an empty ID is kept. This is a pure
// function with no I/O.
func taskRelationshipsFromLines(lines []JSONLine) []TaskRelationshipData {
	result := []TaskRelationshipData{}
	for _, line := range lines {
		if _, named := line.id(); line.LoadErr != nil || !named {
			continue
		}
		t := line.Task

		blockedBy := t.BlockedBy
		if blockedBy == nil {
			blockedBy = []string{}
		}

		result = append(result, TaskRelationshipData{
			ID:        t.ID,
			Parent:    t.Parent,
			BlockedBy: blockedBy,
			Status:    t.Status,
			Line:      line.LineNum,
		})
	}
	return result
}

// ParseTaskRelationships reads tasks.jsonl from the given tick directory and
// extracts relationship data for each task line that loads. Lines that do not
// load, and lines that name no ID, are silently skipped. Returns an error if the
// file cannot be opened or read in full, and an empty slice for an empty file.
// This function is read-only and never modifies the file.
func ParseTaskRelationships(tickDir string) ([]TaskRelationshipData, error) {
	lines, err := ScanJSONLines(tickDir, nil)
	if err != nil {
		return nil, err
	}

	return taskRelationshipsFromLines(lines), nil
}
