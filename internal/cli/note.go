package cli

import (
	"context"
	"fmt"
	"strings"

	"github.com/leeovery/tick/internal/task"
)

// noteUsage is the note command's usage line, the fix for a note command line
// with no sub-command or an unknown one.
const noteUsage = "tick note <add|remove> <task_id> <text>"

// runNoteCommand implements the note subcommand, routing to add and remove sub-subcommands.
func runNoteCommand(ctx context.Context, in Input) error {
	if len(in.FlagArgs) == 0 {
		return missingArgument("sub-command is required", noteUsage)
	}

	subCmd := in.FlagArgs[0]
	rest := in.withFlagArgs(in.FlagArgs[1:])

	switch subCmd {
	case "add":
		return RunNoteAdd(ctx, rest)
	case "remove":
		return RunNoteRemove(ctx, rest)
	default:
		return usageWithFix(fmt.Errorf("unknown note sub-command %q", subCmd), "Usage: "+noteUsage)
	}
}

// RunNoteAdd executes the note add command: it checks the text, adds the note
// through task.AddNote inside one write, and outputs the task. Every argument
// is positional, so the post-marker literals follow the flag half in order.
func RunNoteAdd(ctx context.Context, in Input) error {
	positional := in.positional()
	if len(positional) == 0 {
		return missingArgument("task ID is required", "tick note add <task_id> <text>")
	}

	text := task.TrimNoteText(strings.Join(positional[1:], " "))
	if err := task.ValidateNoteText(text); err != nil {
		return usage(err)
	}

	store, err := openStore(in.Dir, in.Format)
	if err != nil {
		return err
	}
	defer store.Close()

	input := task.AddNoteInput{Text: text}
	if input.ID, err = task.ParsePartialID(positional[0]); err != nil {
		return err
	}

	var noted task.Task
	err = store.Mutate(ctx, func(tasks []task.Task) ([]task.Task, error) {
		input.Now = in.Now()
		tasks, t, err := task.AddNote(tasks, input)
		noted = t
		return tasks, err
	})
	if err != nil {
		return err
	}

	return outputMutationResult(ctx, in, store, noted.ID, nil)
}

// RunNoteRemove executes the note remove command: it reads the task ID and the
// note's 1-based index, removes the note through task.RemoveNote inside one
// write, and outputs the task. Every argument is positional, so the post-marker
// literals follow the flag half in order.
func RunNoteRemove(ctx context.Context, in Input) error {
	args := in.positional()
	if len(args) < 1 {
		return missingArgument("task ID is required", "tick note remove <task_id> <index>")
	}
	if len(args) < 2 {
		return missingArgument("index is required", "tick note remove <task_id> <index>")
	}

	index, err := parseOrdinal("index", args[1])
	if err != nil {
		return usage(err)
	}

	store, err := openStore(in.Dir, in.Format)
	if err != nil {
		return err
	}
	defer store.Close()

	input := task.RemoveNoteInput{Index: index}
	if input.ID, err = task.ParsePartialID(args[0]); err != nil {
		return err
	}

	var noted task.Task
	err = store.Mutate(ctx, func(tasks []task.Task) ([]task.Task, error) {
		input.Now = in.Now()
		tasks, t, err := task.RemoveNote(tasks, input)
		noted = t
		return tasks, err
	})
	if err != nil {
		return err
	}

	return outputMutationResult(ctx, in, store, noted.ID, nil)
}
