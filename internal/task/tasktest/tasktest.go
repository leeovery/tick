// Package tasktest builds tasks for tests, each stating only the state it is
// about. Only tests import it.
package tasktest

import (
	"time"

	"github.com/leeovery/tick/internal/task"
	"github.com/leeovery/tick/internal/testutil"
)

// Built is when a task New builds was created and last updated, and closed
// when it is done or cancelled: a day before testutil.Stamp, so a stamp a
// command writes under the tests' clock shows against it.
var Built = testutil.Stamp.Add(-24 * time.Hour)

// Option shapes a task New builds.
type Option func(*task.Task)

// New builds an open task with id, titled "Task <id>", at the default
// priority, created and last updated at Built, shaped further by opts in order.
// A task opts leave done or cancelled with no closing time closed as last
// updated.
func New(id task.ID, opts ...Option) task.Task {
	t := task.Task{
		ID:       id,
		Title:    "Task " + string(id),
		Status:   task.StatusOpen,
		Priority: task.PriorityDefault,
		Created:  Built,
		Updated:  Built,
	}
	for _, opt := range opts {
		opt(&t)
	}
	if t.Status.IsTerminal() && t.Closed == nil {
		t.Closed = new(t.Updated)
	}
	return t
}

// InProgress makes the task in progress.
func InProgress() Option {
	return withStatus(task.StatusInProgress)
}

// Done makes the task done.
func Done() Option {
	return withStatus(task.StatusDone)
}

// Cancelled makes the task cancelled.
func Cancelled() Option {
	return withStatus(task.StatusCancelled)
}

// InStatus gives the task status as it is, one outside the four included.
func InStatus(status task.Status) Option {
	return withStatus(status)
}

func withStatus(status task.Status) Option {
	return func(t *task.Task) { t.Status = status }
}

// Titled gives the task title.
func Titled(title string) Option {
	return func(t *task.Task) { t.Title = title }
}

// Described gives the task description.
func Described(description string) Option {
	return func(t *task.Task) { t.Description = description }
}

// Prioritised gives the task priority.
func Prioritised(priority task.Priority) Option {
	return func(t *task.Task) { t.Priority = priority }
}

// OfType gives the task its type.
func OfType(typ task.Type) Option {
	return func(t *task.Task) { t.Type = typ }
}

// Tagged gives the task tags, in order.
func Tagged(tags ...string) Option {
	return func(t *task.Task) { t.Tags = tags }
}

// Referencing gives the task refs, in order.
func Referencing(refs ...string) Option {
	return func(t *task.Task) { t.Refs = refs }
}

// Noted gives the task notes, in order.
func Noted(notes ...task.Note) Option {
	return func(t *task.Task) { t.Notes = notes }
}

// Transitioned gives the task a history of records, in order.
func Transitioned(records ...task.TransitionRecord) Option {
	return func(t *task.Task) { t.Transitions = records }
}

// ChildOf makes the task a child of parent.
func ChildOf(parent task.ID) Option {
	return func(t *task.Task) { t.Parent = parent }
}

// BlockedBy makes the task blocked by ids, in order.
func BlockedBy(ids ...task.ID) Option {
	return func(t *task.Task) { t.BlockedBy = ids }
}

// Sequenced gives the task creation sequence seq.
func Sequenced(seq int) Option {
	return func(t *task.Task) { t.Seq = seq }
}

// CreatedAt makes the task created, and last updated, at at.
func CreatedAt(at time.Time) Option {
	return func(t *task.Task) { t.Created, t.Updated = at, at }
}

// UpdatedAt makes the task last updated at at.
func UpdatedAt(at time.Time) Option {
	return func(t *task.Task) { t.Updated = at }
}

// ClosedAt makes the task closed at at.
func ClosedAt(at time.Time) Option {
	return func(t *task.Task) { t.Closed = new(at) }
}
