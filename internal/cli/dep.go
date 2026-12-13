package cli

import (
	"fmt"
	"io"
	"slices"
	"time"

	"github.com/leeovery/tick/internal/task"
)

// handleDep implements the dep subcommand, routing to add/remove sub-subcommands.
func (a *App) handleDep(fc FormatConfig, fmtr Formatter, flagArgs, literals []string) error {
	dir, err := a.Getwd()
	if err != nil {
		return fmt.Errorf("could not determine working directory: %w", err)
	}

	if len(flagArgs) == 0 {
		return fmt.Errorf("sub-command required. Usage: tick dep <add|remove|tree> <task_id> <blocked_by_id>")
	}

	subCmd := flagArgs[0]
	rest := flagArgs[1:]

	switch subCmd {
	case "add":
		return RunDepAdd(dir, fc, fmtr, rest, literals, a.Stdout)
	case "remove":
		return RunDepRemove(dir, fc, fmtr, rest, literals, a.Stdout)
	case "tree":
		return RunDepTree(dir, fc, fmtr, rest, literals, a.Stdout)
	default:
		return fmt.Errorf("unknown dep sub-command '%s'. Usage: tick dep <add|remove|tree> <task_id> <blocked_by_id>", subCmd)
	}
}

// parseDepArgs extracts two positional IDs from the args, normalizing to lowercase.
// Returns taskID, blockedByID, and error.
func parseDepArgs(args []string, subCmd string) (string, string, error) {
	positional := append([]string{}, args...)

	if len(positional) < 2 {
		return "", "", fmt.Errorf("two IDs required. Usage: tick dep %s <task_id> <blocked_by_id>", subCmd)
	}

	taskID := task.NormalizeID(positional[0])
	blockedByID := task.NormalizeID(positional[1])

	return taskID, blockedByID, nil
}

// RunDepAdd executes the dep add command: validates inputs, resolves partial IDs,
// adds the dependency, persists via the storage engine, and outputs confirmation via
// the Formatter. Every argument is positional, so the post-marker literals follow the
// flag half in order.
func RunDepAdd(dir string, fc FormatConfig, fmtr Formatter, flagArgs, literals []string, stdout io.Writer) error {
	taskID, blockedByID, err := parseDepArgs(slices.Concat(flagArgs, literals), "add")
	if err != nil {
		return err
	}

	store, err := openStore(dir, fc)
	if err != nil {
		return err
	}
	defer store.Close()

	taskID, err = store.ResolveID(taskID)
	if err != nil {
		return err
	}
	blockedByID, err = store.ResolveID(blockedByID)
	if err != nil {
		return err
	}

	err = store.Mutate(func(tasks []task.Task) ([]task.Task, error) {
		// Find task_id.
		taskIdx := -1
		for i := range tasks {
			if tasks[i].ID == taskID {
				taskIdx = i
				break
			}
		}
		if taskIdx == -1 {
			return nil, fmt.Errorf("task '%s' not found", taskID)
		}

		// Find blocked_by_id.
		blockedByFound := false
		for i := range tasks {
			if tasks[i].ID == blockedByID {
				blockedByFound = true
				break
			}
		}
		if !blockedByFound {
			return nil, fmt.Errorf("task '%s' not found", blockedByID)
		}

		// Check duplicate.
		if slices.Contains(tasks[taskIdx].BlockedBy, blockedByID) {
			return nil, fmt.Errorf("dependency already exists: %s is already blocked by %s", taskID, blockedByID)
		}

		// Validate dependency (self-ref, cycle, child-blocked-by-parent, cancelled blocker).
		var sm task.StateMachine
		if err := sm.ValidateAddDep(tasks, taskID, blockedByID); err != nil {
			return nil, err
		}

		// Add dependency and update timestamp.
		tasks[taskIdx].BlockedBy = append(tasks[taskIdx].BlockedBy, blockedByID)
		tasks[taskIdx].Updated = time.Now().UTC().Truncate(time.Second)

		return tasks, nil
	})
	if err != nil {
		return err
	}

	if fc.Quiet {
		return nil
	}
	return printLine(stdout, fmtr.FormatDepChange("added", taskID, blockedByID))
}

// RunDepRemove executes the dep remove command: resolves partial IDs, finds the task, removes
// the dependency from blocked_by, persists via the storage engine, and outputs confirmation via
// the Formatter. Every argument is positional, so the post-marker literals follow the flag half
// in order.
func RunDepRemove(dir string, fc FormatConfig, fmtr Formatter, flagArgs, literals []string, stdout io.Writer) error {
	taskID, blockedByID, err := parseDepArgs(slices.Concat(flagArgs, literals), "remove")
	if err != nil {
		return err
	}

	store, err := openStore(dir, fc)
	if err != nil {
		return err
	}
	defer store.Close()

	taskID, err = store.ResolveID(taskID)
	if err != nil {
		return err
	}
	blockedByID, err = store.ResolveID(blockedByID)
	if err != nil {
		return err
	}

	err = store.Mutate(func(tasks []task.Task) ([]task.Task, error) {
		// Find task_id.
		taskIdx := -1
		for i := range tasks {
			if tasks[i].ID == taskID {
				taskIdx = i
				break
			}
		}
		if taskIdx == -1 {
			return nil, fmt.Errorf("task '%s' not found", taskID)
		}

		// Check blocked_by_id exists in the blocked_by array.
		depIdx := -1
		for i, dep := range tasks[taskIdx].BlockedBy {
			if dep == blockedByID {
				depIdx = i
				break
			}
		}
		if depIdx == -1 {
			return nil, fmt.Errorf("%s is not a dependency of %s", blockedByID, taskID)
		}

		// Remove from blocked_by (preserve order).
		tasks[taskIdx].BlockedBy = append(
			tasks[taskIdx].BlockedBy[:depIdx],
			tasks[taskIdx].BlockedBy[depIdx+1:]...,
		)
		tasks[taskIdx].Updated = time.Now().UTC().Truncate(time.Second)

		return tasks, nil
	})
	if err != nil {
		return err
	}

	if fc.Quiet {
		return nil
	}
	return printLine(stdout, fmtr.FormatDepChange("removed", taskID, blockedByID))
}
