package cli

import "context"

// RunStats executes the stats command: asks the store for its counts by status,
// priority and workflow state (ready/blocked), then outputs them via the
// Formatter interface.
func RunStats(ctx context.Context, in Input) error {
	if in.Format.Quiet {
		return nil
	}

	store, err := openStore(in.Dir, in.Format)
	if err != nil {
		return err
	}
	defer store.Close()

	stats, err := store.Stats(ctx)
	if err != nil {
		return err
	}

	document, err := in.Formatter.FormatStats(stats)
	return printDocument(in.Stdout, document, err)
}
