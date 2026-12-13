package doctor

import (
	"context"
	"fmt"
	"maps"
	"slices"

	"github.com/leeovery/tick/internal/task"
)

// ParentDoneWithOpenChildrenCheck validates that no parent task marked "done"
// has children that are still open (status "open" or "in_progress"). It flags
// a suspicious but allowed state at warning severity. It is read-only and
// never modifies the file.
type ParentDoneWithOpenChildrenCheck struct{}

// Run executes the parent-done-with-open-children check. It parses task
// relationships from the given tick directory and checks that no done parent
// has open or in_progress children. Returns a single passing result if no
// issues are found, or one failing result per done-parent + open-child pair
// with SeverityWarning.
func (c *ParentDoneWithOpenChildrenCheck) Run(ctx context.Context, tickDir string) []CheckResult {
	tasks, err := getTaskRelationships(ctx, tickDir)
	if err != nil {
		return unreadableTasksResult("Parent done with open children", err)
	}

	statusMap := make(map[string]task.Status, len(tasks))
	childrenMap := make(map[string][]string)

	for _, t := range tasks {
		statusMap[t.ID] = t.Status
		if t.Parent != "" {
			childrenMap[t.Parent] = append(childrenMap[t.Parent], t.ID)
		}
	}

	// Sort parent IDs for deterministic output.
	parentIDs := slices.Sorted(maps.Keys(childrenMap))

	var failures []CheckResult
	for _, parentID := range parentIDs {
		parentStatus, exists := statusMap[parentID]
		if !exists {
			continue
		}
		if parentStatus != task.StatusDone {
			continue
		}

		children := childrenMap[parentID]
		slices.Sort(children)

		for _, childID := range children {
			if statusMap[childID].IsLive() {
				failures = append(failures, CheckResult{
					Name:       "Parent done with open children",
					Passed:     false,
					Severity:   SeverityWarning,
					Details:    fmt.Sprintf("%s is done but has open child %s", parentID, childID),
					Suggestion: "Review whether parent was completed prematurely",
				})
			}
		}
	}

	if len(failures) > 0 {
		return failures
	}

	return []CheckResult{{
		Name:   "Parent done with open children",
		Passed: true,
	}}
}
