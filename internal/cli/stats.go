package cli

import (
	"database/sql"
	"fmt"

	"github.com/leeovery/tick/internal/storage"
	"github.com/leeovery/tick/internal/task"
)

// RunStats executes the stats command: queries aggregate counts by status, priority,
// and workflow state (ready/blocked), then outputs via the Formatter interface.
func RunStats(in Input) error {
	if in.Format.Quiet {
		return nil
	}

	store, err := openStore(in.Dir, in.Format)
	if err != nil {
		return err
	}
	defer store.Close()

	var stats Stats

	err = store.Query(func(db *sql.DB) error {
		// Total count.
		if err := db.QueryRow("SELECT COUNT(*) FROM tasks").Scan(&stats.Total); err != nil {
			return fmt.Errorf("could not query total count: %w", err)
		}

		// Counts by status.
		rows, err := db.Query("SELECT status, COUNT(*) FROM tasks GROUP BY status")
		if err != nil {
			return fmt.Errorf("could not query status counts: %w", err)
		}
		defer rows.Close()

		for rows.Next() {
			var status string
			var count int
			if err := rows.Scan(&status, &count); err != nil {
				return fmt.Errorf("could not scan status count: %w", err)
			}
			switch task.Status(status) {
			case task.StatusOpen:
				stats.Open = count
			case task.StatusInProgress:
				stats.InProgress = count
			case task.StatusDone:
				stats.Done = count
			case task.StatusCancelled:
				stats.Cancelled = count
			}
		}
		if err := rows.Err(); err != nil {
			return fmt.Errorf("could not iterate status counts: %w", err)
		}

		// Counts by priority.
		priRows, err := db.Query("SELECT priority, COUNT(*) FROM tasks GROUP BY priority")
		if err != nil {
			return fmt.Errorf("could not query priority counts: %w", err)
		}
		defer priRows.Close()

		for priRows.Next() {
			var priority, count int
			if err := priRows.Scan(&priority, &count); err != nil {
				return fmt.Errorf("could not scan priority count: %w", err)
			}
			if p := task.Priority(priority); p.Valid() {
				stats.ByPriority[p] = count
			}
		}
		if err := priRows.Err(); err != nil {
			return fmt.Errorf("could not iterate priority counts: %w", err)
		}

		if stats.Ready, err = storage.CountReady(db); err != nil {
			return err
		}

		// Blocked count: live (open or in_progress) AND NOT ready, derived as (Open + InProgress) − Ready.
		stats.Blocked = (stats.Open + stats.InProgress) - stats.Ready

		return nil
	})
	if err != nil {
		return err
	}

	document, err := in.Formatter.FormatStats(stats)
	return printDocument(in.Stdout, document, err)
}
