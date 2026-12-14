package task

import (
	"reflect"
	"slices"
	"testing"
	"time"
)

// seededAt is when every seeded task was last written, and writeAt when the
// write under test runs.
var (
	seededAt = time.Date(2026, 3, 7, 12, 0, 0, 0, time.UTC)
	writeAt  = time.Date(2026, 3, 7, 13, 0, 0, 0, time.UTC)
)

// seeded is a stored task with id and status, last written at seededAt, closed
// then when status is terminal, shaped further by opts.
func seeded(id ID, status Status, opts ...func(*Task)) Task {
	t := Task{
		ID:       id,
		Title:    "Task " + string(id),
		Status:   status,
		Priority: 2,
		Created:  seededAt,
		Updated:  seededAt,
	}
	if status.IsTerminal() {
		t.Closed = new(seededAt)
	}
	for _, opt := range opts {
		opt(&t)
	}
	return t
}

func childOf(parent ID) func(*Task) {
	return func(t *Task) { t.Parent = parent }
}

func blockedBy(ids ...ID) func(*Task) {
	return func(t *Task) { t.BlockedBy = ids }
}

func withSeq(seq int) func(*Task) {
	return func(t *Task) { t.Seq = seq }
}

// reopenedAt is t as an automatic reopen at writeAt leaves it.
func reopenedAt(t Task) Task {
	t.Transitions = append(t.Transitions, TransitionRecord{From: t.Status, To: StatusOpen, At: writeAt, Auto: true})
	t.Status = StatusOpen
	t.Updated = writeAt
	t.Closed = nil
	return t
}

// closedAt is t as an automatic move to status at writeAt leaves it.
func closedAt(t Task, status Status) Task {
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
