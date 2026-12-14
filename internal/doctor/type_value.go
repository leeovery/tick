package doctor

import (
	"context"
	"fmt"

	"github.com/leeovery/tick/internal/task"
)

// TypeValueCheck reports each task whose type is none of bug, feature, task or
// chore; a task with no type passes. The store loads such a task as it is; the
// error names it so it can be corrected by hand. It is read-only and never
// modifies the file.
type TypeValueCheck struct{}

// Run executes the type value check against the scan of tasks.jsonl. It
// returns one SeverityError result per task with a type outside the four, in
// line order, or a single passing result when every type is one of them or
// none. A line that does not load is the JSONL syntax check's to report.
func (c *TypeValueCheck) Run(_ context.Context, _ string, scan Scan) []CheckResult {
	return fieldValueResults(scan, fieldValueRule{
		checkName:  "Type values",
		suggestion: "Correct the type to " + task.JoinValues(task.Types(), ", ", " or ") + ", or remove it",
		problem: func(t task.Task) string {
			if t.Type == "" || t.Type.Valid() {
				return ""
			}
			return fmt.Sprintf("has type %q", t.Type)
		},
	})
}
