package task

import (
	"fmt"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/leeovery/tick/internal/testutil"
)

// built is when a task newTask builds was created and last updated, and closed
// when it is done or cancelled: a day before writeAt, as tasktest.Built is
// before testutil.Stamp. writeAt is when the write under test runs.
var (
	built   = testutil.Stamp.Add(-24 * time.Hour)
	writeAt = testutil.Stamp
)

// taskOption shapes a task newTask builds.
type taskOption func(*Task)

// newTask builds an open task with id, titled "Task <id>", at the default
// priority, created at built, shaped further by opts. A task no option gives an
// update time was last updated when it was created, and one left done or
// cancelled with no closing time closed when last updated, so the options read
// the same in any order. It panics, naming the task, on a task no store could
// hold. It is tasktest.New for this package's own tests, which can't
// import tasktest (tasktest imports task); its options are tasktest's under
// the same names, unexported, and twin_test.go holds the two to one result.
func newTask(id ID, opts ...taskOption) Task {
	t := Task{
		ID:       id,
		Title:    "Task " + string(id),
		Priority: PriorityDefault,
		Created:  built,
	}
	inStatus(StatusOpen)(&t)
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
		panic(fmt.Sprintf("newTask(%s): %s", id, problem))
	}
	return t
}

// impossible is tasktest's: it names the first thing about t no stored task
// could hold, or returns "" when there is none.
func impossible(t Task) string {
	if t.Closed != nil && !t.Status.IsTerminal() {
		return fmt.Sprintf("closed %s while %s", FormatTimestamp(*t.Closed), t.Status)
	}
	if t.Updated.Before(t.Created) {
		return fmt.Sprintf("updated %s before created %s", FormatTimestamp(t.Updated), FormatTimestamp(t.Created))
	}
	outside := func(what string, at time.Time) string {
		return fmt.Sprintf("%s at %s outside created %s to updated %s", what, FormatTimestamp(at), FormatTimestamp(t.Created), FormatTimestamp(t.Updated))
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

func inProgress() taskOption { return inStatus(StatusInProgress) }

func done() taskOption { return inStatus(StatusDone) }

func cancelled() taskOption { return inStatus(StatusCancelled) }

func inStatus(status Status) taskOption {
	return func(t *Task) { t.Status = status }
}

func titled(title string) taskOption {
	return func(t *Task) { t.Title = title }
}

func childOf(parent ID) taskOption {
	return func(t *Task) { t.Parent = parent }
}

func blockedBy(ids ...ID) taskOption {
	return func(t *Task) { t.BlockedBy = ids }
}

// createdAt makes the task created at at, and last updated then unless
// updatedAt says otherwise.
func createdAt(at time.Time) taskOption {
	return func(t *Task) { t.Created = at }
}

func updatedAt(at time.Time) taskOption {
	return func(t *Task) { t.Updated = at }
}

func closedAt(at time.Time) taskOption {
	return func(t *Task) { t.Closed = new(at) }
}

func sequenced(seq int) taskOption {
	return func(t *Task) { t.Seq = seq }
}

// autoReopened is t as an automatic reopen at writeAt leaves it.
func autoReopened(t Task) Task {
	t.Transitions = append(t.Transitions, TransitionRecord{From: t.Status, To: StatusOpen, At: writeAt, Auto: true})
	t.Status = StatusOpen
	t.Updated = writeAt
	t.Closed = nil
	return t
}

// autoClosed is t as an automatic move to status at writeAt leaves it.
func autoClosed(t Task, status Status) Task {
	t.Transitions = append(t.Transitions, TransitionRecord{From: t.Status, To: status, At: writeAt, Auto: true})
	t.Status = status
	t.Updated = writeAt
	t.Closed = new(writeAt)
	return t
}

// findTask returns the task id names in tasks, failing the test when none does.
func findTask(t *testing.T, tasks []Task, id ID) Task {
	t.Helper()
	i, found := Find(tasks, id)
	if !found {
		t.Fatalf("no task %s in %v", id, tasks)
	}
	return tasks[i]
}

// assertTask checks got, the task id names in tasks, is want.
func assertTask(t *testing.T, tasks []Task, want Task) {
	t.Helper()
	if got := findTask(t, tasks, want.ID); !reflect.DeepEqual(got, want) {
		t.Errorf("task %s = %+v, want %+v", want.ID, got, want)
	}
}

// deepCopyTasks copies tasks down to every list and pointer they hold, so a
// write through any of them shows against the copy.
func deepCopyTasks(tasks []Task) []Task {
	copied := slices.Clone(tasks)
	for i := range copied {
		t := &copied[i]
		t.Tags = slices.Clone(t.Tags)
		t.Refs = slices.Clone(t.Refs)
		t.Notes = slices.Clone(t.Notes)
		t.Transitions = slices.Clone(t.Transitions)
		t.BlockedBy = slices.Clone(t.BlockedBy)
		if t.Closed != nil {
			t.Closed = new(*t.Closed)
		}
	}
	return copied
}
