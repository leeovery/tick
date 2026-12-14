// Package tasktest builds tasks for tests, each stating only the state it is
// about. Only tests import it.
package tasktest

import (
	"fmt"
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
// priority, created at Built, shaped further by opts. A task no option gives
// an update time was last updated when it was created, and one left done or
// cancelled with no closing time closed when last updated, so the options
// read the same in any order. New panics, naming the task, on a task no store
// could hold: one closed while not done or cancelled, updated before it was
// created, or closed, transitioned or noted outside the span from its creation
// to its last update.
func New(id task.ID, opts ...Option) task.Task {
	t := task.Task{
		ID:       id,
		Title:    "Task " + string(id),
		Priority: task.PriorityDefault,
		Created:  Built,
	}
	withStatus(task.StatusOpen)(&t)
	for _, opt := range opts {
		opt(&t)
	}
	if t.Updated.IsZero() {
		t.Updated = t.Created
	}
	if t.Status.IsTerminal() && t.Closed == nil {
		t.Closed = new(t.Updated)
	}
	if problem := impossible(t); problem != "" {
		panic(fmt.Sprintf("tasktest.New(%s): %s", id, problem))
	}
	return t
}

// impossible names the first thing about t no stored task could hold, or
// returns "" when there is none, in New's terms.
func impossible(t task.Task) string {
	stamp := task.FormatTimestamp
	if t.Closed != nil && !t.Status.IsTerminal() {
		return fmt.Sprintf("closed %s while %s", stamp(*t.Closed), t.Status)
	}
	if t.Updated.Before(t.Created) {
		return fmt.Sprintf("updated %s before created %s", stamp(t.Updated), stamp(t.Created))
	}
	outside := func(what string, at time.Time) string {
		return fmt.Sprintf("%s at %s outside created %s to updated %s", what, stamp(at), stamp(t.Created), stamp(t.Updated))
	}
	inSpan := func(at time.Time) bool { return !at.Before(t.Created) && !at.After(t.Updated) }
	if t.Closed != nil && !inSpan(*t.Closed) {
		return outside("closed", *t.Closed)
	}
	for i, r := range t.Transitions {
		if !inSpan(r.At) {
			return outside(fmt.Sprintf("transition %d", i+1), r.At)
		}
	}
	for i, n := range t.Notes {
		if !inSpan(n.Created) {
			return outside(fmt.Sprintf("note %d", i+1), n.Created)
		}
	}
	return ""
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

// InStatus gives the task status, whichever it is: a table's own, or one
// outside the four.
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

// CreatedAt makes the task created at at, and last updated then unless
// UpdatedAt says otherwise.
func CreatedAt(at time.Time) Option {
	return func(t *task.Task) { t.Created = at }
}

// UpdatedAt makes the task last updated at at.
func UpdatedAt(at time.Time) Option {
	return func(t *task.Task) { t.Updated = at }
}

// ClosedAt makes the task closed at at.
func ClosedAt(at time.Time) Option {
	return func(t *task.Task) { t.Closed = new(at) }
}
