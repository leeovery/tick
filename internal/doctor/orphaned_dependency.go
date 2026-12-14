package doctor

import (
	"context"
	"fmt"
)

// OrphanedDependencyCheck validates that every task's blocked_by entries reference
// task IDs that exist in tasks.jsonl. Each orphaned dependency reference is
// reported as an individual error. It is read-only and never modifies the file.
type OrphanedDependencyCheck struct{}

// Run executes the orphaned dependency check. It reads task relationships from
// the scan of tasks.jsonl and checks that every blocked_by entry points to a
// known task ID. Returns a single passing result if no orphans are found, or
// one failing result per orphaned reference.
func (c *OrphanedDependencyCheck) Run(_ context.Context, _ string, scan Scan) []CheckResult {
	tasks, err := scan.relationships()
	if err != nil {
		return unreadableTasksResult("Orphaned dependencies", err)
	}

	knownIDs := scan.knownIDs()

	var failures []CheckResult
	for _, task := range tasks {
		for _, depID := range task.BlockedBy {
			if _, exists := knownIDs[depID]; !exists {
				failures = append(failures, CheckResult{
					Name:       "Orphaned dependencies",
					Passed:     false,
					Severity:   SeverityError,
					Details:    fmt.Sprintf("%s depends on non-existent task %s", task.ID, depID),
					Suggestion: "Manual fix required",
				})
			}
		}
	}

	if len(failures) > 0 {
		return failures
	}

	return []CheckResult{{
		Name:   "Orphaned dependencies",
		Passed: true,
	}}
}
