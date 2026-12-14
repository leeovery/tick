package doctor

import (
	"cmp"
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/leeovery/tick/internal/task"
)

// DependencyCycleCheck validates that no circular dependency chains exist in the
// task graph. It uses DFS with three-color marking to detect all cycles.
// Self-references are excluded (handled by SelfReferentialDepCheck).
// It is read-only and never modifies the file.
type DependencyCycleCheck struct{}

// Run executes the dependency cycle check. It reads task relationships from
// the scan of tasks.jsonl, builds a dependency graph, and runs DFS with
// three-color marking to detect cycles. Returns a single passing result if no
// cycles are found, or one failing result per unique cycle.
func (c *DependencyCycleCheck) Run(_ context.Context, _ string, scan Scan) []CheckResult {
	tasks, err := scan.relationships()
	if err != nil {
		return unreadableTasksResult("Dependency cycles", err)
	}

	knownIDs := scan.knownIDs()

	// Build adjacency list, excluding self-references and orphaned targets.
	adj := make(map[task.ID][]task.ID, len(tasks))
	for _, t := range tasks {
		for _, depID := range t.BlockedBy {
			if depID == t.ID {
				continue
			}
			if _, exists := knownIDs[depID]; !exists {
				continue
			}
			adj[t.ID] = append(adj[t.ID], depID)
		}
	}

	// DFS with three-color marking.
	const (
		white = 0 // unvisited
		gray  = 1 // in progress
		black = 2 // done
	)

	color := make(map[task.ID]int, len(tasks))
	for _, t := range tasks {
		color[t.ID] = white
	}

	seen := make(map[string]struct{})
	var cycles [][]string
	var path []task.ID

	var dfs func(node task.ID)
	dfs = func(node task.ID) {
		color[node] = gray
		path = append(path, node)

		for _, neighbor := range adj[node] {
			switch color[neighbor] {
			case gray:
				cycle := extractCycle(path, neighbor)
				normalized := normalizeCycle(cycle)
				key := strings.Join(normalized, ",")
				if _, exists := seen[key]; !exists {
					seen[key] = struct{}{}
					cycles = append(cycles, normalized)
				}
			case white:
				dfs(neighbor)
			}
		}

		path = path[:len(path)-1]
		color[node] = black
	}

	// Iterate in sorted order for determinism.
	sortedIDs := slices.Sorted(maps.Keys(knownIDs))

	for _, id := range sortedIDs {
		if color[id] == white {
			dfs(id)
		}
	}

	if len(cycles) == 0 {
		return []CheckResult{{
			Name:   "Dependency cycles",
			Passed: true,
		}}
	}

	// Sort cycles for deterministic output.
	slices.SortFunc(cycles, func(a, b []string) int {
		return cmp.Compare(strings.Join(a, ","), strings.Join(b, ","))
	})

	var results []CheckResult
	for _, cycle := range cycles {
		// Format: first node repeated at end to show cycle closing.
		parts := make([]string, len(cycle)+1)
		copy(parts, cycle)
		parts[len(cycle)] = cycle[0]

		results = append(results, CheckResult{
			Name:       "Dependency cycles",
			Passed:     false,
			Severity:   SeverityError,
			Details:    fmt.Sprintf("Dependency cycle: %s", strings.Join(parts, " \u2192 ")),
			Suggestion: "Manual fix required",
		})
	}

	return results
}

// extractCycle extracts the cycle portion from the DFS path when a back-edge
// to a gray node is found. The cycle starts at the gray node's position in the
// path through the current node.
func extractCycle(path []task.ID, target task.ID) []string {
	for i, node := range path {
		if node == target {
			cycle := make([]string, len(path)-i)
			for j, id := range path[i:] {
				cycle[j] = string(id)
			}
			return cycle
		}
	}
	return nil
}

// normalizeCycle rotates the cycle so the lexicographically smallest ID is first.
func normalizeCycle(cycle []string) []string {
	if len(cycle) == 0 {
		return cycle
	}

	minIdx := 0
	for i, id := range cycle {
		if id < cycle[minIdx] {
			minIdx = i
		}
	}

	normalized := make([]string, len(cycle))
	for i := range cycle {
		normalized[i] = cycle[(minIdx+i)%len(cycle)]
	}
	return normalized
}
