package doctor

import (
	"context"
	"fmt"
	"maps"
	"slices"

	"github.com/leeovery/tick/internal/task"
)

// cancelledAncestorCheckName is the CancelledAncestorCheck's display label.
const cancelledAncestorCheckName = "Open under cancelled ancestor"

// CancelledAncestorCheck validates that no open or in-progress task sits under
// a cancelled task, at any depth: nothing reopens under a cancelled ancestor
// (Rule 9), so one stored is an error. It is read-only and never modifies the
// file.
type CancelledAncestorCheck struct{}

// Run executes the check over the scan of tasks.jsonl. Returns a single
// passing result if no open or in-progress task has a cancelled ancestor, or
// one failing result per such task, naming its nearest cancelled ancestor, the
// tasks in order of their IDs.
func (c *CancelledAncestorCheck) Run(_ context.Context, _ string, scan Scan) []CheckResult {
	tasks, err := scan.relationships()
	if err != nil {
		return unreadableTasksResult(cancelledAncestorCheckName, err)
	}

	byID := make(map[task.ID]TaskRelationshipData, len(tasks))
	for _, t := range tasks {
		byID[t.ID] = t
	}

	var failures []CheckResult
	for _, id := range slices.Sorted(maps.Keys(byID)) {
		t := byID[id]
		if !t.Status.IsLive() {
			continue
		}
		if ancestor, found := nearestCancelledAncestor(byID, t); found {
			failures = append(failures, CheckResult{
				Name:       cancelledAncestorCheckName,
				Passed:     false,
				Severity:   SeverityError,
				Details:    fmt.Sprintf("%s is %s but its ancestor %s is cancelled", t.ID, t.Status, ancestor),
				Suggestion: "Manual fix required",
			})
		}
	}

	if len(failures) > 0 {
		return failures
	}
	return []CheckResult{{Name: cancelledAncestorCheckName, Passed: true}}
}

// nearestCancelledAncestor finds the nearest cancelled task up t's parent
// chain. The walk ends at a parent no task holds, or at one it has already
// passed or t itself, so a parent cycle ends it.
func nearestCancelledAncestor(byID map[task.ID]TaskRelationshipData, t TaskRelationshipData) (task.ID, bool) {
	seen := map[task.ID]bool{t.ID: true}
	for id := t.Parent; id != "" && !seen[id]; {
		parent, ok := byID[id]
		if !ok {
			return "", false
		}
		if parent.Status == task.StatusCancelled {
			return id, true
		}
		seen[id] = true
		id = parent.Parent
	}
	return "", false
}
