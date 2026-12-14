package storage

import (
	"context"
	"database/sql"
	"fmt"
	"strings"

	"github.com/leeovery/tick/internal/task"
)

// Stats counts the store's tasks: in all, by status, by priority, and how many
// of the live ones are ready and how many blocked.
type Stats struct {
	Total      int
	Open       int
	InProgress int
	Done       int
	Cancelled  int
	Ready      int
	Blocked    int
	ByPriority [task.PriorityMax + 1]int // indexed by priority
}

// Stats counts the store's tasks. A live task is either ready or blocked, so
// Blocked is the live tasks less the ready ones.
func (s *Store) Stats(ctx context.Context) (Stats, error) {
	var stats Stats
	err := s.query(ctx, func(db *sql.DB) error {
		var err error
		stats, err = queryStats(ctx, db)
		return err
	})
	return stats, err
}

// queryStats counts the tasks by status and by priority, then the ready ones.
func queryStats(ctx context.Context, db *sql.DB) (Stats, error) {
	var stats Stats
	byStatus, err := queryRows(ctx, db, scanStatusCount, `SELECT status, COUNT(*) FROM tasks GROUP BY status`)
	if err != nil {
		return Stats{}, fmt.Errorf("could not query status counts: %w", err)
	}
	for _, c := range byStatus {
		stats.Total += c.count
		stats.addStatus(c.status, c.count)
	}

	byPriority, err := queryRows(ctx, db, scanPriorityCount, `SELECT priority, COUNT(*) FROM tasks GROUP BY priority`)
	if err != nil {
		return Stats{}, fmt.Errorf("could not query priority counts: %w", err)
	}
	for _, c := range byPriority {
		if c.priority.Valid() {
			stats.ByPriority[c.priority] = c.count
		}
	}

	query := `SELECT COUNT(*) FROM tasks t WHERE ` + strings.Join(readyConditions(), " AND ")
	if err := db.QueryRowContext(ctx, query).Scan(&stats.Ready); err != nil {
		return Stats{}, fmt.Errorf("could not query ready count: %w", err)
	}
	stats.Blocked = stats.Open + stats.InProgress - stats.Ready
	return stats, nil
}

// addStatus adds count tasks of status to its tally.
func (s *Stats) addStatus(status task.Status, count int) {
	switch status {
	case task.StatusOpen:
		s.Open += count
	case task.StatusInProgress:
		s.InProgress += count
	case task.StatusDone:
		s.Done += count
	case task.StatusCancelled:
		s.Cancelled += count
	}
}

type statusCount struct {
	status task.Status
	count  int
}

func scanStatusCount(rows *sql.Rows) (statusCount, error) {
	var c statusCount
	err := rows.Scan(&c.status, &c.count)
	return c, err
}

type priorityCount struct {
	priority task.Priority
	count    int
}

func scanPriorityCount(rows *sql.Rows) (priorityCount, error) {
	var c priorityCount
	err := rows.Scan(&c.priority, &c.count)
	return c, err
}
