package cli

import (
	"context"

	"github.com/leeovery/tick/internal/task"
)

// RunRebuild executes the rebuild command: forces a complete SQLite cache rebuild
// from JSONL, bypassing the freshness check. All lock management and file operations
// are delegated to the Store.
func RunRebuild(ctx context.Context, in Input) error {
	store, err := openStore(in.Dir, in.Format)
	if err != nil {
		return err
	}
	defer store.Close()

	count, err := store.Rebuild(ctx)
	if err != nil {
		return err
	}

	if in.Format.Quiet {
		return nil
	}
	return printLine(in.Stdout, in.Formatter.FormatMessage("Cache rebuilt: "+task.CountOf(count, "task", "tasks")))
}
