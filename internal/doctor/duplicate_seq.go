package doctor

import (
	"context"
	"fmt"
	"strings"

	"github.com/leeovery/tick/internal/storage"
	"github.com/leeovery/tick/internal/task"
)

type seqOccurrence struct {
	id         task.ID
	lineNumber int
}

// DuplicateSeqCheck warns when more than one record in tasks.jsonl carries the
// same creation sequence. Records with an absent or zero sequence carry none
// and are not compared. It is read-only and never modifies the file.
type DuplicateSeqCheck struct{}

// Run executes the duplicate sequence check against the scan of tasks.jsonl.
// It returns one SeverityWarning result per shared sequence, in order of first
// appearance, or a single passing result when no sequence is shared. Lines
// that do not load are skipped.
func (c *DuplicateSeqCheck) Run(_ context.Context, _ string, scan Scan) []CheckResult {
	const checkName = "Sequence uniqueness"

	if scan.Err != nil {
		return unreadableTasksResult(checkName, scan.Err)
	}

	groups := make(map[int][]seqOccurrence)
	var seqOrder []int

	for line := range scan.loaded() {
		seq := line.Task.Seq
		if seq == 0 {
			continue
		}

		if _, seen := groups[seq]; !seen {
			seqOrder = append(seqOrder, seq)
		}
		groups[seq] = append(groups[seq], seqOccurrence{id: line.Task.ID, lineNumber: line.LineNum})
	}

	var failures []CheckResult
	for _, seq := range seqOrder {
		occurrences := groups[seq]
		if len(occurrences) <= 1 {
			continue
		}

		parts := make([]string, len(occurrences))
		for i, occ := range occurrences {
			parts[i] = storage.LineLabel(occ.lineNumber, string(occ.id))
		}

		failures = append(failures, CheckResult{
			Name:       checkName,
			Passed:     false,
			Severity:   SeverityWarning,
			Details:    fmt.Sprintf("Duplicate sequence %d: %s", seq, strings.Join(parts, ", ")),
			Suggestion: "Edit the seq values in tasks.jsonl so they differ",
		})
	}

	if len(failures) > 0 {
		return failures
	}

	return []CheckResult{{
		Name:   checkName,
		Passed: true,
	}}
}
