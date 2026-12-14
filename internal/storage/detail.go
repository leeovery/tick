package storage

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/leeovery/tick/internal/task"
)

// Detail returns the task p names, whole, with what show presents beside it:
// its parent's title, its blockers and its children. p resolves through
// task.ResolveID over the tasks of the same read the detail comes from, and
// its refusal is Detail's. The task's tags and refs come sorted, as the detail
// document lists them.
func (s *Store) Detail(ctx context.Context, p task.PartialID) (task.Detail, error) {
	var d task.Detail
	err := s.queryWithTasks(ctx, func(db *sql.DB, tasks []task.Task) error {
		id, err := task.ResolveID(tasks, p)
		if err != nil {
			return err
		}
		d, err = queryDetail(ctx, db, id)
		return err
	})
	return d, err
}

// queryDetail reads the task's row with its parent's title, then each of its
// lists and its related tasks.
func queryDetail(ctx context.Context, db *sql.DB, id task.ID) (task.Detail, error) {
	d, err := queryTaskRow(ctx, db, id)
	if err != nil {
		return task.Detail{}, err
	}
	t := &d.Task
	sections := []struct {
		what string
		read func(context.Context, *sql.DB, task.ID) error
	}{
		{"dependencies", readRows(&t.BlockedBy, scanID, dependenciesQuery)},
		{"tags", readRows(&t.Tags, scanString, tagsQuery)},
		{"refs", readRows(&t.Refs, scanString, refsQuery)},
		{"notes", readRows(&t.Notes, scanNote, notesQuery)},
		{"transitions", readRows(&t.Transitions, scanTransition, transitionsQuery)},
		{"blockers", readRows(&d.Blockers, scanSummary, blockersQuery)},
		{"children", readRows(&d.Children, scanSummary, childrenQuery)},
	}
	for _, section := range sections {
		if err := section.read(ctx, db, id); err != nil {
			return task.Detail{}, fmt.Errorf("could not query %s of task %s: %w", section.what, id, err)
		}
	}
	return d, nil
}

// readRows returns a read that sets dst to the rows query finds for a task,
// each read through scan.
func readRows[T any](dst *[]T, scan func(*sql.Rows) (T, error), query string) func(context.Context, *sql.DB, task.ID) error {
	return func(ctx context.Context, db *sql.DB, id task.ID) error {
		rows, err := queryRows(ctx, db, scan, query, id)
		*dst = rows
		return err
	}
}

// The queries for a task's lists, each taking the task's ID.
const (
	dependenciesQuery = `SELECT blocked_by FROM dependencies WHERE task_id = ? ORDER BY ordinal`
	tagsQuery         = `SELECT tag FROM task_tags WHERE task_id = ? ORDER BY tag`
	refsQuery         = `SELECT ref FROM task_refs WHERE task_id = ? ORDER BY ref`
	notesQuery        = `SELECT text, created FROM task_notes WHERE task_id = ? ORDER BY rowid`
	transitionsQuery  = `SELECT from_status, to_status, at, auto FROM task_transitions WHERE task_id = ? ORDER BY rowid`
	blockersQuery     = `SELECT ` + summaryColumns + ` FROM dependencies d JOIN tasks t ON d.blocked_by = t.id WHERE d.task_id = ? ORDER BY d.ordinal`
	childrenQuery     = `SELECT ` + summaryColumns + ` FROM tasks t WHERE t.parent = ? ORDER BY t.created ASC, t.seq ASC, t.id ASC`
)

// queryTaskRow reads the task's own row and its parent's title.
func queryTaskRow(ctx context.Context, db *sql.DB, id task.ID) (task.Detail, error) {
	var (
		d                                  task.Detail
		t                                  = &d.Task
		taskType, description, parent      sql.NullString
		created, updated, closed, parentOf sql.NullString
	)
	err := db.QueryRowContext(
		ctx,
		`SELECT t.id, t.title, t.status, t.priority, t.type, t.description, t.parent, t.seq, t.created, t.updated, t.closed, p.title
		FROM tasks t LEFT JOIN tasks p ON p.id = t.parent WHERE t.id = ?`,
		string(id),
	).Scan(&t.ID, &t.Title, &t.Status, &t.Priority, &taskType, &description, &parent, &t.Seq, &created, &updated, &closed, &parentOf)
	if errors.Is(err, sql.ErrNoRows) {
		return task.Detail{}, task.NotFound(id)
	}
	if err != nil {
		return task.Detail{}, fmt.Errorf("could not query task %s: %w", id, err)
	}
	t.Type = task.Type(taskType.String)
	t.Description = description.String
	t.Parent = task.ID(parent.String)
	d.ParentTitle = parentOf.String
	if err := parseTaskTimes(t, created.String, updated.String, closed); err != nil {
		return task.Detail{}, fmt.Errorf("could not read task %s: %w", id, err)
	}
	return d, nil
}

// parseTaskTimes sets t's timestamps from the cache's text.
func parseTaskTimes(t *task.Task, created, updated string, closed sql.NullString) error {
	var err error
	if t.Created, err = task.ParseTimestamp(created); err != nil {
		return fmt.Errorf("created: %w", err)
	}
	if t.Updated, err = task.ParseTimestamp(updated); err != nil {
		return fmt.Errorf("updated: %w", err)
	}
	if closed.Valid {
		at, err := task.ParseTimestamp(closed.String)
		if err != nil {
			return fmt.Errorf("closed: %w", err)
		}
		t.Closed = &at
	}
	return nil
}

func scanString(rows *sql.Rows) (string, error) {
	var s string
	err := rows.Scan(&s)
	return s, err
}

func scanID(rows *sql.Rows) (task.ID, error) {
	var id task.ID
	err := rows.Scan(&id)
	return id, err
}

func scanNote(rows *sql.Rows) (task.Note, error) {
	var text, created string
	if err := rows.Scan(&text, &created); err != nil {
		return task.Note{}, err
	}
	at, err := task.ParseTimestamp(created)
	if err != nil {
		return task.Note{}, fmt.Errorf("note created: %w", err)
	}
	return task.Note{Text: text, Created: at}, nil
}

func scanTransition(rows *sql.Rows) (task.TransitionRecord, error) {
	var (
		r  task.TransitionRecord
		at string
	)
	if err := rows.Scan(&r.From, &r.To, &at, &r.Auto); err != nil {
		return task.TransitionRecord{}, err
	}
	var err error
	if r.At, err = task.ParseTimestamp(at); err != nil {
		return task.TransitionRecord{}, fmt.Errorf("transition at: %w", err)
	}
	return r, nil
}
