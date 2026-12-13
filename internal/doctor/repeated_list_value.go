package doctor

import (
	"encoding/json"
	"fmt"

	"github.com/leeovery/tick/internal/task"
)

// rawLists holds a task line's tags, refs and blocked_by lists as the file
// holds them, repeats included, which loading drops.
type rawLists struct {
	Tags      []string `json:"tags"`
	Refs      []string `json:"refs"`
	BlockedBy []string `json:"blocked_by"`
}

// RepeatedListValueCheck warns of a value repeated within one task's own tags,
// refs or blocked_by list. The store drops such a repeat on read, keeping the
// first, so it breaks nothing; the warning shows the repair, which the next
// write saves to the file. Values match as the store matches them: tags and refs
// exactly, and blocked_by's as IDs, lower-cased. It is read-only and never
// modifies the file.
type RepeatedListValueCheck struct{}

// Run executes the repeated list value check against the scan of tasks.jsonl.
// It returns one SeverityWarning result per repeated value, in line order, then
// list order, then the order each value first appears, or a single passing
// result when no list repeats a value. Lines that do not load are skipped.
func (c *RepeatedListValueCheck) Run(_ string, scan Scan) []CheckResult {
	const checkName = "Repeated list values"

	if scan.Err != nil {
		return unreadableTasksResult(checkName, scan.Err)
	}

	var failures []CheckResult
	for line := range scan.loaded() {
		where := lineLabel(line.Task.ID, line.LineNum)
		for _, list := range listsOf(line.Raw) {
			for _, value := range repeatedValues(list.values) {
				failures = append(failures, CheckResult{
					Name:       checkName,
					Passed:     false,
					Severity:   SeverityWarning,
					Details:    fmt.Sprintf("%s repeats %q in %s", where, value, list.field),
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

type namedList struct {
	field  string
	values []string
}

// listsOf returns the tags, refs and blocked_by lists of a line that loads, in
// the order the check reports them, blocked_by's values read as IDs.
// encoding/json matches each key as loading does, case-insensitively with the
// last match winning.
func listsOf(raw string) []namedList {
	var lists rawLists
	if err := json.Unmarshal([]byte(raw), &lists); err != nil {
		return nil
	}
	blockedBy := make([]string, len(lists.BlockedBy))
	for i, v := range lists.BlockedBy {
		blockedBy[i] = string(task.ParseID(v))
	}
	return []namedList{
		{"tags", lists.Tags},
		{"refs", lists.Refs},
		{"blocked_by", blockedBy},
	}
}

// repeatedValues returns each value a list holds more than once, once each, in
// the order it first appears.
func repeatedValues(values []string) []string {
	counts := make(map[string]int, len(values))
	var order []string
	for _, v := range values {
		if counts[v] == 0 {
			order = append(order, v)
		}
		counts[v]++
	}

	var repeated []string
	for _, v := range order {
		if counts[v] > 1 {
			repeated = append(repeated, v)
		}
	}
	return repeated
}
