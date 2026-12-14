package cli

import (
	"context"
	"fmt"
	"strings"

	"github.com/leeovery/tick/internal/task"
)

// runNoteCommand implements the note subcommand, routing to add and remove sub-subcommands.
func runNoteCommand(ctx context.Context, in Input) error {
	if len(in.FlagArgs) == 0 {
		return missingArgument("sub-command is required", "note")
	}

	subCmd := in.FlagArgs[0]
	run, ok := noteRunners[subCmd]
	if !ok {
		return usageWithFix(fmt.Errorf("unknown note sub-command %q", subCmd), usageFix("note"))
	}
	return run(ctx, in.withFlagArgs(in.FlagArgs[1:]))
}

// noteRunners runs each of note's sub-commands, keyed by the names help's
// subcommands list gives them.
var noteRunners = map[string]func(context.Context, Input) error{
	"add":    RunNoteAdd,
	"remove": RunNoteRemove,
}

// RunNoteAdd executes the note add command: it checks the text, adds the note
// through task.AddNote inside one write, and outputs the task. Every argument
// is positional, so the post-marker literals follow the flag half in order.
func RunNoteAdd(ctx context.Context, in Input) error {
	positional := in.positional()
	if len(positional) == 0 {
		return missingArgument("task ID is required", "note add")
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
		return missingArgument("task ID is required", "note remove")
	}
	if len(args) < 2 {
		return missingArgument("index is required", "note remove")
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
