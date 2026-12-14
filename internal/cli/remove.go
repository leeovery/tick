package cli

import (
	"bufio"
	"fmt"
	"io"
	"strings"

	"github.com/leeovery/tick/internal/storage"
	"github.com/leeovery/tick/internal/task"
)

// errAborted is returned when the user declines a confirmation prompt, which has
// already said so.
var errAborted = fmt.Errorf("aborted: %w", errReported)

// parseRemoveArgs extracts raw task ID arguments and --force flag from remove command arguments.
// Returns the raw positional args in the order given and whether --force was set.
// Flags are recognised in flagArgs only; every literal is a task ID.
// ID resolution, and dropping repeats of one task, happen inside the operation.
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

// removedTask is t as a removal names it.
func removedTask(t task.Task) RemovedTask {
	return RemovedTask{ID: string(t.ID), Title: t.Title}
}

// removalResult is r as the formatters render it.
func removalResult(r task.Removal) RemovalResult {
	var result RemovalResult
	for _, t := range r.Removed() {
		result.Removed = append(result.Removed, removedTask(t))
	}
	for _, t := range r.DepsUpdated {
		result.DepsUpdated = append(result.DepsUpdated, string(t.ID))
	}
	return result
}

// runRemoveCommand implements the remove subcommand. Unless --force is given,
// it plans the removal and has it confirmed through confirmRemoval, so the
// write changes only what the prompt showed.
func runRemoveCommand(in Input) error {
	rawIDs, force := parseRemoveArgs(in.FlagArgs, in.Literals)

	if len(rawIDs) == 0 {
		return missingArgument("task ID is required", "tick remove <id> [<id>...]")
	}

	// Opened before the IDs are read, so "not a tick project" is reported ahead
	// of an ID too short.
	store, err := openStore(in.Dir, in.Format)
	if err != nil {
		return err
	}
	defer store.Close()

	ids, err := task.ParsePartialIDs(rawIDs)
	if err != nil {
		return err
	}

	var confirmed *task.RemovalScope
	if !force {
		if confirmed, err = confirmRemoval(store, ids, in.Stdin, in.Stderr); err != nil {
			return err
		}
	}

	return removeTasks(store, RemoveInput{Input: in, IDs: ids, Confirmed: confirmed})
}

// confirmRemoval plans the removal of the tasks ids name through
// task.PlanRemoval over one read of store (shared lock, read-only), runs the
// confirmation prompt on stdin and stderr, and returns the scope it showed.
func confirmRemoval(store *storage.Store, ids []task.PartialID, stdin io.Reader, stderr io.Writer) (*task.RemovalScope, error) {
	tasks, err := store.ReadTasks()
	if err != nil {
		return nil, err
	}
	plan, err := task.PlanRemoval(tasks, ids)
	if err != nil {
		return nil, err
	}
	if err := confirmRemovalWithCascade(plan, stdin, stderr); err != nil {
		return nil, err
	}
	return new(plan.Scope()), nil
}

// removeTasks removes the tasks in.IDs name, their descendants and the
// dependencies on them through task.Remove inside one write to store, and
// outputs the result through the formatter. in.Confirmed is the scope the
// confirmation prompt showed; if the removal worked out inside the write
// differs, nothing is removed. A nil confirmed scope (--force, nothing shown)
// removes what the write finds.
func removeTasks(store *storage.Store, in RemoveInput) error {
	var removal task.Removal
	err := store.Mutate(func(tasks []task.Task) ([]task.Task, error) {
		left, r, err := task.Remove(tasks, task.RemoveInput{IDs: in.IDs, Confirmed: in.Confirmed, Now: in.Now()})
		removal = r
		return left, err
	})
	if err != nil {
		return err
	}

	if in.Format.Quiet {
		return nil
	}
	return printLine(in.Stdout, in.Formatter.FormatRemoval(removalResult(removal)))
}

// confirmRemovalWithCascade shows the confirmation prompt for plan on stderr
// and reads the answer from stdin. Returns nil if the user confirms, errAborted
// if they decline, or the error of a prompt that could not be shown, since an
// answer to a prompt nobody saw confirms nothing.
func confirmRemovalWithCascade(plan task.Removal, stdin io.Reader, stderr io.Writer) error {
	if _, err := stderr.Write(removalPrompt(plan)); err != nil {
		return fmt.Errorf("could not show the confirmation prompt: %w", err)
	}

	line, _ := bufio.NewReader(stdin).ReadString('\n')
	response := strings.ToLower(strings.TrimSpace(line))

	if response == "y" || response == "yes" {
		return nil
	}

	_, _ = io.WriteString(stderr, "Aborted.\n") // the exit code reports the decline
	return errAborted
}

// removalPrompt is the confirmation prompt for plan: its targets, their
// descendants and the tasks whose dependencies it updates.
func removalPrompt(plan task.Removal) []byte {
	hasCascade := len(plan.Descendants) > 0
	hasDeps := len(plan.DepsUpdated) > 0

	if !hasCascade && !hasDeps && len(plan.Targets) == 1 {
		return fmt.Appendf(nil, "Remove task %s %q? [y/N] ", plan.Targets[0].ID, plan.Targets[0].Title)
	}

	var p []byte
	if len(plan.Targets) == 1 {
		p = fmt.Appendf(p, "Remove task %s %q?\n", plan.Targets[0].ID, plan.Targets[0].Title)
	} else {
		p = fmt.Appendf(p, "Remove %d tasks?\n", len(plan.Targets))
		p = appendPromptTasks(p, plan.Targets)
	}
	if hasCascade {
		p = append(p, "Will also remove descendants:\n"...)
		p = appendPromptTasks(p, plan.Descendants)
	}
	if hasDeps {
		p = append(p, "Will update dependencies on:\n"...)
		p = appendPromptTasks(p, plan.DepsUpdated)
	}
	return append(p, "Proceed? [y/N] "...)
}

// appendPromptTasks appends a prompt line naming each of tasks to p.
func appendPromptTasks(p []byte, tasks []task.Task) []byte {
	for _, t := range tasks {
		p = fmt.Appendf(p, "  %s %q\n", t.ID, t.Title)
	}
	return p
}
