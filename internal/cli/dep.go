package cli

import (
	"context"
	"fmt"

	"github.com/leeovery/tick/internal/task"
)

// depUsage is the dep command's usage line, the fix for a dep command line
// with no sub-command or an unknown one.
const depUsage = "tick dep <add|remove|tree> <task_id> <blocked_by_id>"

// runDepCommand implements the dep subcommand, routing to add/remove sub-subcommands.
func runDepCommand(ctx context.Context, in Input) error {
	if len(in.FlagArgs) == 0 {
		return missingArgument("sub-command is required", depUsage)
	}

	subCmd := in.FlagArgs[0]
	rest := in.withFlagArgs(in.FlagArgs[1:])

	switch subCmd {
	case "add":
		return RunDepAdd(ctx, rest)
	case "remove":
		return RunDepRemove(ctx, rest)
	case "tree":
		return RunDepTree(ctx, rest)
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

// RunDepAdd executes the dep add command: it adds the dependency through
// task.AddDep inside one write and confirms it through the Formatter. Every
// argument is positional, so the post-marker literals follow the flag half in order.
func RunDepAdd(ctx context.Context, in Input) error {
	return runDepChange(ctx, in, "add", "added", task.AddDep)
}

// RunDepRemove executes the dep remove command: it removes the dependency
// through task.RemoveDep inside one write and confirms it through the
// Formatter. Every argument is positional, so the post-marker literals follow
// the flag half in order.
func RunDepRemove(ctx context.Context, in Input) error {
	return runDepChange(ctx, in, "remove", "removed", task.RemoveDep)
}

// depChange is an operation that changes one dependency.
type depChange func([]task.Task, task.DepInput) ([]task.Task, task.Dep, error)

// runDepChange runs the dep sub-command subCmd: it reads the two task IDs,
// applies change to them inside one write, and confirms the dependency as
// action.
func runDepChange(ctx context.Context, in Input, subCmd, action string, change depChange) error {
	taskInput, blockedByInput, err := parseDepArgs(in.positional(), subCmd)
	if err != nil {
		return err
	}

	store, err := openStore(in.Dir, in.Format)
	if err != nil {
		return err
	}
	defer store.Close()

	input, err := parseDepInput(taskInput, blockedByInput)
	if err != nil {
		return err
	}

	var dep task.Dep
	err = store.Mutate(ctx, func(tasks []task.Task) ([]task.Task, error) {
		input.Now = in.Now()
		tasks, d, err := change(tasks, input)
		dep = d
		return tasks, err
	})
	if err != nil {
		return err
	}

	if in.Format.Quiet {
		return nil
	}
	return printLine(in.Stdout, in.Formatter.FormatDepChange(action, string(dep.ID), string(dep.BlockedBy)))
}

// parseDepInput reads the two task IDs a dep command names, as typed: the
// task, then its blocker.
func parseDepInput(taskInput, blockedByInput string) (task.DepInput, error) {
	var input task.DepInput
	var err error
	if input.ID, err = task.ParsePartialID(taskInput); err != nil {
		return input, err
	}
	input.BlockedBy, err = task.ParsePartialID(blockedByInput)
	return input, err
}
