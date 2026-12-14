package doctor

import (
	"context"
	"fmt"

	"github.com/leeovery/tick/internal/storage"
	"github.com/leeovery/tick/internal/task"
)

// StatusValueCheck reports each task whose status is none of open,
// in_progress, done or cancelled. The store loads such a task as it is; the
// error names it so it can be corrected by hand. It is read-only and never
// modifies the file.
type StatusValueCheck struct{}

// Run executes the status value check against the scan of tasks.jsonl. It
// returns one SeverityError result per task with a status outside the four, in
// line order, or a single passing result when every status is one of them.
// Each line is decoded as the store decodes it, so the check judges the status
// the store holds, whatever spelling of the key carried it; a line that does
// not load is the JSONL syntax check's to report.
func (c *StatusValueCheck) Run(_ context.Context, _ string, scan Scan) []CheckResult {
	return fieldValueResults(scan, fieldValueRule{
		checkName:  "Status values",
		suggestion: "Correct the status to " + task.JoinValues(task.Statuses(), ", ", " or "),
		problem: func(t task.Task) string {
			switch {
			case t.Status.Valid():
				return ""
			case t.Status == "":
				return "has no status"
			default:
				return fmt.Sprintf("has status %q", t.Status)
			}
		},
	})
}

// fieldValueRule is a field value check: its name, what is wrong with a
// task's value ("" when nothing is), and how to correct it.
type fieldValueRule struct {
	checkName  string
	suggestion string
	problem    func(task.Task) string
}

// fieldValueResults runs rule over each task scan loads, returning one
// SeverityError result per task whose value the rule finds wrong, in line
// order, or a single passing result when it finds none.
func fieldValueResults(scan Scan, rule fieldValueRule) []CheckResult {
	if scan.Err != nil {
		return unreadableTasksResult(rule.checkName, scan.Err)
	}

	var failures []CheckResult
	for line := range scan.loaded() {
		problem := rule.problem(line.Task)
		if problem == "" {
			continue
		}
		failures = append(failures, CheckResult{
			Name:       rule.checkName,
			Passed:     false,
			Severity:   SeverityError,
			Details:    storage.LineLabel(line.LineNum, string(line.Task.ID)) + " " + problem,
			Suggestion: rule.suggestion,
		})
	}

	if len(failures) > 0 {
		return failures
	}

	return []CheckResult{{
		Name:   rule.checkName,
		Passed: true,
	}}
}
