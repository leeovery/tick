package doctor

import (
	"context"
	"fmt"
	"strings"

	"github.com/leeovery/tick/internal/storage"
	"github.com/leeovery/tick/internal/task"
)

// StatusValueCheck reports each task whose status is none of open,
// in_progress, done or cancelled. The store loads such a task as it is; the
// error names it so it can be corrected by hand. It is read-only and never
// modifies the file.
type StatusValueCheck struct{}

// Run executes the status value check against tasks.jsonl in tickDir. It
// returns one SeverityError result per task with a status outside the four, in
// line order, or a single passing result when every status is one of them.
// Each line is decoded as the store decodes it, so the check judges the status
// the store holds, whatever spelling of the key carried it; a line that does
// not load is the JSONL syntax check's to report.
func (c *StatusValueCheck) Run(ctx context.Context, tickDir string) []CheckResult {
	const checkName = "Status values"

	lines, err := getJSONLines(ctx, tickDir)
	if err != nil {
		return unreadableTasksResult(checkName, err)
	}

	var failures []CheckResult
	for _, line := range lines {
		t, err := storage.DecodeTaskLine([]byte(line.Raw))
		if err != nil || t.Status.Valid() {
			continue
		}

		problem := "has no status"
		if t.Status != "" {
			problem = fmt.Sprintf("has status %q", t.Status)
		}

		failures = append(failures, CheckResult{
			Name:       checkName,
			Passed:     false,
			Severity:   SeverityError,
			Details:    lineLabel(t.ID, line.LineNum) + " " + problem,
			Suggestion: "Correct the status to " + statusChoices(),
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

// statusChoices lists the four statuses as a sentence names them, the last
// after "or".
func statusChoices() string {
	statuses := task.Statuses()
	names := make([]string, len(statuses))
	for i, s := range statuses {
		names[i] = string(s)
	}
	last := len(names) - 1
	return strings.Join(names[:last], ", ") + " or " + names[last]
}
