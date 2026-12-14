package cli

import (
	"context"

	"github.com/leeovery/tick/internal/task"
)

// RunDepTree executes the dep tree command: displays the dependency tree
// for all tasks (full graph mode) or a specific task (focused mode). Every
// argument is positional, so the post-marker literals follow the flag half in order.
func RunDepTree(ctx context.Context, in Input) error {
	args := in.positional()
	if in.Format.Quiet {
		return nil
	}

	store, err := openStore(in.Dir, in.Format)
	if err != nil {
		return err
	}
	defer store.Close()

	var focus task.PartialID
	if len(args) > 0 {
		if focus, err = task.ParsePartialID(args[0]); err != nil {
			return err
		}
	}

	tasks, err := store.ReadTasks(ctx)
	if err != nil {
		return err
	}

	result, err := buildDepTree(tasks, focus)
	if err != nil {
		return err
	}
	document, err := in.Formatter.FormatDepTree(result)
	return printDocument(in.Stdout, document, refusalFix(err, in.asJSON()))
}

// buildDepTree builds the tree focused on the task focus names, or the full
// graph when focus is empty.
func buildDepTree(tasks []task.Task, focus task.PartialID) (DepTreeResult, error) {
	if focus == "" {
		return BuildFullDepTree(tasks), nil
	}
	return BuildFocusedDepTree(tasks, focus)
}
