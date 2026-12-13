package cli

import (
	"fmt"
	"slices"

	"github.com/leeovery/tick/internal/task"
)

// depUsage is the dep command's usage line, the fix for a dep command line
// with no sub-command or an unknown one.
const depUsage = "tick dep <add|remove|tree> <task_id> <blocked_by_id>"

// runDepCommand implements the dep subcommand, routing to add/remove sub-subcommands.
func runDepCommand(in Input) error {
	if len(in.FlagArgs) == 0 {
		return missingArgument("sub-command is required", depUsage)
	}

	subCmd := in.FlagArgs[0]
	rest := in.withFlagArgs(in.FlagArgs[1:])

	switch subCmd {
	case "add":
		return RunDepAdd(rest)
	case "remove":
		return RunDepRemove(rest)
	case "tree":
		return RunDepTree(rest)
	default:
		return usageWithFix(fmt.Errorf("unknown dep sub-command %q", subCmd), "Usage: "+depUsage)
	}
}

// parseDepArgs extracts two positional IDs from the args, normalizing to lowercase.
// Returns taskID, blockedByID, and error.
func parseDepArgs(args []string, subCmd string) (string, string, error) {
	positional := append([]string{}, args...)

	if len(positional) < 2 {
		return "", "", missingArgument("two task IDs are required", fmt.Sprintf("tick dep %s <task_id> <blocked_by_id>", subCmd))
	}

	taskID := task.NormalizeID(positional[0])
	blockedByID := task.NormalizeID(positional[1])

	return taskID, blockedByID, nil
}

// RunDepAdd executes the dep add command: validates inputs, resolves partial IDs,
// adds the dependency, persists via the storage engine, and outputs confirmation via
// the Formatter. Every argument is positional, so the post-marker literals follow the
// flag half in order.
func RunDepAdd(in Input) error {
	taskID, blockedByID, err := parseDepArgs(in.positional(), "add")
	if err != nil {
		return err
	}

	store, err := openStore(in.Dir, in.Format)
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
		taskIdx, found := task.Find(tasks, taskID)
		if !found {
			return nil, fmt.Errorf("task '%s' not found", taskID)
		}

		if _, found := task.Find(tasks, blockedByID); !found {
			return nil, fmt.Errorf("task '%s' not found", blockedByID)
		}

		if slices.Contains(tasks[taskIdx].BlockedBy, blockedByID) {
			return nil, fmt.Errorf("dependency already exists: %s is already blocked by %s", taskID, blockedByID)
		}

		var sm task.StateMachine
		if err := sm.ValidateAddDep(tasks, taskID, blockedByID); err != nil {
			return nil, err
		}

		tasks[taskIdx].BlockedBy = append(tasks[taskIdx].BlockedBy, blockedByID)
		tasks[taskIdx].Updated = in.Now()

		return tasks, nil
	})
	if err != nil {
		return err
	}

	if in.Format.Quiet {
		return nil
	}
	return printLine(in.Stdout, in.Formatter.FormatDepChange("added", taskID, blockedByID))
}

// RunDepRemove executes the dep remove command: resolves partial IDs, finds the task, removes
// the dependency from blocked_by, persists via the storage engine, and outputs confirmation via
// the Formatter. Every argument is positional, so the post-marker literals follow the flag half
// in order.
func RunDepRemove(in Input) error {
	taskID, blockedByID, err := parseDepArgs(in.positional(), "remove")
	if err != nil {
		return err
	}

	store, err := openStore(in.Dir, in.Format)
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
		taskIdx, found := task.Find(tasks, taskID)
		if !found {
			return nil, fmt.Errorf("task '%s' not found", taskID)
		}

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
		tasks[taskIdx].Updated = in.Now()

		return tasks, nil
	})
	if err != nil {
		return err
	}

	if in.Format.Quiet {
		return nil
	}
	return printLine(in.Stdout, in.Formatter.FormatDepChange("removed", taskID, blockedByID))
}
