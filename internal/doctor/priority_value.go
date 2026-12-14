package doctor

import (
	"context"
	"fmt"

	"github.com/leeovery/tick/internal/task"
)

// PriorityValueCheck reports each task whose priority lies outside 0 to 4.
// The store loads such a task as it is; the error names it so it can be
// corrected by hand. It is read-only and never modifies the file.
type PriorityValueCheck struct{}

// Run executes the priority value check against the scan of tasks.jsonl. It
// returns one SeverityError result per task with a priority outside the range,
// in line order, or a single passing result when every priority lies within
// it. A line that does not load is the JSONL syntax check's to report.
func (c *PriorityValueCheck) Run(_ context.Context, _ string, scan Scan) []CheckResult {
	return fieldValueResults(scan, fieldValueRule{
		checkName:  "Priority values",
		suggestion: fmt.Sprintf("Correct the priority to an integer from %d to %d", task.PriorityMin, task.PriorityMax),
		problem: func(t task.Task) string {
			if t.Priority.Valid() {
				return ""
			}
			return fmt.Sprintf("has priority %d", t.Priority)
		},
	})
}
