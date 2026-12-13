package doctor

import (
	"encoding/json"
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
// the ID each line loads with, whatever spelling of the key carried it. Lines
// that do not load are skipped (the JSONL syntax check reports those). Returns
// a single passing result if all IDs are valid, or one failing result per
// invalid ID.
func (c *IDFormatCheck) Run(_ string, scan Scan) []CheckResult {
	const checkName = "ID format"

	if scan.Err != nil {
		return unreadableTasksResult(checkName, scan.Err)
	}

	var failures []CheckResult
	for line := range scan.loaded() {
		id := line.Task.ID
		var details string
		switch {
		case id == "" && !carriesID(line.Raw):
			details = fmt.Sprintf("Line %d: missing id field", line.LineNum)
		case !idFormatRegex.MatchString(id):
			details = fmt.Sprintf("Line %d: invalid ID '%s' — expected format tick-{6 hex}", line.LineNum, id)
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

// carriesID reports whether a line that loads holds an id key with a string
// value. Loading reads an absent id and a null one as empty, so only the raw
// line tells them from an empty string. encoding/json matches the key as
// loading does, case-insensitively with the last match winning.
func carriesID(raw string) bool {
	var probe struct {
		ID *string `json:"id"`
	}
	return json.Unmarshal([]byte(raw), &probe) == nil && probe.ID != nil
}
