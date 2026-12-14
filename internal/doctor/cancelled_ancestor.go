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
		if ancestor, found := nearestCancelledAncestor(byID, id); found {
			failures = append(failures, CheckResult{
				Name:       cancelledAncestorCheckName,
				Passed:     false,
				Severity:   SeverityError,
				Details:    fmt.Sprintf("%s is %s but its ancestor %s is cancelled", id, t.Status, ancestor),
				Suggestion: "Manual fix required",
			})
		}
	}

	if len(failures) > 0 {
		return failures
	}
	return []CheckResult{{Name: cancelledAncestorCheckName, Passed: true}}
}

// nearestCancelledAncestor finds the nearest cancelled task up id's parent
// chain, walked as task.AncestorIDs walks it.
func nearestCancelledAncestor(byID map[task.ID]TaskRelationshipData, id task.ID) (task.ID, bool) {
	parentOf := func(id task.ID) (task.ID, bool) {
		t, held := byID[id]
		return t.Parent, held
	}
	for ancestor := range task.AncestorIDs(id, parentOf) {
		if byID[ancestor].Status == task.StatusCancelled {
			return ancestor, true
		}
	}
	return "", false
}
