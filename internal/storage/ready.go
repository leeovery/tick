package storage

import (
	"database/sql"
	"fmt"
	"strings"

	"github.com/leeovery/tick/internal/task"
)

// The ready and blocked conditions below are WHERE conditions over an outer
// query that aliases the tasks table as "t".

// sqlStatusList quotes each status keep holds for, in lifecycle order, as the
// body of a SQL IN list.
func sqlStatusList(keep func(task.Status) bool) string {
	var quoted []string
	for _, s := range task.Statuses() {
		if keep(s) {
			quoted = append(quoted, "'"+string(s)+"'")
		}
	}
	return strings.Join(quoted, ", ")
}

// liveStatusCondition limits the outer query to live tasks.
func liveStatusCondition() string {
	return `t.status IN (` + sqlStatusList(task.Status.IsLive) + `)`
}

// readyNoUnclosedBlockers excludes tasks with a blocker that is neither done
// nor cancelled.
func readyNoUnclosedBlockers() string {
	return `NOT EXISTS (
				SELECT 1 FROM dependencies d
				JOIN tasks blocker ON blocker.id = d.blocked_by
				WHERE d.task_id = t.id
				  AND blocker.status NOT IN (` + sqlStatusList(task.Status.IsTerminal) + `)
			)`
}

// readyNoOpenChildren excludes tasks with an open or in-progress child.
func readyNoOpenChildren() string {
	return `NOT EXISTS (
				SELECT 1 FROM tasks child
				WHERE child.parent = t.id
				  AND child.status IN (` + sqlStatusList(task.Status.IsLive) + `)
			)`
}

// readyNoBlockedAncestor walks the ancestor chain through parent pointers with
// a recursive CTE, excluding tasks where any ancestor has an unclosed blocker.
func readyNoBlockedAncestor() string {
	return `NOT EXISTS (
				WITH RECURSIVE ancestors(id) AS (
					SELECT parent FROM tasks WHERE id = t.id AND parent IS NOT NULL
					UNION
					SELECT t2.parent FROM tasks t2
					JOIN ancestors a ON t2.id = a.id
					WHERE t2.parent IS NOT NULL
				)
				SELECT 1 FROM ancestors a
				JOIN dependencies d ON d.task_id = a.id
				JOIN tasks blocker ON blocker.id = d.blocked_by
				WHERE blocker.status NOT IN (` + sqlStatusList(task.Status.IsTerminal) + `)
			)`
}

// readyConditions defines a ready task: live, with no unclosed blocker, no
// open or in-progress child, and no ancestor held by a blocker.
func readyConditions() []string {
	return []string{
		liveStatusCondition(),
		readyNoUnclosedBlockers(),
		readyNoOpenChildren(),
		readyNoBlockedAncestor(),
	}
}

// negateNotExists converts a "NOT EXISTS (...)" condition to "EXISTS (...)".
func negateNotExists(s string) string {
	return strings.TrimPrefix(s, "NOT ")
}

// blockedConditions defines a blocked task: live, and held by an unclosed
// blocker, an open or in-progress child, or an ancestor's blocker. It is the
// De Morgan inverse of the ready conditions over the same status gate, derived
// from the readyNo* conditions so the two cannot drift.
func blockedConditions() []string {
	parts := []string{
		negateNotExists(readyNoUnclosedBlockers()),
		negateNotExists(readyNoOpenChildren()),
		negateNotExists(readyNoBlockedAncestor()),
	}
	return []string{
		liveStatusCondition(),
		"(" + strings.Join(parts, "\n\t\t\t\tOR ") + ")",
	}
}

// CountReady counts the ready tasks in a cache's database, for stats, which
// queries the cache inside Store.Query until it asks the store for its figures.
func CountReady(db *sql.DB) (int, error) {
	var n int
	query := "SELECT COUNT(*) FROM tasks t WHERE " + strings.Join(readyConditions(), " AND ")
	if err := db.QueryRow(query).Scan(&n); err != nil {
		return 0, fmt.Errorf("could not query ready count: %w", err)
	}
	return n, nil
}
