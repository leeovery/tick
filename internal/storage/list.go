package storage

import (
	"database/sql"
	"fmt"
	"slices"
	"strings"

	"github.com/leeovery/tick/internal/task"
)

// ListView is which of the workflow's views a list shows. It is chosen in
// memory and never stored.
type ListView int

// The views: every task, the ready ones, or the blocked ones.
const (
	ListViewAll ListView = iota
	ListViewReady
	ListViewBlocked
)

func (v ListView) String() string {
	switch v {
	case ListViewAll:
		return "all"
	case ListViewReady:
		return "ready"
	case ListViewBlocked:
		return "blocked"
	}
	return fmt.Sprintf("ListView(%d)", int(v))
}

// known reports whether v is one of the views.
func (v ListView) known() bool {
	switch v {
	case ListViewAll, ListViewReady, ListViewBlocked:
		return true
	}
	return false
}

// conditions are the WHERE conditions that keep the view's tasks.
func (v ListView) conditions() []string {
	switch v {
	case ListViewAll:
		return nil
	case ListViewReady:
		return readyConditions()
	case ListViewBlocked:
		return blockedConditions()
	}
	return nil
}

// order is the view's ORDER BY: a ready list puts in-progress tasks first,
// then every view orders by priority, creation time, creation sequence and ID.
func (v ListView) order() string {
	const byAge = "t.priority ASC, t.created ASC, t.seq ASC, t.id ASC"
	switch v {
	case ListViewReady:
		return "(t.status = '" + string(task.StatusInProgress) + "') DESC, " + byAge
	case ListViewAll, ListViewBlocked:
		return byAge
	}
	return byAge
}

// ListFilter narrows the tasks List returns. A zero field leaves the list
// unfiltered by it; the fields set combine as AND.
type ListFilter struct {
	View   ListView
	Status task.Status
	// Priority keeps one priority; nil leaves priorities unfiltered.
	Priority *task.Priority
	// Parent keeps the descendants, at any depth, of the task it names, and
	// not the task itself; it resolves as Detail's ID does.
	Parent task.PartialID
	Type   task.Type
	// TagGroups keeps a task holding every tag of at least one group: AND
	// within a group, OR across groups.
	TagGroups [][]string
	// Count caps how many tasks are listed, at 1 or more; nil lists them all.
	Count *int
}

// List returns the tasks f selects, in list order: priority, then creation
// time, creation sequence and ID; a ready list puts in-progress tasks first.
// It refuses a view it doesn't know and a Count below 1, and gives
// task.ResolveID's refusal of a Parent that names no task or several.
func (s *Store) List(f ListFilter) ([]task.Summary, error) {
	if !f.View.known() {
		return nil, fmt.Errorf("invalid list view %s", f.View)
	}
	if f.Count != nil && *f.Count < 1 {
		return nil, fmt.Errorf("invalid list count %d: must be 1 or more", *f.Count)
	}
	var summaries []task.Summary
	err := s.queryWithTasks(func(db *sql.DB, tasks []task.Task) error {
		parent, err := resolveParent(tasks, f.Parent)
		if err != nil {
			return err
		}
		summaries, err = querySummaries(db, f, parent)
		return err
	})
	return summaries, err
}

// resolveParent resolves p over tasks; no p names no parent.
func resolveParent(tasks []task.Task, p task.PartialID) (task.ID, error) {
	if p == "" {
		return "", nil
	}
	return task.ResolveID(tasks, p)
}

// querySummaries runs f's query, under the parent f.Parent resolved to, and
// reads each row into a Summary.
func querySummaries(db *sql.DB, f ListFilter, parent task.ID) ([]task.Summary, error) {
	query, args := listQuery(f, parent)
	summaries, err := queryRows(db, scanSummary, query, args...)
	if err != nil {
		return nil, fmt.Errorf("could not query tasks: %w", err)
	}
	return summaries, nil
}

// summaryColumns are the columns of the tasks table, aliased "t", that
// scanSummary reads.
const summaryColumns = `t.id, t.status, t.priority, t.title, t.type`

// scanSummary reads a row of summaryColumns into a Summary.
func scanSummary(rows *sql.Rows) (task.Summary, error) {
	var (
		s        task.Summary
		taskType sql.NullString
	)
	if err := rows.Scan(&s.ID, &s.Status, &s.Priority, &s.Title, &taskType); err != nil {
		return task.Summary{}, err
	}
	s.Type = task.Type(taskType.String)
	return s, nil
}

// listQuery composes the SQL query and its arguments for f, keeping parent's
// descendants when parent is set.
func listQuery(f ListFilter, parent task.ID) (string, []any) {
	conditions := f.View.conditions()
	var args []any
	where := func(condition string, conditionArgs ...any) {
		conditions = append(conditions, condition)
		args = append(args, conditionArgs...)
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
	if parent != "" {
		where(descendantsCondition, string(parent), string(parent))
	}

	query := `SELECT ` + summaryColumns + ` FROM tasks t`
	if len(conditions) > 0 {
		query += " WHERE " + strings.Join(conditions, " AND ")
	}
	query += " ORDER BY " + f.View.order()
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

// tagGroupsCondition keeps a task holding every tag of at least one group. A
// tag repeated in a group counts once.
func tagGroupsCondition(tagGroups [][]string) (string, []any) {
	clauses := make([]string, len(tagGroups))
	var args []any
	for i, group := range tagGroups {
		tags := slices.Compact(slices.Sorted(slices.Values(group)))
		placeholders := strings.TrimSuffix(strings.Repeat("?,", len(tags)), ",")
		clauses[i] = `t.id IN (SELECT task_id FROM task_tags WHERE tag IN (` + placeholders + `) GROUP BY task_id HAVING COUNT(DISTINCT tag) = ?)`
		for _, tag := range tags {
			args = append(args, tag)
		}
		args = append(args, len(tags))
	}
	if len(clauses) == 1 {
		return clauses[0], args
	}
	return "(" + strings.Join(clauses, " OR ") + ")", args
}
