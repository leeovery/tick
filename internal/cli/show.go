package cli

import (
	"context"
	"errors"

	"github.com/leeovery/tick/internal/task"
)

// RunShow executes the show command: asks the store for a task's detail and
// outputs the bare value of a single selected field, or the detail document —
// narrowed to the selected fields when one was given — via the Formatter.
func RunShow(ctx context.Context, in Input) error {
	rawID, selection, err := parseShowArgs(in.FlagArgs, in.Literals)
	if err != nil {
		return usage(err)
	}
	if rawID == "" {
		return missingArgument("task ID is required", "show")
	}
	if in.Format.Quiet && selection != nil {
		return usage(errors.New("--quiet cannot be combined with --field"))
	}

	store, err := openStore(in.Dir, in.Format)
	if err != nil {
		return err
	}
	defer store.Close()

	id, err := task.ParsePartialID(rawID)
	if err != nil {
		return err
	}

	d, err := store.Detail(ctx, id)
	if err != nil {
		return err
	}
	detail := TaskDetail{Detail: d}

	if err := selection.ValidatePositions(detail); err != nil {
		return err
	}

	if value, ok := bareFieldValue(detail, selection); ok {
		if value == "" {
			return nil
		}
		return printLine(in.Stdout, value)
	}

	if in.Format.Quiet {
		return printLine(in.Stdout, string(detail.Task.ID))
	}

	detail.Fields = selection
	document, err := in.Formatter.FormatTaskDetail(detail)
	if err == nil && document == "" {
		return nil
	}
	return printDocument(in.Stdout, document, refusalFix(err, "tick show "+string(detail.Task.ID)+" --json"))
}
