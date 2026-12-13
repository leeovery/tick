package cli

import (
	"io"

	"github.com/leeovery/tick/internal/task"
)

// RunDepTree executes the dep tree command: displays the dependency tree
// for all tasks (full graph mode) or a specific task (focused mode). Every
// argument is positional, so the post-marker literals follow the flag half in order.
func RunDepTree(in Input) error {
	args := in.positional()
	if in.Format.Quiet {
		return nil
	}

	store, err := openStore(in.Dir, in.Format)
	if err != nil {
		return err
	}
	defer store.Close()

	tasks, err := store.ReadTasks()
	if err != nil {
		return err
	}

	if len(args) == 0 {
		return runFullDepTree(tasks, in.Formatter, in.Stdout)
	}
	return runFocusedDepTree(store, tasks, args[0], in.Formatter, in.Stdout)
}

// runFullDepTree builds and outputs the full dependency graph.
func runFullDepTree(tasks []task.Task, fmtr Formatter, stdout io.Writer) error {
	document, err := fmtr.FormatDepTree(BuildFullDepTree(tasks))
	return printDocument(stdout, document, err)
}

// runFocusedDepTree builds and outputs the focused dependency view for a single task.
func runFocusedDepTree(store interface{ ResolveID(string) (string, error) }, tasks []task.Task, rawID string, fmtr Formatter, stdout io.Writer) error {
	id := task.NormalizeID(rawID)

	resolvedID, err := store.ResolveID(id)
	if err != nil {
		return err
	}

	result, err := BuildFocusedDepTree(tasks, resolvedID)
	if err != nil {
		return err
	}

	document, err := fmtr.FormatDepTree(result)
	return printDocument(stdout, document, err)
}
