package cli

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"maps"
	"slices"
	"strings"

	"github.com/leeovery/tick/internal/task"
)

// errAborted is a sentinel error returned when the user declines a confirmation prompt.
// App.Run detects this to return exit code 1 without the "Error: " prefix.
var errAborted = errors.New("aborted")

// errRemovalChanged is returned when the tasks to remove or the dependencies to update,
// recomputed inside the write, differ from those the confirmation prompt showed.
var errRemovalChanged = errors.New("the tasks to remove or update changed after confirmation; run tick remove again")

// parseRemoveArgs extracts raw task ID arguments and --force flag from remove command arguments.
// Returns raw positional args (preserving first-occurrence order, deduped by lowercase) and whether --force was set.
// Flags are recognised in flagArgs only; every literal is a task ID.
// ID resolution happens after the store is opened.
func parseRemoveArgs(flagArgs, literals []string) (ids []string, force bool) {
	seen := map[string]bool{}
	addID := func(arg string) {
		lower := strings.ToLower(arg)
		if !seen[lower] {
			seen[lower] = true
			ids = append(ids, arg)
		}
	}

	for _, arg := range flagArgs {
		switch arg {
		case "--force", "-f":
			force = true
		default:
			addID(arg)
		}
	}
	for _, literal := range literals {
		addID(literal)
	}

	return ids, force
}

// blastRadius holds pre-computed cascade and dependency information for the confirmation prompt.
type blastRadius struct {
	targetTasks   []RemovedTask
	cascadedTasks []RemovedTask
	affectedDeps  []RemovedTask
	// scope is what the prompt shows the removal will touch.
	scope removalScope
}

// removalScope is what a removal touches, by normalized ID: the tasks it deletes
// (targets and their descendants) and the surviving tasks whose blocked_by it edits.
type removalScope struct {
	removed     map[string]bool
	depsUpdated map[string]bool
}

// scopeOf returns the scope of removing removeSet from tasks.
func scopeOf(tasks []task.Task, removeSet map[string]bool) removalScope {
	depsUpdated := map[string]bool{}
	for i := range tasks {
		normID := task.NormalizeID(tasks[i].ID)
		if removeSet[normID] {
			continue
		}
		if slices.ContainsFunc(tasks[i].BlockedBy, func(dep string) bool { return removeSet[task.NormalizeID(dep)] }) {
			depsUpdated[normID] = true
		}
	}
	return removalScope{removed: removeSet, depsUpdated: depsUpdated}
}

func (s removalScope) equal(other removalScope) bool {
	return maps.Equal(s.removed, other.removed) && maps.Equal(s.depsUpdated, other.depsUpdated)
}

// validateAndExpand validates that all IDs exist, builds the target set, and expands
// it with transitive descendants. Returns the existingIDs index, targetSet, and full removeSet.
func validateAndExpand(tasks []task.Task, ids []string) (map[string]int, map[string]bool, map[string]bool, error) {
	// Build lookup of existing task IDs for O(1) validation.
	existingIDs := make(map[string]int, len(tasks))
	for i := range tasks {
		existingIDs[task.NormalizeID(tasks[i].ID)] = i
	}

	// Validate all IDs exist before any mutation (all-or-nothing).
	for _, id := range ids {
		if _, ok := existingIDs[id]; !ok {
			return nil, nil, nil, fmt.Errorf("task '%s' not found", id)
		}
	}

	// Build initial remove set from explicit targets.
	targetSet := make(map[string]bool, len(ids))
	for _, id := range ids {
		targetSet[id] = true
	}

	// Expand remove set with all transitive descendants.
	removeSet := collectDescendants(targetSet, tasks)

	return existingIDs, targetSet, removeSet, nil
}

