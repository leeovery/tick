package storage

import (
	"database/sql"
	"fmt"
	"strings"

	"github.com/leeovery/tick/internal/task"
)

// ListFilter narrows the tasks List returns. A zero field leaves the list
// unfiltered by it; the fields set combine as AND.
type ListFilter struct {
	// Ready keeps only ready tasks, and lists in-progress ones first.
	Ready bool
	// Blocked keeps only blocked tasks.
	Blocked bool
	Status  task.Status
	// Priority keeps one priority; nil leaves priorities unfiltered.
	Priority *task.Priority
	// Parent keeps the task's descendants, at any depth, and not the task itself.
	Parent task.ID
	Type   task.Type
	// TagGroups keeps a task holding every tag of at least one group: AND
	// within a group, OR across groups.
	TagGroups [][]string
	// Count caps how many tasks are listed; nil lists them all.
	Count *int
}

// List returns the tasks f selects, in list order: priority, then creation
// time, creation sequence and ID; a ready list puts in-progress tasks first.
func (s *Store) List(f ListFilter) ([]task.Summary, error) {
	var summaries []task.Summary
	err := s.Query(func(db *sql.DB) error {
		var err error
		summaries, err = querySummaries(db, f)
		return err
	})
	return summaries, err
}

// querySummaries runs f's query and scans each row into a Summary.
func querySummaries(db *sql.DB, f ListFilter) ([]task.Summary, error) {
	query, args := listQuery(f)
	rows, err := db.Query(query, args...)
	if err != nil {
		return nil, fmt.Errorf("could not query tasks: %w", err)
	}
	defer rows.Close()

	var summaries []task.Summary
	for rows.Next() {
		var (
			s        task.Summary
			taskType sql.NullString
		)
		if err := rows.Scan(&s.ID, &s.Status, &s.Priority, &s.Title, &taskType); err != nil {
			return nil, fmt.Errorf("could not scan task row: %w", err)
		}
		s.Type = task.Type(taskType.String)
		summaries = append(summaries, s)
	}
	return summaries, rows.Err()
}

// listQuery composes the SQL query and its arguments for f.
func listQuery(f ListFilter) (string, []any) {
	var conditions []string
	var args []any
	where := func(condition string, conditionArgs ...any) {
		conditions = append(conditions, condition)
		args = append(args, conditionArgs...)
	}

	if f.Ready {
		conditions = append(conditions, readyConditions()...)
	}
	if f.Blocked {
		conditions = append(conditions, blockedConditions()...)
	}
	if f.Status != "" {
		where(`t.status = ?`, string(f.Status))
	}
	if f.Priority != nil {
		where(`t.priority = ?`, int(*f.Priority))
	}
	if f.Type != "" {
		where(`t.type = ?`, string(f.Type))
	}
	if len(f.TagGroups) > 0 {
		condition, tagArgs := tagGroupsCondition(f.TagGroups)
		where(condition, tagArgs...)
	}
	if f.Parent != "" {
		where(descendantsCondition, string(f.Parent), string(f.Parent))
	}

	query := `SELECT t.id, t.status, t.priority, t.title, t.type FROM tasks t`
	if len(conditions) > 0 {
		query += " WHERE " + strings.Join(conditions, " AND ")
	}
	query += " ORDER BY "
	if f.Ready {
		query += "(t.status = '" + string(task.StatusInProgress) + "') DESC, "
	}
	query += "t.priority ASC, t.created ASC, t.seq ASC, t.id ASC"
	if f.Count != nil {
		query += " LIMIT ?"
		args = append(args, *f.Count)
	}
	return query, args
}

// descendantsCondition keeps the descendants of the task its two arguments
// name, walking parent pointers down with a recursive CTE.
const descendantsCondition = `t.id IN (
			WITH RECURSIVE descendants(id) AS (
				SELECT id FROM tasks WHERE parent = ?
				UNION
				SELECT child.id FROM tasks child
				JOIN descendants d ON child.parent = d.id
			)
			SELECT id FROM descendants WHERE id != ?
		)`

// tagGroupsCondition keeps a task holding every tag of at least one group.
func tagGroupsCondition(tagGroups [][]string) (string, []any) {
	clauses := make([]string, len(tagGroups))
	var args []any
	for i, group := range tagGroups {
		placeholders := strings.TrimSuffix(strings.Repeat("?,", len(group)), ",")
		clauses[i] = `t.id IN (SELECT task_id FROM task_tags WHERE tag IN (` + placeholders + `) GROUP BY task_id HAVING COUNT(DISTINCT tag) = ?)`
		for _, tag := range group {
			args = append(args, tag)
		}
		args = append(args, len(group))
	}
	if len(clauses) == 1 {
		return clauses[0], args
	}
	return "(" + strings.Join(clauses, " OR ") + ")", args
}
