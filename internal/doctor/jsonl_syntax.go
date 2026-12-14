package doctor

import (
	"context"
	"fmt"
)

// JsonlSyntaxCheck validates that every line tasks.jsonl holds loads as a task
// exactly as the store loads it. It reports each line that does not load
// individually with its 1-based line number and the loader's reason. It is
// read-only and never modifies the file.
type JsonlSyntaxCheck struct{}

// Run executes the JSONL syntax check. It takes the scan of tasks.jsonl,
// which loads each line as the store does. Returns a single passing result if
// every line loads, or one failing result per line that does not.
func (c *JsonlSyntaxCheck) Run(_ context.Context, _ string, scan Scan) []CheckResult {
	if scan.Err != nil {
		return unreadableTasksResult("JSONL syntax", scan.Err)
	}

	if failures := loadFailures(scan.Lines); len(failures) > 0 {
		return failures
	}

	return []CheckResult{{
		Name:   "JSONL syntax",
		Passed: true,
	}}
}

// loadFailures returns one failing result per line that does not load as a
// task the way the store loads it.
func loadFailures(lines []JSONLine) []CheckResult {
	var failures []CheckResult
	for _, line := range lines {
		if line.LoadErr != nil {
			failures = append(failures, loadFailure(line))
		}
	}
	return failures
}

func loadFailure(line JSONLine) CheckResult {
	preview := line.Raw
	if len(preview) > 80 {
		preview = preview[:80] + "..."
	}
	return CheckResult{
		Name:       "JSONL syntax",
		Passed:     false,
		Severity:   SeverityError,
		Details:    fmt.Sprintf("Line %d: %v — %s", line.LineNum, line.LoadErr, preview),
		Suggestion: "Manual fix required",
	}
}