// computeBlastRadius validates IDs, expands descendants, and returns the blast radius
// (targets, cascaded descendants, affected dependencies) without modifying any data.
func computeBlastRadius(tasks []task.Task, ids []string) (blastRadius, error) {
	var br blastRadius

	existingIDs, targetSet, removeSet, err := validateAndExpand(tasks, ids)
	if err != nil {
		return br, err
	}
	br.scope = scopeOf(tasks, removeSet)

	// Collect target tasks.
	for _, id := range ids {
		idx := existingIDs[id]
		br.targetTasks = append(br.targetTasks, RemovedTask{
			ID:    tasks[idx].ID,
			Title: tasks[idx].Title,
		})
	}

	// Identify cascaded descendants (in removeSet but not in explicit targets).
	for id := range removeSet {
		if !targetSet[id] {
			if idx, ok := existingIDs[id]; ok {
				br.cascadedTasks = append(br.cascadedTasks, RemovedTask{
					ID:    tasks[idx].ID,
					Title: tasks[idx].Title,
				})
			}
		}
	}

	// Identify surviving tasks with dependency references to removed IDs.
	for i := range tasks {
		if br.scope.depsUpdated[task.NormalizeID(tasks[i].ID)] {
			br.affectedDeps = append(br.affectedDeps, RemovedTask{
				ID:    tasks[i].ID,
				Title: tasks[i].Title,
			})
		}
	}

	return br, nil
}

// applyRemoval validates IDs, expands descendants, filters removed tasks from the slice,
// cleans up BlockedBy references on surviving tasks, and returns the filtered slice and result.
// A non-nil confirmed scope must equal the scope recomputed from tasks, or nothing is
// removed and errRemovalChanged is returned; a nil one removes whatever the expansion finds.
func applyRemoval(tasks []task.Task, ids []string, confirmed *removalScope) ([]task.Task, RemovalResult, error) {
	var result RemovalResult

	existingIDs, _, removeSet, err := validateAndExpand(tasks, ids)
	if err != nil {
		return nil, result, err
	}
	if confirmed != nil && !confirmed.equal(scopeOf(tasks, removeSet)) {
		return nil, result, errRemovalChanged
	}

	// Collect removal info from the expanded set.
	for id := range removeSet {
		if idx, ok := existingIDs[id]; ok {
			result.Removed = append(result.Removed, RemovedTask{
				ID:    tasks[idx].ID,
				Title: tasks[idx].Title,
			})
		}
	}

	// Filter out removed tasks.
	filtered := make([]task.Task, 0, len(tasks)-len(removeSet))
	for i := range tasks {
		if !removeSet[task.NormalizeID(tasks[i].ID)] {
			filtered = append(filtered, tasks[i])
		}
	}

	// Strip all removed IDs from surviving tasks' BlockedBy arrays.
	for i := range filtered {
		cleaned := stripIDsFromBlockedBy(filtered[i].BlockedBy, removeSet)
		if len(cleaned) != len(filtered[i].BlockedBy) {
			result.DepsUpdated = append(result.DepsUpdated, filtered[i].ID)
			filtered[i].BlockedBy = cleaned
		}
	}

	return filtered, result, nil
}

// RunRemove executes the remove command with pre-parsed, validated task IDs.
// It opens the store, applies the removal mutation (cascade + dep cleanup),
// and outputs the result through the formatter.
// confirmed is the scope the confirmation prompt showed; if the scope recomputed inside
// the write differs, nothing is removed. A nil confirmed scope (--force, nothing shown)
// removes what the write finds.
// Argument parsing and confirmation prompts are handled by handleRemove.
func RunRemove(dir string, fc FormatConfig, fmtr Formatter, ids []string, confirmed *removalScope, stdout io.Writer) error {
	store, err := openStore(dir, fc)
	if err != nil {
		return err
	}
	defer store.Close()

	var result RemovalResult
	err = store.Mutate(func(tasks []task.Task) ([]task.Task, error) {
		filtered, r, mutErr := applyRemoval(tasks, ids, confirmed)
		result = r
		return filtered, mutErr
	})
	if err != nil {
		return err
	}

	if fc.Quiet {
		return nil
	}
	return printLine(stdout, fmtr.FormatRemoval(result))
}

