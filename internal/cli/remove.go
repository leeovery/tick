package cli

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"strings"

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
// it plans the removal through task.PlanRemoval over one read of the store
// (shared lock, read-only), runs the interactive confirmation prompt on the
// input's Stdin and Stderr, and hands RunRemove the confirmed scope, so the
// write changes only what the prompt showed.
func runRemoveCommand(in Input) error {
	rawIDs, force := parseRemoveArgs(in.FlagArgs, in.Literals)

	if len(rawIDs) == 0 {
		return missingArgument("task ID is required", "tick remove <id> [<id>...]")
	}

	store, err := openStore(in.Dir, in.Format)
	if err != nil {
		return err
	}

	ids, err := task.ParsePartialIDs(rawIDs)
	if err != nil {
		store.Close()
		return err
	}

	var confirmed *task.RemovalScope
	if !force {
		tasks, readErr := store.ReadTasks()
		store.Close()
		if readErr != nil {
			return readErr
		}
		plan, planErr := task.PlanRemoval(tasks, ids)
		if planErr != nil {
			return planErr
		}
		if err := confirmRemovalWithCascade(plan, in.Stdin, in.Stderr); err != nil {
			return err
		}
		confirmed = new(plan.Scope())
	} else {
		store.Close()
	}

	return RunRemove(RemoveInput{Input: in, IDs: ids, Confirmed: confirmed})
}

// RunRemove executes the remove command with the task IDs as typed: it removes
// them, their descendants and the dependencies on them through task.Remove
// inside one write, and outputs the result through the formatter.
// in.Confirmed is the scope the confirmation prompt showed; if the scope worked
// out inside the write differs, nothing is removed. A nil confirmed scope
// (--force, nothing shown) removes what the write finds.
// Argument parsing and confirmation prompts are handled by runRemoveCommand.
func RunRemove(in RemoveInput) error {
	store, err := openStore(in.Dir, in.Format)
	if err != nil {
		return err
	}
	defer store.Close()

	var removal task.Removal
	err = store.Mutate(func(tasks []task.Task) ([]task.Task, error) {
		left, r, err := task.Remove(tasks, task.RemoveInput{IDs: in.IDs, Confirmed: in.Confirmed})
		removal = r
		return left, err
	})
	if errors.Is(err, task.ErrRemovalChanged) {
		return withFix(err, "Run tick remove again.")
	}
	if err != nil {
		return err
	}

	if in.Format.Quiet {
		return nil
	}
	return printLine(in.Stdout, in.Formatter.FormatRemoval(removalResult(removal)))
}

// confirmRemovalWithCascade shows the confirmation prompt for plan: its targets, their
// descendants and the tasks whose dependencies it updates.
// Returns nil if the user confirms, or errAborted if they decline.
func confirmRemovalWithCascade(plan task.Removal, stdin io.Reader, stderr io.Writer) error {
	hasCascade := len(plan.Descendants) > 0
	hasDeps := len(plan.DepsUpdated) > 0

	if !hasCascade && !hasDeps && len(plan.Targets) == 1 {
		fmt.Fprintf(stderr, "Remove task %s %q? [y/N] ", plan.Targets[0].ID, plan.Targets[0].Title)
	} else if len(plan.Targets) == 1 && !hasCascade && hasDeps {
		fmt.Fprintf(stderr, "Remove task %s %q?\n", plan.Targets[0].ID, plan.Targets[0].Title)
		fmt.Fprintf(stderr, "Will update dependencies on:\n")
		for _, d := range plan.DepsUpdated {
			fmt.Fprintf(stderr, "  %s %q\n", d.ID, d.Title)
		}
		fmt.Fprint(stderr, "Proceed? [y/N] ")
	} else {
		if len(plan.Targets) == 1 {
			fmt.Fprintf(stderr, "Remove task %s %q?\n", plan.Targets[0].ID, plan.Targets[0].Title)
		} else {
			fmt.Fprintf(stderr, "Remove %d tasks?\n", len(plan.Targets))
			for _, t := range plan.Targets {
				fmt.Fprintf(stderr, "  %s %q\n", t.ID, t.Title)
			}
		}
		if hasCascade {
			fmt.Fprintf(stderr, "Will also remove descendants:\n")
			for _, c := range plan.Descendants {
				fmt.Fprintf(stderr, "  %s %q\n", c.ID, c.Title)
			}
		}
		if hasDeps {
			fmt.Fprintf(stderr, "Will update dependencies on:\n")
			for _, d := range plan.DepsUpdated {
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
