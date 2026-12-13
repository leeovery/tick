package doctor

import (
	"fmt"
	"strings"

	"github.com/leeovery/tick/internal/task"
)

// idOccurrence records a single occurrence of an ID with its original case and line number.
type idOccurrence struct {
	originalID string
	lineNumber int
}

// DuplicateIDCheck validates that no two tasks in tasks.jsonl share the same ID
// when compared case-insensitively. Each group of duplicates is reported as an
// individual error with line numbers and original-case forms. It is read-only
// and never modifies the file.
type DuplicateIDCheck struct{}

// Run executes the duplicate ID check against the scan of tasks.jsonl. It
// groups the IDs the lines name by their lowercase-normalized form, a line
// that does not load included, since it is still in the file. Any group with
// more than one entry produces a failing result. Lines with no ID are silently
// skipped.
func (c *DuplicateIDCheck) Run(_ string, scan Scan) []CheckResult {
	if scan.Err != nil {
		return unreadableTasksResult("ID uniqueness", scan.Err)
	}

	// Map from lowercase(id) to list of occurrences.
	groups := make(map[string][]idOccurrence)
	// Track insertion order of keys for deterministic output.
	var keyOrder []string

	for _, line := range scan.Lines {
		idStr, _ := line.id()
		if idStr == "" {
			continue
		}

		key := task.NormalizeID(idStr)
		if _, seen := groups[key]; !seen {
			keyOrder = append(keyOrder, key)
		}
		groups[key] = append(groups[key], idOccurrence{
			originalID: idStr,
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
			parts[i] = fmt.Sprintf("%s (line %d)", occ.originalID, occ.lineNumber)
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
