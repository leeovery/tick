package cli

import (
	"fmt"
	"slices"

	"github.com/leeovery/tick/internal/storage"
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

// parseDepArgs extracts the two task IDs, as typed, from the args, refusing
// fewer than two.
func parseDepArgs(args []string, subCmd string) (taskInput, blockedByInput string, err error) {
	if len(args) < 2 {
		return "", "", missingArgument("two task IDs are required", fmt.Sprintf("tick dep %s <task_id> <blocked_by_id>", subCmd))
	}
	return args[0], args[1], nil
}

// resolveDepIDs resolves the two task IDs a dep command names, as typed.
func resolveDepIDs(store *storage.Store, taskInput, blockedByInput string) (taskID, blockedByID task.ID, err error) {
	if taskID, err = store.ResolveID(taskInput); err != nil {
		return "", "", err
	}
	if blockedByID, err = store.ResolveID(blockedByInput); err != nil {
		return "", "", err
	}
	return taskID, blockedByID, nil
}

// RunDepAdd executes the dep add command: validates inputs, resolves partial IDs,
// adds the dependency, persists via the storage engine, and outputs confirmation via
// the Formatter. Every argument is positional, so the post-marker literals follow the
// flag half in order.
func RunDepAdd(in Input) error {
	taskInput, blockedByInput, err := parseDepArgs(in.positional(), "add")
	if err != nil {
		return err
	}

	store, err := openStore(in.Dir, in.Format)
	if err != nil {
		return err
	}
	defer store.Close()

	taskID, blockedByID, err := resolveDepIDs(store, taskInput, blockedByInput)
	if err != nil {
		return err
	}

	err = store.Mutate(func(tasks []task.Task) ([]task.Task, error) {
		taskIdx, found := task.Find(tasks, taskID)
		if !found {
			return nil, task.NotFound(taskID)
		}

		if _, found := task.Find(tasks, blockedByID); !found {
			return nil, task.NotFound(blockedByID)
		}

		if slices.Contains(tasks[taskIdx].BlockedBy, blockedByID) {
			return nil, fmt.Errorf("dependency already exists: %s is already blocked by %s", taskID, blockedByID)
		}

		if err := task.ValidateAddDep(tasks, taskID, blockedByID); err != nil {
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
	return printLine(in.Stdout, in.Formatter.FormatDepChange("added", string(taskID), string(blockedByID)))
}

// RunDepRemove executes the dep remove command: resolves partial IDs, finds the task, removes
// the dependency from blocked_by, persists via the storage engine, and outputs confirmation via
// the Formatter. Every argument is positional, so the post-marker literals follow the flag half
// in order.
func RunDepRemove(in Input) error {
	taskInput, blockedByInput, err := parseDepArgs(in.positional(), "remove")
	if err != nil {
		return err
	}

	store, err := openStore(in.Dir, in.Format)
	if err != nil {
		return err
	}
	defer store.Close()

	taskID, blockedByID, err := resolveDepIDs(store, taskInput, blockedByInput)
	if err != nil {
		return err
	}

	err = store.Mutate(func(tasks []task.Task) ([]task.Task, error) {
		taskIdx, found := task.Find(tasks, taskID)
		if !found {
			return nil, task.NotFound(taskID)
		}

		depIdx := slices.Index(tasks[taskIdx].BlockedBy, blockedByID)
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
	return printLine(in.Stdout, in.Formatter.FormatDepChange("removed", string(taskID), string(blockedByID)))
}