// confirmRemovalWithCascade shows the confirmation prompt with full blast radius information.
// Returns nil if the user confirms, or errAborted if they decline.
func confirmRemovalWithCascade(br blastRadius, stdin io.Reader, stderr io.Writer) error {
	hasCascade := len(br.cascadedTasks) > 0
	hasDeps := len(br.affectedDeps) > 0

	if !hasCascade && !hasDeps && len(br.targetTasks) == 1 {
		// Simple prompt: single target, no cascade, no dep impact.
		fmt.Fprintf(stderr, "Remove task %s %q? [y/N] ", br.targetTasks[0].ID, br.targetTasks[0].Title)
	} else if len(br.targetTasks) == 1 && !hasCascade && hasDeps {
		// Single target with dep impact only.
		fmt.Fprintf(stderr, "Remove task %s %q?\n", br.targetTasks[0].ID, br.targetTasks[0].Title)
		fmt.Fprintf(stderr, "Will update dependencies on:\n")
		for _, d := range br.affectedDeps {
			fmt.Fprintf(stderr, "  %s %q\n", d.ID, d.Title)
		}
		fmt.Fprint(stderr, "Proceed? [y/N] ")
	} else {
		// Multi-target or cascade scenario.
		if len(br.targetTasks) == 1 {
			fmt.Fprintf(stderr, "Remove task %s %q?\n", br.targetTasks[0].ID, br.targetTasks[0].Title)
		} else {
			fmt.Fprintf(stderr, "Remove %d tasks?\n", len(br.targetTasks))
			for _, t := range br.targetTasks {
				fmt.Fprintf(stderr, "  %s %q\n", t.ID, t.Title)
			}
		}
		if hasCascade {
			fmt.Fprintf(stderr, "Will also remove descendants:\n")
			for _, c := range br.cascadedTasks {
				fmt.Fprintf(stderr, "  %s %q\n", c.ID, c.Title)
			}
		}
		if hasDeps {
			fmt.Fprintf(stderr, "Will update dependencies on:\n")
			for _, d := range br.affectedDeps {
				fmt.Fprintf(stderr, "  %s %q\n", d.ID, d.Title)
			}
		}
		fmt.Fprint(stderr, "Proceed? [y/N] ")
	}

	line, _ := bufio.NewReader(stdin).ReadString('\n')
	response := strings.ToLower(strings.TrimSpace(line))

	if response == "y" || response == "yes" {
		return nil
	}

	fmt.Fprintln(stderr, "Aborted.")
	return errAborted
}

// collectDescendants returns the union of targetIDs and all their transitive descendants
// found in the given task slice. It builds a parent-to-children index and walks recursively.
// ID comparison uses task.NormalizeID for case-insensitive matching.
func collectDescendants(targetIDs map[string]bool, tasks []task.Task) map[string]bool {
	result := make(map[string]bool, len(targetIDs))
	for id := range targetIDs {
		result[id] = true
	}

	if len(targetIDs) == 0 {
		return result
	}

	// Build parent -> children index using normalized IDs.
	childrenOf := make(map[string][]string)
	for i := range tasks {
		if tasks[i].Parent == "" {
			continue
		}
		parentNorm := task.NormalizeID(tasks[i].Parent)
		childNorm := task.NormalizeID(tasks[i].ID)
		childrenOf[parentNorm] = append(childrenOf[parentNorm], childNorm)
	}

	// Recursively collect descendants for each target.
	var walk func(id string)
	walk = func(id string) {
		for _, child := range childrenOf[id] {
			if !result[child] {
				result[child] = true
				walk(child)
			}
		}
	}

	for id := range targetIDs {
		walk(id)
	}

	return result
}

// stripIDsFromBlockedBy returns a new slice with all IDs in removeSet removed.
func stripIDsFromBlockedBy(blockedBy []string, removeSet map[string]bool) []string {
	var result []string
	for _, dep := range blockedBy {
		if !removeSet[task.NormalizeID(dep)] {
			result = append(result, dep)
		}
	}
	return result
}
