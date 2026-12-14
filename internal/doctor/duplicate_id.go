package doctor

import (
	"context"
	"fmt"
	"strings"

	"github.com/leeovery/tick/internal/storage"
	"github.com/leeovery/tick/internal/task"
)

// idOccurrence records a single occurrence of an ID as the line writes it,
// and its line number.
type idOccurrence struct {
	writtenID  string
	lineNumber int
}

// DuplicateIDCheck validates that no two tasks in tasks.jsonl share the same ID
// as loading reads it, lower-cased. Each group of duplicates is reported as an
// individual error with line numbers and the IDs as written. It is read-only
// and never modifies the file.
type DuplicateIDCheck struct{}

// Run executes the duplicate ID check against the scan of tasks.jsonl. It
// groups the lines by the ID each names, read as loading reads it, a line that
// does not load included, since it is still in the file. Any group with more
// than one entry produces a failing result, naming each ID as its line writes
// it. Lines with no ID are silently skipped.
func (c *DuplicateIDCheck) Run(_ context.Context, _ string, scan Scan) []CheckResult {
	if scan.Err != nil {
		return unreadableTasksResult("ID uniqueness", scan.Err)
	}

	groups := make(map[task.ID][]idOccurrence)
	// Track insertion order of keys for deterministic output.
	var keyOrder []task.ID

	for _, line := range scan.Lines {
		key, _ := line.id()
		if key == "" {
			continue
		}

		if _, seen := groups[key]; !seen {
			keyOrder = append(keyOrder, key)
		}
		groups[key] = append(groups[key], idOccurrence{
			writtenID:  line.rawID,
			lineNumber: line.LineNum,
		})
	}

	var failures []CheckResult
	for _, key := range keyOrder {
		occurrences := groups[key]
		if len(occurrences) <= 1 {
			continue
		}

		parts := make([]string, len(occurrences))
		for i, occ := range occurrences {
			parts[i] = fmt.Sprintf("%s (line %d)", occ.writtenID, occ.lineNumber)
		}

		details := fmt.Sprintf("Duplicate ID %s: %s", key, strings.Join(parts, ", "))

		failures = append(failures, CheckResult{
			Name:       "ID uniqueness",
			Passed:     false,
			Severity:   SeverityError,
			Details:    details,
			Suggestion: "Manual fix required",
		})
	}

	if len(failures) > 0 {
		return failures
	}

	return []CheckResult{{
		Name:   "ID uniqueness",
		Passed: true,
	}}
}

// sharedID returns the store's refusal of the loaded lines that share an ID,
// or that hold none, or nil when it loads them.
func (s Scan) sharedID() error {
	var ids storage.IDLines
	for line := range s.loaded() {
		ids.Add(line.Task.ID, line.LineNum)
	}
	return ids.Shared()
}
