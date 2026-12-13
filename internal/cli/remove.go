package cli

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"maps"
	"slices"
	"strings"

	"github.com/leeovery/tick/internal/storage"
	"github.com/leeovery/tick/internal/task"
)

// errAborted is returned when the user declines a confirmation prompt, which has
// already said so.
var errAborted = fmt.Errorf("aborted: %w", errReported)

// errRemovalChanged is returned when the tasks to remove or the dependencies to update,
// recomputed inside the write, differ from those the confirmation prompt showed.
var errRemovalChanged = withFix(errors.New("the tasks to remove or update changed after confirmation"), "Run tick remove again.")

// parseRemoveArgs extracts raw task ID arguments and --force flag from remove command arguments.
// Returns the raw positional args in the order given and whether --force was set.
// Flags are recognised in flagArgs only; every literal is a task ID.
// ID resolution, and dropping repeats of one task, happen after the store is opened.
func parseRemoveArgs(flagArgs, literals []string) (ids []string, force bool) {
	for _, arg := range flagArgs {
		switch arg {
		case "--force", "-f":
			force = true
		default:
			ids = append(ids, arg)
		}
	}
	return append(ids, literals...), force
}

// resolveRemoveIDs resolves each raw ID to its task's full ID, keeping the first
// mention of each task, so a prefix and the full ID of one task name it once.
func resolveRemoveIDs(store *storage.Store, rawIDs []string) ([]string, error) {
	ids := make([]string, 0, len(rawIDs))
	for _, raw := range rawIDs {
		resolved, err := store.ResolveID(raw)
		if err != nil {
			return nil, err
		}
		if !slices.Contains(ids, resolved) {
			ids = append(ids, resolved)
		}
	}
	return ids, nil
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

	targetSet := make(map[string]bool, len(ids))
	for _, id := range ids {
		targetSet[id] = true
	}

	removeSet := collectDescendants(targetSet, tasks)

	return existingIDs, targetSet, removeSet, nil
}

// removedInOrder lists what a removal deletes in the order the confirmation shows
// it and the result reports it: the targets in the order given, then their
// descendants in the store's order.
func removedInOrder(tasks []task.Task, ids []string, existingIDs map[string]int, targetSet, removeSet map[string]bool) (targets, descendants []RemovedTask) {
	for _, id := range ids {
		idx := existingIDs[id]
		targets = append(targets, RemovedTask{ID: tasks[idx].ID, Title: tasks[idx].Title})
	}
	for i := range tasks {
		id := task.NormalizeID(tasks[i].ID)
		if removeSet[id] && !targetSet[id] {
			descendants = append(descendants, RemovedTask{ID: tasks[i].ID, Title: tasks[i].Title})
		}
	}
	return targets, descendants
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

	br.targetTasks, br.cascadedTasks = removedInOrder(tasks, ids, existingIDs, targetSet, removeSet)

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

	existingIDs, targetSet, removeSet, err := validateAndExpand(tasks, ids)
	if err != nil {
		return nil, result, err
	}
	if confirmed != nil && !confirmed.equal(scopeOf(tasks, removeSet)) {
		return nil, result, errRemovalChanged
	}

	targets, descendants := removedInOrder(tasks, ids, existingIDs, targetSet, removeSet)
	result.Removed = slices.Concat(targets, descendants)

	filtered := make([]task.Task, 0, len(tasks)-len(removeSet))
	for i := range tasks {
		if !removeSet[task.NormalizeID(tasks[i].ID)] {
			filtered = append(filtered, tasks[i])
		}
	}

	for i := range filtered {
		cleaned := stripIDsFromBlockedBy(filtered[i].BlockedBy, removeSet)
		if len(cleaned) != len(filtered[i].BlockedBy) {
			result.DepsUpdated = append(result.DepsUpdated, filtered[i].ID)
			filtered[i].BlockedBy = cleaned
		}
	}

	return filtered, result, nil
}

