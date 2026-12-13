package doctor

import (
	"context"
	"fmt"
)

// repeatedListFields are the task lists whose values the cache holds unique,
// in the order the check reports them.
var repeatedListFields = []string{"tags", "refs", "blocked_by"}

// RepeatedListValueCheck warns of a value repeated within one task's own tags,
// refs or blocked_by list. The store drops such a repeat on read, keeping the
// first, so it breaks nothing; the warning shows the repair, which the next
// write saves to the file. Values match exactly, as the store matches them. It
// is read-only and never modifies the file.
type RepeatedListValueCheck struct{}

// Run executes the repeated list value check against tasks.jsonl in tickDir.
// It returns one SeverityWarning result per repeated value, in line order, then
// list order, then the order each value first appears, or a single passing
// result when no list repeats a value. Unparseable lines are skipped.
func (c *RepeatedListValueCheck) Run(ctx context.Context, tickDir string) []CheckResult {
	const checkName = "Repeated list values"

	lines, err := getJSONLines(ctx, tickDir)
	if err != nil {
		return linesUnavailableResult(checkName, err)
	}

	var failures []CheckResult
	for _, line := range lines {
		if line.Parsed == nil {
			continue
		}

		where := fmt.Sprintf("line %d", line.LineNum)
		if id, ok := line.Parsed["id"].(string); ok {
			where = fmt.Sprintf("%s (line %d)", id, line.LineNum)
		}

		for _, field := range repeatedListFields {
			for _, value := range repeatedValues(line.Parsed[field]) {
				failures = append(failures, CheckResult{
					Name:       checkName,
					Passed:     false,
					Severity:   SeverityWarning,
					Details:    fmt.Sprintf("%s repeats %q in %s", where, value, field),
					Suggestion: "Tick reads the first and drops the repeat; the next command that writes removes it from tasks.jsonl",
				})
			}
		}
	}

	if len(failures) > 0 {
		return failures
	}

	return []CheckResult{{
		Name:   checkName,
		Passed: true,
	}}
}

// repeatedValues returns each string value a JSON array holds more than once,
// once each, in the order it first appears. Anything other than an array, and
// any item other than a string, yields nothing.
func repeatedValues(list any) []string {
	items, ok := list.([]any)
	if !ok {
		return nil
	}

	counts := make(map[string]int, len(items))
	var order []string
	for _, item := range items {
		s, ok := item.(string)
		if !ok {
			continue
		}
		if counts[s] == 0 {
			order = append(order, s)
		}
		counts[s]++
	}

	var repeated []string
	for _, s := range order {
		if counts[s] > 1 {
			repeated = append(repeated, s)
		}
	}
	return repeated
}
