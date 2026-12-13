package cli

import (
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/leeovery/tick/internal/task"
)

// noteUsage is the note command's usage line, the fix for a note command line
// with no sub-command or an unknown one.
const noteUsage = "tick note <add|remove> <task_id> <text>"

// handleNote implements the note subcommand, routing to add and remove sub-subcommands.
func (a *App) handleNote(fc FormatConfig, fmtr Formatter, flagArgs, literals []string) error {
	dir, err := a.Getwd()
	if err != nil {
		return fmt.Errorf("could not determine working directory: %w", err)
	}

	if len(flagArgs) == 0 {
		return missingArgument("sub-command is required", noteUsage)
	}

	subCmd := flagArgs[0]
	rest := flagArgs[1:]

	switch subCmd {
	case "add":
		return RunNoteAdd(dir, fc, fmtr, rest, literals, a.Stdout)
	case "remove":
		return RunNoteRemove(dir, fc, fmtr, rest, literals, a.Stdout)
	default:
		return usageWithFix(fmt.Errorf("unknown note sub-command %q", subCmd), "Usage: "+noteUsage)
	}
}

// RunNoteAdd executes the note add command: parses args, validates text,
// resolves partial ID, appends a Note to the task, and outputs the result. Every
// argument is positional, so the post-marker literals follow the flag half in order.
func RunNoteAdd(dir string, fc FormatConfig, fmtr Formatter, flagArgs, literals []string, stdout io.Writer) error {
	positional := slices.Concat(flagArgs, literals)

	if len(positional) == 0 {
		return missingArgument("task ID is required", "tick note add <task_id> <text>")
	}

	rawID := task.NormalizeID(positional[0])
	textParts := positional[1:]

	text := task.TrimNoteText(strings.Join(textParts, " "))

	if err := task.ValidateNoteText(text); err != nil {
		return usage(err)
	}

	store, err := openStore(dir, fc)
	if err != nil {
		return err
	}
	defer store.Close()

	id, err := store.ResolveID(rawID)
	if err != nil {
		return err
	}

	err = store.Mutate(func(tasks []task.Task) ([]task.Task, error) {
		i, found := task.Find(tasks, id)
		if !found {
			return nil, fmt.Errorf("task '%s' not found", id)
		}
		now := time.Now().UTC().Truncate(time.Second)
		note := task.Note{
			Text:    text,
			Created: now,
		}
		tasks[i].Notes = append(tasks[i].Notes, note)
		tasks[i].Updated = now
		return tasks, nil
	})
	if err != nil {
		return err
	}

	return outputMutationResult(store, id, fc, fmtr, stdout, nil)
}

// RunNoteRemove executes the note remove command: parses args (task ID and 1-based index),
// validates the index, resolves partial ID, removes the note at the given position,
// and outputs the result. Every argument is positional, so the post-marker literals
// follow the flag half in order.
func RunNoteRemove(dir string, fc FormatConfig, fmtr Formatter, flagArgs, literals []string, stdout io.Writer) error {
	args := slices.Concat(flagArgs, literals)
	if len(args) < 1 {
		return missingArgument("task ID is required", "tick note remove <task_id> <index>")
	}
	if len(args) < 2 {
		return missingArgument("index is required", "tick note remove <task_id> <index>")
	}

	rawID := task.NormalizeID(args[0])

	index, err := strconv.Atoi(args[1])
	if err != nil {
		return usage(fmt.Errorf("invalid index %q: must be an integer", args[1]))
	}
	if index < 1 {
		return usage(fmt.Errorf("index must be >= 1, got %d", index))
	}

	store, err := openStore(dir, fc)
	if err != nil {
		return err
	}
	defer store.Close()

	id, err := store.ResolveID(rawID)
	if err != nil {
		return err
	}

	err = store.Mutate(func(tasks []task.Task) ([]task.Task, error) {
		i, found := task.Find(tasks, id)
		if !found {
			return nil, fmt.Errorf("task '%s' not found", id)
		}
		if len(tasks[i].Notes) == 0 {
			return nil, fmt.Errorf("task has no notes to remove")
		}
		if index > len(tasks[i].Notes) {
			return nil, fmt.Errorf("index %d out of range: task has %d note(s)", index, len(tasks[i].Notes))
		}
		idx := index - 1
		tasks[i].Notes = append(tasks[i].Notes[:idx], tasks[i].Notes[idx+1:]...)
		tasks[i].Updated = time.Now().UTC().Truncate(time.Second)
		return tasks, nil
	})
	if err != nil {
		return err
	}

	return outputMutationResult(store, id, fc, fmtr, stdout, nil)
}
