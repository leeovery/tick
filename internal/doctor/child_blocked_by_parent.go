package doctor

import (
	"context"
	"fmt"
	"slices"
)

// ChildBlockedByParentCheck validates that no child task has its direct parent
// in its blocked_by list. A child blocked by its parent creates an unresolvable
// deadlock with the leaf-only ready rule: the parent cannot complete while it
// has open children, and the child cannot become ready while blocked by the
// parent. Only direct parent-child relationships are checked — grandparent and
// ancestor relationships are not flagged. It is read-only and never modifies
// the file.
type ChildBlockedByParentCheck struct{}

// Run executes the child-blocked-by-parent check. It reads task relationships
// from the scan of tasks.jsonl and checks that no task's blocked_by list
// contains its own parent. Returns a single passing result if no violations are
// found, or one failing result per child task that has its parent in blocked_by.
func (c *ChildBlockedByParentCheck) Run(_ context.Context, _ string, scan Scan) []CheckResult {
	tasks, err := scan.relationships()
	if err != nil {
		return unreadableTasksResult("Child blocked by parent", err)
	}

	var failures []CheckResult
	for _, task := range tasks {
		if task.Parent == "" || len(task.BlockedBy) == 0 {
			continue
		}

		found := slices.Contains(task.BlockedBy, task.Parent)
		if found {
			failures = append(failures, CheckResult{
				Name:       "Child blocked by parent",
				Passed:     false,
				Severity:   SeverityError,
				Details:    fmt.Sprintf("%s is blocked by its parent %s", task.ID, task.Parent),
				Suggestion: "Manual fix required: a parent is ready only once its children are done, so neither task can start",
			})
		}
	}

	if len(failures) > 0 {
		return failures
	}

	return []CheckResult{{
		Name:   "Child blocked by parent",
		Passed: true,
	}}
}
