package doctor

import (
	"context"
	"fmt"

	"github.com/leeovery/tick/internal/task"
)

// StatusValueCheck reports each task whose status is none of open,
// in_progress, done or cancelled. The store loads such a task as it is; the
// error names it so it can be corrected by hand. A status that is missing or
// null loads as empty, so it is reported too. A status that is not a string
// stops the line loading at all, which the JSONL syntax check reports, so this
// check skips it. It is read-only and never modifies the file.
type StatusValueCheck struct{}

// Run executes the status value check against tasks.jsonl in tickDir. It
// returns one SeverityError result per task with a status outside the four, in
// line order, or a single passing result when every status is one of them.
// Unparseable lines are skipped.
func (c *StatusValueCheck) Run(ctx context.Context, tickDir string) []CheckResult {
	const checkName = "Status values"

	lines, err := getJSONLines(ctx, tickDir)
	if err != nil {
		return linesUnavailableResult(checkName, err)
	}

	var failures []CheckResult
	for _, line := range lines {
		if line.Parsed == nil {
			continue
		}

		problem, ok := statusProblem(line.Parsed["status"])
		if !ok {
			continue
		}

		failures = append(failures, CheckResult{
			Name:       checkName,
			Passed:     false,
			Severity:   SeverityError,
			Details:    lineLabel(line) + " " + problem,
			Suggestion: "Correct the status to open, in_progress, done or cancelled",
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

// statusProblem describes a line's raw status value when the store would load
// it as a status outside the four, and reports whether it would.
func statusProblem(raw any) (string, bool) {
	switch status := raw.(type) {
	case nil:
		return "has no status", true
	case string:
		if task.Status(status).Valid() {
			return "", false
		}
		return fmt.Sprintf("has status %q", status), true
	default:
		return "", false
	}
}
