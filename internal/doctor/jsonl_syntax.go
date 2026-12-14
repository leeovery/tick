package doctor

import (
	"context"

	"github.com/leeovery/tick/internal/jsonl"
	"github.com/leeovery/tick/internal/storage"
)

// JsonlSyntaxCheck validates that every line tasks.jsonl holds loads as a task
// exactly as the store loads it. It reports each line that does not load
// individually as the store reports it: its 1-based line number, its task ID
// where the line names one, and the loader's reason. It is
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

// loadFailure reports a line that does not load as the store reports it, by
// number, by task ID where the line names one, and the loader's reason, then
// the start of the line itself, the only sight of what it holds.
func loadFailure(line JSONLine) CheckResult {
	loaded := jsonl.Line{Num: line.LineNum, Text: []byte(line.Raw)}
	return CheckResult{
		Name:       "JSONL syntax",
		Passed:     false,
		Severity:   SeverityError,
		Details:    storage.LineError(loaded, line.LoadErr).Error() + ": " + preview(line.Raw),
		Suggestion: "Manual fix required",
	}
}

// previewLength is how many characters of a line preview shows.
const previewLength = 80

// preview returns the first previewLength characters of raw, marked "..." when
// it holds more.
func preview(raw string) string {
	runes := []rune(raw)
	if len(runes) <= previewLength {
		return raw
	}
	return string(runes[:previewLength]) + "..."
}
