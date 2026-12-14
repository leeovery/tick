package doctor

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/leeovery/tick/internal/task"
)

// ParentCycleCheck validates that no task is its own ancestor: that following
// parents from any task never comes back to it. Each cycle is reported once, as
// an error. It is read-only and never modifies the file.
type ParentCycleCheck struct{}

// Run executes the parent cycle check over the scan of tasks.jsonl. Returns a
// single passing result if no parent chain loops, or one failing result per
// cycle, the cycles in order of their smallest ID.
func (c *ParentCycleCheck) Run(_ context.Context, _ string, scan Scan) []CheckResult {
	tasks, err := scan.relationships()
	if err != nil {
		return unreadableTasksResult("Parent cycles", err)
	}

	cycles := parentCycles(tasks)
	if len(cycles) == 0 {
		return []CheckResult{{Name: "Parent cycles", Passed: true}}
	}

	results := make([]CheckResult, len(cycles))
	for i, cycle := range cycles {
		results[i] = CheckResult{
			Name:       "Parent cycles",
			Passed:     false,
			Severity:   SeverityError,
			Details:    fmt.Sprintf("Parent cycle: %s", strings.Join(append(cycle, cycle[0]), " → ")),
			Suggestion: "Manual fix required",
		}
	}
	return results
}

// parentCycles returns each cycle the tasks' parents form, as its IDs from
// child to parent, starting at its smallest, the cycles in order of it. A task
// that is its own parent is a cycle of one.
func parentCycles(tasks []TaskRelationshipData) [][]string {
	parentOf := make(map[task.ID]task.ID, len(tasks))
	for _, t := range tasks {
		parentOf[t.ID] = t.Parent
	}

	const (
		onPath = 1
		done   = 2
	)
	state := make(map[task.ID]int, len(parentOf))
	var cycles [][]string
	for _, start := range slices.Sorted(maps.Keys(parentOf)) {
		var path []task.ID
		id := start
		for id != "" && state[id] == 0 {
			parent, known := parentOf[id]
			if !known {
				break
			}
			state[id] = onPath
			path = append(path, id)
			id = parent
		}
		if state[id] == onPath {
			cycles = append(cycles, normalizeCycle(extractCycle(path, id)))
		}
		for _, p := range path {
			state[p] = done
		}
	}

	slices.SortFunc(cycles, func(a, b []string) int { return strings.Compare(a[0], b[0]) })
	return cycles
}
