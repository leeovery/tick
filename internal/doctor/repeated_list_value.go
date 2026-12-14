package doctor

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/leeovery/tick/internal/storage"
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
// exactly, and blocked_by's as IDs, lower-cased; a warning names the first
// repeat dropped as the line writes it. It is read-only and never modifies the
// file.
type RepeatedListValueCheck struct{}

// Run executes the repeated list value check against the scan of tasks.jsonl.
// It returns one SeverityWarning result per repeated value, in line order, then
// list order, then the order each value first appears, or a single passing
// result when no list repeats a value. Lines that do not load are skipped.
func (c *RepeatedListValueCheck) Run(_ context.Context, _ string, scan Scan) []CheckResult {
	const checkName = "Repeated list values"

	if scan.Err != nil {
		return unreadableTasksResult(checkName, scan.Err)
	}

	var failures []CheckResult
	for line := range scan.loaded() {
		where := storage.LineLabel(line.LineNum, string(line.Task.ID))
		for _, list := range listsOf(line.Raw) {
			for _, value := range repeatedValues(list.values, list.key) {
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

// namedList is one of a line's lists as written, with key giving the value
// the store matches each by.
type namedList struct {
	field  string
	values []string
	key    func(string) string
}

// listsOf returns the tags, refs and blocked_by lists of a line that loads, in
// the order the check reports them. encoding/json matches each key as loading
// does, case-insensitively with the last match winning.
func listsOf(raw string) []namedList {
	var lists rawLists
	if err := json.Unmarshal([]byte(raw), &lists); err != nil {
		return nil
	}
	exact := func(v string) string { return v }
	asID := func(v string) string { return string(task.ParseID(v)) }
	return []namedList{
		{"tags", lists.Tags, exact},
		{"refs", lists.Refs, exact},
		{"blocked_by", lists.BlockedBy, asID},
	}
}

// repeatedValues returns, for each value a list holds more than once by key,
// its first repeat as written, in the order the value first appears.
func repeatedValues(values []string, key func(string) string) []string {
	firstRepeat := make(map[string]string, len(values))
	seen := make(map[string]bool, len(values))
	var order []string
	for _, v := range values {
		k := key(v)
		if !seen[k] {
			seen[k] = true
			order = append(order, k)
			continue
		}
		if _, named := firstRepeat[k]; !named {
			firstRepeat[k] = v
		}
	}

	var repeated []string
	for _, k := range order {
		if v, ok := firstRepeat[k]; ok {
			repeated = append(repeated, v)
		}
	}
	return repeated
}
