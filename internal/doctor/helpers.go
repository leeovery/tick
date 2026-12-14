package doctor

import (
	"errors"
	"io/fs"
)

// unreadableTasksResult returns the failure a check that reads tasks.jsonl
// reports in place of its verdict when it cannot: not found, with the advice to
// initialise, when the file does not exist, otherwise the read error itself.
func unreadableTasksResult(checkName string, err error) []CheckResult {
	if errors.Is(err, fs.ErrNotExist) {
		return []CheckResult{{
			Name:       checkName,
			Passed:     false,
			Severity:   SeverityError,
			Details:    "tasks.jsonl not found",
			Suggestion: "Run tick init or verify .tick directory",
		}}
	}
	return []CheckResult{{
		Name:       checkName,
		Passed:     false,
		Severity:   SeverityError,
		Details:    err.Error(),
		Suggestion: "Verify tasks.jsonl is readable",
	}}
}
