package doctor

import (
	"context"
	"fmt"
	"regexp"
)

// idFormatRegex matches valid tick IDs: tick- followed by exactly 6 lowercase hex chars.
var idFormatRegex = regexp.MustCompile(`^tick-[0-9a-f]{6}$`)

// IDFormatCheck validates that every task in tasks.jsonl has an id field matching
// the required pattern tick-{6 hex}. Each invalid ID is reported as an individual
// error with its 1-based line number. It is read-only and never modifies the file.
type IDFormatCheck struct{}

// Run executes the ID format check against the scan of tasks.jsonl, judging
// the ID each line loads with, whatever spelling of the key carried it.
// Loading lower-cases an ID, so one written in another case passes: every
// command reads it lower-cased, and the next write stores it so. A failure
// names the ID as the line writes it. Lines
// that do not load are skipped (the JSONL syntax check reports those). Returns
// a single passing result if all IDs are valid, or one failing result per
// invalid ID.
func (c *IDFormatCheck) Run(_ context.Context, _ string, scan Scan) []CheckResult {
	const checkName = "ID format"

	if scan.Err != nil {
		return unreadableTasksResult(checkName, scan.Err)
	}

	var failures []CheckResult
	for line := range scan.loaded() {
		id, named := line.id()
		var details string
		switch {
		case !named:
			details = fmt.Sprintf("Line %d: missing id field", line.LineNum)
		case !idFormatRegex.MatchString(string(id)):
			details = fmt.Sprintf("Line %d: invalid ID '%s' — expected format tick-{6 hex}", line.LineNum, line.rawID)
		default:
			continue
		}
		failures = append(failures, CheckResult{
			Name:       checkName,
			Passed:     false,
			Severity:   SeverityError,
			Details:    details,
			Suggestion: "Manual fix required",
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
