package task

import (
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
// priority, created and last updated at built, shaped further by opts in order.
// A task opts leave done or cancelled with no closing time is closed as last
// updated. It is tasktest.New for this package's own tests, which can't import
// tasktest: tasktest imports task. Its options are tasktest's under the same
// names, unexported, those these tests use.
func newTask(id ID, opts ...taskOption) Task {
	t := Task{
		ID:       id,
		Title:    "Task " + string(id),
		Status:   StatusOpen,
		Priority: PriorityDefault,
		Created:  built,
		Updated:  built,
	}
	for _, opt := range opts {
		opt(&t)
	}
	if t.Status.IsTerminal() && t.Closed == nil {
		t.Closed = new(t.Updated)
	}
	return t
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