// runRemoveCommand implements the remove subcommand.
// It parses args once, resolves partial IDs via store.ResolveID, computes the blast radius
// for non-force removals using Store.ReadTasks (shared lock, read-only), runs the interactive
// confirmation prompt on the input's Stdin and Stderr, then delegates to RunRemove for
// the actual mutation, handing it the confirmed scope so the write changes only what the
// prompt showed.
func runRemoveCommand(in Input) error {
	rawIDs, force := parseRemoveArgs(in.FlagArgs, in.Literals)

	if len(rawIDs) == 0 {
		return missingArgument("task ID is required", "tick remove <id> [<id>...]")
	}

	store, err := openStore(in.Dir, in.Format)
	if err != nil {
		return err
	}

	ids, err := resolveRemoveIDs(store, rawIDs)
	if err != nil {
		store.Close()
		return err
	}

	var confirmed *removalScope
	if !force {
		tasks, readErr := store.ReadTasks()
		store.Close()
		if readErr != nil {
			return readErr
		}
		br, brErr := computeBlastRadius(tasks, ids)
		if brErr != nil {
			return brErr
		}
		if err := confirmRemovalWithCascade(br, in.Stdin, in.Stderr); err != nil {
			return err
		}
		confirmed = &br.scope
	} else {
		store.Close()
	}

	return RunRemove(RemoveInput{Input: in, IDs: ids, Confirmed: confirmed})
}

// RunRemove executes the remove command with pre-parsed, validated task IDs.
// It opens the store, applies the removal mutation (cascade + dep cleanup),
// and outputs the result through the formatter.
// in.Confirmed is the scope the confirmation prompt showed; if the scope recomputed inside
// the write differs, nothing is removed. A nil confirmed scope (--force, nothing shown)
// removes what the write finds.
// Argument parsing and confirmation prompts are handled by runRemoveCommand.
func RunRemove(in RemoveInput) error {
	store, err := openStore(in.Dir, in.Format)
	if err != nil {
		return err
	}
	defer store.Close()

	var result RemovalResult
	err = store.Mutate(func(tasks []task.Task) ([]task.Task, error) {
		filtered, r, mutErr := applyRemoval(tasks, in.IDs, in.Confirmed)
		result = r
		return filtered, mutErr
	})
	if err != nil {
		return err
	}

	if in.Format.Quiet {
		return nil
	}
	return printLine(in.Stdout, in.Formatter.FormatRemoval(result))
}

// confirmRemovalWithCascade shows the confirmation prompt with full blast radius information.
// Returns nil if the user confirms, or errAborted if they decline.
func confirmRemovalWithCascade(br blastRadius, stdin io.Reader, stderr io.Writer) error {
	hasCascade := len(br.cascadedTasks) > 0
	hasDeps := len(br.affectedDeps) > 0

	if !hasCascade && !hasDeps && len(br.targetTasks) == 1 {
		fmt.Fprintf(stderr, "Remove task %s %q? [y/N] ", br.targetTasks[0].ID, br.targetTasks[0].Title)
	} else if len(br.targetTasks) == 1 && !hasCascade && hasDeps {
		fmt.Fprintf(stderr, "Remove task %s %q?\n", br.targetTasks[0].ID, br.targetTasks[0].Title)
		fmt.Fprintf(stderr, "Will update dependencies on:\n")
		for _, d := range br.affectedDeps {
			fmt.Fprintf(stderr, "  %s %q\n", d.ID, d.Title)
		}
		fmt.Fprint(stderr, "Proceed? [y/N] ")
	} else {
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

	childrenOf := make(map[string][]string)
	for i := range tasks {
		if tasks[i].Parent == "" {
			continue
		}
		parentNorm := task.NormalizeID(tasks[i].Parent)
		childNorm := task.NormalizeID(tasks[i].ID)
		childrenOf[parentNorm] = append(childrenOf[parentNorm], childNorm)
	}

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
